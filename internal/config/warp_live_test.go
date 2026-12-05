//go:build live

package config

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"nextbox/internal/store"
	"nextbox/internal/warp"
)

// go test -tags live -run WarpLive ./internal/config/ -v
func TestWarpLive(t *testing.T) {
	bin := singBox(t)
	name, ob, err := warp.Register(context.Background(), &http.Client{Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	p := store.Profile{ID: 1, Name: name, Type: "wireguard", Outbound: ob}
	cfg, err := BuildTest(store.DefaultSettings(), []store.Profile{p}, nil, nil, "127.0.0.1:19190", "s3cret", 19191)
	if err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(t.TempDir(), "c.json")
	b, _ := json.Marshal(cfg)
	os.WriteFile(f, b, 0o644)
	cmd := exec.Command(bin, "run", "-c", f)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	time.Sleep(2 * time.Second)
	proxy := &url.URL{Scheme: "http", User: url.UserPassword(TestUser(1), "s3cret"), Host: "127.0.0.1:19191"}
	c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}, Timeout: 15 * time.Second}
	resp, err := c.Get("https://www.cloudflare.com/cdn-cgi/trace")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	t.Logf("%s", body)
}
