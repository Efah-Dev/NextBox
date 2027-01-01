package speedtest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

// A file whose connection breaks after a few bytes is no measurement (NB-63):
// up to 3.1.1 the 128 bytes counted as a speed and the other file was never
// tried. One that breaks after a good part keeps the figure up to there.
func TestCutDownload(t *testing.T) {
	other := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/other" {
			other++
			w.Write(make([]byte, 64<<10))
			return
		}
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		w.Header().Set("Content-Length", strconv.Itoa(1<<20))
		w.Write(make([]byte, n))
		w.(http.Flusher).Flush()
		if r.URL.Path == "/reset" {
			panic(http.ErrAbortHandler) // the connection is reset
		}
		// returning short of Content-Length: the server closes the connection
	}))
	defer srv.Close()
	for _, path := range []string{"/close", "/reset"} {
		r := Download(context.Background(), nil, srv.URL+path+"?n=128", 5*time.Second, 50<<20, time.Second, func(Result) {})
		if r.Reason != ReasonCut || r.Error == "" || r.Speed != 0 || r.Bytes != 128 {
			t.Errorf("%s after 128 bytes: %+v", path, r)
		}
		// the other file is tried, and its result is the node's
		other = 0
		r = Run(context.Background(), nil, srv.URL+path+"?n=128", srv.URL+"/other", 5*time.Second, 50<<20, func(Result) {})
		if r.Error != "" || r.Bytes != 64<<10 || other != 1 {
			t.Errorf("%s after 128 bytes, with another file: %+v, the other file asked %d times", path, r, other)
		}
	}
	// both files cut: said so, with both messages
	r := Run(context.Background(), nil, srv.URL+"/close?n=128", srv.URL+"/reset?n=64", 5*time.Second, 50<<20, func(Result) {})
	if r.Reason != ReasonCut || r.Speed != 0 {
		t.Errorf("both cut: %+v", r)
	}
	// past the first 256 KiB the part that came is a measurement
	other = 0
	r = Run(context.Background(), nil, srv.URL+"/close?n="+strconv.Itoa(300<<10), srv.URL+"/other", 5*time.Second, 50<<20, func(Result) {})
	if r.Error != "" || r.Reason != "" || r.Bytes != 300<<10 || r.Speed <= 0 || other != 0 {
		t.Errorf("cut after 300 KiB: %+v, the other file asked %d times", r, other)
	}
	// a file that is smaller than that and ends as it should is one too
	r = Download(context.Background(), nil, srv.URL+"/other", 5*time.Second, 50<<20, time.Second, func(Result) {})
	if r.Error != "" || r.Bytes != 64<<10 {
		t.Errorf("a small whole file: %+v", r)
	}
}
