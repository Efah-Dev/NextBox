package selfupdate

import (
	"archive/zip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func writeZip(t *testing.T, path string, files map[string]string) {
	f, _ := os.Create(path)
	w := zip.NewWriter(f)
	for name, body := range files {
		fw, _ := w.Create(name)
		fw.Write([]byte(body))
	}
	w.Close()
	f.Close()
}

func read(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

// The new files replace the old ones, config is left alone; when the new
// version does not start, the old files come back.
func TestApply(t *testing.T) {
	for _, starts := range []bool{true, false} {
		dir := t.TempDir()
		os.MkdirAll(filepath.Join(dir, "core"), 0o755)
		os.MkdirAll(filepath.Join(dir, "config"), 0o755)
		os.WriteFile(filepath.Join(dir, "NextBox.exe"), []byte("old"), 0o644)
		os.WriteFile(filepath.Join(dir, "core", "sing-box.exe"), []byte("old core"), 0o644)
		os.WriteFile(filepath.Join(dir, "config", "data.json"), []byte("mine"), 0o644)
		os.MkdirAll(Dir(dir), 0o755)
		zipPath := filepath.Join(Dir(dir), "u.zip")
		writeZip(t, zipPath, map[string]string{
			"NextBox-v9.9.9-windows-amd64/NextBox.exe":       "new",
			"NextBox-v9.9.9-windows-amd64/core/sing-box.exe": "new core",
			"NextBox-v9.9.9-windows-amd64/README.md":         "readme",
			"NextBox-v9.9.9-windows-amd64/config/data.json":  "theirs",
		})
		var started []string
		launch := func(exe string, args ...string) (Program, error) {
			started = append(started, args[0])
			if starts && args[0] != "--update-failed" {
				os.WriteFile(StartedMarker(dir), nil, 0o644)
			}
			return Program{Wait: func() {}}, nil
		}
		err := Apply(zipPath, dir, "1.0.0", func() {}, launch)
		if starts {
			if err != nil || read(t, filepath.Join(dir, "NextBox.exe")) != "new" || read(t, filepath.Join(dir, "core", "sing-box.exe")) != "new core" || read(t, filepath.Join(dir, "README.md")) != "readme" {
				t.Errorf("not replaced: %v", err)
			}
		} else {
			if err == nil || read(t, filepath.Join(dir, "NextBox.exe")) != "old" || read(t, filepath.Join(dir, "core", "sing-box.exe")) != "old core" {
				t.Errorf("not rolled back: %v / %s", err, read(t, filepath.Join(dir, "NextBox.exe")))
			}
			if len(started) != 2 || started[1] != "--update-failed" {
				t.Errorf("launches %v", started)
			}
		}
		if read(t, filepath.Join(dir, "config", "data.json")) != "mine" {
			t.Error("config was touched")
		}
		Cleanup(dir)
		if _, err := os.Stat(Dir(dir)); err == nil {
			t.Error("update folder left behind")
		}
	}
}

// A new version that runs and never gets a window (the marker is written
// when one connects) is ended and the old files come back; one whose window
// comes late, but in time, stays.
func TestApplyWithoutWindow(t *testing.T) {
	old := startTimeout
	startTimeout = 2 * time.Second
	defer func() { startTimeout = old }()
	for _, window := range []bool{false, true} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "NextBox.exe"), []byte("old"), 0o644)
		os.MkdirAll(Dir(dir), 0o755)
		zipPath := filepath.Join(Dir(dir), "u.zip")
		writeZip(t, zipPath, map[string]string{"NextBox-v9.9.9-windows-x64/NextBox.exe": "new", "NextBox-v9.9.9-windows-x64/runtime/NextBoxUi.exe": "new window"})
		var mu sync.Mutex
		var started []string
		killed := 0
		launch := func(exe string, args ...string) (Program, error) {
			mu.Lock()
			started = append(started, args[0])
			mu.Unlock()
			if args[0] == "--update-failed" {
				return Program{Wait: func() {}}, nil
			}
			// the program runs until it is ended
			end := make(chan struct{})
			t.Cleanup(func() {
				select {
				case <-end:
				default:
					close(end)
				}
			})
			if window {
				go func() {
					time.Sleep(time.Second)
					// what was replaced is still there to go back to until then
					if read(t, filepath.Join(Dir(dir), "backup", "NextBox.exe")) != "old" {
						t.Error("the old files were gone before the window came")
					}
					os.WriteFile(StartedMarker(dir), nil, 0o644)
				}()
			}
			return Program{Wait: func() { <-end }, Kill: func() { mu.Lock(); killed++; mu.Unlock(); close(end) }}, nil
		}
		began := time.Now()
		err := Apply(zipPath, dir, "1.0.0", func() {}, launch)
		mu.Lock()
		if window {
			if err != nil || killed != 0 || read(t, filepath.Join(dir, "NextBox.exe")) != "new" || len(started) != 1 {
				t.Errorf("a window that came in time: %v, ended %d times, NextBox.exe %q, started %v", err, killed, read(t, filepath.Join(dir, "NextBox.exe")), started)
			}
		} else {
			if err == nil || killed != 1 || read(t, filepath.Join(dir, "NextBox.exe")) != "old" {
				t.Errorf("no window: %v, ended %d times, NextBox.exe %q", err, killed, read(t, filepath.Join(dir, "NextBox.exe")))
			}
			if read(t, filepath.Join(dir, "runtime", "NextBoxUi.exe")) != "<missing>" {
				t.Error("a file the update brought stayed")
			}
			if len(started) != 2 || started[1] != "--update-failed" {
				t.Errorf("started %v", started)
			}
			if took := time.Since(began); took < startTimeout {
				t.Errorf("gave up after %v", took)
			}
		}
		mu.Unlock()
	}
}

// install makes an install folder with an old NextBox and an update for it.
func install(t *testing.T) (dir, zipPath string) {
	t.Helper()
	dir = t.TempDir()
	os.WriteFile(filepath.Join(dir, "NextBox.exe"), []byte("old"), 0o644)
	os.MkdirAll(filepath.Join(dir, "runtime"), 0o755)
	os.WriteFile(filepath.Join(dir, "runtime", "NextBoxUi.exe"), []byte("old window"), 0o644)
	os.MkdirAll(Dir(dir), 0o755)
	zipPath = filepath.Join(Dir(dir), "u.zip")
	writeZip(t, zipPath, map[string]string{
		"NextBox-v9.9.9-windows-x64/NextBox.exe":           "new",
		"NextBox-v9.9.9-windows-x64/runtime/NextBoxUi.exe": "new window",
		"NextBox-v9.9.9-windows-x64/runtime/brand-new.dll": "new file",
	})
	return dir, zipPath
}

// running is a launch function whose new version runs until it is ended and
// does then, once it is up, what fn says.
func running(t *testing.T, fn func()) (launch func(exe string, args ...string) (Program, error), killed func() int, started func() []string) {
	var mu sync.Mutex
	n := 0
	var args0 []string
	launch = func(exe string, args ...string) (Program, error) {
		mu.Lock()
		args0 = append(args0, args[0])
		mu.Unlock()
		if args[0] == "--update-failed" {
			if _, err := os.Stat(exe); err != nil {
				return Program{}, err
			}
			return Program{Wait: func() {}}, nil
		}
		end := make(chan struct{})
		var once sync.Once
		t.Cleanup(func() { once.Do(func() { close(end) }) })
		go fn()
		return Program{Wait: func() { <-end }, Kill: func() { mu.Lock(); n++; mu.Unlock(); once.Do(func() { close(end) }) }}, nil
	}
	return launch, func() int { mu.Lock(); defer mu.Unlock(); return n }, func() []string { mu.Lock(); defer mu.Unlock(); return args0 }
}

// A window that comes a moment before the time is up has come: the marker
// is looked at once more before a version that works is ended.
func TestApplyMarkerJustInTime(t *testing.T) {
	old := startTimeout
	startTimeout = 2 * time.Second
	defer func() { startTimeout = old }()
	dir, zipPath := install(t)
	launch, killed, _ := running(t, func() {
		time.Sleep(startTimeout - 80*time.Millisecond)
		os.WriteFile(StartedMarker(dir), nil, 0o644)
	})
	if err := Apply(zipPath, dir, "1.0.0", func() {}, launch); err != nil || killed() != 0 || read(t, filepath.Join(dir, "NextBox.exe")) != "new" {
		t.Errorf("Apply: %v, ended %d times, NextBox.exe %q", err, killed(), read(t, filepath.Join(dir, "NextBox.exe")))
	}
}

// The new version removes update\ once it has started. An updater that was
// held up and finds neither the marker nor the old files must take that for
// a start: the version runs, and there is nothing to go back to. Ended and
// "put back", the install folder had no NextBox.exe left.
func TestApplyBackupGone(t *testing.T) {
	old := startTimeout
	startTimeout = 2 * time.Second
	defer func() { startTimeout = old }()
	dir, zipPath := install(t)
	launch, killed, started := running(t, func() {
		time.Sleep(500 * time.Millisecond)
		os.RemoveAll(filepath.Join(Dir(dir), "backup")) // what Cleanup gets done while the updater holds update.log
	})
	err := Apply(zipPath, dir, "1.0.0", func() {}, launch)
	if err != nil || killed() != 0 || len(started()) != 1 {
		t.Errorf("Apply: %v, ended %d times, started %v", err, killed(), started())
	}
	if exe, ui := read(t, filepath.Join(dir, "NextBox.exe")), read(t, filepath.Join(dir, "runtime", "NextBoxUi.exe")); exe != "new" || ui != "new window" {
		t.Errorf("NextBox.exe %q, NextBoxUi.exe %q", exe, ui)
	}
}

// Going back never takes a file away whose old one is not there to come
// back: here one of the old files is gone (only one, so that the marker's
// stand-in above does not apply) and no window comes.
func TestApplyRollbackKeepsWhatItCannotPutBack(t *testing.T) {
	old := startTimeout
	startTimeout = time.Second
	defer func() { startTimeout = old }()
	dir, zipPath := install(t)
	launch, killed, started := running(t, func() {
		time.Sleep(300 * time.Millisecond)
		os.Remove(filepath.Join(Dir(dir), "backup", "NextBox.exe"))
	})
	err := Apply(zipPath, dir, "1.0.0", func() {}, launch)
	if err == nil || killed() != 1 {
		t.Fatalf("Apply: %v, ended %d times", err, killed())
	}
	if exe := read(t, filepath.Join(dir, "NextBox.exe")); exe != "new" {
		t.Errorf("NextBox.exe %q: taken away with nothing to put in its place", exe)
	}
	// what could go back went back, and a file the update brought is gone
	if ui, fresh := read(t, filepath.Join(dir, "runtime", "NextBoxUi.exe")), read(t, filepath.Join(dir, "runtime", "brand-new.dll")); ui != "old window" || fresh != "<missing>" {
		t.Errorf("NextBoxUi.exe %q, brand-new.dll %q", ui, fresh)
	}
	if s := started(); len(s) != 2 || s[1] != "--update-failed" {
		t.Errorf("started %v", s)
	}
}

// The test program plays a NextBox that was started: it waits.
func init() {
	if os.Getenv("NEXTBOX_SELFUPDATE_TEST_ROLE") == "wait" {
		time.Sleep(2 * time.Minute)
		os.Exit(0)
	}
}

// Start's Kill ends the program it started; once that has ended by itself,
// Kill does nothing (its number may belong to another program by then).
func TestStartKill(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NEXTBOX_SELFUPDATE_TEST_ROLE", "wait")
	p, err := Start(self)
	if err != nil {
		t.Fatal(err)
	}
	gone := make(chan struct{})
	go func() { p.Wait(); close(gone) }()
	select {
	case <-gone:
		t.Fatal("it ended by itself")
	case <-time.After(300 * time.Millisecond):
	}
	p.Kill()
	select {
	case <-gone:
	case <-time.After(10 * time.Second):
		t.Fatal("still running after Kill")
	}
	p.Kill() // nothing left to end
}

// No marker when the time is up, but the new version itself says that its
// window is up (the marker could not be written): it is kept, not ended.
func TestApplyAsksBeforeGivingUp(t *testing.T) {
	old := startTimeout
	startTimeout = time.Second
	defer func() { startTimeout = old }()
	for _, up := range []bool{true, false} {
		dir, zipPath := install(t)
		inner, killed, _ := running(t, func() {})
		asked := 0
		launch := func(exe string, args ...string) (Program, error) {
			p, err := inner(exe, args...)
			p.Started = func() bool { asked++; return up }
			return p, err
		}
		err := Apply(zipPath, dir, "1.0.0", func() {}, launch)
		exe := read(t, filepath.Join(dir, "NextBox.exe"))
		if up && (err != nil || killed() != 0 || exe != "new" || asked != 1) {
			t.Errorf("a version that says it is up: %v, ended %d times, NextBox.exe %q, asked %d times", err, killed(), exe, asked)
		}
		if !up && (err == nil || killed() != 1 || exe != "old") {
			t.Errorf("a version that says it is not: %v, ended %d times, NextBox.exe %q", err, killed(), exe)
		}
	}
}
