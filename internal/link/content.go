package link

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"nextbox/internal/i18n"
	"slices"
	"strconv"
	"strings"
)

// supportedOutbounds lists outbound types accepted from sing-box JSON imports.
var supportedOutbounds = map[string]bool{
	"shadowsocks": true, "vmess": true, "vless": true, "trojan": true,
	"hysteria": true, "hysteria2": true, "tuic": true, "anytls": true,
	"socks": true, "http": true, "wireguard": true, "ssh": true, "shadowtls": true,
	"naive": true, "snell": true,
	"mieru": true, "juicity": true, "trusttunnel": true,
	"masque-client": true, "openvpn-client": true,
}

// ParseContent parses a subscription body or pasted text. It understands
// plain/base64 link lists, Clash YAML and sing-box JSON. It returns the nodes
// it could read and, for each skipped entry, why it was skipped.
func ParseContent(text string) ([]*Node, []string, error) {
	text = strings.TrimSpace(strings.TrimPrefix(text, string(rune(0xFEFF)))) // strip UTF-8 BOM
	if text == "" {
		return nil, nil, errors.New(i18n.T("内容为空"))
	}
	// an OpenVPN client profile (the text of a .ovpn file) is one node
	if LooksLikeOVPN(text) {
		o, err := ParseOVPN(text)
		if err != nil {
			return nil, nil, err
		}
		if len(o.Files) > 0 {
			return nil, nil, fmt.Errorf(i18n.T("OpenVPN 配置引用了外部文件（%s），请把它们的内容写进配置文件再导入"), strings.Join(o.Files, "、"))
		}
		o.Node.Name = ovpnName(o.Node)
		return []*Node{o.Node}, nil, nil
	}
	// a WireGuard or AmneziaWG configuration file is one node as well
	if LooksLikeWGConf(text) {
		n, err := ParseWGConf(text)
		if err != nil {
			return nil, nil, err
		}
		return []*Node{n}, nil, nil
	}
	if strings.HasPrefix(text, "{") {
		nodes, skipped, err := parseSingBoxJSON(text)
		if err == nil && len(nodes) > 0 {
			return nodes, skipped, nil
		}
		// a sing-box configuration none of whose nodes can be used: say why
		// (it used to go on and end as "无法识别的订阅内容")
		if len(skipped) > 0 {
			return nil, skipped, errors.New(i18n.T("没有找到可用的节点。") + skipped[0])
		}
		// one sing-box outbound pasted on its own
		if n, ok, err := singOutbound(text); err != nil {
			return nil, nil, err
		} else if ok {
			return []*Node{n}, nil, nil
		}
	}
	// a Clash config is never read as share links: its own errors are the
	// useful ones ("mixed-port: 7890" is not an unsupported link)
	if looksClash(text) {
		return parseClash(text)
	}
	if !strings.Contains(text, "://") && !hasSurgeSnell(text) {
		decoded, err := decodeBase64(text)
		if err != nil {
			return nil, nil, errors.New(i18n.T("无法识别的订阅内容"))
		}
		text = strings.TrimSpace(strings.TrimPrefix(decoded, string(rune(0xFEFF))))
		if looksClash(text) {
			return parseClash(text)
		}
	}
	var nodes []*Node
	var skipped []string
	surge := hasSurgeSnell(text)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		if surge && !strings.Contains(line, "://") && !isSurgeSnell(line) {
			continue // the rest of a Surge config ([General], rules)
		}
		var n *Node
		var err error
		if isSurgeSnell(line) {
			n, err = parseSurgeSnell(line)
		} else {
			n, err = Parse(line)
		}
		if err != nil {
			skipped = append(skipped, linkLabel(line)+"："+err.Error())
			continue
		}
		nodes = append(nodes, n)
	}
	if len(nodes) == 0 {
		if len(skipped) > 0 {
			return nil, skipped, errors.New(i18n.T("没有找到可用的节点。") + skipped[0])
		}
		return nil, skipped, errors.New(i18n.T("没有找到可用的节点"))
	}
	return nodes, skipped, nil
}

// linkLabel names a share link in error messages without echoing secrets:
// the protocol plus the node name when there is one.
func linkLabel(line string) string {
	if m := surgeSnellLine.FindStringSubmatch(line); m != nil {
		return "snell「" + strings.TrimSpace(m[1]) + "」"
	}
	scheme, rest, _ := strings.Cut(line, "://")
	if _, frag, ok := strings.Cut(rest, "#"); ok && frag != "" {
		if name, err := url.PathUnescape(frag); err == nil {
			frag = name
		}
		return scheme + "「" + frag + "」"
	}
	return scheme + i18n.T(" 链接")
}

func parseSingBoxJSON(text string) ([]*Node, []string, error) {
	var cfg struct {
		Outbounds []map[string]any `json:"outbounds"`
		Endpoints []map[string]any `json:"endpoints"`
	}
	if err := json.Unmarshal([]byte(text), &cfg); err != nil {
		return nil, nil, err
	}
	var nodes []*Node
	var skipped []string
	// WireGuard and MASQUE clients are endpoints in a sing-box configuration;
	// here they are nodes like the rest
	for _, ob := range append(cfg.Outbounds, cfg.Endpoints...) {
		typ, _ := ob["type"].(string)
		name, _ := ob["tag"].(string)
		if !supportedOutbounds[typ] {
			switch typ {
			case "direct", "block", "dns", "selector", "urltest":
				// routing helpers, not nodes
			default:
				skipped = append(skipped, name+i18n.T("：不支持的出站类型 ")+typ)
			}
			continue
		}
		delete(ob, "tag")
		delete(ob, "detour")
		if err := CheckWireGuard(ob); err != nil {
			label := name
			if label == "" {
				label = typ // (an endpoint without a tag)
			}
			skipped = append(skipped, label+"："+err.Error())
			continue
		}
		nodes = append(nodes, &Node{Name: name, Outbound: ForCore(ob)})
	}
	if len(nodes) == 0 {
		return nil, skipped, errors.New(i18n.T("JSON 中没有代理出站"))
	}
	return nodes, skipped, nil
}

// ---- Clash / Clash.Meta YAML ----

// ErrProvidersOnly: a Clash config whose nodes are all in proxy-providers,
// which only a subscription download can fetch (see ClashProviders).
var ErrProvidersOnly error = providersOnly{}

type providersOnly struct{}

func (providersOnly) Error() string {
	return i18n.T("这份 Clash 配置的节点都在 proxy-providers 里，请用订阅地址导入")
}

type clashDoc struct {
	Proxies   []any          `yaml:"proxies"`
	Old       []any          `yaml:"Proxy"` // Clash before 1.0
	Providers map[string]any `yaml:"proxy-providers"`
	Groups    []any          `yaml:"proxy-groups"`
}

func parseClash(text string) ([]*Node, []string, error) {
	var cfg clashDoc
	if err := UnmarshalYAML([]byte(text), &cfg); err != nil {
		return nil, nil, fmt.Errorf(i18n.T("Clash 配置格式有误：%s"), strings.TrimPrefix(err.Error(), "yaml: "))
	}
	var nodes []*Node
	var raws []map[string]any
	var skipped []string
	for _, item := range append(cfg.Proxies, cfg.Old...) {
		p, ok := item.(map[string]any)
		if !ok {
			skipped = append(skipped, fmt.Sprint(item)+"："+i18n.T("不是节点"))
			continue
		}
		n, err := clashProxy(p)
		if err != nil {
			skipped = append(skipped, cmap(p).s("name")+"："+err.Error())
			continue
		}
		nodes, raws = append(nodes, n), append(raws, p)
	}
	// dialer-proxy and relay groups: nodes reached through another
	nodes, notes := clashVia(nodes, raws, cfg.Groups)
	skipped = append(skipped, notes...)
	if len(nodes) == 0 {
		switch {
		case len(skipped) > 0:
			return nil, skipped, errors.New(i18n.T("没有找到可用的节点。") + skipped[0])
		case len(cfg.Providers) > 0:
			return nil, nil, ErrProvidersOnly
		}
		return nil, nil, errors.New(i18n.T("Clash 配置里没有节点"))
	}
	return nodes, skipped, nil
}

// ClashProvider is a proxy-provider of a Clash config that is downloaded
// from a URL; Filter and Exclude are its node name regexps, ExcludeType the
// node types it leaves out ("ss|http"), Override what it changes on its
// nodes (see Apply).
type ClashProvider struct {
	Name, URL, Filter, Exclude, ExcludeType string
	Override                                map[string]any
}

// ClashProviders lists the proxy-providers of a Clash config that have a URL.
func ClashProviders(text string) []ClashProvider {
	text = strings.TrimSpace(strings.TrimPrefix(text, string(rune(0xFEFF))))
	if !looksClash(text) {
		return nil
	}
	var cfg clashDoc
	if UnmarshalYAML([]byte(text), &cfg) != nil {
		return nil
	}
	var out []ClashProvider
	for name, v := range cfg.Providers {
		m, _ := v.(map[string]any)
		p := cmap(m)
		u := strings.TrimSpace(p.s("url"))
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			continue // file and inline providers have nothing to download
		}
		out = append(out, ClashProvider{Name: name, URL: u, Filter: p.s("filter"), Exclude: p.s("exclude-filter"),
			ExcludeType: p.s("exclude-type"), Override: p.m("override")})
	}
	slices.SortFunc(out, func(a, b ClashProvider) int { return strings.Compare(a.Name, b.Name) })
	return out
}

type cmap map[string]any

func (m cmap) s(k string) string {
	switch v := m[k].(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func (m cmap) i(k string) int {
	n, _ := strconv.Atoi(strings.Fields(m.s(k) + " 0")[0])
	return n
}

func (m cmap) b(k string) bool {
	v, _ := m[k].(bool)
	return v
}

func (m cmap) m(k string) cmap {
	v, _ := m[k].(map[string]any)
	return v
}

func (m cmap) list(k string) []string {
	switch v := m[k].(type) {
	case []any:
		var out []string
		for _, x := range v {
			out = append(out, fmt.Sprint(x))
		}
		return out
	case string:
		return splitList(v)
	}
	return nil
}

func clashTLS(p cmap, server string, force bool) map[string]any {
	if !force && !p.b("tls") && p.m("reality-opts") == nil {
		return nil
	}
	t := map[string]any{"enabled": true}
	// no servername: the transport's Host header names the site, as in
	// share links (applyStreamQuery)
	if sni := firstNonEmpty(p.s("servername"), p.s("sni"), clashHost(p)); sni != "" {
		t["server_name"] = sni
	} else if server != "" {
		t["server_name"] = server
	}
	if p.b("skip-cert-verify") {
		t["insecure"] = true
	}
	// Clash's "fingerprint" is a certificate pin (pin.go), not a browser
	if isCertHash(p.s("fingerprint")) {
		pinned(t)
	}
	if alpn := p.list("alpn"); len(alpn) > 0 {
		t["alpn"] = alpn
	}
	fp := p.s("client-fingerprint")
	if r := p.m("reality-opts"); r != nil {
		reality := map[string]any{"enabled": true, "public_key": r.s("public-key")}
		if sid := r.s("short-id"); sid != "" {
			reality["short_id"] = sid
		}
		t["reality"] = reality
		if fp == "" {
			fp = "chrome"
		}
	}
	if fp != "" {
		t["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
	}
	return t
}

// clashHost is the Host header of a proxy's WebSocket, HTTPUpgrade or HTTP/2
// transport ("" without one).
func clashHost(p cmap) string {
	switch p.s("network") {
	case "ws":
		if h := p.m("ws-opts").m("headers"); h != nil {
			return h.s("Host")
		}
	case "httpupgrade":
		o := p.m("http-upgrade-opts")
		if o == nil {
			o = p.m("ws-opts")
		}
		if h := o.m("headers"); h != nil {
			return h.s("Host")
		}
	case "h2":
		if hosts := p.m("h2-opts").list("host"); len(hosts) > 0 {
			return hosts[0]
		}
	case "xhttp", "splithttp":
		return p.m("xhttp-opts").s("host")
	}
	return ""
}

func clashTransport(p cmap) (map[string]any, error) {
	network := p.s("network")
	switch network {
	case "ws":
		o := p.m("ws-opts")
		host := ""
		if h := o.m("headers"); h != nil {
			host = h.s("Host")
		}
		// mihomo writes HTTPUpgrade as a WebSocket option
		if o.b("v2ray-http-upgrade") {
			return buildTransport("httpupgrade", host, o.s("path"), "", "")
		}
		t, err := buildTransport("ws", host, o.s("path"), "", "")
		if err == nil && o.i("max-early-data") > 0 {
			t["max_early_data"] = o.i("max-early-data")
			t["early_data_header_name"] = firstNonEmpty(o.s("early-data-header-name"), "Sec-WebSocket-Protocol")
		}
		return t, err
	case "grpc":
		return buildTransport("grpc", "", "", p.m("grpc-opts").s("grpc-service-name"), "")
	case "h2":
		o := p.m("h2-opts")
		return buildTransport("http", strings.Join(o.list("host"), ","), o.s("path"), "", "")
	case "http":
		o := p.m("http-opts")
		path := ""
		if paths := o.list("path"); len(paths) > 0 {
			path = paths[0]
		}
		var host string
		if h := o.m("headers"); h != nil {
			host = strings.Join(h.list("Host"), ",")
		}
		return buildTransport("tcp", host, path, "", "http")
	case "httpupgrade":
		o := p.m("http-upgrade-opts")
		if o == nil {
			o = p.m("ws-opts")
		}
		host := ""
		if h := o.m("headers"); h != nil {
			host = h.s("Host")
		}
		return buildTransport("httpupgrade", host, o.s("path"), "", "")
	case "xhttp", "splithttp":
		return clashXHTTP(p)
	}
	return buildTransport(network, "", "", "", "")
}

func clashProxy(raw map[string]any) (*Node, error) {
	p := cmap(raw)
	// the tunnels: an OpenVPN profile written into the YAML, and WireGuard,
	// whose servers may be under peers (clash_vpn.go)
	switch p.s("type") {
	case "openvpn", "wireguard":
		make := clashOpenVPN
		if p.s("type") == "wireguard" {
			make = clashWireGuard
		}
		n, err := make(p)
		if err != nil {
			return nil, err
		}
		n.Name, n.Outbound = p.s("name"), ForCore(n.Outbound)
		return n, nil
	}
	server := p.s("server")
	port := p.i("port")
	// a mieru proxy may name a range of ports and no single one
	onlyRange := p.s("type") == "mieru" && p.s("port-range") != ""
	if server == "" || (port <= 0 && !onlyRange) {
		return nil, errors.New(i18n.T("缺少服务器信息"))
	}
	ob := map[string]any{"server": server, "server_port": port}
	switch p.s("type") {
	case "ss":
		ob["type"] = "shadowsocks"
		ob["method"] = SSMethod(p.s("cipher"))
		if !SSMethods[ob["method"].(string)] {
			return nil, fmt.Errorf(i18n.T("sing-box 不支持 Shadowsocks 加密方式 %s"), p.s("cipher"))
		}
		ob["password"] = p.s("password")
		if m, _ := ob["method"].(string); m != "" {
			if err := checkSS2022(m, p.s("password")); err != nil {
				return nil, err
			}
		}
		switch p.s("plugin") {
		case "obfs":
			o := p.m("plugin-opts")
			ob["plugin"] = "obfs-local"
			opts := "obfs=" + o.s("mode")
			if h := o.s("host"); h != "" {
				opts += ";obfs-host=" + h
			}
			ob["plugin_opts"] = opts
		case "v2ray-plugin":
			o := p.m("plugin-opts")
			ob["plugin"] = "v2ray-plugin"
			opts := "mode=" + firstNonEmpty(o.s("mode"), "websocket")
			if err := checkSSPlugin("v2ray-plugin", opts); err != nil {
				return nil, err
			}
			if o.b("tls") {
				opts += ";tls"
			}
			if h := o.s("host"); h != "" {
				opts += ";host=" + h
			}
			if path := o.s("path"); path != "" {
				opts += ";path=" + path
			}
			ob["plugin_opts"] = opts
		case "shadow-tls":
			// ShadowTLS in front of Shadowsocks (Clash.Meta); config.Expand turns
			// this into a shadowtls outbound the shadowsocks one dials through.
			o := p.m("plugin-opts")
			version := o.i("version")
			if version == 0 {
				version = 2
			}
			st := map[string]any{"version": version, "server_name": firstNonEmpty(o.s("host"), server)}
			if pw := o.s("password"); pw != "" {
				st["password"] = pw
			}
			if fp := p.s("client-fingerprint"); fp != "" {
				st["fingerprint"] = fp
			}
			ob["shadowtls"] = st
		case "gost-plugin":
			// Clash.Meta only: a WebSocket with smux inside, which sing-box
			// lacks; config.withGost runs it through a local relay.
			o := p.m("plugin-opts")
			if mode := firstNonEmpty(o.s("mode"), "websocket"); mode != "websocket" {
				return nil, fmt.Errorf(i18n.T("不支持的 ss 插件 %s"), "gost-plugin "+mode)
			}
			g := map[string]any{"host": firstNonEmpty(o.s("host"), "bing.com"), "path": firstNonEmpty(o.s("path"), "/")}
			// mux is on unless turned off, as in Clash.Meta
			if v, ok := o["mux"].(bool); !ok || v {
				g["mux"] = true
			}
			if o.b("tls") {
				g["tls"] = true
				if o.b("skip-cert-verify") {
					g["insecure"] = true
				}
			}
			if h := o.m("headers"); len(h) > 0 {
				headers := map[string]any{}
				for k := range h {
					headers[k] = h.s(k)
				}
				g["headers"] = headers
			}
			ob["gost"] = g
			if p.b("udp-over-tcp") {
				ob["udp_over_tcp"] = map[string]any{"enabled": true, "version": max(p.i("udp-over-tcp-version"), 1)}
			}
		case "":
		default:
			return nil, fmt.Errorf(i18n.T("不支持的 ss 插件 %s"), p.s("plugin"))
		}
	case "vmess":
		ob["type"] = "vmess"
		ob["uuid"] = p.s("uuid")
		ob["security"] = firstNonEmpty(p.s("cipher"), "auto")
		if aid := p.i("alterId"); aid > 0 {
			ob["alter_id"] = aid
		}
	case "vless":
		ob["type"] = "vless"
		ob["uuid"] = p.s("uuid")
		// mihomo's VLESS encryption (Xray's, mlkem768x25519plus…), which NextBox-core has
		enc, err := vlessEncryption(p.s("encryption"))
		if err != nil {
			return nil, err
		}
		if enc != "" {
			ob["encryption"] = enc
		}
		if f := p.s("flow"); f != "" {
			ob["flow"] = f
		}
		switch {
		case p.b("packet-addr"):
			ob["packet_encoding"] = "packetaddr"
		default:
			if pe, ok := packetEncoding(p.s("packet-encoding")); ok {
				ob["packet_encoding"] = pe
			}
		}
	case "trojan":
		ob["type"] = "trojan"
		ob["password"] = p.s("password")
	case "hysteria2":
		ob["type"] = "hysteria2"
		ob["password"] = firstNonEmpty(p.s("password"), p.s("auth"))
		if obfs := p.s("obfs"); obfs != "" {
			ob["obfs"] = map[string]any{"type": obfs, "password": p.s("obfs-password")}
		}
		clashPorts(p, ob)
		if up := p.i("up"); up > 0 {
			ob["up_mbps"] = up
		}
		if down := p.i("down"); down > 0 {
			ob["down_mbps"] = down
		}
	case "hysteria":
		ob["type"] = "hysteria"
		if pr := strings.ToLower(p.s("protocol")); pr != "" && pr != "udp" {
			return nil, fmt.Errorf(i18n.T("sing-box 的 Hysteria 只支持 UDP，不支持 %s"), pr)
		}
		if a := p.s("auth-str"); a != "" {
			ob["auth_str"] = a
		} else if a := p.s("auth"); a != "" {
			ob["auth"] = a // base64
		}
		if obfs := p.s("obfs"); obfs != "" {
			ob["obfs"] = obfs
		}
		clashPorts(p, ob)
		// both speeds are required by the hysteria protocol
		up, down := p.i("up"), p.i("down")
		if up <= 0 {
			up = 10
		}
		if down <= 0 {
			down = 50
		}
		ob["up_mbps"], ob["down_mbps"] = up, down
	case "tuic":
		// TUIC v4 (a token, no UUID) is gone from sing-box
		if p.s("uuid") == "" && p.s("token") != "" {
			return nil, errors.New(i18n.T("sing-box 只支持 TUIC v5，这是 TUIC v4 节点"))
		}
		ob["type"] = "tuic"
		ob["uuid"] = p.s("uuid")
		ob["password"] = p.s("password")
		ob["congestion_control"] = firstNonEmpty(p.s("congestion-controller"), "bbr")
		ob["udp_relay_mode"] = firstNonEmpty(p.s("udp-relay-mode"), "native")
		if p.b("reduce-rtt") {
			ob["zero_rtt_handshake"] = true
		}
	case "anytls":
		ob["type"] = "anytls"
		ob["password"] = p.s("password")
	case "snell":
		if err := clashSnell(p, ob); err != nil {
			return nil, err
		}
	case "socks5":
		ob["type"] = "socks"
		ob["version"] = "5"
		if u := p.s("username"); u != "" {
			ob["username"], ob["password"] = u, p.s("password")
		}
	case "http":
		ob["type"] = "http"
		if u := p.s("username"); u != "" {
			ob["username"], ob["password"] = u, p.s("password")
		}
	case "mieru":
		if err := clashMieru(p, ob); err != nil {
			return nil, err
		}
	case "trusttunnel":
		clashTrustTunnel(p, ob)
	case "masque":
		if err := clashMasque(p, ob); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf(i18n.T("不支持的协议 %s"), p.s("type"))
	}

	typ := ob["type"].(string)
	switch typ {
	case "vmess", "vless", "trojan":
		tr, err := clashTransport(p)
		if err != nil {
			return nil, err
		}
		if tr != nil {
			ob["transport"] = tr
		}
	}
	forceTLS := typ == "trojan" || typ == "hysteria" || typ == "hysteria2" || typ == "tuic" || typ == "anytls" || typ == "trusttunnel"
	// only the types that have TLS options: the core refuses a "tls" on the
	// others (a stray "tls: true" on a socks5 or ss proxy)
	withTLS := forceTLS || typ == "vmess" || typ == "vless" || typ == "http"
	if t := clashTLS(p, server, forceTLS); t != nil && withTLS {
		if typ == "tuic" {
			if _, ok := t["alpn"]; !ok {
				t["alpn"] = []string{"h3"}
			}
			if p.b("disable-sni") {
				t["disable_sni"] = true
			}
		}
		ob["tls"] = t
		if xhttpOverQUIC(ob) {
			delete(t, "utls")
		}
	}
	if typ == "shadowsocks" && p.b("udp-over-tcp") && ob["udp_over_tcp"] == nil {
		ob["udp_over_tcp"] = map[string]any{"enabled": true, "version": max(p.i("udp-over-tcp-version"), 1)}
	}
	return &Node{Name: p.s("name"), Outbound: ForCore(ob)}, nil
}

// clashPorts reads Clash's port hopping ("ports: 2000-3000,4443") into
// sing-box server_ports.
func clashPorts(p cmap, ob map[string]any) {
	ports := p.s("ports")
	if ports == "" {
		return
	}
	var ranges []string
	for _, r := range splitList(strings.ReplaceAll(ports, "/", ",")) {
		if a, b, ok := strings.Cut(r, "-"); ok {
			ranges = append(ranges, a+":"+b)
		} else {
			ranges = append(ranges, r+":"+r)
		}
	}
	ob["server_ports"] = ranges
}

// singOutbound reads a single sing-box outbound ({"type": "vless", …}).
func singOutbound(text string) (*Node, bool, error) {
	var ob map[string]any
	if json.Unmarshal([]byte(text), &ob) != nil {
		return nil, false, nil
	}
	typ, _ := ob["type"].(string)
	if !supportedOutbounds[typ] {
		return nil, false, nil
	}
	name, _ := ob["tag"].(string)
	delete(ob, "tag")
	delete(ob, "detour")
	// (it is a node, and one the core would refuse: said as it is)
	if err := CheckWireGuard(ob); err != nil {
		return nil, false, err
	}
	return &Node{Name: name, Outbound: ForCore(ob)}, true, nil
}

// ovpnName names a node made from an OpenVPN profile after its (first)
// server, until whoever imports it knows better (the name of the file).
func ovpnName(n *Node) string {
	host, _ := n.Outbound["server"].(string)
	if servers, _ := n.Outbound["servers"].([]any); host == "" && len(servers) > 0 {
		if first, ok := servers[0].(map[string]any); ok {
			host, _ = first["server"].(string)
		}
	}
	if host == "" {
		return "OpenVPN"
	}
	return "OpenVPN " + host
}

// OVPNNote is what the user should know after an OpenVPN profile was
// imported, to follow the message of the import: that it asks for a username
// and password the file does not hold, and how many of its settings were left
// out. "" for text that is no such profile, or one with nothing to say.
func OVPNNote(text string) string {
	if !LooksLikeOVPN(text) {
		return ""
	}
	o, err := ParseOVPN(text)
	if err != nil {
		return ""
	}
	note := ""
	if o.NeedsLogin {
		note += i18n.T("。这个配置需要账号，请在节点的「编辑」里填写用户名和密码")
	}
	if len(o.Ignored) > 0 {
		note += fmt.Sprintf(i18n.T("。有 %d 项设置不支持，已忽略"), len(o.Ignored))
	}
	return note
}
