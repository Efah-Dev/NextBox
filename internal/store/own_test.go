package store

import "testing"

// A node the user adds to a subscription's group is theirs: an update of the
// subscription leaves it, its selection and its place after the
// subscription's own nodes. (Reported 2026-12-26: an imported profile was
// gone after the next update, while it was the node in use.)
func TestOwnNodesSurviveUpdate(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	if err != nil {
		t.Fatal(err)
	}
	node := func(name string) Profile {
		return Profile{Name: name, Type: "socks", Outbound: map[string]any{"type": "socks", "server": name + ".example.com", "server_port": 1080}}
	}
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{node("a"), node("b")}, false); err != nil {
		t.Fatal(err)
	}
	added, err := s.AddProfiles(g.ID, []Profile{node("mine")})
	if err != nil {
		t.Fatal(err)
	}
	made, err := s.SaveProfile(Profile{GroupID: g.ID, Name: "made", Type: "socks", Outbound: node("made").Outbound})
	if err != nil {
		t.Fatal(err)
	}
	if !added[0].Own || !made.Own {
		t.Fatalf("own not set: added %v, made %v", added[0].Own, made.Own)
	}
	s.SetSelected(added[0].ID)

	// an edit that does not send the mark back keeps it
	edited := made
	edited.Own = false
	edited.Name = "made 2"
	if got, err := s.SaveProfile(edited); err != nil || !got.Own {
		t.Fatalf("edit lost the mark: %v %v", got.Own, err)
	}

	// the update brings a and c: b goes, the user's two stay, unmarked as gone
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{node("a"), node("c")}, false); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range s.Profiles(g.ID) {
		names = append(names, p.Name)
		if p.Gone {
			t.Errorf("%s is marked gone", p.Name)
		}
		if own := p.Name == "mine" || p.Name == "made 2"; p.Own != own {
			t.Errorf("%s: own = %v", p.Name, p.Own)
		}
	}
	if got, want := len(names), 4; got != want || names[0] != "a" || names[1] != "c" || names[2] != "mine" || names[3] != "made 2" {
		t.Fatalf("after the update: %v", names)
	}
	if s.SelectedID() != added[0].ID {
		t.Errorf("the selection was lost")
	}

	// the subscription starts to list a node of the same type and name: it takes the place, as the subscription's
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{node("a"), node("mine")}, false); err != nil {
		t.Fatal(err)
	}
	for _, p := range s.Profiles(g.ID) {
		if p.Name == "mine" && (p.Own || p.ID != added[0].ID) {
			t.Errorf("mine: own %v, id %d (was %d)", p.Own, p.ID, added[0].ID)
		}
	}

	// a group that is no subscription marks nothing
	m, err := s.AddGroup(Group{Name: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.AddProfiles(m.ID, []Profile{node("x")}); got[0].Own {
		t.Errorf("a node of a manual group is marked own")
	}
}
