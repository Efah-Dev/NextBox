package config

import (
	"fmt"
	"net"
	"strings"

	"nextbox/internal/i18n"
	"nextbox/internal/store"
)

// TagDNSHosts is the DNS server of the overrides with fixed addresses.
const TagDNSHosts = "dns-hosts"

// overrides is what Settings.DNSOverrides add to the config: DNS servers,
// DNS rules (before the others) and route rules that resolve the domains
// with them, so that connections by name (the system proxy) use those
// addresses too.
type overrides struct {
	servers    []any
	dnsRules   []any
	routeRules []any
	suffixes   []string // domains answered by an override server
	names      []string // full names with fixed addresses
	steps      []DNSStep // the DNS query path's steps (DNSPath)
	// skipped are the overrides left out because their server address cannot
	// be used ("domain: reason"): one of them must not keep the core from
	// starting.
	skipped []string
}

// rcodes are the answers of an "rcode://…" address, Clash's way of saying
// that these domains do not resolve: the override then blocks them.
var rcodes = map[string]string{
	"success": "NOERROR", "format_error": "FORMERR", "server_failure": "SERVFAIL",
	"name_error": "NXDOMAIN", "not_implemented": "NOTIMP", "refused": "REFUSED",
}

// rcodeOf reads an "rcode://name" address.
func rcodeOf(addr string) (string, bool) {
	rest, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(addr)), "rcode://")
	if !ok {
		return "", false
	}
	code, known := rcodes[strings.Trim(rest, "/")]
	return code, known
}

// CheckDNSServer tells whether addr can be the server of a DNS override,
// for the settings to say so before it is saved.
func CheckDNSServer(addr string) error {
	if _, ok := rcodeOf(addr); ok {
		return nil
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(addr)), "rcode://") {
		return fmt.Errorf(i18n.T("不认识的 rcode 地址 %q（可用：success、refused、name_error）"), strings.TrimSpace(addr))
	}
	_, err := parseDNS(addr, "check")
	return err
}

// dnsOverrides builds the enabled overrides. viaProxy says whether a proxy
// is there for the servers asked through it.
func dnsOverrides(list []store.DNSOverride, viaProxy bool) (overrides, error) {
	var ov overrides
	hosts := map[string]any{}
	for i, o := range list {
		domains := cleanDomains(o.Domains)
		if o.Disabled || len(domains) == 0 {
			continue
		}
		if len(o.IPs) > 0 {
			var ips []string
			for _, ip := range o.IPs {
				if a := net.ParseIP(strings.TrimSpace(ip)); a != nil {
					ips = append(ips, a.String())
				}
			}
			if len(ips) == 0 {
				continue
			}
			for _, d := range domains {
				hosts[d] = ips
			}
			ov.names = append(ov.names, domains...)
			continue
		}
		if strings.TrimSpace(o.Server) == "" {
			continue
		}
		// "rcode://…": these domains do not resolve, and a connection to
		// one by name (which the proxy would resolve itself) is refused
		if code, ok := rcodeOf(o.Server); ok {
			ov.dnsRules = append(ov.dnsRules, map[string]any{"domain_suffix": domains, "action": "predefined", "rcode": code})
			ov.routeRules = append(ov.routeRules, map[string]any{"domain_suffix": domains, "action": "reject"})
			ov.steps = append(ov.steps, DNSStep{Kind: "override", Values: domains, Server: "block", Addr: strings.TrimSpace(o.Server)})
			continue
		}
		tag := fmt.Sprintf("dns-override-%d", i+1)
		srv, err := parseDNS(o.Server, tag)
		if err != nil {
			// left out and told (Input.SkippedDNS): the rest still works
			ov.skipped = append(ov.skipped, domains[0]+": "+err.Error())
			continue
		}
		if srv["type"] != "local" {
			if o.ViaProxy && viaProxy {
				srv["detour"] = TagProxy
			}
			if host, _ := srv["server"].(string); host != "" && net.ParseIP(host) == nil {
				srv["domain_resolver"] = TagDNSDirect
			}
		}
		ov.servers = append(ov.servers, srv)
		ov.dnsRules = append(ov.dnsRules, map[string]any{"domain_suffix": domains, "server": tag})
		ov.routeRules = append(ov.routeRules, map[string]any{"domain_suffix": domains, "action": "resolve", "server": tag})
		ov.suffixes = append(ov.suffixes, domains...)
		ov.steps = append(ov.steps, DNSStep{Kind: "override", Values: domains, Server: "override", Addr: strings.TrimSpace(o.Server), Proxy: srv["detour"] == TagProxy})
	}
	if len(hosts) > 0 {
		ov.servers = append(ov.servers, map[string]any{"type": "hosts", "tag": TagDNSHosts, "predefined": hosts})
		// fixed addresses come before the servers
		ov.dnsRules = append([]any{map[string]any{"domain": ov.names, "server": TagDNSHosts}}, ov.dnsRules...)
		ov.routeRules = append([]any{map[string]any{"domain": ov.names, "action": "resolve", "server": TagDNSHosts}}, ov.routeRules...)
		ov.steps = append([]DNSStep{{Kind: "hosts", Values: ov.names, Server: "hosts"}}, ov.steps...)
	}
	return ov, nil
}

// withoutOverridden makes the resolve step for the rules that match IP
// addresses (rule, without action) leave the overridden domains alone: they
// were resolved already, and resolving again would replace their addresses.
//
// server "" leaves the server to the DNS rules (see ResolveSmart).
func (ov overrides) withoutOverridden(rule map[string]any, server string) map[string]any {
	if len(ov.suffixes)+len(ov.names) == 0 {
		rule["action"] = "resolve"
		if server != "" {
			rule["server"] = server
		}
		return rule
	}
	not := map[string]any{"invert": true}
	if len(ov.suffixes) > 0 {
		not["domain_suffix"] = ov.suffixes
	}
	if len(ov.names) > 0 {
		not["domain"] = ov.names
	}
	out := map[string]any{
		"type": "logical", "mode": "and", "rules": []any{rule, not},
		"action": "resolve",
	}
	if server != "" {
		out["server"] = server
	}
	return out
}

// cleanDomains lowers the case and drops "*.", leading dots, empty and
// repeated names.
func cleanDomains(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, d := range in {
		d = strings.ToLower(strings.TrimSpace(d))
		d = strings.TrimPrefix(d, "*.")
		d = ASCIIDomain(strings.Trim(d, "."))
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}
