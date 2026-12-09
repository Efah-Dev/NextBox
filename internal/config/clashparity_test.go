package config

import (
	"encoding/json"
	"strings"
	"testing"

	"nextbox/internal/clash"
	"nextbox/internal/link"
	"nextbox/internal/store"
)

// What Clash clients do with a subscription, and the core accepts all of it:
// a node with dialer-proxy (through a group) and a relay group become chains,
// a fallback policy group is a selector NextBox moves, the outbounds keep TCP
// alive, and rules by port, network and source address route.
func fmtTag(ob map[string]any) string { s, _ := ob["detour"].(string); return s }

func TestClashParity(t *testing.T) {
	bin := singBox(t)
	text := `proxies:
  - {name: relay-hk, type: ss, server: relay.example, port: 443, cipher: aes-128-gcm, password: x}
  - {name: exit-us, type: trojan, server: us.example, port: 443, password: x, dialer-proxy: 中转}
  - {name: plain, type: ss, server: 1.2.3.4, port: 443, cipher: aes-128-gcm, password: x}
  - {name: lost, type: ss, server: 1.2.3.5, port: 443, cipher: aes-128-gcm, password: x, dialer-proxy: nowhere}
proxy-groups:
  - {name: 中转, type: select, proxies: [relay-hk, plain]}
  - {name: 链, type: relay, proxies: [relay-hk, plain]}
  - {name: 备用, type: fallback, proxies: [plain, exit-us]}
rules:
  - DST-PORT,22,DIRECT
  - NETWORK,udp,DIRECT
  - SRC-IP-CIDR,192.168.1.0/24,DIRECT
  - DOMAIN-WILDCARD,*.cdn.example.com,DIRECT
  - PROCESS-PATH,C:\Program Files\Steam\steam.exe,DIRECT
`
	nodes, skipped, err := link.ParseContent(text)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*link.Node{}
	for _, n := range nodes {
		byName[n.Name] = n
	}
	if v := link.Via(byName["exit-us"].Outbound); v == nil || v["server"] != "relay.example" {
		t.Fatalf("dialer-proxy through a group: %v", v)
	}
	if hops := link.Hops(byName["链"].Outbound); len(hops) != 2 || hops[0]["server"] != "relay.example" || hops[1]["server"] != "1.2.3.4" {
		t.Fatalf("relay group: %v", hops)
	}
	if link.Via(byName["lost"].Outbound) != nil || len(skipped) != 1 || !strings.Contains(skipped[0], "nowhere") {
		t.Fatalf("unknown dialer-proxy: %v", skipped)
	}

	ex, _ := clash.Parse(text)
	kinds := map[string]string{}
	for _, r := range ex.Rules {
		kinds[r.Kind] = r.Value
	}
	if kinds["port"] != "22" || kinds["network"] != "udp" || kinds["srcip"] != "192.168.1.0/24" ||
		kinds["regex"] != `^.*\.cdn\.example\.com$` || kinds["process"] != "steam.exe" || len(ex.Skipped) != 0 {
		t.Fatalf("rules: %v, skipped %v", kinds, ex.Skipped)
	}

	var profiles []store.Profile
	for i, n := range nodes {
		b, _ := json.Marshal(n.Outbound)
		var ob map[string]any
		json.Unmarshal(b, &ob)
		profiles = append(profiles, store.Profile{ID: int64(i + 1), Name: n.Name, Type: n.Type(), Outbound: ob})
	}
	id := func(name string) int64 {
		for _, p := range profiles {
			if p.Name == name {
				return p.ID
			}
		}
		t.Fatalf("no %s", name)
		return 0
	}
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.Rules = []store.Rule{{Kind: store.KindSet, Name: "c", Target: store.TargetDirect, Items: []store.RuleItem{
		{Kind: "port", Values: []string{"22", "8000-9000"}}, {Kind: "network", Values: []string{"udp"}}, {Kind: "srcip", Values: []string{"192.168.1.0/24"}},
	}}}
	fb := store.Policy{ID: 9, Name: "备用", Match: store.PolicyManual, Members: []int64{id("plain"), id("exit-us")}, Mode: store.PolicyFallback}
	member := func(i int64) (store.Profile, bool) {
		for _, p := range profiles {
			if p.ID == i {
				return p, true
			}
		}
		return store.Profile{}, false
	}
	in := Input{Settings: s, Node: &profiles[id("exit-us")-1], Nodes: profiles, Member: member, SkipMissingRuleSets: true,
		Policies: []PolicyInput{{Policy: fb, Members: []store.Profile{profiles[id("plain")-1], profiles[id("exit-us")-1]}}}}
	cfg, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	text2, _ := json.Marshal(cfg)
	out := string(text2)
	if strings.Contains(out, link.ViaKey) {
		t.Error("the via key reaches the core")
	}
	for _, want := range []string{`"port":[22]`, `"port_range":["8000:9000"]`, `"network":["udp"]`, `"source_ip_cidr":["192.168.1.0/24"]`,
		`"tcp_keep_alive":"15s"`, `"tcp_keep_alive_interval":"30s"`} {
		if !strings.Contains(out, want) {
			t.Errorf("config lacks %s", want)
		}
	}
	// the exit dials through the relay
	byTag := map[string]map[string]any{}
	var exit map[string]any
	for _, o := range cfg["outbounds"].([]any) {
		ob := o.(map[string]any)
		byTag[ob["tag"].(string)] = ob
		if ob["server"] == "us.example" {
			exit = ob
		}
	}
	hop := byTag[fmtTag(exit)]
	if exit == nil || hop == nil || hop["server"] != "relay.example" || hop["detour"] != nil {
		t.Fatalf("chain: exit %v hop %v", exit, hop)
	}
	groups := AutoTestGroups(in, cfg)
	if len(groups) != 1 || !groups[0].Fallback || len(groups[0].Order) != 2 || groups[0].Order[0] != id("plain") {
		t.Fatalf("fallback group: %+v", groups)
	}
	check(t, bin, cfg)
}
