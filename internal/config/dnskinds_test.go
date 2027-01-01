package config

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"nextbox/internal/store"
)

// Every kind of DNS address the settings take, in every place they can be
// written, makes a configuration the core accepts. ("h3://" did not, up to
// 3.1.0: its type was written "http3", which the core refuses, so that
// nothing connected at all.)
func TestDNSKindsWithTheCore(t *testing.T) {
	bin := singBox(t)
	ps := sampleProfiles(t)
	for _, addr := range []string{
		"223.5.5.5", "udp://223.5.5.5:53", "tcp://8.8.8.8", "tls://dns.google", "tls://1.1.1.1:853",
		"quic://dns.adguard-dns.com", "https://dns.alidns.com/dns-query", "https://1.1.1.1/dns-query",
		"h3://dns.alidns.com/dns-query", "h3://223.5.5.5/dns-query", "h3://dns.google:443/other", "local",
	} {
		s := store.DefaultSettings()
		s.DirectDNS, s.RemoteDNS, s.RemoteDNSBackup = addr, addr, addr
		if addr == "local" {
			s.RemoteDNS, s.RemoteDNSBackup = "https://1.1.1.1/dns-query", ""
		}
		s.DNSOverrides = []store.DNSOverride{{Domains: []string{"example.com"}, Server: addr}, {Domains: []string{"example.org"}, Server: addr, ViaProxy: true}}
		cfg, err := Build(Input{Settings: s, Node: &ps[0], Nodes: ps, ClashAPI: "127.0.0.1:9090", Secret: "x"})
		if err != nil {
			t.Errorf("%s: %v", addr, err)
			continue
		}
		b, _ := json.Marshal(cfg)
		if strings.HasPrefix(addr, "h3://") && !strings.Contains(string(b), `"type":"h3"`) {
			t.Errorf("%s: no DNS server of type h3 in the configuration", addr)
		}
		path := filepath.Join(t.TempDir(), "config.json")
		os.WriteFile(path, b, 0o644)
		if out, err := exec.Command(bin, "check", "-c", path).CombinedOutput(); err != nil {
			t.Errorf("the core refuses the configuration with the DNS address %s: %s", addr, strings.TrimSpace(string(out)))
		}
	}
}

// TUIC and Hysteria nodes give their connection up after QUICIdle without a
// packet (the core's own 30 seconds held everything that long when the path
// died); a node that says its own time keeps it, and the core takes both.
func TestQUICIdle(t *testing.T) {
	bin := singBox(t)
	ps := sampleProfiles(t)
	tls := map[string]any{"enabled": true, "server_name": "example.com"}
	nodes := []map[string]any{
		{"type": "tuic", "server": "example.com", "server_port": 443, "uuid": "6ba7b810-9dad-41d1-80b4-00c04fd430c8", "password": "p", "tls": tls},
		{"type": "hysteria2", "server": "example.com", "server_port": 443, "password": "p", "tls": tls},
		{"type": "hysteria", "server": "example.com", "server_port": 443, "auth_str": "p", "up_mbps": 10, "down_mbps": 50, "tls": tls},
		{"type": "tuic", "server": "example.com", "server_port": 443, "uuid": "6ba7b810-9dad-41d1-80b4-00c04fd430c8", "password": "p", "tls": tls, "idle_timeout": "40s"},
		{"type": "vless", "server": "example.com", "server_port": 443, "uuid": "6ba7b810-9dad-41d1-80b4-00c04fd430c8", "tls": tls},
	}
	want := []any{QUICIdle, nil, QUICIdle, "40s", nil} // (Hysteria2 keeps the 30 seconds of the Chrome it imitates)
	for i, ob := range nodes {
		p := store.Profile{ID: int64(80 + i), Name: "q", Type: ob["type"].(string), Outbound: ob}
		s := store.DefaultSettings()
		s.RouteMode = "global"
		cfg, err := Build(Input{Settings: s, Node: &p, Nodes: ps[:1], ClashAPI: "127.0.0.1:9090", Secret: "x"})
		if err != nil {
			t.Fatalf("%v: %v", ob["type"], err)
		}
		var got any
		for _, o := range cfg["outbounds"].([]any) {
			if m := o.(map[string]any); m["type"] == ob["type"] && m["server"] == "example.com" {
				got = m["idle_timeout"]
			}
		}
		if got != want[i] {
			t.Errorf("%v: idle_timeout %v, want %v", ob["type"], got, want[i])
		}
		if _, changed := ob["idle_timeout"]; changed && i != 3 {
			t.Errorf("%v: the stored node was changed", ob["type"])
		}
		b, _ := json.Marshal(cfg)
		path := filepath.Join(t.TempDir(), "config.json")
		os.WriteFile(path, b, 0o644)
		if out, err := exec.Command(bin, "check", "-c", path).CombinedOutput(); err != nil {
			t.Errorf("the core refuses a %v node with idle_timeout: %s", ob["type"], strings.TrimSpace(string(out)))
		}
	}
}
