//go:build e2e

package link

// The same check as vless_core_test.go for every other protocol: whatever
// the parser accepts, the bundled sing-box must accept too (`sing-box check`
// on the outbound, as it would be given to the core). The shapes are the
// ones clients, panels and subscription converters write, including the
// ones known to differ between Xray, mihomo and sing-box.
//
//	go test -tags e2e ./internal/link -run ProtocolsAgainstCore -v

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func coreCheck(t *testing.T, core, dir, name string, ob map[string]any) string {
	ob = ForCore(ob)
	ob["tag"] = "t"
	b, _ := json.Marshal(map[string]any{"log": map[string]any{"disabled": true}, "outbounds": []any{ob}})
	f := filepath.Join(dir, strings.NewReplacer(" ", "_", "/", "_", ":", "_").Replace(name)+".json")
	os.WriteFile(f, b, 0o600)
	out, err := exec.Command(core, "check", "-c", f).CombinedOutput()
	if err == nil {
		return ""
	}
	line := strings.TrimSpace(string(out))
	if i := strings.LastIndex(line, "\n"); i >= 0 {
		line = line[i+1:]
	}
	return line + "\n    " + string(b)
}

func TestProtocolsAgainstCore(t *testing.T) {
	core, _ := filepath.Abs("../../build/bin/core/NextBoxCore.exe")
	if _, err := os.Stat(core); err != nil {
		t.Skip("no sing-box at " + core)
	}
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	raw := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	const id = "b831381d-6324-4d53-ad4f-8cda48b30811"
	vmess := func(extra string) string {
		return "vmess://" + b64(`{"v":"2","ps":"a","add":"example.com","port":"443","id":"`+id+`","aid":"0"`+extra+`}`)
	}
	links := map[string]string{
		// ---- VMess
		"vmess tcp":         vmess(`,"net":"tcp","type":"none","tls":""`),
		"vmess scy auto":    vmess(`,"scy":"auto","net":"tcp"`),
		"vmess scy none":    vmess(`,"scy":"none","net":"tcp"`),
		"vmess scy zero":    vmess(`,"scy":"zero","net":"tcp"`),
		"vmess scy aes":     vmess(`,"scy":"aes-128-gcm","net":"tcp"`),
		"vmess scy chacha":  vmess(`,"scy":"chacha20-poly1305","net":"tcp"`),
		"vmess scy cfb":     vmess(`,"scy":"aes-128-cfb","net":"tcp"`),
		"vmess scy unknown": vmess(`,"scy":"sm4-gcm","net":"tcp"`),
		"vmess alterId":     "vmess://" + b64(`{"v":"2","ps":"a","add":"example.com","port":443,"id":"`+id+`","aid":64,"net":"tcp"}`),
		"vmess ws tls":      vmess(`,"net":"ws","host":"example.com","path":"/ws?ed=2048","tls":"tls","sni":"example.com","alpn":"http/1.1","fp":"chrome"`),
		"vmess grpc":        vmess(`,"net":"grpc","path":"svc","type":"gun","tls":"tls"`),
		"vmess grpc multi":  vmess(`,"net":"grpc","path":"svc","type":"multi","tls":"tls"`),
		"vmess h2":          vmess(`,"net":"h2","host":"example.com","path":"/h2","tls":"tls"`),
		"vmess tcp http":    vmess(`,"net":"tcp","type":"http","host":"example.com","path":"/"`),
		"vmess httpupgrade": vmess(`,"net":"httpupgrade","host":"example.com","path":"/up","tls":"tls"`),
		"vmess quic":        vmess(`,"net":"quic","type":"none","host":"none","tls":"tls"`),
		"vmess kcp":         vmess(`,"net":"kcp","type":"wechat-video","path":"seed"`),
		"vmess xhttp":       vmess(`,"net":"xhttp","path":"/x","tls":"tls"`),
		"vmess reality":     vmess(`,"net":"tcp","tls":"reality","sni":"www.example.com","pbk":"jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0","sid":"01","fp":"chrome"`),
		"vmess url form":    "vmess://" + id + "@example.com:443?encryption=auto&security=tls&type=ws&path=%2F#a",
		"vmess fp random":   vmess(`,"net":"tcp","tls":"tls","fp":"random"`),
		// ---- Trojan
		"trojan":              "trojan://pass@example.com:443#a",
		"trojan sni insecure": "trojan://pass@203.0.113.1:443?sni=example.com&allowInsecure=1&peer=example.com#a",
		"trojan ws":           "trojan://pass@example.com:443?type=ws&host=example.com&path=%2Fws&security=tls#a",
		"trojan grpc":         "trojan://pass@example.com:443?type=grpc&serviceName=svc&security=tls#a",
		"trojan no tls":       "trojan://pass@example.com:80?security=none&type=ws&path=%2F#a",
		"trojan reality":      "trojan://pass@203.0.113.1:443?security=reality&sni=www.example.com&pbk=jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0&sid=01&fp=chrome#a",
		"trojan flow":         "trojan://pass@example.com:443?flow=xtls-rprx-direct&security=xtls#a",
		"trojan xhttp":        "trojan://pass@example.com:443?type=xhttp&path=%2Fx#a",
		"trojan fp":           "trojan://pass@example.com:443?fp=firefox&alpn=h2%2Chttp%2F1.1#a",
		"trojan-go ws":        "trojan-go://pass@example.com:443?type=ws&host=example.com&path=%2Fws&encryption=ss%3Baes-128-gcm%3Apw#a",
		"trojan pw special":   "trojan://p%40ss%3Aword@example.com:443#a",
		// ---- Shadowsocks
		"ss sip002":            "ss://" + raw("aes-128-gcm:pass") + "@203.0.113.1:8388#a",
		"ss legacy":            "ss://" + b64("aes-256-gcm:pass@203.0.113.1:8388") + "#a",
		"ss chacha":            "ss://" + raw("chacha20-ietf-poly1305:pass") + "@203.0.113.1:8388#a",
		"ss xchacha":           "ss://" + raw("xchacha20-ietf-poly1305:pass") + "@203.0.113.1:8388#a",
		"ss 2022-128":          "ss://2022-blake3-aes-128-gcm:MTIzNDU2Nzg5MDEyMzQ1Ng%3D%3D@203.0.113.1:8388#a",
		"ss 2022-256":          "ss://2022-blake3-aes-256-gcm:MTIzNDU2Nzg5MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTI%3D@203.0.113.1:8388#a",
		"ss 2022 chacha":       "ss://2022-blake3-chacha20-poly1305:MTIzNDU2Nzg5MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTI%3D@203.0.113.1:8388#a",
		"ss 2022 multi-user":   "ss://2022-blake3-aes-128-gcm:MTIzNDU2Nzg5MDEyMzQ1Ng%3D%3D%3AMTIzNDU2Nzg5MDEyMzQ1Ng%3D%3D@203.0.113.1:8388#a",
		"ss 2022 bad key":      "ss://2022-blake3-aes-128-gcm:short@203.0.113.1:8388#a",
		"ss aes-256-cfb":       "ss://" + raw("aes-256-cfb:pass") + "@203.0.113.1:8388#a",
		"ss aes-128-ctr":       "ss://" + raw("aes-128-ctr:pass") + "@203.0.113.1:8388#a",
		"ss rc4-md5":           "ss://" + raw("rc4-md5:pass") + "@203.0.113.1:8388#a",
		"ss chacha20-ietf":     "ss://" + raw("chacha20-ietf:pass") + "@203.0.113.1:8388#a",
		"ss chacha20":          "ss://" + raw("chacha20:pass") + "@203.0.113.1:8388#a",
		"ss salsa20":           "ss://" + raw("salsa20:pass") + "@203.0.113.1:8388#a",
		"ss none":              "ss://" + raw("none:pass") + "@203.0.113.1:8388#a",
		"ss plain":             "ss://" + raw("plain:pass") + "@203.0.113.1:8388#a",
		"ss aes-128-gcm caps":  "ss://" + raw("AES-128-GCM:pass") + "@203.0.113.1:8388#a",
		"ss aead name":         "ss://" + raw("AEAD_CHACHA20_POLY1305:pass") + "@203.0.113.1:8388#a",
		"ss obfs http":         "ss://" + raw("aes-128-gcm:pass") + "@203.0.113.1:8388?plugin=obfs-local%3Bobfs%3Dhttp%3Bobfs-host%3Da.example#a",
		"ss obfs tls":          "ss://" + raw("aes-128-gcm:pass") + "@203.0.113.1:8388?plugin=simple-obfs%3Bobfs%3Dtls%3Bobfs-host%3Da.example#a",
		"ss v2ray-plugin":      "ss://" + raw("aes-128-gcm:pass") + "@203.0.113.1:8388?plugin=v2ray-plugin%3Btls%3Bhost%3Da.example%3Bpath%3D%2Fws#a",
		"ss v2ray-plugin quic": "ss://" + raw("aes-128-gcm:pass") + "@203.0.113.1:8388?plugin=v2ray-plugin%3Bmode%3Dquic%3Bhost%3Da.example#a",
		"ss xray-plugin":       "ss://" + raw("aes-128-gcm:pass") + "@203.0.113.1:8388?plugin=xray-plugin%3Bmode%3Dgrpc%3Btls%3Bhost%3Da.example#a",
		"ss shadow-tls":        "ss://" + raw("aes-128-gcm:pass") + "@203.0.113.1:8388?shadow-tls=" + raw(`{"version":"3","host":"a.example","password":"p"}`) + "#a",
		"ss unknown plugin":    "ss://" + raw("aes-128-gcm:pass") + "@203.0.113.1:8388?plugin=kcptun%3Bkey%3Dx#a",
		"ss uot":               "ss://" + raw("aes-128-gcm:pass") + "@203.0.113.1:8388?uot=1#a",
		"ssr":                  "ssr://" + raw("203.0.113.1:8388:auth_aes128_md5:aes-256-cfb:tls1.2_ticket_auth:"+raw("pass")+"/?remarks="+raw("a")),
		// ---- Hysteria 2
		"hy2":              "hysteria2://pass@example.com:443?sni=example.com#a",
		"hy2 short scheme": "hy2://pass@example.com:443#a",
		"hy2 user:pass":    "hysteria2://user:pass@example.com:443#a",
		"hy2 obfs":         "hysteria2://pass@example.com:443?obfs=salamander&obfs-password=x&insecure=1#a",
		"hy2 obfs no pw":   "hysteria2://pass@example.com:443?obfs=salamander#a",
		"hy2 obfs none":    "hysteria2://pass@example.com:443?obfs=none#a",
		"hy2 obfs unknown": "hysteria2://pass@example.com:443?obfs=gecko&obfs-password=x#a",
		"hy2 mport":        "hysteria2://pass@example.com:443?mport=20000-30000#a",
		"hy2 port list":    "hysteria2://pass@example.com:443,20000-30000?sni=example.com#a",
		"hy2 pin":          "hysteria2://pass@example.com:443?pinSHA256=BA:88:45:17:A1:0B:E4:3D:1F:6C:9A:2E:5F:74:C0:8D:33:71:E9:44:0A:B6:52:D8:19:7F:63:CE:20:95:AB:04#a",
		"hy2 up down":      "hysteria2://pass@example.com:443?upmbps=50&downmbps=200#a",
		"hy2 alpn":         "hysteria2://pass@example.com:443?alpn=h3#a",
		"hy2 no password":  "hysteria2://example.com:443#a",
		// ---- Hysteria 1
		"hy1":           "hysteria://example.com:443?protocol=udp&auth=x&peer=example.com&upmbps=10&downmbps=50&alpn=h3#a",
		"hy1 no speeds": "hysteria://example.com:443?auth=x#a",
		"hy1 obfs":      "hysteria://example.com:443?auth=x&upmbps=10&downmbps=50&obfs=xplus&obfsParam=secret#a",
		"hy1 wechat":    "hysteria://example.com:443?protocol=wechat-video&auth=x&upmbps=10&downmbps=50#a",
		// ---- TUIC
		"tuic":               "tuic://" + id + ":pass@example.com:443?congestion_control=bbr&udp_relay_mode=native&alpn=h3&sni=example.com#a",
		"tuic quic relay":    "tuic://" + id + ":pass@example.com:443?udp_relay_mode=quic&allow_insecure=1#a",
		"tuic cc unknown":    "tuic://" + id + ":pass@example.com:443?congestion_control=brutal#a",
		"tuic relay unknown": "tuic://" + id + ":pass@example.com:443?udp_relay_mode=datagram#a",
		"tuic disable sni":   "tuic://" + id + ":pass@203.0.113.1:443?disable_sni=1&allow_insecure=1#a",
		"tuic no password":   "tuic://" + id + "@example.com:443#a",
		// ---- AnyTLS, Naive, SOCKS, HTTP, Mieru
		"anytls":              "anytls://pass@example.com:443?sni=example.com&insecure=1#a",
		"anytls fp":           "anytls://pass@example.com:443?fp=chrome&alpn=h2#a",
		"naive https":         "naive+https://user:pass@example.com:443?padding=true#a",
		"naive quic":          "naive+quic://user:pass@example.com:443#a",
		"naive extra headers": "naive+https://user:pass@example.com:443?extra-headers=X-A%3A1#a",
		"socks5":              "socks5://user:pass@203.0.113.1:1080#a",
		"socks5 b64":          "socks://" + raw("user:pass") + "@203.0.113.1:1080#a",
		"socks4":              "socks4://203.0.113.1:1080#a",
		"socks4a":             "socks4a://user@203.0.113.1:1080#a",
		"http":                "http://user:pass@203.0.113.1:8080#a",
		"https":               "https://user:pass@example.com:443#a",
		"mieru":               "mierus://user:pass@203.0.113.1?profile=default&port=2999&protocol=TCP#a",
		"wireguard":           "wireguard://cHJpdmF0ZWtleXByaXZhdGVrZXlwcml2YXRla2V5MTI%3D@203.0.113.1:51820?publickey=cHVibGlja2V5cHVibGlja2V5cHVibGlja2V5cHVibGk%3D&address=10.0.0.2%2F32#a",
		"ssh":                 "ssh://user:pass@203.0.113.1:22#a",
		"snell":               "snell://pass@203.0.113.1:6160?version=4&obfs=http#a",
		"juicity":             "juicity://" + id + ":pass@example.com:443?congestion_control=bbr#a",
	}
	names := make([]string, 0, len(links))
	for n := range links {
		names = append(names, n)
	}
	sort.Strings(names)
	dir := t.TempDir()
	for _, name := range names {
		n, err := Parse(links[name])
		if err != nil {
			t.Logf("%-22s refused: %v", name, err)
			continue
		}
		if bad := coreCheck(t, core, dir, name, n.Outbound); bad != "" {
			t.Errorf("%-22s accepted by the parser, refused by sing-box: %s", name, bad)
			continue
		}
		t.Logf("%-22s ok", name)
	}
}
