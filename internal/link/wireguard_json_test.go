package link

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A pasted sing-box WireGuard endpoint with a value of the wrong kind (NB-58)
// is refused when it comes in, with the node and the setting named. Up to
// 3.1.1 it was imported and the core then refused the whole configuration;
// `amnezia` given as a text was dropped without a word; and when the refused
// node was the only one the message was "无法识别的订阅内容".
func TestPastedWireGuardChecked(t *testing.T) {
	base := func() map[string]any {
		return map[string]any{
			"type": "wireguard", "tag": "wg", "address": []any{"10.8.1.2/32"}, "private_key": "eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=",
			"peers": []any{map[string]any{"address": "awg.example.com", "port": 51820, "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo="}},
		}
	}
	peer := func(m map[string]any) map[string]any { return m["peers"].([]any)[0].(map[string]any) }
	cases := []struct {
		name   string
		change func(m map[string]any)
		why    string // part of the message; "" when the node is taken
	}{
		{"valid", func(m map[string]any) {}, ""},
		{"address as one text", func(m map[string]any) { m["address"] = "10.8.1.2/32" }, ""},
		{"mtu, keep-alive and reserved as the core takes them", func(m map[string]any) {
			m["mtu"] = 1280
			peer(m)["persistent_keepalive_interval"] = 25
			peer(m)["reserved"] = []any{1, 2, 3}
		}, ""},
		{"reserved in Base64", func(m map[string]any) { peer(m)["reserved"] = "AQID" }, ""},
		// forms the core takes, which the check must not be stricter about: a
		// subscription node of such a shape was skipped at the next update
		{"reserved written out and empty", func(m map[string]any) { peer(m)["reserved"] = []any{} }, ""},
		{"reserved an empty text", func(m map[string]any) { peer(m)["reserved"] = "" }, ""},
		{"an MTU above 65535", func(m map[string]any) { m["mtu"] = 70000 }, ""},
		{"zeros", func(m map[string]any) {
			m["mtu"] = 0
			peer(m)["persistent_keepalive_interval"] = 0
			peer(m)["reserved"] = []any{0, 0, 0}
		}, ""},
		{"address is a number", func(m map[string]any) { m["address"] = 12345 }, "本机地址"},
		{"address is an object", func(m map[string]any) { m["address"] = map[string]any{"a": 1} }, "本机地址"},
		{"address is a list of numbers", func(m map[string]any) { m["address"] = []any{1, 2} }, "本机地址"},
		{"mtu is a text", func(m map[string]any) { m["mtu"] = "big" }, "MTU"},
		{"mtu is negative", func(m map[string]any) { m["mtu"] = -1 }, "MTU"},
		{"mtu is more than the core's number holds", func(m map[string]any) { m["mtu"] = 5e9 }, "MTU"},
		{"keep-alive is too large", func(m map[string]any) { peer(m)["persistent_keepalive_interval"] = 70000 }, "保活间隔"},
		{"peer address is a number", func(m map[string]any) { peer(m)["address"] = 5 }, "服务器地址"},
		{"peer port is a text", func(m map[string]any) { peer(m)["port"] = "51820" }, "服务器端口"},
		{"peer port is too large", func(m map[string]any) { peer(m)["port"] = 70000 }, "服务器端口"},
		{"peer port is a fraction", func(m map[string]any) { peer(m)["port"] = 1.5 }, "服务器端口"},
		{"keep-alive is a text", func(m map[string]any) { peer(m)["persistent_keepalive_interval"] = "x" }, "保活间隔"},
		{"reserved is a text that is not three bytes", func(m map[string]any) { peer(m)["reserved"] = "abc" }, "reserved"},
		{"reserved is two numbers", func(m map[string]any) { peer(m)["reserved"] = []any{1, 2} }, "reserved"},
		{"reserved is a number", func(m map[string]any) { peer(m)["reserved"] = 7 }, "reserved"},
		{"allowed_ips is a number", func(m map[string]any) { peer(m)["allowed_ips"] = 5 }, "AllowedIPs"},
		{"amnezia is a text", func(m map[string]any) { m["amnezia"] = "jc=4" }, "AmneziaWG"},
		{"amnezia is a list", func(m map[string]any) { m["amnezia"] = []any{1} }, "AmneziaWG"},
	}
	core, _ := filepath.Abs("../../build/bin/core/NextBoxCore.exe")
	if _, err := os.Stat(core); err != nil {
		core = ""
		t.Log("no core: what is taken is not given to it")
	}
	for _, c := range cases {
		m := base()
		c.change(m)
		// as an endpoint of a configuration, and as one node pasted alone
		doc, _ := json.Marshal(map[string]any{"endpoints": []any{m}})
		nodes, skipped, err := ParseContent(string(doc))
		alone, _ := json.Marshal(m)
		one, _, errAlone := ParseContent(string(alone))
		if c.why == "" {
			if err != nil || len(nodes) != 1 || len(skipped) != 0 || errAlone != nil || len(one) != 1 {
				t.Errorf("%s: not taken: %v %v / alone: %v", c.name, skipped, err, errAlone)
				continue
			}
			if core != "" {
				ob := ForCore(nodes[0].Outbound)
				ob["tag"] = "t"
				b, _ := json.Marshal(map[string]any{"log": map[string]any{"disabled": true}, "endpoints": []any{ob}})
				f := filepath.Join(t.TempDir(), "c.json")
				os.WriteFile(f, b, 0o600)
				if out, err := exec.Command(core, "check", "-c", f).CombinedOutput(); err != nil {
					t.Errorf("%s: taken here, refused by the core: %s", c.name, out)
				}
			}
			continue
		}
		// the message names the node and what is wrong with it
		if err == nil || len(nodes) != 0 || len(skipped) != 1 || !strings.Contains(err.Error(), "wg：") || !strings.Contains(err.Error(), c.why) || strings.Contains(err.Error(), "无法识别") {
			t.Errorf("%s: nodes %d, skipped %v, error %v; want it refused for %q", c.name, len(nodes), skipped, err, c.why)
		}
		if errAlone == nil || !strings.Contains(errAlone.Error(), c.why) {
			t.Errorf("%s, pasted alone: %v; want it refused for %q", c.name, errAlone, c.why)
		}
	}
	// beside a node that is fine the refused one is a skipped line, as before
	good, bad := base(), base()
	bad["tag"], bad["mtu"] = "bad", "big"
	doc, _ := json.Marshal(map[string]any{"endpoints": []any{good, bad}})
	nodes, skipped, err := ParseContent(string(doc))
	if err != nil || len(nodes) != 1 || len(skipped) != 1 || !strings.HasPrefix(skipped[0], "bad：") {
		t.Errorf("one good, one bad: %d nodes, skipped %v, %v", len(nodes), skipped, err)
	}
	// an endpoint without a tag is named by its type
	delete(bad, "tag")
	doc, _ = json.Marshal(map[string]any{"endpoints": []any{bad}})
	if _, _, err := ParseContent(string(doc)); err == nil || !strings.Contains(err.Error(), "wireguard：") {
		t.Errorf("no tag: %v", err)
	}
	// a configuration with nothing but a type NextBox has not: said as well
	if _, _, err := ParseContent(`{"outbounds":[{"type":"tor","tag":"t"},{"type":"direct","tag":"d"}]}`); err == nil || !strings.Contains(err.Error(), "tor") {
		t.Errorf("an unsupported type alone: %v", err)
	}
}

// AllowedIPs of a configuration file with one peer is kept with the node and
// checked, as for several peers and as the Clash importer does (NB-07). Up
// to 3.1.1 it was dropped unread, so "AllowedIPs = not-a-prefix" came in.
func TestWGConfAllowedIPsOnePeer(t *testing.T) {
	conf := func(allowed string) string {
		s := "[Interface]\nPrivateKey = eCtXsJZ27+4PbhDkHnB923tkUn2Gj59wZw5wFA75MnU=\nAddress = 10.2.0.2/32\n[Peer]\nPublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=\nEndpoint = 198.51.100.1:51820\n"
		if allowed != "" {
			s += "AllowedIPs = " + allowed + "\n"
		}
		return s
	}
	for allowed, want := range map[string]string{
		"0.0.0.0/0, ::/0":                       `["0.0.0.0/0","::/0"]`,
		"10.2.0.0/24":                           `["10.2.0.0/24"]`,
		"10.2.0.1, 2001:db8::1":                 `["10.2.0.1/32","2001:db8::1/128"]`, // one address each, as wg reads them
		"":                                      `null`,
		"10.2.0.0/24,":                          `["10.2.0.0/24"]`,
		"10.2.0.0/24\nAllowedIPs = 10.3.0.0/24": `["10.2.0.0/24","10.3.0.0/24"]`,
	} {
		n, err := ParseWGConf(conf(allowed))
		if err != nil {
			t.Errorf("AllowedIPs = %q: %v", allowed, err)
			continue
		}
		if got := mustJSON(n.Outbound["peers"].([]any)[0].(map[string]any)["allowed_ips"]); got != want {
			t.Errorf("AllowedIPs = %q: kept as %s, want %s", allowed, got, want)
		}
	}
	for _, allowed := range []string{"not-a-prefix", "10.2.0.0/40", "10.2.0.0/24, x", "0.0.0.0/0 ::/0"} {
		n, err := ParseWGConf(conf(allowed))
		if err == nil || !strings.Contains(err.Error(), "AllowedIPs") {
			t.Errorf("AllowedIPs = %q: taken (%v), error %v", allowed, n, err)
		}
		// the same through the import
		if _, _, err := ParseContent(conf(allowed)); err == nil {
			t.Errorf("AllowedIPs = %q: imported", allowed)
		}
	}
}
