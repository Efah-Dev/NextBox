package speedtest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nextbox/internal/store"
)

// The first stretch of a download, while the connection gets up to speed,
// does not count: here a slow first second and then ten times the rate.
func TestSteadySpeedLeavesTheStartOut(t *testing.T) {
	chunk := make([]byte, 20<<10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f := w.(http.Flusher)
		start := time.Now()
		for time.Since(start) < 3*time.Second {
			n := 1 // 20 KB every 20 ms: 1 MB/s
			if time.Since(start) > time.Second {
				n = 10 // 10 MB/s
			}
			for i := 0; i < n; i++ {
				if _, err := w.Write(chunk); err != nil {
					return
				}
			}
			f.Flush()
			time.Sleep(20 * time.Millisecond)
		}
	}))
	defer srv.Close()
	r := Download(context.Background(), nil, srv.URL, 10*time.Second, 1<<30, time.Second, func(Result) {})
	if r.Error != "" {
		t.Fatal(r.Error)
	}
	whole := float64(r.Bytes) / 3
	if float64(r.Speed) < whole*1.2 {
		t.Errorf("speed %d B/s is no more than the average over everything (%.0f B/s)", r.Speed, whole)
	}
}

// A failure says why in a word, and the default file's failure is tried
// once more from the other file.
func TestReasonsAndFallback(t *testing.T) {
	refused := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer refused.Close()
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(700 * time.Millisecond) }))
	defer silent.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(make([]byte, 300<<10)) }))
	defer good.Close()

	if r := Download(context.Background(), nil, refused.URL, time.Second, 1<<20, time.Second, func(Result) {}); r.Reason != "http:403" || r.Error == "" {
		t.Errorf("refused: %+v", r)
	}
	if r := Download(context.Background(), nil, silent.URL, time.Second, 1<<20, 200*time.Millisecond, func(Result) {}); r.Reason != ReasonTimeout {
		t.Errorf("silent: %+v", r)
	}
	if r := Download(context.Background(), nil, "http://127.0.0.1:1/", time.Second, 1<<20, time.Second, func(Result) {}); r.Reason != ReasonConnect {
		t.Errorf("nothing listens: %+v", r)
	}
	if r := Run(context.Background(), nil, refused.URL, good.URL, time.Second, 1<<20, func(Result) {}); r.Error != "" || r.Bytes == 0 {
		t.Errorf("the other file was not used: %+v", r)
	}
	r := Run(context.Background(), nil, refused.URL, refused.URL, time.Second, 1<<20, func(Result) {})
	if r.Reason != "http:403" || strings.Count(r.Error, "403") != 2 {
		t.Errorf("both refused: %+v", r)
	}
	if Fallback(store.Settings{}) == "" || Fallback(store.Settings{SpeedTestURL: "https://x.example/f"}) != "" {
		t.Error("the fallback goes with the default file only")
	}
}
