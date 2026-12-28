package config

import (
	"fmt"
	"net"
	"strconv"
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
	suffixes   []string  // domains answered by an override server
	names      []string  // full names with fixed addresses
	steps      []DNSStep // the DNS query path's steps (DNSPath)
	// tags are the servers that are asked over the network: one that gives no
	// answer gets a backup (Build).
	tags []string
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

// subOverridesForFake gives the overrides the DNS of a config is built from.
// That is all of them, unless the user chose that the ones a subscription
// brought do not hold names back from FakeIP (Settings.FakeOverSubDNS) and
// FakeIP is on: then those whose server is asked directly are left out. Their
// names get FakeIP addresses and are resolved where the node is, which is
// what the subscription's own client does with them.
//
// What stays either way: the user's own overrides, fixed addresses, blocked
// names, servers asked through the proxy, and servers on a private address
// (an airport's unlocking DNS is reached through its nodes or sits in its
// own network).
func subOverridesForFake(s store.Settings, fakeIP bool) []store.DNSOverride {
	if !fakeIP || !s.FakeOverSubDNS {
		return s.DNSOverrides
	}
	out := make([]store.DNSOverride, 0, len(s.DNSOverrides))
	for _, o := range s.DNSOverrides {
		if SubOverrideUnderFake(o) {
			continue
		}
		out = append(out, o)
	}
	return out
}

// SubOverrideUnderFake reports whether o is one of the overrides
// Settings.FakeOverSubDNS leaves out while FakeIP is on.
func SubOverrideUnderFake(o store.DNSOverride) bool {
	if o.From == 0 || o.Disabled || o.ViaProxy || len(o.IPs) > 0 || strings.TrimSpace(o.Server) == "" {
		return false
	}
	if _, blocked := rcodeOf(o.Server); blocked {
		return false
	}
	if ip := net.ParseIP(dnsHost(o.Server)); ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
		return false
	}
	return true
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
			ov.tags = append(ov.tags, tag)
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
		return lenient(rule)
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
	return lenient(out)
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

// ResolveTimeout is how long the lookup before routing may take. The remote
// DNS is asked through the node: a first query over a slow node needs a few
// round trips, so this is not shorter.
const ResolveTimeout = "5s"

// lenient makes the lookup before routing one that may fail (NextBox-core's
// ignore_failure): the connection then goes on by its name, the rules that
// compare addresses do not match it, and the node resolves the name itself.
// Without it the core closed every connection to a name outside the lists
// when the remote DNS could not be reached through the node (a server that
// does not get to 1.1.1.1), or did not know the name. The core also leaves a
// server that does not answer alone for a while, so that only the first
// connections wait for the timeout.
func lenient(resolve map[string]any) map[string]any {
	resolve["ignore_failure"] = true
	resolve["timeout"] = ResolveTimeout
	return resolve
}

// TagDNSBackup is the DNS server asked when the remote one gives no answer.
const TagDNSBackup = "dns-remote-backup"

// BackupRemoteDNS is the address of that server: the one of the settings, or
// when that is empty another public one than the remote DNS itself.
func BackupRemoteDNS(s store.Settings) string {
	if addr := strings.TrimSpace(s.RemoteDNSBackup); addr != "" {
		return addr
	}
	return AutoBackupDNS(s.RemoteDNS)
}

// CheckBackupDNS tells why the backup address of the settings cannot be used
// (nil when it can, or when it is empty). The apps ask when it is saved.
func CheckBackupDNS(addr string) error {
	if strings.TrimSpace(addr) == "" {
		return nil
	}
	if _, err := parseDNS(addr, TagDNSBackup); err != nil {
		return fmt.Errorf(i18n.T("备用远程 DNS: %w"), err)
	}
	return nil
}

// AutoBackupDNS is the backup NextBox picks for a remote DNS: Google's for
// Cloudflare's, Cloudflare's for every other one. Both are named by address,
// so that asking them needs no lookup of its own.
func AutoBackupDNS(remote string) string {
	const cloudflare, google = "https://1.1.1.1/dns-query", "https://8.8.8.8/dns-query"
	switch dnsHost(remote) {
	case "1.1.1.1", "1.0.0.1", "2606:4700:4700::1111", "2606:4700:4700::1001",
		"cloudflare-dns.com", "one.one.one.one", "1dot1dot1dot1.cloudflare-dns.com":
		return google
	}
	return cloudflare
}

// dnsHost is the host of a DNS address in any of its forms, in lower case.
func dnsHost(addr string) string {
	addr = strings.ToLower(strings.TrimSpace(addr))
	if at := strings.Index(addr, "://"); at >= 0 {
		addr = addr[at+3:]
	}
	if at := strings.IndexAny(addr, "/?#"); at >= 0 {
		addr = addr[:at]
	}
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return strings.Trim(addr, "[]")
}

// sameDNS reports whether two addresses name the same server in the same way.
func sameDNS(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// remoteDNSLine is the part after the tag in NextBox-core's warning about a
// DNS server that gave no answer, when it is one of the remote ones.
func remoteDNSLine(line string) (string, bool) {
	at := strings.Index(line, "DNS server ")
	if at < 0 {
		return "", false
	}
	rest := line[at+len("DNS server "):]
	for _, tag := range []string{TagDNSRouting, TagDNSBackup, TagDNSRemote} {
		if after, is := strings.CutPrefix(rest, tag+" did not answer"); is {
			return after, true
		}
	}
	return "", false
}

// RemoteDNSDown reports whether a line of the core's log says that the node
// in use reaches no remote DNS at all: neither the remote one nor its backup
// answered. Connections made by name go on by their names (see lenient); the
// programs' own queries (a TUN without fake addresses) get no answer.
func RemoteDNSDown(line string) bool {
	rest, is := remoteDNSLine(line)
	return is && !strings.Contains(rest, ": its backup ")
}

// RemoteDNSBackupUsed reports whether the line says that a remote DNS gave
// no answer and its backup is asked instead.
func RemoteDNSBackupUsed(line string) bool {
	rest, is := remoteDNSLine(line)
	return is && strings.Contains(rest, ": its backup ")
}

// OverrideDNSDown reads the core's warning that the server of a DNS override
// gave no answer and its backup is asked: n is the override's place in the
// settings, from 0.
func OverrideDNSDown(line string) (n int, ok bool) {
	at := strings.Index(line, "DNS server dns-override-")
	if at < 0 {
		return 0, false
	}
	rest := line[at+len("DNS server dns-override-"):]
	end := strings.IndexByte(rest, ' ')
	if end <= 0 || !strings.HasPrefix(rest[end:], " did not answer") || !strings.Contains(rest[end:], ": its backup ") {
		return 0, false
	}
	n, err := strconv.Atoi(rest[:end])
	if err != nil || n < 1 {
		return 0, false
	}
	return n - 1, true
}

// OverrideDNSDownText is what the apps tell the user then.
func OverrideDNSDownText(server string) string {
	return fmt.Sprintf(i18n.T("DNS 复写的服务器 %s 没有回应，已改用默认 DNS"), strings.TrimSpace(server))
}

// RemoteDNSDownText is what the apps tell the user when RemoteDNSDown.
func RemoteDNSDownText() string {
	return i18n.T("当前节点连不上远程 DNS，备用的也没有回答，部分网站可能打不开。可以换一个节点，或在「设置 → DNS」更换远程 DNS")
}

// RemoteDNSBackupText is the line for the log when RemoteDNSBackupUsed.
func RemoteDNSBackupText() string {
	return i18n.T("远程 DNS 没有回答，已改问备用远程 DNS")
}
