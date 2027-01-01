package config

import (
	"maps"

	"nextbox/internal/link"
)

// Since sing-box 1.13 WireGuard is an endpoint, not an outbound: it lives in
// "endpoints", and rules, selectors and detours name it by its tag as they
// would an outbound. Nodes are kept as one outbound map whatever their type
// (WARP nodes are WireGuard ones); withEndpoints moves them when the config
// is built. A MASQUE client (sing-box 1.15) is an endpoint too, and so is an
// OpenVPN client (3.0.6: a node made from a .ovpn profile, link.ParseOVPN).

// endpointTypes are the node types that are endpoints.
var endpointTypes = map[string]bool{"wireguard": true, "masque-client": true, "openvpn-client": true}

// withEndpoints moves the endpoint nodes from cfg's outbounds to its endpoints.
func withEndpoints(cfg map[string]any) {
	outbounds, _ := cfg["outbounds"].([]any)
	var keep, eps []any
	for _, ob := range outbounds {
		if m, ok := ob.(map[string]any); ok && endpointTypes[str(m["type"])] {
			// (AmneziaWG settings the core would refuse never reach it, see link.AmneziaForCore)
			eps = append(eps, withoutAllowedIPs(link.AmneziaForCore(m)))
			continue
		}
		keep = append(keep, ob)
	}
	if len(eps) == 0 {
		return
	}
	cfg["outbounds"] = keep
	cfg["endpoints"] = eps
}

// withoutAllowedIPs leaves allowed_ips out of a WireGuard endpoint that has one
// peer. sing-box 1.15 deprecates the option (gone in 1.17): the first peer of
// an endpoint takes every address without it, which is all a node with one
// peer ever asked for (WARP writes 0.0.0.0/0 and ::/0). With several peers
// the option still says which addresses go to which of them, and stays. The
// node as it is kept is not touched.
func withoutAllowedIPs(m map[string]any) map[string]any {
	if str(m["type"]) != "wireguard" {
		return m
	}
	peers, _ := m["peers"].([]any)
	if len(peers) != 1 {
		return m
	}
	peer, ok := peers[0].(map[string]any)
	if !ok {
		return m
	}
	if _, has := peer["allowed_ips"]; !has {
		return m
	}
	peer = maps.Clone(peer)
	delete(peer, "allowed_ips")
	out := maps.Clone(m)
	out["peers"] = []any{peer}
	return out
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
