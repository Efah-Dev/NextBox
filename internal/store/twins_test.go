package store

import (
	"slices"
	"testing"
)

// Nodes of one name (and, with duplicates kept, of one server) keep their
// IDs over updates of the subscription, each its own: a chain proxy and a
// rule that point at one of the twins stay with it.
func TestUpdateKeepsTwinsApart(t *testing.T) {
	s := open(t, t.TempDir())
	sub, _ := s.AddGroup(Group{Name: "sub", URL: "https://a.example/sub"})
	mine, _ := s.AddGroup(Group{Name: "mine"})
	list := func() []Profile {
		return []Profile{
			socks("HK", "1.1.1.1"), socks("HK", "1.1.1.1"), // the same node twice
			socks("JP", "2.2.2.2"), socks("JP", "3.3.3.3"), // one name, two servers
			socks("US", "4.4.4.4"),
		}
	}
	if err := s.ReplaceGroupProfiles(sub.ID, list(), true); err != nil {
		t.Fatal(err)
	}
	first := s.Profiles(sub.ID)
	ids := func(ps []Profile) []int64 {
		out := make([]int64, len(ps))
		for i, p := range ps {
			out[i] = p.ID
		}
		return out
	}
	if n := len(slices.Compact(slices.Sorted(slices.Values(ids(first))))); n != 5 {
		t.Fatalf("IDs not all different: %v", ids(first))
	}
	chain, _ := s.SaveProfile(Profile{GroupID: mine.ID, Name: "chain", Type: TypeChain, Chain: []int64{first[1].ID, first[3].ID}})
	s.SetSelected(first[1].ID)

	for round := 0; round < 3; round++ {
		if err := s.ReplaceGroupProfiles(sub.ID, list(), true); err != nil {
			t.Fatal(err)
		}
		if got := ids(s.Profiles(sub.ID)); !slices.Equal(got, ids(first)) {
			t.Fatalf("update %d: IDs %v, were %v", round+1, got, ids(first))
		}
	}
	if c, _ := s.Profile(chain.ID); !slices.Equal(c.Chain, []int64{first[1].ID, first[3].ID}) || s.SelectedID() != first[1].ID {
		t.Errorf("chain %v, selected %d", c.Chain, s.SelectedID())
	}

	// the subscription lists the two JP the other way round: each keeps the
	// ID that went with its server
	swapped := list()
	swapped[2], swapped[3] = swapped[3], swapped[2]
	s.SetLatency(first[3].ID, 42, "", 1, "url")
	if err := s.ReplaceGroupProfiles(sub.ID, swapped, false); err != nil {
		t.Fatal(err)
	}
	for _, p := range s.Profiles(sub.ID) {
		if p.ID == first[3].ID && (p.Outbound["server"] != "3.3.3.3" || p.Latency != 42) {
			t.Errorf("the node that had 3.3.3.3 is now %v (latency %d)", p.Outbound["server"], p.Latency)
		}
	}

	// one of the twins goes: the other keeps its ID, and a selection of the
	// one that went is dropped
	shorter := []Profile{socks("HK", "1.1.1.1"), socks("JP", "2.2.2.2"), socks("JP", "3.3.3.3"), socks("US", "4.4.4.4")}
	if err := s.ReplaceGroupProfiles(sub.ID, shorter, true); err != nil {
		t.Fatal(err)
	}
	left := ids(s.Profiles(sub.ID))
	if len(left) != 4 || !slices.Contains(left, first[0].ID) || slices.Contains(left, first[1].ID) || s.SelectedID() != 0 {
		t.Errorf("after one HK went: %v (were %v), selected %d", left, ids(first), s.SelectedID())
	}
}
