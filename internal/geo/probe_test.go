package geo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// proxyServer is a forward proxy for plain HTTP that answers itself:
// handle decides per request; CONNECT (HTTPS) is refused.
func proxyServer(t *testing.T, handle func(n int64, w http.ResponseWriter, r *http.Request)) *url.URL {
	t.Helper()
	var n atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect {
			http.Error(w, "no", http.StatusBadGateway)
			return
		}
		handle(n.Add(1), w, r)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return u
}

func TestMeasureSecondRequestFails(t *testing.T) {
	proxy := proxyServer(t, func(n int64, w http.ResponseWriter, r *http.Request) {
		if n == 1 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		// the second request gets no answer: the connection goes away
		hj, _ := w.(http.Hijacker)
		c, _, _ := hj.Hijack()
		c.Close()
	})
	r, err := Measure(context.Background(), proxy, "http://test.example/generate_204", 2*time.Second)
	if err != nil {
		t.Fatalf("the first request was answered, so the node works: %v", err)
	}
	if r.MS < 1 || r.First <= 0 {
		t.Fatalf("got %+v", r)
	}
}

func TestProbeExitNoTestURL(t *testing.T) {
	proxy := proxyServer(t, func(n int64, w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	})
	e, err := ProbeExit(context.Background(), proxy, "http://test.example/generate_204", time.Second)
	var pe *ProbeError
	if !errors.As(err, &pe) || pe.Step != ProbeStepTest {
		t.Fatalf("want a test step error, got %v", err)
	}
	if e.MS != -1 {
		t.Fatalf("MS = %d", e.MS)
	}
	// both the test URL and its fallback were tried
	if !strings.Contains(e.Log, "test.example") || !strings.Contains(e.Log, "www.gstatic.com") {
		t.Fatalf("log %q", e.Log)
	}
}

func TestProbeExitLocatesOutsideCloudflare(t *testing.T) {
	oldTrace, oldIPInfo, oldFallback := TraceURL, IPInfoURL, TraceFallbackURL
	defer func() { TraceURL, IPInfoURL, TraceFallbackURL = oldTrace, oldIPInfo, oldFallback }()
	TraceURL = "http://trace.example/cdn-cgi/trace"
	IPInfoURL = "http://ipinfo.example/json"
	TraceFallbackURL = ""
	proxy := proxyServer(t, func(n int64, w http.ResponseWriter, r *http.Request) {
		switch r.URL.Host {
		case "test.example":
			w.WriteHeader(http.StatusNoContent)
		case "ipinfo.example":
			w.Write([]byte(`{"ip":"203.0.113.9","country":"JP","org":"AS64500 Example"}`))
		default: // Cloudflare cannot be reached through this node
			http.Error(w, "blocked", http.StatusForbidden)
		}
	})
	e, err := ProbeExit(context.Background(), proxy, "http://test.example/generate_204", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if e.IP != "203.0.113.9" || e.Country != "JP" || e.TestErr != nil {
		t.Fatalf("got %+v", e)
	}
	if !strings.Contains(e.Log, "location: ipinfo.io") {
		t.Fatalf("log %q", e.Log)
	}
}

func TestFallbackTestURL(t *testing.T) {
	if FallbackTestURL(DefaultTestURL) != GoogleTestURL {
		t.Error("gstatic falls back to Google")
	}
	for _, u := range []string{GoogleTestURL, "https://cp.cloudflare.com/generate_204", "http://example.com/x"} {
		if FallbackTestURL(u) != DefaultTestURL {
			t.Errorf("%s falls back to gstatic", u)
		}
	}
}
