package store

import (
	"slices"
	"testing"
)

func TestRisks(t *testing.T) {
	tls := func(extra map[string]any) map[string]any {
		m := map[string]any{"enabled": true, "server_name": "a.example"}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	cases := []struct {
		name string
		p    Profile
		want []string
	}{
		{"http without TLS", Profile{Type: "http", Outbound: map[string]any{"type": "http"}}, []string{RiskPlain}},
		{"http with TLS", Profile{Type: "http", Outbound: map[string]any{"type": "http", "tls": tls(nil)}}, nil},
		{"http, TLS unchecked", Profile{Type: "http", Outbound: map[string]any{"type": "http", "tls": tls(map[string]any{"insecure": true})}}, []string{RiskInsecure}},
		{"socks", Profile{Type: "socks", Outbound: map[string]any{"type": "socks"}}, []string{RiskPlain}},
		{"vless reality", Profile{Type: "vless", Outbound: map[string]any{"type": "vless", "tls": tls(map[string]any{"reality": map[string]any{"enabled": true}})}}, nil},
		{"vless without TLS", Profile{Type: "vless", Outbound: map[string]any{"type": "vless"}}, []string{RiskPlain}},
		{"trojan without TLS", Profile{Type: "trojan", Outbound: map[string]any{"type": "trojan"}}, []string{RiskPlain}},
		{"vmess without TLS", Profile{Type: "vmess", Outbound: map[string]any{"type": "vmess", "security": "auto"}}, nil},
		{"vmess, no cipher", Profile{Type: "vmess", Outbound: map[string]any{"type": "vmess", "security": "none"}}, []string{RiskPlain}},
		{"hysteria2 unchecked", Profile{Type: "hysteria2", Outbound: map[string]any{"type": "hysteria2", "tls": tls(map[string]any{"insecure": true})}}, []string{RiskInsecure}},
		{"shadowsocks aead", Profile{Type: "shadowsocks", Outbound: map[string]any{"type": "shadowsocks", "method": "aes-256-gcm"}}, nil},
		{"shadowsocks 2022", Profile{Type: "shadowsocks", Outbound: map[string]any{"type": "shadowsocks", "method": "2022-blake3-aes-128-gcm"}}, nil},
		{"shadowsocks old", Profile{Type: "shadowsocks", Outbound: map[string]any{"type": "shadowsocks", "method": "aes-256-cfb"}}, []string{RiskWeak}},
		{"shadowsocks none", Profile{Type: "shadowsocks", Outbound: map[string]any{"type": "shadowsocks", "method": "none"}}, []string{RiskPlain}},
		{"socks on this device", Profile{Type: "socks", Outbound: map[string]any{"type": "socks", "server": "127.0.0.1"}}, nil},
		{"http on localhost", Profile{Type: "http", Outbound: map[string]any{"type": "http", "server": "LocalHost"}}, nil},
		{"socks on ::1", Profile{Type: "socks", Outbound: map[string]any{"type": "socks", "server": "[::1]"}}, nil},
		{"old cipher on this device", Profile{Type: "shadowsocks", Outbound: map[string]any{"type": "shadowsocks", "server": "127.0.0.2", "method": "aes-256-cfb"}}, nil},
		{"socks in the local network", Profile{Type: "socks", Outbound: map[string]any{"type": "socks", "server": "192.168.1.1"}}, []string{RiskPlain}},
		{"socks by name", Profile{Type: "socks", Outbound: map[string]any{"type": "socks", "server": "localhost.example.com"}}, []string{RiskPlain}},
		{"info entry", Profile{Name: "剩余流量：1 GB", Type: "http", Outbound: map[string]any{"type": "http"}}, nil},
		{"chain", Profile{Type: TypeChain, Chain: []int64{1, 2}}, nil},
	}
	for _, c := range cases {
		if got := c.p.Risks(); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// A group that chooses by itself can leave the marked nodes out; one the
// user picks from never does.
func TestPolicySkips(t *testing.T) {
	plain := Profile{Type: "socks", Outbound: map[string]any{"type": "socks", "server": "198.51.100.1"}}
	sound := Profile{Type: "shadowsocks", Outbound: map[string]any{"type": "shadowsocks", "server": "198.51.100.1", "method": "aes-256-gcm"}}
	for _, c := range []struct {
		mode  string
		skip  bool
		n     Profile
		wants bool
	}{
		{PolicyAuto, true, plain, true},
		{PolicySpeed, true, plain, true},
		{PolicyFallback, true, plain, true},
		{PolicySelect, true, plain, false},
		{PolicyAuto, false, plain, false},
		{PolicyAuto, true, sound, false},
	} {
		if got := (Policy{Mode: c.mode, SkipRisky: c.skip}).Skips(c.n); got != c.wants {
			t.Errorf("%s, skip %v, %s: %v, want %v", c.mode, c.skip, c.n.Type, got, c.wants)
		}
	}
}
