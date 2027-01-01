package app

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"nextbox/internal/store"
)

// fakeSysProxy stands for the system proxy of Windows and for the mark that
// has it taken away at the next logon.
type fakeSysProxy struct {
	mu       sync.Mutex
	addr     string // what the system proxy points at
	mark     string // the address the mark names, "" without one
	keep     string // the file the calls named
	setErr   error
	clearErr error
	sets     []string
	clears   int
}

func (f *fakeSysProxy) set(addr, keep string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.setErr != nil {
		return f.setErr
	}
	f.addr, f.keep = addr, keep
	f.sets = append(f.sets, addr)
	return nil
}

func (f *fakeSysProxy) clear(addr, keep string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clears++
	if f.clearErr != nil {
		return f.clearErr
	}
	if f.addr == addr {
		f.addr = ""
	}
	f.keep = keep
	return nil
}

func (f *fakeSysProxy) cleanup(addr string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mark = addr
	return nil
}

func (f *fakeSysProxy) state() (addr, mark string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.addr, f.mark
}

func (f *fakeSysProxy) use() {
	setSystemProxy, clearSystemProxy, setProxyCleanup = f.set, f.clear, f.cleanup
}

// No test may change the proxy of the computer it runs on: every test of
// this package gets the fake, whether it thinks of the system proxy or not.
func init() { (&fakeSysProxy{}).use() }

// fakeProxy gives a test a system proxy of its own to look at.
func fakeProxy(t *testing.T) *fakeSysProxy {
	t.Helper()
	f := &fakeSysProxy{}
	f.use()
	t.Cleanup(func() { (&fakeSysProxy{}).use() })
	return f
}

func shownNotices(sh *testShell) []map[string]string {
	var out []map[string]string
	for _, n := range sh.got("notice") {
		if m, ok := n.(map[string]string); ok {
			out = append(out, m)
		}
	}
	return out
}

// Windows refusing the system proxy at a connect is told, as a warning: the
// connect itself worked, and only the local port is there.
func TestSystemProxyRefusedIsTold(t *testing.T) {
	a, sh := testApp(t)
	f := fakeProxy(t)
	s := a.store.Settings()
	s.SystemProxy, s.TunEnabled = true, false

	f.setErr = errors.New("refused")
	a.systemProxyAtStart(s)
	got := shownNotices(sh)
	if len(got) != 1 || got[0]["kind"] != "warn" || got[0]["text"] != "系统代理没有设置成功，现在只有本地端口可用" {
		t.Fatalf("notices: %v", got)
	}
	if a.sysProxyAddr != "" {
		t.Errorf("the system proxy is taken for set: %q", a.sysProxyAddr)
	}

	// set without trouble: nothing to tell, and the file for the user's own
	// proxy is the one in the data folder
	f.setErr = nil
	a.systemProxyAtStart(s)
	if addr, mark := f.state(); addr != proxyAddr(s) || mark != addr || f.keep != filepath.Join(a.dataDir(), "sysproxy.json") {
		t.Errorf("system proxy %q, mark %q, kept in %q", addr, mark, f.keep)
	}
	if n := len(shownNotices(sh)); n != 1 {
		t.Errorf("%d notices after a set that worked", n)
	}
	// under TUN, or switched off, nothing is set
	a2, _ := testApp(t)
	s.TunEnabled = true
	a2.systemProxyAtStart(s)
	s.SystemProxy, s.TunEnabled = false, false
	a2.systemProxyAtStart(s)
	if len(f.sets) != 1 {
		t.Errorf("set %d times", len(f.sets))
	}
}

// A system proxy that could not be taken away is still NextBox's: the
// address and the mark for the next logon stay, and the next stop tries again.
func TestSystemProxyClearIsTriedAgain(t *testing.T) {
	a, _ := testApp(t)
	f := fakeProxy(t)
	s := a.store.Settings()
	if err := a.applySystemProxy(s, true); err != nil {
		t.Fatal(err)
	}
	ours := proxyAddr(s)

	f.clearErr = errors.New("refused")
	if err := a.applySystemProxy(store.Settings{}, false); err == nil {
		t.Fatal("no error from a clear that failed")
	}
	if addr, mark := f.state(); a.sysProxyAddr != ours || mark != ours || addr != ours {
		t.Fatalf("after the failed clear: remembered %q, mark %q, system proxy %q", a.sysProxyAddr, mark, addr)
	}

	// a stop without a core (the core went with the failed clear) tries again
	f.clearErr = nil
	a.stopLocked()
	if addr, mark := f.state(); a.sysProxyAddr != "" || mark != "" || addr != "" {
		t.Errorf("after the second try: remembered %q, mark %q, system proxy %q", a.sysProxyAddr, mark, addr)
	}
	tries := f.clears
	a.stopLocked() // nothing left to take away
	if f.clears != tries {
		t.Error("cleared again with nothing set")
	}
}

// At start, what a crash left is taken away; the mark only goes when that
// worked.
func TestLeftoverProxyAtStart(t *testing.T) {
	a, _ := testApp(t)
	f := fakeProxy(t)
	s := a.store.Settings()
	f.addr, f.mark = proxyAddr(s), proxyAddr(s)

	f.clearErr = errors.New("refused")
	a.clearLeftoverProxy(s)
	if _, mark := f.state(); mark == "" {
		t.Error("the mark is gone although the proxy is still set")
	}
	f.clearErr = nil
	a.clearLeftoverProxy(s)
	if addr, mark := f.state(); addr != "" || mark != "" {
		t.Errorf("system proxy %q, mark %q", addr, mark)
	}
}

// A port that changed while a clear had failed: the old address is taken
// away before the new one is set.
func TestSystemProxyMovesPort(t *testing.T) {
	a, _ := testApp(t)
	f := fakeProxy(t)
	s := a.store.Settings()
	a.applySystemProxy(s, true)
	f.clearErr = errors.New("refused")
	a.applySystemProxy(store.Settings{}, false)
	f.clearErr = nil
	before := f.clears
	s.MixedPort++
	if err := a.applySystemProxy(s, true); err != nil {
		t.Fatal(err)
	}
	if addr, mark := f.state(); addr != proxyAddr(s) || mark != addr || a.sysProxyAddr != addr || f.clears != before+1 {
		t.Errorf("system proxy %q, mark %q, remembered %q, %d clears", addr, mark, a.sysProxyAddr, f.clears-before)
	}
}
