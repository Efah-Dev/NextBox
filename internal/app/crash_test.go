package app

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"nextbox/internal/store"
)

// A trace left by a run that ended in a panic becomes a report at the next
// start, once; the file is put aside and a fresh one armed.
func TestCrashOutputOfLastRun(t *testing.T) {
	a := &App{baseDir: t.TempDir(), logs: newLogBuffer(100)}
	st, err := store.Open(a.dataDir())
	if err != nil {
		t.Fatal(err)
	}
	a.store = st
	// the runtime holds the armed file: let go of it before the folder is removed
	t.Cleanup(func() { debug.SetCrashOutput(nil, debug.CrashOptions{}) })
	a.armCrashOutput()
	if a.TakeCrash() != nil {
		t.Fatal("a report without a crash")
	}
	path := filepath.Join(a.crashDir(), "nextbox.log")
	if _, err := os.Stat(path); err != nil {
		t.Fatal("no crash file armed: ", err)
	}
	os.WriteFile(path, []byte("panic: boom\n\ngoroutine 1 [running]:\nmain.main()\n\tmain.go:1 +0x1\n"), 0o644)
	a.armCrashOutput()
	r := a.TakeCrash()
	if r == nil || r.Kind != "app" || !strings.Contains(r.Detail, "panic: boom") || !strings.Contains(r.Version, Version) {
		t.Fatalf("report: %+v", r)
	}
	if a.TakeCrash() != nil {
		t.Error("the report is given twice")
	}
	if b, _ := os.ReadFile(path); len(b) != 0 {
		t.Error("the old trace is still in the armed file")
	}
	if b, _ := os.ReadFile(filepath.Join(a.crashDir(), "nextbox-last.log")); !strings.Contains(string(b), "boom") {
		t.Error("the old trace was not kept aside")
	}
}
