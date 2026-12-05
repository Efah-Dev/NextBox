package config

import (
	"testing"

	"nextbox/internal/store"
)

// A hysteria2 node saved with uTLS (imported before 2.6.1) gets a config
// without it, and the saved node is left as it is.
func TestBuildDropsQUICuTLS(t *testing.T) {
	tls := map[string]any{"enabled": true, "server_name": "www.bing.com", "utls": map[string]any{"enabled": true, "fingerprint": "chrome"}}
	p := store.Profile{ID: 1, Name: "hy2", Type: "hysteria2", Outbound: map[string]any{
		"type": "hysteria2", "server": "1.2.3.4", "server_port": 443, "password": "pw", "tls": tls,
	}}
	s := store.DefaultSettings()
	s.RouteMode = "global"
	cfg, err := Build(Input{Settings: s, Node: &p, SkipMissingRuleSets: true})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, o := range cfg["outbounds"].([]any) {
		ob := o.(map[string]any)
		if ob["type"] != "hysteria2" {
			continue
		}
		found = true
		if got := ob["tls"].(map[string]any); got["utls"] != nil || got["server_name"] != "www.bing.com" {
			t.Errorf("tls in the config: %v", got)
		}
	}
	if !found {
		t.Fatal("no hysteria2 outbound")
	}
	if tls["utls"] == nil {
		t.Error("the saved node was changed")
	}
}
