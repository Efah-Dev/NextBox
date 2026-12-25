package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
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

// WARP over MASQUE (NextBox-core's "cloudflare" option), as the registration
// makes the nodes: over HTTP/3 and over HTTP/2.
func TestWARPMASQUEEndpoint(t *testing.T) {
	bin := singBox(t)
	device, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	endpoint, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	private, _ := x509.MarshalECPrivateKey(device)
	public, _ := x509.MarshalPKIXPublicKey(&endpoint.PublicKey)
	node := func(id int64, server string, version int) store.Profile {
		ob := map[string]any{
			"type": "masque-client", "server": server, "server_port": 443,
			"cloudflare": map[string]any{"private_key": base64.StdEncoding.EncodeToString(private), "public_key": base64.StdEncoding.EncodeToString(public)},
			"address":    []any{"172.16.0.2/32", "2606:4700:110:8a36::1/128"}, "mtu": 1280,
		}
		if version != 0 {
			ob["version"] = version
		}
		return store.Profile{ID: id, Name: "WARP MASQUE", Type: "masque-client", Outbound: ob}
	}
	h3, h2 := node(61, "162.159.198.1", 0), node(62, "162.159.198.2", 2)
	ps := sampleProfiles(t)
	s := store.DefaultSettings()
	s.RouteMode = "global"
	for _, chosen := range []store.Profile{h3, h2} {
		cfg, err := Build(Input{Settings: s, Node: &chosen, Nodes: []store.Profile{ps[0], h3, h2}, ClashAPI: "127.0.0.1:9090", Secret: "x"})
		if err != nil {
			t.Fatal(err)
		}
		eps, _ := cfg["endpoints"].([]any)
		if len(eps) == 0 {
			t.Fatalf("endpoints: %v", cfg["endpoints"])
		}
		for _, ep := range eps {
			if m, _ := ep.(map[string]any); m["type"] == "masque-client" && m["cloudflare"] == nil {
				t.Errorf("the endpoint lost its keys: %v", m)
			}
		}
		check(t, bin, cfg)
	}
	test, err := BuildTest(s, []store.Profile{h3, h2, ps[0]}, nil, nil, "127.0.0.1:9090", "x", 19096)
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, test)
	// in the latency test a tunnel's names are asked through the tunnel itself, the other
	// nodes' are not asked here at all
	dns := test["dns"].(map[string]any)
	rules, _ := dns["rules"].([]any)
	if len(rules) != 2 || dns["final"] != TagDNSDirect {
		t.Fatalf("DNS rules of the test: %v, final %v", rules, dns["final"])
	}
	for i, node := range []store.Profile{h3, h2} {
		rule := rules[i].(map[string]any)
		if users, _ := rule["auth_user"].([]string); len(users) != 1 || users[0] != TestUser(node.ID) || rule["server"] != "dns-"+TestTag(node.ID) {
			t.Errorf("rule %d: %v", i, rule)
		}
		found := false
		for _, server := range dns["servers"].([]any) {
			if m := server.(map[string]any); m["tag"] == "dns-"+TestTag(node.ID) {
				found = m["detour"] == TestTag(node.ID)
			}
		}
		if !found {
			t.Errorf("no DNS server through %s", TestTag(node.ID))
		}
	}
	plain, err := BuildTest(s, []store.Profile{ps[0]}, nil, nil, "127.0.0.1:9090", "x", 19096)
	if err != nil {
		t.Fatal(err)
	}
	if plain["dns"].(map[string]any)["rules"] != nil {
		t.Error("DNS rules in a test without tunnels")
	}
}

// sing-box 1.15 deprecates allowed_ips of a WireGuard peer: a node with one
// peer is written without it (the first peer takes everything), one with
// several keeps it, and the node as kept is left alone.
func TestWireGuardAllowedIPs(t *testing.T) {
	peer := func(key string) map[string]any {
		return map[string]any{"address": "198.51.100.1", "port": 51820, "public_key": key, "allowed_ips": []any{"0.0.0.0/0", "::/0"}}
	}
	one := map[string]any{"type": "wireguard", "tag": "a", "peers": []any{peer("x")}}
	two := map[string]any{"type": "wireguard", "tag": "b", "peers": []any{peer("x"), peer("y")}}
	cfg := map[string]any{"outbounds": []any{one, two, map[string]any{"type": "direct", "tag": "direct"}}}
	withEndpoints(cfg)
	eps, _ := cfg["endpoints"].([]any)
	if len(eps) != 2 {
		t.Fatalf("endpoints: %v", cfg["endpoints"])
	}
	got := func(i, p int) bool {
		_, has := eps[i].(map[string]any)["peers"].([]any)[p].(map[string]any)["allowed_ips"]
		return has
	}
	if got(0, 0) {
		t.Error("one peer: allowed_ips is still written")
	}
	if !got(1, 0) || !got(1, 1) {
		t.Error("two peers: allowed_ips went")
	}
	if _, has := one["peers"].([]any)[0].(map[string]any)["allowed_ips"]; !has {
		t.Error("the node itself lost its allowed_ips")
	}
}
