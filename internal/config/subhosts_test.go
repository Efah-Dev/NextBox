package config

import (
	"fmt"
	"testing"

	"nextbox/internal/store"
)

// Two subscriptions that give one server name different addresses each keep
// their own (NB-09): every subscription's hosts are a DNS server of its own.
// Up to 3.1.1 they shared one list by name, and the one loaded last answered
// for both. The fixed addresses of a DNS override stay in their own server
// and still come first.
func TestSubscriptionHostsApart(t *testing.T) {
	node := func(id, group int64, server string) store.Profile {
		return store.Profile{ID: id, GroupID: group, Name: fmt.Sprintf("n%d", id), Type: "shadowsocks", Outbound: map[string]any{
			"type": "shadowsocks", "server": server, "server_port": 443, "method": "aes-128-gcm", "password": "x"}}
	}
	a, b, c := node(1, 1, "example.com"), node(2, 2, "example.com"), node(3, 2, "fixed.example.com")
	gd := map[int64]store.GroupDNS{
		1: {Hosts: map[string][]string{"example.com": {"192.0.2.1"}}},
		2: {Hosts: map[string][]string{"example.com": {"192.0.2.2"}, "fixed.example.com": {"192.0.2.3"}}},
	}
	s := store.DefaultSettings()
	s.RouteMode = "global"
	s.DNSOverrides = []store.DNSOverride{{Domains: []string{"fixed.example.com"}, IPs: []string{"198.51.100.9"}}}
	// what answers each node's server name, and with what
	answers := func(cfg map[string]any, tag func(store.Profile) string) map[int64]string {
		hosts := map[string]map[string][]string{}
		for _, sv := range cfg["dns"].(map[string]any)["servers"].([]any) {
			if m := sv.(map[string]any); m["type"] == "hosts" {
				hosts[m["tag"].(string)], _ = m["predefined"].(map[string][]string)
			}
		}
		out := map[int64]string{}
		for _, n := range []store.Profile{a, b, c} {
			for _, o := range cfg["outbounds"].([]any) {
				if ob := o.(map[string]any); ob["tag"] == tag(n) {
					r, _ := ob["domain_resolver"].(string)
					out[n.ID] = fmt.Sprint(r, " ", hosts[r][ob["server"].(string)])
				}
			}
		}
		return out
	}
	want := map[int64]string{1: "dns-sub-hosts-1 [192.0.2.1]", 2: "dns-sub-hosts-2 [192.0.2.2]", 3: TagNodeHosts + " [198.51.100.9]"}
	var cfgs []map[string]any
	for _, order := range [][]store.Profile{{a, b, c}, {b, c, a}, {c, a, b}} {
		in := Input{Settings: s, Node: &order[0], Nodes: order[1:], ClashAPI: "127.0.0.1:9090", Secret: "x", GroupDNS: gd}
		cfg, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		_, tags, _ := in.Tags()
		got := answers(cfg, func(n store.Profile) string { return tags[n.ID] })
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("node %d first: %v, want %v", order[0].ID, got, want)
		}
		// the latency and speed tests look the names up the same way
		test, err := BuildTest(s, order, nil, gd, "127.0.0.1:9090", "x", 19094)
		if err != nil {
			t.Fatal(err)
		}
		if got := answers(test, func(n store.Profile) string { return TestTag(n.ID) }); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("test config, node %d first: %v, want %v", order[0].ID, got, want)
		}
		cfgs = append(cfgs, cfg, test)
	}
	bin := singBox(t)
	for _, cfg := range cfgs {
		check(t, bin, cfg)
	}
}
