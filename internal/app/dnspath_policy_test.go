package app

import (
	"strings"
	"testing"

	"nextbox/internal/store"
)

// With only a policy group chosen (no node was ever selected), a connection
// starts with the group's first member and uses the remote DNS of its
// subscription. The DNS page shows that one, not the DNS of the settings.
func TestDNSPathWithOnlyAPolicyGroup(t *testing.T) {
	a, _ := testApp(t)
	g, _ := a.store.AddGroup(store.Group{Name: "sub"})
	nodes, err := a.store.AddProfiles(g.ID, []store.Profile{vless("a", "a.example.com"), vless("b", "b.example.com")})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.store.SetGroupDNS(g.ID, &store.GroupDNS{Remote: "192.0.2.22"}); err != nil {
		t.Fatal(err)
	}
	p, err := a.store.SavePolicy(store.Policy{Name: "both", Match: store.PolicyManual, Members: []int64{nodes[0].ID, nodes[1].ID}, Mode: store.PolicySelect})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.store.SetSelectedPolicy(p.ID); err != nil {
		t.Fatal(err)
	}
	if a.store.SelectedID() != 0 || a.store.SelectedPolicy() != p.ID {
		t.Fatalf("selected node %d, policy group %d", a.store.SelectedID(), a.store.SelectedPolicy())
	}
	remote := func() string {
		steps, err := a.DNSPath(a.store.Settings())
		if err != nil {
			t.Fatal(err)
		}
		var addrs []string
		for _, s := range steps {
			if s.Server == "remote" {
				addrs = append(addrs, s.Addr)
			}
		}
		return strings.Join(addrs, " ")
	}
	if got := remote(); !strings.Contains(got, "192.0.2.22") {
		t.Errorf("the remote DNS of the page: %q, the connection uses the subscription's 192.0.2.22", got)
	}
	// without the policy group: the DNS of the settings
	a.store.SetSelectedPolicy(0)
	if got := remote(); strings.Contains(got, "192.0.2.22") {
		t.Errorf("no node and no policy group: %q", got)
	}
}
