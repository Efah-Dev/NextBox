package link

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A node shared as a link and read back is the same node (NB-22). Up to
// 3.1.1 an AnyTLS password lost what followed its first ":" ("demo:pass"
// came back as "demo"), and no type but TUIC kept tls.disable_sni: a node
// that hides the server name sent it again after being shared.
func TestShareLinkKeepsPasswordAndSNISwitch(t *testing.T) {
	tls := func(extra map[string]any) map[string]any {
		m := map[string]any{"enabled": true, "server_name": "example.com"}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	back := func(ob map[string]any) map[string]any {
		t.Helper()
		s, err := Export("n", ob)
		if err != nil {
			t.Fatalf("%v: %v", ob["type"], err)
		}
		n, err := Parse(s)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		return n.Outbound
	}
	for _, pw := range []string{"demo", "demo:pass", "a:b:c", ":x", "x:", "a%b", "a b", "密码:1", "a@b/c?d#e"} {
		for _, typ := range []string{"anytls", "trojan", "hysteria2"} {
			got := back(map[string]any{"type": typ, "server": "example.com", "server_port": 443, "password": pw, "tls": tls(nil)})
			if got["password"] != pw {
				t.Errorf("%s: password %q came back as %q", typ, pw, got["password"])
			}
		}
	}
	var nodes []map[string]any
	for _, ob := range []map[string]any{
		{"type": "anytls", "password": "p"},
		{"type": "trojan", "password": "p"},
		{"type": "hysteria2", "password": "p"},
		{"type": "vless", "uuid": "11111111-2222-3333-4444-555555555555"},
		{"type": "tuic", "uuid": "11111111-2222-3333-4444-555555555555", "password": "p", "congestion_control": "bbr", "udp_relay_mode": "native"},
	} {
		ob["server"], ob["server_port"] = "example.com", 443
		// without the switch nothing is added
		ob["tls"] = tls(nil)
		if got, _ := back(ob)["tls"].(map[string]any); got["disable_sni"] != nil {
			t.Errorf("%s: disable_sni appeared: %v", ob["type"], got)
		}
		ob["tls"] = tls(map[string]any{"disable_sni": true})
		got := back(ob)
		if gt, _ := got["tls"].(map[string]any); gt["disable_sni"] != true {
			t.Errorf("%s: disable_sni was lost: %v", ob["type"], got["tls"])
		}
		nodes = append(nodes, got)
	}
	// the core takes the option for each of these types
	core, _ := filepath.Abs("../../build/bin/core/NextBoxCore.exe")
	if _, err := os.Stat(core); err != nil {
		t.Skip("no core at " + core)
	}
	for _, ob := range nodes {
		ob = ForCore(ob)
		ob["tag"] = "t"
		b, _ := json.Marshal(map[string]any{"log": map[string]any{"disabled": true}, "outbounds": []any{ob}})
		f := filepath.Join(t.TempDir(), "c.json")
		os.WriteFile(f, b, 0o600)
		if out, err := exec.Command(core, "check", "-c", f).CombinedOutput(); err != nil {
			t.Errorf("the core refuses %s: %s", b, out)
		}
	}
}
