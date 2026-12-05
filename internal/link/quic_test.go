package link

import "testing"

// A browser fingerprint on a QUIC protocol is left out (the core refuses
// uTLS there); on other protocols it stays.
func TestQUICWithoutUTLS(t *testing.T) {
	utls := func(ob map[string]any) bool {
		tls, _ := ob["tls"].(map[string]any)
		return tls != nil && tls["utls"] != nil
	}
	for _, raw := range []string{
		"hysteria2://pw@1.2.3.4:443?sni=www.bing.com&fp=chrome&alpn=h3&obfs=salamander&obfs-password=x#hy2",
		"tuic://11111111-1111-1111-1111-111111111111:pw@1.2.3.4:443?sni=a.example&fp=chrome#tuic",
	} {
		n, err := Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if utls(n.Outbound) {
			t.Errorf("%s keeps uTLS: %v", n.Type(), n.Outbound["tls"])
		}
		if tls := n.Outbound["tls"].(map[string]any); tls["server_name"] == nil {
			t.Errorf("%s lost its other TLS options: %v", n.Type(), tls)
		}
	}
	n, err := Parse("vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443?security=tls&sni=a.example&fp=chrome#v")
	if err != nil {
		t.Fatal(err)
	}
	if !utls(n.Outbound) {
		t.Errorf("vless lost uTLS: %v", n.Outbound["tls"])
	}

	yaml := `proxies:
- name: hy2
  type: hysteria2
  server: 1.2.3.4
  port: 443
  ports: 20000-50000
  password: pw
  sni: www.bing.com
  alpn: [h3]
  client-fingerprint: chrome
  obfs: salamander
  obfs-password: x
`
	nodes, _, err := ParseContent(yaml)
	if err != nil || len(nodes) != 1 {
		t.Fatal(nodes, err)
	}
	if utls(nodes[0].Outbound) {
		t.Errorf("Clash hysteria2 keeps uTLS: %v", nodes[0].Outbound["tls"])
	}
}

// The stored node is not changed: a copy goes without uTLS.
func TestForCoreCopies(t *testing.T) {
	ob := map[string]any{"type": "hysteria2", "tls": map[string]any{"enabled": true, "utls": map[string]any{"enabled": true}}}
	out := ForCore(ob)
	if out["tls"].(map[string]any)["utls"] != nil {
		t.Error("uTLS kept")
	}
	if ob["tls"].(map[string]any)["utls"] == nil {
		t.Error("the original was changed")
	}
}
