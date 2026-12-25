package store

import (
	"strings"
	"testing"
)

func TestNaturalCompare(t *testing.T) {
	for _, c := range []struct{ a, b string }{
		{"日本2", "日本10"},
		{"🇯🇵 日本 02", "🇯🇵 日本 3"},
		{"🇸🇬 Singapore", "tokyo"}, // the flag is not compared, case is not
		{"node 9b", "Node 10a"},
		{"a1.example.com:443", "a12.example.com:443"},
		{"abc", "abcd"},
	} {
		if NaturalCompare(c.a, c.b) >= 0 || NaturalCompare(c.b, c.a) <= 0 {
			t.Errorf("%q should come before %q", c.a, c.b)
		}
	}
	if NaturalCompare("HK 01", "hk 1") != 0 {
		t.Error("equal names")
	}
}

// Sorting: three directions, untested and failed nodes last both ways, the
// sort kept by subscription updates and dropped by dragging.
func TestSortDirections(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	mk := func(name, typ string, latency int) Profile {
		p := node(name)
		p.Type, p.Latency = typ, latency
		return p
	}
	sub := []Profile{mk("n10", "vless", 80), mk("n2", "trojan", -1), mk("n1", "hysteria2", 0), mk("n3", "vless", 30)}
	s.ReplaceGroupProfiles(g.ID, sub, true)
	for i, p := range s.Profiles(g.ID) {
		s.SetLatency(p.ID, sub[i].Latency, "", 1, "url")
	}
	order := func() string {
		var b strings.Builder
		for _, p := range s.Profiles(g.ID) {
			b.WriteString(p.Name + " ")
		}
		return b.String()
	}
	for _, c := range []struct{ by, dir, want string }{
		{SortByLatency, SortAsc, "n3 n10 n1 n2 "},
		{SortByLatency, SortDesc, "n10 n3 n1 n2 "},
		{SortByName, SortAsc, "n1 n2 n3 n10 "},
		{SortByName, SortDesc, "n10 n3 n2 n1 "},
		{SortByType, SortAsc, "n1 n2 n10 n3 "},
		{SortByName, "", "n10 n2 n1 n3 "}, // the subscription's order
	} {
		if err := s.SortGroup(g.ID, c.by, c.dir); err != nil {
			t.Fatal(err)
		}
		if got := order(); got != c.want {
			t.Errorf("%s %s: %s, want %s", c.by, c.dir, got, c.want)
		}
	}
	if gr, _ := s.Group(g.ID); gr.SortBy != SortByName || gr.SortDir != "" {
		t.Errorf("remembered %q %q", gr.SortBy, gr.SortDir)
	}

	// an update of a sorted group sorts again
	s.SortGroup(g.ID, SortByName, SortAsc)
	s.ReplaceGroupProfiles(g.ID, append(sub, mk("n0", "vless", 0)), true)
	if got := order(); got != "n0 n1 n2 n3 n10 " {
		t.Errorf("after an update: %s", got)
	}
	// dragging makes it the user's own order
	ps := s.Profiles(g.ID)
	s.ReorderProfiles(g.ID, []int64{ps[4].ID})
	if gr, _ := s.Group(g.ID); gr.SortBy != "" || gr.SortDir != "" {
		t.Errorf("dragging kept %q %q", gr.SortBy, gr.SortDir)
	}
	// the choice after a test
	s.SortAfterTest(g.ID, SortByLatency)
	if gr, _ := s.Group(g.ID); gr.SortBy != SortByLatency || gr.SortDir != SortAsc {
		t.Errorf("after a test: %q %q", gr.SortBy, gr.SortDir)
	}
}

// By what a node adds to its protocol, and by its server: the headings of
// the node list sort by every column.
func TestSortByTransportAndServer(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	mk := func(name, typ, server string, more map[string]any) Profile {
		p := node(name)
		p.Type = typ
		p.Outbound = map[string]any{"type": typ, "server": server, "server_port": 443}
		for k, v := range more {
			p.Outbound[k] = v
		}
		return p
	}
	tls := map[string]any{"enabled": true}
	s.ReplaceGroupProfiles(g.ID, []Profile{
		mk("plain", "shadowsocks", "c.example.com", nil),
		mk("wstls", "vless", "a10.example.com", map[string]any{"transport": map[string]any{"type": "ws"}, "tls": tls}),
		mk("reality", "vless", "a2.example.com", map[string]any{"tls": map[string]any{"enabled": true, "reality": map[string]any{"enabled": true}}}),
		mk("hy2", "hysteria2", "b.example.com", map[string]any{"tls": tls}), // its TLS is the protocol's own: nothing to show
		mk("grpc", "trojan", "d.example.com", map[string]any{"transport": map[string]any{"type": "grpc"}, "tls": tls}),
	}, true)
	order := func() string {
		var b strings.Builder
		for _, p := range s.Profiles(g.ID) {
			b.WriteString(p.Name + " ")
		}
		return b.String()
	}
	for _, c := range []struct{ by, dir, want string }{
		{SortByTransport, SortAsc, "grpc reality wstls plain hy2 "},
		{SortByTransport, SortDesc, "wstls reality grpc plain hy2 "},
		{SortByServer, SortAsc, "reality wstls hy2 plain grpc "},
		{SortByServer, SortDesc, "grpc plain hy2 wstls reality "},
	} {
		if err := s.SortGroup(g.ID, c.by, c.dir); err != nil {
			t.Fatal(err)
		}
		if got := order(); got != c.want {
			t.Errorf("%s %s: %s, want %s", c.by, c.dir, got, c.want)
		}
	}
}

// Download speed: fastest first or slowest first, nodes without a speed last.
func TestSortBySpeed(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	s.ReplaceGroupProfiles(g.ID, []Profile{node("a"), node("b"), node("c"), node("d")}, true)
	ps := s.Profiles(g.ID)
	s.SetSpeed(ps[0].ID, 2<<20, "", "", 1)
	s.SetSpeed(ps[1].ID, 0, "timeout", "", 1) // failed
	s.SetSpeed(ps[3].ID, 9<<20, "", "", 1)    // c never tested
	order := func() string {
		var b strings.Builder
		for _, p := range s.Profiles(g.ID) {
			b.WriteString(p.Name)
		}
		return b.String()
	}
	for dir, want := range map[string]string{SortDesc: "dabc", SortAsc: "adbc"} {
		if err := s.SortGroup(g.ID, SortBySpeed, dir); err != nil {
			t.Fatal(err)
		}
		if got := order(); got != want {
			t.Errorf("%s: %s, want %s", dir, got, want)
		}
	}
}

// A group sorted by a heading stays sorted that way when a test is done, by
// the new results, whatever Settings.SortAfterTest says; a group in its own
// order follows the setting. (Up to 3.0.4 "the normal order" undid the sort.)
func TestSortAfterTestKeepsTheGroupsSort(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	s.ReplaceGroupProfiles(g.ID, []Profile{node("a"), node("b"), node("c")}, true)
	ids := map[string]int64{}
	for _, p := range s.Profiles(g.ID) {
		ids[p.Name] = p.ID
	}
	order := func() string {
		var b strings.Builder
		for _, p := range s.Profiles(g.ID) {
			b.WriteString(p.Name)
		}
		return b.String()
	}
	set := func(a, b, c int) {
		s.SetLatency(ids["a"], a, "", 1, "url")
		s.SetLatency(ids["b"], b, "", 1, "url")
		s.SetLatency(ids["c"], c, "", 1, "url")
	}
	set(300, 100, 200)
	s.SortGroup(g.ID, SortByLatency, SortDesc)
	if order() != "acb" {
		t.Fatalf("sorted: %s", order())
	}
	set(100, 300, 200)
	for _, choice := range []string{SortDefault, "none", SortByLatency} {
		if err := s.SortAfterTest(g.ID, choice); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.Group(g.ID); order() != "bca" || got.SortBy != SortByLatency || got.SortDir != SortDesc {
			t.Errorf("after a test with %q: %s, sorted by %q %q", choice, order(), got.SortBy, got.SortDir)
		}
	}
	// in its own order, the setting decides
	s.SortGroup(g.ID, "", "")
	s.SortAfterTest(g.ID, "none")
	if order() != "abc" {
		t.Errorf("none: %s", order())
	}
	s.SortAfterTest(g.ID, SortByLatency)
	if order() != "acb" {
		t.Errorf("latency: %s", order())
	}
}
