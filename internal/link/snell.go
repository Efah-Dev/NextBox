package link

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"nextbox/internal/i18n"
)

// Snell nodes. sing-box (1.14+) has a Snell client of version 4, which also
// talks to v5 servers (v5 without its QUIC mode is the v4 protocol), and of
// version 6. Snell has no share link: nodes come from Clash subscriptions
// (type: snell) and from Surge style lines ("name = snell, host, port,
// psk=…, version=6").

// snellVersion maps a Snell version as written in a subscription to the one
// sing-box speaks.
func snellVersion(v int) (int, error) {
	switch v {
	case 0, 4, 5:
		// no version: Surge and current servers default to v4 or newer
		return 4, nil
	case 6:
		return 6, nil
	default:
		return 0, fmt.Errorf(i18n.T("不支持 Snell v%d（支持 v4、v5、v6）"), v)
	}
}

// clashSnell fills ob from a Clash snell proxy.
func clashSnell(p cmap, ob map[string]any) error {
	version, err := snellVersion(p.i("version"))
	if err != nil {
		return err
	}
	ob["type"] = "snell"
	ob["version"] = version
	ob["psk"] = p.s("psk")
	if version == 4 {
		o := p.m("obfs-opts")
		if mode := o.s("mode"); mode != "" && mode != "none" {
			ob["obfs_mode"] = mode
			if h := o.s("host"); h != "" {
				ob["obfs_host"] = h
			}
		}
	}
	if p.b("reuse") {
		ob["reuse"] = true
	}
	return nil
}

// surgeSnellLine matches "name = snell, host, port, key=value, …".
var surgeSnellLine = regexp.MustCompile(`^(.+?)\s*=\s*snell\s*,(.*)$`)

// isSurgeSnell reports whether line is a Surge style Snell proxy.
func isSurgeSnell(line string) bool { return surgeSnellLine.MatchString(line) }

// hasSurgeSnell reports whether text holds a Surge style Snell proxy line.
func hasSurgeSnell(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if isSurgeSnell(strings.TrimSpace(line)) {
			return true
		}
	}
	return false
}

// parseSurgeSnell reads a Surge style Snell proxy line.
func parseSurgeSnell(line string) (*Node, error) {
	m := surgeSnellLine.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return nil, errors.New(i18n.T("无法识别的链接"))
	}
	parts := strings.Split(m[2], ",")
	if len(parts) < 2 {
		return nil, errors.New(i18n.T("缺少服务器信息"))
	}
	server := strings.TrimSpace(parts[0])
	port, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if server == "" || err != nil || port <= 0 || port > 65535 {
		return nil, errors.New(i18n.T("缺少服务器信息"))
	}
	kv := map[string]string{}
	for _, f := range parts[2:] {
		if k, v, ok := strings.Cut(f, "="); ok {
			kv[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	v, _ := strconv.Atoi(kv["version"])
	version, err := snellVersion(v)
	if err != nil {
		return nil, err
	}
	ob := map[string]any{"type": "snell", "server": server, "server_port": port, "version": version, "psk": kv["psk"]}
	if version == 4 {
		if mode := kv["obfs"]; mode != "" && mode != "none" && mode != "off" {
			ob["obfs_mode"] = mode
			if h := kv["obfs-host"]; h != "" {
				ob["obfs_host"] = h
			}
		}
	}
	if kv["reuse"] == "true" {
		ob["reuse"] = true
	}
	if ob["psk"] == "" {
		return nil, errors.New(i18n.T("缺少 psk"))
	}
	return &Node{Name: strings.TrimSpace(m[1]), Outbound: ob}, nil
}
