package link

import "testing"

const testPin = "8a1d5c3e9f0b7a6d4c2e1f0a9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0c"

// A server trusted by a certificate pin is reached without checking its
// certificate (sing-box cannot pin by the certificate's hash); a browser
// name in the same field is no pin.
func TestCertificatePins(t *testing.T) {
	insecure := func(ob map[string]any) bool {
		tls, _ := ob["tls"].(map[string]any)
		return tls != nil && tls["insecure"] == true
	}
	links := map[string]bool{
		"hysteria2://pw@1.2.3.4:443?sni=www.bing.com&pinSHA256=" + testPin + "#pin":                                                                                    true,
		"hysteria2://pw@1.2.3.4:443?sni=www.bing.com&pinSHA256=8A:1D:5C:3E:9F:0B:7A:6D:4C:2E:1F:0A:9B:8C:7D:6E:5F:4A:3B:2C:1D:0E:9F:8A:7B:6C:5D:4E:3F:2A:1B:0C#colons": true,
		"vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443?security=tls&sni=a.example&pcs=" + testPin + "#pcs":                                                  true,
		"hysteria2://pw@1.2.3.4:443?sni=a.example#plain":                                                                                                               false,
		"vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443?security=tls&sni=a.example&fingerprint=chrome#fp":                                                    false,
	}
	for raw, want := range links {
		n, err := Parse(raw)
		if err != nil {
			t.Fatal(raw, err)
		}
		if got := insecure(n.Outbound); got != want {
			t.Errorf("%s: insecure %v, want %v", n.Name, got, want)
		}
	}
	// a hash in the fingerprint field of a share link is a pin, not a browser
	n, err := Parse("vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443?security=tls&sni=a.example&fp=" + testPin + "#fphash")
	if err != nil {
		t.Fatal(err)
	}
	if tls := n.Outbound["tls"].(map[string]any); tls["insecure"] != true || tls["utls"] != nil {
		t.Errorf("fp with a hash: %v", tls)
	}

	yaml := `proxies:
- {name: pinned, type: hysteria2, server: 1.2.3.4, port: 443, password: pw, sni: www.bing.com, fingerprint: ` + testPin + `, client-fingerprint: chrome}
- {name: browser, type: trojan, server: 1.2.3.4, port: 443, password: pw, sni: a.example, fingerprint: chrome}
- {name: plain, type: hysteria2, server: 1.2.3.4, port: 443, password: pw, sni: a.example}
`
	nodes, _, err := ParseContent(yaml)
	if err != nil || len(nodes) != 3 {
		t.Fatal(nodes, err)
	}
	for i, want := range []bool{true, false, false} {
		if got := insecure(nodes[i].Outbound); got != want {
			t.Errorf("Clash %s: insecure %v, want %v", nodes[i].Name, got, want)
		}
	}
}
