package link

import "testing"

func TestSnell(t *testing.T) {
	clash := "proxies:\n" +
		"  - {name: v4, type: snell, server: a.example, port: 443, psk: k1, version: 4, obfs-opts: {mode: http, host: bing.com}}\n" +
		"  - {name: v5, type: snell, server: b.example, port: 443, psk: k2, version: 5}\n" +
		"  - {name: v6, type: snell, server: c.example, port: 443, psk: k3-123456789, version: 6}\n" +
		"  - {name: v3, type: snell, server: d.example, port: 443, psk: k4, version: 3}\n"
	nodes, skipped, err := ParseContent(clash)
	if err != nil || len(nodes) != 3 || len(skipped) != 1 {
		t.Fatalf("clash: %d nodes, skipped %v, err %v", len(nodes), skipped, err)
	}
	if nodes[0].Outbound["obfs_mode"] != "http" || nodes[1].Outbound["version"] != 4 || nodes[2].Outbound["version"] != 6 {
		t.Errorf("clash snell: %v / %v / %v", nodes[0].Outbound, nodes[1].Outbound, nodes[2].Outbound)
	}

	surge := "[General]\nloglevel = notify\n[Proxy]\n🇭🇰 HK = snell, hk.example, 8443, psk=secret, version=6, reuse=true\nJP = snell, jp.example, 443, psk=s2, version=4, obfs=tls, obfs-host=www.apple.com\n"
	nodes, skipped, err = ParseContent(surge)
	if err != nil || len(nodes) != 2 || len(skipped) != 0 {
		t.Fatalf("surge: %d nodes, skipped %v, err %v", len(nodes), skipped, err)
	}
	if nodes[0].Name != "🇭🇰 HK" || nodes[0].Outbound["reuse"] != true || nodes[1].Outbound["obfs_host"] != "www.apple.com" {
		t.Errorf("surge snell: %+v / %+v", nodes[0], nodes[1].Outbound)
	}
	if l := linkLabel("X = snell, h, 1, psk=secret"); l != "snell「X」" {
		t.Errorf("label shows %q", l)
	}
}

func TestSingleOutbound(t *testing.T) {
	nodes, _, err := ParseContent(`{"type": "vless", "tag": "mine", "server": "a.example", "server_port": 443, "uuid": "x"}`)
	if err != nil || len(nodes) != 1 || nodes[0].Name != "mine" || nodes[0].Outbound["tag"] != nil {
		t.Fatalf("%v %v", nodes, err)
	}
}
