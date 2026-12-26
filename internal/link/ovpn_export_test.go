package link

import (
	"encoding/json"
	"strings"
	"testing"
)

// An OpenVPN node has no share link: it is exported as one line of sing-box
// configuration, and that line is read back as the same node, also among
// ordinary links.
func TestOpenVPNExportRoundTrip(t *testing.T) {
	ob := map[string]any{
		"type": "openvpn-client", "server": "vpn.example.com", "server_port": float64(1194), "network": "udp",
		"username": "u", "password": "p", "ca": []any{"-----BEGIN CERTIFICATE-----", "AAAA", "-----END CERTIFICATE-----"},
	}
	line, err := Export("Office VPN", ob)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(line, "\r\n") {
		t.Fatalf("not one line: %q", line)
	}
	n, err := Parse(line)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(ob)
	got, _ := json.Marshal(n.Outbound)
	if n.Name != "Office VPN" || n.Type() != "openvpn-client" || string(got) != string(want) {
		t.Errorf("read back as %q %s\n%s\nwant\n%s", n.Name, n.Type(), got, want)
	}
	nodes, skipped, err := ParseContent("socks://127.0.0.1:1080#S\n" + line + "\n")
	if err != nil || len(nodes) != 2 || len(skipped) != 0 || nodes[1].Type() != "openvpn-client" {
		t.Errorf("among links: %d nodes, skipped %v, %v", len(nodes), skipped, err)
	}
}
