package store

import "testing"

// The nodes of a group carry its front and landing nodes; the front and the
// landing node themselves, chain proxies and nodes that are gone do not.
func TestGroupFrontAndLanding(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g, _ := st.AddGroup(Group{Name: "g"})
	other, _ := st.AddGroup(Group{Name: "other"})
	ob := func(s string) map[string]any { return map[string]any{"type": "shadowsocks", "server": s} }
	a, _ := st.SaveProfile(Profile{GroupID: g.ID, Name: "a", Type: "shadowsocks", Outbound: ob("a")})
	b, _ := st.SaveProfile(Profile{GroupID: g.ID, Name: "b", Type: "shadowsocks", Outbound: ob("b")})
	f, _ := st.SaveProfile(Profile{GroupID: other.ID, Name: "f", Type: "shadowsocks", Outbound: ob("f")})
	chain, _ := st.SaveProfile(Profile{GroupID: g.ID, Name: "c", Type: TypeChain, Chain: []int64{a.ID, b.ID}})
	g.Front, g.Landing = f.ID, b.ID
	if err := st.UpdateGroup(g); err != nil {
		t.Fatal(err)
	}
	get := func(id int64) Profile { p, _ := st.Profile(id); return p }
	if p := get(a.ID); p.Front != f.ID || p.Landing != b.ID {
		t.Errorf("a: %d %d", p.Front, p.Landing)
	}
	if p := get(b.ID); p.Front != f.ID || p.Landing != 0 {
		t.Errorf("the landing node itself: %d %d", p.Front, p.Landing)
	}
	if p := get(f.ID); p.Front != 0 || p.Landing != 0 {
		t.Errorf("a node of another group: %d %d", p.Front, p.Landing)
	}
	if p := get(chain.ID); p.Front != 0 || p.Landing != 0 {
		t.Errorf("a chain proxy: %d %d", p.Front, p.Landing)
	}
	// never saved with the node
	p := get(a.ID)
	p.Name = "a2"
	if saved, _ := st.SaveProfile(p); saved.Front != 0 {
		t.Errorf("saved with the front node")
	}
	// the front node is deleted: the nodes are plain again
	st.DeleteProfiles([]int64{f.ID})
	if p := get(a.ID); p.Front != 0 || p.Landing != b.ID {
		t.Errorf("after deleting the front node: %d %d", p.Front, p.Landing)
	}
}
