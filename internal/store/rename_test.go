package store

import "testing"

// The subscription gives a node another name: it is the same node (the same
// server and account), so it keeps its ID, its star and the selection, and
// no copy "no longer in the subscription" stays behind.
func TestRenamedNodeKeepsItsPlace(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	if err != nil {
		t.Fatal(err)
	}
	at := func(name, host string) Profile {
		return Profile{Name: name, Type: "socks", Outbound: map[string]any{"type": "socks", "server": host, "server_port": 1080}}
	}
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{at("Tokyo 01", "a.example.com"), at("Osaka", "b.example.com"), at("Seoul", "c.example.com")}, false); err != nil {
		t.Fatal(err)
	}
	before := s.Profiles(g.ID)
	s.SetFavorite([]int64{before[0].ID, before[2].ID}, true)
	s.SetSelected(before[0].ID)

	// Tokyo gets a new name; Osaka a new name and a new server (another node); Seoul is gone
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{at("JP Tokyo 1x", "a.example.com"), at("Osaka 2", "z.example.com")}, false); err != nil {
		t.Fatal(err)
	}
	after := s.Profiles(g.ID)
	if len(after) != 3 {
		t.Fatalf("%d nodes: %+v", len(after), after)
	}
	tokyo := after[0]
	if tokyo.Name != "JP Tokyo 1x" || tokyo.ID != before[0].ID || !tokyo.Favorite || tokyo.Gone || s.SelectedID() != tokyo.ID {
		t.Errorf("the renamed node: %+v (selected %d)", tokyo, s.SelectedID())
	}
	if after[1].Name != "Osaka 2" || after[1].ID == before[1].ID || after[1].Favorite {
		t.Errorf("another server under a new name is a new node: %+v", after[1])
	}
	if after[2].Name != "Seoul" || !after[2].Gone || !after[2].Favorite {
		t.Errorf("the favourite the subscription dropped: %+v", after[2])
	}

	// two nodes of one server swap nothing: each keeps its own by name first
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{at("A", "twin.example.com"), at("B", "twin.example.com")}, false); err != nil {
		t.Fatal(err)
	}
	twins := s.Profiles(g.ID)
	idA, idB := twins[0].ID, twins[1].ID
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{at("B", "twin.example.com"), at("A2", "twin.example.com")}, false); err != nil {
		t.Fatal(err)
	}
	for _, p := range s.Profiles(g.ID) {
		if (p.Name == "B" && p.ID != idB) || (p.Name == "A2" && p.ID != idA) {
			t.Errorf("%s has id %d (A was %d, B was %d)", p.Name, p.ID, idA, idB)
		}
	}
}
