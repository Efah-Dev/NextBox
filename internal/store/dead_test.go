package store

import "testing"

func TestDeleteDeadAndExclude(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	if err != nil {
		t.Fatal(err)
	}
	mk := func(name string) Profile {
		return Profile{Name: name, Type: "vless", Outbound: map[string]any{"type": "vless", "server": name + ".example", "server_port": 443}}
	}
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{mk("a"), mk("b"), mk("c")}, false); err != nil {
		t.Fatal(err)
	}
	ps := s.Profiles(g.ID)
	s.SetLatency(ps[0].ID, -1, "timeout", 1, "url")
	s.SetLatency(ps[1].ID, 80, "", 1, "url")
	dead, untested := s.Dead(g.ID)
	if len(dead) != 1 || dead[0].Name != "a" || untested != 1 {
		t.Fatalf("dead %v untested %d", dead, untested)
	}
	n, err := s.DeleteDead(g.ID, true)
	if err != nil || n != 1 || len(s.Profiles(g.ID)) != 2 {
		t.Fatalf("deleted %d: %v", n, err)
	}
	// the update leaves it out
	s.ReplaceGroupProfiles(g.ID, []Profile{mk("a"), mk("b"), mk("c")}, true)
	if len(s.Profiles(g.ID)) != 2 {
		t.Fatalf("excluded node came back: %d", len(s.Profiles(g.ID)))
	}
	s.ClearExcluded(g.ID)
	s.ReplaceGroupProfiles(g.ID, []Profile{mk("a"), mk("b"), mk("c")}, true)
	if len(s.Profiles(g.ID)) != 3 {
		t.Fatal("not back after clearing")
	}
}
