package link

// What a Clash proxy-provider changes on its nodes, as Clash.Meta does:
// override (a prefix or suffix for the names, skip-cert-verify, udp,
// dialer-proxy, up / down) and exclude-type.

import (
	"fmt"
	"strings"

	"nextbox/internal/i18n"
)

// clashTypes maps the node types of NextBox to the names Clash gives them
// (exclude-type is written with these).
var clashTypes = map[string]string{
	"shadowsocks": "ss", "vmess": "vmess", "vless": "vless", "trojan": "trojan",
	"hysteria": "hysteria", "hysteria2": "hysteria2", "tuic": "tuic", "anytls": "anytls",
	"socks": "socks5", "http": "http", "wireguard": "wireguard", "ssh": "ssh",
	"snell": "snell", "naive": "naive", "shadowtls": "shadowtls",
	"mieru": "mieru", "trusttunnel": "trusttunnel", "juicity": "juicity",
}

// udpField are the node types whose UDP the "network" field turns off.
var udpField = map[string]bool{"shadowsocks": true, "vmess": true, "vless": true, "trojan": true}

// Excluded reports whether the provider's exclude-type leaves the node out.
func (p ClashProvider) Excluded(n *Node) bool {
	if p.ExcludeType == "" {
		return false
	}
	name := clashTypes[n.Type()]
	for _, t := range strings.Split(p.ExcludeType, "|") {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" && (t == name || t == n.Type() || (t == "hy2" && name == "hysteria2")) {
			return true
		}
	}
	return false
}

// Apply makes the provider's override on a node. dialer gives the outbound
// a dialer-proxy names (a proxy or a group of the subscription), nil when it
// names none it knows; note says what could not be applied.
func (p ClashProvider) Apply(n *Node, dialer func(name string) map[string]any) (note string) {
	o := cmap(p.Override)
	if len(o) == 0 {
		return ""
	}
	n.Name = o.s("additional-prefix") + n.Name + o.s("additional-suffix")
	if _, ok := o["skip-cert-verify"]; ok {
		if tls, _ := n.Outbound["tls"].(map[string]any); tls != nil && tls["enabled"] == true {
			if o.b("skip-cert-verify") {
				tls["insecure"] = true
			} else {
				delete(tls, "insecure")
			}
		}
	}
	if v, ok := o["udp"].(bool); ok && !v && udpField[n.Type()] {
		n.Outbound["network"] = "tcp"
	}
	switch n.Type() {
	case "hysteria", "hysteria2":
		if up := o.i("up"); up > 0 {
			n.Outbound["up_mbps"] = up
		}
		if down := o.i("down"); down > 0 {
			n.Outbound["down_mbps"] = down
		}
	}
	if d := strings.TrimSpace(o.s("dialer-proxy")); d != "" {
		via := (map[string]any)(nil)
		if dialer != nil {
			via = dialer(d)
		}
		if via == nil || len(Hops(via)) >= MaxVia {
			return fmt.Sprintf(i18n.T("%s：找不到中转节点 %s，改为直接连接"), n.Name, d)
		}
		n.Outbound[ViaKey] = cloneOutbound(via)
	}
	return ""
}

// ClashDialer resolves the dialer-proxy names of a Clash config (its own
// proxies, nodes, and its proxy-groups) for its providers' overrides.
func ClashDialer(text string, nodes []*Node) func(name string) map[string]any {
	var cfg clashDoc
	if UnmarshalYAML([]byte(strings.TrimSpace(text)), &cfg) != nil {
		cfg = clashDoc{}
	}
	return func(name string) map[string]any {
		// the resolver of clashVia, without changing the nodes
		probe := &Node{Name: "\x00probe", Outbound: map[string]any{}}
		raws := make([]map[string]any, len(nodes)+1)
		for i := range nodes {
			raws[i] = map[string]any{}
		}
		raws[len(nodes)] = map[string]any{"dialer-proxy": name}
		all := append(append([]*Node(nil), nodes...), probe)
		clashVia(all, raws, cfg.Groups)
		return Via(probe.Outbound)
	}
}
