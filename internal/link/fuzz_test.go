package link

import "testing"

// Subscriptions and pasted links are text from outside: whatever they hold,
// parsing must return an error or a node, never panic.
func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"vless://uuid@example.com:443?security=reality&pbk=x&sid=1&type=grpc&serviceName=a#n",
		"vmess://eyJhZGQiOiJleGFtcGxlLmNvbSIsInBvcnQiOiI0NDMiLCJpZCI6IngiLCJuZXQiOiJ3cyJ9",
		"ss://YWVzLTI1Ni1nY206cGFzcw@example.com:8388/?plugin=obfs-local%3Bobfs%3Dhttp#n",
		"trojan://pass@example.com:443?sni=a&type=ws&path=%2Fx#n",
		"hysteria2://pass@example.com:443/?obfs=salamander&obfs-password=x&mport=1000-2000#n",
		"tuic://uuid:pass@example.com:443?congestion_control=bbr#n",
		"wireguard://key@example.com:51820?publickey=x&address=10.0.0.2/32&reserved=1,2,3#n",
		"socks5://user:pass@example.com:1080#n", "http://u:p@example.com:8080", "anytls://p@example.com:443",
		"ssr://ZXhhbXBsZS5jb206NDQzOm9yaWdpbjphZXMtMjU2LWNmYjpwbGFpbjpjR0Z6Y3c", "naive+https://u:p@example.com:443",
		"vless://@:0", "ss://@", "vmess://e30", "://", "",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if n, err := Parse(s); err == nil && n != nil {
			// what was parsed can be prepared for the core and exported again
			ForCore(n.Outbound)
			Export(n.Name, n.Outbound)
		}
	})
}

func FuzzParseContent(f *testing.F) {
	for _, s := range []string{
		"proxies:\n  - {name: a, type: ss, server: example.com, port: 8388, cipher: aes-256-gcm, password: x}\n",
		"proxies:\n  - name: a\n    type: vmess\n    server: example.com\n    port: 443\n    uuid: x\n    ws-opts: {path: /x, headers: {Host: a}}\n",
		`{"outbounds":[{"type":"vless","tag":"a","server":"example.com","server_port":443,"uuid":"x"}]}`,
		"dm1lc3M6Ly9leUpoWkdRaU9pSmxlR0Z0Y0d4bExtTnZiU0o5", "vless://u@example.com:443#a\nss://x@example.com:1#b\n",
		"proxy-providers:\n  p: {type: http, url: https://example.com/x}\n", "proxies: [1, {}, null]\n", "- a\n- b\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		nodes, _, _ := ParseContent(s)
		ClashProviders(s)
		ClashDialer(s, nodes)
		Classify(s)
	})
}
