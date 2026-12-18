//go:build e2e

package link

// Every VLESS link the parser accepts must be one the bundled sing-box
// accepts too: `sing-box check` on the outbound it makes. The links are the
// shapes panels and clients write (3x-ui, v2rayN, Xray's own share format).
//
//	go test -tags e2e ./internal/link -run VLESSAgainstCore -v

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVLESSAgainstCore(t *testing.T) {
	core, _ := filepath.Abs("../../build/bin/core/NextBoxCore.exe")
	if _, err := os.Stat(core); err != nil {
		t.Skip("no sing-box at " + core)
	}
	const id = "b831381d-6324-4d53-ad4f-8cda48b30811"
	const pbk = "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0"
	links := map[string]string{
		"plain": "vless://" + id + "@203.0.113.1:443?encryption=none&security=none&type=tcp#a",
		// VLESS encryption (NextBox-core): a key made by `xray vlessenc` for these tests
		"encryption":      "vless://" + id + "@203.0.113.1:443?encryption=mlkem768x25519plus.native.0rtt.f6Un7ZMI5AubhgzlXUFCBr22qRLjMgWyEafCuBicdm8&security=none&type=tcp#a",
		"encryption flow": "vless://" + id + "@203.0.113.1:443?encryption=mlkem768x25519plus.random.1rtt.100-111-1111.f6Un7ZMI5AubhgzlXUFCBr22qRLjMgWyEafCuBicdm8&flow=xtls-rprx-vision&security=none&type=tcp#a",
		"tls vision":      "vless://" + id + "@example.com:443?encryption=none&flow=xtls-rprx-vision&security=tls&sni=example.com&fp=chrome&type=tcp&headerType=none#a",
		"vision udp443":   "vless://" + id + "@example.com:443?flow=xtls-rprx-vision-udp443&security=tls&sni=example.com&fp=chrome#a",
		"reality":         "vless://" + id + "@203.0.113.1:443?encryption=none&flow=xtls-rprx-vision&security=reality&sni=www.example.com&fp=chrome&pbk=" + pbk + "&sid=0123456789abcdef&spx=%2F&type=tcp#a",
		"reality no fp":   "vless://" + id + "@203.0.113.1:443?security=reality&sni=www.example.com&pbk=" + pbk + "&sid=01#a",
		"reality no sid":  "vless://" + id + "@203.0.113.1:443?security=reality&sni=www.example.com&pbk=" + pbk + "&fp=firefox#a",
		"reality pqv":     "vless://" + id + "@203.0.113.1:443?security=reality&sni=www.example.com&pbk=" + pbk + "&sid=01&pqv=AAAA&fp=chrome#a",
		"reality grpc":    "vless://" + id + "@203.0.113.1:443?security=reality&sni=www.example.com&pbk=" + pbk + "&sid=01&type=grpc&serviceName=svc&mode=gun&fp=chrome#a",
		"reality odd sid": "vless://" + id + "@203.0.113.1:443?security=reality&sni=www.example.com&pbk=" + pbk + "&sid=abc&fp=chrome#a",
		"ws tls":          "vless://" + id + "@example.com:443?encryption=none&security=tls&sni=example.com&type=ws&host=example.com&path=%2Fws%3Fed%3D2048&alpn=http%2F1.1#a",
		"ws no tls":       "vless://" + id + "@example.com:80?encryption=none&security=none&type=ws&host=example.com&path=%2F#a",
		"grpc multi":      "vless://" + id + "@example.com:443?security=tls&type=grpc&serviceName=svc&mode=multi&authority=example.com#a",
		"httpupgrade":     "vless://" + id + "@example.com:443?security=tls&type=httpupgrade&host=example.com&path=%2Fup#a",
		"h2":              "vless://" + id + "@example.com:443?security=tls&type=h2&host=example.com&path=%2Fh2#a",
		"http":            "vless://" + id + "@example.com:443?security=tls&type=http&host=example.com&path=%2Fh2#a",
		"tcp http header": "vless://" + id + "@example.com:80?security=none&type=tcp&headerType=http&host=example.com&path=%2F#a",
		"quic":            "vless://" + id + "@example.com:443?security=tls&type=quic&quicSecurity=none&headerType=none#a",
		"fp random":       "vless://" + id + "@example.com:443?security=tls&fp=random#a",
		"fp randomized":   "vless://" + id + "@example.com:443?security=tls&fp=randomized#a",
		"fp safari":       "vless://" + id + "@example.com:443?security=tls&fp=safari#a",
		"fp ios":          "vless://" + id + "@example.com:443?security=tls&fp=ios#a",
		"fp edge":         "vless://" + id + "@example.com:443?security=tls&fp=edge#a",
		"fp qq":           "vless://" + id + "@example.com:443?security=tls&fp=qq#a",
		"fp 360":          "vless://" + id + "@example.com:443?security=tls&fp=360#a",
		"fp android":      "vless://" + id + "@example.com:443?security=tls&fp=android#a",
		"fp unsafe":       "vless://" + id + "@example.com:443?security=tls&fp=unsafe#a",
		"fp hellogolang":  "vless://" + id + "@example.com:443?security=tls&fp=hellogolang#a",
		"alpn h3":         "vless://" + id + "@example.com:443?security=tls&alpn=h3%2Ch2%2Chttp%2F1.1#a",
		"insecure":        "vless://" + id + "@203.0.113.1:443?security=tls&allowInsecure=1&sni=example.com#a",
		"xtls legacy":     "vless://" + id + "@example.com:443?security=xtls&flow=xtls-rprx-direct#a",
		"splice":          "vless://" + id + "@example.com:443?security=tls&flow=xtls-rprx-splice#a",
		"pe none":         "vless://" + id + "@example.com:443?security=tls&packetEncoding=none#a",
		"pe packet":       "vless://" + id + "@example.com:443?security=tls&packetEncoding=packet#a",
		"pe packetaddr":   "vless://" + id + "@example.com:443?security=tls&packetEncoding=packetaddr#a",
		"ipv6":            "vless://" + id + "@[2001:db8::1]:443?security=tls&sni=example.com#a",
		"ech":             "vless://" + id + "@example.com:443?security=tls&ech=AEX%2BDQBBFAAgACCm#a",
		"mux":             "vless://" + id + "@example.com:443?security=tls&type=ws&path=%2F&mux=1#a",
		"ws vision":       "vless://" + id + "@example.com:443?security=tls&type=ws&path=%2F&flow=xtls-rprx-vision#a",
		"uppercase":       "VLESS://" + id + "@example.com:443?SECURITY=tls&TYPE=ws#a",
		"security TLS":    "vless://" + id + "@example.com:443?security=TLS&type=WS&path=%2F#a",
		"bad encryption":  "vless://" + id + "@example.com:443?encryption=mlkem768x25519plus.native.0rtt.abc&security=tls#a",
		"xhttp":           "vless://" + id + "@example.com:443?security=tls&type=xhttp&path=%2Fx&mode=auto#a",
		"splithttp":       "vless://" + id + "@example.com:443?security=tls&type=splithttp&path=%2Fx#a",
		"kcp":             "vless://" + id + "@example.com:443?type=kcp&headerType=wechat-video&seed=abc#a",
	}
	dir := t.TempDir()
	for name, raw := range links {
		n, err := Parse(raw)
		if err != nil {
			t.Logf("%-16s refused by the parser: %v", name, err)
			continue
		}
		ob := ForCore(n.Outbound)
		ob["tag"] = "t"
		b, _ := json.Marshal(map[string]any{"log": map[string]any{"disabled": true}, "outbounds": []any{ob}})
		f := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".json")
		os.WriteFile(f, b, 0o600)
		out, err := exec.Command(core, "check", "-c", f).CombinedOutput()
		if err != nil {
			line := strings.TrimSpace(string(out))
			if i := strings.LastIndex(line, "\n"); i >= 0 {
				line = line[i+1:]
			}
			t.Errorf("%-16s accepted by the parser, refused by sing-box: %s\n    %s", name, line, b)
			continue
		}
		t.Logf("%-16s ok", name)
	}
}
