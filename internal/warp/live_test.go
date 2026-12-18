//go:build live

package warp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// go test -tags live -run Live ./internal/warp/ -v
func TestLive(t *testing.T) {
	name, ob, err := Register(context.Background(), &http.Client{Timeout: 20 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	peer := ob["peers"].([]any)[0].(map[string]any)
	t.Logf("%s address=%v peer=%v:%v reserved=%v", name, ob["address"], peer["address"], peer["port"], peer["reserved"])
}

// go test -tags live -run LiveMASQUE ./internal/warp/ -v
//
// Registers a device with Cloudflare (which accepts its terms of service) and
// enrols a MASQUE key for it. NEXTBOX_WARP_LIVE_OUT names a folder the two
// nodes are written to (h3.json, h2.json: they hold the device's key);
// NEXTBOX_WARP_LIVE_PROXY an HTTP proxy to register through.
func TestLiveMASQUE(t *testing.T) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if proxy := os.Getenv("NEXTBOX_WARP_LIVE_PROXY"); proxy != "" {
		u, err := url.Parse(proxy)
		if err != nil {
			t.Fatal(err)
		}
		transport.Proxy = http.ProxyURL(u)
	}
	names, obs, err := RegisterMASQUE(context.Background(), &http.Client{Transport: transport, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	for i, ob := range obs {
		t.Logf("%s server=%v:%v version=%v address=%v", names[i], ob["server"], ob["server_port"], ob["version"], ob["address"])
	}
	if dir := os.Getenv("NEXTBOX_WARP_LIVE_OUT"); dir != "" {
		for i, file := range []string{"h3.json", "h2.json"} {
			content, _ := json.MarshalIndent(obs[i], "", "  ")
			if err := os.WriteFile(filepath.Join(dir, file), content, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
