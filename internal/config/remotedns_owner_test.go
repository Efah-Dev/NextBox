package config

import (
	"testing"

	"nextbox/internal/store"
)

// The remote DNS is the one of what the connection uses (NB-08): with a
// policy group in use, the own DNS of the subscription all its members come
// from, and the DNS of the settings when they come from several. Up to
// 3.1.1 it was the selected node's subscription's, though that node carried
// nothing: here the group's names were asked of subscription 1's DNS.
func TestRemoteDNSFollowsPolicyGroup(t *testing.T) {
	nodes := sampleProfiles(t)
	a, b, b2, c := nodes[0], nodes[3], nodes[4], nodes[5]
	a.GroupID, b.GroupID, b2.GroupID, c.GroupID = 1, 2, 2, 3
	gd := map[int64]store.GroupDNS{1: {Remote: "192.0.2.11"}, 2: {Remote: "192.0.2.22"}}
	s := store.DefaultSettings()
	s.RouteMode = "global"
	s.RemoteDNS = "192.0.2.99"
	group := func(id int64, members ...store.Profile) PolicyInput {
		return PolicyInput{Policy: store.Policy{ID: id, Name: "g", Mode: store.PolicySelect}, Members: members}
	}
	// a member the config cannot use (a chain without members): the group is left out
	broken := store.Profile{ID: 90, GroupID: 2, Name: "broken", Type: store.TypeChain}
	cases := []struct {
		name   string
		policy PolicyInput
		main   int64
		group  int64  // whose DNS it is, 0 for the settings'
		remote string // dns-remote's address
	}{
		{"the node", group(300, b), 0, 1, "192.0.2.11"},
		{"a group of another subscription", group(300, b, b2), 300, 2, "192.0.2.22"},
		{"a group of several subscriptions", group(300, a, b), 300, 0, "192.0.2.99"},
		{"a group of a subscription without a DNS", group(300, c), 300, 0, "192.0.2.99"},
		{"a group that is not there", group(300, b), 301, 1, "192.0.2.11"},
		{"a group nothing of which can be used", group(300, broken), 300, 1, "192.0.2.11"},
	}
	var cfgs []map[string]any
	for _, c := range cases {
		var trace []DNSStep
		in := Input{Settings: s, Node: &a, ClashAPI: "127.0.0.1:9090", Secret: "x",
			Policies: []PolicyInput{c.policy}, Main: c.main, GroupDNS: gd, DNSTrace: &trace}
		cfg, err := Build(in)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		cfgs = append(cfgs, cfg)
		dns := cfg["dns"].(map[string]any)
		remote, global := "", ""
		for _, sv := range dns["servers"].([]any) {
			switch m := sv.(map[string]any); m["tag"] {
			case TagDNSRemote:
				remote, _ = m["server"].(string)
			case TagDNSRouting:
				global, _ = m["server"].(string)
			}
		}
		if remote != c.remote {
			t.Errorf("%s: the remote DNS is %q, want %q", c.name, remote, c.remote)
		}
		// a subscription's own DNS still falls back on the one of the settings
		if own := c.remote != s.RemoteDNS; own != (global == s.RemoteDNS) {
			t.Errorf("%s: the DNS of the settings beside it: %q", c.name, global)
		}
		// the query path names the same server
		for _, st := range trace {
			if st.Kind == "final" && (st.Addr != c.remote || st.Sub != (c.remote != s.RemoteDNS)) {
				t.Errorf("%s: the query path ends at %+v", c.name, st)
			}
		}
		// what the apps compare before switching without a restart; a group
		// that cannot be used is not in the running config, and is never
		// switched to
		if c.name != "a group nothing of which can be used" {
			if got := in.RemoteDNSGroup(c.main, a.GroupID); got != c.group {
				t.Errorf("%s: RemoteDNSGroup is %d, want %d", c.name, got, c.group)
			}
		}
	}
	// back to the node, or on to a node of another subscription
	in := Input{Node: &a, Policies: []PolicyInput{group(300, b)}, Main: 300, GroupDNS: gd}
	if in.RemoteDNSGroup(0, 1) != 1 || in.RemoteDNSGroup(0, 2) != 2 || in.RemoteDNSGroup(0, 3) != 0 {
		t.Error("RemoteDNSGroup for a node")
	}
	bin := singBox(t)
	for _, cfg := range cfgs {
		check(t, bin, cfg)
	}
}
