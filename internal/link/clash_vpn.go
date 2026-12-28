package link

// OpenVPN and WireGuard nodes as Clash (mihomo) configs write them (3.1).
//
// An OpenVPN proxy holds what a .ovpn profile holds, under other names and
// with the certificates in the YAML: it is written out as such a profile and
// read by ParseOVPN, so both ways into the program check and convert the
// same way. A WireGuard proxy becomes the core's WireGuard endpoint, as a
// WARP node is one. AmneziaWG, WireGuard with its packets disguised, is not
// in the core: such a node is refused by that name.

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"nextbox/internal/i18n"
)

// clashOpenVPN makes the node of a Clash proxy of type openvpn.
func clashOpenVPN(p cmap) (*Node, error) {
	server, port := p.s("server"), p.i("port")
	if server == "" || port <= 0 {
		return nil, errors.New(i18n.T("缺少服务器信息"))
	}
	var b strings.Builder
	line := func(name string, args ...string) {
		b.WriteString(name)
		for _, a := range args {
			b.WriteString(" " + a)
		}
		b.WriteString("\n")
	}
	line("client")
	line("dev", "tun")
	proto := strings.ToLower(p.s("proto"))
	if proto == "" {
		proto = "udp"
	}
	line("proto", proto)
	line("remote", server, strconv.Itoa(port))
	for _, o := range []struct{ key, name string }{
		{"cipher", "cipher"}, {"data-ciphers-fallback", "data-ciphers-fallback"}, {"auth", "auth"},
		{"key-direction", "key-direction"}, {"ping", "ping"}, {"ping-restart", "ping-restart"},
		{"tran-window", "tran-window"}, {"handshake-timeout", "hand-window"}, {"mtu", "tun-mtu"},
		{"peer-fingerprint", "peer-fingerprint"}, {"tls-version-min", "tls-version-min"},
	} {
		if v := p.s(o.key); v != "" {
			line(o.name, v)
		}
	}
	// the ciphers offered: a list, or one string with colons as OpenVPN writes it
	if list := p.list("data-ciphers"); len(list) > 0 {
		line("data-ciphers", strings.Join(list, ":"))
	} else if v := p.s("data-ciphers"); v != "" {
		line("data-ciphers", v)
	}
	switch v := p["comp-lzo"].(type) {
	case bool:
		if v {
			line("comp-lzo", "yes")
		}
	case string:
		if v = strings.TrimSpace(v); v != "" {
			line("comp-lzo", v)
		}
	}
	for _, name := range []string{"ca", "cert", "key", "tls-auth", "tls-crypt", "tls-crypt-v2"} {
		if v := strings.TrimSpace(p.s(name)); v != "" {
			b.WriteString("<" + name + ">\n" + v + "\n</" + name + ">\n")
		}
	}
	user, pass := p.s("username"), p.s("password")
	if user != "" || pass != "" {
		b.WriteString("<auth-user-pass>\n" + user + "\n" + pass + "\n</auth-user-pass>\n")
	}
	o, err := ParseOVPN(b.String())
	if err != nil {
		return nil, err
	}
	if len(o.Files) > 0 {
		return nil, fmt.Errorf(i18n.T("OpenVPN 配置引用了外部文件（%s），请把它们的内容写进配置文件再导入"), strings.Join(o.Files, "、"))
	}
	return o.Node, nil
}

// amneziaOptions are the options of AmneziaWG that change the packets:
// junk packets (jc, jmin, jmax), padding of the handshake messages (s1–s4),
// its own message types (h1–h4), and the packets sent before a handshake
// (i1–i5, j1–j3, itime).
var amneziaOptions = []string{"jc", "jmin", "jmax", "s1", "s2", "s3", "s4", "h1", "h2", "h3", "h4", "i1", "i2", "i3", "i4", "i5", "j1", "j2", "j3", "itime"}

// isAmnezia reports whether a Clash WireGuard proxy asks for AmneziaWG: an
// amnezia-wg-option that changes anything. One that only repeats what plain
// WireGuard does (nothing added, the message types 1 to 4) is plain WireGuard.
func isAmnezia(p cmap) bool {
	o := p.m("amnezia-wg-option")
	plain := map[string]string{"h1": "1", "h2": "2", "h3": "3", "h4": "4"}
	for _, k := range amneziaOptions {
		v := strings.TrimSpace(o.s(k))
		if v == "" || v == "0" || v == plain[k] {
			continue
		}
		return true
	}
	return false
}

// clashWireGuard makes the node of a Clash proxy of type wireguard: one
// server in the proxy itself, or several under peers.
func clashWireGuard(p cmap) (*Node, error) {
	if isAmnezia(p) {
		return nil, errors.New(i18n.T("内核不支持 AmneziaWG"))
	}
	key := p.s("private-key")
	if key == "" {
		return nil, errors.New(i18n.T("WireGuard 节点缺少私钥"))
	}
	var addrs []any
	if ip := p.s("ip"); ip != "" {
		addrs = append(addrs, withPrefix(ip, "/32"))
	}
	if ip := p.s("ipv6"); ip != "" {
		addrs = append(addrs, withPrefix(ip, "/128"))
	}
	if len(addrs) == 0 {
		return nil, errors.New(i18n.T("WireGuard 节点缺少本机地址"))
	}
	peer := func(m cmap, alone bool) (map[string]any, error) {
		server, port, pub := m.s("server"), m.i("port"), m.s("public-key")
		if server == "" || port <= 0 {
			return nil, errors.New(i18n.T("缺少服务器信息"))
		}
		if pub == "" {
			return nil, errors.New(i18n.T("WireGuard 节点缺少服务器公钥"))
		}
		out := map[string]any{"address": server, "port": port, "public_key": pub}
		if v := m.s("pre-shared-key"); v != "" {
			out["pre_shared_key"] = v
		}
		ips := m.list("allowed-ips")
		if len(ips) == 0 && alone {
			ips = []string{"0.0.0.0/0", "::/0"}
		}
		if len(ips) > 0 {
			list := make([]any, len(ips))
			for i, v := range ips {
				list[i] = v
			}
			out["allowed_ips"] = list
		}
		if r := wgReserved(m["reserved"]); r != nil {
			out["reserved"] = r
		}
		if v := m.i("persistent-keepalive"); v > 0 {
			out["persistent_keepalive_interval"] = v
		}
		return out, nil
	}
	var peers []any
	if list, _ := p["peers"].([]any); len(list) > 0 {
		for _, raw := range list {
			m, _ := raw.(map[string]any)
			one, err := peer(cmap(m), len(list) == 1)
			if err != nil {
				return nil, err
			}
			// what the proxy says for all of them
			if _, ok := one["reserved"]; !ok {
				if r := wgReserved(p["reserved"]); r != nil {
					one["reserved"] = r
				}
			}
			if _, ok := one["persistent_keepalive_interval"]; !ok {
				if v := p.i("persistent-keepalive"); v > 0 {
					one["persistent_keepalive_interval"] = v
				}
			}
			peers = append(peers, one)
		}
	} else {
		one, err := peer(p, true)
		if err != nil {
			return nil, err
		}
		peers = append(peers, one)
	}
	ob := map[string]any{"type": "wireguard", "address": addrs, "private_key": key, "peers": peers}
	if mtu := p.i("mtu"); mtu > 0 {
		ob["mtu"] = mtu
	}
	return &Node{Outbound: ob}, nil
}

// withPrefix gives an address its prefix length when it has none.
func withPrefix(ip, prefix string) string {
	if strings.Contains(ip, "/") {
		return ip
	}
	return ip + prefix
}

// wgReserved reads the three reserved bytes of a WireGuard peer: a list of
// numbers, or their Base64 form ("U4An"). nil when there are none.
func wgReserved(v any) []any {
	switch x := v.(type) {
	case []any:
		if len(x) != 3 {
			return nil
		}
		out := make([]any, 3)
		for i, n := range x {
			b, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(n)))
			if err != nil || b < 0 || b > 255 {
				return nil
			}
			out[i] = b
		}
		return out
	case string:
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(x))
		if err != nil || len(b) != 3 {
			return nil
		}
		return []any{int(b[0]), int(b[1]), int(b[2])}
	}
	return nil
}
