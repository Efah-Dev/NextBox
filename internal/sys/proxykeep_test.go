package sys

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// fakeConns stands for the proxy settings of Windows: no test writes the
// computer's own.
type fakeConns struct {
	names    []string // the dial-up / VPN entries
	conns    map[string]ConnProxy
	fail     map[string]error // by connection
	order    []string         // the connections written, in order
	notified int
}

func (f *fakeConns) entries() []string { return f.names }

func (f *fakeConns) get(name string) ConnProxy {
	p, ok := f.conns[name]
	if !ok {
		p.Flags = proxyTypeDirect
	}
	p.Name = name
	return p
}

func (f *fakeConns) set(p ConnProxy) error {
	if err := f.fail[p.Name]; err != nil {
		return err
	}
	f.order = append(f.order, p.Name)
	f.conns[p.Name] = p
	return nil
}

func (f *fakeConns) notify() { f.notified++ }

const (
	ours    = "127.0.0.1:2030"
	autoPAC = 4 // PROXY_TYPE_AUTO_PROXY_URL
)

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// The manual proxy and the exceptions the user had, on the LAN connection
// and on a VPN entry, are there again after NextBox left; in between every
// connection points at NextBox.
func TestProxyKeptAndPutBack(t *testing.T) {
	keep := filepath.Join(t.TempDir(), "sysproxy.json")
	lan := ConnProxy{Flags: proxyTypeDirect | proxyTypeProxy | autoPAC, Server: "proxy.example.com:8080", Bypass: "*.example.com;<local>"}
	vpn := ConnProxy{Name: "Office VPN", Flags: proxyTypeDirect, Server: "192.0.2.10:3128", Bypass: "intranet"} // there, switched off
	f := &fakeConns{names: []string{"Office VPN", "PPPoE"}, conns: map[string]ConnProxy{"": lan, "Office VPN": vpn}}
	if err := setProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "Office VPN", "PPPoE"} {
		if p := f.get(name); p.Server != ours || p.Bypass != defaultBypass || p.Flags&proxyTypeProxy == 0 {
			t.Errorf("%q while NextBox is the proxy: %+v", name, p)
		}
	}
	if f.get("").Flags&autoPAC == 0 {
		t.Error("the PAC setting was switched off")
	}
	if last := f.order[len(f.order)-1]; last != "" {
		t.Errorf("the LAN connection was not written last: %q", f.order)
	}
	if !exists(keep) || f.notified != 1 {
		t.Fatalf("kept %v, told %d times", exists(keep), f.notified)
	}

	if err := clearProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	if p := f.get(""); p != lan {
		t.Errorf("the LAN connection afterwards: %+v, want %+v", p, lan)
	}
	if p := f.get("Office VPN"); p != vpn {
		t.Errorf("the VPN entry afterwards: %+v, want %+v", p, vpn)
	}
	if p := f.get("PPPoE"); p.Server != "" || p.Bypass != "" || p.Flags&proxyTypeProxy != 0 {
		t.Errorf("an entry that had no proxy: %+v", p)
	}
	if exists(keep) {
		t.Error("the kept settings stayed behind")
	}
}

// A proxy on this computer is what another proxy program left behind: put
// back, it would cut every program off that follows the system proxy.
func TestProxyOnThisComputerNotPutBack(t *testing.T) {
	for _, server := range []string{"127.0.0.1:7890", "localhost:8888", "http=127.0.0.1:7890;https=127.0.0.1:7890", "socks=[::1]:1080", "http://127.0.0.5:80", "http=localhost:1 socks=0.0.0.0:2"} {
		keep := filepath.Join(t.TempDir(), "sysproxy.json")
		f := &fakeConns{conns: map[string]ConnProxy{"": {Flags: proxyTypeDirect | proxyTypeProxy, Server: server, Bypass: "<local>"}}}
		if err := setProxy(f, ours, keep); err != nil {
			t.Fatal(err)
		}
		if err := clearProxy(f, ours, keep); err != nil {
			t.Fatal(err)
		}
		if p := f.get(""); p.Server != "" || p.Bypass != "" || p.Flags&proxyTypeProxy != 0 {
			t.Errorf("%s came back: %+v", server, p)
		}
	}
	for server, want := range map[string]bool{
		"proxy.example.com:8080": false, "192.0.2.1:3128": false, "http=192.0.2.1:80;https=192.0.2.1:443": false, "": false,
		"LOCALHOST:1": true, "0.0.0.0:80": true, "127.0.0.1": true,
		// one server elsewhere: somebody's real proxy, not a leftover
		"http=192.0.2.1:80;socks=127.0.0.1:1080": false, "http=127.0.0.1:8080;https=proxy.example.com:8080": false,
		"localhost.corp.example:8080": false,
	} {
		if loopbackProxy(server) != want {
			t.Errorf("loopbackProxy(%q) = %v", server, !want)
		}
	}
	// … and such a proxy comes back whole
	keep := filepath.Join(t.TempDir(), "sysproxy.json")
	lan := ConnProxy{Flags: proxyTypeDirect | proxyTypeProxy, Server: "http=127.0.0.1:8080;https=proxy.example.com:8080", Bypass: "*.example.com"}
	f := &fakeConns{conns: map[string]ConnProxy{"": lan}}
	setProxy(f, ours, keep)
	clearProxy(f, ours, keep)
	if p := f.get(""); p != lan {
		t.Errorf("a proxy with one local part: %+v, want %+v", p, lan)
	}
}

// The port was changed between a run that ended without cleaning up and the
// next start: the start clears with the new address, and Windows still has
// the old one. That is NextBox's all the same (the file says so): it is
// taken away, and what the user had comes back.
func TestProxyPortChangedAfterACrash(t *testing.T) {
	keep := filepath.Join(t.TempDir(), "sysproxy.json")
	lan := ConnProxy{Flags: proxyTypeDirect | proxyTypeProxy, Server: "proxy.example.com:8080", Bypass: "*.example.com;<local>"}
	vpn := ConnProxy{Name: "Office VPN", Flags: proxyTypeDirect | proxyTypeProxy, Server: "192.0.2.10:3128"}
	f := &fakeConns{names: []string{"Office VPN"}, conns: map[string]ConnProxy{"": lan, "Office VPN": vpn}}
	if err := setProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	const moved = "127.0.0.1:2031"
	if err := clearProxy(f, moved, keep); err != nil { // what the next start does
		t.Fatal(err)
	}
	if f.get("") != lan || f.get("Office VPN") != vpn || exists(keep) {
		t.Fatalf("after the start: LAN %+v, VPN %+v, file there %v", f.get(""), f.get("Office VPN"), exists(keep))
	}

	// the same, with a connect at the new port before anything was cleared:
	// the dead address must not be kept as "the user's"
	setProxy(f, ours, keep)
	if err := setProxy(f, moved, keep); err != nil {
		t.Fatal(err)
	}
	// (an entry that refused the new address still has the old one)
	f.conns["Office VPN"] = ConnProxy{Name: "Office VPN", Flags: proxyTypeDirect | proxyTypeProxy, Server: ours, Bypass: defaultBypass}
	if err := clearProxy(f, moved, keep); err != nil {
		t.Fatal(err)
	}
	if f.get("") != lan || f.get("Office VPN") != vpn || exists(keep) {
		t.Errorf("after connect and disconnect at the new port: LAN %+v, VPN %+v, file there %v", f.get(""), f.get("Office VPN"), exists(keep))
	}
}

// After a crash the file holds the only copy of the user's settings: a
// connect that cannot write it anew leaves it, and it still works.
func TestProxyKeepNotRewritable(t *testing.T) {
	keep := filepath.Join(t.TempDir(), "sysproxy.json")
	lan := ConnProxy{Flags: proxyTypeDirect | proxyTypeProxy, Server: "proxy.example.com:8080", Bypass: "*.example.com"}
	f := &fakeConns{conns: map[string]ConnProxy{"": lan}}
	if err := setProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	// (killed) … and connected again, on another port, while the file cannot be written
	os.Mkdir(keep+".tmp", 0o755)
	os.WriteFile(filepath.Join(keep+".tmp", "x"), nil, 0o644)
	const moved = "127.0.0.1:2031"
	if err := setProxy(f, moved, keep); err != nil {
		t.Fatal(err)
	}
	if !exists(keep) {
		t.Fatal("the only copy of the user's settings was deleted")
	}
	os.RemoveAll(keep + ".tmp")
	if err := clearProxy(f, moved, keep); err != nil {
		t.Fatal(err)
	}
	if p := f.get(""); p != lan || exists(keep) {
		t.Errorf("afterwards: %+v, want %+v; file there %v", p, lan, exists(keep))
	}
	// with nothing of an old file in it, a file that cannot be written is
	// no file: something old would be put back as the user's
	g := &fakeConns{conns: map[string]ConnProxy{"": lan}}
	other := filepath.Join(t.TempDir(), "sysproxy.json")
	os.WriteFile(other, []byte(`{"addr":"127.0.0.1:1","conns":[{"name":"","flags":3,"server":"stale.example.com:1"}]}`), 0o600)
	os.Mkdir(other+".tmp", 0o755)
	os.WriteFile(filepath.Join(other+".tmp", "x"), nil, 0o644)
	setProxy(g, ours, other)
	if exists(other) {
		t.Error("a file of another time stayed")
	}
}

// A dial-up entry that cannot be written back keeps the file with its
// values (the LAN connection is done, so no error): the next clear does it.
func TestProxyEntryClearFails(t *testing.T) {
	keep := filepath.Join(t.TempDir(), "sysproxy.json")
	vpn := ConnProxy{Name: "Office VPN", Flags: proxyTypeDirect | proxyTypeProxy, Server: "192.0.2.10:3128", Bypass: "intranet"}
	f := &fakeConns{names: []string{"Office VPN"}, conns: map[string]ConnProxy{"Office VPN": vpn}, fail: map[string]error{}}
	if err := setProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	f.fail["Office VPN"] = errors.New("refused")
	if err := clearProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	if f.get("").Server != "" || f.get("Office VPN").Server != ours || !exists(keep) {
		t.Fatalf("LAN %+v, VPN %+v, file there %v", f.get(""), f.get("Office VPN"), exists(keep))
	}
	delete(f.fail, "Office VPN")
	if err := clearProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	if f.get("Office VPN") != vpn || exists(keep) {
		t.Errorf("VPN afterwards %+v, want %+v; file there %v", f.get("Office VPN"), vpn, exists(keep))
	}
}

// The LAN connection refuses the proxy: the set failed, and no entry may be
// left pointing at NextBox (the caller keeps no address to clear it with).
func TestProxySetFailsOnLAN(t *testing.T) {
	keep := filepath.Join(t.TempDir(), "sysproxy.json")
	vpn := ConnProxy{Name: "Office VPN", Flags: proxyTypeDirect | proxyTypeProxy, Server: "192.0.2.10:3128", Bypass: "intranet"}
	f := &fakeConns{names: []string{"Office VPN", "PPPoE"}, conns: map[string]ConnProxy{"Office VPN": vpn}, fail: map[string]error{"": errors.New("refused")}}
	if err := setProxy(f, ours, keep); err == nil {
		t.Fatal("no error")
	}
	if f.get("Office VPN") != vpn || f.get("PPPoE").Server != "" || f.get("PPPoE").Flags&proxyTypeProxy != 0 {
		t.Errorf("after a set that failed: VPN %+v, PPPoE %+v", f.get("Office VPN"), f.get("PPPoE"))
	}
	// the set works later: the entry's own values are still what is kept
	delete(f.fail, "")
	setProxy(f, ours, keep)
	clearProxy(f, ours, keep)
	if f.get("Office VPN") != vpn {
		t.Errorf("VPN afterwards %+v, want %+v", f.get("Office VPN"), vpn)
	}
}

// A file that is damaged is no file: the proxy is switched off, nothing of
// it is put back, and it goes.
func TestProxyKeepDamaged(t *testing.T) {
	keep := filepath.Join(t.TempDir(), "sysproxy.json")
	f := &fakeConns{conns: map[string]ConnProxy{"": {Flags: proxyTypeDirect | proxyTypeProxy, Server: ours, Bypass: defaultBypass}}}
	os.WriteFile(keep, []byte(`{"addr":"127.0.0.1:2030","conns":[{"name":"","flags":3,"server":"prox`), 0o600)
	if err := clearProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	if p := f.get(""); p.Server != "" || p.Flags&proxyTypeProxy != 0 || exists(keep) {
		t.Errorf("afterwards: %+v, file there %v", p, exists(keep))
	}
}

// What the user, or another program, set while NextBox was connected stays;
// nothing of before is put over it.
func TestProxyChangedMeanwhileIsLeft(t *testing.T) {
	keep := filepath.Join(t.TempDir(), "sysproxy.json")
	f := &fakeConns{names: []string{"Office VPN"}, conns: map[string]ConnProxy{"": {Flags: proxyTypeDirect | proxyTypeProxy, Server: "old.example.com:8080"}}}
	if err := setProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	theirs := ConnProxy{Flags: proxyTypeDirect | proxyTypeProxy, Server: "new.example.com:3128", Bypass: "x"}
	f.conns[""] = theirs
	f.order = nil
	if err := clearProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	if p := f.get(""); p != theirs {
		t.Errorf("the LAN connection: %+v, want %+v", p, theirs)
	}
	if p := f.get("Office VPN"); p.Server != "" || p.Flags&proxyTypeProxy != 0 {
		t.Errorf("the VPN entry still points at NextBox: %+v", p)
	}
	// written back unchanged after the entry, for the legacy registry values
	if len(f.order) != 2 || f.order[1] != "" {
		t.Errorf("written: %q", f.order)
	}
	if exists(keep) {
		t.Error("the kept settings stayed behind")
	}
}

// After a run that ended without cleaning up, the connections still point at
// NextBox: the next connect must not take that for the user's own proxy.
func TestProxyKeptAcrossACrash(t *testing.T) {
	keep := filepath.Join(t.TempDir(), "sysproxy.json")
	lan := ConnProxy{Flags: proxyTypeDirect | proxyTypeProxy, Server: "proxy.example.com:8080", Bypass: "*.example.com"}
	f := &fakeConns{conns: map[string]ConnProxy{"": lan}}
	if err := setProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	// (killed here) … and connected again, on another port
	const moved = "127.0.0.1:2031"
	if err := setProxy(f, moved, keep); err != nil {
		t.Fatal(err)
	}
	if err := clearProxy(f, moved, keep); err != nil {
		t.Fatal(err)
	}
	if p := f.get(""); p != lan {
		t.Errorf("the LAN connection afterwards: %+v, want %+v", p, lan)
	}
}

// A clear that fails keeps what it was to put back, and the next one does it.
func TestProxyClearFailsThenWorks(t *testing.T) {
	keep := filepath.Join(t.TempDir(), "sysproxy.json")
	lan := ConnProxy{Flags: proxyTypeDirect | proxyTypeProxy, Server: "proxy.example.com:8080"}
	f := &fakeConns{conns: map[string]ConnProxy{"": lan}, fail: map[string]error{}}
	if err := setProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	f.fail[""] = errors.New("refused")
	if err := clearProxy(f, ours, keep); err == nil {
		t.Fatal("no error")
	}
	if !exists(keep) || f.get("").Server != ours {
		t.Fatalf("kept %v, LAN %+v", exists(keep), f.get(""))
	}
	delete(f.fail, "")
	if err := clearProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	if p := f.get(""); p != lan {
		t.Errorf("the LAN connection afterwards: %+v, want %+v", p, lan)
	}
}

// Nothing kept (no file, or none asked for): the proxy is switched off and
// its address removed, as before there was anything to keep.
func TestProxyClearedWithoutKeep(t *testing.T) {
	f := &fakeConns{conns: map[string]ConnProxy{}}
	keep := filepath.Join(t.TempDir(), "sysproxy.json")
	if err := setProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	if exists(keep) {
		t.Error("a file although there was nothing to keep")
	}
	if err := clearProxy(f, ours, keep); err != nil {
		t.Fatal(err)
	}
	if p := f.get(""); p.Server != "" || p.Bypass != "" || p.Flags != proxyTypeDirect {
		t.Errorf("afterwards: %+v", p)
	}
	// a failed set says so: the LAN connection is the one that counts
	f.fail = map[string]error{"": errors.New("refused")}
	if err := setProxy(f, ours, ""); err == nil {
		t.Error("no error from a set that failed")
	}
}
