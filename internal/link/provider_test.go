package link

import "testing"

// A proxy-provider's override and exclude-type, as Clash.Meta applies them;
// its dialer-proxy names a proxy or group of the subscription itself.
func TestProviderOverride(t *testing.T) {
	main := `proxies:
  - {name: relay, type: ss, server: relay.example, port: 443, cipher: aes-128-gcm, password: x}
proxy-groups:
  - {name: 中转, type: select, proxies: [relay]}
proxy-providers:
  p:
    type: http
    url: https://sub.example/p
    exclude-type: "ss|http"
    override: {additional-prefix: "[P] ", skip-cert-verify: true, udp: false, dialer-proxy: 中转, up: 30, down: 200}
`
	mainNodes, _, err := ParseContent(main)
	if err != nil {
		t.Fatal(err)
	}
	ps := ClashProviders(main)
	if len(ps) != 1 {
		t.Fatalf("providers %v", ps)
	}
	p := ps[0]
	got, _, err := ParseContent(`proxies:
  - {name: a, type: trojan, server: a.example, port: 443, password: x}
  - {name: b, type: ss, server: b.example, port: 443, cipher: aes-128-gcm, password: x}
  - {name: c, type: hysteria2, server: c.example, port: 443, password: x}
`)
	if err != nil {
		t.Fatal(err)
	}
	dialer := ClashDialer(main, mainNodes)
	var kept []*Node
	for _, n := range got {
		if p.Excluded(n) {
			continue
		}
		if note := p.Apply(n, dialer); note != "" {
			t.Errorf("note %q", note)
		}
		kept = append(kept, n)
	}
	if len(kept) != 2 {
		t.Fatalf("exclude-type kept %d", len(kept))
	}
	a, c := kept[0], kept[1]
	tls := a.Outbound["tls"].(map[string]any)
	if a.Name != "[P] a" || tls["insecure"] != true || a.Outbound["network"] != "tcp" || Via(a.Outbound)["server"] != "relay.example" {
		t.Errorf("trojan: %s %v", a.Name, a.Outbound)
	}
	if c.Outbound["up_mbps"] != 30 || c.Outbound["down_mbps"] != 200 || c.Outbound["network"] != nil {
		t.Errorf("hysteria2: %v", c.Outbound)
	}
	n := &Node{Name: "d", Outbound: map[string]any{"type": "vmess"}}
	missing := ClashProvider{Override: map[string]any{"dialer-proxy": "nowhere"}}
	if note := missing.Apply(n, dialer); note == "" || Via(n.Outbound) != nil {
		t.Errorf("unknown dialer-proxy: %q %v", note, n.Outbound)
	}
}
