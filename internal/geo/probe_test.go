package geo

import (
	"context"
	"errors"
	"io"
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
	if r.MS < 1 || r.First < 0 { // a request on loopback can take less than one tick of the Windows clock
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

// LocateFamily asks the trace at addresses of the kind wanted, the second
// when the first does not answer; and says so when the node has no way out
// of that kind.
func TestLocateFamily(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v6":
			io.WriteString(w, "ip=2001:db8::7\nloc=JP\n")
		case "/v4":
			io.WriteString(w, "ip=203.0.113.7\nloc=US\n")
		default:
			http.Error(w, "no", http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	old4, old6 := TraceV4URLs, TraceV6URLs
	defer func() { TraceV4URLs, TraceV6URLs = old4, old6 }()
	TraceV4URLs = []string{srv.URL + "/down", srv.URL + "/v4"}
	TraceV6URLs = []string{srv.URL + "/v6"}
	if loc, err := LocateFamily(context.Background(), nil, 2*time.Second, "4"); err != nil || loc.IP != "203.0.113.7" || loc.Country != "US" {
		t.Errorf("IPv4: %+v, %v", loc, err)
	}
	if loc, err := LocateFamily(context.Background(), nil, 2*time.Second, "6"); err != nil || loc.IP != "2001:db8::7" || loc.Country != "JP" {
		t.Errorf("IPv6: %+v, %v", loc, err)
	}
	TraceV6URLs = []string{srv.URL + "/down", srv.URL + "/down"}
	if _, err := LocateFamily(context.Background(), nil, 2*time.Second, "6"); err == nil {
		t.Error("no IPv6 way out, and no error")
	}
}

// A test address can fail where the way works. MeasureEither asks its
// fallback beside it: either one answering is an answer, a first address
// that answers at once is the only one asked, and when neither answers the
// error is the first one's.
func TestMeasureEither(t *testing.T) {
	var alt, slow atomic.Int64
	proxy := proxyServer(t, func(n int64, w http.ResponseWriter, r *http.Request) {
		switch r.URL.Host {
		case "fine.example":
			w.WriteHeader(http.StatusNoContent)
		case "alt.example":
			alt.Add(1)
			w.WriteHeader(http.StatusNoContent)
		case "slow.example":
			slow.Add(1)
			select {
			case <-r.Context().Done():
			case <-time.After(3 * time.Second):
			}
		default:
			http.Error(w, "down", http.StatusServiceUnavailable)
		}
	})
	ctx := context.Background()
	if _, err := measureEither(ctx, proxy, "http://fine.example/generate_204", "http://alt.example/generate_204", 2*time.Second); err != nil || alt.Load() != 0 {
		t.Fatalf("the first address answers: %v, the fallback was asked %d times", err, alt.Load())
	}
	start := time.Now()
	r, err := measureEither(ctx, proxy, "http://down.example/generate_204", "http://alt.example/generate_204", 2*time.Second)
	if err != nil || r.MS < 1 || alt.Load() == 0 {
		t.Fatalf("the first address answers 503, its fallback 204: %+v, %v", r, err)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("a first address that fails at once held the fallback up for %v", took)
	}
	// a first address that keeps silent: the fallback is asked beside it, within the same time
	start = time.Now()
	if _, err := measureEither(ctx, proxy, "http://slow.example/generate_204", "http://alt.example/generate_204", 1500*time.Millisecond); err != nil {
		t.Fatalf("the first address is silent, its fallback answers: %v", err)
	}
	if took := time.Since(start); took < 400*time.Millisecond || took > 1400*time.Millisecond {
		t.Errorf("answered after %v, want after a third of the timeout and within it", took)
	}
	if _, err := measureEither(ctx, proxy, "http://down.example/generate_204", "http://gone.example/generate_204", time.Second); err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("neither answers: %v", err)
	}
	// the one the world knows: the first address fails, the fallback (HTTPS, refused by this proxy) too
	if _, err := MeasureEither(ctx, proxy, "http://down.example/generate_204", time.Second); err == nil {
		t.Fatal("no error though nothing answered")
	}
}

// MeasureEither is over within its timeout, makes one request to an address,
// and reports the time of the request that answered by itself.
func TestMeasureEitherStaysInsideItsTimeout(t *testing.T) {
	const limit = 1500 * time.Millisecond
	var hits atomic.Int64
	// the first request is answered after d, every later one never
	onceThenHang := func(d time.Duration) string {
		var n atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			if n.Add(1) == 1 {
				time.Sleep(d)
				w.WriteHeader(http.StatusNoContent)
				return
			}
			<-r.Context().Done()
		}))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	a, b := onceThenHang(limit*8/10), onceThenHang(limit*4/10)
	start := time.Now()
	r, err := measureEither(context.Background(), nil, a, b, limit)
	if took := time.Since(start); err != nil || took > limit+200*time.Millisecond {
		t.Errorf("both answer their first request: %v after %v, the timeout is %v", err, took, limit)
	}
	if r.MS < 1 || hits.Load() != 2 {
		t.Errorf("result %+v after %d requests, want one to each address", r, hits.Load())
	}
	// the first address silent, the fallback quick: its own time, not counted from the start
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(silent.Close)
	quick := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(quick.Close)
	start = time.Now()
	r, err = measureEither(context.Background(), nil, silent.URL, quick.URL, limit)
	took := time.Since(start)
	if err != nil || took < limit/3 || took > limit {
		t.Fatalf("a silent first address: %v after %v", err, took)
	}
	if r.First < 80*time.Millisecond || r.First > limit/3 || r.MS != int(r.First.Milliseconds()) {
		t.Errorf("reported %+v for a request that took 100 ms, begun after %v", r, limit/3)
	}
	// neither: the end comes with the timeout, not later
	start = time.Now()
	if _, err := measureEither(context.Background(), nil, silent.URL, silent.URL, limit); err == nil || time.Since(start) > limit+300*time.Millisecond {
		t.Errorf("neither answers: %v after %v", err, time.Since(start))
	}
}
