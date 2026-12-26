package link

import (
	"strings"
	"testing"
)

// The text of a .ovpn file given to the importer is one node, named after its
// server until the importer knows the file's name; the note says what the
// user still has to do.
func TestParseContentOVPN(t *testing.T) {
	nodes, skipped, err := ParseContent(ovpnMinimal + "auth-user-pass\nhttp-proxy 10.0.0.1 3128\n")
	if err != nil || len(nodes) != 1 || len(skipped) != 0 {
		t.Fatalf("nodes %d, skipped %v, err %v", len(nodes), skipped, err)
	}
	if n := nodes[0]; n.Type() != "openvpn-client" || n.Name != "OpenVPN vpn.example.com" {
		t.Errorf("type %q, name %q", n.Type(), n.Name)
	}
	note := OVPNNote(ovpnMinimal + "auth-user-pass\nhttp-proxy 10.0.0.1 3128\n")
	if !strings.Contains(note, "账号") || !strings.Contains(note, "1 项") {
		t.Errorf("note: %q", note)
	}
	if note := OVPNNote(ovpnMinimal); note != "" {
		t.Errorf("nothing to say, said %q", note)
	}
	if note := OVPNNote("trojan://pw@example.com:443#x"); note != "" {
		t.Errorf("no profile, said %q", note)
	}
	// a certificate in a file of its own: not imported, and the file is named
	if _, _, err := ParseContent("client\nremote vpn.example.com 1194\nca ca.crt\n"); err == nil || !strings.Contains(err.Error(), "ca.crt") {
		t.Errorf("external file: %v", err)
	}
	// share links are still share links
	if nodes, _, err := ParseContent("trojan://pw@example.com:443#x"); err != nil || len(nodes) != 1 || nodes[0].Type() != "trojan" {
		t.Errorf("a share link: %v", err)
	}
}
