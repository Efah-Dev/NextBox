package config

import (
	"testing"

	"nextbox/internal/store"
)

// A node whose group has a front and a landing node is built as a chain:
// front first, the node, then the landing node, which carries the node's tag.
func TestExpandThroughFrontAndLanding(t *testing.T) {
	ss := func(server string) map[string]any {
		return map[string]any{"type": "shadowsocks", "server": server, "server_port": 8388, "method": "aes-128-gcm", "password": "x"}
	}
	nodes := map[int64]store.Profile{
		1: {ID: 1, GroupID: 10, Name: "front", Type: "shadowsocks", Outbound: ss("front.example")},
		2: {ID: 2, GroupID: 20, Name: "node", Type: "shadowsocks", Outbound: ss("node.example"), Front: 1, Landing: 3},
		3: {ID: 3, GroupID: 30, Name: "landing", Type: "shadowsocks", Outbound: ss("landing.example"), Front: 9},
	}
	member := func(id int64) (store.Profile, bool) { p, ok := nodes[id]; return p, ok }
	obs, groups, err := expand(nodes[2], "n", member, map[string]bool{})
	if err != nil || len(obs) != 3 {
		t.Fatalf("%v %v", obs, err)
	}
	want := []struct {
		server, tag, detour string
		group               int64
	}{{"front.example", "n / 1", "", 10}, {"node.example", "n / 2", "n / 1", 20}, {"landing.example", "n", "n / 2", 30}}
	for i, w := range want {
		detour, _ := obs[i]["detour"].(string)
		if obs[i]["server"] != w.server || obs[i]["tag"] != w.tag || detour != w.detour || groups[i] != w.group {
			t.Errorf("hop %d: %v (group %d), want %+v", i, obs[i], groups[i], w)
		}
	}
	// only a front node
	p := nodes[2]
	p.Landing = 0
	if obs, _, _ = expand(p, "n", member, nil); len(obs) != 2 || obs[1]["server"] != "node.example" || obs[1]["detour"] != "n / 1" {
		t.Errorf("front only: %v", obs)
	}
	// a front node that is gone: the node alone
	p.Front = 99
	if obs, _, _ = expand(p, "n", member, nil); len(obs) != 1 || obs[0]["detour"] != nil {
		t.Errorf("front gone: %v", obs)
	}
	// the landing node itself is dialed plainly, whatever its own group says
	if obs, _, _ = expand(nodes[1], "n", member, nil); len(obs) != 1 {
		t.Errorf("plain node: %v", obs)
	}
}
