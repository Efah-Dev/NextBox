package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"nextbox/internal/geo"
	"nextbox/internal/i18n"
)

// A policy group keeps the mode it was saved with: every mode the editors
// offer is one Tidy knows.
func TestTidyKeepsModes(t *testing.T) {
	for _, mode := range []string{PolicyAuto, PolicySpeed, PolicySelect, PolicyFallback} {
		p := Policy{Mode: mode}
		p.Tidy()
		if p.Mode != mode {
			t.Errorf("mode %q became %q", mode, p.Mode)
		}
	}
	for _, mode := range []string{"", "load-balance"} {
		p := Policy{Mode: mode}
		p.Tidy()
		if p.Mode != PolicyAuto {
			t.Errorf("unknown mode %q became %q", mode, p.Mode)
		}
	}
	// a fallback group is automatic, and NextBox moves it (the first that works)
	if p := (Policy{Mode: PolicyFallback}); !p.Automatic() || !p.Picked() {
		t.Error("a fallback group must be automatic and picked by NextBox")
	}
	// the whole of a group has no condition or members of its own
	p := Policy{Match: PolicyAll, GroupID: 3, Country: "JP", Keyword: "x", Members: []int64{1}, Mode: PolicyFallback}
	p.Tidy()
	if p.Country != "" || p.Keyword != "" || p.Members != nil || p.GroupID != 3 || p.Mode != PolicyFallback {
		t.Errorf("tidied: %+v", p)
	}
}

func TestPolicyForGroup(t *testing.T) {
	s := open(t, t.TempDir())
	def := s.Groups()[0]
	s.AddProfiles(def.ID, []Profile{socks("x", "1.1.1.1")}) // the placeholder group stays
	sub, _ := s.AddGroup(Group{Name: "机场", URL: "https://a.example/sub"})
	if _, err := s.PolicyForGroup(9999); err == nil {
		t.Error("a group that is not there got a policy group")
	}
	p, err := s.PolicyForGroup(sub.ID)
	if err != nil || p.ID == 0 || p.Name != "机场" || p.Match != PolicyAll || p.GroupID != sub.ID || p.Mode != PolicyAuto {
		t.Fatalf("made %+v, %v", p, err)
	}
	// asked again: the same one, also after the user renamed it and chose another mode
	p.Name, p.Mode = "我的机场", PolicyFallback
	s.SavePolicy(p)
	again, _ := s.PolicyForGroup(sub.ID)
	if again.ID != p.ID || again.Name != "我的机场" || len(s.Policies()) != 1 {
		t.Errorf("asked again: %+v, %d policy groups", again, len(s.Policies()))
	}
	// a name that is taken by another policy group
	other, _ := s.AddGroup(Group{Name: "日本"})
	s.SavePolicy(Policy{Name: "日本", Match: PolicyCountry, Country: "JP", Mode: PolicyAuto})
	q, _ := s.PolicyForGroup(other.ID)
	if q.Name != "日本 · 全部" || q.GroupID != other.ID {
		t.Errorf("name taken: %+v", q)
	}
	// the placeholder group is called what the apps call it
	d, _ := s.PolicyForGroup(def.ID)
	if d.Name != "默认分组" {
		t.Errorf("placeholder group: %+v", d)
	}
	if r := open(t, s.Dir); len(r.Policies()) != 4 {
		t.Errorf("not saved: %+v", r.Policies())
	}
}

const testPlaces = `[["HK",["香港","九龙"],["hong kong","hkg"]],["TW",["台湾","台北"],["taiwan","taipei"]],["JP",["日本","东京"],["japan","tokyo"]],["GB",["英国","伦敦"],["united kingdom","london"]],["TH",["泰国"],["thailand"]]]`

// The keyword condition reads like the node search: commas for "any of
// these", spaces for "all of these", and a region by its code or its name.
func TestKeywordMatch(t *testing.T) {
	if err := geo.LoadPlaces([]byte(testPlaces)); err != nil {
		t.Fatal(err)
	}
	defer geo.LoadPlaces([]byte("[]"))
	// (a region's name is also known in Traditional Chinese)
	if err := i18n.Init([]byte(`{}`), []byte(`{"phrases":[],"chars":{"from":"湾","to":"灣"}}`)); err != nil {
		t.Fatal(err)
	}
	match := func(keyword, name string) bool {
		return Policy{Keyword: keyword}.KeywordMatcher().Match(name, geo.Guess(name))
	}
	for _, c := range []struct {
		keyword, name string
		want          bool
	}{
		// a single word is found in the name, whatever its case
		{"iepl", "香港 IEPL 01", true},
		{"IEPL", "香港 bgp 01", false},
		// any of the alternatives, with every separator
		{"JP,SG，TW;HK；KR|US", "Tokyo 02", true},
		{"JP,SG，TW;HK；KR|US", "🇹🇼 hinet", true},
		{"JP,SG,TW,HK", "伦敦 01", false},
		{" , ,jp, ", "东京 01", true},
		// all the words of one alternative
		{"香港 IEPL", "香港 IEPL 01", true},
		{"香港 IEPL", "香港 BGP 01", false},
		{"香港 IEPL", "日本 IEPL 01", false},
		{"香港 IEPL, 日本", "日本 BGP 01", true},
		{"HK iepl", "九龙 IEPL", true}, // the region by its code, the label by the name
		// a region by its code or by what it is called, not by a city of it
		{"jp", "东京 01", true},
		{"日本", "Tokyo 01", true},
		{"japan", "大阪 JP 05", true},
		{"东京", "日本 大阪 01", false},
		{"tokyo", "JP 01", false},
		{"台灣", "台北 01", true},
		{"uk", "伦敦 01", true},
		{"united kingdom", "伦敦 01", true},
		{"hong kong", "HKG 03", true},
		// only the whole word names a region: "ai" is a label, not Thailand or Taiwan
		{"ai", "泰国 01", false},
		{"ai", "台湾 02", false},
		{"ai", "美国 AI 专线", true},
		{"th", "泰国 01", true},
		// no region at all
		{"jp", "node 7", false},
	} {
		if got := match(c.keyword, c.name); got != c.want {
			t.Errorf("keyword %q, node %q: %v, want %v", c.keyword, c.name, got, c.want)
		}
	}
	if terms := (Policy{Keyword: " ， ; "}).KeywordTerms(); len(terms) != 0 {
		t.Errorf("an empty condition has terms: %v", terms)
	}
}

// A keyword condition written when a space meant "any of these" finds the
// same nodes afterwards: in the list on disk, and in a backup.
func TestKeywordUpgrade(t *testing.T) {
	old := `{"nextId":5,"groups":[{"id":1,"name":"g"}],"profiles":[],
"policies":[{"id":2,"name":"asia","match":"keyword","keyword":"香港 日本, 台湾|新加坡","mode":"auto"},
{"id":3,"name":"one","match":"keyword","keyword":"IEPL","mode":"auto"},
{"id":4,"name":"by hand","match":"manual","keyword":"a b","mode":"select"}]}`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "profiles.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s := open(t, dir)
	check := func(s *Store, where string) {
		t.Helper()
		got := map[string]string{}
		for _, p := range s.Policies() {
			got[p.Name] = p.Keyword
		}
		if got["asia"] != "香港,日本,台湾,新加坡" || got["one"] != "IEPL" || got["by hand"] != "a b" {
			t.Errorf("%s: %v", where, got)
		}
	}
	check(s, "on disk")
	m := Policy{Keyword: s.Policies()[0].Keyword}.KeywordMatcher()
	if !m.Match("日本 01", "") || !m.Match("新加坡 02", "") || m.Match("美国 03", "") {
		t.Error("the upgraded condition does not find what it found")
	}
	// a condition written since keeps its spaces, also over a restart and a backup
	p := s.Policies()[1]
	p.Keyword = "香港 IEPL"
	s.SavePolicy(p)
	s.Flush()
	r := open(t, dir)
	if k := r.Policies()[1].Keyword; k != "香港 IEPL" {
		t.Errorf("a new condition was rewritten on the next start: %q", k)
	}
	raw, _ := r.ExportData()
	var doc map[string]any
	json.Unmarshal(raw, &doc)
	if doc["keywordScheme"] != float64(keywordScheme) {
		t.Errorf("the backup does not say how its conditions are written: %v", doc["keywordScheme"])
	}
	dst := open(t, t.TempDir())
	dst.ImportData(raw, false)
	if k := dst.Policies()[1].Keyword; k != "香港 IEPL" {
		t.Errorf("a new condition was rewritten by the import: %q", k)
	}
	// a backup of an older version, added to the list and replacing it
	for _, replace := range []bool{false, true} {
		dst := open(t, t.TempDir())
		if _, err := dst.ImportData([]byte(old), replace); err != nil {
			t.Fatal(err)
		}
		check(dst, "imported")
	}
}

// Which names follow the server, and which are the user's.
func TestNameFollows(t *testing.T) {
	for _, c := range []struct {
		g      Group
		title  string
		want   string
		marked bool
	}{
		// marked as automatic: follows
		{Group{Name: "old title", AutoName: true, URL: "https://sub.example.com/s?token=1"}, "New Title", "New Title", true},
		// added before names were marked, still called by its host or the placeholder: follows from now on
		{Group{Name: "sub.example.com", URL: "https://www.sub.example.com/s"}, " 机场 ", "机场", true},
		{Group{Name: "新订阅", URL: "https://sub.example.com/s"}, "机场", "机场", true},
		// a name of the user's own stays, whatever the server says
		{Group{Name: "my airport", URL: "https://sub.example.com/s"}, "机场", "my airport", false},
		// no title: the name stays, and so does what is known about it
		{Group{Name: "old title", AutoName: true, URL: "https://sub.example.com/s"}, "", "old title", true},
		{Group{Name: "sub.example.com", URL: "https://sub.example.com/s"}, "  ", "sub.example.com", false},
		// a group of one's own has no server to follow
		{Group{Name: "新订阅", AutoName: true}, "机场", "新订阅", true},
	} {
		g := c.g
		changed := g.FollowTitle(c.title)
		if g.Name != c.want || g.AutoName != c.marked || changed != (c.want != c.g.Name) {
			t.Errorf("%+v with title %q: name %q, automatic %v, changed %v", c.g, c.title, g.Name, g.AutoName, changed)
		}
	}
	if h := HostName("https://www.Example.com:8443/api?token=abc"); h != "Example.com" {
		t.Errorf("host name: %q", h)
	}
}
