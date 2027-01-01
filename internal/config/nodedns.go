package config

import (
	"fmt"
	"maps"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"nextbox/internal/i18n"
	"nextbox/internal/store"
)

// Before a node is connected, sing-box looks up its server name with the
// outbound's domain_resolver; the DNS rules (and so the DNS overrides) are
// not asked. nodeDNS picks that resolver for every node outbound, in order:
//
//  1. a DNS override naming the server (its fixed IPs, or its server asked
//     directly: the node is not connected yet, so never through the proxy),
//  2. the resolver of the node's own subscription (GroupDNS.Resolver),
//  3. the direct DNS (route.default_domain_resolver, nothing set).
//
// The hops of a chain each follow their own subscription. The same picks are
// made for the main config and for the latency and speed tests.
type nodeDNS struct {
	list    []store.DNSOverride
	groups  map[int64]store.GroupDNS
	servers map[string]map[string]any // the DNS servers picked so far, by tag
	hosts   map[string][]string       // fixed addresses an override gives the server names picked
	// subHosts are the fixed addresses the subscriptions' own hosts give, by
	// group: each subscription answers for its own nodes only. (Up to 3.1.1
	// they shared one list by name, and of two subscriptions that give one
	// name different addresses the one loaded last won for both.)
	subHosts map[int64]map[string][]string
}

// TagNodeHosts answers server names that an override gives fixed addresses.
const TagNodeHosts = "dns-node-hosts"

// subHostsTag is the DNS server that answers the node names of a
// subscription from the fixed addresses it brought (GroupDNS.Hosts).
func subHostsTag(groupID int64) string { return "dns-sub-hosts-" + strconv.FormatInt(groupID, 10) }

// nodeOverrideTag is the DNS server of override i (0-based) for node names.
func nodeOverrideTag(i int) string { return "dns-node-" + strconv.Itoa(i+1) }

// subResolverTag is the DNS server that resolves the node names of a subscription.
func subResolverTag(groupID int64) string { return "dns-sub-" + strconv.FormatInt(groupID, 10) }

func newNodeDNS(list []store.DNSOverride, groups map[int64]store.GroupDNS) *nodeDNS {
	return &nodeDNS{list: list, groups: groups, servers: map[string]map[string]any{}, hosts: map[string][]string{}, subHosts: map[int64]map[string][]string{}}
}

// apply sets the resolver of each outbound in obs that dials a server name;
// groups[i] is the subscription (group ID) obs[i] comes from.
func (d *nodeDNS) apply(obs []map[string]any, groups []int64) error {
	for i, ob := range obs {
		host, _ := ob["server"].(string)
		if host = serverName(host); host == "" {
			continue
		}
		tag, err := d.resolver(host, groups[i])
		if err != nil {
			return err
		}
		if tag != "" {
			ob["domain_resolver"] = tag
		}
	}
	return nil
}

// resolver is the tag of the DNS server for host, a server name of a node of
// group; "" for the direct DNS.
func (d *nodeDNS) resolver(host string, group int64) (string, error) {
	if i := overrideFor(d.list, host); i >= 0 {
		o := d.list[i]
		if len(o.IPs) > 0 {
			d.hosts[host] = validIPs(o.IPs)
			return TagNodeHosts, nil
		}
		tag := nodeOverrideTag(i)
		if _, ok := d.servers[tag]; !ok {
			// an override whose server cannot be used (an unknown address, or
			// "rcode://…", which answers nothing) is no server for a node's
			// address: the node goes on to the subscription's or the direct DNS
			// (dnsOverrides tells about the bad address)
			srv, err := parseDNS(o.Server, tag)
			if err == nil {
				directResolver(srv)
				d.servers[tag] = srv
			}
		}
		if _, ok := d.servers[tag]; ok {
			return tag, nil
		}
	}
	// the subscription's hosts, as Clash clients use them
	if ips := validIPs(d.groups[group].Hosts[host]); len(ips) > 0 {
		if d.subHosts[group] == nil {
			d.subHosts[group] = map[string][]string{}
		}
		d.subHosts[group][host] = ips
		return subHostsTag(group), nil
	}
	if r := d.groups[group].Resolver; r != "" {
		tag := subResolverTag(group)
		if _, ok := d.servers[tag]; !ok {
			srv, err := parseDNS(r, tag)
			if err != nil {
				return "", fmt.Errorf(i18n.T("订阅专属 DNS: %w"), err)
			}
			directResolver(srv)
			d.servers[tag] = srv
		}
		return tag, nil
	}
	return "", nil
}

// dnsServers are the servers the picked resolvers need, in a fixed order.
func (d *nodeDNS) dnsServers() []any {
	var out []any
	tags := make([]string, 0, len(d.servers))
	for tag := range d.servers {
		tags = append(tags, tag)
	}
	slices.Sort(tags)
	for _, tag := range tags {
		out = append(out, d.servers[tag])
	}
	if len(d.hosts) > 0 {
		out = append(out, map[string]any{"type": "hosts", "tag": TagNodeHosts, "predefined": d.hosts})
	}
	for _, group := range slices.Sorted(maps.Keys(d.subHosts)) {
		out = append(out, map[string]any{"type": "hosts", "tag": subHostsTag(group), "predefined": d.subHosts[group]})
	}
	return out
}

// overrideFor is the index of the override that resolves host, -1 for none:
// fixed addresses for the full name first (as in the DNS rules, see
// dnsOverrides), then the first server for a suffix of it.
func overrideFor(list []store.DNSOverride, host string) int {
	for i, o := range list {
		if !o.Disabled && len(o.IPs) > 0 && len(validIPs(o.IPs)) > 0 && slices.Contains(cleanDomains(o.Domains), host) {
			return i
		}
	}
	for i, o := range list {
		if !o.Disabled && len(o.IPs) == 0 && strings.TrimSpace(o.Server) != "" && matchesSuffix(host, cleanDomains(o.Domains)) {
			return i
		}
	}
	return -1
}

// NodeOverrideHits gives, for each DNS override in list, the server names in
// names it resolves for the nodes (the "含 N 个节点" of the override list).
func NodeOverrideHits(list []store.DNSOverride, names []string) [][]string {
	hits := make([][]string, len(list))
	for _, name := range names {
		if name = serverName(name); name == "" {
			continue
		}
		if i := overrideFor(list, name); i >= 0 {
			hits[i] = append(hits[i], name)
		}
	}
	return hits
}

// NodeResolver is the DNS that looks up host, the server of a node of group:
// "override", "subscription" or "" (the direct DNS).
func NodeResolver(list []store.DNSOverride, groups map[int64]store.GroupDNS, host string, group int64) string {
	if host = serverName(host); host == "" {
		return ""
	}
	if overrideFor(list, host) >= 0 {
		return "override"
	}
	if groups[group].Resolver != "" || len(validIPs(groups[group].Hosts[host])) > 0 {
		return "subscription"
	}
	return ""
}

// ServerName is the server name of a node outbound, "" when it dials an
// address (or is a chain).
func ServerName(p store.Profile) string {
	host, _ := p.Outbound["server"].(string)
	return serverName(host)
}

func serverName(host string) string {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" || net.ParseIP(strings.Trim(host, "[]")) != nil {
		return ""
	}
	return host
}

// lookupFailed finds the name in a core log line about a failed lookup
// ("lookup hk1.example.com: …"), "" for other lines.
var lookupFailed = regexp.MustCompile(`lookup ([A-Za-z0-9_.-]+\.[A-Za-z0-9-]+)[:\s]`)

// FailedLookup is the name a core log line says could not be looked up, "".
func FailedLookup(line string) string {
	if !strings.Contains(line, "lookup ") {
		return ""
	}
	if m := lookupFailed.FindStringSubmatch(line); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

// directResolver makes a DNS server that is not the system's look up its
// own name with the direct DNS.
func directResolver(srv map[string]any) {
	if srv["type"] == "local" {
		return
	}
	if host, _ := srv["server"].(string); host != "" && net.ParseIP(host) == nil {
		srv["domain_resolver"] = TagDNSDirect
	}
}

func matchesSuffix(host string, suffixes []string) bool {
	for _, s := range suffixes {
		if host == s || strings.HasSuffix(host, "."+s) {
			return true
		}
	}
	return false
}

func validIPs(in []string) []string {
	var out []string
	for _, ip := range in {
		if a := net.ParseIP(strings.TrimSpace(ip)); a != nil {
			out = append(out, a.String())
		}
	}
	return out
}

// OverrideHits are the nodes a DNS override looks up the server name of.
type OverrideHits struct {
	Count int      `json:"count"`
	Names []string `json:"names"` // the first few server names
}

// NodeOverrideCounts gives, for each override in list (saved or being
// edited), how many of the nodes it looks up the server of ("含 N 个节点").
func NodeOverrideCounts(list []store.DNSOverride, nodes []store.Profile) []OverrideHits {
	var names []string
	for _, p := range nodes {
		if n := ServerName(p); n != "" {
			names = append(names, n)
		}
	}
	out := make([]OverrideHits, len(list))
	for i, hit := range NodeOverrideHits(list, names) {
		out[i].Count = len(hit)
		for _, n := range hit {
			if len(out[i].Names) == 3 {
				break
			}
			if !slices.Contains(out[i].Names, n) {
				out[i].Names = append(out[i].Names, n)
			}
		}
	}
	return out
}

// LookupWatch notices, in the core's log, node server names that could not be
// looked up. Each failure marks the nodes with that name (their latency shows
// 解析失败); the apps offer the subscription's own DNS only for the node in
// use (not for one member of a policy group among many), when its name failed
// twice within lookupWindow, once per subscription and connection.
type LookupWatch struct {
	mu     sync.Mutex
	hosts  map[string]int64   // server name → subscription (group ID)
	nodes  map[string][]int64 // server name → the nodes that have it
	offer  map[string]bool    // server names of the node in use that may get the offer
	fails  map[string][]time.Time
	marked map[string]time.Time
	warned map[int64]bool
}

// lookupWindow: two failures of the node in use within it bring the offer;
// a server name is marked on its nodes at most once in it.
const lookupWindow = 3 * time.Minute

// LookupFailure is what a failed lookup in the core's log means.
type LookupFailure struct {
	Group int64   // the subscription of the nodes
	Host  string  // the server name
	Nodes []int64 // the nodes to mark (none when marked just before)
	Warn  bool    // offer the subscription's own DNS
}

// Reset starts watching the nodes of a new connection; subs are the groups
// that are subscriptions.
func (w *LookupWatch) Reset(in Input, subs map[int64]bool) {
	hosts := map[string]int64{}
	nodes := map[string][]int64{}
	offer := map[string]bool{}
	if in.Node != nil {
		all, _, _ := in.Tags()
		for _, n := range all {
			if h := ServerName(n); h != "" {
				hosts[h] = n.GroupID
				nodes[h] = append(nodes[h], n.ID)
			}
		}
		// the node in use: the selected node, unless a policy group is
		if in.Main == 0 && subs[in.Node.GroupID] {
			if h := ServerName(*in.Node); h != "" && NodeResolver(in.Settings.DNSOverrides, in.GroupDNS, h, in.Node.GroupID) == "" {
				offer[h] = true
			}
		}
	}
	w.mu.Lock()
	w.hosts, w.nodes, w.offer = hosts, nodes, offer
	w.fails, w.marked, w.warned = map[string][]time.Time{}, map[string]time.Time{}, map[int64]bool{}
	w.mu.Unlock()
}

// Failed takes a line of the core's log; ok is false when it is not about a
// node's server name.
func (w *LookupWatch) Failed(line string) (f LookupFailure, ok bool) {
	host := FailedLookup(line)
	if host == "" {
		return f, false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	group, known := w.hosts[host]
	if !known {
		return f, false
	}
	now := time.Now()
	f = LookupFailure{Group: group, Host: host}
	if at, ok := w.marked[host]; !ok || now.Sub(at) > lookupWindow {
		w.marked[host] = now
		f.Nodes = w.nodes[host]
	}
	if w.offer[host] && !w.warned[group] {
		recent := []time.Time{now}
		for _, t := range w.fails[host] {
			if now.Sub(t) <= lookupWindow {
				recent = append(recent, t)
			}
		}
		w.fails[host] = recent
		if len(recent) >= 2 {
			w.warned[group] = true
			f.Warn = true
		}
	}
	return f, true
}
