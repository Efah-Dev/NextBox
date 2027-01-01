package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"nextbox/internal/ipc"
	"nextbox/internal/selfupdate"
)

func fileThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal(what)
}

// Short waits for the tests, set once before any of them runs (what waits
// reads them whenever its turn comes).
func init() { updateSettle, markerRetry = 300*time.Millisecond, 50*time.Millisecond }

// updatedInstall is an install folder as the updater leaves it.
func updatedInstall(t *testing.T) (dir, backup string) {
	t.Helper()
	dir = t.TempDir()
	t.Setenv("TMP", t.TempDir()) // (Cleanup also looks for updater copies there)
	backup = filepath.Join(selfupdate.Dir(dir), "backup", "NextBox.exe")
	os.MkdirAll(filepath.Dir(backup), 0o755)
	os.WriteFile(backup, []byte("old"), 0o644)
	os.WriteFile(filepath.Join(selfupdate.Dir(dir), "notes.md"), []byte("notes"), 0o644)
	return dir, backup
}

// After an update, NextBox counts as started when its window has drawn its
// page (the interface's UIReady), not when the part without a window runs,
// nor when something merely connects to it: until then the marker the
// updater waits for is not written and the files to go back to stay.
func TestUpdateStartedByTheWindow(t *testing.T) {
	dir, backup := updatedInstall(t)
	marker := selfupdate.StartedMarker(dir)
	a, _ := testApp(t)
	a.afterUpdateIn(dir, []string{"--updated=3.1.0"})
	pipe := fmt.Sprintf(`\\.\pipe\NextBoxCore-test-%d-%s`, os.Getpid(), t.Name())
	srv, err := ipc.Listen(pipe, a, "test")
	if err != nil {
		t.Fatal(err)
	}
	srv.OnClients = a.clientsChanged
	go srv.Serve()
	defer srv.Close()

	// running, no window yet; then something connects that draws no page (a
	// second start of NextBox telling that it was opened, nextbox-ctl), and
	// the window that is shown anyway after a while proves nothing either
	time.Sleep(2 * updateSettle)
	cl, err := ipc.Dial(context.Background(), pipe)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	a.pageReady()
	time.Sleep(2 * updateSettle)
	if a.WindowUp() {
		t.Error("the window counts as up before a page said so")
	}
	if fileThere(marker) || !fileThere(backup) {
		t.Fatalf("before a page was drawn: marker %v, old files %v", fileThere(marker), fileThere(backup))
	}

	// the interface says its page is drawn
	if err := cl.Call(context.Background(), "UIReady", nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "no marker after the page was drawn", func() bool { return fileThere(marker) })
	// … and what the update left is removed once the updater has seen it
	waitFor(t, "update\\ stayed", func() bool { return !fileThere(selfupdate.Dir(dir)) })
	if u := a.TakeUpdated(); u == nil || u.From != "3.1.0" || u.Notes != "notes" || u.Failed {
		t.Errorf("what the page shows: %+v", u)
	}

	// the last interface leaving is noticed
	cl.Close()
	waitFor(t, "the window that left still counts as there", func() bool { return !a.uiUp.Load() })

	// back on the old version after a failed update: nothing to wait for
	b, _ := testApp(t)
	os.MkdirAll(selfupdate.Dir(dir), 0o755)
	b.afterUpdateIn(dir, []string{"--update-failed"})
	if b.upd.startedDir != "" {
		t.Error("the old version waits for a window to count as started")
	}
	waitFor(t, "update\\ stayed after a failed update", func() bool { return !fileThere(selfupdate.Dir(dir)) })
	if u := b.TakeUpdated(); u == nil || !u.Failed {
		t.Errorf("what the page shows: %+v", u)
	}
}

// A marker that cannot be written is no marker: the files to go back to
// stay (removed, the updater ended a NextBox that worked and had nothing to
// put in its place), and the marker is tried again until it is there.
func TestUpdateMarkerTriedAgain(t *testing.T) {
	dir, backup := updatedInstall(t)
	marker := selfupdate.StartedMarker(dir)
	a, _ := testApp(t)
	a.afterUpdateIn(dir, []string{"--updated=3.1.0"})
	// something is in the marker's place for a moment
	os.MkdirAll(filepath.Join(marker, "held"), 0o755)
	a.UIReady()
	time.Sleep(3 * updateSettle)
	if !fileThere(backup) {
		t.Fatal("the old files were removed although the marker was never written")
	}
	a.upd.mu.Lock()
	waiting := a.upd.startedDir != ""
	a.upd.mu.Unlock()
	if !waiting {
		t.Fatal("the update counts as started without its marker")
	}
	// (the updater, asking before it gives the version up, hears that it works)
	if !a.WindowUp() {
		t.Error("the window does not count as up")
	}
	os.RemoveAll(marker)
	waitFor(t, "the marker was not tried again", func() bool {
		fi, err := os.Stat(marker)
		return err == nil && !fi.IsDir()
	})
	waitFor(t, "update\\ stayed", func() bool { return !fileThere(selfupdate.Dir(dir)) })
}
