package config

import (
	"testing"

	"nextbox/internal/store"
)

// With the TUN on, the test core asks its own two DNS servers over HTTPS by
// IP whatever the direct DNS is set to; without it nothing changes.
func TestTunSafeDNS(t *testing.T) {
	node := store.Profile{ID: 1, Name: "a", Type: "vless", Outbound: map[string]any{"type": "vless", "server": "node.example.com", "server_port": 443, "uuid": "b831381d-6324-4d53-ad4f-8cda48b30811"}}
	server := func(s store.Settings, tag string) map[string]any {
		cfg, err := BuildTest(s, []store.Profile{node}, nil, nil, "127.0.0.1:9090", "x", 19090)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range cfg["dns"].(map[string]any)["servers"].([]any) {
			if srv := x.(map[string]any); srv["tag"] == tag {
				return srv
			}
		}
		return nil
	}
	for _, c := range []struct{ direct, wantType, wantServer string }{
		{"local", "https", "223.5.5.5"},
		{"dhcp", "https", "223.5.5.5"},
		{"223.5.5.5", "https", "223.5.5.5"},
		{"8.8.8.8", "https", "8.8.8.8"},
		{"tcp://114.114.114.114", "https", "223.5.5.5"},
		{"udp://10.0.0.1:5353", "udp", "10.0.0.1"}, // not port 53: passes
		{"tls://223.5.5.5", "tls", "223.5.5.5"},
		{"https://223.5.5.5/dns-query", "https", "223.5.5.5"},
	} {
		s := store.DefaultSettings()
		s.DirectDNS, s.TunEnabled = c.direct, true
		got := server(s, TagDNSDirect)
		if got["type"] != c.wantType || got["server"] != c.wantServer {
			t.Errorf("TUN on, direct DNS %q: %v, want %s %s", c.direct, got, c.wantType, c.wantServer)
		}
		s.TunEnabled = false
		if c.direct == "local" && server(s, TagDNSDirect)["type"] != "local" {
			t.Errorf("TUN off: the system resolver must stay")
		}
	}
	// a direct DNS named by a domain is found through the bootstrap server: that one too
	s := store.DefaultSettings()
	s.DirectDNS, s.TunEnabled = "https://dns.alidns.com/dns-query", true
	if boot := server(s, TagDNSBootstrap); boot == nil || boot["type"] != "https" {
		t.Errorf("TUN on: bootstrap server %v, want DNS over HTTPS", boot)
	}
}
