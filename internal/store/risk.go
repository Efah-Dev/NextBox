package store

import (
	"net/netip"
	"strings"
)

// What a node's own parameters say about how safe the way to its server is
// (Profile.Risk). Nothing is tested and nothing is looked up: the apps mark
// such a node in their lists and say why; it can be used all the same.
const (
	// RiskPlain: nothing between the device and the server is encrypted
	// (an HTTP or SOCKS proxy without TLS, VLESS or Trojan without TLS or
	// Reality, Shadowsocks or VMess with the cipher switched off).
	RiskPlain = "plain"
	// RiskInsecure: TLS is on but the server's certificate is not checked
	// (allowInsecure, skip-cert-verify): anyone on the way can stand in for it.
	RiskInsecure = "insecure"
	// RiskWeak: a Shadowsocks stream cipher from before AEAD, which can be
	// told apart and tampered with.
	RiskWeak = "weak"
)

// The Shadowsocks methods that are still sound: AEAD and the 2022 edition.
var soundCiphers = map[string]bool{
	"aes-128-gcm": true, "aes-192-gcm": true, "aes-256-gcm": true,
	"chacha20-ietf-poly1305": true, "xchacha20-ietf-poly1305": true,
	"chacha20-poly1305": true, "xchacha20-poly1305": true,
}

// OneSession says whether a node's server takes one session a login, so that
// a second core connecting with the same node throws the first one off: an
// OpenVPN client (seen with two cores: they took turns every second). Such a
// node is not tested by a core of its own while another core is running.
func OneSession(p Profile) bool { return p.Type == "openvpn-client" }

// WithoutOneSession leaves those nodes out.
func WithoutOneSession(nodes []Profile) []Profile {
	out := make([]Profile, 0, len(nodes))
	for _, n := range nodes {
		if !OneSession(n) {
			out = append(out, n)
		}
	}
	return out
}

// onThisDevice says whether a node's server is this device itself (a local
// proxy, another program's port): nothing of the way to it leaves the device.
func onThisDevice(server string) bool {
	server = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(server), "["), "]")
	if strings.EqualFold(server, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(server)
	return err == nil && ip.Unmap().IsLoopback()
}

// Risks lists what is risky about p (the Risk* values, the worst first), nil
// when nothing is. Chain proxies and a subscription's information entries
// have none of their own: the members of a chain each carry theirs. Neither
// has a node whose server is this device itself (3.0.6).
func (p Profile) Risks() []string {
	if p.IsChain() || len(p.Outbound) == 0 || p.IsInfo() {
		return nil
	}
	o := p.Outbound
	if server, _ := o["server"].(string); onThisDevice(server) {
		return nil
	}
	typ, _ := o["type"].(string)
	if typ == "" {
		typ = p.Type
	}
	tls, _ := o["tls"].(map[string]any)
	hasTLS, _ := tls["enabled"].(bool)
	var out []string
	plain := false
	switch typ {
	case "http", "socks":
		plain = !hasTLS
	case "vless":
		// (the encryption of VLESS itself, where the core has it, is a cipher of its own)
		enc, _ := o["encryption"].(string)
		plain = !hasTLS && (enc == "" || enc == "none")
	case "trojan":
		plain = !hasTLS
	case "vmess":
		sec, _ := o["security"].(string)
		plain = !hasTLS && (sec == "none" || sec == "zero")
	case "shadowsocks":
		method, _ := o["method"].(string)
		method = strings.ToLower(method)
		switch {
		case method == "none" || method == "plain":
			plain = true
		case method != "" && !soundCiphers[method] && !strings.HasPrefix(method, "2022-"):
			out = append(out, RiskWeak)
		}
	}
	if plain {
		return append([]string{RiskPlain}, out...)
	}
	if hasTLS {
		if insecure, _ := tls["insecure"].(bool); insecure {
			out = append([]string{RiskInsecure}, out...)
		}
	}
	return out
}
