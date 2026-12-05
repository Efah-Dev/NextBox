package config

import (
	"os"
	"path/filepath"
	"testing"

	"nextbox/internal/store"
)

// The DNS query path has a step for each DNS rule Build makes, in the same
// order (smart resolve is one step for its two rules), then the rest and the
// nodes' addresses.
func TestDNSPathFollowsRules(t *testing.T) {
	sets, _ := filepath.Abs(filepath.Join("..", "..", "build", "bin", "config", "rule-set"))
	if _, err := os.Stat(filepath.Join(sets, ChinaIPs+".srs")); err != nil {
		t.Skip("rule-sets not downloaded: " + sets)
	}
	p := &store.Profile{ID: 1, Name: "node", Type: "http", Outbound: map[string]any{"type": "http", "server": "127.0.0.1", "server_port": 1}}
	kinds := func(steps []DNSStep) (out []string) {
		for _, st := range steps {
			out = append(out, st.Kind+":"+st.Server)
		}
		return out
	}

	t.Run("rule mode, FakeIP, overrides", func(t *testing.T) {
		s := store.DefaultSettings()
		s.RouteMode = "rule"
		s.TunEnabled, s.TunFakeIP = true, true
		s.DNSOverrides = []store.DNSOverride{
			{Domains: []string{"corp.example"}, Server: "10.0.0.53"},
			{Domains: []string{"nas.example"}, IPs: []string{"192.168.1.2"}},
		}
		var steps []DNSStep
		cfg, err := Build(Input{Settings: s, Node: p, RuleSetDir: sets, DNSTrace: &steps})
		if err != nil {
			t.Fatal(err)
		}
		rules := cfg["dns"].(map[string]any)["rules"].([]any)
		smart := 0
		for _, st := range steps {
			if st.Kind == "smart" {
				smart++
			}
		}
		// final and node are not rules; smart is two
		if want := len(steps) - 2 + smart; len(rules) != want {
			t.Fatalf("%d rules, %d steps: %v\n%v", len(rules), len(steps), kinds(steps), rules)
		}
		k := kinds(steps)
		t.Logf("%v", k)
		if k[0] != "hosts:hosts" || k[1] != "override:override" {
			t.Errorf("overrides not first: %v", k)
		}
		if k[len(k)-2] != "final:remote" || k[len(k)-1] != "node:direct" {
			t.Errorf("does not end with the rest and the nodes: %v", k)
		}
		if !steps[len(steps)-2].OtherTypes || !steps[len(steps)-2].Proxy {
			t.Errorf("the rest with FakeIP: %+v", steps[len(steps)-2])
		}
		if steps[1].Addr != "10.0.0.53" {
			t.Errorf("override address: %+v", steps[1])
		}
	})

	t.Run("direct mode", func(t *testing.T) {
		s := store.DefaultSettings()
		s.RouteMode = "direct"
		var steps []DNSStep
		if _, err := Build(Input{Settings: s, RuleSetDir: sets, DNSTrace: &steps}); err != nil {
			t.Fatal(err)
		}
		if k := kinds(steps); len(k) != 2 || k[0] != "final:direct" || k[1] != "node:direct" {
			t.Errorf("direct mode: %v", k)
		}
	})
}
