package webdav

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	xdav "golang.org/x/net/webdav"
)

func TestRoundTrip(t *testing.T) {
	h := &xdav.Handler{FileSystem: xdav.NewMemFS(), LockSystem: xdav.NewMemLS()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "me" || p != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()
	ctx := context.Background()

	bad := New(Config{URL: srv.URL + "/", User: "me", Password: "wrong"}, nil)
	if err := bad.Check(ctx); err == nil {
		t.Fatal("wrong password accepted")
	}
	c := New(Config{URL: srv.URL + "/", User: "me", Password: "secret", Dir: "NextBox/backups"}, nil)
	if err := c.Check(ctx); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 12, 12, 10, 0, 0, 0, time.Local)
	for i := 0; i < 4; i++ {
		if err := c.Upload(ctx, FileName("DESKTOP-PC", base.Add(time.Duration(i)*time.Minute)), []byte(`{"n":`+string(rune('0'+i))+`}`)); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Upload(ctx, FileName("Xiaomi 14", base), []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	files, err := c.List(ctx)
	if err != nil || len(files) != 5 {
		t.Fatalf("list: %v %+v", err, files)
	}
	if err := c.Prune(ctx, "DESKTOP-PC", 2); err != nil {
		t.Fatal(err)
	}
	files, _ = c.List(ctx)
	if len(files) != 3 {
		t.Fatalf("after prune: %+v", files)
	}
	newest := FileName("DESKTOP-PC", base.Add(3*time.Minute))
	b, err := c.Download(ctx, newest)
	if err != nil || string(b) != `{"n":3}` {
		t.Fatalf("download: %v %s", err, b)
	}
	if d := deviceOf(newest); d != "DESKTOP_PC" {
		t.Fatalf("device: %q", d)
	}
}
