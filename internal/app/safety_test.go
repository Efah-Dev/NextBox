package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nextbox/internal/backups"
	"nextbox/internal/config"
	"nextbox/internal/core"
	"nextbox/internal/store"
	"nextbox/internal/webdav"
)

// The tests of the 3.1.1 review's data-safety findings on the App's side.

func socksNode(name, server string, port int) store.Profile {
	return store.Profile{Name: name, Type: "socks", Outbound: map[string]any{"type": "socks", "server": server, "server_port": port}}
}

func nodeNames(st *store.Store) string {
	var out []string
	for _, p := range st.Profiles(0) {
		out = append(out, p.Name)
	}
	return strings.Join(out, ",")
}

// NB-03: a restore that fails changes nothing. Before, a backup whose
// settings could not be read answered "the settings are damaged" with the
// node list already replaced by the backup's.
func TestFailedRestoreChangesNothing(t *testing.T) {
	a, _ := testApp(t)
	g, _ := a.store.AddGroup(store.Group{Name: "oldgroup"})
	added, _ := a.store.AddProfiles(g.ID, []store.Profile{socksNode("old", "old.example", 1080)})
	old := added[0].ID
	a.store.SetSelected(old)
	set := a.store.Settings()
	set.Rules = append(set.Rules, store.Rule{Kind: "suffix", Values: []string{"example.org"}, Target: store.NodeTarget(old), Name: "mine"})
	if err := a.store.SaveSettings(set); err != nil {
		t.Fatal(err)
	}
	port := a.store.Settings().MixedPort
	same := func(what string) {
		t.Helper()
		re, err := store.Open(a.dataDir())
		if err != nil {
			t.Fatal(err)
		}
		for where, st := range map[string]*store.Store{"in memory": a.store, "on disk": re} {
			if got := nodeNames(st); got != "old" || st.SelectedID() != old {
				t.Errorf("%s, %s: nodes %q, selected %d", what, where, got, st.SelectedID())
			}
			target := ""
			for _, r := range st.Settings().Rules {
				if r.Name == "mine" {
					target = r.Target
				}
			}
			if target != store.NodeTarget(old) || st.Settings().MixedPort != port {
				t.Errorf("%s, %s: the rule goes to %q, port %d", what, where, target, st.Settings().MixedPort)
			}
		}
		if _, err := os.Stat(a.androidPrefsPath()); err == nil {
			t.Errorf("%s: the backup's Android preferences were kept", what)
		}
	}
	doc := func(settings string) string {
		return writeFile(t, "backup.json", []byte(`{"app":"NextBox","version":2,"platform":"windows","android":{"perApp":true},
"profiles":{"nextId":9,"groups":[{"id":1,"name":"newgroup"}],"profiles":[{"id":2,"groupId":1,"name":"new","type":"socks","outbound":{"type":"socks","server":"new.example","server_port":1080}}],"selectedId":2},
"settings":`+settings+`}`))
	}
	all := BackupOptions{Nodes: true, Settings: true, Replace: true}

	// settings that cannot be read
	_, err := a.ImportBackup(doc(`{"enableIpv6":"yes","mixedPort":7890}`), all)
	if err == nil || !strings.Contains(err.Error(), "没有改动") {
		t.Fatalf("damaged settings: %v", err)
	}
	same("damaged settings")
	// a backup DNS address that cannot be used
	if _, err := a.ImportBackup(doc(`{"remoteDnsBackup":"not an address ://"}`), all); err == nil {
		t.Errorf("a bad backup DNS was taken")
	}
	same("bad backup DNS")
	// the settings cannot be written after the node list went in
	block := filepath.Join(a.dataDir(), "settings.json.tmp")
	os.Mkdir(block, 0o755)
	_, err = a.ImportBackup(doc(`{"mixedPort":7890}`), all)
	os.Remove(block)
	if err == nil || !strings.Contains(err.Error(), "没有改动") {
		t.Fatalf("settings that cannot be written: %v", err)
	}
	if err := a.store.Flush(); err != nil {
		t.Fatal(err)
	}
	same("settings that cannot be written")
	// the node list cannot be written
	block = filepath.Join(a.dataDir(), "profiles.json.tmp")
	os.Mkdir(block, 0o755)
	_, err = a.ImportBackup(doc(`{"mixedPort":7890}`), all)
	os.Remove(block)
	if err == nil {
		t.Fatalf("a node list that cannot be written: no error")
	}
	same("a node list that cannot be written")

	// and a backup that is in order goes in
	msg, err := a.ImportBackup(doc(`{"mixedPort":7890}`), all)
	if err != nil || msg == "" {
		t.Fatalf("a good backup: %q %v", msg, err)
	}
	if got := nodeNames(a.store); got != "new" || a.store.Settings().MixedPort != 7890 {
		t.Errorf("a good backup: nodes %q, port %d", got, a.store.Settings().MixedPort)
	}
	if _, err := os.Stat(a.androidPrefsPath()); err != nil {
		t.Errorf("a good backup: its Android preferences were not kept")
	}
}

// NB-31: a node whose server was edited is untested. Before, it kept the
// failed test of the server it had, and 清理失效节点 would have deleted it.
func TestEditedNodeLosesItsResults(t *testing.T) {
	a, _ := testApp(t)
	g, _ := a.store.AddGroup(store.Group{Name: "own"})
	added, _ := a.store.AddProfiles(g.ID, []store.Profile{socksNode("n", "192.0.2.1", 1080)})
	id := added[0].ID
	results := func() {
		a.store.SetLatency(id, -1, "timeout", 10, "url")
		a.store.SetExit(id, "192.0.2.111", "JP", "", "", 10)
		a.store.SetCountry(id, "JP", "192.0.2.111", store.CountryExit, 10)
		a.store.SetSpeed(id, 1<<20, "", "", 10)
		a.store.SetUnlock(id, []store.UnlockResult{{Service: "x", Status: "yes"}}, 10)
		a.store.AddTraffic(id, 5, 7)
	}
	results()
	// a new name only: everything stays
	p, _ := a.store.Profile(id)
	p.Name = "renamed"
	saved, err := a.SaveProfile(p)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Latency != -1 || saved.ExitIP == "" || saved.Speed == 0 || saved.Country != "JP" || saved.UnlockAt == 0 {
		t.Errorf("a renamed node lost results: %+v", saved)
	}
	// as the editor sends it: the whole node back, with another server
	p, _ = a.store.Profile(id)
	p.Outbound = map[string]any{"type": "socks", "server": "192.0.2.9", "server_port": 1080}
	saved, err = a.SaveProfile(p)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Latency != 0 || saved.TestedAt != 0 || saved.LatencyError != "" || saved.ExitIP != "" || saved.ExitAt != 0 ||
		saved.Speed != 0 || saved.SpeedAt != 0 || saved.Country != "" || saved.CountryIP != "" || saved.UnlockAt != 0 {
		t.Errorf("a node on another server kept results: %+v", saved)
	}
	if saved.Upload != 5 || saved.Download != 7 {
		t.Errorf("the traffic counters went: %+v", saved)
	}
	if dead, untested := a.store.Dead(g.ID); len(dead) != 0 || untested != 1 {
		t.Errorf("Dead lists %d node(s), %d untested; want none and 1", len(dead), untested)
	}
	// the editor sending the node without its results changes nothing about that
	results()
	q := store.Profile{ID: id, GroupID: g.ID, Name: "n", Outbound: map[string]any{"type": "socks", "server": "192.0.2.9", "server_port": 1080}}
	if saved, _ = a.SaveProfile(q); saved.Latency != -1 || saved.ExitIP == "" {
		t.Errorf("an unchanged server, sent without results: %+v", saved)
	}
}

// NB-14: an update in which a proxy-provider did not download keeps the
// nodes there were and says on the group that it read only a part, until an
// update reads all of it. Before, that provider's nodes were removed.
func TestPartialUpdateKeepsNodes(t *testing.T) {
	var base string
	var down atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/clash":
			w.Write([]byte("mixed-port: 7890\nproxy-providers:\n" +
				"  one: {type: http, url: '" + base + "/p1'}\n" +
				"  two: {type: http, url: '" + base + "/p2'}\n" +
				"proxy-groups:\n  - {name: Proxy, type: select, use: [one, two]}\n"))
		case "/p1":
			w.Write([]byte("proxies:\n  - {name: HK 1, type: trojan, server: h.example, port: 443, password: p}\n"))
		case "/p2":
			if down.Load() {
				http.Error(w, "busy", http.StatusServiceUnavailable)
				return
			}
			w.Write([]byte("proxies:\n  - {name: US 1, type: trojan, server: u.example, port: 443, password: p}\n"))
		}
	}))
	defer srv.Close()
	base = srv.URL
	a, _ := testApp(t)
	if _, err := a.AddSubscriptionAuto(base+"/clash", "sub"); err != nil {
		t.Fatal(err)
	}
	g := a.store.Groups()[0]
	before := a.store.Profiles(g.ID)
	if len(before) != 2 || g.Partial != nil {
		t.Fatalf("first update: %d nodes, partial %+v", len(before), g.Partial)
	}
	down.Store(true)
	msg, err := a.UpdateSubscription(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	now := a.store.Profiles(g.ID)
	if len(now) != 2 || now[0].ID != before[0].ID || now[1].ID != before[1].ID || now[1].Gone {
		t.Errorf("one provider down: the group holds %+v", now)
	}
	g, _ = a.store.Group(g.ID)
	if g.Partial == nil || g.Partial.Sources != 2 || g.Partial.Failed != 1 {
		t.Errorf("one provider down: the group says %+v", g.Partial)
	}
	if !strings.Contains(msg, "只读到一部分：2 个来源里有 1 个没下载到") {
		t.Errorf("one provider down: the message is %q", msg)
	}
	// a subscription that is added while a provider is down says so too
	if _, err := a.AddSubscriptionAuto(base+"/clash", ""); err != nil {
		t.Fatal(err)
	}
	groups := a.store.Groups()
	if second := groups[len(groups)-1]; second.Partial == nil || len(a.store.Profiles(second.ID)) != 1 {
		t.Errorf("added while a provider is down: %+v, %d nodes", second.Partial, len(a.store.Profiles(second.ID)))
	}
	// read in full: the state goes
	down.Store(false)
	if _, err := a.UpdateSubscription(g.ID); err != nil {
		t.Fatal(err)
	}
	if g, _ = a.store.Group(g.ID); g.Partial != nil || len(a.store.Profiles(g.ID)) != 2 {
		t.Errorf("all providers up again: %+v, %d nodes", g.Partial, len(a.store.Profiles(g.ID)))
	}
}

// NB-29: a new start-up password keeps the WebDAV settings and the daily
// backups readable.
func TestSetEncryptionKeepsBackups(t *testing.T) {
	a, _ := testApp(t)
	g, _ := a.store.AddGroup(store.Group{Name: "own"})
	a.store.AddProfiles(g.ID, []store.Profile{socksNode("n", "192.0.2.1", 1080)})
	if err := a.SetEncryption(store.EncryptPassword, "secret1"); err != nil {
		t.Fatal(err)
	}
	c := webdav.Config{URL: "https://dav.example/dav/", User: "me", Password: "p", Dir: "one", Auto: webdav.AutoOnChange}
	if err := a.SaveWebDAV(c); err != nil {
		t.Fatal(err)
	}
	a.localBackupDaily()
	if len(a.LocalBackups()) != 1 {
		t.Fatalf("no daily backup was written")
	}
	for _, step := range [][2]string{{store.EncryptPassword, "secret2"}, {store.EncryptNone, ""}, {store.EncryptPassword, "secret3"}} {
		if err := a.SetEncryption(step[0], step[1]); err != nil {
			t.Fatal(err)
		}
		if got := a.GetWebDAV(); got != c {
			t.Errorf("after %q: the WebDAV settings read %+v", step[0], got)
		}
		if _, err := backups.Read(a.store, a.dataDir(), backups.TodayName()); err != nil {
			t.Errorf("after %q: today's backup: %v", step[0], err)
		}
	}
}

// ---------------------------------------------------------------- NB-11, NB-16

// armed makes a an App whose core "runs" the configuration a start would
// build now (as startLocked puts it together), and counts the restarts
// reconnectIfUsed asks for instead of making them.
func armed(t *testing.T, a *App) (restarts *int, arm func()) {
	t.Helper()
	n := 0
	old := reconnectUsed
	reconnectUsed = func(*App) { n++ }
	t.Cleanup(func() { reconnectUsed = old })
	arm = func() {
		t.Helper()
		s := a.store.Settings()
		var node *store.Profile
		if p, ok := a.store.Profile(a.store.SelectedID()); ok {
			node = &p
		}
		policy, members, err := a.policyForConnect()
		if err != nil {
			t.Fatal(err)
		}
		if policy.ID != 0 && node == nil {
			node = &members[0]
		}
		if node == nil {
			t.Fatal("nothing to connect with")
		}
		in := config.Input{Settings: s, Node: node, Member: a.store.Profile}
		in.Policies = a.policyInputs(s)
		in.Pinned = config.PinnedNodes(s, a.store.Profile)
		if policy.ID != 0 {
			in.Main = policy.ID
			in.Policies = append(in.Policies, config.PolicyInput{Policy: policy, Members: members})
		}
		for _, p := range a.store.Profiles(node.GroupID) {
			if p.ID != node.ID {
				in.Nodes = append(in.Nodes, p)
			}
		}
		a.mu.Lock()
		a.proc = new(core.Process)
		a.runningID, a.runningPolicy = node.ID, policy.ID
		a.used = a.usedNodes(in)
		a.mu.Unlock()
	}
	return &n, arm
}

func moved(t *testing.T, a *App, id int64, port int) {
	t.Helper()
	p, ok := a.store.Profile(id)
	if !ok {
		t.Fatalf("node %d is not there", id)
	}
	p.Outbound = map[string]any{"type": "socks", "server": "192.0.2.50", "server_port": port}
	if _, err := a.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
}

func lastLog(a *App) string {
	lines := a.logs.Snapshot().Lines
	if len(lines) == 0 {
		return ""
	}
	return lines[len(lines)-1]
}

// An edit or the removal of a node the running core works with restarts it:
// the running node, a member of a policy group the rules use, a node a rule
// sends traffic to, and what any of them is dialed through. Nodes that are
// only loaded beside the running one do not.
func TestReconnectWhenUsedNodeChanges(t *testing.T) {
	a, _ := testApp(t)
	g, _ := a.store.AddGroup(store.Group{Name: "own"})
	added, _ := a.store.AddProfiles(g.ID, []store.Profile{
		socksNode("run", "192.0.2.1", 1080), socksNode("beside", "192.0.2.2", 1080),
		socksNode("member", "192.0.2.3", 1080), socksNode("pinned", "192.0.2.4", 1080), socksNode("front", "192.0.2.5", 1080),
	})
	run, beside, member, pinned, front := added[0].ID, added[1].ID, added[2].ID, added[3].ID, added[4].ID
	other, _ := a.store.AddGroup(store.Group{Name: "elsewhere"})
	far, _ := a.store.AddProfiles(other.ID, []store.Profile{socksNode("far member", "192.0.2.6", 1080), socksNode("far", "192.0.2.7", 1080)})
	pol, err := a.SavePolicy(store.Policy{Name: "pick", Match: store.PolicyManual, Members: []int64{member, far[0].ID}, Mode: store.PolicySelect})
	if err != nil {
		t.Fatal(err)
	}
	s := a.store.Settings()
	s.RouteMode = "rule"
	s.Rules = append(s.Rules,
		store.Rule{Kind: "suffix", Values: []string{"a.example"}, Target: store.PolicyTarget(pol.ID)},
		store.Rule{Kind: "suffix", Values: []string{"b.example"}, Target: store.NodeTarget(pinned)})
	if err := a.store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	a.store.SetSelected(run)
	restarts, arm := armed(t, a)
	expect := func(what string, want int, line string) {
		t.Helper()
		if *restarts != want {
			t.Errorf("%s: %d restart(s), want %d", what, *restarts, want)
		}
		if line != "" && !strings.Contains(lastLog(a), line) {
			t.Errorf("%s: the log says %q, want %q", what, lastLog(a), line)
		}
		*restarts = 0
		arm()
	}
	arm()

	moved(t, a, beside, 2001)
	expect("a node that is only loaded", 0, "")
	moved(t, a, far[1].ID, 2001)
	expect("a node of another group", 0, "")
	p, _ := a.store.Profile(run)
	p.Name = "run renamed"
	a.SaveProfile(p)
	expect("a new name for the running node", 0, "")

	moved(t, a, run, 2002)
	expect("the running node", 1, "正在使用的节点“run renamed”改了")
	moved(t, a, member, 2003)
	expect("a member of a policy group in use", 1, "“member”改了")
	moved(t, a, far[0].ID, 2004)
	expect("a member in another group", 1, "“far member”改了")
	moved(t, a, pinned, 2005)
	expect("a node a rule sends traffic to", 1, "“pinned”改了")

	// the front node of the group: every node of it is dialed through it
	gg, _ := a.store.Group(g.ID)
	gg.Front = front
	a.store.UpdateGroup(gg)
	arm()
	moved(t, a, front, 2006)
	expect("the front node", 1, "改了")
	gg.Front = 0
	a.store.UpdateGroup(gg)
	arm()

	// bound to another network adapter
	a.store.SetInterface([]int64{member}, "Ethernet 2")
	a.reconnectIfUsed()
	expect("a member bound to another adapter", 1, "“member”改了")

	// a chain proxy that runs: an edit of a hop, and of the chain itself
	chain, err := a.SaveChain(ChainInput{GroupID: g.ID, Name: "chain", Chain: []int64{beside, front}})
	if err != nil {
		t.Fatal(err)
	}
	a.store.SetSelected(chain.ID)
	arm()
	moved(t, a, beside, 2007)
	expect("a hop of the running chain", 1, "“chain”改了")
	if _, err := a.SaveChain(ChainInput{ID: chain.ID, GroupID: g.ID, Name: "chain", Chain: []int64{front, beside}}); err != nil {
		t.Fatal(err)
	}
	expect("the running chain's hops in another order", 1, "“chain”改了")
	a.store.SetSelected(run)
	arm()

	// removed: a member and a rule's node restart the core
	if err := a.DeleteProfiles([]int64{far[0].ID}); err != nil {
		t.Fatal(err)
	}
	expect("a member deleted", 1, "正在使用的节点“far member”不在了")
	if err := a.DeleteProfiles([]int64{member, pinned}); err != nil {
		t.Fatal(err)
	}
	expect("two nodes in use deleted", 1, "正在使用的 2 个节点改了或不在了")
	// the running node itself: the connection stays as it is, as before
	if err := a.DeleteProfiles([]int64{run}); err != nil {
		t.Fatal(err)
	}
	if *restarts != 0 {
		t.Errorf("the running node deleted: %d restart(s), want none", *restarts)
	}
	// not connected: nothing to restart
	a.store.SetSelected(beside)
	arm()
	a.mu.Lock()
	a.proc = nil
	a.mu.Unlock()
	moved(t, a, beside, 2008)
	if *restarts != 0 {
		t.Errorf("not connected: %d restart(s)", *restarts)
	}
}

// Through a policy group, the member it uses being deleted restarts the
// core (the group picks another); the last member going leaves it alone.
func TestReconnectThroughPolicy(t *testing.T) {
	a, _ := testApp(t)
	g, _ := a.store.AddGroup(store.Group{Name: "own"})
	added, _ := a.store.AddProfiles(g.ID, []store.Profile{socksNode("one", "192.0.2.1", 1080), socksNode("two", "192.0.2.2", 1080)})
	pol, err := a.SavePolicy(store.Policy{Name: "all", Match: store.PolicyAll, GroupID: g.ID, Mode: store.PolicyAuto})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.store.SetSelectedPolicy(pol.ID); err != nil {
		t.Fatal(err)
	}
	restarts, arm := armed(t, a)
	arm()
	if err := a.DeleteProfiles([]int64{added[0].ID}); err != nil {
		t.Fatal(err)
	}
	if *restarts != 1 {
		t.Errorf("the member in use deleted: %d restart(s), want 1", *restarts)
	}
	*restarts = 0
	arm()
	if err := a.DeleteProfiles([]int64{added[1].ID}); err != nil {
		t.Fatal(err)
	}
	if *restarts != 0 {
		t.Errorf("the last member deleted: %d restart(s), want none (nothing to connect with)", *restarts)
	}
}

// NB-16: an update of a subscription that moves a node in use to another
// server restarts the core; several updated together restart it once.
func TestReconnectAfterSubscriptionUpdate(t *testing.T) {
	var port atomic.Int64
	port.Store(443)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("trojan://pass@one.example.com:" + strconv.FormatInt(port.Load(), 10) + "#one\ntrojan://pass@two.example.com:443#two\n"))
	}))
	defer srv.Close()
	a, _ := testApp(t)
	if _, err := a.AddSubscriptionAuto(srv.URL+"/a", "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AddSubscriptionAuto(srv.URL+"/b", "second"); err != nil {
		t.Fatal(err)
	}
	groups := a.store.Groups()
	one := a.store.Profiles(groups[0].ID)[0]
	a.store.SetSelected(one.ID)
	// a rule sends traffic to the second subscription's copy of the node
	s := a.store.Settings()
	s.RouteMode = "rule"
	s.Rules = append(s.Rules, store.Rule{Kind: "suffix", Values: []string{"b.example"}, Target: store.NodeTarget(a.store.Profiles(groups[1].ID)[0].ID)})
	a.store.SaveSettings(s)
	restarts, arm := armed(t, a)
	arm()

	if _, err := a.UpdateSubscription(groups[0].ID); err != nil {
		t.Fatal(err)
	}
	if *restarts != 0 {
		t.Fatalf("an update that changed nothing: %d restart(s)", *restarts)
	}
	port.Store(8443)
	if _, err := a.UpdateSubscription(groups[0].ID); err != nil {
		t.Fatal(err)
	}
	if now, _ := a.store.Profile(one.ID); now.Port() != 8443 {
		t.Fatalf("the node did not move: %+v", now)
	}
	if *restarts != 1 {
		t.Errorf("the running node moved to another port: %d restart(s), want 1", *restarts)
	}
	found := false
	for _, l := range a.logs.Snapshot().Lines {
		found = found || strings.Contains(l, "正在使用的节点“one”改了，重新连接")
	}
	if !found {
		t.Errorf("the log does not say why: %q", a.logs.Snapshot().Lines)
	}

	// both subscriptions together: the restart waits for the end, and is one
	*restarts = 0
	port.Store(9443)
	arm()
	a.mu.Lock()
	a.holdRestart, a.heldRestart = 1, false
	a.mu.Unlock()
	for _, g := range groups {
		if _, err := a.UpdateSubscription(g.ID); err != nil {
			t.Fatal(err)
		}
	}
	a.mu.Lock()
	held := a.heldRestart
	a.holdRestart = 0
	a.mu.Unlock()
	if *restarts != 0 || !held {
		t.Errorf("updated together: %d restart(s) before the end, one waiting: %v", *restarts, held)
	}
}

// The same with the real core: a start notes the nodes it loads, and an
// edit of the running one really restarts it.
func TestReconnectLive(t *testing.T) {
	bin := liveCore(t)
	base := t.TempDir()
	os.MkdirAll(filepath.Join(base, "core"), 0o755)
	if err := os.Link(bin, filepath.Join(base, "core", "NextBoxCore.exe")); err != nil {
		b, err := os.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(base, "core", "NextBoxCore.exe"), b, 0o755)
	}
	st, err := store.Open(filepath.Join(base, "config"))
	if err != nil {
		t.Fatal(err)
	}
	mixed, _ := core.FreePort()
	s := st.Settings()
	s.MixedPort, s.SystemProxy, s.TunEnabled, s.RouteMode, s.StallMonitorOff = mixed, false, false, "global", true
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	added, err := st.AddProfiles(st.Groups()[0].ID, []store.Profile{socksNode("run", "127.0.0.1", 9), socksNode("beside", "127.0.0.1", 9)})
	if err != nil {
		t.Fatal(err)
	}
	st.SetSelected(added[0].ID)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx, baseDir: base, store: st, logs: newLogBuffer(500)}
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect()
	state := func() (*core.Process, int) {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.proc, len(a.used)
	}
	first, noted := state()
	if first == nil || noted != 2 {
		t.Fatalf("after the start: running %v, %d nodes noted", first != nil, noted)
	}
	moved(t, a, added[1].ID, 10)
	time.Sleep(500 * time.Millisecond)
	if now, _ := state(); now != first {
		t.Fatalf("an edit of a node that is only loaded restarted the core")
	}
	moved(t, a, added[0].ID, 10)
	deadline := time.Now().Add(40 * time.Second)
	for {
		now, noted := state()
		if now != nil && now != first && noted == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("an edit of the running node did not restart the core; log:\n%s", strings.Join(a.logs.Snapshot().Lines, "\n"))
		}
		time.Sleep(200 * time.Millisecond)
	}
	if why := a.usedChange(); why != "" {
		t.Errorf("after the restart there is still a reason for one: %s", why)
	}
}
