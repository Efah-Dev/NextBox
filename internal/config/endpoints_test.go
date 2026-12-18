package config

import (
	"testing"

	"nextbox/internal/store"
)

// A WireGuard node (a WARP one) goes into "endpoints"; the core accepts it
// as the selected node, behind a selector and in the test config.
func TestWireGuardEndpoint(t *testing.T) {
	bin := singBox(t)
	wg := store.Profile{ID: 50, Name: "WARP", Type: "wireguard", Outbound: map[string]any{
		"type":        "wireguard",
		"address":     []any{"172.16.0.2/32", "2606:4700:110:8a36:df92:102a:9602:fa18/128"},
		"private_key": "eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=",
		"mtu":         1280,
		"peers": []any{map[string]any{
			"address": "engage.cloudflareclient.com", "port": 2408,
			"public_key":  "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
			"allowed_ips": []any{"0.0.0.0/0", "::/0"},
			"reserved":    []any{0, 0, 0},
		}},
	}}
	ps := sampleProfiles(t)
	s := store.DefaultSettings()
	s.RouteMode = "global"
	cfg, err := Build(Input{Settings: s, Node: &wg, Nodes: ps[:2], ClashAPI: "127.0.0.1:9090", Secret: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if eps, _ := cfg["endpoints"].([]any); len(eps) != 1 {
		t.Fatalf("endpoints: %v", cfg["endpoints"])
	}
	check(t, bin, cfg)
	test, err := BuildTest(s, []store.Profile{wg, ps[0]}, nil, nil, "127.0.0.1:9090", "x", 19095)
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, test)
}

// A MASQUE client (sing-box 1.15) is an endpoint as well: alone, beside a
// WireGuard one, and in the test config.
func TestMASQUEEndpoint(t *testing.T) {
	bin := singBox(t)
	masque := store.Profile{ID: 51, Name: "MASQUE", Type: "masque-client", Outbound: map[string]any{
		"type": "masque-client", "server": "masque.example.com", "server_port": 443,
		"username": "u", "password": "p",
		"tls":     map[string]any{"enabled": true, "server_name": "masque.example.com"},
		"address": []any{"172.16.0.2/32"},
	}}
	wg := store.Profile{ID: 50, Name: "WARP", Type: "wireguard", Outbound: map[string]any{
		"type": "wireguard", "address": []any{"172.16.0.3/32"}, "private_key": "eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=", "mtu": 1280,
		"peers": []any{map[string]any{
			"address": "engage.cloudflareclient.com", "port": 2408, "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
			"allowed_ips": []any{"0.0.0.0/0", "::/0"},
		}},
	}}
	ps := sampleProfiles(t)
	s := store.DefaultSettings()
	s.RouteMode = "global"
	cfg, err := Build(Input{Settings: s, Node: &masque, Nodes: []store.Profile{ps[0], wg}, ClashAPI: "127.0.0.1:9090", Secret: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if eps, _ := cfg["endpoints"].([]any); len(eps) != 2 {
		t.Fatalf("endpoints: %v", cfg["endpoints"])
	}
	check(t, bin, cfg)
	test, err := BuildTest(s, []store.Profile{masque, ps[0]}, nil, nil, "127.0.0.1:9090", "x", 19096)
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, test)
}
