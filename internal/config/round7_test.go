package config

import (
	"encoding/json"
	"runtime"
	"slices"
	"strings"
	"testing"

	"nextbox/internal/store"
)

func TestTelegramRuleHasAddresses(t *testing.T) {
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.Rules = append(s.Rules, store.Rule{Kind: "geosite", Values: []string{"telegram"}, Target: store.TargetProxy})
	var found bool
	for _, e := range Entries(s) {
		if slices.Contains(e.sets, "geosite-telegram") {
			found = true
			if !slices.Contains(e.cidr, "149.154.160.0/20") || !e.hasIP() {
				t.Fatalf("telegram rule without its addresses: %v", e.cidr)
			}
			b, _ := json.Marshal(e.routeRule())
			if !strings.Contains(string(b), "91.108.4.0/22") {
				t.Fatalf("route rule: %s", b)
			}
		}
	}
	if !found {
		t.Fatal("no telegram entry")
	}
}

// Telegram's apps reach its servers by address: wherever the telegram site
// list is named — a rule set, a rule set made from a subscription's Clash
// rules — the step must also match Telegram's address ranges, all of them.
func TestTelegramAddressesEverywhere(t *testing.T) {
	// the list as Telegram publishes it (core.telegram.org/resources/cidr.txt, read 2026-12-19)
	official := []string{
		"91.108.56.0/22", "91.108.4.0/22", "91.108.8.0/22", "91.108.16.0/22", "91.108.12.0/22", "149.154.160.0/20",
		"91.105.192.0/23", "91.108.20.0/22", "185.76.151.0/24",
		"2001:b28:f23d::/48", "2001:b28:f23f::/48", "2001:67c:4e8::/48", "2001:b28:f23c::/48", "2a0a:f280::/32",
	}
	if len(TelegramCIDRs) != len(official) {
		t.Errorf("%d ranges, Telegram's list has %d", len(TelegramCIDRs), len(official))
	}
	for _, c := range official {
		if !slices.Contains(TelegramCIDRs, c) {
			t.Errorf("%s is missing", c)
		}
	}
	for name, rule := range map[string]store.Rule{
		"rule set":             {Kind: store.KindSet, Name: "im", Target: store.TargetProxy, Items: []store.RuleItem{{Kind: "suffix", Values: []string{"example.org"}}, {Kind: "geosite", Values: []string{"telegram"}}}},
		"subscription's rules": {Kind: store.KindSet, Name: "sub", From: 7, Target: store.TargetDirect, Items: []store.RuleItem{{Kind: "geosite", Values: []string{"google", "telegram"}}}},
		"with other sites":     {Kind: "geosite", Values: []string{"youtube", "telegram"}, Target: store.TargetProxy},
	} {
		s := store.DefaultSettings()
		s.RouteMode = "rule"
		s.Rules = append([]store.Rule{rule}, s.Rules...)
		var entry *Entry
		for _, e := range Entries(s) {
			if slices.Contains(e.sets, "geosite-telegram") {
				entry = &e
				break
			}
		}
		if entry == nil {
			t.Errorf("%s: no step names the telegram list", name)
			continue
		}
		for _, c := range official {
			if !slices.Contains(entry.cidr, c) {
				t.Errorf("%s: %s is not matched", name, c)
			}
		}
		// once each: a rule that already lists a range must not get it twice
		if n := len(entry.cidr); n != len(official) {
			t.Errorf("%s: %d ranges in the step, want %d", name, n, len(official))
		}
	}
	// a rule that brings the ranges itself (as the Android app's add-rule sheet did) keeps one copy
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.Rules = append([]store.Rule{{Kind: store.KindSet, Name: "tg", Target: store.TargetProxy, Items: []store.RuleItem{{Kind: "geosite", Values: []string{"telegram"}}, {Kind: "cidr", Values: []string{"149.154.160.0/20", "91.108.4.0/22"}}}}}, s.Rules...)
	for _, e := range Entries(s) {
		if slices.Contains(e.sets, "geosite-telegram") {
			seen := map[string]int{}
			for _, c := range e.cidr {
				seen[c]++
			}
			for c, n := range seen {
				if n > 1 {
					t.Errorf("%s is in the step %d times", c, n)
				}
			}
		}
	}
}

func TestSceneOnlySomeServices(t *testing.T) {
	ai, _ := sceneDef("ai")
	if got := ai.SetsFor([]string{"claude"}); !slices.Equal(got, []string{"geosite-anthropic"}) {
		t.Fatalf("claude only = %v", got)
	}
	if got := ai.SetsFor(nil); !slices.Equal(got, ai.Sets) {
		t.Fatalf("none picked = %v", got)
	}
	all := []string{}
	for _, sv := range ai.Services {
		all = append(all, sv.ID)
	}
	if got := ai.SetsFor(all); !slices.Equal(got, ai.Sets) {
		t.Fatalf("all picked = %v", got)
	}
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	for i := range s.Scenes {
		if s.Scenes[i].ID == "ai" {
			s.Scenes[i].Enabled = true
			s.Scenes[i].Only = []string{"claude", "chatgpt"}
		}
	}
	for _, e := range Entries(s) {
		if e.Scene == "ai" && !slices.Equal(e.sets, []string{"geosite-openai", "geosite-anthropic"}) {
			t.Fatalf("ai scene sets = %v", e.sets)
		}
	}
}

// A member the user fixed in a latency group: the group is a selector that
// starts with it, and the clock knows the pin; a pin on a node that is not
// loaded leaves the group a urltest.
func TestPinnedPolicyMember(t *testing.T) {
	bin := singBox(t)
	nodes := sampleProfiles(t)
	s := store.DefaultSettings()
	s.RouteMode = "global"
	pinned := store.Policy{ID: 300, Name: "延迟", Mode: store.PolicyAuto, Pinned: nodes[4].ID}
	gone := store.Policy{ID: 301, Name: "固定的不在", Mode: store.PolicyAuto, Pinned: 9999}
	in := Input{
		Settings: s, Node: &nodes[0], ClashAPI: "127.0.0.1:9090", Secret: "x", SkipMissingRuleSets: true,
		Policies: []PolicyInput{
			{Policy: pinned, Members: []store.Profile{nodes[1], nodes[4]}},
			{Policy: gone, Members: []store.Profile{nodes[1], nodes[4]}},
		},
		Main: pinned.ID,
	}
	cfg, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, cfg)
	_, ntags, ptags := in.Tags()
	obs := map[string]map[string]any{}
	for _, o := range cfg["outbounds"].([]any) {
		m := o.(map[string]any)
		obs[m["tag"].(string)] = m
	}
	if ob := obs[ptags[pinned.ID]]; ob["type"] != "selector" || ob["default"] != ntags[nodes[4].ID] {
		t.Fatalf("pinned group: %v", ob)
	}
	if ob := obs[ptags[gone.ID]]; ob["type"] != "urltest" {
		t.Fatalf("group pinned to a missing node: %v", ob)
	}
	groups := AutoTestGroups(in, cfg)
	if g := groups[0]; g.Pinned != nodes[4].ID || !g.Picked() || len(g.Members) != 2 {
		t.Fatalf("pinned clock group: %+v", g)
	}
	if g := groups[1]; g.Pinned != 0 || g.Picked() {
		t.Fatalf("missing pin clock group: %+v", g)
	}
}

// Without TUN the core leaves the adapter to the system's routes; a node
// bound to an adapter dials through it, one this computer lacks is reported.
func TestNodeInterface(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("adapters are a Windows feature")
	}
	bin := singBox(t)
	old := interfaceExists
	interfaceExists = func(name string) bool { return name == "以太网 B" }
	defer func() { interfaceExists = old }()
	nodes := sampleProfiles(t)
	nodes[0].Interface = "以太网 B"
	nodes[1].Interface = "拔掉的网卡"
	s := store.DefaultSettings()
	s.RouteMode = "global"
	var missing []string
	in := Input{Settings: s, Node: &nodes[0], Nodes: nodes[:2], ClashAPI: "127.0.0.1:9090", Secret: "x", SkipMissingRuleSets: true, MissingNIC: &missing}
	cfg, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if v := cfg["route"].(map[string]any)["auto_detect_interface"]; v != false {
		t.Fatalf("system proxy binds to the default adapter: %v", v)
	}
	_, ntags, _ := in.Tags()
	for _, o := range cfg["outbounds"].([]any) {
		m := o.(map[string]any)
		switch m["tag"] {
		case ntags[nodes[0].ID]:
			if m["bind_interface"] != "以太网 B" {
				t.Fatalf("bound node: %v", m)
			}
		case ntags[nodes[1].ID]:
			if _, ok := m["bind_interface"]; ok {
				t.Fatalf("node of a missing adapter is bound: %v", m)
			}
		}
	}
	if !slices.Equal(missing, []string{nodes[1].Name}) {
		t.Fatalf("missing: %v", missing)
	}
	s.TunEnabled = true
	in.Settings = s
	cfg, err = Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if v := cfg["route"].(map[string]any)["auto_detect_interface"]; v != true {
		t.Fatalf("TUN without the default adapter: %v", v)
	}
	_ = bin
}
