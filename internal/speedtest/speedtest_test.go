package speedtest

import (
	"nextbox/internal/store"

	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		chunk := []byte(strings.Repeat("x", 32<<10))
		for i := 0; i < 64; i++ { // 2 MB
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	ticks := 0
	// capped by the amount
	r := Download(context.Background(), nil, srv.URL, 10*time.Second, 1<<20, time.Second, func(Result) { ticks++ })
	if r.Error != "" || r.Bytes < 1<<20 || r.Bytes > 1<<20+64<<10 || r.Speed <= 0 {
		t.Errorf("capped download: %+v", r)
	}
	// the whole file when it is smaller
	if r = Download(context.Background(), nil, srv.URL, 10*time.Second, 50<<20, time.Second, func(Result) {}); r.Bytes != 2<<20 {
		t.Errorf("whole file: %+v", r)
	}
	if r = Download(context.Background(), nil, srv.URL+"/missing", time.Second, 1<<20, time.Second, func(Result) {}); r.Error == "" {
		t.Errorf("404 accepted: %+v", r)
	}
}

func TestLimits(t *testing.T) {
	d, b, u := Limits(store.Settings{})
	if d != 10*time.Second || b != 100<<20 || u != urlBase+"104857600" {
		t.Errorf("defaults: %v %d %s", d, b, u)
	}
	d, b, u = Limits(store.Settings{SpeedTestSeconds: 999, SpeedTestMB: 5, SpeedTestURL: "https://x.example/f"})
	if d != 60*time.Second || b != 5<<20 || u != "https://x.example/f" {
		t.Errorf("custom: %v %d %s", d, b, u)
	}
}

// A file that sends its first bytes and then nothing is no measurement: the
// other file is tried, and when that one does the same the result says so
// (it used to read "500 B/s").
func TestStalledDownload(t *testing.T) {
	old := stallGap
	stallGap = 400 * time.Millisecond
	defer func() { stallGap = old }()
	hang := make(chan struct{})
	trickle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(make([]byte, 4096))
		w.(http.Flusher).Flush()
		select {
		case <-hang:
		case <-r.Context().Done():
		}
	}))
	defer trickle.Close()
	defer close(hang)
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(make([]byte, 2<<20))
	}))
	defer good.Close()
	t0 := time.Now()
	r := Download(context.Background(), nil, trickle.URL, 10*time.Second, 50<<20, 2*time.Second, func(Result) {})
	if r.Reason != ReasonStalled || r.Speed != 0 || r.Error == "" || r.Bytes != 4096 {
		t.Fatalf("a download that stalls: %+v", r)
	}
	if took := time.Since(t0); took > 3*time.Second {
		t.Errorf("it waited %s for a download that had stalled", took)
	}
	if r := Run(context.Background(), nil, trickle.URL, good.URL, 10*time.Second, 50<<20, func(Result) {}); r.Error != "" || r.Speed <= 0 || r.Bytes != 2<<20 {
		t.Errorf("the other file was not used: %+v", r)
	}
	if r := Run(context.Background(), nil, trickle.URL, trickle.URL, 10*time.Second, 50<<20, func(Result) {}); r.Reason != ReasonStalled {
		t.Errorf("both files stall: %+v", r)
	}
	// a small file that is simply over is a result, as before
	small := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(make([]byte, 4096)) }))
	defer small.Close()
	if r := Download(context.Background(), nil, small.URL, 10*time.Second, 50<<20, 2*time.Second, func(Result) {}); r.Error != "" || r.Bytes != 4096 {
		t.Errorf("a small file: %+v", r)
	}
}

// Each of the two files offered has the other one as its fallback; a file of
// the user's own has none.
func TestFallback(t *testing.T) {
	if got := Fallback(store.Settings{}); got != Files[1] {
		t.Errorf("fallback of the default: %q", got)
	}
	if got := Fallback(store.Settings{SpeedTestURL: Files[1], SpeedTestMB: 10}); got != urlBase+"10485760" {
		t.Errorf("fallback of the second file: %q", got)
	}
	if got := Fallback(store.Settings{SpeedTestURL: "https://example.com/file"}); got != "" {
		t.Errorf("fallback of an own file: %q", got)
	}
}
