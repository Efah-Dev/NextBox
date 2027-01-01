package config

import (
	"slices"
	"testing"

	"nextbox/internal/store"
)

// A WireGuard (WARP), MASQUE or OpenVPN node is an endpoint in the config,
// not an outbound; as a member of an automatic policy group it is tested and
// can be the member the user fixed like any other (NB-20). Up to 3.1.1 the
// clock only saw the outbounds: such a member was never tested, and a group
// fixed on one was treated as not fixed and moved off it.
func TestAutoTestGroupsSeeEndpoints(t *testing.T) {
	nodes := sampleProfiles(t)
	wg := store.Profile{ID: 50, Name: "wg", Type: "wireguard", Outbound: map[string]any{
		"type": "wireguard", "address": []any{"10.2.0.2/32"}, "private_key": "eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=",
		"peers": []any{map[string]any{"address": "198.51.100.1", "port": 51820, "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo="}},
	}}
	s := store.DefaultSettings()
	s.RouteMode = "global"
	var cfgs []map[string]any
	for _, mode := range []string{store.PolicyFallback, store.PolicySpeed, store.PolicyAuto} {
		pinned := store.Policy{ID: 400, Name: "pinned", Mode: mode, Pinned: wg.ID}
		free := store.Policy{ID: 401, Name: "free", Mode: mode}
		only := store.Policy{ID: 402, Name: "only", Mode: mode}
		in := Input{Settings: s, Node: &nodes[0], ClashAPI: "127.0.0.1:9090", Secret: "x", SkipMissingRuleSets: true,
			Policies: []PolicyInput{
				{Policy: pinned, Members: []store.Profile{nodes[1], wg}},
				{Policy: free, Members: []store.Profile{wg, nodes[1]}},
				{Policy: only, Members: []store.Profile{wg}},
			}, Main: pinned.ID}
		cfg, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		cfgs = append(cfgs, cfg)
		if eps, _ := cfg["endpoints"].([]any); len(eps) != 1 {
			t.Fatalf("%s: the WireGuard node is not an endpoint: %v", mode, cfg["endpoints"])
		}
		groups := AutoTestGroups(in, cfg)
		if len(groups) != 3 {
			t.Fatalf("%s: groups %+v", mode, groups)
		}
		_, ntags, _ := in.Tags()
		// fixed on the endpoint: NextBox picks, and knows which member is fixed
		if g := groups[0]; g.Pinned != wg.ID || g.Members[wg.ID] != ntags[wg.ID] || !slices.Equal(g.Order, []int64{nodes[1].ID, wg.ID}) {
			t.Errorf("%s: the group fixed on the endpoint: %+v", mode, g)
		}
		// not fixed: a group NextBox picks the member of lists the endpoint too
		// (a latency group is the core's own urltest and has no list here)
		for _, g := range groups[1:] {
			if !g.Picked() {
				continue
			}
			if g.Members[wg.ID] != ntags[wg.ID] || !slices.Contains(g.Order, wg.ID) {
				t.Errorf("%s: group %q does not list the endpoint: %+v", mode, g.Tag, g)
			}
		}
	}
	bin := singBox(t)
	for _, cfg := range cfgs {
		check(t, bin, cfg)
	}
}
