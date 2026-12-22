package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"nextbox/internal/store"
)

// testShell is an interface that only remembers what it was told.
type testShell struct {
	mu     sync.Mutex
	events []string
	data   map[string][]any
}

func (s *testShell) Emit(event string, data ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
	if s.data == nil {
		s.data = map[string][]any{}
	}
	if len(data) > 0 {
		s.data[event] = append(s.data[event], data[0])
	}
}
func (s *testShell) Fatal(string)   {}
func (s *testShell) Show(bool)      {}
func (s *testShell) Raise()         {}
func (s *testShell) Quit()          {}
func (s *testShell) OpenURL(string) {}

// got returns what an event carried, each time it was sent.
func (s *testShell) got(event string) []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.data[event])
}

// testApp is an App on a folder of its own, with an interface that listens.
func testApp(t *testing.T) (*App, *testShell) {
	t.Helper()
	sh := &testShell{}
	a := &App{ctx: context.Background(), baseDir: t.TempDir(), logs: newLogBuffer(200), shell: sh}
	st, err := store.Open(a.dataDir())
	if err != nil {
		t.Fatal(err)
	}
	a.store = st
	return a, sh
}

func vless(name, server string) store.Profile {
	return store.Profile{Name: name, Type: "vless", Outbound: map[string]any{"type": "vless", "server": server, "server_port": 443, "uuid": "b831381d-6324-4d53-ad4f-8cda48b30811"}}
}

// ruleTargets are the targets of the user's rules, then the last step's.
func ruleTargets(s store.Settings) string {
	var out []string
	for _, r := range ownRules(s.Rules) {
		out = append(out, r.Target)
	}
	return strings.Join(append(out, s.FinalTarget), " ")
}

// backupFile writes a backup of the parts o asks for.
func backupFile(t *testing.T, a *App, o BackupOptions) string {
	t.Helper()
	b, err := a.backupBytes(o)
	if err != nil {
		t.Fatal(err)
	}
	return writeFile(t, "backup.json", b)
}

var everything = BackupOptions{Nodes: true, Rules: true, Appearance: true, Settings: true}

// deviceWithRules is an App with a group of its own, a node, a policy group
// and rules that point at both; fill makes its IDs differ from another's.
func deviceWithRules(t *testing.T, fill int) (a *App, policy, node int64) {
	t.Helper()
	a, _ = testApp(t)
	for i := 0; i < fill; i++ {
		a.store.AddGroup(store.Group{Name: fmt.Sprintf("filler %d", i)})
	}
	g, _ := a.store.AddGroup(store.Group{Name: "vps"})
	nodes, _ := a.store.AddProfiles(g.ID, []store.Profile{vless("home", "home.example.com")})
	p, err := a.SavePolicy(store.Policy{Name: "pick", Match: store.PolicyManual, Members: []int64{nodes[0].ID}, Mode: store.PolicySelect})
	if err != nil {
		t.Fatal(err)
	}
	s := a.store.Settings()
	s.Rules = []store.Rule{
		{Kind: "suffix", Values: []string{"a.example"}, Target: store.PolicyTarget(p.ID)},
		{Kind: "suffix", Values: []string{"b.example"}, Target: store.NodeTarget(nodes[0].ID)},
	}
	s.FinalTarget = store.PolicyTarget(p.ID)
	if err := a.store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	return a, p.ID, nodes[0].ID
}

// An import of the look or of the other settings leaves the targets of the
// rules alone, and so does one that only adds the backup's nodes; importing
// the same backup again adds nothing and says so.
func TestImportKeepsRuleTargets(t *testing.T) {
	a, policy, node := deviceWithRules(t, 0)
	want := fmt.Sprintf("policy:%d node:%d policy:%d", policy, node, policy)
	full := backupFile(t, a, everything)
	count := func() string {
		return fmt.Sprintf("%d groups, %d nodes, %d policy groups", len(a.store.Groups()), len(a.store.Profiles(0)), len(a.store.Policies()))
	}
	before := count()
	for _, c := range []struct {
		name string
		o    BackupOptions
		msg  string
	}{
		{"the look alone", BackupOptions{Appearance: true}, "已导入：外观"},
		{"the other settings alone", BackupOptions{Settings: true}, "已导入：设置"},
		{"the nodes, added", BackupOptions{Nodes: true}, "已导入：更新了 1 个分组代理和 1 个分组，没有新增"},
		{"the rules alone", BackupOptions{Rules: true}, "已导入：分流规则"},
		{"the nodes and the rules", BackupOptions{Nodes: true, Rules: true}, "已导入：分流规则；更新了 1 个分组代理和 1 个分组，没有新增"},
		{"everything", everything, "已导入：分流规则、外观、设置；更新了 1 个分组代理和 1 个分组，没有新增"},
	} {
		msg, err := a.ImportBackup(full, c.o)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := ruleTargets(a.store.Settings()); got != want {
			t.Errorf("%s: targets %q, want %q", c.name, got, want)
		}
		if got := count(); got != before {
			t.Errorf("%s: %s, were %s", c.name, got, before)
		}
		if msg != c.msg {
			t.Errorf("%s: message %q, want %q", c.name, msg, c.msg)
		}
	}
}

// Rules taken from the backup of another device point at what is here under
// the same name; what is not here goes to the selected node. A backup with
// rules and no node list says nothing about what its IDs are.
func TestImportRulesFromAnotherDevice(t *testing.T) {
	a, _, _ := deviceWithRules(t, 0)
	b, policy, node := deviceWithRules(t, 3) // the same things under other IDs
	if p := a.store.Policies()[0]; p.ID == policy {
		t.Fatal("the two devices were meant to have different IDs")
	}
	bs := b.store.Settings()
	bs.Rules, bs.FinalTarget = nil, ""
	b.store.SaveSettings(bs)

	if _, err := b.ImportBackup(backupFile(t, a, everything), BackupOptions{Rules: true}); err != nil {
		t.Fatal(err)
	}
	if got, want := ruleTargets(b.store.Settings()), fmt.Sprintf("policy:%d node:%d policy:%d", policy, node, policy); got != want {
		t.Errorf("rules from a full backup: %q, want %q", got, want)
	}
	if len(b.store.Policies()) != 1 || len(b.store.Profiles(0)) != 1 {
		t.Errorf("an import of rules changed the node list: %+v", b.store.Policies())
	}
	// the policy group is not here under that name: its rules go to the selected node
	p := b.store.Policies()[0]
	p.Name = "another name"
	b.store.SavePolicy(p)
	if _, err := b.ImportBackup(backupFile(t, a, everything), BackupOptions{Rules: true}); err != nil {
		t.Fatal(err)
	}
	if got, want := ruleTargets(b.store.Settings()), fmt.Sprintf("proxy node:%d ", node); got != want {
		t.Errorf("a policy group that is not here: %q, want %q", got, want)
	}
	// a backup of the rules alone
	if _, err := b.ImportBackup(backupFile(t, a, BackupOptions{Rules: true}), BackupOptions{Rules: true}); err != nil {
		t.Fatal(err)
	}
	if got := ruleTargets(b.store.Settings()); got != "proxy proxy " {
		t.Errorf("rules without a node list: %q", got)
	}
}

// The node list replaced, the rules kept: they find their policy group and
// node in the new list, also when only the nodes were ticked.
func TestReplaceNodesKeepsRules(t *testing.T) {
	a, _, _ := deviceWithRules(t, 0)
	extra, _ := a.store.SavePolicy(store.Policy{Name: "only on a", Match: store.PolicyKeyword, Keyword: "x", Mode: store.PolicyAuto})
	_ = extra
	full := backupFile(t, a, everything)
	for _, o := range []BackupOptions{{Nodes: true, Replace: true}, {Nodes: true, Appearance: true, Replace: true}} {
		b, policy, node := deviceWithRules(t, 3)
		gone, _ := b.store.SavePolicy(store.Policy{Name: "only on b", Match: store.PolicyKeyword, Keyword: "x", Mode: store.PolicyAuto})
		s := b.store.Settings()
		s.Rules = append(s.Rules, store.Rule{Kind: "suffix", Values: []string{"c.example"}, Target: store.PolicyTarget(gone.ID)})
		b.store.SaveSettings(s)
		if _, err := b.ImportBackup(full, o); err != nil {
			t.Fatal(err)
		}
		var newPolicy, newNode int64
		for _, p := range b.store.Policies() {
			if p.Name == "pick" {
				newPolicy = p.ID
			}
		}
		for _, n := range b.store.Profiles(0) {
			if n.Name == "home" {
				newNode = n.ID
			}
		}
		if newPolicy == policy || newNode == node {
			t.Fatal("the replaced list was meant to have other IDs")
		}
		if got, want := ruleTargets(b.store.Settings()), fmt.Sprintf("policy:%d node:%d proxy policy:%d", newPolicy, newNode, newPolicy); got != want {
			t.Errorf("%+v: targets %q, want %q", o, got, want)
		}
	}
}

// subscription serves a subscription; what it sends can be changed.
type subscription struct {
	mu     sync.Mutex
	title  string
	body   string
	server *httptest.Server
}

func newSubscription(t *testing.T, title, body string) *subscription {
	s := &subscription{title: title, body: body}
	s.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.title != "" {
			w.Header().Set("profile-title", s.title)
		}
		io.WriteString(w, s.body)
	}))
	t.Cleanup(s.server.Close)
	return s
}

func (s *subscription) set(title, body string) {
	s.mu.Lock()
	s.title, s.body = title, body
	s.mu.Unlock()
}

const twoNodes = "trojan://pw@a.example.com:443#A\ntrojan://pw@b.example.com:443#B\n"

// A subscription added without a name is called what its server calls it,
// else by its host, and keeps following the server; a name that was typed
// stays, and so does one the user gives later.
func TestSubscriptionNames(t *testing.T) {
	a, _ := testApp(t)
	web := newSubscription(t, "base64:5py65Zy6", twoNodes) // 机场
	group := func(i int) store.Group { return a.store.Groups()[i] }

	// no name: the server's title
	if _, err := a.AddSubscriptionAuto(web.server.URL+"/s?token=1", ""); err != nil {
		t.Fatal(err)
	}
	if g := group(0); g.Name != "机场" || !g.AutoName || len(a.store.Profiles(g.ID)) != 2 {
		t.Fatalf("named by the server: %+v", g)
	}
	// the provider renames itself: the next update follows
	web.set("New%20Name", twoNodes)
	if msg, err := a.UpdateSubscription(group(0).ID); err != nil || !strings.Contains(msg, "“New Name”") {
		t.Fatalf("update: %q %v", msg, err)
	}
	if g := group(0); g.Name != "New Name" || !g.AutoName {
		t.Errorf("after the provider renamed itself: %+v", g)
	}
	// renamed by hand: the user's from now on
	g := group(0)
	g.Name = "mine"
	if err := a.EditGroup(g); err != nil {
		t.Fatal(err)
	}
	web.set("Third Name", twoNodes)
	a.UpdateSubscription(g.ID)
	if g := group(0); g.Name != "mine" || g.AutoName {
		t.Errorf("a name given by hand was replaced: %+v", g)
	}
	// editing something else leaves an automatic name automatic
	plain := newSubscription(t, "", twoNodes)
	if _, err := a.AddSubscription("", plain.server.URL+"/s"); err != nil {
		t.Fatal(err)
	}
	if g := group(1); g.Name != "127.0.0.1" || !g.AutoName {
		t.Fatalf("no title: named by the host, got %+v", g)
	}
	g = group(1)
	g.UserAgent = "clash.meta"
	a.EditGroup(g)
	plain.set("Late Title", twoNodes)
	a.UpdateSubscription(g.ID)
	if g := group(1); g.Name != "Late Title" || !g.AutoName || g.UserAgent != "clash.meta" {
		t.Errorf("a title that came later: %+v", g)
	}
	// a name that was typed, or that the link carries, is the name
	if _, err := a.AddSubscriptionAuto(web.server.URL+"/typed", "typed"); err != nil {
		t.Fatal(err)
	}
	if g := group(2); g.Name != "typed" || g.AutoName {
		t.Errorf("typed name: %+v", g)
	}
	// a subscription from before names were marked, still called by its host
	old, _ := a.store.AddGroup(store.Group{Name: "127.0.0.1", URL: web.server.URL + "/old"})
	a.UpdateSubscription(old.ID)
	if g, _ := a.store.Group(old.ID); g.Name != "Third Name" || !g.AutoName {
		t.Errorf("an older subscription called by its host: %+v", g)
	}
	// an address that does not answer adds nothing when it has no name yet
	n := len(a.store.Groups())
	if _, err := a.AddSubscriptionAuto("http://127.0.0.1:1/s?token=SECRET", ""); err == nil || len(a.store.Groups()) != n {
		t.Errorf("a failed download added a group (%v)", err)
	}
	for _, line := range a.logs.Snapshot().Lines {
		if strings.Contains(line, "SECRET") {
			t.Errorf("the log shows the address of a subscription: %s", line)
		}
	}
}

const twins = "trojan://pw@a.example.com:443#A\ntrojan://pw@a.example.com:443#A again\ntrojan://pw@b.example.com:443#B\ntrojan://pw@a.example.com:443#A\n"

// Duplicates within a subscription are left out and the interface is told
// which; with the switch on they stay, and keep their IDs over updates.
func TestSubscriptionDuplicates(t *testing.T) {
	a, sh := testApp(t)
	web := newSubscription(t, "Air", twins)
	msg, err := a.AddSubscriptionAuto(web.server.URL+"/s", "")
	if err != nil || !strings.Contains(msg.Message, "（去掉了 2 个重复节点）") {
		t.Fatalf("add: %+v %v", msg, err)
	}
	g := a.store.Groups()[0]
	if n := len(a.store.Profiles(g.ID)); n != 2 {
		t.Fatalf("%d nodes, want 2", n)
	}
	told := sh.got("deduped")
	if len(told) != 1 {
		t.Fatalf("deduped events: %v", told)
	}
	want := store.Deduped{Group: "Air", GroupID: g.ID, Count: 2, Items: []store.DedupedItem{{Name: "A again", Same: "A"}, {Name: "A", Same: "A"}}}
	for name, got := range map[string]store.Deduped{"the event": *told[0].(*store.Deduped), "GetDeduped of the group": a.GetDeduped(g.ID), "GetDeduped of the last": a.GetDeduped(0)} {
		if got.Group != want.Group || got.GroupID != want.GroupID || got.Count != want.Count || !slices.Equal(got.Items, want.Items) {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
	// as the interface gets it
	if b, _ := json.Marshal(told[0]); string(b) != fmt.Sprintf(`{"group":"Air","groupId":%d,"count":2,"items":[{"name":"A again","same":"A"},{"name":"A","same":"A"}]}`, g.ID) {
		t.Errorf("the event as JSON: %s", b)
	}

	// duplicates kept
	s := a.store.Settings()
	s.KeepDuplicates = true
	a.store.SaveSettings(s)
	msg2, err := a.UpdateSubscription(g.ID)
	if err != nil || strings.Contains(msg2, "重复") || !strings.Contains(msg2, "4 个节点") || !strings.Contains(msg2, "新增 2 · 移除 0") {
		t.Fatalf("update keeping duplicates: %q %v", msg2, err)
	}
	if len(sh.got("deduped")) != 1 || a.GetDeduped(g.ID).Count != 0 || len(a.GetDeduped(g.ID).Items) != 0 {
		t.Errorf("nothing was left out, but the interface is told of %+v", a.GetDeduped(g.ID))
	}
	ids := func() []int64 { return idsOf(a.store.Profiles(g.ID)) }
	first := ids()
	for i := 0; i < 2; i++ {
		if msg, err := a.UpdateSubscription(g.ID); err != nil || strings.Contains(msg, "新增") {
			t.Fatalf("update %d: %q %v", i, msg, err)
		}
		if !slices.Equal(ids(), first) {
			t.Fatalf("IDs changed over an update: %v, were %v", ids(), first)
		}
	}
	// and left out again once the switch is off
	s.KeepDuplicates = false
	a.store.SaveSettings(s)
	if msg, _ := a.UpdateSubscription(g.ID); !strings.Contains(msg, "（去掉了 2 个重复节点）") || !strings.Contains(msg, "移除 2") {
		t.Errorf("update: %q", msg)
	}
	if n := len(sh.got("deduped")); n != 2 || a.GetDeduped(g.ID).Count != 2 {
		t.Errorf("%d deduped events, GetDeduped %+v", n, a.GetDeduped(g.ID))
	}
}

// A dropped config file follows the same switch.
func TestConfigFileDuplicates(t *testing.T) {
	config := `{"outbounds":[
{"type":"trojan","tag":"A","server":"a.example.com","server_port":443,"password":"pw","tls":{"enabled":true}},
{"type":"trojan","tag":"A copy","server":"a.example.com","server_port":443,"password":"pw","tls":{"enabled":true}}]}`
	for _, keep := range []bool{false, true} {
		a, sh := testApp(t)
		s := a.store.Settings()
		s.KeepDuplicates = keep
		a.store.SaveSettings(s)
		path := filepath.Join(t.TempDir(), "my config.json")
		os.WriteFile(path, []byte(config), 0o600)
		msg, err := a.ImportConfigFile(path)
		if err != nil {
			t.Fatal(err)
		}
		nodes := len(a.store.Profiles(a.store.CurrentGroupID()))
		if keep && (nodes != 2 || strings.Contains(msg, "重复") || len(sh.got("deduped")) != 0) {
			t.Errorf("keeping duplicates: %d nodes, %q", nodes, msg)
		}
		if !keep && (nodes != 1 || !strings.Contains(msg, "（去掉了 1 个重复节点）") || a.GetDeduped(0).Group != "my config" || a.GetDeduped(0).Items[0] != (store.DedupedItem{Name: "A copy", Same: "A"})) {
			t.Errorf("leaving duplicates out: %d nodes, %q, %+v", nodes, msg, a.GetDeduped(0))
		}
	}
}

// The whole of a group as a policy group: every node of it, as it is at
// the time, without the entries that are no nodes and without a limit.
func TestPolicyOfWholeGroup(t *testing.T) {
	a, _ := testApp(t)
	sub1, _ := a.store.AddGroup(store.Group{Name: "机场", URL: "https://a.example/s"})
	other, _ := a.store.AddGroup(store.Group{Name: "other"})
	a.store.AddProfiles(other.ID, []store.Profile{vless("elsewhere", "x.example.com")})
	var list []store.Profile
	for i := 0; i < store.MaxPolicyMembers+20; i++ {
		list = append(list, vless(fmt.Sprintf("node %03d", i), fmt.Sprintf("n%d.example.com", i)))
	}
	list = append(list, vless("剩余流量：10 GB", "info.example.com"))
	a.store.ReplaceGroupProfiles(sub1.ID, list, true)

	p, err := a.PolicyForGroup(sub1.ID)
	if err != nil || p.Match != store.PolicyAll || p.Name != "机场" {
		t.Fatalf("policy group of the subscription: %+v %v", p, err)
	}
	if n := len(a.policyMembers(p)); n != store.MaxPolicyMembers+20 {
		t.Errorf("%d members, want every node (%d)", n, store.MaxPolicyMembers+20)
	}
	if again, _ := a.PolicyForGroup(sub1.ID); again.ID != p.ID {
		t.Errorf("asked again: another policy group (%d, was %d)", again.ID, p.ID)
	}
	// the subscription changes: so do the members
	a.store.ReplaceGroupProfiles(sub1.ID, []store.Profile{vless("node 001", "n1.example.com"), vless("new", "new.example.com")}, true)
	var names []string
	for _, m := range a.PreviewPolicy(p) {
		names = append(names, m.Name)
	}
	if strings.Join(names, ",") != "node 001,new" {
		t.Errorf("members after an update: %v", names)
	}
	// saved by the editor with another mode: it keeps it
	p.Mode = store.PolicyFallback
	saved, err := a.SavePolicy(p)
	if err != nil || saved.Mode != store.PolicyFallback || saved.Match != store.PolicyAll {
		t.Errorf("saved %+v %v", saved, err)
	}
	// it needs its group
	if _, err := a.SavePolicy(store.Policy{Name: "x", Match: store.PolicyAll}); err == nil {
		t.Error("a policy group of a whole group was saved without a group")
	}
	if _, err := a.SavePolicy(store.Policy{Name: "x", Match: store.PolicyAll, GroupID: 9999}); err == nil {
		t.Error("a policy group of a group that is not there was saved")
	}
	// the group deleted: the policy group stays, like the others that were
	// narrowed to it, and has no nodes
	if err := a.DeleteGroup(sub1.ID); err != nil {
		t.Fatal(err)
	}
	if left, ok := a.store.Policy(p.ID); !ok || len(a.policyMembers(left)) != 0 {
		t.Errorf("after its group was deleted: %+v, %d members", left, len(a.policyMembers(left)))
	}
}

// The keyword condition of a policy group, on the nodes of the store.
func TestPolicyKeyword(t *testing.T) {
	a, _ := testApp(t)
	g, _ := a.store.AddGroup(store.Group{Name: "g"})
	a.store.AddProfiles(g.ID, []store.Profile{vless("香港 IEPL 01", "a.example.com"), vless("香港 BGP 02", "b.example.com"), vless("日本 IEPL 03", "c.example.com"), vless("US 04", "d.example.com")})
	for keyword, want := range map[string]string{
		"iepl":         "香港 IEPL 01,日本 IEPL 03",
		"香港 iepl":      "香港 IEPL 01",
		"香港 iepl, us":  "香港 IEPL 01,US 04",
		"bgp；04":       "香港 BGP 02,US 04",
		"nothing here": "",
	} {
		var names []string
		for _, m := range a.PreviewPolicy(store.Policy{Match: store.PolicyKeyword, Keyword: keyword}) {
			names = append(names, m.Name)
		}
		if got := strings.Join(names, ","); got != want {
			t.Errorf("keyword %q finds %q, want %q", keyword, got, want)
		}
	}
	if _, err := a.SavePolicy(store.Policy{Name: "x", Match: store.PolicyKeyword, Keyword: " ，; "}); err == nil {
		t.Error("an empty keyword condition was saved")
	}
	saved, err := a.SavePolicy(store.Policy{Name: "x", Match: store.PolicyKeyword, Keyword: "香港 iepl", Mode: store.PolicyFallback})
	if err != nil || saved.Mode != store.PolicyFallback {
		t.Errorf("saved %+v %v", saved, err)
	}
}

// Copies of a policy group, merged through the App.
func TestMergeDuplicatePoliciesInApp(t *testing.T) {
	a, _ := testApp(t)
	first, _ := a.store.SavePolicy(store.Policy{Name: "日本", Match: store.PolicyCountry, Country: "JP", Mode: store.PolicyAuto})
	second, _ := a.store.SavePolicy(store.Policy{Name: "日本", Match: store.PolicyCountry, Country: "JP", Mode: store.PolicyAuto})
	a.store.SetSelectedPolicy(second.ID)
	dups := a.DuplicatePolicies()
	if len(dups) != 1 || dups[0].Keep != second.ID || !slices.Equal(dups[0].Drop, []int64{first.ID}) {
		t.Fatalf("duplicates: %+v", dups)
	}
	if b, _ := json.Marshal(dups); string(b) != fmt.Sprintf(`[{"name":"日本","count":2,"keep":%d,"drop":[%d],"used":true}]`, second.ID, first.ID) {
		t.Errorf("as the interface gets it: %s", b)
	}
	if n, err := a.MergeDuplicatePolicies(); n != 1 || err != nil || len(a.store.Policies()) != 1 || a.store.SelectedPolicy() != second.ID {
		t.Errorf("merged %d (%v), left %+v", n, err, a.store.Policies())
	}
	if b, _ := json.Marshal(a.DuplicatePolicies()); string(b) != "[]" {
		t.Errorf("none left, as the interface gets it: %s", b)
	}
	// the flag the interfaces set once they have asked travels with the settings
	s := a.store.Settings()
	s.DupPoliciesAsked = true
	a.store.SaveSettings(s)
	if b, _ := json.Marshal(a.GetState().Settings); !strings.Contains(string(b), `"dupPoliciesAsked":true`) || !strings.Contains(string(b), `"keepDuplicates":false`) {
		t.Errorf("settings as the interface gets them: %s", b)
	}
}

// 打开时自动连接: a group used in place of a node is something to connect to;
// a failure is kept, told to the interface, and told again to one that was
// not there, once; it goes when the user disconnects.
func TestAutoConnectFailure(t *testing.T) {
	a, sh := testApp(t)
	if a.hasTarget() {
		t.Fatal("nothing is selected yet")
	}
	g, _ := a.store.AddGroup(store.Group{Name: "g"})
	nodes, _ := a.store.AddProfiles(g.ID, []store.Profile{vless("n", "n.example.com")})
	p, _ := a.SavePolicy(store.Policy{Name: "pick", Match: store.PolicyManual, Members: []int64{nodes[0].ID}, Mode: store.PolicyAuto})
	if err := a.store.SetSelectedPolicy(p.ID); err != nil || a.store.SelectedID() != 0 || !a.hasTarget() {
		t.Fatalf("a policy group alone is something to connect to (%v)", err)
	}

	// there is no core in this folder: connecting fails
	a.connectByItself()
	told := sh.got("auto-connect-failed")
	if len(told) != 1 {
		t.Fatalf("events: %v", sh.events)
	}
	f := told[0].(*ConnectFailed)
	if f.Code != CodeCoreMissing || f.Message == "" {
		t.Errorf("failure: %+v", f)
	}
	if b, _ := json.Marshal(f); !strings.HasPrefix(string(b), `{"code":"NB-CORE-001","message":"`) {
		t.Errorf("as the interface gets it: %s", b)
	}
	if st := a.GetState(); st.AutoConnectFailed == nil || st.AutoConnectFailed.Code != CodeCoreMissing {
		t.Errorf("the state does not keep it: %+v", st.AutoConnectFailed)
	}
	// no interface had drawn its page: the first that does is told, once
	a.autoStarted = true // (so that UIReady does not ask for the window here)
	a.UIReady()
	a.UIReady()
	if n := len(sh.got("auto-connect-failed")); n != 2 {
		t.Errorf("told %d times, want 2 (when it failed, and to the interface that came)", n)
	}
	// an interface that is up hears it when it happens and is not told again
	a.connectByItself()
	a.UIReady()
	if n := len(sh.got("auto-connect-failed")); n != 3 {
		t.Errorf("told %d times, want 3", n)
	}
	// the user disconnects: gone
	a.Disconnect()
	if st := a.GetState(); st.AutoConnectFailed != nil {
		t.Errorf("kept after disconnecting: %+v", st.AutoConnectFailed)
	}
	a.UIReady()
	if n := len(sh.got("auto-connect-failed")); n != 3 {
		t.Errorf("told of a failure that is gone (%d)", n)
	}
	// a connect the user makes has its own answer and keeps nothing
	a.connectByItself()
	if err := a.Connect(); err == nil {
		t.Fatal("connecting without a core worked")
	}
	if st := a.GetState(); st.AutoConnectFailed != nil {
		t.Errorf("kept after a connect of the user's: %+v", st.AutoConnectFailed)
	}
}

// Opened: a second start of NextBox connects when the switch is on, there
// is something to connect to, and nothing runs.
func TestOpened(t *testing.T) {
	a, sh := testApp(t)
	wait := func() {
		t.Helper()
		for i := 0; i < 200 && a.opening.Load(); i++ {
			time.Sleep(10 * time.Millisecond)
		}
		if a.opening.Load() {
			t.Fatal("the connect did not end")
		}
	}
	tried := func() int { return len(sh.got("auto-connect-failed")) }
	a.Opened() // nothing selected, switch off
	wait()
	g, _ := a.store.AddGroup(store.Group{Name: "g"})
	nodes, _ := a.store.AddProfiles(g.ID, []store.Profile{vless("n", "n.example.com")})
	a.store.SetSelected(nodes[0].ID)
	a.Opened() // switch off
	wait()
	if tried() != 0 {
		t.Fatal("connected with the switch off")
	}
	s := a.store.Settings()
	s.ConnectOnStart = true
	a.store.SaveSettings(s)
	a.Opened()
	wait()
	if tried() != 1 {
		t.Fatalf("opened with the switch on: %d tries", tried())
	}
	// a connect on its way: not another
	a.connecting.Add(1)
	a.Opened()
	wait()
	a.connecting.Add(-1)
	if tried() != 1 {
		t.Errorf("connected while connecting: %d tries", tried())
	}
	// showing the window from the tray is not opening
	a.ShowWindow()
	wait()
	if tried() != 1 {
		t.Errorf("showing the window connected: %d tries", tried())
	}
	// nothing to connect to
	a.store.SetSelected(0)
	a.Opened()
	wait()
	if tried() != 1 {
		t.Errorf("connected without a node: %d tries", tried())
	}
}
