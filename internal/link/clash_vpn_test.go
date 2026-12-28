package link

import (
	"encoding/json"
	"strings"
	"testing"
)

const clashVPNSample = `
proxies:
  - name: "OVPN TCP"
    type: openvpn
    server: vpn.example.com
    port: 443
    proto: tcp
    cipher: AES-256-GCM
    data-ciphers: [AES-256-GCM, CHACHA20-POLY1305]
    auth: SHA256
    username: user
    password: "pa ss"
    key-direction: 1
    ca: |
@CA@
    tls-auth: |
@TA@
  - name: "WG"
    type: wireguard
    server: 162.159.192.1
    port: 2408
    ip: 172.16.0.2
    ipv6: "fd01:5ca1:ab1e::2"
    private-key: cHJpdmF0ZQ==
    public-key: cHVibGlj
    reserved: [209, 98, 59]
    mtu: 1280
    amnezia-wg-option: {jc: 0, jmin: 0, jmax: 0, h1: 1, h2: 2, h3: 3, h4: 4}
  - name: "WG peers"
    type: wireguard
    ip: 10.0.0.2/32
    private-key: cHJpdmF0ZQ==
    persistent-keepalive: 25
    peers:
      - {server: a.example.com, port: 51820, public-key: cHVibGlj, pre-shared-key: cHNr, allowed-ips: ["0.0.0.0/0"], reserved: "U4An"}
  - name: "AmneziaWG-1"
    type: wireguard
    ip: 10.8.0.2
    private-key: cHJpdmF0ZQ==
    peers:
      - {server: b.example.com, port: 51820, public-key: cHVibGlj}
    amnezia-wg-option: {jc: 5, jmin: 50, jmax: 1000, s1: 30, s2: 40, h1: 123456, h2: 2, h3: 3, h4: 4}
  - {name: "no key", type: wireguard, server: c.example.com, port: 51820, ip: 10.0.0.3, public-key: cHVibGlj}
`

// A Clash config's OpenVPN and WireGuard proxies become the nodes a .ovpn
// file and a WARP registration make; AmneziaWG is refused by its name.
func TestClashOpenVPNAndWireGuard(t *testing.T) {
	indent := func(lines []string) string { return "      " + strings.Join(lines, "\n      ") }
	sample := strings.Replace(strings.Replace(clashVPNSample, "@CA@", indent(ovpnPKI.ca), 1), "@TA@", indent(ovpnPKI.ta), 1)
	nodes, skipped, err := ParseContent(sample)
	if err != nil || len(nodes) != 3 {
		t.Fatalf("%d nodes, skipped %v, %v", len(nodes), skipped, err)
	}
	ov := nodes[0].Outbound
	if nodes[0].Name != "OVPN TCP" || ov["type"] != "openvpn-client" || ov["username"] != "user" || ov["password"] != "pa ss" {
		t.Errorf("openvpn: %q %v", nodes[0].Name, ov)
	}
	// the same options as the profile written out by hand gives
	want, err := ParseOVPN("client\ndev tun\nproto tcp\nremote vpn.example.com 443\ncipher AES-256-GCM\nauth SHA256\nkey-direction 1\ndata-ciphers AES-256-GCM:CHACHA20-POLY1305\n" +
		ovpnTestCA + "<tls-auth>\n" + ovpnTestTA + "</tls-auth>\n" +
		"<auth-user-pass>\nuser\npa ss\n</auth-user-pass>\n")
	if err != nil {
		t.Fatal(err)
	}
	if a, b := mustJSON(ov), mustJSON(ForCore(want.Node.Outbound)); a != b {
		t.Errorf("openvpn options differ:\n%s\n%s", a, b)
	}

	wg := nodes[1].Outbound
	peers, _ := wg["peers"].([]any)
	if wg["type"] != "wireguard" || wg["private_key"] != "cHJpdmF0ZQ==" || wg["mtu"] != 1280 || len(peers) != 1 {
		t.Fatalf("wireguard: %v", wg)
	}
	if got := mustJSON(wg["address"]); got != `["172.16.0.2/32","fd01:5ca1:ab1e::2/128"]` {
		t.Errorf("addresses %s", got)
	}
	if got := mustJSON(peers[0]); got != `{"address":"162.159.192.1","allowed_ips":["0.0.0.0/0","::/0"],"port":2408,"public_key":"cHVibGlj","reserved":[209,98,59]}` {
		t.Errorf("peer %s", got)
	}
	peers, _ = nodes[2].Outbound["peers"].([]any)
	if got := mustJSON(peers); got != `[{"address":"a.example.com","allowed_ips":["0.0.0.0/0"],"persistent_keepalive_interval":25,"port":51820,"pre_shared_key":"cHNr","public_key":"cHVibGlj","reserved":[83,128,39]}]` {
		t.Errorf("peers %s", got)
	}
	if got := mustJSON(nodes[2].Outbound["address"]); got != `["10.0.0.2/32"]` {
		t.Errorf("address %s", got)
	}
	all := strings.Join(skipped, "\n")
	if len(skipped) != 2 || !strings.Contains(all, "AmneziaWG-1") || !strings.Contains(all, "内核不支持 AmneziaWG") || !strings.Contains(all, "缺少私钥") {
		t.Errorf("skipped: %v", skipped)
	}
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return err.Error()
	}
	return string(b)
}
