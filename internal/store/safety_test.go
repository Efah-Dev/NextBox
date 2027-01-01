package store

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// The tests of the 3.1.1 review's data-safety findings: nodes and settings
// are not lost, replaced or mixed up by a failed save or an update that read
// only part of a subscription.

func linkNode(name, server string, link int) Profile {
	return Profile{Name: name, Type: "socks", Link: link, Outbound: map[string]any{"type": "socks", "server": server, "server_port": 1080}}
}

func serverOf(p Profile) string { s, _ := p.Outbound["server"].(string); return s }

// blockWrites keeps a file of the store from being written (the name of its
// temporary file is taken by a folder) until the returned function is called.
func blockWrites(t *testing.T, dir, file string) (release func()) {
	t.Helper()
	block := filepath.Join(dir, file+".tmp")
	if err := os.Mkdir(block, 0o755); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Remove(block); err != nil {
			t.Fatal(err)
		}
	}
}

// NB-17: the settings the store hands out are the caller's own. Switching
// the scheme on a copy that is never saved must not empty a scheme's table
// inside the store.
func TestSettingsAreCopies(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	set := s.Settings()
	set.Rules = append(set.Rules, Rule{Kind: "suffix", Values: []string{"example.org"}, Target: TargetDirect, Name: "mine"})
	if err := s.SaveSettings(set); err != nil {
		t.Fatal(err)
	}
	set = s.Settings()
	id := set.AddScheme("two", -1)
	set.UseScheme(id)
	if err := s.SaveSettings(set); err != nil {
		t.Fatal(err)
	}
	own := func(st Settings, scheme int64) (n int) {
		for _, c := range st.Schemes {
			if c.ID == scheme {
				for _, r := range c.Rules {
					if !r.IsStep() {
						n++
					}
				}
			}
		}
		return n
	}
	if got := own(s.Settings(), 0); got != 1 {
		t.Fatalf("scheme 0 holds %d rules of the user, want 1", got)
	}
	c := s.Settings()
	c.UseScheme(0) // on a copy; never saved
	c.Scenes[0].Enabled = !c.Scenes[0].Enabled
	if got := s.Settings(); got.SchemeID != id || own(got, 0) != 1 {
		t.Errorf("a copy changed the store: scheme in use %d (want %d), scheme 0 holds %d rules (want 1)", got.SchemeID, id, own(got, 0))
	}
	// and the settings a caller saved stay its own afterwards
	mine := s.Settings()
	if err := s.SaveSettings(mine); err != nil {
		t.Fatal(err)
	}
	mine.Rules[0].Target = TargetBlock
	mine.Schemes[0].Name = "changed after the save"
	if got := s.Settings(); got.Rules[0].Target == TargetBlock || got.Schemes[0].Name == "changed after the save" {
		t.Errorf("the store kept the caller's lists: %+v", got.Schemes[0])
	}
	// any later save must find the table where it was
	fresh := s.Settings()
	fresh.MixedPort++
	if err := s.SaveSettings(fresh); err != nil {
		t.Fatal(err)
	}
	if got := own(open(t, dir).Settings(), 0); got != 1 {
		t.Errorf("after a restart scheme 0 holds %d rules of the user, want 1", got)
	}
}

// Clone shares no list with the original, whatever lists Settings has: a
// field added later fails here until Clone copies it.
func TestSettingsCloneSharesNothing(t *testing.T) {
	var s Settings
	fill(reflect.ValueOf(&s).Elem())
	c := s.Clone()
	if !reflect.DeepEqual(s, c) {
		t.Fatalf("the clone differs")
	}
	shared(t, "Settings", reflect.ValueOf(s), reflect.ValueOf(c))
	// nil stays nil: "rules": null and "rules": [] are written differently
	if c := (Settings{}).Clone(); c.Rules != nil || c.Scenes != nil || c.Schemes != nil || c.Hotkeys != nil {
		t.Errorf("empty lists appeared: %+v", c)
	}
}

// fill gives every list and map of v one element, through all levels.
func fill(v reflect.Value) {
	switch v.Kind() {
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			fill(v.Field(i))
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0))
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(reflect.Zero(v.Type().Key()), reflect.Zero(v.Type().Elem()))
	case reflect.String:
		v.SetString("x")
	}
}

// shared reports every list and map a and b have in common.
func shared(t *testing.T, path string, a, b reflect.Value) {
	switch a.Kind() {
	case reflect.Struct:
		for i := 0; i < a.NumField(); i++ {
			shared(t, path+"."+a.Type().Field(i).Name, a.Field(i), b.Field(i))
		}
	case reflect.Slice:
		if a.Len() > 0 && a.Pointer() == b.Pointer() {
			t.Errorf("%s is shared with the clone", path)
		}
		for i := 0; i < a.Len() && i < b.Len(); i++ {
			shared(t, path+"[]", a.Index(i), b.Index(i))
		}
	case reflect.Map:
		if a.Len() > 0 && a.Pointer() == b.Pointer() {
			t.Errorf("%s is shared with the clone", path)
		}
	}
}

// NB-15: a change that cannot be written did not happen. Before, it stayed
// in memory and the next save of anything wrote it down.
func TestFailedSaveIsUndone(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	g, _ := s.AddGroup(Group{Name: "own"})
	added, err := s.AddProfiles(g.ID, []Profile{linkNode("n", "x.example", 0)})
	if err != nil {
		t.Fatal(err)
	}
	id := added[0].ID
	names := func(st *Store) string {
		var out []string
		for _, p := range st.Profiles(0) {
			out = append(out, p.Name)
		}
		return strings.Join(out, ",")
	}

	release := blockWrites(t, dir, "profiles.json")
	if err := s.DeleteProfiles([]int64{id}); err == nil {
		t.Fatal("the delete reported no error")
	}
	if got := names(s); got != "n" {
		t.Errorf("after a delete that failed memory holds %q, want the node", got)
	}
	if _, err := s.AddGroup(Group{Name: "second"}); err == nil || len(s.Groups()) != 1 {
		t.Errorf("a group that could not be saved is there: %v, %d groups", err, len(s.Groups()))
	}
	if _, err := s.ImportData([]byte(`{"nextId":9,"groups":[{"id":1,"name":"new"}],"profiles":[{"id":2,"groupId":1,"name":"newnode","type":"socks","outbound":{"type":"socks","server":"n.example","server_port":1}}]}`), true); err == nil {
		t.Fatal("the import reported no error")
	}
	if got := names(s); got != "n" {
		t.Errorf("after an import that failed memory holds %q, want the list there was", got)
	}
	if err := s.ReplaceGroupProfiles(g.ID, nil, false); err == nil || names(s) != "n" {
		t.Errorf("after an update that failed: %v, memory holds %q", err, names(s))
	}
	// results wait in memory for a save that works: Flush has nothing to undo
	s.SetLatency(id, 80, "", 10, "url")
	if err := s.Flush(); err == nil {
		t.Fatal("Flush reported no error")
	}
	if p, _ := s.Profile(id); p.Latency != 80 {
		t.Errorf("a Flush that failed dropped the result: %+v", p)
	}
	release()
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	re := open(t, dir)
	if got := names(re); got != "n" {
		t.Errorf("on disk after the next save: %q, want the node", got)
	}
	if p, _ := re.Profile(id); p.Latency != 80 {
		t.Errorf("the result was not saved: %+v", p)
	}

	// the settings
	release = blockWrites(t, dir, "settings.json")
	set := s.Settings()
	was := set.MixedPort
	set.MixedPort = was + 1
	if err := s.SaveSettings(set); err == nil {
		t.Fatal("SaveSettings reported no error")
	}
	if got := s.Settings().MixedPort; got != was {
		t.Errorf("settings that could not be saved are in use: port %d, want %d", got, was)
	}
	release()
}

// A new start-up password that cannot be written is not the password: the
// file is still sealed with the old one.
func TestFailedPasswordChangeKeepsTheKey(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	g, _ := s.AddGroup(Group{Name: "own"})
	s.AddProfiles(g.ID, []Profile{linkNode("n", "x.example", 0)})
	if err := s.SetEncryption(EncryptPassword, "secret1"); err != nil {
		t.Fatal(err)
	}
	release := blockWrites(t, dir, "profiles.json")
	if err := s.SetEncryption(EncryptPassword, "secret2"); err == nil {
		t.Fatal("no error")
	}
	release()
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	re := open(t, dir)
	if err := re.Unlock("secret1"); err != nil {
		t.Errorf("the old password no longer opens the list: %v", err)
	}
	if len(re.Profiles(0)) != 1 {
		t.Errorf("the list was not read back")
	}
}

// A snapshot puts the node list and the settings back as they were.
func TestSnapshotRestore(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	g, _ := s.AddGroup(Group{Name: "own"})
	added, _ := s.AddProfiles(g.ID, []Profile{linkNode("n", "x.example", 0)})
	s.SetSelected(added[0].ID)
	set := s.Settings()
	set.Rules = append(set.Rules, Rule{Kind: "suffix", Values: []string{"example.org"}, Target: NodeTarget(added[0].ID), Name: "mine"})
	s.SaveSettings(set)
	snap, err := s.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportData([]byte(`{"nextId":9,"groups":[{"id":1,"name":"new"}],"profiles":[{"id":2,"groupId":1,"name":"newnode","type":"socks","outbound":{"type":"socks","server":"n.example","server_port":1}}],"selectedId":2}`), true); err != nil {
		t.Fatal(err)
	}
	set = s.Settings()
	set.Rules = nil
	s.SaveSettings(set)
	if err := s.Restore(snap); err != nil {
		t.Fatal(err)
	}
	for _, st := range []*Store{s, open(t, dir)} {
		list := st.Profiles(0)
		if len(list) != 1 || list[0].Name != "n" || st.SelectedID() != added[0].ID {
			t.Errorf("nodes after the restore: %+v, selected %d", list, st.SelectedID())
		}
		found := false
		for _, r := range st.Settings().Rules {
			found = found || r.Name == "mine" && r.Target == NodeTarget(added[0].ID)
		}
		if !found {
			t.Errorf("the rule is not back: %+v", st.Settings().Rules)
		}
	}
}

// NB-05: a link that could not be read keeps its nodes, and their IDs: a
// node of another link that carries the same name is another node.
func TestFailedLinkKeepsItsNodes(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://a.example/1", MoreURLs: []string{"https://b.example/2"}})
	s.ReplaceGroupProfiles(g.ID, []Profile{linkNode("HK", "a1.example", 0), linkNode("JP", "b1.example", 1)}, true)
	hkA := s.Profiles(g.ID)[0].ID
	s.SetFavorite([]int64{hkA}, true)
	// link 0 fails; link 1 now also lists an "HK", on a server of its own
	if err := s.ReplaceGroupProfilesExcept(g.ID, []Profile{linkNode("JP", "b1.example", 1), linkNode("HK", "b2.example", 1)}, true, map[int]bool{0: true}); err != nil {
		t.Fatal(err)
	}
	p, ok := s.Profile(hkA)
	if !ok || serverOf(p) != "a1.example" || p.Link != 0 || !p.Favorite || p.Gone {
		t.Errorf("the node of the link that failed: %+v (there: %v)", p, ok)
	}
	var hkB int64
	for _, n := range s.Profiles(g.ID) {
		if n.Name == "HK" && n.Link == 1 {
			hkB = n.ID
			if n.Favorite || serverOf(n) != "b2.example" {
				t.Errorf("the other link's node of that name: %+v", n)
			}
		}
	}
	if hkB == 0 || hkB == hkA {
		t.Fatalf("the other link's HK has ID %d (the failed link's: %d)", hkB, hkA)
	}
	// link 0 is back: each node is who it was
	s.ReplaceGroupProfilesExcept(g.ID, []Profile{linkNode("HK", "a1.example", 0), linkNode("JP", "b1.example", 1), linkNode("HK", "b2.example", 1)}, true, nil)
	if p, _ := s.Profile(hkA); serverOf(p) != "a1.example" || !p.Favorite {
		t.Errorf("after the link is back: %+v", p)
	}
	if p, _ := s.Profile(hkB); serverOf(p) != "b2.example" || p.Favorite {
		t.Errorf("after the link is back, the other one: %+v", p)
	}

	// twins of one name in both links; B's moves to another server while A
	// cannot be read: it is B's that moved
	s2 := open(t, t.TempDir())
	g2, _ := s2.AddGroup(Group{Name: "sub", URL: "https://a.example/1", MoreURLs: []string{"https://b.example/2"}})
	s2.ReplaceGroupProfiles(g2.ID, []Profile{linkNode("HK", "a1.example", 0), linkNode("HK", "b1.example", 1)}, true)
	before := s2.Profiles(g2.ID)
	s2.ReplaceGroupProfilesExcept(g2.ID, []Profile{linkNode("HK", "b2.example", 1)}, true, map[int]bool{0: true})
	if p, _ := s2.Profile(before[0].ID); serverOf(p) != "a1.example" || p.Link != 0 {
		t.Errorf("twins: the failed link's node is now %+v", p)
	}
	if p, _ := s2.Profile(before[1].ID); serverOf(p) != "b2.example" || p.Link != 1 {
		t.Errorf("twins: the other link's node is now %+v", p)
	}
	if n := len(s2.Profiles(g2.ID)); n != 2 {
		t.Errorf("twins: %d nodes, want 2", n)
	}
}

// NB-04: a node the user added keeps its server. A subscription node of the
// same name takes it over only when it connects the same way; otherwise the
// two stand side by side.
func TestOwnNodeKeepsItsServer(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	s.ReplaceGroupProfiles(g.ID, []Profile{linkNode("a", "a.example", 0)}, false)
	mine, err := s.SaveProfile(Profile{GroupID: g.ID, Name: "mine", Type: "socks", Outbound: linkNode("mine", "192.0.2.1", 0).Outbound})
	if err != nil {
		t.Fatal(err)
	}
	s.SetFavorite([]int64{mine.ID}, true)
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{linkNode("a", "a.example", 0), linkNode("mine", "192.0.2.2", 0)}, true); err != nil {
		t.Fatal(err)
	}
	p, ok := s.Profile(mine.ID)
	if !ok || !p.Own || serverOf(p) != "192.0.2.1" || !p.Favorite {
		t.Errorf("the user's node: %+v (there: %v)", p, ok)
	}
	var twin Profile
	for _, n := range s.Profiles(g.ID) {
		if n.Name == "mine" && n.ID != mine.ID {
			twin = n
		}
	}
	if twin.ID == 0 || twin.Own || twin.Favorite || serverOf(twin) != "192.0.2.2" {
		t.Errorf("the subscription's node of that name: %+v", twin)
	}
	// the same way to connect: the subscription's from now on, as before
	if err := s.ReplaceGroupProfiles(g.ID, []Profile{linkNode("a", "a.example", 0), linkNode("mine", "192.0.2.2", 0), linkNode("mine", "192.0.2.1", 0)}, true); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Profile(mine.ID); p.Own || serverOf(p) != "192.0.2.1" || !p.Favorite {
		t.Errorf("listed by the subscription with the same server: %+v", p)
	}

	// the user's node stands first in the group and the subscription's twin
	// moves to another server: it is the twin that moved
	s3 := open(t, t.TempDir())
	g3, _ := s3.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	s3.ReplaceGroupProfiles(g3.ID, []Profile{linkNode("mine", "sub.example", 0)}, false)
	subID := s3.Profiles(g3.ID)[0].ID
	m3, _ := s3.SaveProfile(Profile{GroupID: g3.ID, Name: "mine", Type: "socks", Outbound: linkNode("mine", "192.0.2.1", 0).Outbound})
	s3.ReorderProfiles(g3.ID, []int64{m3.ID, subID})
	s3.ReplaceGroupProfiles(g3.ID, []Profile{linkNode("mine", "sub2.example", 0)}, true)
	if p, _ := s3.Profile(m3.ID); !p.Own || serverOf(p) != "192.0.2.1" {
		t.Errorf("own node first: %+v", p)
	}
	if p, _ := s3.Profile(subID); p.Own || serverOf(p) != "sub2.example" {
		t.Errorf("own node first, the subscription's: %+v", p)
	}
	if n := len(s3.Profiles(g3.ID)); n != 2 {
		t.Errorf("own node first: %d nodes, want 2", n)
	}
}

// NB-14 (the store's part): a link that was read only in part brings its
// nodes as ever and keeps the ones it had before.
func TestPartialLinkKeepsItsNodes(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	s.ReplaceGroupProfiles(g.ID, []Profile{linkNode("HK 1", "h.example", 0), linkNode("US 1", "u.example", 0)}, true)
	before := s.Profiles(g.ID)
	s.SetSelected(before[1].ID)
	// the provider that had US 1 did not download; HK 1 moved to another server
	if err := s.ReplaceGroupProfilesPartly(g.ID, []Profile{linkNode("HK 1", "h2.example", 0)}, true, nil, map[int]bool{0: true}); err != nil {
		t.Fatal(err)
	}
	now := s.Profiles(g.ID)
	if len(now) != 2 || now[0].ID != before[0].ID || serverOf(now[0]) != "h2.example" {
		t.Fatalf("after a partial update: %+v", now)
	}
	if now[1].ID != before[1].ID || now[1].Gone || s.SelectedID() != before[1].ID {
		t.Errorf("the node that was not brought: %+v, selected %d", now[1], s.SelectedID())
	}
	// read in full again without it: now it goes
	s.ReplaceGroupProfilesPartly(g.ID, []Profile{linkNode("HK 1", "h2.example", 0)}, true, nil, nil)
	if now := s.Profiles(g.ID); len(now) != 1 {
		t.Errorf("after a complete update: %+v", now)
	}
}

// NB-06: removing duplicates keeps what pointed at a copy: a group's front
// and landing node, and the star. A node bound to another network adapter
// is no copy.
func TestDedupeKeepsLandingAndStar(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	g, _ := s.AddGroup(Group{Name: "own"})
	added, _ := s.AddProfiles(g.ID, []Profile{linkNode("first", "x.example", 0), linkNode("other", "y.example", 0), linkNode("second", "x.example", 0), linkNode("third", "x.example", 0), linkNode("bound", "x.example", 0)})
	first, other, second, third, bound := added[0].ID, added[1].ID, added[2].ID, added[3].ID, added[4].ID
	s.SetFavorite([]int64{second}, true)
	s.SetInterface([]int64{bound}, "Ethernet 2")
	gg, _ := s.Group(g.ID)
	gg.Landing, gg.Front = second, third
	s.UpdateGroup(gg)

	// a save that fails removes nothing
	release := blockWrites(t, dir, "profiles.json")
	if n, err := s.DeleteDuplicates(0); err == nil || n != 0 || len(s.Profiles(0)) != 5 {
		t.Errorf("a failed save: n=%d err=%v, %d nodes", n, err, len(s.Profiles(0)))
	}
	release()

	n, err := s.DeleteDuplicates(0)
	if err != nil || n != 2 {
		t.Fatalf("DeleteDuplicates: %d %v", n, err)
	}
	if _, ok := s.Profile(bound); !ok {
		t.Errorf("the node bound to another adapter went as a copy")
	}
	kept, _ := s.Profile(first)
	if !kept.Favorite {
		t.Errorf("the star of the copy was lost")
	}
	gg, _ = s.Group(g.ID)
	// (both pointed at copies of one node: it is the front node, and a node is not both)
	if gg.Front != first || gg.Landing != 0 {
		t.Errorf("front %d landing %d, want %d and 0", gg.Front, gg.Landing, first)
	}
	if p, _ := s.Profile(other); p.Front != first {
		t.Errorf("the other node is dialed through %d, want %d", p.Front, first)
	}

	// only the landing node was a copy
	s2 := open(t, t.TempDir())
	g2, _ := s2.AddGroup(Group{Name: "own"})
	a2, _ := s2.AddProfiles(g2.ID, []Profile{linkNode("first", "x.example", 0), linkNode("other", "y.example", 0), linkNode("second", "x.example", 0)})
	gg2, _ := s2.Group(g2.ID)
	gg2.Landing = a2[2].ID
	s2.UpdateGroup(gg2)
	if _, err := s2.DeleteDuplicates(0); err != nil {
		t.Fatal(err)
	}
	if gg2, _ = s2.Group(g2.ID); gg2.Landing != a2[0].ID {
		t.Errorf("landing %d, want the kept node %d", gg2.Landing, a2[0].ID)
	}
	if p, _ := s2.Profile(a2[1].ID); p.Landing != a2[0].ID {
		t.Errorf("the other node leaves through %d, want %d", p.Landing, a2[0].ID)
	}
}

// NB-61: the exit is kept with the kind of address that was asked for, and
// clearing the results clears all of it, the country read from the exit
// too. A country looked up from the server's address is no test result.
func TestExitFamilyAndClear(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "own"})
	added, _ := s.AddProfiles(g.ID, []Profile{linkNode("n", "x.example", 0), linkNode("m", "y.example", 0)})
	id, byServer := added[0].ID, added[1].ID
	s.SetLatency(id, 80, "", 10, "url")
	s.SetCountry(id, "JP", "192.0.2.111", CountryExit, 10)
	s.SetExit(id, "2001:db8::1", "JP", "", "6", 10)
	s.SetCountry(byServer, "US", "198.51.100.7", CountryServer, 10)
	if p, _ := s.Profile(id); p.ExitFamily != "6" || p.ExitIP != "2001:db8::1" {
		t.Fatalf("SetExit: %+v", p)
	}
	var copied Profile
	p, _ := s.Profile(id)
	copied.CopyResults(p)
	if copied.ExitFamily != "6" {
		t.Errorf("CopyResults left the family behind")
	}
	if n, err := s.ClearResults([]int64{id, byServer}, true, true); err != nil || n != 1 {
		t.Fatalf("ClearResults: %d %v", n, err)
	}
	p, _ = s.Profile(id)
	if p.ExitIP != "" || p.ExitAt != 0 || p.ExitFamily != "" || p.CountryIP != "" || p.CountrySource != "" || p.Country != "" || p.CountryAt != 0 {
		t.Errorf("left after clearing: %+v", p)
	}
	if p, _ := s.Profile(byServer); p.Country != "US" || p.CountrySource != CountryServer {
		t.Errorf("the country by server went too: %+v", p)
	}
	// clearing the speed alone leaves the exit and the country
	s.SetCountry(id, "JP", "192.0.2.111", CountryExit, 10)
	s.SetSpeed(id, 1<<20, "", "", 10)
	s.ClearResults([]int64{id}, false, true)
	if p, _ := s.Profile(id); p.Country != "JP" || p.Speed != 0 {
		t.Errorf("clearing the speed: %+v", p)
	}
}

// Callers change the settings they were handed while others read and save:
// with copies that is no data race (run with -race).
func TestSettingsConcurrentUse(t *testing.T) {
	s := open(t, t.TempDir())
	set := s.Settings()
	set.Rules = append(set.Rules, Rule{Kind: "suffix", Values: []string{"example.org"}, Target: TargetDirect, Name: "mine"})
	set.AddScheme("two", -1)
	if err := s.SaveSettings(set); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for n := 0; n < 20; n++ {
				c := s.Settings()
				c.UseScheme(int64(n % 2))
				for j := range c.Rules {
					c.Rules[j].Disabled = !c.Rules[j].Disabled
				}
				if i == 0 {
					s.SaveSettings(c)
				}
			}
		}(i)
	}
	wg.Wait()
}

// A link that was read only in part keeps its node of a name when another
// link has one of the same name that moved to another server in the same
// update: each link's node stays its own, with its ID and its star. (Found
// in review: the other link's node took the ID and the star, and its own ID
// was deleted.)
func TestPartialLinkKeepsItsTwin(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://a.example/1", MoreURLs: []string{"https://b.example/2"}})
	s.ReplaceGroupProfiles(g.ID, []Profile{linkNode("HK", "a1.example", 0), linkNode("US", "a9.example", 0), linkNode("HK", "b1.example", 1)}, true)
	before := s.Profiles(g.ID)
	hkA, hkB := before[0].ID, before[2].ID
	s.SetFavorite([]int64{hkA}, true)
	// link 0 is partial (the provider that had HK did not download), and
	// link 1's HK moved
	if err := s.ReplaceGroupProfilesPartly(g.ID, []Profile{linkNode("US", "a9.example", 0), linkNode("HK", "b2.example", 1)}, true, nil, map[int]bool{0: true}); err != nil {
		t.Fatal(err)
	}
	if p, ok := s.Profile(hkA); !ok || serverOf(p) != "a1.example" || p.Link != 0 || !p.Favorite {
		t.Errorf("the HK of the partly read link: there %v, %s of link %d, star %v", ok, serverOf(p), p.Link, p.Favorite)
	}
	if p, ok := s.Profile(hkB); !ok || serverOf(p) != "b2.example" || p.Link != 1 || p.Favorite {
		t.Errorf("the other link's HK: there %v, %s of link %d, star %v", ok, serverOf(p), p.Link, p.Favorite)
	}
	// link 0 whole again
	s.ReplaceGroupProfilesPartly(g.ID, []Profile{linkNode("HK", "a1.example", 0), linkNode("US", "a9.example", 0), linkNode("HK", "b2.example", 1)}, true, nil, nil)
	if now := s.Profiles(g.ID); len(now) != 3 {
		t.Errorf("whole again: %d nodes, want 3", len(now))
	}
	if p, _ := s.Profile(hkA); serverOf(p) != "a1.example" || !p.Favorite {
		t.Errorf("whole again, link 0's HK: %+v", p)
	}
	if p, _ := s.Profile(hkB); serverOf(p) != "b2.example" || p.Favorite {
		t.Errorf("whole again, link 1's HK: %+v", p)
	}

	// a link that has no node of the name yet and brings one does not get
	// the partly read link's
	s2 := open(t, t.TempDir())
	g2, _ := s2.AddGroup(Group{Name: "sub", URL: "https://a.example/1", MoreURLs: []string{"https://b.example/2"}})
	s2.ReplaceGroupProfiles(g2.ID, []Profile{linkNode("HK", "a1.example", 0), linkNode("JP", "b1.example", 1)}, true)
	first := s2.Profiles(g2.ID)[0].ID
	s2.ReplaceGroupProfilesPartly(g2.ID, []Profile{linkNode("JP", "b1.example", 1), linkNode("HK", "b2.example", 1)}, true, nil, map[int]bool{0: true})
	if p, ok := s2.Profile(first); !ok || serverOf(p) != "a1.example" || p.Link != 0 {
		t.Errorf("a new node of the name in another link took the partly read link's: %+v", p)
	}

	// several of one name within the partly read link, and one of that name
	// comes on a new server: which of them it is cannot be known, so none is
	// given away
	s3 := open(t, t.TempDir())
	g3, _ := s3.AddGroup(Group{Name: "sub", URL: "https://a.example/1"})
	s3.ReplaceGroupProfiles(g3.ID, []Profile{linkNode("HK", "p1.example", 0), linkNode("HK", "p2.example", 0)}, true)
	two := s3.Profiles(g3.ID)
	s3.SetFavorite([]int64{two[1].ID}, true)
	s3.ReplaceGroupProfilesPartly(g3.ID, []Profile{linkNode("HK", "p3.example", 0)}, true, nil, map[int]bool{0: true})
	for i, want := range []string{"p1.example", "p2.example"} {
		if p, ok := s3.Profile(two[i].ID); !ok || serverOf(p) != want {
			t.Errorf("twins in a partly read link: node %d is now %+v", i, p)
		}
	}
	if n := len(s3.Profiles(g3.ID)); n != 3 {
		t.Errorf("twins in a partly read link: %d nodes, want 3", n)
	}
	// the one that comes back on its old server is itself again
	s3.ReplaceGroupProfilesPartly(g3.ID, []Profile{linkNode("HK", "p3.example", 0), linkNode("HK", "p2.example", 0)}, true, nil, nil)
	if p, ok := s3.Profile(two[1].ID); !ok || serverOf(p) != "p2.example" || !p.Favorite || p.Gone {
		t.Errorf("twins, whole again: the starred one is %+v (there: %v)", p, ok)
	}

	// one node of the name in the partly read link, which moved: still itself
	s4 := open(t, t.TempDir())
	g4, _ := s4.AddGroup(Group{Name: "sub", URL: "https://a.example/1"})
	s4.ReplaceGroupProfiles(g4.ID, []Profile{linkNode("HK", "p1.example", 0), linkNode("US", "p9.example", 0)}, true)
	only := s4.Profiles(g4.ID)[0].ID
	s4.ReplaceGroupProfilesPartly(g4.ID, []Profile{linkNode("HK", "p3.example", 0)}, true, nil, map[int]bool{0: true})
	if p, ok := s4.Profile(only); !ok || serverOf(p) != "p3.example" || len(s4.Profiles(g4.ID)) != 2 {
		t.Errorf("the only node of the name in a partly read link: %+v, %d nodes", p, len(s4.Profiles(g4.ID)))
	}
}

// Of two links that each have a node of a name, each keeps its own when one
// of them no longer lists it and the other's moved to another server, with
// every link read in full.
func TestEachLinkKeepsItsNodeOfAName(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://a.example/1", MoreURLs: []string{"https://b.example/2"}})
	s.ReplaceGroupProfiles(g.ID, []Profile{linkNode("HK", "a1.example", 0), linkNode("HK", "b1.example", 1)}, true)
	before := s.Profiles(g.ID)
	s.SetFavorite([]int64{before[0].ID}, true)
	s.ReplaceGroupProfiles(g.ID, []Profile{linkNode("HK", "b2.example", 1)}, true)
	if p, ok := s.Profile(before[1].ID); !ok || serverOf(p) != "b2.example" || p.Favorite {
		t.Errorf("link 1's HK: there %v, %+v", ok, p)
	}
	// (a favourite the subscription no longer lists stays, marked)
	if p, ok := s.Profile(before[0].ID); !ok || serverOf(p) != "a1.example" || !p.Gone {
		t.Errorf("link 0's HK: there %v, %+v", ok, p)
	}
	// a node that moved from one link to the other is still found by its name
	s2 := open(t, t.TempDir())
	g2, _ := s2.AddGroup(Group{Name: "sub", URL: "https://a.example/1", MoreURLs: []string{"https://b.example/2"}})
	s2.ReplaceGroupProfiles(g2.ID, []Profile{linkNode("HK", "a1.example", 0), linkNode("JP", "b1.example", 1)}, true)
	hk := s2.Profiles(g2.ID)[0].ID
	s2.ReplaceGroupProfiles(g2.ID, []Profile{linkNode("JP", "b1.example", 1), linkNode("HK", "b7.example", 1)}, true)
	if p, ok := s2.Profile(hk); !ok || p.Link != 1 || serverOf(p) != "b7.example" {
		t.Errorf("a node that moved to the other link: there %v, %+v", ok, p)
	}
}

// A link fails while another lists the same node (the same server); when it
// is back, the list is what it was: no copy stays behind.
func TestFailedLinkTwinConverges(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://a.example/1", MoreURLs: []string{"https://b.example/2"}})
	both := []Profile{linkNode("HK", "same.example", 0), linkNode("JP", "b1.example", 1), linkNode("HK", "same.example", 1)}
	list, _ := Dedupe(both)
	s.ReplaceGroupProfiles(g.ID, list, true)
	hk := s.Profiles(g.ID)[0].ID
	list, _ = Dedupe(both[1:])
	s.ReplaceGroupProfilesExcept(g.ID, list, true, map[int]bool{0: true})
	for i := 0; i < 2; i++ {
		list, _ = Dedupe(both)
		s.ReplaceGroupProfilesExcept(g.ID, list, true, nil)
	}
	if now := s.Profiles(g.ID); len(now) != 2 {
		t.Errorf("after the link is back: %d nodes, want 2: %+v", len(now), now)
	}
	if _, ok := s.Profile(hk); !ok {
		t.Errorf("the first HK lost its ID")
	}
}

// A snapshot that cannot be written when it is put back is still what a
// later save that fails goes back to: not the list the snapshot was taken
// to undo, which is what the disk holds at that moment.
func TestRestoreThatCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	g, _ := s.AddGroup(Group{Name: "own"})
	s.AddProfiles(g.ID, []Profile{linkNode("mine", "x.example", 0)})
	names := func(st *Store) string {
		var out []string
		for _, p := range st.Profiles(0) {
			out = append(out, p.Name)
		}
		return strings.Join(out, ",")
	}
	snap, err := s.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportData([]byte(`{"nextId":9,"groups":[{"id":1,"name":"new"}],"profiles":[{"id":2,"groupId":1,"name":"theirs","type":"socks","outbound":{"type":"socks","server":"n.example","server_port":1}}]}`), true); err != nil {
		t.Fatal(err)
	}
	release := blockWrites(t, dir, "profiles.json")
	if err := s.Restore(snap); err == nil {
		t.Fatal("Restore reported no error")
	}
	if got := names(s); got != "mine" {
		t.Fatalf("after the restore memory holds %q", got)
	}
	// a change that cannot be saved either is undone: back to the snapshot
	if err := s.DeleteProfiles([]int64{s.Profiles(0)[0].ID}); err == nil {
		t.Fatal("the delete reported no error")
	}
	if got := names(s); got != "mine" {
		t.Errorf("after a failed save memory holds %q, want the snapshot's list", got)
	}
	release()
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	if got := names(open(t, dir)); got != "mine" {
		t.Errorf("on disk after the next save: %q", got)
	}
}

// stateOf is the node list and the settings of a store as they would be
// written, without what waits for a Flush by design (test results, traffic).
func stateOf(s *Store) (nodes, settings string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, _ := json.Marshal(&s.data)
	var strip map[string]any
	json.Unmarshal(d, &strip)
	if list, ok := strip["profiles"].([]any); ok {
		for _, p := range list {
			m := p.(map[string]any)
			for _, k := range []string{"latency", "latencyError", "latencyKind", "testedAt", "upload", "download"} {
				delete(m, k)
			}
		}
	}
	d, _ = json.Marshal(strip)
	set, _ := json.Marshal(&s.settings)
	return string(d), string(set)
}

// Whatever is done to the store, in whatever order, and whichever file
// cannot be written at the time: after every call that reports an error,
// memory is what a fresh start reads from the folder. (The review's check
// of NB-15, kept: the same steps every run.)
func TestMemoryEqualsDiskAfterFailures(t *testing.T) {
	for seed := int64(1); seed <= 6; seed++ {
		r := rand.New(rand.NewSource(seed))
		dir := t.TempDir()
		s := open(t, dir)
		g, _ := s.AddGroup(Group{Name: "sub", URL: "https://a.example/1", MoreURLs: []string{"https://b.example/2"}})
		own, _ := s.AddGroup(Group{Name: "own"})
		ids := func() []int64 {
			var out []int64
			for _, p := range s.Profiles(0) {
				out = append(out, p.ID)
			}
			return out
		}
		pick := func() int64 {
			l := ids()
			if len(l) == 0 {
				return 0
			}
			return l[r.Intn(len(l))]
		}
		for step := 0; step < 120; step++ {
			var release func()
			blocked := ""
			switch r.Intn(4) {
			case 0:
				blocked = "profiles.json"
			case 1:
				blocked = "settings.json"
			}
			if blocked != "" {
				release = blockWrites(t, dir, blocked)
			}
			var err error
			op := r.Intn(13)
			switch op {
			case 0:
				_, err = s.AddProfiles(own.ID, []Profile{linkNode(fmt.Sprintf("n%d", r.Intn(5)), fmt.Sprintf("s%d.example", r.Intn(3)), 0)})
			case 1:
				err = s.DeleteProfiles([]int64{pick()})
			case 2:
				var list []Profile
				for i := 0; i < r.Intn(5); i++ {
					list = append(list, linkNode(fmt.Sprintf("n%d", r.Intn(5)), fmt.Sprintf("s%d.example", r.Intn(4)), r.Intn(2)))
				}
				failed, partial := map[int]bool{}, map[int]bool{}
				if r.Intn(3) == 0 {
					failed[r.Intn(2)] = true
				}
				if r.Intn(3) == 0 {
					partial[r.Intn(2)] = true
				}
				err = s.ReplaceGroupProfilesPartly(g.ID, list, true, failed, partial)
			case 3:
				err = s.SetFavorite([]int64{pick()}, r.Intn(2) == 0)
			case 4:
				_, err = s.DeleteDuplicates(0)
			case 5:
				set := s.Settings()
				if id := pick(); id != 0 {
					set.Rules = append(set.Rules, Rule{Kind: "domain", Values: []string{"x.example"}, Target: NodeTarget(id)})
				}
				err = s.SaveSettings(set)
			case 6:
				s.SetLatency(pick(), 50, "", 1, "url")
				s.Flush() // (keeps memory when it fails, by design)
			case 7:
				raw, _ := s.ExportData()
				_, err = s.ImportData(raw, r.Intn(2) == 0)
			case 8:
				err = s.SetSelected(pick())
			case 9:
				if p, ok := s.Profile(pick()); ok {
					p.Name += "x"
					_, err = s.SaveProfile(p)
				}
			case 10:
				if snap, serr := s.Snapshot(); serr == nil {
					s.DeleteProfiles([]int64{pick()})
					if s.Restore(snap) != nil {
						// memory is the snapshot and the disk lags, by design:
						// once it can be written, the two agree again
						if release != nil {
							release()
							release = nil
						}
						if err := s.Restore(snap); err != nil {
							t.Fatalf("seed %d step %d: %v", seed, step, err)
						}
					}
				}
			case 11:
				if gg, ok := s.Group(g.ID); ok {
					gg.Front = pick()
					err = s.UpdateGroup(gg)
				}
			case 12:
				err = s.ReorderProfiles(own.ID, ids())
			}
			if release != nil {
				release()
			}
			if err == nil {
				continue
			}
			memNodes, memSettings := stateOf(s)
			diskNodes, diskSettings := stateOf(open(t, dir))
			if memNodes != diskNodes {
				t.Fatalf("seed %d step %d op %d (%s blocked, %v): the node list in memory differs from the disk\nmemory %s\ndisk   %s", seed, step, op, blocked, err, memNodes, diskNodes)
			}
			if memSettings != diskSettings {
				t.Fatalf("seed %d step %d op %d (%s blocked, %v): the settings in memory differ from the disk\nmemory %s\ndisk   %s", seed, step, op, blocked, err, memSettings, diskSettings)
			}
		}
	}
}
