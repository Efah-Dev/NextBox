package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"nextbox/internal/core"
	"nextbox/internal/store"
)

func settingsPatch(t *testing.T, kv ...any) map[string]json.RawMessage {
	t.Helper()
	out := map[string]json.RawMessage{}
	for i := 0; i < len(kv); i += 2 {
		b, err := json.Marshal(kv[i+1])
		if err != nil {
			t.Fatal(err)
		}
		out[kv[i].(string)] = b
	}
	return out
}

func settingsOnDisk(t *testing.T, a *App) store.Settings {
	t.Helper()
	var s store.Settings
	b, err := os.ReadFile(filepath.Join(a.dataDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// Two switches right after each other, the second sent before the interface
// heard of the first: both stay, in either order. (Sent as whole settings,
// the second one carried the old value of the first and undid it.)
func TestPatchSettingsTwoQuickSwitches(t *testing.T) {
	for _, order := range [][2]string{{"systemProxy", "allowLan"}, {"allowLan", "systemProxy"}} {
		a, _ := testApp(t)
		before := a.store.Settings()
		want := map[string]bool{"systemProxy": !before.SystemProxy, "allowLan": !before.AllowLAN}
		for _, key := range order {
			if err := a.PatchSettings(settingsPatch(t, key, want[key])); err != nil {
				t.Fatal(err)
			}
		}
		for where, got := range map[string]store.Settings{"in memory": a.store.Settings(), "on disk": settingsOnDisk(t, a), "in the state": a.GetState().Settings} {
			if got.SystemProxy != want["systemProxy"] || got.AllowLAN != want["allowLan"] {
				t.Errorf("%v, %s: systemProxy %v allowLan %v, want %v %v", order, where, got.SystemProxy, got.AllowLAN, want["systemProxy"], want["allowLan"])
			}
		}
		// every other setting is what it was
		got := a.store.Settings()
		got.SystemProxy, got.AllowLAN = before.SystemProxy, before.AllowLAN
		if !sameJSON(got, before) {
			t.Errorf("%v: other settings changed", order)
		}
	}
}

// Many changes at once, and whole settings saved among them by a caller
// whose copy is as old as it gets: the patches all stay.
func TestPatchSettingsAtOnce(t *testing.T) {
	a, _ := testApp(t)
	changes := []map[string]json.RawMessage{
		settingsPatch(t, "systemProxy", true), settingsPatch(t, "allowLan", true), settingsPatch(t, "hideServer", true),
		settingsPatch(t, "closeToTray", true), settingsPatch(t, "logViewLimit", 777), settingsPatch(t, "testTimeout", 4321),
		settingsPatch(t, "theme", "dark"), settingsPatch(t, "hotkeys", map[string]string{"showWindow": "Ctrl+Alt+N"}),
	}
	var wg sync.WaitGroup
	for _, c := range changes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := a.PatchSettings(c); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	for where, s := range map[string]store.Settings{"in memory": a.store.Settings(), "on disk": settingsOnDisk(t, a)} {
		if !s.SystemProxy || !s.AllowLAN || !s.HideServer || !s.CloseToTray || s.LogViewLimit != 777 || s.TestTimeout != 4321 || s.Theme != "dark" || s.Hotkeys["showWindow"] != "Ctrl+Alt+N" {
			t.Errorf("%s: a change is missing: %+v", where, s)
		}
	}

	// SaveSettings and PatchSettings wait for each other (run with -race)
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); a.SaveSettings(a.store.Settings()) }()
		go func() { defer wg.Done(); a.PatchSettings(settingsPatch(t, "logViewLimit", 1000+i)) }()
	}
	wg.Wait()
}

// What a patch may hold, and what becomes of it.
func TestPatchSettingsValues(t *testing.T) {
	a, _ := testApp(t)
	// a name that is no setting: refused, nothing saved of the rest either
	if err := a.PatchSettings(settingsPatch(t, "allowLan", true, "allowLAN", true)); err == nil || !strings.Contains(err.Error(), "allowLAN") {
		t.Errorf("an unknown name: %v", err)
	}
	if err := a.PatchSettings(settingsPatch(t, "mixedPort", "many")); err == nil {
		t.Error("a port that is no number was taken")
	}
	if a.store.Settings().AllowLAN {
		t.Error("half of a refused patch was saved")
	}

	// a value replaces the one before as a whole: a map is not merged into
	if err := a.PatchSettings(settingsPatch(t, "hotkeys", map[string]string{"showWindow": "Ctrl+Alt+N", "tun": "Ctrl+Alt+T"}, "trayItems", []string{"nodes", "quit"}, "hideServer", true)); err != nil {
		t.Fatal(err)
	}
	if err := a.PatchSettings(settingsPatch(t, "hotkeys", map[string]string{"tun": "Ctrl+Alt+U"}, "trayItems", []string{"quit"}, "hideServer", false)); err != nil {
		t.Fatal(err)
	}
	s := a.store.Settings()
	if len(s.Hotkeys) != 1 || s.Hotkeys["tun"] != "Ctrl+Alt+U" || len(s.TrayItems) != 1 || s.HideServer {
		t.Errorf("hotkeys %v, tray %v, hideServer %v", s.Hotkeys, s.TrayItems, s.HideServer)
	}
	// a setting without a value goes back to what a missing one means
	if err := a.PatchSettings(settingsPatch(t, "mixedPort", 0)); err != nil || a.store.Settings().MixedPort != store.DefaultSettings().MixedPort {
		t.Errorf("port %d, %v", a.store.Settings().MixedPort, err)
	}

	// the schemes are not the interface's to replace; rules sent for a scheme
	// that is not in use any more are left out, the rest of the patch is taken
	rules := []store.Rule{{Kind: "suffix", Values: []string{"a.example"}, Target: store.TargetDirect}}
	cur := a.store.Settings()
	if err := a.PatchSettings(settingsPatch(t, "schemeId", cur.SchemeID, "rules", rules, "finalTarget", store.TargetDirect)); err != nil {
		t.Fatal(err)
	}
	if s := a.store.Settings(); ruleTargets(s) != "direct direct" {
		t.Fatalf("rules of the scheme in use: %q", ruleTargets(s))
	}
	other := []store.Rule{{Kind: "suffix", Values: []string{"b.example"}, Target: store.TargetBlock}}
	if err := a.PatchSettings(settingsPatch(t, "schemeId", cur.SchemeID+7, "rules", other, "finalTarget", "", "schemes", []store.Scheme{}, "theme", "light")); err != nil {
		t.Fatal(err)
	}
	s = a.store.Settings()
	if ruleTargets(s) != "direct direct" || s.SchemeID != cur.SchemeID || !sameJSON(s.Schemes, cur.Schemes) || s.Theme != "light" {
		t.Errorf("rules %q, scheme %d, theme %s", ruleTargets(s), s.SchemeID, s.Theme)
	}
}

// With a core running: three changes sent at once, one of which restarts the
// core on another port. Afterwards the settings, the port the core listens
// on and the system proxy say the same.
func TestPatchSettingsWithCore(t *testing.T) {
	bin := os.Getenv("NEXTBOX_CORE")
	if bin == "" {
		bin, _ = filepath.Abs(filepath.Join("..", "..", "build", "bin", "core", "NextBoxCore.exe"))
	}
	if _, err := os.Stat(bin); err != nil {
		t.Skip("the core is not built: " + bin)
	}
	if testing.Short() {
		t.Skip("starts the core")
	}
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
	first, _ := core.FreePort()
	s := st.Settings()
	s.MixedPort, s.SystemProxy, s.TunEnabled, s.RouteMode, s.StallMonitorOff = first, false, false, "direct", true
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	f := fakeProxy(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx, baseDir: base, store: st, logs: newLogBuffer(500), shell: &testShell{}}
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect()
	listens := func(port int) bool {
		c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 3*time.Second)
		if err != nil {
			return false
		}
		c.Close()
		return true
	}
	if !listens(first) {
		t.Fatalf("the core does not listen on %d\n%s", first, strings.Join(a.logs.Snapshot().Lines, "\n"))
	}

	second, _ := core.FreePort()
	var wg sync.WaitGroup
	for _, c := range []map[string]json.RawMessage{settingsPatch(t, "mixedPort", second), settingsPatch(t, "systemProxy", true), settingsPatch(t, "sniff", !s.Sniff)} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := a.PatchSettings(c); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	got := a.store.Settings()
	if got.MixedPort != second || !got.SystemProxy || got.Sniff == s.Sniff {
		t.Fatalf("settings: port %d (want %d), systemProxy %v, sniff %v", got.MixedPort, second, got.SystemProxy, got.Sniff)
	}
	want := fmt.Sprintf("127.0.0.1:%d", second)
	addr, mark := f.state()
	a.mu.Lock()
	remembered, mode := a.sysProxyAddr, a.proxyModeLocked()
	a.mu.Unlock()
	if addr != want || mark != want || remembered != want || mode != "system" {
		t.Errorf("system proxy %q, mark %q, remembered %q, mode %q; want %s\n%s", addr, mark, remembered, mode, want, strings.Join(a.logs.Snapshot().Lines, "\n"))
	}
	if !listens(second) || listens(first) {
		t.Errorf("the core listens on the new port: %v, on the old one: %v", listens(second), listens(first))
	}
	if st := a.GetState(); !st.Running || st.ProxyMode != "system" || st.Settings.MixedPort != second {
		t.Errorf("state: running %v, mode %q, port %d", st.Running, st.ProxyMode, st.Settings.MixedPort)
	}

	a.Disconnect()
	if addr, mark := f.state(); addr != "" || mark != "" {
		t.Errorf("after disconnecting: system proxy %q, mark %q", addr, mark)
	}
}
