package config

import (
	"net"
	"strings"

	"nextbox/internal/store"
)

// While the TUN is up, a test core (latency, speed and unlock tests run in a
// sing-box of their own, bound to the adapter behind the TUN) cannot look up
// the nodes' servers the way it does otherwise:
//
//   - The system's resolver ("local", 直连 DNS → 系统 DNS) now answers from the
//     TUN: sing-box asks the DNS server of every adapter that has a gateway,
//     the TUN's first, and that query, sent out of the physical adapter,
//     reaches nobody. Five seconds pass before the next server is tried, and
//     the test of every node named by a domain times out.
//   - Plain DNS (port 53, also what "dhcp" ends in) is blocked on every
//     adapter but the TUN by the running core's strict route, for every
//     program except that core itself. A core started by the service runs
//     from the service's own copy of sing-box.exe, so the test core is "another
//     program" and its queries are dropped.
//
// So the test core's own two servers (the direct DNS and the bootstrap) are
// asked over HTTPS instead, by IP: the same resolver where it is known to
// answer that way, the default one otherwise. DNS over TLS, QUIC and HTTPS
// already pass and stay as they are. Servers a subscription brought (they may
// be private ones that only speak plain DNS) are left alone.
func tunSafeDNS(cfg map[string]any) {
	dns, _ := cfg["dns"].(map[string]any)
	if dns == nil {
		return
	}
	servers, _ := dns["servers"].([]any)
	for i, x := range servers {
		srv, _ := x.(map[string]any)
		if srv == nil || (srv["tag"] != TagDNSDirect && srv["tag"] != TagDNSBootstrap) {
			continue
		}
		switch srv["type"] {
		case "local", "dhcp":
		case "udp", "tcp":
			if port, has := srv["server_port"]; has && port != 53 {
				continue
			}
		default:
			continue
		}
		host, _ := srv["server"].(string)
		servers[i] = map[string]any{"type": "https", "tag": srv["tag"], "server": dohFor(host)}
	}
	dns["servers"] = servers
}

// dohFor is the address at which the resolver at ip answers DNS over HTTPS
// (/dns-query, with a certificate for that address): itself for the public
// resolvers known to, the default direct DNS's otherwise.
func dohFor(ip string) string {
	switch ip {
	case "223.5.5.5", "223.6.6.6", // AliDNS
		"1.1.1.1", "1.0.0.1", // Cloudflare
		"8.8.8.8", "8.8.4.4", // Google
		"9.9.9.9", "149.112.112.112", // Quad9
		"1.12.12.12", "120.53.53.53": // DNSPod
		return ip
	}
	def := strings.TrimSuffix(strings.TrimPrefix(store.DefaultDirectDNS, "https://"), "/dns-query")
	if net.ParseIP(def) != nil {
		return def
	}
	return "223.5.5.5"
}
