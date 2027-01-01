package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"nextbox/internal/link"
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

// An AmneziaWG node (3.1.1) is a WireGuard endpoint with `amnezia`: the core
// takes what the importer makes of a configuration file, as the selected
// node and in the test config. Settings the core would refuse, should they
// ever be in the store, do not reach it: the core still starts.
func TestAmneziaWGEndpoint(t *testing.T) {
	bin := singBox(t)
	n, err := link.ParseWGConf("[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.8.1.2/32\nMTU = 1376\n" +
		"Jc = 4\nJmin = 10\nJmax = 50\nS1 = 39\nS2 = 96\nS3 = 12\nS4 = 7\nH1 = 1322135693\nH2 = 1791025011-1791025999\nH3 = 373265610\nH4 = 2146943811\n" +
		"I1 = <b 0x0d0a><r 10><t>\nI2 = <rc 8><rd 4><c>\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = awg.example.com:51820\nPersistentKeepalive = 25\n")
	if err != nil {
		t.Fatal(err)
	}
	awg := store.Profile{ID: 60, Name: n.Name, Type: n.Type(), Outbound: n.Outbound}
	ps := sampleProfiles(t)
	s := store.DefaultSettings()
	s.RouteMode = "global"
	cfg, err := Build(Input{Settings: s, Node: &awg, Nodes: ps[:2], ClashAPI: "127.0.0.1:9090", Secret: "x"})
	if err != nil {
		t.Fatal(err)
	}
	eps, _ := cfg["endpoints"].([]any)
	if len(eps) != 1 || eps[0].(map[string]any)["amnezia"] == nil {
		t.Fatalf("endpoints: %v", cfg["endpoints"])
	}
	check(t, bin, cfg)
	test, err := BuildTest(s, []store.Profile{awg, ps[0]}, nil, nil, "127.0.0.1:9090", "x", 19095)
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, test)

	// what the core does not take together with `amnezia`, and settings it refuses
	spoiled := awg
	spoiled.Outbound = maps.Clone(awg.Outbound)
	spoiled.Outbound["listen_port"] = 51820
	peer := maps.Clone(awg.Outbound["peers"].([]any)[0].(map[string]any))
	peer["reserved"] = []any{1, 2, 3}
	spoiled.Outbound["peers"] = []any{peer}
	cfg, err = Build(Input{Settings: s, Node: &spoiled, Nodes: ps[:2], ClashAPI: "127.0.0.1:9090", Secret: "x"})
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, cfg)
	spoiled.Outbound["amnezia"] = map[string]any{"h1": "5-10", "h2": "10-20", "i1": "<x>"}
	cfg, err = Build(Input{Settings: s, Node: &spoiled, Nodes: ps[:2], ClashAPI: "127.0.0.1:9090", Secret: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if eps, _ := cfg["endpoints"].([]any); len(eps) != 1 || eps[0].(map[string]any)["amnezia"] != nil {
		t.Fatalf("refused settings reach the core: %v", cfg["endpoints"])
	}
	check(t, bin, cfg)
}

// What the importer lets through, the core takes: every shape of AmneziaWG
// settings is put through the app's check, and whatever passes it is built
// into a configuration and given to the core. (An endpoint the core refuses
// keeps the whole core from starting.)
func TestAmneziaWGCheckedLikeTheCore(t *testing.T) {
	bin := singBox(t)
	ps := sampleProfiles(t)
	s := store.DefaultSettings()
	s.RouteMode = "global"
	numbers := []any{0, 1, 4, 128, 129, 1280, 1281, -1, "7", "x"}
	headers := []any{"", "0", "1", "2", "5", "5-10", "10-20", "4294967295", "4294967296", "9-5", " 100 - 200 ", 77, "abc"}
	packets := []any{"", "<r 0>", "<b 0xabcd>", "<b 0xabc>", "<r 1280>", "<r 1281>", "<r 640><rc 640>", "<r 640><rd 641>", "<t><c>", "<d><ds><dz 4>",
		"x <r 3> y", "<r 1 2>", "<x>", "<r", "<wt 5>", "<r 1><r 9223372036854775807>", "<rc 0><dz 0>", "<b>", "<r -1>"}
	var cases []map[string]any
	for _, jc := range numbers {
		for _, jmin := range []any{0, 5, 2000} {
			cases = append(cases, map[string]any{"jc": jc, "jmin": jmin, "jmax": 9}, map[string]any{"jc": jc, "jmin": jmin, "jmax": 0})
		}
	}
	for _, v := range numbers {
		cases = append(cases, map[string]any{"jmax": v, "jc": 2}, map[string]any{"s1": v}, map[string]any{"s4": v, "s2": 1024}, map[string]any{"s3": 1025})
	}
	for _, a := range headers {
		for _, b := range headers {
			cases = append(cases, map[string]any{"h1": a, "h2": b}, map[string]any{"h3": a, "h4": b, "s1": 3})
		}
	}
	for i, v := range packets {
		cases = append(cases, map[string]any{"i1": v}, map[string]any{"i" + string(rune('1'+i%5)): v, "jc": 1, "jmax": 1, "h1": "9"})
	}
	// AmneziaWG 3: the header key (with the padding it needs, and without), random trailers, padding inside the packets, a relay's path
	keys := []any{"", "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo", "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=", "6e65ce0be175171110c17d77288a87e7fd5252dcc7d09b95a39d61db03df832a",
		"0000000000000000000000000000000000000000000000000000000000000000", "short", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", 7}
	for _, key := range keys {
		for _, pad := range []any{0, 11, 12, 40} {
			cases = append(cases, map[string]any{"header_protection_key": key, "s1": pad, "s2": pad, "s3": pad, "s4": pad},
				map[string]any{"HeaderProtectionKey": key, "s1": 16, "s2": 16, "s3": pad, "s4": 16, "random_trailers": true})
		}
		for _, path := range []any{"", "0a0b", "0a0", "zz", strings.Repeat("ab", 64), strings.Repeat("ab", 65)} {
			cases = append(cases, map[string]any{"relay_key": key, "relay_path": path})
		}
	}
	for _, v := range []any{"", 0, "0", 40, "0-120", "120-0", "65535", "65536", "1 - 9", "x", true} {
		cases = append(cases, map[string]any{"content_padding_addition": v}, map[string]any{"ContentPaddingAddition": v, "jc": 2, "jmax": 9}, map[string]any{"random_trailers": v})
	}
	passed := 0
	for _, amnezia := range cases {
		node := map[string]any{
			"type": "wireguard", "address": []any{"10.8.1.2/32"}, "private_key": "eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=",
			"peers":   []any{map[string]any{"address": "awg.example.com", "port": 51820, "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=", "reserved": []any{1, 2, 3}}},
			"amnezia": amnezia,
		}
		said := mustString(amnezia)
		if link.CheckWireGuard(node) != nil {
			continue
		}
		passed++
		p := store.Profile{ID: 70, Name: "awg", Type: "wireguard", Outbound: node}
		cfg, err := Build(Input{Settings: s, Node: &p, Nodes: ps[:1], ClashAPI: "127.0.0.1:9090", Secret: "x"})
		if err != nil {
			t.Fatalf("%s: %v", said, err)
		}
		b, _ := json.Marshal(cfg)
		path := filepath.Join(t.TempDir(), "config.json")
		os.WriteFile(path, b, 0o644)
		if out, err := exec.Command(bin, "check", "-c", path).CombinedOutput(); err != nil {
			t.Errorf("the app takes %s (as %s) and the core does not: %s", said, mustString(node["amnezia"]), strings.TrimSpace(string(out)))
		}
	}
	if passed < len(cases)/4 || passed == len(cases) {
		t.Fatalf("%d of %d shapes pass the app's check: the table checks nothing", passed, len(cases))
	}
	t.Logf("%d of %d shapes pass the app's check, and the core takes each of them", passed, len(cases))
}

func mustString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
