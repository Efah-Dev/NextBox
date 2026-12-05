package unlock

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

// canned answers by host and path
type fake map[string]struct {
	code int
	body string
}

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) {
	a, ok := f[r.URL.Host+r.URL.Path]
	if !ok {
		a.code = 404
	}
	return &http.Response{StatusCode: a.code, Body: io.NopCloser(strings.NewReader(a.body)), Request: r, Header: http.Header{}}, nil
}

func TestCheck(t *testing.T) {
	f := fake{
		"www.netflix.com/title/80018499":                {200, ""},
		"www.disneyplus.com/":                           {200, `"region":"JP"`},
		"www.youtube.com/premium":                       {200, `"INNERTUBE_CONTEXT_GL":"JP" YouTube Premium ad-free`},
		"chatgpt.com/cdn-cgi/trace":                     {200, "ip=1.2.3.4\nloc=JP\n"},
		"api.openai.com/compliance/cookie_requirements": {403, `{"error":{"code":"unsupported_country"}}`},
		"gemini.google.com/":                            {200, `x 45631641,null,true y`},
		"www.tiktok.com/explore":                        {200, `"region":"JP"`},
	}
	got := map[string]Result{}
	for _, r := range CheckWith(context.Background(), &http.Client{Transport: f}) {
		got[r.Service] = r
	}
	want := map[string]string{"netflix": Partial, "disney": Yes, "youtube": Yes, "chatgpt": No, "gemini": Yes, "tiktok": Yes}
	for id, st := range want {
		if got[id].Status != st {
			t.Errorf("%s: %+v, want %s", id, got[id], st)
		}
	}
	if got["youtube"].Region != "JP" || got["chatgpt"].Region != "JP" || got["netflix"].Note != "originals" {
		t.Errorf("regions: %+v %+v %+v", got["youtube"], got["chatgpt"], got["netflix"])
	}
}
