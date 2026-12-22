package unlock

import (
	"context"
	"io"
	"net/http"
	"net/url"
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

// finalURL answers as if the request had been redirected there.
type finalURL struct {
	to   string
	code int
	body string
}

func (f finalURL) RoundTrip(r *http.Request) (*http.Response, error) {
	u, _ := url.Parse(f.to)
	at := r.Clone(r.Context())
	at.URL = u
	return &http.Response{StatusCode: f.code, Body: io.NopCloser(strings.NewReader(f.body)), Request: at, Header: http.Header{}}, nil
}

// Gemini: pieces of the page as Google sends it (the country marker sits in
// a long list of settings; the flag the check used to read is gone).
func TestGemini(t *testing.T) {
	page := func(piece string) string {
		return `<!doctype html><html><head><script nonce="x">window.WIZ_global_data = {"cfb2h":"boq_assistant-bard-web-server",` + piece + `};</script></head><body></body></html>`
	}
	for _, c := range []struct {
		name   string
		code   int
		body   string
		status string
		region string
	}{
		{"the page of today, from the United States", 200, page(`"GtQXDc":[null,null,null,2,1,200,"USA",null,[1]],"x":1`), Yes, "US"},
		{"the marker inside a string", 200, page(`"q":"[null,2,1,200,\"JPN\",null]"`), Yes, "JP"},
		{"a country the table does not have", 200, page(`"q":[0,2,1,200,"FJI"]`), Yes, "FJI"},
		{"the flag of before, with the country", 200, page(`"q":[45631641,null,true],"r":[9,2,1,200,"SGP"]`), Yes, "SG"},
		{"the flag of before alone", 200, `x 45631641,null,true y`, Yes, ""},
		{"the flag of before, off", 200, page(`"q":[45631641,null,false],"r":[9,2,1,200,"HKG"]`), No, ""},
		{"the notice of a country without Gemini", 200, page(`"q":[9,2,1,200,"CHN"]`) + `<p>Gemini isn’t currently supported in your country. Stay tuned!</p>`, No, ""},
		{"the notice, worded another way", 200, `<h1>Gemini is not available in your region</h1>`, No, ""},
		{"the notice inside a script", 200, `["Gemini isn\u2019t currently supported in your country. Stay tuned!"]`, No, ""},
		{"the notice with its apostrophe as HTML writes it", 200, `<p>Gemini isn&#39;t supported in your country</p>`, No, ""},
		{"a page that only says a feature is missing", 200, page(`"q":[9,2,1,200,"DEU"]`) + `<p>Gems aren't available in your country yet</p>`, Yes, "DE"},
		{"a page with nothing the check knows", 200, page(`"x":1`), Unknown, ""},
		{"an empty page", 200, "", Unknown, ""},
		{"an error of the server", 503, "Service Unavailable", Failed, ""},
	} {
		got := gemini(context.Background(), &http.Client{Transport: fake{"gemini.google.com/": {c.code, c.body}}})
		if got.Status != c.status || got.Region != c.region {
			t.Errorf("%s: %+v, want %s %q", c.name, got, c.status, c.region)
		}
	}
	// sent elsewhere: a page for the consent, which says nothing; the page
	// Google has for countries it does not serve, which says no
	marker := page(`"q":[9,2,1,200,"FRA"]`)
	if got := gemini(context.Background(), &http.Client{Transport: finalURL{"https://consent.google.com/m?continue=https://gemini.google.com/", 200, marker}}); got.Status != Unknown {
		t.Errorf("a consent page: %+v, want unknown", got)
	}
	if got := gemini(context.Background(), &http.Client{Transport: finalURL{"https://ai.google.dev/gemini-api/docs/available-regions", 200, "<html></html>"}}); got.Status != No {
		t.Errorf("the page of the regions it is available in: %+v, want no", got)
	}
}

// Netflix says no with 403 (a refused address) and with a title that is not
// there; an error of its servers says nothing about the node.
func TestNetflixStatuses(t *testing.T) {
	for _, c := range []struct {
		first, second int
		status        string
	}{
		{200, 0, Yes},
		{404, 200, Partial},
		{404, 404, No},
		{403, 0, No},
		{502, 0, Failed},
		{429, 0, Failed},
	} {
		f := fake{"www.netflix.com/title/81280792": {c.first, ""}, "www.netflix.com/title/80018499": {c.second, ""}}
		if got := netflix(context.Background(), &http.Client{Transport: f}); got.Status != c.status {
			t.Errorf("first title %d, second %d: %+v, want %s", c.first, c.second, got, c.status)
		}
	}
}

func TestAlpha2(t *testing.T) {
	for in, want := range map[string]string{"USA": "US", "GBR": "GB", "TWN": "TW", "XYZ": "XYZ"} {
		if got := alpha2(in); got != want {
			t.Errorf("alpha2(%s) = %s, want %s", in, got, want)
		}
	}
}
