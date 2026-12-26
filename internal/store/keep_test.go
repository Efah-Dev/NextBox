package store

import (
	"slices"
	"testing"
)

// What an update keeps of the nodes the subscription no longer lists:
// favourites always, and in a group that keeps what still works the nodes
// whose last test got through; the nodes of a link that could not be read
// stay untouched.
func TestUpdateKeeps(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://a.example/1", MoreURLs: []string{"https://a.example/2"}})
	node := func(name string, link int) Profile {
		return Profile{Name: name, Type: "trojan", Link: link, Outbound: map[string]any{"type": "trojan", "server": name + ".example", "server_port": 443, "password": "p"}}
	}
	names := func() []string {
		var out []string
		for _, p := range s.Profiles(g.ID) {
			n := p.Name
			if p.Favorite {
				n += "*"
			}
			if p.Gone {
				n += "?"
			}
			out = append(out, n)
		}
		return out
	}
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{node("a", 0), node("b", 0), node("c", 0), node("d", 1), node("e", 1)}, true); err != nil {
		t.Fatal(err)
	}
	all := s.Profiles(g.ID)
	s.SetFavorite([]int64{all[1].ID}, true)    // b
	s.SetLatency(all[2].ID, 80, "", 1, "url")  // c works
	s.SetLatency(all[0].ID, -1, "x", 1, "url") // a failed
	s.SetSelected(all[1].ID)

	// the subscription now lists only "a" and a new "f"; link 2 could not be read
	if err := s.ReplaceGroupProfilesExcept(g.ID, []Profile{node("a", 0), node("f", 0)}, true, map[int]bool{1: true}); err != nil {
		t.Fatal(err)
	}
	if got, want := names(), []string{"a", "b*?", "d", "e", "f"}; !slices.Equal(got, want) {
		t.Errorf("not keeping what works: %v, want %v", got, want)
	}
	if s.SelectedID() != all[1].ID {
		t.Error("the favourite in use is no longer the selected node")
	}
	// the same with a group that keeps what still works: "c" would have stayed
	s.ReplaceGroupProfiles(g.ID, []Profile{node("a", 0), node("b", 0), node("c", 0), node("d", 1), node("e", 1)}, true)
	if got := names(); slices.Contains(got, "b*?") || !slices.Contains(got, "b*") {
		t.Errorf("listed again, the favourite is still marked gone: %v", got)
	}
	for _, p := range s.Profiles(g.ID) {
		if p.Name == "c" {
			s.SetLatency(p.ID, 80, "", 1, "url")
		}
	}
	gg, _ := s.Group(g.ID)
	gg.KeepWorking = true
	s.UpdateGroup(gg)
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{node("a", 0)}, true); err != nil {
		t.Fatal(err)
	}
	if got, want := names(), []string{"a", "b*?", "c?"}; !slices.Equal(got, want) {
		t.Errorf("keeping what works: %v, want %v", got, want)
	}
	// favourites first
	s.SortGroup(g.ID, SortByFavorite, SortDesc)
	if got := names(); got[0] != "b*?" {
		t.Errorf("favourites first: %v", got)
	}
	if n := len(s.Favorites()); n != 1 {
		t.Errorf("favourites: %d", n)
	}
}
