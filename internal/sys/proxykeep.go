package sys

// The system proxy, and the user's own proxy settings that are kept while
// NextBox is the system proxy: a manual proxy with its list of exceptions
// (a company's, say) is what was there before NextBox connected, and is what
// has to be there again afterwards. What Windows stores is read and written
// through proxyConns (WinINet on Windows, a fake in the tests), so that no
// test changes the computer's own settings.

import (
	"encoding/json"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
)

// PROXY_TYPE_* flags of a connection.
const (
	proxyTypeDirect = 1
	proxyTypeProxy  = 2
)

var defaultBypass = strings.Join([]string{
	"localhost", "127.*", "10.*", "172.16.*", "172.17.*", "172.18.*", "172.19.*",
	"172.20.*", "172.21.*", "172.22.*", "172.23.*", "172.24.*", "172.25.*",
	"172.26.*", "172.27.*", "172.28.*", "172.29.*", "172.30.*", "172.31.*",
	"192.168.*", "<local>",
}, ";")

// ConnProxy is the proxy of one connection of Windows: the LAN connection
// (Name "") or a dial-up / VPN entry, which has settings of its own.
type ConnProxy struct {
	Name   string `json:"name"`
	Flags  uint32 `json:"flags"` // PROXY_TYPE_*
	Server string `json:"server,omitempty"`
	Bypass string `json:"bypass,omitempty"`
}

// proxyConns is where the proxy settings are.
type proxyConns interface {
	entries() []string // the dial-up / VPN entries, by name
	get(name string) ConnProxy
	set(p ConnProxy) error
	notify() // tells the programs that the settings changed
}

// keptProxy is the file the user's settings are kept in (in NextBox's data
// folder) while the system proxy is NextBox's.
type keptProxy struct {
	Addr string `json:"addr"` // what NextBox set last
	// Old are addresses NextBox set before that and some connection still
	// had when Addr was set: a run that ended without cleaning up, and a
	// port that was changed since.
	Old   []string    `json:"old,omitempty"`
	Conns []ConnProxy `json:"conns"` // what the connections had before
}

func (k keptProxy) conn(name string) (ConnProxy, bool) {
	for _, p := range k.Conns {
		if p.Name == name {
			return p, true
		}
	}
	return ConnProxy{}, false
}

// mine reports whether server is a proxy NextBox set: addr, the address it
// has now, or one the file remembers. Going by addr alone, a port changed
// between a crash and the next start made NextBox's own dead address
// "somebody else's proxy": it was left in Windows, and the user's settings
// thrown away.
func (k keptProxy) mine(server, addr string) bool {
	return server != "" && (server == addr || server == k.Addr || slices.Contains(k.Old, server))
}

func loadKept(file string) keptProxy {
	var k keptProxy
	if file == "" {
		return k
	}
	if b, err := os.ReadFile(file); err == nil {
		if json.Unmarshal(b, &k) != nil {
			return keptProxy{}
		}
	}
	return k
}

// keepProxy writes down what the connections have now, before they are
// pointed at addr. A connection that still points at NextBox (a run that
// ended without cleaning up) keeps what was written down for it then: its
// present values are NextBox's own, not the user's.
func keepProxy(b proxyConns, names []string, addr, file string) {
	old := loadKept(file)
	kept := keptProxy{Addr: addr}
	taken := false // something of the old file is carried over
	for _, name := range names {
		cur := b.get(name)
		if old.mine(cur.Server, addr) {
			if cur.Server != addr && !slices.Contains(kept.Old, cur.Server) {
				kept.Old = append(kept.Old, cur.Server)
			}
			if p, ok := old.conn(name); ok {
				kept.Conns = append(kept.Conns, p)
				taken = true
			}
			continue
		}
		if cur.Server != "" || cur.Bypass != "" {
			kept.Conns = append(kept.Conns, cur)
		}
	}
	if len(kept.Conns) == 0 && len(kept.Old) == 0 {
		os.Remove(file)
		return
	}
	data, err := json.MarshalIndent(kept, "", "  ")
	if err == nil {
		// in one step: a file cut short would lose the user's settings
		tmp := file + ".tmp"
		if err = os.WriteFile(tmp, data, 0o600); err == nil {
			err = os.Rename(tmp, file)
		}
	}
	if err != nil && !taken {
		// nothing kept is better than something old. (With something taken
		// from it, the old file is the only copy of the user's settings and
		// stays: it still says which address is NextBox's.)
		os.Remove(file)
	}
}

// setProxy points every connection at addr ("host:port"). With keep (a file),
// what they had before is written there first, for clearProxy to put back.
func setProxy(b proxyConns, addr, keep string) error {
	// Dial-up (PPPoE) and VPN connections each have proxy settings of their
	// own, which replace the LAN ones while such a connection is up. The LAN
	// connection goes last: WinINet mirrors whichever connection was written
	// last into the legacy registry values (ProxyEnable / ProxyServer).
	names := append(b.entries(), "")
	if keep != "" {
		keepProxy(b, names, addr, keep)
	}
	var written []ConnProxy // as they were before
	for _, name := range names {
		was := b.get(name)
		err := b.set(ConnProxy{Name: name, Flags: was.Flags | proxyTypeDirect | proxyTypeProxy, Server: addr, Bypass: defaultBypass})
		if err != nil && name == "" {
			// The LAN connection is the one that counts: the caller takes
			// the proxy for not set, and remembers no address to take it
			// away with. The entries written before it go back to what they
			// had, or they would point at NextBox for good.
			for _, p := range written {
				b.set(p)
			}
			if len(written) > 0 {
				b.notify()
			}
			return err
		}
		if err == nil {
			written = append(written, was)
		}
	}
	b.notify()
	return nil
}

// clearProxy takes NextBox's proxy away again, but only from the connections
// that still point to NextBox (addr, or an address keep remembers), so a
// proxy set meanwhile by the user or another program is left alone. A
// connection gets back what keep has for it; without that, its proxy is
// switched off.
//
// The address is removed as well then, not just switched off: programs that
// read the settings on their own (download managers such as IDM) otherwise
// keep using the stale "ProxyServer" and fail on a port nobody listens on.
//
// keep stays for as long as a connection still points to NextBox: the LAN
// connection that could not be written (an error, for the caller to try
// again), or a dial-up entry (no error: the next start tries again).
func clearProxy(b proxyConns, addr, keep string) error {
	kept := loadKept(keep)
	ours := func(p ConnProxy) bool { return addr == "" || kept.mine(p.Server, addr) }
	entryChanged := false
	for _, name := range b.entries() {
		if cur := b.get(name); ours(cur) {
			entryChanged = b.set(restored(cur, kept, addr)) == nil || entryChanged
		}
	}
	defer b.notify()
	lan := b.get("")
	if !ours(lan) {
		// someone else's proxy: keep it. Written back unchanged after an
		// entry was, so that the legacy registry values describe the LAN
		// connection again (see setProxy).
		if entryChanged {
			lan.Flags |= proxyTypeDirect
			b.set(lan)
		}
	} else if err := b.set(restored(lan, kept, addr)); err != nil {
		return err
	}
	if keep == "" {
		return nil
	}
	for _, name := range append(b.entries(), "") {
		if kept.mine(b.get(name).Server, addr) {
			return nil
		}
	}
	os.Remove(keep)
	return nil
}

// restored is what a connection has once NextBox left it: the proxy and the
// exceptions it had before, or none. Other settings (auto detect, PAC) stay
// as they are now. A proxy on this computer itself is not put back: it is
// what another proxy program left behind (or NextBox, before), and with
// nothing listening there every program that follows the system proxy would
// be cut off.
func restored(cur ConnProxy, kept keptProxy, addr string) ConnProxy {
	out := ConnProxy{Name: cur.Name, Flags: (cur.Flags | proxyTypeDirect) &^ proxyTypeProxy}
	p, ok := kept.conn(cur.Name)
	if !ok || kept.mine(p.Server, addr) || loopbackProxy(p.Server) {
		return out
	}
	out.Server, out.Bypass = p.Server, p.Bypass
	if p.Flags&proxyTypeProxy != 0 && p.Server != "" {
		out.Flags |= proxyTypeProxy
	}
	return out
}

// loopbackProxy reports whether a proxy setting of Windows ("host:port", or
// one per protocol: "http=host:port;socks=host:port") names this computer
// and nothing else. A setting with one server elsewhere is somebody's real
// proxy (a company's, with one protocol through a local tool) and not a
// leftover.
func loopbackProxy(server string) bool {
	parts := strings.FieldsFunc(server, func(r rune) bool { return r == ';' || r == ' ' })
	for _, part := range parts {
		if i := strings.Index(part, "="); i >= 0 {
			part = part[i+1:]
		}
		if i := strings.Index(part, "://"); i >= 0 {
			part = part[i+3:]
		}
		host := part
		if h, _, err := net.SplitHostPort(part); err == nil {
			host = h
		}
		host = strings.ToLower(strings.Trim(host, "[]"))
		if host == "localhost" || strings.HasSuffix(host, ".localhost") {
			continue
		}
		if ip, err := netip.ParseAddr(host); err == nil && (ip.IsLoopback() || ip.IsUnspecified()) {
			continue
		}
		return false
	}
	return len(parts) > 0
}
