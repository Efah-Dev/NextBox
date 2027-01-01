package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// A reset the core refused has not been done: the answer's status is read.
// (Once any answer at all counted as done.) And a reset of one node names it.
func TestResetReadsTheStatus(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.RequestURI())
		code := status
		mu.Unlock()
		if code >= 300 {
			w.WriteHeader(code)
			w.Write([]byte(`{"message":"not now"}`))
			return
		}
		if r.URL.Query().Get("scope") == "proxy" {
			w.Write([]byte(`{"closed":3}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	api := NewAPI(strings.TrimPrefix(srv.URL, "http://"), "s")
	ctx := context.Background()
	if err := api.ResetOutbound(ctx, "香港 01 & more"); err != nil {
		t.Fatal(err)
	}
	if err := api.ResetProxied(ctx); err != nil {
		t.Fatal(err)
	}
	if err := api.CloseConnection(ctx, "abc"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"DELETE /connections?scope=proxy&outbound=%E9%A6%99%E6%B8%AF+01+%26+more",
		"DELETE /connections?scope=proxy",
		"DELETE /connections/abc",
	}
	mu.Lock()
	got := strings.Join(seen, "\n")
	status = http.StatusInternalServerError
	mu.Unlock()
	if got != strings.Join(want, "\n") {
		t.Fatalf("asked:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
	for name, call := range map[string]func() error{
		"ResetOutbound":   func() error { return api.ResetOutbound(ctx, "a") },
		"ResetProxied":    func() error { return api.ResetProxied(ctx) },
		"CloseConnection": func() error { return api.CloseConnection(ctx, "") },
	} {
		if err := call(); err == nil || err.Error() != "not now" {
			t.Errorf("%s: the core answered 500 and the call says %v", name, err)
		}
	}
}
