package backups

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"nextbox/internal/store"
	"nextbox/internal/webdav"
)

func TestDailyBackups(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if HasData(s) {
		t.Fatal("an empty store has data")
	}
	if !Due(dir) {
		t.Fatal("no backup yet but not due")
	}
	// older ones, beyond Keep
	os.MkdirAll(Dir(dir), 0o700)
	for i := 1; i <= Keep+2; i++ {
		name := "auto-" + time.Now().AddDate(0, 0, -i).Format("2006-01-02") + ".json"
		os.WriteFile(filepath.Join(Dir(dir), name), []byte("{}"), 0o600)
	}
	if err := WriteDaily(s, dir, []byte(`{"app":"NextBox"}`)); err != nil {
		t.Fatal(err)
	}
	list := List(dir)
	if len(list) != Keep || list[0].Name != TodayName() || Due(dir) {
		t.Fatalf("list: %+v", list)
	}
	b, err := Read(s, dir, TodayName())
	if err != nil || string(b) != `{"app":"NextBox"}` {
		t.Fatalf("read: %v %s", err, b)
	}
	if _, err := Read(s, dir, "../settings.json"); err == nil {
		t.Fatal("read outside the folder")
	}
}

func TestWebDAVSettingsAndDue(t *testing.T) {
	dir := t.TempDir()
	s, _ := store.Open(dir)
	if err := SaveWebDAV(s, dir, webdav.Config{URL: " https://dav.example/dav/ ", User: "me", Password: "p", Dir: "/NextBox/"}); err != nil {
		t.Fatal(err)
	}
	c := WebDAV(s, dir)
	if c.URL != "https://dav.example/dav/" || c.Dir != "NextBox" || c.Password != "p" {
		t.Fatalf("config: %+v", c)
	}
	h := Hash(s)
	c.Auto = webdav.AutoOnChange
	if due, _ := AutoDue(c, State{Hash: h}, h); due {
		t.Fatal("due without a change")
	}
	if due, _ := AutoDue(c, State{Hash: "old"}, h); !due {
		t.Fatal("not due after a change")
	}
	c.Auto = webdav.AutoDaily
	if due, force := AutoDue(c, State{Last: time.Now().Unix()}, h); due || !force {
		t.Fatal("daily: due twice a day")
	}
	if due, _ := AutoDue(c, State{Last: time.Now().AddDate(0, 0, -1).Unix()}, h); !due {
		t.Fatal("daily: not due the next day")
	}
}
