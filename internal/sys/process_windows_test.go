//go:build windows

package sys

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The test program itself plays the programs that are started and ended:
// one that only waits, and one that starts others first and says their
// numbers.
const (
	roleEnv     = "NEXTBOX_SYS_TEST_ROLE"
	childrenEnv = "NEXTBOX_SYS_TEST_CHILDREN"
)

func init() {
	switch os.Getenv(roleEnv) {
	case "wait":
		time.Sleep(2 * time.Minute)
		os.Exit(0)
	case "parent":
		for _, exe := range strings.Split(os.Getenv(childrenEnv), "|") {
			cmd := exec.Command(exe)
			cmd.Env = append(os.Environ(), roleEnv+"=wait")
			if err := cmd.Start(); err != nil {
				fmt.Println("error", err)
				os.Exit(1)
			}
			fmt.Println(cmd.Process.Pid)
		}
		time.Sleep(2 * time.Minute)
		os.Exit(0)
	}
}

func copyExe(t *testing.T, to string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	os.MkdirAll(filepath.Dir(to), 0o755)
	out, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return to
}

func runs(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	ev, err := windows.WaitForSingleObject(h, 0)
	return err == nil && ev == uint32(windows.WAIT_TIMEOUT)
}

// Ending a program that was started ends it and what it started from its
// own folder (NextBox's interface and core), and leaves alone what it
// started from elsewhere (what the user opened from it). One that has ended
// is not ended again: its number may be another program's by then.
func TestHeldProcessEndsItsOwn(t *testing.T) {
	install, elsewhere := t.TempDir(), t.TempDir()
	parent := copyExe(t, filepath.Join(install, "parent.exe"))
	inside := copyExe(t, filepath.Join(install, "runtime", "inside.exe"))
	outside := copyExe(t, filepath.Join(elsewhere, "outside.exe"))

	cmd := exec.Command(parent)
	cmd.Env = append(os.Environ(), roleEnv+"=parent", childrenEnv+"="+inside+"|"+outside)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	held := HoldProcess(cmd.Process.Pid)
	var pids []int
	// (all of them are this test's own; whatever is left of them goes with it,
	// before the folders they run from are removed)
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
		for _, pid := range pids {
			if p, err := os.FindProcess(pid); err == nil {
				p.Kill()
				p.Wait()
			}
		}
	})
	sc := bufio.NewScanner(stdout)
	for len(pids) < 2 && sc.Scan() {
		pid, err := strconv.Atoi(strings.TrimSpace(sc.Text()))
		if err != nil {
			t.Fatalf("the parent said %q", sc.Text())
		}
		pids = append(pids, pid)
	}
	if len(pids) != 2 || !held.Alive() || !runs(pids[0]) || !runs(pids[1]) {
		t.Fatalf("started: %v, parent alive %v", pids, held.Alive())
	}

	if !held.End(install) {
		t.Fatal("not ended")
	}
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && (held.Alive() || runs(pids[0])); {
		time.Sleep(50 * time.Millisecond)
	}
	if held.Alive() || runs(pids[0]) {
		t.Errorf("still there: the program %v, what it started from its folder %v", held.Alive(), runs(pids[0]))
	}
	if !runs(pids[1]) {
		t.Error("what it started from elsewhere was ended too")
	}
	if held.End(install) {
		t.Error("a program that had ended was ended again")
	}
}
