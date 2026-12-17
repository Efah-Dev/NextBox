package link

import (
	"encoding/base64"
	"fmt"
	"strings"

	"nextbox/internal/i18n"
)

// What the bundled sing-box refuses although other cores take it, found by
// running every share-link shape through `sing-box check`
// (protocols_core_test.go). A node with one of these would be imported and
// then stop the core from starting, or never connect: it is refused when it
// is imported, with the reason, or put right where that loses nothing.

// noCore names the protocols of links that are known and that sing-box has
// no outbound for: the message says so, instead of "unknown link".
var noCore = map[string]string{
	"ssr":       "ShadowsocksR",
	"juicity":   "Juicity",
	"snell":     "Snell",
	"ssh":       "SSH",
	"wireguard": "WireGuard",
	"wg":        "WireGuard",
	"brook":     "Brook",
}

func errNoCore(name string) error {
	return fmt.Errorf(i18n.T("%s 协议不能从链接导入（sing-box 内核不支持，或需要用别的方式添加）"), name)
}

// checkSSPlugin: sing-box has the two SIP003 plugins built in, obfs-local
// and v2ray-plugin, and of the second only the WebSocket mode.
func checkSSPlugin(name, opts string) error {
	switch name {
	case "obfs-local":
		return nil
	case "v2ray-plugin":
		for _, o := range strings.Split(opts, ";") {
			if k, v, _ := strings.Cut(strings.TrimSpace(o), "="); k == "mode" && v != "" && v != "websocket" {
				return fmt.Errorf(i18n.T("不支持的 ss 插件 %s"), "v2ray-plugin mode="+v)
			}
		}
		return nil
	}
	return fmt.Errorf(i18n.T("不支持的 ss 插件 %s"), name)
}

// checkSS2022: the password of a Shadowsocks 2022 method is its key (or
// several, "server:user"), each the Base64 of exactly as many bytes as the
// method's key has. Anything else stops the core.
func checkSS2022(method, password string) error {
	if !strings.HasPrefix(method, "2022-") {
		return nil
	}
	size := 32
	if strings.Contains(method, "aes-128") {
		size = 16
	}
	for _, part := range strings.Split(password, ":") {
		key, err := base64.StdEncoding.DecodeString(part)
		if err != nil || len(key) != size {
			return fmt.Errorf(i18n.T("Shadowsocks 2022（%s）的密码应为 %d 字节密钥的 Base64"), method, size)
		}
	}
	return nil
}

// vmessSecurity are the ciphers sing-box's VMess knows; "auto" lets the
// client choose, which every server accepts.
var vmessSecurity = map[string]bool{"auto": true, "none": true, "zero": true, "aes-128-gcm": true, "chacha20-poly1305": true, "aes-128-ctr": true}

// tuicCongestion are the congestion controls of sing-box's TUIC (the choice
// is the client's own: the server does not care).
var tuicCongestion = map[string]bool{"cubic": true, "new_reno": true, "bbr": true}

// coreLimits puts right, in the copy ForCore makes, what can be put right
// without changing what the node does.
func coreLimits(typ string, ob map[string]any, edit func() map[string]any) {
	switch typ {
	case "vmess":
		if s, _ := ob["security"].(string); s != "" && !vmessSecurity[strings.ToLower(s)] {
			edit()["security"] = "auto"
		}
	case "tuic":
		if c, has := ob["congestion_control"].(string); has && !tuicCongestion[c] {
			if n := strings.ReplaceAll(strings.ToLower(c), "-", "_"); tuicCongestion[n] {
				edit()["congestion_control"] = n // "new-reno", "BBR"
			} else {
				delete(edit(), "congestion_control")
			}
		}
	}
}
