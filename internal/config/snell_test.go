package config

import (
	"testing"

	"nextbox/internal/link"
	"nextbox/internal/store"
)

// Snell nodes of v4 (also v5 servers) and v6, as the subscription parser
// writes them: the core accepts them in the main and the test config.
func TestSnellAccepted(t *testing.T) {
	bin := singBox(t)
	nodes, _, err := link.ParseContent("proxies:\n" +
		"  - {name: v4, type: snell, server: a.example, port: 443, psk: secretkey01, version: 4, obfs-opts: {mode: http, host: bing.com}}\n" +
		"  - {name: v5, type: snell, server: b.example, port: 443, psk: secretkey02, version: 5}\n" +
		"  - {name: v6, type: snell, server: c.example, port: 443, psk: secretkey03-long, version: 6}\n")
	if err != nil || len(nodes) != 3 {
		t.Fatal(len(nodes), err)
	}
	var ps []store.Profile
	for i, n := range nodes {
		ps = append(ps, store.Profile{ID: int64(i + 1), Name: n.Name, Type: "snell", Outbound: n.Outbound})
	}
	s := store.DefaultSettings()
	s.RouteMode = "global"
	cfg, err := Build(Input{Settings: s, Node: &ps[0], Nodes: ps[1:], ClashAPI: "127.0.0.1:9090", Secret: "x"})
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, cfg)
	test, err := BuildTest(s, ps, nil, nil, "127.0.0.1:9090", "x", 19094)
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, test)
}
