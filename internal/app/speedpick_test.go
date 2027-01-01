package app

import (
	"context"
	"testing"

	"nextbox/internal/autotest"
	"nextbox/internal/core"
	"nextbox/internal/store"
)

// An OpenVPN member the user fixed in an automatic policy group is never
// tested (the running core holds its one session), so it has no result: it
// stays fixed. Up to 3.1.1 having no result counted as a failed test, and
// after two rounds the group let go of it (NB-20). A member that is tested
// and fails twice is still let go.
func TestPinnedOpenVPNStaysPinned(t *testing.T) {
	a, _ := testApp(t)
	g, _ := a.store.AddGroup(store.Group{Name: "vps"})
	ovpn := store.Profile{Name: "ovpn", Type: "openvpn-client", Outbound: map[string]any{"type": "openvpn-client", "server": "vpn.example.com", "server_port": 1194}}
	nodes, err := a.store.AddProfiles(g.ID, []store.Profile{ovpn, vless("a", "a.example.com"), vless("b", "b.example.com")})
	if err != nil {
		t.Fatal(err)
	}
	proc := &core.Process{API: core.NewAPI("127.0.0.1:1", "x")}
	for _, c := range []struct {
		name   string
		pinned int64
		stays  bool
	}{
		{"openvpn", nodes[0].ID, true},
		{"tested and failed", nodes[1].ID, false},
	} {
		p, err := a.SavePolicy(store.Policy{Name: c.name, Match: store.PolicyManual, Members: []int64{nodes[0].ID, nodes[1].ID, nodes[2].ID}, Mode: store.PolicyFallback})
		if err != nil {
			t.Fatal(err)
		}
		if err := a.store.SetPolicyPinned(p.ID, c.pinned); err != nil {
			t.Fatal(err)
		}
		p, _ = a.store.Policy(p.ID)
		group := autotest.Group{Tag: c.name, Policy: p.ID, Fallback: true, Pinned: c.pinned,
			Members: map[int64]string{nodes[0].ID: "ovpn", nodes[1].ID: "a", nodes[2].ID: "b"}}
		// two rounds: the OpenVPN member has no result, the other one failed
		lat := map[int64]int{nodes[2].ID: 80}
		if c.pinned != nodes[0].ID {
			lat[c.pinned] = -1
		}
		for round := 1; round <= 2; round++ {
			kept := a.keepPinned(proc, context.Background(), p, group, c.pinned, lat)
			if now, _ := a.store.Policy(p.ID); now.IsPinned() != (c.stays || round == 1) || kept != now.IsPinned() {
				t.Errorf("%s, round %d: fixed member still there %v, keepPinned said %v", c.name, round, now.IsPinned(), kept)
			}
		}
	}
}
