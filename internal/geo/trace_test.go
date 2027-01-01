package geo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseTrace(t *testing.T) {
	body := "fl=1f1\nh=www.cloudflare.com\nip=203.0.113.7\nts=1.2\nloc=jp\ntls=TLSv1.3\n"
	if got := ParseTrace(body); got != (Location{IP: "203.0.113.7", Country: "JP"}) {
		t.Fatalf("ParseTrace = %+v", got)
	}
	for _, loc := range []string{"XX", "T1", "", "JPN", "1A"} {
		if got := ParseTrace("ip=2001:db8::1\nloc=" + loc); got.Country != "" || got.IP != "2001:db8::1" {
			t.Errorf("loc=%q gave %+v", loc, got)
		}
	}
	if got := ParseTrace("ip=not-an-ip\nloc=US"); got.IP != "" || got.Country != "US" {
		t.Errorf("bad IP kept: %+v", got)
	}
}

func TestTrace(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte("ip=198.51.100.2\nloc=SG\n"))
		case "/unknown":
			w.Write([]byte("ip=198.51.100.2\nloc=XX\n"))
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer srv.Close()
	old := TraceURL
	defer func() { TraceURL = old }()

	TraceURL = srv.URL + "/ok"
	if loc, err := Trace(context.Background(), srv.Client()); err != nil || loc.Country != "SG" {
		t.Fatalf("Trace = %+v, %v", loc, err)
	}
	for _, path := range []string{"/unknown", "/denied"} {
		TraceURL = srv.URL + path
		if _, err := Trace(context.Background(), srv.Client()); err == nil {
			t.Errorf("%s did not fail", path)
		}
	}
}

// LocateFamily takes an answer only when it names an address of the kind it
// asked about (NB-60): one without an address, or with one of the other
// kind, says nothing about that way out, and the next source is asked.
func TestLocateFamilyWantsItsKindOfAddress(t *testing.T) {
	asked := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked[r.URL.Path]++
		switch r.URL.Path {
		case "/country-only":
			w.Write([]byte("loc=US\n"))
		case "/v4":
			w.Write([]byte("ip=203.0.113.7\nloc=US\n"))
		case "/v6":
			w.Write([]byte("ip=2001:db8::7\nloc=JP\n"))
		case "/mapped":
			w.Write([]byte("ip=::ffff:203.0.113.7\nloc=US\n"))
		}
	}))
	defer srv.Close()
	old4, old6 := TraceV4URLs, TraceV6URLs
	defer func() { TraceV4URLs, TraceV6URLs = old4, old6 }()
	for _, c := range []struct {
		family string
		paths  []string
		want   Location // the zero value: an error
	}{
		{"6", []string{"/v6"}, Location{IP: "2001:db8::7", Country: "JP"}},
		{"6", []string{"/country-only", "/v6"}, Location{IP: "2001:db8::7", Country: "JP"}},
		{"6", []string{"/v4", "/v6"}, Location{IP: "2001:db8::7", Country: "JP"}},
		{"6", []string{"/mapped", "/v6"}, Location{IP: "2001:db8::7", Country: "JP"}},
		{"6", []string{"/v4", "/country-only"}, Location{}},
		{"4", []string{"/v4"}, Location{IP: "203.0.113.7", Country: "US"}},
		{"4", []string{"/v6", "/v4"}, Location{IP: "203.0.113.7", Country: "US"}},
		{"4", []string{"/country-only", "/v6"}, Location{}},
	} {
		var urls []string
		for _, p := range c.paths {
			urls = append(urls, srv.URL+p)
		}
		TraceV4URLs, TraceV6URLs = urls, urls
		clear(asked)
		loc, err := LocateFamily(context.Background(), nil, 2*time.Second, c.family)
		if (err != nil) != (c.want == Location{}) || (err == nil && loc != c.want) {
			t.Errorf("family %s, sources %v: %+v, %v; want %+v", c.family, c.paths, loc, err, c.want)
		}
		if asked[c.paths[len(c.paths)-1]] != 1 {
			t.Errorf("family %s, sources %v: the last source was asked %d times", c.family, c.paths, asked[c.paths[len(c.paths)-1]])
		}
	}
}
