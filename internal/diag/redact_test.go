package diag

import (
	"strings"
	"testing"
)

func TestRedactor(t *testing.T) {
	r := New()
	ob := map[string]any{
		"type": "vless", "server": "node7.secret-host.example", "server_port": float64(443), "uuid": "0f0e0d0c-1111-2222-3333-444455556666",
		"flow":      "xtls-rprx-vision",
		"tls":       map[string]any{"server_name": "cover.secret-sni.example", "reality": map[string]any{"public_key": "PUBKEY_abcdefghijklmnop", "short_id": "a1b2c3d4"}},
		"transport": map[string]any{"type": "ws", "path": "/hidden-path-9", "headers": map[string]any{"Host": []any{"front.secret-cdn.example"}}},
	}
	r.AddValues("node", ob)
	r.Add("subscription", "https://sub.provider.example/api/v1/client/subscribe?token=TOKEN123456")
	r.Add("name", "机场A 东京 IPLC 03")

	in := strings.Join([]string{
		`outbound/vless[node-3]: dial tcp node7.secret-host.example:443: i/o timeout`,
		`tls: handshake with cover.secret-sni.example failed, key PUBKEY_abcdefghijklmnop sid a1b2c3d4`,
		`ws upgrade /hidden-path-9 host front.secret-cdn.example`,
		`update https://sub.provider.example/api/v1/client/subscribe?token=TOKEN123456 failed`,
		`selected 机场A 东京 IPLC 03 (xtls-rprx-vision, vless, ws)`,
		`connection from 192.168.1.20:51000 to 203.0.113.77:443 via 198.18.0.5, dns 1.1.1.1 and 8.8.8.8`,
		`other uuid 99999999-aaaa-bbbb-cccc-dddddddddddd, mail someone@example.org, file C:\Users\Alice Smith\AppData\x.log`,
		`fetch https://other.example/path/file?key=abc&sig=def and socks5://bob:hunter2@proxy.example:1080`,
		`ipv6 2001:db8:85a3::8a2e:370:7334 and fe80::1 and ::1`,
	}, "\n")
	out := r.Text(in)

	for _, secret := range []string{
		"secret-host", "secret-sni", "secret-cdn", "PUBKEY_", "a1b2c3d4", "hidden-path", "TOKEN123456", "provider.example", "机场A", "IPLC 03",
		"0f0e0d0c", "203.0.113.77", "99999999-aaaa", "someone@example.org", "Alice Smith", "key=abc", "sig=def", "hunter2", "bob:", "2001:db8:85a3",
	} {
		if strings.Contains(out, secret) {
			t.Errorf("%q is still in the report:\n%s", secret, out)
		}
	}
	// what describes the problem stays
	for _, kept := range []string{
		"i/o timeout", "xtls-rprx-vision", "vless", "ws", "192.168.1.20", "198.18.0.5", "1.1.1.1", "8.8.8.8", "203.0.x.x", ":443",
		`C:\Users\<user>\AppData\x.log`, "https://other.example/path/file?<query>", "socks5://<credentials>@proxy.example:1080", "fe80::1", "::1", "<uuid>", "<email>",
	} {
		if !strings.Contains(out, kept) {
			t.Errorf("%q should have stayed:\n%s", kept, out)
		}
	}
	// the same server is the same placeholder on every line
	if strings.Count(out, "<node-") < 5 {
		t.Errorf("placeholders missing:\n%s", out)
	}
}

// Short values are words and numbers of any log: they are not replaced.
func TestShortValuesStay(t *testing.T) {
	r := New()
	r.AddValues("node", map[string]any{"server": "a.io", "password": "1234", "path": "/ws"})
	if got := r.Text("port 1234 path /ws host a.io"); got != "port 1234 path /ws host a.io" {
		t.Errorf("got %q", got)
	}
}
