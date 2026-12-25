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
		{"info entry", Profile{Name: "剩余流量：1 GB", Type: "http", Outbound: map[string]any{"type": "http"}}, nil},
		{"chain", Profile{Type: TypeChain, Chain: []int64{1, 2}}, nil},
	}
	for _, c := range cases {
		if got := c.p.Risks(); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
