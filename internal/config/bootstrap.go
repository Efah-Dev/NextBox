package config

import (
	"net"
	"strings"

	"nextbox/internal/store"
)

// The DNS servers written as a name (https://dns.alidns.com/dns-query) need
// their own address first. Nothing looked up the direct DNS's name, so sing-box
// refused to start ("missing domain resolver"), and the DNS overrides never
// applied to these names.
const (
	TagDNSBootstrap = "dns-bootstrap"
	TagDNSBootHosts = "dns-bootstrap-hosts"
	// BootstrapDNS looks up only the DNS servers' own names, never sites.
	BootstrapDNS = "223.5.5.5"
)

// withBootstrap gives every DNS server of cfg that is written as a name a way
// to find its address: the fixed addresses of a DNS override for that name,
// else the built-in bootstrap server. Servers that already use another one
// (the direct DNS, through directResolver) keep it, unless an override
// names fixed addresses for them.
func withBootstrap(cfg map[string]any, overrides []store.DNSOverride) {
	dns, _ := cfg["dns"].(map[string]any)
	if dns == nil {
		return
	}
	servers, _ := dns["servers"].([]any)
	fixed := map[string][]string{}
	needBoot := false
	for _, x := range servers {
		srv, _ := x.(map[string]any)
		if srv == nil || srv["type"] == "local" || srv["type"] == "hosts" || srv["type"] == "fakeip" {
			continue
		}
		host, _ := srv["server"].(string)
		if host == "" || net.ParseIP(host) != nil {
			continue
		}
		host = strings.ToLower(strings.TrimSuffix(host, "."))
		if i := overrideFor(overrides, host); i >= 0 && len(overrides[i].IPs) > 0 {
			fixed[host] = validIPs(overrides[i].IPs)
			srv["domain_resolver"] = TagDNSBootHosts
			continue
		}
		if _, ok := srv["domain_resolver"]; !ok || srv["tag"] == TagDNSDirect {
			srv["domain_resolver"] = TagDNSBootstrap
			needBoot = true
		}
	}
	if len(fixed) > 0 {
		servers = append(servers, map[string]any{"type": "hosts", "tag": TagDNSBootHosts, "predefined": fixed})
	}
	if needBoot {
		servers = append(servers, map[string]any{"type": "udp", "tag": TagDNSBootstrap, "server": BootstrapDNS})
	}
	dns["servers"] = servers
}
