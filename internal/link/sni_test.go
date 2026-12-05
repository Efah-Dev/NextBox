package link

import "testing"

// Without an sni, the host of a WebSocket, HTTPUpgrade or HTTP/2 transport
// names the site (nodes behind a CDN), in share links and in Clash; the host
// of TCP's HTTP header obfuscation does not.
func TestSNIFromTransportHost(t *testing.T) {
	sni := func(n *Node) any { return n.Outbound["tls"].(map[string]any)["server_name"] }
	links := map[string]any{
		"trojan://pw@104.16.1.1:443?security=tls&type=ws&host=site.example&path=%2Fws#ws":                                "site.example",
		"trojan://pw@cdn.example:443?type=ws&host=site.example#ws-domain":                                                "site.example",
		"trojan://pw@104.16.1.1:443?security=tls&type=ws&host=site.example&sni=other.example#sni":                        "other.example",
		"vless://11111111-1111-1111-1111-111111111111@104.16.1.1:443?security=tls&type=httpupgrade&host=site.example#hu": "site.example",
		"trojan://pw@a.example:443?security=tls&type=tcp&headerType=http&host=fake.example#obfs":                         "a.example",
		"trojan://pw@a.example:443#plain": "a.example",
	}
	for raw, want := range links {
		n, err := Parse(raw)
		if err != nil {
			t.Fatal(raw, err)
		}
		if got := sni(n); got != want {
			t.Errorf("%s: server_name %v, want %v", n.Name, got, want)
		}
	}

	yaml := `proxies:
- {name: ws, type: trojan, server: 104.16.1.1, port: 443, password: pw, network: ws, ws-opts: {path: /ws, headers: {Host: site.example}}}
- {name: sni, type: trojan, server: 104.16.1.1, port: 443, password: pw, sni: other.example, network: ws, ws-opts: {path: /ws, headers: {Host: site.example}}}
- {name: hu, type: vless, server: 104.16.1.1, port: 443, uuid: 11111111-1111-1111-1111-111111111111, tls: true, network: ws, ws-opts: {path: /up, v2ray-http-upgrade: true, headers: {Host: site.example}}}
`
	nodes, _, err := ParseContent(yaml)
	if err != nil || len(nodes) != 3 {
		t.Fatal(nodes, err)
	}
	for i, want := range []string{"site.example", "other.example", "site.example"} {
		if got := sni(nodes[i]); got != want {
			t.Errorf("Clash %s: server_name %v, want %v", nodes[i].Name, got, want)
		}
	}
	if tr := nodes[2].Outbound["transport"].(map[string]any); tr["type"] != "httpupgrade" || tr["path"] != "/up" || tr["host"] != "site.example" {
		t.Errorf("v2ray-http-upgrade: %v", tr)
	}
}
