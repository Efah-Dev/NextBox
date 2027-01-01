package app

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"nextbox/internal/core"
	"nextbox/internal/store"
)

// behindASave runs what the interface sends (a patch) and then what NextBox
// does by itself, both while a save in front of them is still restarting
// the core (it holds settingsMu for seconds), and lets that save finish.
func behindASave(t *testing.T, a *App, patch map[string]any, own func()) {
	t.Helper()
	a.settingsMu.Lock()
	done := make(chan struct{}, 2)
	go func() {
		var kv []any
		for k, v := range patch {
			kv = append(kv, k, v)
		}
		if err := a.PatchSettings(settingsPatch(t, kv...)); err != nil {
			t.Error(err)
		}
		done <- struct{}{}
	}()
	time.Sleep(200 * time.Millisecond)
	go func() { own(); done <- struct{}{} }()
	time.Sleep(200 * time.Millisecond)
	a.settingsMu.Unlock()
	<-done
	<-done
}

// A hotkey, the tray, a change of scheme or a policy group that goes change
// the settings as they are when their turn comes. Reading them when asked
// and saving them whole later, they undid a patch that waited in front of
// them.
func TestOwnChangesKeepAWaitingPatch(t *testing.T) {
	t.Run("hotkey", func(t *testing.T) {
		a, _ := testApp(t)
		before := a.store.Settings()
		behindASave(t, a, map[string]any{"hideServer": !before.HideServer}, func() { a.runHotkey("systemProxy") })
		if got := a.store.Settings(); got.HideServer == before.HideServer || got.SystemProxy == before.SystemProxy {
			t.Errorf("hideServer %v→%v, systemProxy %v→%v: both were to change", before.HideServer, got.HideServer, before.SystemProxy, got.SystemProxy)
		}
	})
	t.Run("route mode", func(t *testing.T) {
		a, _ := testApp(t)
		before := a.store.Settings()
		behindASave(t, a, map[string]any{"testTimeout": 4321}, func() { a.runHotkey("routeMode") })
		if got := a.store.Settings(); got.TestTimeout != 4321 || got.RouteMode == before.RouteMode {
			t.Errorf("testTimeout %d, routeMode %s→%s", got.TestTimeout, before.RouteMode, got.RouteMode)
		}
	})
	t.Run("scheme", func(t *testing.T) {
		a, _ := testApp(t)
		first := a.store.Settings().SchemeID
		if _, err := a.AddScheme("two", -1); err != nil {
			t.Fatal(err)
		}
		before := a.store.Settings()
		behindASave(t, a, map[string]any{"closeToTray": !before.CloseToTray, "testTimeout": 4321}, func() {
			if err := a.UseScheme(first); err != nil {
				t.Error(err)
			}
		})
		if got := a.store.Settings(); got.TestTimeout != 4321 || got.CloseToTray == before.CloseToTray || got.SchemeID != first {
			t.Errorf("testTimeout %d, closeToTray %v (was %v), scheme %d (want %d)", got.TestTimeout, got.CloseToTray, before.CloseToTray, got.SchemeID, first)
		}
	})
	t.Run("policy group deleted", func(t *testing.T) {
		a, policy, _ := deviceWithRules(t, 0)
		before := a.store.Settings()
		behindASave(t, a, map[string]any{"hideServer": !before.HideServer}, func() {
			if err := a.DeletePolicy(policy); err != nil {
				t.Error(err)
			}
		})
		got := a.store.Settings()
		if got.HideServer == before.HideServer || strings.Contains(ruleTargets(got), "policy:") {
			t.Errorf("hideServer %v→%v, rules %q", before.HideServer, got.HideServer, ruleTargets(got))
		}
	})
	t.Run("backup import", func(t *testing.T) {
		a, _, _ := deviceWithRules(t, 0)
		file := backupFile(t, a, BackupOptions{Appearance: true})
		before := a.store.Settings()
		behindASave(t, a, map[string]any{"testTimeout": 4321}, func() {
			if _, err := a.ImportBackup(file, BackupOptions{Appearance: true}); err != nil {
				t.Error(err)
			}
		})
		if got := a.store.Settings(); got.TestTimeout != 4321 {
			t.Errorf("testTimeout %d (was %d): the import saved the settings it had read before the patch", got.TestTimeout, before.TestTimeout)
		}
	})
}

// A patch names its values: null is none, and would quietly have put the
// setting back to its default.
func TestPatchSettingsRefusesNull(t *testing.T) {
	a, _ := testApp(t)
	if err := a.PatchSettings(settingsPatch(t, "mixedPort", 2099)); err != nil {
		t.Fatal(err)
	}
	if err := a.PatchSettings(settingsPatch(t, "hideServer", true, "mixedPort", nil)); err == nil || !strings.Contains(err.Error(), "mixedPort") {
		t.Errorf("a null value: %v", err)
	}
	if s := a.store.Settings(); s.MixedPort != 2099 || s.HideServer {
		t.Errorf("port %d, hideServer %v after a refused patch", s.MixedPort, s.HideServer)
	}
}

// 系统代理 switched off while connected, and Windows does not let go of the
// proxy: the switch is back on (which is the truth), the call says why, and
// switching it off again tries again.
func TestSystemProxySwitchedOffAndRefused(t *testing.T) {
	a, _ := testApp(t)
	f := fakeProxy(t)
	if err := a.PatchSettings(settingsPatch(t, "systemProxy", true)); err != nil {
		t.Fatal(err)
	}
	s := a.store.Settings()
	a.mu.Lock()
	a.proc, a.startedCore = new(core.Process), coreKey(s) // connected
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.proc = nil; a.mu.Unlock() }()
	if err := a.applySystemProxy(s, true); err != nil {
		t.Fatal(err)
	}
	ours := proxyAddr(s)

	f.clearErr = errors.New("refused")
	if err := a.PatchSettings(settingsPatch(t, "systemProxy", false)); err == nil {
		t.Fatal("no error from a switch that did not work")
	}
	st := a.GetState()
	if addr, mark := f.state(); !a.store.Settings().SystemProxy || !settingsOnDisk(t, a).SystemProxy || !st.Settings.SystemProxy || st.ProxyMode != "system" || addr != ours || mark != ours {
		t.Fatalf("stored %v, on disk %v, state %v, mode %q, Windows %q, mark %q", a.store.Settings().SystemProxy, settingsOnDisk(t, a).SystemProxy, st.Settings.SystemProxy, st.ProxyMode, addr, mark)
	}
	// a save of something else leaves it alone: the switch is on, and so is the proxy
	tries := f.clears
	if err := a.PatchSettings(settingsPatch(t, "hideServer", true)); err != nil || f.clears != tries {
		t.Errorf("another save: %v, %d more tries", err, f.clears-tries)
	}

	f.clearErr = nil
	if err := a.PatchSettings(settingsPatch(t, "systemProxy", false)); err != nil {
		t.Fatal(err)
	}
	if addr, mark := f.state(); addr != "" || mark != "" || a.store.Settings().SystemProxy || a.GetState().ProxyMode != "" {
		t.Errorf("after the second try: Windows %q, mark %q, stored %v, mode %q", addr, mark, a.store.Settings().SystemProxy, a.GetState().ProxyMode)
	}
}

// A proxy that stayed set while it should not be (under TUN, say, where the
// switch is left on and cannot be put back) is tried again by any save.
func TestStuckSystemProxyIsTriedAgain(t *testing.T) {
	a, _ := testApp(t)
	f := fakeProxy(t)
	s := a.store.Settings()
	s.SystemProxy = true
	a.store.SaveSettings(s)
	a.applySystemProxy(s, true)
	f.clearErr = errors.New("refused")
	a.applySystemProxy(store.Settings{}, false) // the disconnect
	f.clearErr = nil
	if addr, _ := f.state(); addr == "" {
		t.Fatal("the clear was to fail")
	}
	// not connected, and the proxy still points at NextBox: the next save of anything tries again
	if err := a.PatchSettings(settingsPatch(t, "hideServer", true)); err != nil {
		t.Fatal(err)
	}
	if addr, mark := f.state(); addr != "" || mark != "" {
		t.Errorf("Windows %q, mark %q", addr, mark)
	}
}

// What a start was made with is compared with the store when it is done.
func TestStartedBehind(t *testing.T) {
	a, _ := testApp(t)
	g, _ := a.store.AddGroup(store.Group{Name: "own"})
	added, _ := a.store.AddProfiles(g.ID, []store.Profile{socksNode("run", "192.0.2.1", 1080)})
	a.store.SetSelected(added[0].ID)
	_, arm := armed(t, a)
	arm() // "started": the nodes noted
	a.mu.Lock()
	a.startedCore = coreKey(a.store.Settings())
	a.mu.Unlock()
	if why := a.startedBehind(); why != "" {
		t.Fatalf("nothing changed: %q", why)
	}
	// a setting the core does not depend on
	s := a.store.Settings()
	s.HideServer = !s.HideServer
	a.store.SaveSettings(s)
	if why := a.startedBehind(); why != "" {
		t.Errorf("a setting of the window: %q", why)
	}
	// one it does
	s.MixedPort++
	a.store.SaveSettings(s)
	if why := a.startedBehind(); why != "连接时设置改了，重新连接" {
		t.Errorf("the port changed: %q", why)
	}
	s.MixedPort--
	a.store.SaveSettings(s)
	// the node in use, edited while the core was starting (nothing ran then
	// that an edit could have restarted)
	p, _ := a.store.Profile(added[0].ID)
	p.Outbound = map[string]any{"type": "socks", "server": "192.0.2.50", "server_port": 2001}
	if _, err := a.store.SaveProfile(p); err != nil {
		t.Fatal(err)
	}
	if why := a.startedBehind(); !strings.Contains(why, "run") {
		t.Errorf("the node in use changed: %q", why)
	}
}

// Two batches of subscription updates at once: the second one's beginning
// must not forget the restart the first is waiting with, and what the core
// was started with stays noted until a restart is really on its way.
func TestOverlappingBatchesKeepTheRestart(t *testing.T) {
	a, _ := testApp(t)
	g, _ := a.store.AddGroup(store.Group{Name: "own"})
	added, _ := a.store.AddProfiles(g.ID, []store.Profile{socksNode("run", "192.0.2.1", 1080)})
	a.store.SetSelected(added[0].ID)
	restarts, arm := armed(t, a)
	arm()
	// batch A is applying its subscriptions (updateSubscriptions, first half)
	a.mu.Lock()
	a.holdRestart++
	a.mu.Unlock()
	moved(t, a, added[0].ID, 2001) // an update of batch A moves the node in use
	moved(t, a, added[0].ID, 2002) // … and another one
	a.mu.Lock()
	held, noted := a.heldRestart, a.used != nil
	a.mu.Unlock()
	if !held || !noted || *restarts != 0 {
		t.Fatalf("waiting %v, still noted %v, restarts %d", held, noted, *restarts)
	}
	said := 0
	for _, l := range a.logs.Snapshot().Lines {
		if strings.Contains(l, "重新连接") {
			said++
		}
	}
	if said != 1 {
		t.Errorf("said %d times while waiting", said)
	}
	// batch B (the user's 全部更新) comes and goes meanwhile, with nothing in use changed
	a.updateSubscriptions(nil)
	// batch A ends (updateSubscriptions, second half)
	a.mu.Lock()
	a.holdRestart--
	restart := a.heldRestart && a.holdRestart == 0
	a.mu.Unlock()
	if !restart {
		t.Error("the restart that waited for the end of the batch never comes")
	}
	// the next batch starts clean
	a.updateSubscriptions(nil)
	a.mu.Lock()
	held = a.heldRestart
	a.mu.Unlock()
	if held {
		t.Error("a restart is still said to wait after the batches")
	}
}

// liveDirect connects an App in direct mode (no node needed) with the real
// core, on a port of its own.
func liveDirect(t *testing.T) (*App, *fakeSysProxy) {
	t.Helper()
	bin := liveCore(t)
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
	port, _ := core.FreePort()
	s := st.Settings()
	s.MixedPort, s.SystemProxy, s.TunEnabled, s.RouteMode, s.StallMonitorOff = port, false, false, "direct", true
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	f := fakeProxy(t)
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{ctx: ctx, baseDir: base, store: st, logs: newLogBuffer(2000), shell: &testShell{}}
	if err := a.Connect(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Disconnect(); cancel() })
	return a, f
}

func listens(port int) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 3*time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func coreStarts(a *App) int {
	n := 0
	for _, l := range a.logs.Snapshot().Lines {
		if strings.Contains(l, "内核已启动") {
			n++
		}
	}
	return n
}

// A setting the core depends on is saved while a connect is starting the
// core: there is no core yet to restart, and the one that comes up was
// started with the old value. It must not stay that way.
func TestSettingSavedDuringConnect(t *testing.T) {
	a, f := liveDirect(t)
	first := a.store.Settings().MixedPort
	second, _ := core.FreePort()
	starting := func() int {
		n := 0
		for _, l := range a.logs.Snapshot().Lines {
			if strings.Contains(l, "正在启动直连模式") {
				n++
			}
		}
		return n
	}
	was := starting()
	done := make(chan error, 1)
	go func() { done <- a.Connect() }() // a reconnect: the user's, or one a node edit asked for
	// until it has read the settings and is starting the core (which takes a moment)
	for end := time.Now().Add(10 * time.Second); starting() == was && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	if a.isRunning() {
		t.Log("the core was up already: the save came too late to be the case this is about")
	}
	if err := a.PatchSettings(settingsPatch(t, "mixedPort", second, "systemProxy", true)); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !listens(second) || listens(first) {
		t.Errorf("the settings say port %d: the core listens there %v, on the old %d %v", second, listens(second), first, listens(first))
	}
	if addr, _ := f.state(); addr != "127.0.0.1:"+strconv.Itoa(second) {
		t.Errorf("system proxy %q", addr)
	}
	// and not more often than needed: the first connect, the reconnect, and one round for the change
	if n := coreStarts(a); n > 3 {
		t.Errorf("%d core starts", n)
	}
	// a setting that keeps changing does not keep the core restarting: one
	// restart per save, and none for a save that changes nothing of the core
	before := coreStarts(a)
	for i := 0; i < 3; i++ {
		if err := a.PatchSettings(settingsPatch(t, "hideServer", i%2 == 0)); err != nil {
			t.Fatal(err)
		}
	}
	if n := coreStarts(a); n != before {
		t.Errorf("%d restarts for settings the core does not depend on", n-before)
	}
}

// A restart that was asked for while the core ran gets its turn after the
// user disconnected: it must not connect again.
func TestQueuedRestartAfterDisconnect(t *testing.T) {
	a, _ := liveDirect(t)
	a.opMu.Lock() // something short holds it: a node switch, say
	started := make(chan error, 1)
	go func() { started <- a.restartIfRunning() }() // as an edit of a node in use asks; the core runs
	time.Sleep(300 * time.Millisecond)
	a.stopLocked() // the user's Disconnect got the lock first
	a.opMu.Unlock()
	if err := <-started; err != nil {
		t.Error(err)
	}
	if a.isRunning() {
		t.Error("connected again after the user disconnected")
	}
	// the same for a save and for a waiting batch's restart
	if err := a.PatchSettings(settingsPatch(t, "mixedPort", a.store.Settings().MixedPort+1)); err != nil || a.isRunning() {
		t.Errorf("a save while disconnected: %v, running %v", err, a.isRunning())
	}
}

// Everything that takes settingsMu, opMu and mu, at once, with a real core:
// it ends (no deadlock), and under -race nothing is touched unguarded.
func TestSettingsAndConnectsAtOnce(t *testing.T) {
	a, _ := liveDirect(t)
	var wg sync.WaitGroup
	run := func(n int, fn func(i int)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < n; i++ {
				fn(i)
			}
		}()
	}
	run(8, func(i int) { a.PatchSettings(settingsPatch(t, "sniff", i%2 == 0)); time.Sleep(20 * time.Millisecond) }) // restarts the core
	run(100, func(i int) {
		a.PatchSettings(settingsPatch(t, "hideServer", i%2 == 0))
		time.Sleep(10 * time.Millisecond)
	}) // does not
	run(30, func(i int) { a.runHotkey("systemProxy"); time.Sleep(30 * time.Millisecond) })
	run(30, func(i int) {
		a.reconnectIfUsed()
		a.switchNode(1)
		a.switchPolicy(1)
		a.restartIfRunning()
		time.Sleep(40 * time.Millisecond)
	})
	run(4, func(i int) { time.Sleep(400 * time.Millisecond); a.Disconnect(); a.Connect() })
	run(200, func(i int) { a.GetState(); a.emitState(); time.Sleep(5 * time.Millisecond) })
	run(5, func(i int) { a.changeSchemes(func(s *store.Settings) error { return nil }) })
	run(5, func(i int) { a.store.Flush(); a.usedChange(); a.applySystemProxy(a.store.Settings(), false) })
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(150 * time.Second):
		buf := make([]byte, 1<<20)
		t.Fatalf("still running after 150 s\n%s", buf[:runtime.Stack(buf, true)])
	}
}
