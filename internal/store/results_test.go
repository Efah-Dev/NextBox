package store

import "testing"

// Latency and download speed results stay with a node: saved, kept through a
// subscription update of an unchanged node, and gone only when cleared.
func TestTestResults(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	g, err := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]any{"type": "vless", "server": "a.example", "server_port": 443}
	// (brought by the subscription: a node the user added is not the update's
	// to move to another server, see TestOwnNodeKeepsItsServer)
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{{Name: "A", Type: "vless", Outbound: out}, {Name: "B", Type: "vless", Outbound: map[string]any{"type": "vless", "server": "b.example", "server_port": 443}}}, false); err != nil {
		t.Fatal(err)
	}
	added := s.Profiles(g.ID)
	a, b := added[0].ID, added[1].ID
	s.SetLatency(a, 90, "", 100, "url")
	s.SetSpeed(a, 5<<20, "", "", 200)
	s.SetSpeed(b, 0, "timeout", "", 200)
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	s = open(t, dir) // saved
	if p, _ := s.Profile(a); p.Speed != 5<<20 || p.SpeedAt != 200 || p.Latency != 90 {
		t.Fatalf("not saved: %+v", p)
	}

	// an update: A unchanged keeps its results, B moved to another server loses them
	moved := map[string]any{"type": "vless", "server": "c.example", "server_port": 443}
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{{Name: "A", Type: "vless", Outbound: out}, {Name: "B", Type: "vless", Outbound: moved}}, true); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Profile(a); p.Speed != 5<<20 || p.Latency != 90 || p.LatencyKind != "url" {
		t.Errorf("unchanged node lost its results: %+v", p)
	}
	if p, _ := s.Profile(b); p.SpeedError != "" || p.SpeedAt != 0 {
		t.Errorf("moved node kept its results: %+v", p)
	}

	// clearing the speed leaves the latency
	if n, err := s.ClearResults([]int64{a, b}, false, true); err != nil || n != 1 {
		t.Fatalf("clear speed: %d %v", n, err)
	}
	if p, _ := s.Profile(a); p.Speed != 0 || p.SpeedAt != 0 || p.Latency != 90 {
		t.Errorf("clear speed: %+v", p)
	}
	if n, _ := s.ClearResults([]int64{a}, true, false); n != 1 {
		t.Errorf("clear latency: %d", n)
	}
	if p, _ := open(t, dir).Profile(a); p.Latency != 0 || p.TestedAt != 0 {
		t.Errorf("cleared latency not saved: %+v", p)
	}
}

// Test results travel in backups (ExportData → ImportData), merged or replacing.
func TestTestResultsInBackup(t *testing.T) {
	src := open(t, t.TempDir())
	g, _ := src.AddGroup(Group{Name: "mine"})
	added, err := src.AddProfiles(g.ID, []Profile{{Name: "A", Type: "vless", Outbound: map[string]any{"type": "vless", "server": "a.example", "server_port": 443}}})
	if err != nil {
		t.Fatal(err)
	}
	src.SetLatency(added[0].ID, 88, "", 100, "url")
	src.SetSpeed(added[0].ID, 7<<20, "", "", 300)
	raw, err := src.ExportData()
	if err != nil {
		t.Fatal(err)
	}
	for _, replace := range []bool{true, false} {
		dst := open(t, t.TempDir())
		ids, err := dst.ImportData(raw, replace)
		if err != nil {
			t.Fatal(err)
		}
		id := added[0].ID
		if n, ok := ids.Nodes[id]; ok {
			id = n
		}
		p, ok := dst.Profile(id)
		if !ok || p.Speed != 7<<20 || p.SpeedAt != 300 || p.Latency != 88 {
			t.Errorf("replace=%v: results lost: %+v", replace, p)
		}
	}
}
