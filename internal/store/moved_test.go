package store

import "testing"

// A node that got another name and another server at once is still the node
// the user knew when where it stands or its name and number say so; a node
// that merely took its place is a new one.
func TestRenamedAndMovedNode(t *testing.T) {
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
	update := func(list ...Profile) map[string]Profile {
		t.Helper()
		if err := s.ReplaceGroupProfiles(g.ID, list, false); err != nil {
			t.Fatal(err)
		}
		out := map[string]Profile{}
		for _, p := range s.Profiles(g.ID) {
			out[p.Name] = p
		}
		return out
	}
	first := update(at("香港 01", "a1.example.com"), at("香港 02", "a2.example.com"), at("日本 01", "b1.example.com"), at("美国 01", "c1.example.com"))
	s.SetFavorite([]int64{first["香港 02"].ID, first["日本 01"].ID, first["美国 01"].ID}, true)

	// as many nodes as before: 香港 02 has a new name and server where it stood;
	// 日本 01 keeps its number under a longer name; 美国 01 gave way to 英国 01
	second := update(at("香港 01", "a1.example.com"), at("香港 02 IEPL", "x2.example.com"), at("日本 01 东京", "y1.example.com"), at("英国 01", "z1.example.com"))
	if p := second["香港 02 IEPL"]; p.ID != first["香港 02"].ID || !p.Favorite || p.Gone {
		t.Errorf("the node in the same place: %+v, was id %d", p, first["香港 02"].ID)
	}
	if p := second["日本 01 东京"]; p.ID != first["日本 01"].ID || !p.Favorite {
		t.Errorf("the node of the same name and number: %+v, was id %d", p, first["日本 01"].ID)
	}
	if p := second["英国 01"]; p.ID == first["美国 01"].ID || p.Favorite {
		t.Errorf("another node in the place of one that left: %+v", p)
	}
	if p, ok := second["美国 01"]; !ok || !p.Gone || !p.Favorite {
		t.Errorf("the favourite that left: %+v (%v)", p, ok)
	}
	if len(second) != 5 {
		t.Errorf("%d nodes, want 5: %v", len(second), second)
	}

	// another number of nodes than before: only the name and the number count
	s.SetFavorite([]int64{second["香港 01"].ID}, true)
	third := update(at("新加坡 05", "n5.example.com"), at("香港 01 Premium", "p1.example.com"), at("香港 03", "p3.example.com"), at("日本 01 东京", "y1.example.com"))
	if p := third["香港 01 Premium"]; p.ID != second["香港 01"].ID || !p.Favorite {
		t.Errorf("the node of the same name and number, the list having changed: %+v, was id %d", p, second["香港 01"].ID)
	}
	if p := third["香港 03"]; p.ID == second["香港 02 IEPL"].ID || p.Favorite {
		t.Errorf("another number is another node: %+v", p)
	}

	// two that could be meant: neither is taken
	s2, _ := Open(t.TempDir())
	g2, _ := s2.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	if err := s2.ReplaceGroupProfiles(g2.ID, []Profile{at("Tokyo", "t.example.com"), at("Seoul", "s.example.com")}, false); err != nil {
		t.Fatal(err)
	}
	old := s2.Profiles(g2.ID)[0]
	if err := s2.ReplaceGroupProfiles(g2.ID, []Profile{at("Tokyo A", "ta.example.com"), at("Tokyo B", "tb.example.com"), at("Seoul", "s.example.com")}, false); err != nil {
		t.Fatal(err)
	}
	for _, p := range s2.Profiles(g2.ID) {
		if p.ID == old.ID && !p.Gone {
			t.Errorf("one of two candidates took the old node's id: %+v", p)
		}
	}
}

func TestAlikeNames(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"香港 01", "香港 01 IEPL", true},
		{"Tokyo 01", "JP Tokyo 1x", true},
		{"HK", "Hong Kong", true},
		{"美国", "英国", false},
		{"新加坡", "新西兰", false},
		{"US", "UK", false},
		{"Los Angeles", "Las Vegas", false},
		{"01", "02", false},
		{"A", "A", false}, // too short to tell
	} {
		if got := alikeNames(c.a, c.b); got != c.want {
			t.Errorf("alikeNames(%q, %q) = %v", c.a, c.b, got)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"HK 03", "HK 03 2x", true},
		{"HK 03", "HK 3", true},
		{"HK 03", "HK 13", false},
		{"Osaka", "Osaka 2", false},
		{"Osaka", "Osaka Premium", true},
	} {
		if got := sameNumber(c.a, c.b); got != c.want {
			t.Errorf("sameNumber(%q, %q) = %v", c.a, c.b, got)
		}
	}
}
