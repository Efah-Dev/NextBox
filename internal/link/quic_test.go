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

// A sing-box config names its own DNS servers in its nodes' domain_resolver;
// NextBox's config does not have them, so the core would not load it.
func TestForeignDomainResolver(t *testing.T) {
	cfg := `{"dns":{"servers":[{"tag":"local","type":"local"}]},"outbounds":[
{"type":"vless","tag":"a","server":"a.example","server_port":443,"uuid":"11111111-1111-1111-1111-111111111111","flow":"xtls-rprx-vision","domain_resolver":"local","tls":{"enabled":true,"server_name":"a.example"},"transport":{}},
{"type":"trojan","tag":"b","server":"b.example","server_port":443,"password":"p","domain_resolver":{"server":"local","strategy":"ipv4_only"},"tls":{"enabled":true}},
{"type":"direct","tag":"DIRECT","domain_resolver":{"server":"local"}}]}`
	nodes, _, err := ParseContent(cfg)
	if err != nil || len(nodes) != 2 {
		t.Fatalf("%d nodes, %v", len(nodes), err)
	}
	for _, n := range nodes {
		if _, ok := n.Outbound["domain_resolver"]; ok {
			t.Errorf("%s keeps domain_resolver", n.Name)
		}
	}
	saved := map[string]any{"type": "vless", "server": "a.example", "domain_resolver": "local"}
	if _, ok := ForCore(saved)["domain_resolver"]; ok || saved["domain_resolver"] != "local" {
		t.Error("saved node: domain_resolver kept, or the node was changed")
	}
}
