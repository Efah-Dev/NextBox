//go:build e2e

package main

// Runs the built core process in a folder of its own and talks to it over
// its pipe, as the interface will:
//
//	go build -tags nextbox_core -o build/bin/nextbox-core.exe ./cmd/nextbox-core
//	go test -tags e2e ./cmd/nextbox-core
//
// It connects in direct mode with the system proxy switched off, so the
// computer's own proxy settings are never touched.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"nextbox/internal/ipc"
)

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	in, err := os.Open(from)
	if err != nil {
		t.Skip("not built: " + from)
	}
	defer in.Close()
	os.MkdirAll(filepath.Dir(to), 0o755)
	out, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
}

func TestCoreProcess(t *testing.T) {
	bin, _ := filepath.Abs(filepath.Join("..", "..", "build", "bin"))
	dir := t.TempDir()
	exe := filepath.Join(dir, "nextbox-core.exe")
	copyFile(t, filepath.Join(bin, "nextbox-core.exe"), exe)
	copyFile(t, filepath.Join(bin, "core", "sing-box.exe"), filepath.Join(dir, "core", "sing-box.exe"))

	pipe := fmt.Sprintf(`\\.\pipe\NextBoxCore-e2e-%d`, os.Getpid())
	cmd := exec.Command(exe, "--minimized", "--pipe="+pipe)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	defer cmd.Process.Kill()

	ctx := context.Background()
	var cl *ipc.Client
	var err error
	for i := 0; i < 100; i++ {
		if cl, err = ipc.Dial(ctx, pipe); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatal("the core did not open its pipe:", err)
	}
	defer cl.Close()
	if cl.Hello.Protocol != ipc.Protocol || cl.Hello.PID != cmd.Process.Pid {
		t.Fatalf("hello = %+v", cl.Hello)
	}

	// a second core of the same pipe gives way
	second := exec.Command(exe, "--minimized", "--pipe="+pipe)
	if err := second.Run(); err == nil || second.ProcessState.ExitCode() != 3 {
		t.Errorf("a second core: %v (exit %d), want exit 3", err, second.ProcessState.ExitCode())
	}

	var state struct {
		Version  string         `json:"version"`
		Running  bool           `json:"running"`
		DataDir  string         `json:"dataDir"`
		Settings map[string]any `json:"settings"`
		Groups   []struct {
			ID int64 `json:"id"`
		} `json:"groups"`
	}
	if err := cl.Call(ctx, "GetState", &state); err != nil {
		t.Fatal(err)
	}
	if state.Version == "" || state.Running || state.DataDir != filepath.Join(dir, "config") || len(state.Groups) != 1 {
		t.Fatalf("state = %+v", state)
	}

	time.Sleep(3 * time.Second)
	memory(t, "idle, not connected", cmd.Process.Pid)

	// a node pasted in, as the import box does
	link := "vless://11111111-2222-3333-4444-555555555555@node.example.com:443?security=tls&sni=node.example.com#e2e"
	var imported string
	if err := cl.Call(ctx, "ImportText", &imported, link, state.Groups[0].ID); err != nil {
		t.Fatal("ImportText:", err)
	}
	var profiles []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := cl.Call(ctx, "GetProfiles", &profiles, state.Groups[0].ID); err != nil || len(profiles) != 1 || profiles[0].Name != "e2e" {
		t.Fatalf("GetProfiles = %+v, %v", profiles, err)
	}

	// direct mode on a free port, and never the system proxy
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	s := state.Settings
	s["routeMode"], s["systemProxy"], s["tunEnabled"], s["mixedPort"] = "direct", false, false, port
	if err := cl.Call(ctx, "SaveSettings", nil, s); err != nil {
		t.Fatal("SaveSettings:", err)
	}
	if err := cl.Call(ctx, "GetState", &state); err != nil {
		t.Fatal(err)
	}
	if state.Settings["systemProxy"] != false || state.Settings["routeMode"] != "direct" {
		t.Fatalf("settings were not saved: %v %v", state.Settings["systemProxy"], state.Settings["routeMode"])
	}

	// connecting starts sing-box; the interface hears about it
	if err := cl.Call(ctx, "Connect", nil); err != nil {
		t.Fatal("Connect:", err)
	}
	seen := map[string]bool{}
	deadline := time.After(6 * time.Second)
wait:
	for !(seen["state"] && seen["traffic"] && seen["logs"]) {
		select {
		case ev, ok := <-cl.Events:
			if !ok {
				break wait
			}
			seen[ev.Name] = true
			if ev.Name == "traffic" {
				var v map[string]int64
				if json.Unmarshal(ev.Data, &v) != nil {
					t.Errorf("traffic data: %s", ev.Data)
				}
			}
		case <-deadline:
			break wait
		}
	}
	for _, name := range []string{"state", "traffic", "logs"} {
		if !seen[name] {
			t.Errorf("no %q event after connecting (got %v)", name, seen)
		}
	}
	if err := cl.Call(ctx, "GetState", &state); err != nil || !state.Running {
		t.Fatalf("running = %v, %v", state.Running, err)
	}
	memory(t, "connected (direct mode)", cmd.Process.Pid)
	// the proxy port answers
	if c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 2*time.Second); err != nil {
		t.Error("the mixed port does not answer:", err)
	} else {
		c.Close()
	}
	if err := cl.Call(ctx, "Disconnect", nil); err != nil {
		t.Fatal("Disconnect:", err)
	}

	// a failing call comes back as an error with a code
	var e *ipc.Error
	err = cl.Call(ctx, "SelectProfile", nil, 999999)
	if !asError(err, &e) || e.Code == "" || e.Message == "" {
		t.Errorf("SelectProfile of a missing node: %v", err)
	}

	// quitting ends the process, and tells the interface first
	if err := cl.Call(ctx, "Quit", nil); err != nil {
		t.Log("Quit:", err) // the pipe may close before the answer
	}
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		t.Fatal("the core did not exit after Quit")
	}
	if _, err := os.Stat(filepath.Join(dir, "config", "profiles.json")); err != nil {
		t.Error("the node list was not saved:", err)
	}
}

// memory logs what the core process (without sing-box) uses now.
func memory(t *testing.T, what string, pid int) {
	out, err := exec.Command("powershell", "-NoProfile", "-Command",
		fmt.Sprintf("$p = Get-Process -Id %d; 'private {0:N1} MB, working set {1:N1} MB' -f ($p.PrivateMemorySize64/1MB), ($p.WorkingSet64/1MB)", pid)).Output()
	if err == nil {
		t.Logf("core process, %s: %s", what, strings.TrimSpace(string(out)))
	}
}

func asError(err error, target **ipc.Error) bool {
	e, ok := err.(*ipc.Error)
	if ok {
		*target = e
	}
	return ok
}
