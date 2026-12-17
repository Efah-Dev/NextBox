package service_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"nextbox/internal/config"
	"nextbox/internal/link"
	"nextbox/internal/ruleset"
	"nextbox/internal/service"
	"nextbox/internal/store"
)

// The service must run what NextBox itself generates for TUN mode, with the
// features that add fixed addresses to the DNS (overrides, bootstrap) and the
// rule-sets of rule mode. It refused every "hosts" DNS server before 2.7.1.
func TestSanitizeAcceptsGeneratedConfig(t *testing.T) {
	n, err := link.Parse("vless://11111111-2222-3333-4444-555555555555@node.example.com:443?security=tls&sni=node.example.com#n")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(n.Outbound)
	var ob map[string]any
	json.Unmarshal(b, &ob)
	node := store.Profile{ID: 1, Name: n.Name, Type: n.Type(), Outbound: ob}

	ruleDir := t.TempDir()
	for _, name := range []string{"geosite-cn", "geoip-cn", config.ForeignSites} {
		if err := ruleset.Install(name, filepath.Join(ruleDir, name+".srs")); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"rule", "global"} {
		s := store.DefaultSettings()
		s.RouteMode = mode
		s.TunEnabled = true
		s.DNSOverrides = []store.DNSOverride{
			{Domains: []string{"node.example.com"}, IPs: []string{"192.0.2.10"}},
			{Domains: []string{"intranet.example"}, Server: "192.0.2.53"},
		}
		cfg, err := config.Build(config.Input{
			Settings: s, Node: &node, ClashAPI: "127.0.0.1:9090", Secret: "x", RuleSetDir: ruleDir, SkipMissingRuleSets: true,
			Probe: &config.Probe{Port: 2031, User: "nextbox", Password: "x"},
		})
		if err != nil {
			t.Fatal(err)
		}
		// as it arrives over the pipe
		raw, _ := json.Marshal(cfg)
		var sent map[string]any
		json.Unmarshal(raw, &sent)
		hosts := false
		for _, srv := range sent["dns"].(map[string]any)["servers"].([]any) {
			hosts = hosts || srv.(map[string]any)["type"] == "hosts"
		}
		if !hosts {
			t.Fatalf("%s: the generated config has no hosts DNS server; the test no longer covers it", mode)
		}
		if _, err := service.Sanitize(sent, `C:\svc\run`, `C:\svc\run\rule-set`); err != nil {
			t.Errorf("%s mode: the service refuses NextBox's own config: %v", mode, err)
		}
	}
}
