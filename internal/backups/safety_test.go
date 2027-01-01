package backups

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"nextbox/internal/store"
	"nextbox/internal/webdav"
)

func storeWithNode(t *testing.T, dir string) (*store.Store, int64) {
	t.Helper()
	s, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	g, _ := s.AddGroup(store.Group{Name: "own"})
	added, err := s.AddProfiles(g.ID, []store.Profile{{Name: "n", Type: "socks", Outbound: map[string]any{"type": "socks", "server": "x.example", "server_port": 1080}}})
	if err != nil {
		t.Fatal(err)
	}
	return s, added[0].ID
}

// NB-28: another server, account or folder has no backup yet: what is known
// of the last upload is forgotten, so the first one goes there soon.
func TestNewTargetIsDue(t *testing.T) {
	dir := t.TempDir()
	s, _ := storeWithNode(t, dir)
	first := webdav.Config{URL: "https://dav.example/dav/", User: "me", Password: "p", Dir: "one", Auto: webdav.AutoOnChange}
	for _, next := range []webdav.Config{
		{URL: first.URL, User: "me", Password: "p", Dir: "two", Auto: webdav.AutoOnChange},
		{URL: "https://other.example/dav/", User: "me", Password: "p", Dir: "one", Auto: webdav.AutoOnChange},
		{URL: first.URL, User: "you", Password: "q", Dir: "one", Auto: webdav.AutoOnChange},
		{URL: "https://other.example/dav/", User: "me", Password: "p", Dir: "two", Auto: webdav.AutoDaily},
	} {
		if err := SaveWebDAV(s, dir, first); err != nil {
			t.Fatal(err)
		}
		SaveState(dir, State{Last: time.Now().Unix(), Hash: Hash(s)}) // an upload to the first went through
		if due, _ := AutoDue(WebDAV(s, dir), LoadState(dir), Hash(s)); due {
			t.Fatal("due right after an upload")
		}
		if err := SaveWebDAV(s, dir, next); err != nil {
			t.Fatal(err)
		}
		if due, _ := AutoDue(WebDAV(s, dir), LoadState(dir), Hash(s)); !due {
			t.Errorf("%s %s %s (%s): the new place is not due for its first backup", next.URL, next.User, next.Dir, next.Auto)
		}
	}
	// the same place with another password or schedule keeps what is known
	SaveWebDAV(s, dir, first)
	SaveState(dir, State{Last: time.Now().Unix(), Hash: Hash(s)})
	same := first
	same.Password, same.BackupPassword = "p2", "secret"
	SaveWebDAV(s, dir, same)
	if st := LoadState(dir); st.Last == 0 {
		t.Errorf("a new password forgot the last upload")
	}
}

// NB-62: what tests find and what an update of a subscription notes about
// itself is no change of the data.
func TestHashLeavesOutMeasurements(t *testing.T) {
	dir := t.TempDir()
	s, id := storeWithNode(t, dir)
	g, _ := s.AddGroup(store.Group{Name: "sub", URL: "https://example.com/s"})
	h := Hash(s)
	same := func(what string) {
		t.Helper()
		if got := Hash(s); got != h {
			t.Errorf("%s changes the hash", what)
			h = got
		}
	}
	s.SetLatency(id, 80, "", 1, "url")
	s.SetCountry(id, "JP", "192.0.2.111", store.CountryExit, 1)
	same("a latency test")
	s.SetExit(id, "192.0.2.111", "JP", "", "4", 1)
	same("an exit lookup")
	s.SetExit(id, "", "", "timeout", "6", 2)
	same("a failed exit lookup")
	s.SetSpeed(id, 0, "timeout", "timeout", 5)
	same("a failed speed test")
	gg, _ := s.Group(g.ID)
	gg.UpdatedAt, gg.UsageAt = 123, 123
	gg.Usage = &store.SubscriptionInfo{Upload: 1, Download: 2, Total: 3}
	gg.LinkState = []store.LinkState{{Nodes: 1}, {Error: "timeout"}}
	gg.UpdateError = "1 条链接读取失败"
	gg.Partial = &store.PartialRead{Sources: 2, Failed: 1}
	s.UpdateGroup(gg)
	same("a subscription update that brought nothing new")
	// real changes still count
	s.SetFavorite([]int64{id}, true)
	if Hash(s) == h {
		t.Errorf("a star does not change the hash")
	}
	h = Hash(s)
	gg, _ = s.Group(g.ID)
	gg.Name = "renamed"
	s.UpdateGroup(gg)
	if Hash(s) == h {
		t.Errorf("a renamed group does not change the hash")
	}
	// and so does the part an app adds of its own
	if HashWith(s, []byte(`{"perApp":true}`)) == HashWith(s, []byte(`{"perApp":false}`)) || HashWith(s, nil) != Hash(s) {
		t.Errorf("HashWith ignores the extra part")
	}
}

// NB-29: the WebDAV settings and the daily backups follow the node list to
// a new start-up password, and to none.
func TestAtRestFollowsTheKey(t *testing.T) {
	dir := t.TempDir()
	s, _ := storeWithNode(t, dir)
	if err := s.SetEncryption(store.EncryptPassword, "secret1"); err != nil {
		t.Fatal(err)
	}
	c := webdav.Config{URL: "https://dav.example/dav/", User: "me", Password: "p", Dir: "one", Auto: webdav.AutoOnChange}
	if err := SaveWebDAV(s, dir, c); err != nil {
		t.Fatal(err)
	}
	if err := WriteDaily(s, dir, []byte(`{"app":"NextBox"}`)); err != nil {
		t.Fatal(err)
	}
	today := filepath.Join(Dir(dir), TodayName())
	old := time.Now().Add(-3 * time.Hour).Truncate(time.Second)
	os.Chtimes(today, old, old)
	// one sealed with a password nobody has any more: it stays as it is
	lost := filepath.Join(Dir(dir), "auto-2000-01-01.json")
	other, _ := store.Open(t.TempDir())
	other.SetEncryption(store.EncryptPassword, "another")
	sealed, _ := other.SealAtRest([]byte(`{"app":"NextBox","lost":true}`))
	os.WriteFile(lost, sealed, 0o600)

	check := func(what string) {
		t.Helper()
		if got := WebDAV(s, dir); got != c {
			t.Errorf("%s: the WebDAV settings read %+v", what, got)
		}
		if b, err := Read(s, dir, TodayName()); err != nil || string(b) != `{"app":"NextBox"}` {
			t.Errorf("%s: today's backup: %q %v", what, b, err)
		}
		if info, err := os.Stat(today); err != nil || !info.ModTime().Equal(old) {
			t.Errorf("%s: the backup's date changed", what)
		}
		if b, _ := os.ReadFile(lost); string(b) != string(sealed) {
			t.Errorf("%s: the backup that could not be opened was rewritten", what)
		}
	}
	for _, step := range []struct{ what, mode, password string }{
		{"a new password", store.EncryptPassword, "secret2"},
		{"no password", store.EncryptNone, ""},
		{"a password again", store.EncryptPassword, "secret3"},
	} {
		kept := ReadAtRest(s, dir)
		if err := s.SetEncryption(step.mode, step.password); err != nil {
			t.Fatal(err)
		}
		if err := kept.Write(s); err != nil {
			t.Fatal(err)
		}
		check(step.what)
	}
	// after a restart with the last password
	re, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := re.Unlock("secret3"); err != nil {
		t.Fatal(err)
	}
	if got := WebDAV(re, dir); got != c {
		t.Errorf("after a restart: %+v", got)
	}
	if list := List(dir); len(list) != 2 {
		t.Errorf("backups listed: %+v", list)
	}
}
