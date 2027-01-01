package config

import (
	"encoding/json"
	"strings"
	"testing"

	"nextbox/internal/clash"
	"nextbox/internal/store"
)

// As Clash clients do: the subscription's hosts give its nodes' addresses,
// and the server it names resolves its node names when nothing else is set;
// the core accepts the config.
func TestSubscriptionHostsAndResolver(t *testing.T) {
	bin := singBox(t)
	ex, err := clash.Parse(`proxies:
  - {name: a, type: ss, server: a.node.example, port: 443, cipher: aes-128-gcm, password: x}
  - {name: b, type: ss, server: b.node.example, port: 443, cipher: aes-128-gcm, password: x}
hosts:
  A.node.example: 203.0.113.7
  '*.wild.example': 203.0.113.8
  other.example: [203.0.113.9]
dns:
  proxy-server-nameserver: [10.0.0.53]
proxy-groups:
  - {name: g, type: select, proxies: [a, b]}
`)
	if err != nil || ex == nil {
		t.Fatalf("parse: %v %v", ex, err)
	}
	hosts := clash.NodeHosts(ex, []string{"a.node.example", "b.node.example"})
	if len(hosts) != 1 || hosts["a.node.example"][0] != "203.0.113.7" {
		t.Fatalf("node hosts: %v", hosts)
	}
	g := store.Group{ID: 7, URL: "https://sub.example", SuggestedDNS: ex.SubDNS, NodeHosts: hosts}
	if g.AutoResolver() != "10.0.0.53" {
		t.Fatalf("auto resolver %q", g.AutoResolver())
	}
	off := g
	off.NoSubDNS = true
	if off.AutoResolver() != "" {
		t.Fatal("a subscription DNS turned off is used")
	}

	node := func(id int64, server string) store.Profile {
		return store.Profile{ID: id, GroupID: 7, Name: server, Type: "shadowsocks", Outbound: map[string]any{
			"type": "shadowsocks", "server": server, "server_port": 443, "method": "aes-128-gcm", "password": "x"}}
	}
	a, b := node(1, "a.node.example"), node(2, "b.node.example")
	gd := map[int64]store.GroupDNS{7: {Resolver: g.AutoResolver(), Hosts: g.NodeHosts}}
	cfg, err := Build(Input{Settings: store.DefaultSettings(), Node: &a, Nodes: []store.Profile{b}, GroupDNS: gd, SkipMissingRuleSets: true})
	if err != nil {
		t.Fatal(err)
	}
	resolver := map[string]string{}
	for _, o := range cfg["outbounds"].([]any) {
		ob := o.(map[string]any)
		if r, ok := ob["domain_resolver"].(string); ok {
			resolver[ob["server"].(string)] = r
		}
	}
	if resolver["a.node.example"] != subHostsTag(7) || resolver["b.node.example"] != subResolverTag(7) {
		t.Fatalf("resolvers: %v", resolver)
	}
	text, _ := json.Marshal(cfg["dns"])
	if !strings.Contains(string(text), `"a.node.example":["203.0.113.7"]`) {
		t.Fatalf("hosts server: %s", text)
	}
	if NodeResolver(nil, gd, "a.node.example", 7) != "subscription" {
		t.Error("NodeResolver misses the hosts")
	}
	check(t, bin, cfg)
}
