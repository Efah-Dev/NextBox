package config

import (
	"net"
	"runtime"

	"nextbox/internal/store"
)

// Network adapters (v2.7, Windows). sing-box's auto_detect_interface binds
// every connection to the default adapter, so the system's routes (static
// routes, which adapter IPv6 prefers) no longer decide. Without TUN nothing
// can loop back into the core, so the routes decide again; with TUN a node
// can be bound to an adapter of its own (store.Profile.Interface).

// bindDefault reports whether the core binds its connections to the
// default adapter. Android keeps it: the platform tracks the network there.
func bindDefault(s store.Settings) bool {
	return s.TunEnabled || runtime.GOOS != "windows"
}

// interfaceExists tells whether this computer has the adapter (tests replace it).
var interfaceExists = func(name string) bool {
	ifc, err := net.InterfaceByName(name)
	return err == nil && ifc.Flags&net.FlagUp != 0
}

// nodeInterface is the adapter node p dials through: its own, or the first
// hop's for a chain proxy. "" = the default.
func nodeInterface(p store.Profile, member func(int64) (store.Profile, bool)) string {
	// the front node of its group dials out for it
	if p.Front != 0 && !p.IsChain() && member != nil {
		if m, ok := member(p.Front); ok && !m.IsChain() {
			return m.Interface
		}
	}
	if p.IsChain() {
		if len(p.Chain) == 0 || member == nil {
			return ""
		}
		m, ok := member(p.Chain[0])
		if !ok {
			return ""
		}
		return m.Interface
	}
	return p.Interface
}

// bindInterface makes the outbounds of a node that dial its server (not
// through another of them) use adapter nic. An adapter this computer does
// not have (unplugged, renamed) is left out: the default adapter is used and
// missing is told the node's name.
func bindInterface(obs []map[string]any, p store.Profile, nic string, missing *[]string) {
	if nic == "" || runtime.GOOS != "windows" {
		return
	}
	if !interfaceExists(nic) {
		if missing != nil {
			*missing = append(*missing, p.Name)
		}
		return
	}
	for _, ob := range obs {
		if _, through := ob["detour"]; through {
			continue
		}
		if _, ok := ob["server"]; ok {
			ob["bind_interface"] = nic
		}
	}
}

// Interface is a network adapter offered for a node.
type Interface struct {
	Name  string   `json:"name"`
	Addrs []string `json:"addrs"` // IPv4 first, then global IPv6
}

// Interfaces lists the adapters that are up, leaving out loopback and
// NextBox's own TUN adapter.
func Interfaces() []Interface {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []Interface
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || ifc.Name == "NextBox" {
			continue
		}
		var v4, v6 []string
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil || ip.IsLinkLocalUnicast() {
				continue
			}
			if ip.To4() != nil {
				v4 = append(v4, ip.String())
			} else if ip.IsGlobalUnicast() {
				v6 = append(v6, ip.String())
			}
		}
		if len(v4)+len(v6) == 0 {
			continue
		}
		out = append(out, Interface{Name: ifc.Name, Addrs: append(v4, v6...)})
	}
	return out
}
