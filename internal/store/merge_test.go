package store

import (
	"slices"
	"strings"
	"testing"
)

// counts is what a node list holds: groups, nodes, chain proxies, policy groups.
func counts(s *Store) [4]int {
	var c [4]int
	c[0] = len(s.Groups())
	for _, p := range s.Profiles(0) {
		if p.IsChain() {
			c[2]++
		} else {
			c[1]++
		}
	}
	c[3] = len(s.Policies())
	return c
}

func ob(server string) map[string]any {
	return map[string]any{"type": "vless", "server": server, "server_port": 443}
}

// backupOf makes a node list with everything an import has to find again: a
// subscription, a group of one's own with two nodes of one server and a
// chain proxy, and policy groups that point at all of them. It returns the
// store and its list as a backup has it.
func backupOf(t *testing.T) (*Store, []byte) {
	t.Helper()
	src, _ := Open(t.TempDir())
	sub, _ := src.AddGroup(Group{Name: "airport", URL: "https://sub.example/x"})
	own, _ := src.AddGroup(Group{Name: " vps "})
	a, _ := src.AddProfiles(sub.ID, []Profile{{Name: "JP 1", Type: "vless", Outbound: ob("jp.example")}, {Name: "US 2", Type: "vless", Outbound: ob("us.example")}})
	b, _ := src.AddProfiles(own.ID, []Profile{
		{Name: "home", Type: "vless", Outbound: ob("home.example")},
		{Name: "home again", Type: "vless", Outbound: ob("home.example")}, // the same server twice
		{Name: "office", Type: "vless", Outbound: ob("office.example")},
	})
	chain, err := src.SaveProfile(Profile{GroupID: own.ID, Name: "chain", Type: TypeChain, Chain: []int64{a[0].ID, b[2].ID}})
	if err != nil {
		t.Fatal(err)
	}
	src.SavePolicy(Policy{Name: "pick", Match: PolicyManual, Members: []int64{a[1].ID, b[1].ID, chain.ID}, Mode: PolicySelect, Selected: b[1].ID})
	src.SavePolicy(Policy{Name: "from the airport", Match: PolicyKeyword, Keyword: "jp", GroupID: sub.ID, From: sub.ID, Mode: PolicyAuto, Pinned: a[0].ID})
	src.SavePolicy(Policy{Name: "all of vps", Match: PolicyAll, GroupID: own.ID, Mode: PolicyFallback})
	raw, err := src.ExportData()
	if err != nil {
		t.Fatal(err)
	}
	return src, raw
}

// Importing the same backup again adds nothing: every group, node, chain
// proxy and policy group of it is found where the first import put it.
func TestImportTwice(t *testing.T) {
	src, raw := backupOf(t)
	dst, _ := Open(t.TempDir())
	first, err := dst.ImportData(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := counts(dst); got != counts(src) {
		t.Fatalf("after the first import %v, the backup has %v", got, counts(src))
	}
	if st := first.Stats; st.GroupsAdded != 2 || st.NodesAdded != 6 || st.PoliciesAdded != 3 || st.GroupsFound+st.PoliciesUpdated != 0 {
		t.Errorf("first import counted %+v", st)
	}
	before := counts(dst)
	for round := 2; round <= 3; round++ {
		again, err := dst.ImportData(raw, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := counts(dst); got != before {
			t.Fatalf("import %d: %v groups/nodes/chains/policies, want %v as after the first", round, got, before)
		}
		if st := again.Stats; st.GroupsAdded+st.NodesAdded+st.PoliciesAdded != 0 || st.GroupsFound != 2 || st.PoliciesUpdated != 3 {
			t.Errorf("import %d counted %+v", round, st)
		}
		// every ID of the backup is where the first import put it
		for name, pair := range map[string][2]map[int64]int64{"groups": {first.Groups, again.Groups}, "nodes": {first.Nodes, again.Nodes}, "policies": {first.Policies, again.Policies}} {
			for id, want := range pair[0] {
				if pair[1][id] != want {
					t.Errorf("import %d: %s: %d went to %d, the first import had it at %d", round, name, id, pair[1][id], want)
				}
			}
		}
	}

	// the rules of the backup point at what is there
	var pick, whole Policy
	for _, p := range src.Policies() {
		switch p.Name {
		case "pick":
			pick = p
		case "all of vps":
			whole = p
		}
	}
	set := DefaultSettings()
	set.Rules = []Rule{{Kind: "suffix", Values: []string{"a.example"}, Target: PolicyTarget(pick.ID)}, {Kind: "suffix", Values: []string{"b.example"}, Target: NodeTarget(pick.Members[1])}}
	set.FinalTarget = PolicyTarget(whole.ID)
	set.RemapTargets(first)
	p, ok := dst.Policy(TargetPolicy(set.Rules[0].Target))
	if !ok || p.Name != "pick" {
		t.Errorf("the rule's policy group: %q %+v", set.Rules[0].Target, p)
	}
	if n, ok := dst.Profile(TargetNode(set.Rules[1].Target)); !ok || n.Name != "home again" {
		t.Errorf("the rule's node: %q %+v", set.Rules[1].Target, n)
	}
	if w, ok := dst.Policy(TargetPolicy(set.FinalTarget)); !ok || w.Match != PolicyAll {
		t.Errorf("the last step: %q %+v", set.FinalTarget, w)
	}
	// and the policy groups at the nodes as they are here: the twin of one
	// server each keeps its own, the chain and the pinned node are found
	if len(p.Members) != 3 || p.Selected != p.Members[1] {
		t.Fatalf("members of pick: %+v", p)
	}
	for i, want := range []string{"US 2", "home again", "chain"} {
		if n, _ := dst.Profile(p.Members[i]); n.Name != want {
			t.Errorf("member %d of pick is %q, want %q", i, n.Name, want)
		}
	}
	for _, q := range dst.Policies() {
		if q.Name != "from the airport" {
			continue
		}
		g, _ := dst.Group(q.GroupID)
		n, _ := dst.Profile(q.Pinned)
		if g.URL == "" || q.From != q.GroupID || n.Name != "JP 1" {
			t.Errorf("the subscription's policy group: group %+v, from %d, pinned %+v", g, q.From, n)
		}
	}
}

// What is here under the same name is kept and takes what the backup says; a
// group of one's own gets the nodes it does not have yet.
func TestImportMergeUpdates(t *testing.T) {
	_, raw := backupOf(t)
	dst, _ := Open(t.TempDir())
	own, _ := dst.AddGroup(Group{Name: "vps"})
	here, _ := dst.AddProfiles(own.ID, []Profile{
		{Name: "my home", Type: "vless", Outbound: ob("home.example")}, // the backup's "home" by its server
		{Name: "office", Type: "vless", Outbound: ob("moved.example")}, // the backup's "office" by its name
		{Name: "only here", Type: "vless", Outbound: ob("here.example")},
	})
	chain, _ := dst.SaveProfile(Profile{GroupID: own.ID, Name: "chain", Type: TypeChain, Chain: []int64{here[2].ID, here[0].ID}})
	pol, _ := dst.SavePolicy(Policy{Name: "pick ", Match: PolicyKeyword, Keyword: "x", Mode: PolicyAuto})
	other, _ := dst.SavePolicy(Policy{Name: "only here", Match: PolicyKeyword, Keyword: "y", Mode: PolicyAuto})
	set := dst.Settings()
	set.Rules = []Rule{{Kind: "suffix", Values: []string{"a.example"}, Target: PolicyTarget(pol.ID)}}
	dst.SaveSettings(set)

	ids, err := dst.ImportData(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	// vps: its three nodes, the twin of "home" that was not here, and one chain
	var names []string
	for _, p := range dst.Profiles(own.ID) {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "my home,office,only here,chain,home again" {
		t.Errorf("nodes of vps: %v", names)
	}
	if n, _ := dst.Profile(here[1].ID); n.Outbound["server"] != "moved.example" {
		t.Errorf("a node that was here was changed: %+v", n.Outbound)
	}
	c, _ := dst.Profile(chain.ID)
	if len(c.Chain) != 2 || c.Chain[1] != here[1].ID {
		t.Errorf("the chain did not take the backup's hops: %v (its exit should be office, %d)", c.Chain, here[1].ID)
	}
	if first, _ := dst.Profile(c.Chain[0]); first.Name != "JP 1" {
		t.Errorf("first hop: %+v", first)
	}
	// the policy group keeps its ID (the rule still points at it) and is the backup's now
	p, _ := dst.Policy(pol.ID)
	if p.Match != PolicyManual || p.Mode != PolicySelect || len(p.Members) != 3 || p.Name != "pick" {
		t.Errorf("policy group not updated in place: %+v", p)
	}
	if len(dst.Policies()) != 4 || dst.Policies()[1].ID != other.ID {
		t.Errorf("policy groups: %+v", dst.Policies())
	}
	if st := ids.Stats; st.GroupsFound != 1 || st.GroupsAdded != 1 || st.PoliciesUpdated != 1 || st.PoliciesAdded != 2 || st.NodesAdded != 3 {
		t.Errorf("counted %+v", st)
	}
	if got := dst.Settings().Rules; !slices.ContainsFunc(got, func(r Rule) bool { return r.Target == PolicyTarget(pol.ID) }) {
		t.Errorf("the rule here lost its policy group: %+v", got)
	}
}

// The placeholder group is found again as itself: nodes kept in it do not
// come back as a second "默认分组" with every import.
func TestImportDefaultGroupTwice(t *testing.T) {
	src, _ := Open(t.TempDir())
	src.AddProfiles(src.Groups()[0].ID, []Profile{{Name: "home", Type: "vless", Outbound: ob("home.example")}})
	raw, _ := src.ExportData()

	dst, _ := Open(t.TempDir())
	for round := 1; round <= 2; round++ {
		if _, err := dst.ImportData(raw, false); err != nil {
			t.Fatal(err)
		}
		if g := dst.Groups(); len(g) != 1 || !g[0].Default || len(dst.Profiles(g[0].ID)) != 1 {
			t.Fatalf("import %d: groups %+v, %d nodes", round, g, len(dst.Profiles(0)))
		}
	}
	// a copy an earlier version made of it (a group of that name, no longer
	// the placeholder) is found by its name
	old, _ := Open(t.TempDir())
	copyOf, _ := old.AddGroup(Group{Name: "默认分组"})
	old.AddProfiles(copyOf.ID, []Profile{{Name: "home", Type: "vless", Outbound: ob("home.example")}})
	if _, err := old.ImportData(raw, false); err != nil {
		t.Fatal(err)
	}
	if len(old.Groups()) != 1 || len(old.Profiles(0)) != 1 {
		t.Errorf("groups %+v, %d nodes", old.Groups(), len(old.Profiles(0)))
	}
}

// A chain proxy whose hops are not all there after the import leaves the
// chain that is here alone.
func TestImportKeepsWorkingChain(t *testing.T) {
	src, _ := Open(t.TempDir())
	sub, _ := src.AddGroup(Group{Name: "airport", URL: "https://sub.example/x"})
	own, _ := src.AddGroup(Group{Name: "vps"})
	a, _ := src.AddProfiles(sub.ID, []Profile{{Name: "gone since", Type: "vless", Outbound: ob("a.example")}})
	b, _ := src.AddProfiles(own.ID, []Profile{{Name: "home", Type: "vless", Outbound: ob("home.example")}})
	src.SaveProfile(Profile{GroupID: own.ID, Name: "chain", Type: TypeChain, Chain: []int64{a[0].ID, b[0].ID}})
	raw, _ := src.ExportData()

	dst, _ := Open(t.TempDir())
	hsub, _ := dst.AddGroup(Group{Name: "airport", URL: "https://sub.example/x"})
	hown, _ := dst.AddGroup(Group{Name: "vps"})
	x, _ := dst.AddProfiles(hsub.ID, []Profile{{Name: "new name", Type: "vless", Outbound: ob("a.example")}})
	y, _ := dst.AddProfiles(hown.ID, []Profile{{Name: "home", Type: "vless", Outbound: ob("home.example")}})
	chain, _ := dst.SaveProfile(Profile{GroupID: hown.ID, Name: "chain", Type: TypeChain, Chain: []int64{x[0].ID, y[0].ID}})
	if _, err := dst.ImportData(raw, false); err != nil {
		t.Fatal(err)
	}
	if c, _ := dst.Profile(chain.ID); !slices.Equal(c.Chain, []int64{x[0].ID, y[0].ID}) {
		t.Errorf("the chain here was broken by the import: %v", c.Chain)
	}
}

// MatchData finds what of a backup is here without adding anything.
func TestMatchData(t *testing.T) {
	src, raw := backupOf(t)
	dst, _ := Open(t.TempDir())
	dst.AddGroup(Group{Name: "airport (here)", URL: "https://sub.example/x"})
	dst.SavePolicy(Policy{Name: "pick", Match: PolicyKeyword, Keyword: "x", Mode: PolicyAuto})
	before := counts(dst)
	m, err := dst.MatchData(raw)
	if err != nil {
		t.Fatal(err)
	}
	if counts(dst) != before {
		t.Fatalf("matching changed the list: %v, was %v", counts(dst), before)
	}
	var pick, whole int64
	for _, p := range src.Policies() {
		switch p.Name {
		case "pick":
			pick = p.ID
		case "all of vps":
			whole = p.ID
		}
	}
	if m.Policies[pick] != dst.Policies()[0].ID {
		t.Errorf("pick is here as %d, matched %d", dst.Policies()[0].ID, m.Policies[pick])
	}
	if _, ok := m.Policies[whole]; ok || len(m.Nodes) != 0 || len(m.Groups) != 1 {
		t.Errorf("matched what is not here: %+v", m)
	}
	if p := dst.Policies()[0]; p.Match != PolicyKeyword {
		t.Errorf("matching changed the policy group: %+v", p)
	}
}

// After a list was replaced, the routing that stayed finds its policy groups
// and nodes again in the new list, and lets go of what is not in it.
func TestReplaceTellsWhereThingsWent(t *testing.T) {
	_, raw := backupOf(t)
	dst, _ := Open(t.TempDir())
	dst.AddGroup(Group{Name: "filler"}) // so that the IDs here are not the backup's
	own, _ := dst.AddGroup(Group{Name: "vps"})
	nodes, _ := dst.AddProfiles(own.ID, []Profile{{Name: "home", Type: "vless", Outbound: ob("home.example")}, {Name: "not in the backup", Type: "vless", Outbound: ob("z.example")}})
	pol, _ := dst.SavePolicy(Policy{Name: "pick", Match: PolicyKeyword, Keyword: "x", Mode: PolicyAuto})
	gone, _ := dst.SavePolicy(Policy{Name: "not in the backup", Match: PolicyKeyword, Keyword: "y", Mode: PolicyAuto})
	set := DefaultSettings()
	set.Rules = []Rule{
		{Kind: "suffix", Values: []string{"a.example"}, Target: PolicyTarget(pol.ID)},
		{Kind: "suffix", Values: []string{"b.example"}, Target: PolicyTarget(gone.ID)},
		{Kind: "suffix", Values: []string{"c.example"}, Target: NodeTarget(nodes[0].ID)},
		{Kind: "suffix", Values: []string{"d.example"}, Target: NodeTarget(nodes[1].ID)},
		{Kind: "suffix", Values: []string{"e.example"}, Target: TargetDirect},
	}
	set.TrayHiddenGroups = []int64{own.ID, 9999}
	untouched := set
	untouched.Rules = slices.Clone(set.Rules)

	m, err := dst.ImportData(raw, true)
	if err != nil {
		t.Fatal(err)
	}
	if !m.Replaced || !set.KeepTargets(m) || !set.KeepGroups(m) {
		t.Fatalf("nothing kept: %+v", m)
	}
	if p, _ := dst.Policy(TargetPolicy(set.Rules[0].Target)); p.Name != "pick" || p.Match != PolicyManual {
		t.Errorf("pick: %q → %+v", set.Rules[0].Target, p)
	}
	if n, _ := dst.Profile(TargetNode(set.Rules[2].Target)); n.Name != "home" {
		t.Errorf("home: %q → %+v", set.Rules[2].Target, n)
	}
	if set.Rules[1].Target != TargetProxy || set.Rules[3].Target != TargetProxy || set.Rules[4].Target != TargetDirect {
		t.Errorf("targets that are gone: %q %q, direct: %q", set.Rules[1].Target, set.Rules[3].Target, set.Rules[4].Target)
	}
	if g, _ := dst.Group(set.TrayHiddenGroups[0]); len(set.TrayHiddenGroups) != 1 || strings.TrimSpace(g.Name) != "vps" {
		t.Errorf("hidden groups: %v", set.TrayHiddenGroups)
	}
	// an import that added to the list leaves the routing as it is
	added, _ := dst.ImportData(raw, false)
	if untouched.KeepTargets(added) || untouched.KeepGroups(added) || untouched.Rules[0].Target != PolicyTarget(pol.ID) {
		t.Errorf("an import that only adds changed the routing: %+v", untouched.Rules)
	}
}

// RemapImported: which IDs the settings are in decides what happens to them.
func TestRemapImported(t *testing.T) {
	fresh := func() Settings {
		s := DefaultSettings()
		s.Rules = []Rule{{Kind: "suffix", Values: []string{"a.example"}, Target: PolicyTarget(7)}, {Kind: "suffix", Values: []string{"b.example"}, Target: NodeTarget(3)}}
		s.FinalTarget = PolicyTarget(8)
		s.TrayHiddenGroups = []int64{5}
		return s
	}
	targets := func(s Settings) string {
		return s.Rules[0].Target + " " + s.Rules[1].Target + " " + s.FinalTarget
	}
	theirs := IDMap{Policies: map[int64]int64{7: 70}, Nodes: map[int64]int64{3: 30}, Groups: map[int64]int64{5: 50}}

	// the look or other settings alone, nothing of the node list: nothing moves
	s := fresh()
	if RemapImported(&s, IDMap{}, IDMap{}, false, false, false) || targets(s) != "policy:7 node:3 policy:8" || !slices.Equal(s.TrayHiddenGroups, []int64{5}) {
		t.Errorf("settings without nodes or rules: %s %v", targets(s), s.TrayHiddenGroups)
	}
	// nodes added, the rules here: nothing moves either (the map is of the backup's IDs, not of these)
	s = fresh()
	if RemapImported(&s, theirs, theirs, false, false, false) || targets(s) != "policy:7 node:3 policy:8" {
		t.Errorf("nodes added without rules: %s", targets(s))
	}
	// the backup's rules with its nodes: its IDs as they are here, the rest to the selected node
	s = fresh()
	if !RemapImported(&s, theirs, theirs, true, true, true) || targets(s) != "policy:70 node:30 " || !slices.Equal(s.TrayHiddenGroups, []int64{50}) {
		t.Errorf("rules with nodes: %q %v", targets(s), s.TrayHiddenGroups)
	}
	// the backup's rules without any node list: to the selected node, as before
	s = fresh()
	if !RemapImported(&s, IDMap{}, IDMap{}, true, false, false) || targets(s) != "proxy proxy " || !slices.Equal(s.TrayHiddenGroups, []int64{5}) {
		t.Errorf("rules alone: %q %v", targets(s), s.TrayHiddenGroups)
	}
	// the list replaced under the rules here: found again or let go
	s = fresh()
	replaced := IDMap{Replaced: true, WasPolicies: map[int64]int64{7: 71}, WasNodes: map[int64]int64{}, WasGroups: map[int64]int64{5: 51}}
	if !RemapImported(&s, theirs, replaced, false, false, false) || targets(s) != "policy:71 proxy " || !slices.Equal(s.TrayHiddenGroups, []int64{51}) {
		t.Errorf("list replaced under the rules: %q %v", targets(s), s.TrayHiddenGroups)
	}
}

func TestImportTold(t *testing.T) {
	for _, c := range []struct {
		st    ImportStats
		parts []string
		want  string
	}{
		{ImportStats{GroupsAdded: 2, NodesAdded: 12}, nil, "已导入：12 个节点"},
		{ImportStats{Replaced: true}, []string{"分流规则", "外观"}, "已导入：12 个节点、分流规则、外观"},
		{ImportStats{GroupsFound: 1, PoliciesUpdated: 3}, nil, "已导入：更新了 3 个分组代理和 1 个分组，没有新增"},
		{ImportStats{GroupsFound: 2, NodesAdded: 5, PoliciesAdded: 1}, []string{"分流规则"}, "已导入：分流规则；更新了 2 个分组，新增 5 个节点、1 个分组代理"},
		{ImportStats{PoliciesUpdated: 1, GroupsAdded: 1, NodesAdded: 4}, nil, "已导入：更新了 1 个分组代理，新增 1 个分组、4 个节点"},
	} {
		if got := ImportMessage(c.st.Told(12), c.parts, c.st); got != c.want {
			t.Errorf("%+v:\n got %s\nwant %s", c.st, got, c.want)
		}
	}
	if got := ImportMessage("", []string{"外观"}, ImportStats{}); got != "已导入：外观" {
		t.Errorf("no node list: %s", got)
	}
}

// Policy groups of one name are one group several times over; the one in
// use stays, and what used another uses it.
func TestMergeDuplicatePolicies(t *testing.T) {
	s, _ := Open(t.TempDir())
	subA, _ := s.AddGroup(Group{Name: "A", URL: "https://a.example/s"})
	subB, _ := s.AddGroup(Group{Name: "B", URL: "https://b.example/s"})
	add := func(p Policy) int64 {
		p.Match, p.Keyword, p.Mode = PolicyKeyword, "x", PolicyAuto
		saved, err := s.SavePolicy(p)
		if err != nil {
			t.Fatal(err)
		}
		return saved.ID
	}
	jp1, jp2, jp3 := add(Policy{Name: "日本"}), add(Policy{Name: "日本 "}), add(Policy{Name: "日本"})
	us1, us2 := add(Policy{Name: "美国"}), add(Policy{Name: "美国"})
	single := add(Policy{Name: "单独"})
	// the proxy groups of two subscriptions are called the same and are not copies;
	// a copy of one of them (made when its From was not yet mapped) is
	proxyA, proxyB := add(Policy{Name: "Proxy", GroupID: subA.ID, From: subA.ID}), add(Policy{Name: "Proxy", GroupID: subB.ID, From: subB.ID})
	proxyA2 := add(Policy{Name: "Proxy", GroupID: subA.ID, From: 4711})
	set := s.Settings()
	set.Rules = []Rule{{Kind: "suffix", Values: []string{"a.example"}, Target: PolicyTarget(jp2)}, {Kind: "suffix", Values: []string{"b.example"}, Target: PolicyTarget(jp3)}}
	set.FinalTarget = PolicyTarget(proxyA2)
	if err := s.SaveSettings(set); err != nil {
		t.Fatal(err)
	}
	s.SetSelectedPolicy(us2)

	dups := s.DuplicatePolicies()
	if len(dups) != 3 {
		t.Fatalf("duplicates: %+v", dups)
	}
	want := []PolicyDups{
		{Name: "日本", Count: 3, Keep: jp2, Drop: []int64{jp1, jp3}, Used: true},
		{Name: "美国", Count: 2, Keep: us2, Drop: []int64{us1}, Used: true},
		{Name: "Proxy", Count: 2, Keep: proxyA2, Drop: []int64{proxyA}, Used: true},
	}
	for i, w := range want {
		if d := dups[i]; d.Name != w.Name || d.Count != w.Count || d.Keep != w.Keep || !slices.Equal(d.Drop, w.Drop) || d.Used != w.Used {
			t.Errorf("set %d: %+v, want %+v", i, d, w)
		}
	}
	n, rerouted, err := s.MergeDuplicatePolicies()
	if err != nil || n != 4 || !rerouted {
		t.Fatalf("merged %d, rerouted %v, %v", n, rerouted, err)
	}
	var left []int64
	for _, p := range s.Policies() {
		left = append(left, p.ID)
	}
	if !slices.Equal(left, []int64{jp2, us2, single, proxyB, proxyA2}) {
		t.Errorf("left: %v", left)
	}
	set = s.Settings()
	var rules []string
	for _, r := range set.Rules {
		if !r.IsStep() {
			rules = append(rules, r.Target)
		}
	}
	if !slices.Equal(rules, []string{PolicyTarget(jp2), PolicyTarget(jp2)}) || set.FinalTarget != PolicyTarget(proxyA2) || s.SelectedPolicy() != us2 {
		t.Errorf("after the merge: rules %v, last step %q, connection %d", rules, set.FinalTarget, s.SelectedPolicy())
	}
	if len(s.DuplicatePolicies()) != 0 {
		t.Errorf("still duplicates: %+v", s.DuplicatePolicies())
	}
	if n, _, _ := s.MergeDuplicatePolicies(); n != 0 {
		t.Errorf("a second merge removed %d", n)
	}
	// saved: both files
	r, _ := Open(s.Dir)
	if len(r.Policies()) != 5 || r.Settings().FinalTarget != PolicyTarget(proxyA2) {
		t.Errorf("not saved: %d policy groups, last step %q", len(r.Policies()), r.Settings().FinalTarget)
	}
}

// With none in use the first of the copies stays; the connection's own
// group moves with it.
func TestMergeDuplicatePoliciesUnused(t *testing.T) {
	s, _ := Open(t.TempDir())
	a, _ := s.SavePolicy(Policy{Name: "x", Match: PolicyKeyword, Keyword: "x", Mode: PolicyAuto})
	b, _ := s.SavePolicy(Policy{Name: "x", Match: PolicyKeyword, Keyword: "x", Mode: PolicyAuto})
	if d := s.DuplicatePolicies(); len(d) != 1 || d[0].Keep != a.ID || d[0].Used || !slices.Equal(d[0].Drop, []int64{b.ID}) {
		t.Fatalf("duplicates: %+v", d)
	}
	if n, rerouted, err := s.MergeDuplicatePolicies(); n != 1 || rerouted || err != nil {
		t.Errorf("merged %d, rerouted %v, %v", n, rerouted, err)
	}
}
