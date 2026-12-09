package config

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"nextbox/internal/ruleset"
	"nextbox/internal/store"
)

// The server names of the nodes: an override wins over the subscription's own
// resolver and is asked directly even when it goes through the proxy for the
// sites; fixed addresses come from a hosts server; a chain's hops each follow
// their own subscription; the latency test config does the same. The core
// accepts both configs.
func TestNodeDNS(t *testing.T) {
	bin := singBox(t)
	profiles := sampleProfiles(t)
	byID := map[int64]store.Profile{}
	for i := range profiles {
		profiles[i].Outbound = copyMap(profiles[i].Outbound)
		byID[profiles[i].ID] = profiles[i]
	}
	set := func(id, group int64, server string) store.Profile {
		p := byID[id]
		p.GroupID = group
		p.Outbound["server"] = server
		byID[id] = p
		return p
	}
	a := set(1, 7, "hk1.airport-a.com") // override (subscription 7 has a resolver too)
	b := set(2, 7, "jp1.other-a.net")   // subscription 7's resolver
	c := set(3, 8, "fixed.example")     // fixed address
	d := set(4, 8, "plain.example")     // nothing: the direct DNS
	chain := store.Profile{ID: 100, Name: "chain", Type: store.TypeChain, Chain: []int64{2, 4}}
	member := func(id int64) (store.Profile, bool) { p, ok := byID[id]; return p, ok }

	s := store.DefaultSettings()
	s.RouteMode = "global"
	s.DNSOverrides = []store.DNSOverride{
		{Domains: []string{"airport-a.com"}, Server: "dns.airport-a.com", ViaProxy: true},
		{Domains: []string{"fixed.example"}, IPs: []string{"203.0.113.9"}},
	}
	gd := map[int64]store.GroupDNS{7: {Resolver: "10.0.0.53"}}

	resolverOf := func(cfg map[string]any, tag string) string {
		for _, o := range cfg["outbounds"].([]any) {
			ob := o.(map[string]any)
			if ob["tag"] == tag {
				r, _ := ob["domain_resolver"].(string)
				return r
			}
		}
		t.Fatalf("no outbound %q", tag)
		return ""
	}
	cfg, err := Build(Input{Settings: s, Node: &a, Nodes: []store.Profile{b, c, d, chain}, Member: member, GroupDNS: gd, ClashAPI: "127.0.0.1:9090", Secret: "x"})
	if err != nil {
		t.Fatal(err)
	}
	_, tags, _ := Input{Node: &a, Nodes: []store.Profile{b, c, d, chain}}.Tags()
	for id, want := range map[int64]string{1: "dns-node-1", 2: "dns-sub-7", 3: TagNodeHosts, 4: ""} {
		if got := resolverOf(cfg, tags[id]); got != want {
			t.Errorf("node %d: resolver %q, want %q", id, got, want)
		}
	}
	// the chain: first hop from subscription 7, last from 8
	if got := resolverOf(cfg, tags[100]+" / 1"); got != "dns-sub-7" {
		t.Errorf("chain hop 1: resolver %q", got)
	}
	if got := resolverOf(cfg, tags[100]); got != "" {
		t.Errorf("chain hop 2: resolver %q", got)
	}
	j, _ := json.Marshal(cfg["dns"])
	text := string(j)
	if !strings.Contains(text, `"predefined":{"fixed.example":["203.0.113.9"]}`) {
		t.Errorf("no node hosts: %s", text)
	}
	for _, srv := range cfg["dns"].(map[string]any)["servers"].([]any) {
		if m := srv.(map[string]any); m["tag"] == "dns-node-1" && m["detour"] != nil {
			t.Errorf("node names asked through the proxy: %v", m)
		}
	}
	check(t, bin, cfg)

	test, err := BuildTest(s, []store.Profile{a, b, c, d}, member, gd, "127.0.0.1:9090", "x", 19093)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]string{1: "dns-node-1", 2: "dns-sub-7", 3: TagNodeHosts, 4: ""} {
		if got := resolverOf(test, TestTag(id)); got != want {
			t.Errorf("test config, node %d: resolver %q, want %q", id, got, want)
		}
	}
	check(t, bin, test)
}

// With a subscription's own remote DNS and "resolve with the remote DNS",
// the lookup before routing asks the global remote DNS, so a name the
// airport's DNS does not know still reaches the proxy.
func TestRoutingLookupKeepsGlobalRemote(t *testing.T) {
	bin := singBox(t)
	ruleDir := t.TempDir()
	for _, name := range []string{"geosite-cn", "geoip-cn", ForeignSites} {
		if err := ruleset.Install(name, filepath.Join(ruleDir, name+".srs")); err != nil {
			t.Fatal(err)
		}
	}
	node := sampleProfiles(t)[0]
	node.GroupID = 7
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.ResolveDNS = store.ResolveRemote
	for _, own := range []bool{false, true} {
		gd := map[int64]store.GroupDNS{}
		if own {
			gd[7] = store.GroupDNS{Remote: "https://dns.airport.example/dns-query"}
		}
		cfg, err := Build(Input{Settings: s, Node: &node, GroupDNS: gd, ClashAPI: "127.0.0.1:9090", Secret: "x", RuleSetDir: ruleDir})
		if err != nil {
			t.Fatal(err)
		}
		want := TagDNSRemote
		if own {
			want = TagDNSRouting
		}
		found := false
		for _, r := range cfg["route"].(map[string]any)["rules"].([]any) {
			if m := r.(map[string]any); m["action"] == "resolve" {
				found = true
				if m["server"] != want {
					t.Errorf("own=%v: routing lookup asks %v, want %s", own, m["server"], want)
				}
			}
		}
		if !found {
			t.Fatalf("own=%v: no lookup before routing", own)
		}
		if j, _ := json.Marshal(cfg["dns"]); own && !strings.Contains(string(j), `"server":"dns.airport.example"`) {
			t.Error("the subscription's remote DNS is gone")
		}
		check(t, bin, cfg)
	}
}

func TestNodeOverrideHits(t *testing.T) {
	list := []store.DNSOverride{
		{Domains: []string{"airport-a.com"}, Server: "10.0.0.53"},
		{Domains: []string{"hk1.airport-a.com"}, IPs: []string{"203.0.113.9"}}, // wins for its name
		{Domains: []string{"b.net"}, Server: "1.1.1.1", Disabled: true},
	}
	got := NodeOverrideHits(list, []string{"hk1.airport-a.com", "jp1.airport-a.com", "AIRPORT-A.com.", "x.b.net", "1.2.3.4", ""})
	if len(got[0]) != 2 || len(got[1]) != 1 || len(got[2]) != 0 {
		t.Fatal(got)
	}
}

func TestFailedLookup(t *testing.T) {
	for line, want := range map[string]string{
		"ERROR[0012] connection: open connection to x.com:443 using outbound/vless[HK 01]: lookup HK1.airport-a.com: exchange4: NXDOMAIN": "hk1.airport-a.com",
		"router: lookup cleanip.io: (exchange4: NXDOMAIN | exchange6: NXDOMAIN)":                                                          "cleanip.io",
		"dial tcp: lookup node.example on 10.0.0.1:53: no such host":                                                                      "node.example",
		"inbound/mixed[mixed-in]: inbound connection to example.com:443":                                                                  "",
	} {
		if got := FailedLookup(line); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

func copyMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// The lookup hint: only a subscription's node that the direct DNS looks up,
// once per subscription.
func TestLookupWatch(t *testing.T) {
	nodes := sampleProfiles(t)[:3]
	for i := range nodes {
		nodes[i].Outbound = copyMap(nodes[i].Outbound)
	}
	nodes[0].GroupID, nodes[0].Outbound["server"] = 7, "hk1.sub.example"
	nodes[1].GroupID, nodes[1].Outbound["server"] = 7, "jp1.sub.example"
	nodes[2].GroupID, nodes[2].Outbound["server"] = 9, "own.example" // not a subscription
	s := store.DefaultSettings()
	var w LookupWatch
	w.Reset(Input{Settings: s, Node: &nodes[0], Nodes: nodes[1:]}, map[int64]bool{7: true})
	line := func(h string) string { return "outbound/vless[x]: lookup " + h + ": exchange4: NXDOMAIN" }
	// the node in use: marked at once, the offer on the second failure
	f, ok := w.Failed(line("HK1.sub.example"))
	if !ok || f.Group != 7 || f.Host != "hk1.sub.example" || len(f.Nodes) != 1 || f.Nodes[0] != nodes[0].ID || f.Warn {
		t.Fatalf("first failure: %+v %v", f, ok)
	}
	if f, _ = w.Failed(line("hk1.sub.example")); !f.Warn || len(f.Nodes) != 0 {
		t.Fatalf("second failure: %+v", f)
	}
	if f, _ = w.Failed(line("hk1.sub.example")); f.Warn {
		t.Error("offered twice for one subscription")
	}
	// another node of the config (a policy group member): marked, no offer
	if f, _ = w.Failed(line("jp1.sub.example")); f.Warn || len(f.Nodes) != 1 || f.Nodes[0] != nodes[1].ID {
		t.Errorf("other node: %+v", f)
	}
	w.Failed(line("jp1.sub.example"))
	if f, _ = w.Failed(line("own.example")); f.Warn || len(f.Nodes) != 1 {
		t.Errorf("not a subscription: %+v", f)
	}
	if _, ok := w.Failed("outbound/vless[x]: lookup unknown.example: NXDOMAIN"); ok {
		t.Error("a name that is no node's")
	}
	// a policy group in use: no offer for any single member
	w.Reset(Input{Settings: s, Node: &nodes[0], Nodes: nodes[1:], Main: 3}, map[int64]bool{7: true})
	w.Failed(line("hk1.sub.example"))
	if f, _ = w.Failed(line("hk1.sub.example")); f.Warn {
		t.Error("offered for a policy group member")
	}
	// with the subscription's own resolver there is nothing to suggest
	w.Reset(Input{Settings: s, Node: &nodes[0], GroupDNS: map[int64]store.GroupDNS{7: {Resolver: "10.0.0.53"}}}, map[int64]bool{7: true})
	w.Failed(line("hk1.sub.example"))
	if f, _ = w.Failed(line("hk1.sub.example")); f.Warn {
		t.Error("offered though the subscription has its own DNS")
	}
}
