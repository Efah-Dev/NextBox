package config

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"nextbox/internal/link"
	"nextbox/internal/store"
)

// Share links and Clash proxies the way subscriptions write them, including
// the forms that used to give an outbound the core refuses (it stops the
// whole config from loading) or that fails every connection. Every one is
// imported, made into a config with all the others, and loaded by the real
// core (sing-box check).
var corpusLinks = []string{
	// Shadowsocks: SIP002, plain userinfo, legacy base64, plugins, other method names
	"ss://YWVzLTEyOC1nY206cGFzcw@1.2.3.4:8388#sip002",
	"ss://aes-256-gcm:pass@1.2.3.4:8388#plain",
	"ss://chacha20-poly1305:pass@1.2.3.4:8388#clash-name",
	"ss://2022-blake3-aes-128-gcm:MTIzNDU2Nzg5MDEyMzQ1Ng%3D%3D@1.2.3.4:8388#2022",
	"ss://YWVzLTEyOC1nY206cGFzc0AxLjIuMy40OjgzODg#legacy",
	"ss://YWVzLTEyOC1nY206cGFzcw@1.2.3.4:8388?plugin=obfs-local%3Bobfs%3Dhttp%3Bobfs-host%3Da.example#obfs",
	"ss://YWVzLTEyOC1nY206cGFzcw@1.2.3.4:8388?plugin=v2ray-plugin%3Btls%3Bhost%3Da.example%3Bpath%3D%2Fws#v2ray-plugin",
	// VMess
	"vmess://" + b64(`{"v":"2","ps":"vmess-ws-tls","add":"104.16.1.1","port":"443","id":"11111111-1111-1111-1111-111111111111","aid":"0","scy":"auto","net":"ws","type":"none","host":"site.example","path":"/ws?ed=2048","tls":"tls","sni":"","fp":"chrome"}`),
	"vmess://" + b64(`{"v":"2","ps":"vmess-grpc","add":"a.example","port":443,"id":"11111111-1111-1111-1111-111111111111","aid":0,"net":"grpc","path":"svc","tls":"tls"}`),
	"vmess://" + b64(`{"v":"2","ps":"vmess-tcp-http","add":"1.2.3.4","port":"80","id":"11111111-1111-1111-1111-111111111111","aid":"0","net":"tcp","type":"http","host":"fake.example","path":"/"}`),
	// VLESS: Vision (also Xray's -udp443), REALITY, WebSocket behind a CDN, gRPC, HTTPUpgrade
	"vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443?security=tls&sni=a.example&flow=xtls-rprx-vision&fp=chrome#vision",
	"vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443?security=tls&sni=a.example&flow=xtls-rprx-vision-udp443#vision-udp443",
	"vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443?security=reality&sni=www.microsoft.com&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&sid=6ba85179e30d4fc2&flow=xtls-rprx-vision#reality",
	"vless://11111111-1111-1111-1111-111111111111@104.16.1.1:443?security=tls&type=ws&host=site.example&path=%2Fws#vless-ws-cdn",
	"vless://11111111-1111-1111-1111-111111111111@a.example:443?security=tls&type=grpc&serviceName=svc#vless-grpc",
	"vless://11111111-1111-1111-1111-111111111111@a.example:443?security=tls&type=httpupgrade&host=a.example&path=%2Fup#vless-hu",
	// Trojan
	"trojan://pass@a.example:443?sni=a.example&alpn=h2%2Chttp%2F1.1&fp=chrome&type=tcp#trojan",
	"trojan://pass@104.16.1.1:443?type=ws&host=site.example&path=%2Fws#trojan-ws-cdn",
	"trojan://pass@1.2.3.4:443?sni=a.example&allowInsecure=1#trojan-insecure",
	"trojan://pass@1.2.3.4:443?security=tls&sni=a.example&fp=hellochrome_120&allowInsecure=1&mux=1&pinSHA256=8a1d5c3e9f0b7a6d4c2e1f0a9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0c#trojan-xray-fp",
	"vless://11111111-1111-1111-1111-111111111111@1.2.3.4:443?security=reality&sni=www.microsoft.com&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&fp=HelloFirefox_Auto&flow=xtls-rprx-vision#reality-xray-fp",
	"trojan://pass@1.2.3.4:443?sni=www.bing.com&pcs=8a1d5c3e9f0b7a6d4c2e1f0a9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0c#trojan-pin",
	// Hysteria 2: fingerprint, pin, port hopping, obfs without its password
	"hysteria2://pass@1.2.3.4:443?sni=www.bing.com&fp=chrome&alpn=h3&mport=20000-50000&obfs=salamander&obfs-password=x&pinSHA256=8a1d5c3e9f0b7a6d4c2e1f0a9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0c#hy2",
	"hy2://pass@1.2.3.4:443,20000-30000?insecure=1&sni=a.example#hy2-hop",
	"hysteria2://pass@1.2.3.4:443?sni=a.example&obfs=salamander#hy2-obfs-nopass",
	// Hysteria 1
	"hysteria://1.2.3.4:443?protocol=udp&auth=pass&peer=a.example&insecure=1&upmbps=50&downmbps=100&obfsParam=x#hysteria",
	// TUIC
	"tuic://11111111-1111-1111-1111-111111111111:pass@1.2.3.4:443?sni=a.example&congestion_control=bbr&udp_relay_mode=native&alpn=h3&fp=chrome#tuic",
	// AnyTLS, SOCKS, HTTP, NaiveProxy (with the TLS options it does not take)
	"anytls://pass@a.example:443?sni=a.example&insecure=1#anytls",
	"socks://dXNlcjpwYXNz@1.2.3.4:1080#socks",
	"https://user:pass@a.example:443#https",
	"naive+https://user:pass@a.example:443?fp=chrome&alpn=h2&insecure=1#naive",
	"naive+quic://user:pass@a.example:443#naive-quic",
}

const corpusClash = `proxies:
- {name: c-ss, type: ss, server: 1.2.3.4, port: 8388, cipher: AEAD_CHACHA20_POLY1305, password: pass, udp-over-tcp: true}
- {name: c-ss-obfs, type: ss, server: 1.2.3.4, port: 8388, cipher: aes-128-gcm, password: pass, plugin: obfs, plugin-opts: {mode: tls, host: a.example}}
- {name: c-vmess, type: vmess, server: 104.16.1.1, port: 443, uuid: 11111111-1111-1111-1111-111111111111, alterId: 0, cipher: auto, tls: true, client-fingerprint: chrome, network: ws, ws-opts: {path: /ws, headers: {Host: site.example}, max-early-data: 2048}}
- {name: c-vless-vision, type: vless, server: 1.2.3.4, port: 443, uuid: 11111111-1111-1111-1111-111111111111, tls: true, servername: a.example, flow: xtls-rprx-vision-udp443, client-fingerprint: chrome}
- {name: c-vless-reality, type: vless, server: 1.2.3.4, port: 443, uuid: 11111111-1111-1111-1111-111111111111, tls: true, servername: www.microsoft.com, flow: xtls-rprx-vision, reality-opts: {public-key: jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0, short-id: 6ba85179e30d4fc2}}
- {name: c-vless-hu, type: vless, server: 104.16.1.1, port: 443, uuid: 11111111-1111-1111-1111-111111111111, tls: true, network: ws, ws-opts: {path: /up, v2ray-http-upgrade: true, headers: {Host: site.example}}}
- {name: c-trojan, type: trojan, server: 1.2.3.4, port: 443, password: pass, sni: a.example, client-fingerprint: chrome, alpn: [h2, http/1.1]}
- {name: c-trojan-fp, type: trojan, server: 1.2.3.4, port: 443, password: pass, sni: a.example, client-fingerprint: HelloChrome_120}
- {name: c-trojan-grpc, type: trojan, server: a.example, port: 443, password: pass, network: grpc, grpc-opts: {grpc-service-name: svc}}
- {name: c-hy2, type: hysteria2, server: 1.2.3.4, port: 443, ports: 20000-50000, password: pass, sni: www.bing.com, client-fingerprint: chrome, fingerprint: 8a1d5c3e9f0b7a6d4c2e1f0a9b8c7d6e5f4a3b2c1d0e9f8a7b6c5d4e3f2a1b0c, obfs: salamander, obfs-password: x, up: 200 Mbps, down: 200 Mbps}
- {name: c-hy2-nopass, type: hysteria2, server: 1.2.3.4, port: 443, password: pass, sni: a.example, obfs: salamander}
- {name: c-hysteria, type: hysteria, server: 1.2.3.4, port: 443, auth-str: pass, sni: a.example, skip-cert-verify: true, up: 30 Mbps, down: 200 Mbps, obfs: x}
- {name: c-tuic, type: tuic, server: 1.2.3.4, port: 443, uuid: 11111111-1111-1111-1111-111111111111, password: pass, sni: a.example, congestion-controller: bbr, udp-relay-mode: native, reduce-rtt: true, disable-sni: true, client-fingerprint: chrome}
- {name: c-anytls, type: anytls, server: a.example, port: 443, password: pass, sni: a.example, client-fingerprint: chrome}
- {name: c-socks, type: socks5, server: 1.2.3.4, port: 1080, username: u, password: p, tls: true}
- {name: c-http, type: http, server: a.example, port: 443, username: u, password: p, tls: true, sni: a.example}
`

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestCorpusLoadsInCore(t *testing.T) {
	bin := singBox(t)
	var profiles []store.Profile
	add := func(n *link.Node) {
		// as saved: through JSON
		b, _ := json.Marshal(n.Outbound)
		var ob map[string]any
		json.Unmarshal(b, &ob)
		profiles = append(profiles, store.Profile{ID: int64(len(profiles) + 1), Name: n.Name, Type: n.Type(), Outbound: ob})
	}
	for _, l := range corpusLinks {
		n, err := link.Parse(l)
		if err != nil {
			t.Errorf("import %s: %v", l[:min(len(l), 60)], err)
			continue
		}
		add(n)
	}
	nodes, skipped, err := link.ParseContent(corpusClash)
	if err != nil || len(skipped) > 0 {
		t.Errorf("Clash import: %v, skipped %v", err, skipped)
	}
	for _, n := range nodes {
		add(n)
	}
	if t.Failed() {
		t.FailNow()
	}
	// what used to be refused, now put right
	byName := map[string]map[string]any{}
	for _, p := range profiles {
		byName[p.Name] = p.Outbound
	}
	tls := func(name string) map[string]any { m, _ := byName[name]["tls"].(map[string]any); return m }
	for _, name := range []string{"naive", "hy2", "tuic", "c-hy2", "c-tuic"} {
		if tls(name)["utls"] != nil {
			t.Errorf("%s keeps uTLS", name)
		}
	}
	if n := tls("naive"); n["insecure"] != nil || n["alpn"] != nil {
		t.Errorf("naive keeps TLS options it does not take: %v", n)
	}
	if byName["vision-udp443"]["flow"] != "xtls-rprx-vision" || byName["c-vless-vision"]["flow"] != "xtls-rprx-vision" {
		t.Errorf("flows: %v / %v", byName["vision-udp443"]["flow"], byName["c-vless-vision"]["flow"])
	}
	if byName["clash-name"]["method"] != "chacha20-ietf-poly1305" || byName["c-ss"]["method"] != "chacha20-ietf-poly1305" {
		t.Errorf("methods: %v / %v", byName["clash-name"]["method"], byName["c-ss"]["method"])
	}
	if byName["hy2-obfs-nopass"]["obfs"] != nil || byName["c-hy2-nopass"]["obfs"] != nil {
		t.Error("an obfs without its password is kept")
	}
	if byName["c-socks"]["tls"] != nil {
		t.Error("socks5 got TLS options")
	}
	for _, name := range []string{"trojan-xray-fp", "c-trojan-fp"} {
		if u, _ := tls(name)["utls"].(map[string]any); u["fingerprint"] != "chrome" {
			t.Errorf("%s: fingerprint %v", name, u)
		}
	}
	if u, _ := tls("reality-xray-fp")["utls"].(map[string]any); u["fingerprint"] != "firefox" {
		t.Errorf("reality: fingerprint %v", u)
	}
	if tls("c-hy2")["insecure"] != true || tls("trojan-pin")["insecure"] != true {
		t.Error("a pinned certificate is still checked")
	}

	// all of them in one config, loaded by the core
	s := store.DefaultSettings()
	s.RouteMode = "global"
	test, err := BuildTest(s, profiles, nil, nil, "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, test)

	// nodes saved by an older version, with what the core refuses: the
	// config made from them loads
	old := []store.Profile{
		{ID: 1, Name: "old-naive", Type: "naive", Outbound: map[string]any{"type": "naive", "server": "a.example", "server_port": 443, "username": "u", "password": "p",
			"tls": map[string]any{"enabled": true, "server_name": "a.example", "insecure": true, "alpn": []any{"h2"}, "utls": map[string]any{"enabled": true, "fingerprint": "chrome"}}}},
		{ID: 2, Name: "old-hy2", Type: "hysteria2", Outbound: map[string]any{"type": "hysteria2", "server": "1.2.3.4", "server_port": 443, "password": "p",
			"obfs": map[string]any{"type": "salamander", "password": ""}, "tls": map[string]any{"enabled": true, "server_name": "a.example", "utls": map[string]any{"enabled": true, "fingerprint": "chrome"}}}},
		{ID: 3, Name: "old-vless", Type: "vless", Outbound: map[string]any{"type": "vless", "server": "1.2.3.4", "server_port": 443, "uuid": "11111111-1111-1111-1111-111111111111",
			"flow": "xtls-rprx-vision-udp443", "tls": map[string]any{"enabled": true, "server_name": "a.example"}}},
		{ID: 4, Name: "old-ss", Type: "shadowsocks", Outbound: map[string]any{"type": "shadowsocks", "server": "1.2.3.4", "server_port": 8388, "method": "AEAD_AES_128_GCM", "password": "p"}},
		{ID: 5, Name: "old-trojan", Type: "trojan", Outbound: map[string]any{"type": "trojan", "server": "1.2.3.4", "server_port": 443, "password": "p",
			"tls": map[string]any{"enabled": true, "server_name": "a.example", "utls": map[string]any{"enabled": true, "fingerprint": "hellochrome_120"}}}},
		{ID: 6, Name: "old-sing-box", Type: "vless", Outbound: map[string]any{"type": "vless", "server": "a.example", "server_port": 443, "uuid": "11111111-1111-1111-1111-111111111111",
			"flow": "xtls-rprx-vision", "domain_resolver": "local", "transport": map[string]any{}, "tls": map[string]any{"enabled": true, "server_name": "a.example"}}},
	}
	test, err = BuildTest(s, old, nil, nil, "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, test)
	cfg, err := Build(Input{Settings: s, Node: &old[0], Nodes: old[1:], SkipMissingRuleSets: true})
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, cfg)
	if !strings.Contains(old[3].Outbound["method"].(string), "AEAD") {
		t.Error("the saved node was changed")
	}
}

// An unknown Shadowsocks method or a Hysteria that is not over UDP is
// refused when importing, with the reason, not when the core starts.
func TestImportRefusesWhatTheCoreLacks(t *testing.T) {
	for _, l := range []string{
		"ss://bf-cfb:pass@1.2.3.4:8388#bf",
		"hysteria://1.2.3.4:443?protocol=faketcp&auth=x&upmbps=10&downmbps=10#faketcp",
	} {
		if _, err := link.Parse(l); err == nil {
			t.Errorf("%s imported", l)
		}
	}
	nodes, skipped, _ := link.ParseContent(`proxies:
- {name: v4, type: tuic, server: 1.2.3.4, port: 443, token: x}
- {name: bf, type: ss, server: 1.2.3.4, port: 8388, cipher: bf-cfb, password: p}
- {name: ft, type: hysteria, server: 1.2.3.4, port: 443, auth-str: x, protocol: wechat-video}
`)
	if len(nodes) != 0 || len(skipped) != 3 {
		t.Errorf("imported %d, skipped %v", len(nodes), skipped)
	}
}
