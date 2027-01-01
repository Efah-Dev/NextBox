// Package config builds sing-box (1.12+ format) configurations.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"nextbox/internal/i18n"
	"nextbox/internal/link"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"nextbox/internal/autotest"
	"nextbox/internal/ruleset"
	"nextbox/internal/store"
)

const (
	TagProxy     = "proxy"
	TagDirect    = "direct"
	TagDNSRemote = "dns-remote"
	// TagDNSRouting is the global remote DNS while a subscription's own
	// replaces it: the lookup before routing asks it (see the "cn" step)
	TagDNSRouting = "dns-remote-global"
	TagDNSDirect  = "dns-direct"
)

type Input struct {
	Settings store.Settings
	Node     *store.Profile // the selected node; may be nil in direct mode
	// Nodes are loaded next to Node so that the selection can be changed
	// through the clash API without restarting the core (see NodeTags).
	Nodes []store.Profile
	// Member looks up the member nodes of chain proxies; may be nil when no
	// chain proxy is involved.
	Member   func(id int64) (store.Profile, bool)
	ClashAPI string // "127.0.0.1:port"
	// DebugListen, when set, is where the core serves its debug pages
	// ("127.0.0.1:port"): the stall monitor reads what the core's tasks are
	// doing from there when the core seems stuck.
	DebugListen string
	Secret      string
	RuleSetDir  string
	// SkipMissingRuleSets leaves out the rules that need a rule-set file which
	// is not on disk, instead of failing with *MissingRuleSetsError.
	SkipMissingRuleSets bool
	// Policies are the policy groups the rules send traffic to, with their
	// member nodes (see UsedPolicies). Rules naming a policy group that is
	// missing here, or has no usable member, use the selected node instead.
	Policies []PolicyInput
	// Pinned are the nodes rules send traffic to by themselves (store.
	// NodeTarget, see UsedNodes), loaded next to the others. A rule naming a
	// node missing here, or one that cannot be used, uses the selected node.
	Pinned []store.Profile
	// Main is a policy group of Policies that the connection uses instead
	// of Node ("proxy" points at it); 0, or a group missing from Policies,
	// means Node. Node must still be given: it is the fallback.
	Main int64
	// GroupDNS are the DNS servers of subscriptions that have their own
	// (store.Store.GroupDNS), by group ID.
	GroupDNS map[int64]store.GroupDNS
	// Probe, when set, is the exit check's own way in (see TagProbe).
	Probe *Probe
	// DNSTrace, when set, receives the DNS query path (dnspath.go): the
	// steps of the DNS rules made, in order.
	DNSTrace *[]DNSStep
	// SkippedDNS, when set, gets the DNS overrides left out because their
	// server address cannot be used ("domain: reason").
	SkippedDNS *[]string
	// UnusedRuleSets, when set, gets the tags of the rule-sets left out
	// because their files are not there (SkipMissingRuleSets): the rules that
	// match by them match less, or nothing (see NameRuleSets).
	UnusedRuleSets *[]string
	// MissingNIC, when set, gets the names of the nodes bound to a network
	// adapter this computer does not have now (they use the default one).
	MissingNIC *[]string
}

// TagProbe is the inbound of the home page's exit check: a local proxy port
// with a password, whose requests go straight to the node or policy group in
// use. The routing rules do not apply to it: the check is about the node,
// and its test URL may be on a list that goes direct (www.gstatic.com is in
// geosite-cn), or the last step may go direct.
const TagProbe = "probe-in"

// Probe is the address and account of the TagProbe inbound.
type Probe struct {
	Port     int
	User     string
	Password string
}

// ProbeDirectUser is a second account of the TagProbe inbound whose requests
// leave directly, past the node and the rules. With the TUN up a request of
// NextBox itself is taken by the TUN like any other and sent to the node;
// a subscription that has to be downloaded directly goes in here instead.
const ProbeDirectUser = "nextbox-direct"

type PolicyInput struct {
	Policy  store.Policy
	Members []store.Profile
}

const TagFakeIP = "dns-fakeip"

// Build generates the main config. It returns *MissingRuleSetsError when a
// required rule-set file has not been downloaded yet (see SkipMissingRuleSets).
func Build(in Input) (map[string]any, error) {
	s := in.Settings
	if in.Node == nil && s.RouteMode != "direct" {
		return nil, errors.New(i18n.T("请先选择一个节点"))
	}
	entries := withAdsFallback(Entries(s), in.RuleSetDir)
	// resolving names for the IP steps needs the list of foreign sites (see
	// ForeignSites); without it they are not resolved, as before 2.3
	resolve := needsResolve(entries)
	needed := RuleSets(entries)
	if resolve {
		needed = withRuleSet(needed, ForeignSites)
	}
	missing := MissingRuleSets(in.RuleSetDir, needed)
	if in.UnusedRuleSets != nil {
		*in.UnusedRuleSets = missing
	}
	if len(missing) > 0 {
		if !in.SkipMissingRuleSets {
			return nil, &MissingRuleSetsError{Names: missing}
		}
		entries = withoutSets(entries, missing)
		if slices.Contains(missing, ForeignSites) {
			resolve = false
		}
	}
	resolve = resolve && needsResolve(entries)

	// ---- outbounds ----
	outbounds := []any{}
	hasProxy := in.Node != nil
	policyTags := map[int64]string{}
	nodeTags := map[int64]string{}                   // the nodes loaded: the targets of store.NodeTarget
	nodes := newNodeDNS(s.DNSOverrides, in.GroupDNS) // what looks up the nodes' server names
	if hasProxy {
		// "proxy" is a selector over the loaded nodes: rules and DNS refer to
		// it, and switching nodes only changes what it points at.
		all, tags, ptags := in.Tags()
		used := map[string]bool{TagProxy: true, TagDirect: true}
		for _, tag := range tags {
			used[tag] = true
		}
		for _, tag := range ptags {
			used[tag] = true
		}
		ok := map[int64]bool{}
		var nodeOutbounds []any
		for _, n := range all {
			obs, groups, err := expand(n, tags[n.ID], in.Member, used)
			if err != nil {
				if n.ID == in.Node.ID {
					return nil, err
				}
				continue // a node that cannot be used: leave it out
			}
			bindInterface(obs, n, nodeInterface(n, in.Member), in.MissingNIC)
			if err := nodes.apply(obs, groups); err != nil {
				return nil, err
			}
			ok[n.ID] = true
			nodeTags[n.ID] = tags[n.ID]
			for _, ob := range obs {
				nodeOutbounds = append(nodeOutbounds, ob)
			}
		}
		var names []string
		for _, n := range in.Switchable() {
			if ok[n.ID] {
				names = append(names, tags[n.ID])
			}
		}
		selector := map[string]any{
			"type":      "selector",
			"tag":       TagProxy,
			"outbounds": names,
			"default":   tags[in.Node.ID],
		}
		outbounds = append(outbounds, selector)
		// the policy groups become choices of "proxy" too (after this loop),
		// so the connection can use one without a restart
		for _, pi := range in.Policies {
			var members []string
			def := ""
			// until the group's first test (right after connecting), the core
			// uses the member the last results say is best (startMembers)
			usable := make([]store.Profile, 0, len(pi.Members))
			for _, m := range pi.Members {
				if ok[m.ID] {
					usable = append(usable, m)
				}
			}
			ordered, start := startMembers(pi.Policy, usable)
			for _, m := range ordered {
				members = append(members, tags[m.ID])
				if m.ID == start {
					def = tags[m.ID]
				}
			}
			if len(members) == 0 {
				continue // its rules fall back to the selected node
			}
			tag := ptags[pi.Policy.ID]
			policyTags[pi.Policy.ID] = tag
			// a download-speed group is a selector too: NextBox tests it and
			// picks its member (autotest.Choose), starting from the last pick
			// so is a group with a member the user fixed
			pinned := false
			if pi.Policy.IsPinned() {
				for _, m := range ordered {
					if m.ID == pi.Policy.Pinned {
						def, pinned = tags[m.ID], true
					}
				}
			}
			if pi.Policy.Mode == store.PolicySelect || pi.Policy.Picked() || pinned {
				if def == "" {
					def = members[0]
				}
				outbounds = append(outbounds, map[string]any{"type": "selector", "tag": tag, "outbounds": members, "default": def})
			} else {
				// NextBox tests the group on its own clock (see autotest and
				// AutoTestGroups), so the core's interval never comes
				every := fmt.Sprintf("%dh", int(autotest.CoreInterval.Hours()))
				outbounds = append(outbounds, map[string]any{
					"type": "urltest", "tag": tag, "outbounds": members,
					"url": s.TestURL, "interval": every, "tolerance": 50,
					// sing-box refuses an interval longer than idle_timeout
					"idle_timeout": every,
				})
			}
		}
		for _, pi := range in.Policies {
			if tag, ok := policyTags[pi.Policy.ID]; ok {
				names = append(names, tag)
				if pi.Policy.ID == in.Main {
					selector["default"] = tag
				}
			}
		}
		selector["outbounds"] = names
		outbounds = append(outbounds, nodeOutbounds...)
	}
	outbounds = append(outbounds, keepAlive(map[string]any{"type": "direct", "tag": TagDirect}))

	// where an entry's traffic goes: an outbound tag, or "" to block it
	outboundOf := func(target string) string {
		switch target {
		case store.TargetBlock:
			return ""
		case store.TargetDirect:
			return TagDirect
		}
		if !hasProxy {
			return TagDirect
		}
		if tag, ok := policyTags[store.TargetPolicy(target)]; ok {
			return tag
		}
		if tag, ok := nodeTags[store.TargetNode(target)]; ok {
			return tag
		}
		return TagProxy
	}

	// the last step, "everything else": the selected node, or in rule mode
	// where the user sends it (direct, a policy group)
	final := TagProxy
	switch {
	case s.RouteMode == "direct" || !hasProxy:
		final = TagDirect
	case s.RouteMode == "rule":
		final = outboundOf(s.Final())
	}
	finalDirect := hasProxy && final == TagDirect

	// ---- dns ----
	directDNS, err := parseDNS(s.DirectDNS, TagDNSDirect)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("直连 DNS: %w"), err)
	}
	dnsServers := append([]any{directDNS}, nodes.dnsServers()...)
	subRemote := false // the remote DNS is the subscription's own
	dnsFinal := TagDNSDirect
	routingDNS := TagDNSRemote // what the lookup before routing asks with ResolveRemote
	// the subscription whose own DNS is the remote one (RemoteDNSGroup)
	var remoteGroup int64
	if hasProxy {
		main := in.Main
		if _, loaded := policyTags[main]; !loaded {
			main = 0 // the group has no member that can be used: the node it is
		}
		remoteGroup = in.RemoteDNSGroup(main, in.Node.GroupID)
	}
	if hasProxy && s.RouteMode != "direct" {
		// the subscription of what the connection uses may have its own
		// (switching to something with another one restarts the core)
		if d := in.GroupDNS[remoteGroup]; d.Remote != "" {
			remote, err := remoteServer(d.Remote, TagDNSRemote)
			if err != nil {
				return nil, fmt.Errorf(i18n.T("订阅专属 DNS: %w"), err)
			}
			dnsServers = append([]any{remote}, dnsServers...)
			subRemote = true
			// it answers the apps, but routing does not depend on it: an
			// airport's DNS that does not know a name (NXDOMAIN) made the
			// lookup before routing fail, and sing-box drops the connection
			// then, though the proxy would have found the name itself
			if s.ResolveDNS != store.ResolveDirect {
				global, err := remoteServer(s.RemoteDNS, TagDNSRouting)
				if err != nil {
					return nil, fmt.Errorf(i18n.T("远程 DNS: %w"), err)
				}
				dnsServers = append(dnsServers, global)
				routingDNS = TagDNSRouting
			}
		} else {
			remote, err := remoteServer(s.RemoteDNS, TagDNSRemote)
			if err != nil {
				return nil, fmt.Errorf(i18n.T("远程 DNS: %w"), err)
			}
			dnsServers = append([]any{remote}, dnsServers...)
		}
		dnsFinal = TagDNSRemote
	}
	// The remote DNS is asked through the node, and a node whose server does
	// not get to it left nobody to ask (NextBox-core's "backup"): the
	// subscription's own DNS falls back on the one of the settings, and that
	// one on the backup.
	dnsBackups := map[string]string{}
	if dnsFinal == TagDNSRemote {
		last, lastAddr := TagDNSRemote, s.RemoteDNS
		if subRemote {
			if routingDNS != TagDNSRouting {
				global, err := remoteServer(s.RemoteDNS, TagDNSRouting)
				if err != nil {
					return nil, fmt.Errorf(i18n.T("远程 DNS: %w"), err)
				}
				dnsServers = append(dnsServers, global)
			}
			dnsBackups[TagDNSRemote] = TagDNSRouting
			last = TagDNSRouting
		}
		if addr := BackupRemoteDNS(s); !sameDNS(addr, lastAddr) {
			backup, err := remoteServer(addr, TagDNSBackup)
			if err != nil {
				// an address that cannot be used (the settings check it when it is
				// saved; this one came some other way) must not keep the core
				// from starting: the backup is the one NextBox picks
				addr = AutoBackupDNS(s.RemoteDNS)
				backup, err = remoteServer(addr, TagDNSBackup)
			}
			if err == nil && !sameDNS(addr, lastAddr) {
				dnsServers = append(dnsServers, backup)
				dnsBackups[last] = TagDNSBackup
			}
		}
	}
	ov, err := dnsOverrides(subOverridesForFake(s, s.TunEnabled && s.TunFakeIP && dnsFinal == TagDNSRemote), hasProxy && s.RouteMode != "direct")
	if err != nil {
		return nil, err
	}
	if in.SkippedDNS != nil {
		*in.SkippedDNS = ov.skipped
	}
	dnsServers = append(dnsServers, ov.servers...)
	// The server of an override that gives no answer (a DoH server the network
	// in use does not let through, asked without the proxy) made every query
	// for its domains wait out the timeout, 6 to 10 seconds each (a stall
	// record of 2026-12-27). It is asked for 4 seconds, then the server every
	// other name goes to is, and the core leaves the silent one alone a while.
	for _, tag := range ov.tags {
		dnsBackups[tag] = dnsFinal
	}
	var tr *dnsTrace
	if in.DNSTrace != nil {
		tr = &dnsTrace{direct: s.DirectDNS, steps: append([]DNSStep{}, ov.steps...)}
		if dnsFinal == TagDNSRemote {
			tr.remote = s.RemoteDNS
			if d := in.GroupDNS[remoteGroup]; d.Remote != "" {
				tr.remote, tr.remoteSub = d.Remote, true
			}
		}
	}
	// FakeIP only makes sense when the core sees the DNS queries (TUN)
	fakeIP := s.TunEnabled && s.TunFakeIP && dnsFinal == TagDNSRemote
	if fakeIP {
		dnsServers = append(dnsServers, map[string]any{
			"type": "fakeip", "tag": TagFakeIP,
			"inet4_range": "198.18.0.0/15", "inet6_range": "fc00::/18",
		})
	}
	// the names not resolved before routing: known foreign sites, and those
	// of the mainland China list when the "cn" step uses it
	resolveSkip := []string{ForeignSites}
	if slices.Contains(RuleSets(entries), ChinaSites) {
		resolveSkip = append(resolveSkip, ChinaSites)
	}
	smart := resolve && s.ResolveDNS == store.ResolveSmart && dnsFinal == TagDNSRemote && !finalDirect &&
		slices.Contains(RuleSets(entries), ChinaIPs)
	dnsRules := []any{}
	// The steps in the user's order, as in the route rules: a step that lets a
	// name through wins over a blocking step below it. (Up to 3.1.1 every
	// blocking step came first here, and "ok.example.com → direct" above
	// "example.com → block" was refused wherever the apps ask the core for
	// their addresses: in TUN mode, and on Android.)
	blockBelow := func(i int) bool {
		for _, e := range entries[i+1:] {
			if e.Target == store.TargetBlock && e.dnsRule() != nil {
				return true
			}
		}
		return false
	}
	// The names that never get a fake address are asked of the direct DNS
	// from the first step that answers on, once no blocking step is left
	// below: one of them that a blocking step covers is refused like any
	// other name, above or below (with the rule in front of the first
	// answering step, "time.b.com" excluded got its address though
	// "b.com → block" stood two steps down). Until then a step that would
	// answer with a fake address or the remote DNS sends the excluded names
	// among its own to the direct DNS itself (excludedOf).
	excl := fakeIPExclusions(s.FakeIPExclude)
	excluded := !fakeIP || len(excl) == 0
	exclude := func() {
		if excluded {
			return
		}
		excluded = true
		dnsRules = append(dnsRules, map[string]any{"domain_suffix": excl, "server": TagDNSDirect})
		tr.add(tr.server(DNSStep{Kind: "fakeip-exclude", Values: excl}, TagDNSDirect))
	}
	excludedOf := func(e Entry) map[string]any {
		return map[string]any{"type": "logical", "mode": "and", "server": TagDNSDirect,
			"rules": []any{e.dnsRule(), map[string]any{"domain_suffix": excl}}}
	}
	for i, e := range entries {
		r := e.dnsRule()
		if r == nil {
			continue
		}
		if e.Target == store.TargetBlock {
			r["action"] = "reject"
			dnsRules = append(dnsRules, r)
			st := entryStep(e)
			st.Server = "block"
			tr.add(st)
			continue
		}
		// (without a remote DNS every name is asked of the direct one, and the
		// only step there can be is ad blocking: see Entries)
		if dnsFinal != TagDNSRemote {
			continue
		}
		direct := outboundOf(e.Target) == TagDirect
		switch {
		case excluded:
		case !blockBelow(i):
			exclude()
		case !direct:
			dnsRules = append(dnsRules, excludedOf(e))
		}
		switch {
		case direct:
			r["server"] = TagDNSDirect
		case fakeIP:
			r["server"] = TagFakeIP
			setField(r, "query_type", []string{"A", "AAAA"})
		default:
			r["server"] = TagDNSRemote
		}
		dnsRules = append(dnsRules, r)
		tr.add(tr.server(entryStep(e), r["server"].(string)))
		// a fake address answers A and AAAA only: the step's other queries
		// (HTTPS, TXT) must not go on to a blocking step below it
		if r["server"] == TagFakeIP && blockBelow(i) {
			rest := e.dnsRule()
			rest["server"] = TagDNSRemote
			dnsRules = append(dnsRules, rest)
		}
	}
	exclude()
	if dnsFinal == TagDNSRemote {
		// ResolveSmart: the names no step's list knows are asked of the
		// direct DNS first, and its answer kept when it is in mainland China;
		// the other ones go on to the remote DNS (or a fake IP). The lookup
		// before routing goes through these rules too (FakeIP is skipped for it).
		if smart {
			dnsRules = append(dnsRules,
				map[string]any{"rule_set": resolveSkip, "invert": true, "action": "evaluate", "server": TagDNSDirect},
				map[string]any{"match_response": true, "rule_set": []string{ChinaIPs}, "action": "respond"},
			)
			tr.add(DNSStep{Kind: "smart", Server: "smart", Addr: s.DirectDNS})
			// a subscription's own remote DNS may not know a name (NXDOMAIN),
			// which made the lookup before routing fail: the global one answers
			if routingDNS != TagDNSRemote && !fakeIP {
				dnsRules = append(dnsRules, map[string]any{"rule_set": resolveSkip, "invert": true, "server": routingDNS})
			}
		}
		if fakeIP && !finalDirect {
			dnsRules = append(dnsRules, map[string]any{"query_type": []string{"A", "AAAA"}, "server": TagFakeIP})
			tr.add(DNSStep{Kind: "fakeip", Server: "fakeip"})
		}
	}
	// traffic no step matched goes direct: its names are resolved the way
	// sites are reached from here (the steps sending traffic to a node keep
	// the remote DNS through the rules above)
	finalDNS := dnsFinal
	if finalDirect {
		finalDNS = TagDNSDirect
	}
	if tr != nil {
		tr.add(tr.server(DNSStep{Kind: "final", OtherTypes: fakeIP && !finalDirect}, finalDNS))
		// the nodes' own addresses: the direct DNS (default_domain_resolver),
		// or a subscription's or an override's server for some of them
		tr.add(tr.server(DNSStep{Kind: "node", Sub: len(nodes.dnsServers()) > 0}, TagDNSDirect))
		*in.DNSTrace = tr.steps
	}
	strategy := "ipv4_only"
	if s.EnableIPv6 {
		strategy = "prefer_ipv4"
	}
	dns := map[string]any{
		"servers":  dnsServers,
		"rules":    append(ov.dnsRules, dnsRules...), // overrides first
		"final":    finalDNS,
		"strategy": strategy,
	}
	if len(dnsBackups) > 0 {
		dns["backup"] = dnsBackups
	}

	// ---- inbounds ----
	listen := s.ListenAddress
	if s.AllowLAN {
		listen = "::"
	}
	inbounds := []any{map[string]any{
		"type":        "mixed",
		"tag":         "mixed-in",
		"listen":      listen,
		"listen_port": s.MixedPort,
	}}
	if s.TunEnabled {
		address := []string{"172.19.0.1/30"}
		if s.EnableIPv6 {
			address = append(address, "fdfe:dcba:9876::1/126")
		}
		inbounds = append(inbounds, map[string]any{
			"type":           "tun",
			"tag":            "tun-in",
			"interface_name": "NextBox",
			"address":        address,
			"mtu":            s.TunMTU,
			"auto_route":     true,
			"strict_route":   s.TunStrictRoute,
			// no "stack": since sing-box 1.15 the TUN has one TCP/IP stack of its
			// own and the option is deprecated (Settings.TunStack is kept only so
			// that old settings files still load)
		})
		if excl, _ := ParseCIDRs(s.TunExclude); len(excl) > 0 {
			inbounds[len(inbounds)-1].(map[string]any)["route_exclude_address"] = excl
		}
	}
	if in.Probe != nil {
		inbounds = append(inbounds, map[string]any{
			"type": "mixed", "tag": TagProbe, "listen": "127.0.0.1", "listen_port": in.Probe.Port,
			"users": []any{
				map[string]any{"username": in.Probe.User, "password": in.Probe.Password},
				map[string]any{"username": ProbeDirectUser, "password": in.Probe.Password},
			},
		})
	}

	// ---- route ----
	routeRules := []any{}
	if in.Probe != nil {
		// the exit check is about the node in use, whatever the rules say
		// (in direct mode there is none: it goes direct like everything)
		probeTo := TagProxy
		if s.RouteMode == "direct" || !hasProxy {
			probeTo = TagDirect
		}
		routeRules = append(routeRules,
			map[string]any{"inbound": TagProbe, "auth_user": []string{ProbeDirectUser}, "outbound": TagDirect},
			map[string]any{"inbound": TagProbe, "outbound": probeTo})
	}
	if s.Sniff {
		routeRules = append(routeRules, map[string]any{"action": "sniff"})
	}
	routeRules = append(routeRules, map[string]any{"protocol": "dns", "action": "hijack-dns"})
	// the overridden domains get their addresses first: a LAN address then
	// goes direct like any other
	routeRules = append(routeRules, ov.routeRules...)
	// LAN addresses first, then the excluded ranges (direct as well, for the
	// system proxy; in TUN mode they do not reach the core at all), then the
	// steps in the user's order
	routeRules = append(routeRules, map[string]any{"ip_is_private": true, "outbound": TagDirect})
	if excl, _ := ParseCIDRs(s.TunExclude); len(excl) > 0 {
		routeRules = append(routeRules, map[string]any{"ip_cidr": excl, "outbound": TagDirect})
	}
	resolved := false
	for _, e := range entries {
		r := e.routeRule()
		if r == nil {
			continue
		}
		// A connection to a domain name (the system proxy always gets
		// those) has no IP to compare with IP ranges and IP rule-sets until
		// the name is resolved: without this, "bypass mainland China" only
		// knew the domains of geosite-cn. Connections to IP addresses are
		// left as they are.
		//
		// The core then sends the connection to the resolved address, also
		// through the proxy. Known foreign sites are therefore not resolved
		// here (a wrong answer of the direct DNS for a blocked site sent the
		// proxy to a wrong address): they keep their names. Settings.ResolveDNS
		// picks the server: the direct DNS answers the way a site is reached
		// from here (Chinese CDNs), the remote one is never tampered with.
		//
		// Domains of the mainland China list are not resolved either: they
		// go direct by name in the "cn" step, and the remote DNS would answer
		// them with addresses abroad, which the direct connection then used
		// (10 times slower than without the bypass).
		if resolve && !resolved && e.hasIP() {
			resolved = true
			server := TagDNSDirect
			switch {
			case smart:
				server = "" // the DNS rules: the direct DNS for China, else the remote one
			case s.ResolveDNS != store.ResolveDirect && dnsFinal == TagDNSRemote:
				server = routingDNS
			}
			routeRules = append(routeRules, ov.withoutOverridden(map[string]any{"rule_set": resolveSkip, "invert": true}, server))
		}
		if ob := outboundOf(e.Target); ob == "" {
			r["action"] = "reject"
		} else {
			// each step goes through an outbound of its own (StepTag), so
			// that the connections page can tell which one matched
			tag := StepTag(e)
			outbounds = append(outbounds, map[string]any{"type": "selector", "tag": tag, "outbounds": []string{ob}})
			r["outbound"] = tag
		}
		routeRules = append(routeRules, r)
	}
	ruleSets := []any{}
	setNames := RuleSets(entries)
	if resolved {
		// a rule may name this list itself ("GEOSITE,geolocation-!cn" of a
		// subscription's rules): the core refuses a tag defined twice
		setNames = withRuleSet(setNames, ForeignSites)
	}
	for _, name := range setNames {
		ruleSets = append(ruleSets, map[string]any{
			"type":   "local",
			"tag":    name,
			"format": "binary",
			"path":   filepath.Join(in.RuleSetDir, name+".srs"),
		})
	}

	cacheFile := map[string]any{"enabled": true, "path": "cache.db"}
	if fakeIP {
		cacheFile["store_fakeip"] = true
	}
	cfg := map[string]any{
		"log":       map[string]any{"level": s.LogLevel, "timestamp": true},
		"dns":       dns,
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"route": map[string]any{
			"rules":                   routeRules,
			"rule_set":                ruleSets,
			"final":                   final,
			"auto_detect_interface":   bindDefault(s),
			"find_process":            s.FindProcess || usesProcess(entries),
			"default_domain_resolver": TagDNSDirect,
		},
		"experimental": map[string]any{
			"clash_api": map[string]any{
				"external_controller": in.ClashAPI,
				"secret":              in.Secret,
			},
			"cache_file": cacheFile,
		},
	}
	if in.DebugListen != "" {
		cfg["experimental"].(map[string]any)["debug"] = map[string]any{"listen": in.DebugListen}
	}
	withBootstrap(cfg, s.DNSOverrides)
	withEndpoints(cfg)
	if err := withGost(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// ParseCIDRs reads a list of IP ranges, one per line ("#" starts a
// comment); a single address becomes a /32 or /128 range. bad lists the
// lines that are neither, numbered from 1.
func ParseCIDRs(text string) (out []string, bad []int) {
	seen := map[string]bool{}
	for i, line := range strings.Split(text, "\n") {
		if c := strings.Index(line, "#"); c >= 0 {
			line = line[:c]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var v string
		if p, err := netip.ParsePrefix(line); err == nil {
			v = p.Masked().String()
		} else if a, err := netip.ParseAddr(line); err == nil {
			v = netip.PrefixFrom(a, a.BitLen()).String()
		} else {
			bad = append(bad, i+1)
			continue
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out, bad
}

func fakeIPExclusions(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimPrefix(strings.TrimSpace(line), "."); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, strings.ToLower(line))
		}
	}
	return out
}

// Tags returns every node the config loads (the switchable ones first, then
// the members of policy groups), their outbound tags, and the tags of the
// policy groups. Switchable nodes get the same tags as from NodeTags alone.
func (in Input) Tags() (all []store.Profile, nodeTags, policyTags map[int64]string) {
	all = in.Switchable()
	seen := map[int64]bool{}
	for _, n := range all {
		seen[n.ID] = true
	}
	for _, pi := range in.Policies {
		for _, m := range pi.Members {
			if !seen[m.ID] {
				seen[m.ID] = true
				all = append(all, m)
			}
		}
	}
	for _, n := range in.Pinned {
		if !seen[n.ID] {
			seen[n.ID] = true
			all = append(all, n)
		}
	}
	nodeTags = NodeTags(all)
	used := map[string]bool{TagProxy: true, TagDirect: true}
	for _, t := range nodeTags {
		used[t] = true
	}
	policyTags = map[int64]string{}
	for _, pi := range in.Policies {
		tag := nameTag(pi.Policy.Name, pi.Policy.ID)
		for tag == "" || used[tag] {
			tag = strings.TrimSpace(tag + " #" + strconv.FormatInt(pi.Policy.ID, 10))
		}
		used[tag] = true
		policyTags[pi.Policy.ID] = tag
	}
	return all, nodeTags, policyTags
}

// RemoteDNSGroup is the subscription (group ID) whose own DNS is the remote
// DNS of a connection: the one of the node in use (nodeGroup is its group),
// or, when the connection uses the policy group policy of in.Policies, the
// one all its members come from. 0 is the DNS of the settings: the
// subscription has none of its own, or the group's members come from
// several. (Up to 3.1.1 it was always the selected node's, also while a
// policy group of another subscription's nodes carried the traffic: their
// names were asked of a DNS that may only answer for its own airport.)
//
// The remote DNS is part of the config, so going over to a node or policy
// group with another one needs the core restarted; the apps compare this.
func (in Input) RemoteDNSGroup(policy, nodeGroup int64) int64 {
	group := nodeGroup
	for _, pi := range in.Policies {
		if policy == 0 || pi.Policy.ID != policy || len(pi.Members) == 0 {
			continue
		}
		group = pi.Members[0].GroupID
		for _, m := range pi.Members {
			if m.GroupID != group {
				return 0
			}
		}
		break
	}
	if in.GroupDNS[group].Remote == "" {
		return 0
	}
	return group
}

// Switchable returns the nodes the config is built with: the selected node
// first, then the others without duplicates.
func (in Input) Switchable() []store.Profile {
	if in.Node == nil {
		return nil
	}
	nodes := []store.Profile{*in.Node}
	seen := map[int64]bool{in.Node.ID: true}
	for _, n := range in.Nodes {
		if !seen[n.ID] {
			seen[n.ID] = true
			nodes = append(nodes, n)
		}
	}
	return nodes
}

// NodeTags gives every node a unique outbound tag. The node name is used
// where possible, because the tag is what the connection list shows.
func NodeTags(nodes []store.Profile) map[int64]string {
	used := map[string]bool{TagProxy: true, TagDirect: true}
	tags := make(map[int64]string, len(nodes))
	for _, n := range nodes {
		tag := nameTag(n.Name, n.ID)
		for tag == "" || used[tag] {
			tag = strings.TrimSpace(tag + " #" + strconv.FormatInt(n.ID, 10))
		}
		used[tag] = true
		tags[n.ID] = tag
	}
	return tags
}

// nameTag is the outbound tag a node or policy group gets from its name. A
// name that begins like the tags of the routing steps (StepTag), which are
// NextBox's own, gets its ID added as a name already taken does: a node
// called "nb-step:rule:0" was a second outbound with the first rule's tag,
// and the core refused to start.
func nameTag(name string, id int64) string {
	tag := strings.TrimSpace(name)
	if strings.HasPrefix(tag, stepTagPrefix) {
		tag += " #" + strconv.FormatInt(id, 10)
	}
	return tag
}

// ChainError explains why a chain proxy cannot be used.
type ChainError struct {
	Chain string // name of the chain proxy
	Hop   int    // 1-based position of the offending member, 0 for the chain itself
	Msg   string
}

func (e *ChainError) Error() string {
	if e.Hop == 0 {
		return fmt.Sprintf(i18n.T("链式代理“%s”：%s"), e.Chain, e.Msg)
	}
	return fmt.Sprintf(i18n.T("链式代理“%s”的第 %d 跳：%s"), e.Chain, e.Hop, e.Msg)
}

// startMembers orders the members of a policy group for the core and picks
// the one a selector starts with, from the last test results the nodes keep:
// a latency group lists the lowest latency first (a urltest uses its first
// member until it has tested them); a download-speed group starts with its
// last pick, else with the member autotest.Choose takes from the results; a
// fallback group keeps its order and starts with the first that answered
// last time. start is 0 for the selector's own default (the first member).
func startMembers(p store.Policy, members []store.Profile) (ordered []store.Profile, start int64) {
	ordered = members
	lat := map[int64]int{}
	speed := map[int64]int64{}
	for _, m := range members {
		if m.Latency > 0 || m.Latency < 0 {
			lat[m.ID] = m.Latency
		}
		if m.Speed > 0 {
			speed[m.ID] = m.Speed
		}
	}
	switch p.Mode {
	case store.PolicyAuto:
		ordered = slices.Clone(members)
		rank := func(m store.Profile) int {
			if m.Latency > 0 {
				return m.Latency
			}
			if m.Latency == 0 {
				return 1 << 30 // untested, before the failed ones
			}
			return 1<<30 + 1
		}
		slices.SortStableFunc(ordered, func(a, b store.Profile) int { return rank(a) - rank(b) })
	case store.PolicySpeed:
		for _, m := range members {
			if m.ID == p.Selected {
				return ordered, p.Selected
			}
		}
		start = autotest.Choose(0, lat, speed)
	case store.PolicyFallback:
		start = autotest.ChooseFirst(idsOf(members), lat)
	default:
		start = p.Selected
	}
	return ordered, start
}

func idsOf(ps []store.Profile) []int64 {
	out := make([]int64, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	return out
}

// Expand returns the outbounds for one profile: one for a plain node, one per
// hop for a chain proxy. The last outbound (the exit) gets tag; the hops
// before it get "tag / n" and each dials through the one before it. used
// holds the tags already taken and receives the hop tags (it may be nil).
func Expand(p store.Profile, tag string, member func(int64) (store.Profile, bool), used map[string]bool) ([]map[string]any, error) {
	obs, _, err := expand(p, tag, member, used)
	return obs, err
}

// expand is Expand that also gives the subscription (group ID) each
// outbound comes from: a chain's hops may come from several.
func expand(p store.Profile, tag string, member func(int64) (store.Profile, bool), used map[string]bool) ([]map[string]any, []int64, error) {
	if !p.IsChain() {
		// a node that dials through another (Clash dialer-proxy, relay)
		// is a chain of its own; so is one whose group gives its nodes a
		// front or a landing node (Profile.Front, Profile.Landing)
		hops := link.Hops(p.Outbound)
		hopGroups := repeatGroup(p.GroupID, len(hops))
		through := func(id int64, before bool) {
			if id == 0 || member == nil {
				return
			}
			m, ok := member(id)
			if !ok || m.IsChain() || len(m.Outbound) == 0 {
				return
			}
			h := link.Hops(m.Outbound)
			g := repeatGroup(m.GroupID, len(h))
			if before {
				hops, hopGroups = append(h, hops...), append(g, hopGroups...)
			} else {
				hops, hopGroups = append(hops, h...), append(hopGroups, g...)
			}
		}
		through(p.Front, true)
		through(p.Landing, false)
		if len(hops) > store.MaxChainLength {
			return nil, nil, &ChainError{Chain: p.Name, Msg: fmt.Sprintf(i18n.T("加上前置和落地代理后超过 %d 跳"), store.MaxChainLength)}
		}
		if len(hops) > 1 {
			out, groups := expandHops(hops, hopGroups, tag, used)
			return out, groups, nil
		}
		obs := withTransport(withTag(p.Outbound, tag), used)
		return obs, repeatGroup(p.GroupID, len(obs)), nil
	}
	if len(p.Chain) < store.MinChainLength || len(p.Chain) > store.MaxChainLength {
		return nil, nil, &ChainError{Chain: p.Name, Msg: fmt.Sprintf(i18n.T("需要 %d 到 %d 个节点"), store.MinChainLength, store.MaxChainLength)}
	}
	var hops []map[string]any
	var hopGroups []int64
	for i, id := range p.Chain {
		var m store.Profile
		ok := false
		if member != nil {
			m, ok = member(id)
		}
		switch {
		case !ok:
			return nil, nil, &ChainError{Chain: p.Name, Hop: i + 1, Msg: i18n.T("节点已不存在")}
		case m.IsChain():
			return nil, nil, &ChainError{Chain: p.Name, Hop: i + 1, Msg: i18n.T("不能是另一个链式代理")}
		}
		// a member that dials through another node brings its hops along
		h := link.Hops(m.Outbound)
		hops = append(hops, h...)
		hopGroups = append(hopGroups, repeatGroup(m.GroupID, len(h))...)
	}
	if len(hops) > store.MaxChainLength {
		return nil, nil, &ChainError{Chain: p.Name, Msg: fmt.Sprintf(i18n.T("需要 %d 到 %d 个节点"), store.MinChainLength, store.MaxChainLength)}
	}
	out, groups := expandHops(hops, hopGroups, tag, used)
	return out, groups, nil
}

// expandHops makes the outbounds of a chain from its hops in dialing order
// (groups[i] the subscription of hops[i]): the exit gets tag, the hops
// before it "tag / n", and each dials through the one before it. It also
// gives the subscription of each outbound (a hop with its own transport,
// ShadowTLS, is two).
func expandHops(hops []map[string]any, groups []int64, tag string, used map[string]bool) ([]map[string]any, []int64) {
	out := make([]map[string]any, 0, len(hops))
	var obGroups []int64
	prev := ""
	for i, m := range hops {
		hopTag := tag
		if i < len(hops)-1 {
			hopTag = tag + " / " + strconv.Itoa(i+1)
			for used != nil && used[hopTag] {
				hopTag += "'"
			}
		}
		if used != nil {
			used[hopTag] = true
		}
		ob := withTag(m, hopTag)
		delete(ob, "detour") // the chain decides how each hop is reached
		hop := withTransport(ob, used)
		if prev != "" {
			hop[0]["detour"] = prev // the first outbound of the hop dials out
		}
		out = append(out, hop...)
		obGroups = append(obGroups, repeatGroup(groups[i], len(hop))...)
		prev = hopTag
	}
	return out, obGroups
}

func repeatGroup(id int64, n int) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = id
	}
	return out
}

// withTransport splits a Shadowsocks node with ShadowTLS in front (the
// "shadowtls" field written by the share-link parser) into a shadowtls
// outbound and the shadowsocks outbound that dials through it. Other nodes
// come back as they are. The outbound that connects first comes first.
func withTransport(ob map[string]any, used map[string]bool) []map[string]any {
	st, ok := ob["shadowtls"].(map[string]any)
	if !ok {
		return []map[string]any{ob}
	}
	delete(ob, "shadowtls")
	tag, _ := ob["tag"].(string)
	stTag := tag + " / shadowtls"
	for used != nil && used[stTag] {
		stTag += "'"
	}
	if used != nil {
		used[stTag] = true
	}
	tls := map[string]any{"enabled": true}
	if sni, _ := st["server_name"].(string); sni != "" {
		tls["server_name"] = sni
	}
	if fp, _ := st["fingerprint"].(string); link.UTLSFingerprint(fp) != "" {
		tls["utls"] = map[string]any{"enabled": true, "fingerprint": link.UTLSFingerprint(fp)}
	}
	out := map[string]any{
		"type": "shadowtls", "tag": stTag,
		"server": ob["server"], "server_port": ob["server_port"],
		"version": st["version"], "tls": tls,
	}
	if pw, ok := st["password"]; ok {
		out["password"] = pw
	}
	if d, ok := ob["detour"]; ok {
		out["detour"] = d
	}
	ob["detour"] = stTag
	return []map[string]any{out, ob}
}

// withTag copies an outbound with its tag, with the options the core
// refuses put right (link.ForCore), also for nodes saved by an older version.
func withTag(outbound map[string]any, tag string) map[string]any {
	outbound = link.ForCore(outbound)
	ob := make(map[string]any, len(outbound)+1)
	for k, v := range outbound {
		if k != link.ViaKey {
			ob[k] = v
		}
	}
	ob["tag"] = tag
	// An OpenVPN node connects when something is sent through it, not when
	// the core starts: as a member of a group it would log in (or fail to,
	// with no account filled in) without ever being used, and as the node in
	// use its first request waits for the tunnel instead of being refused.
	if ob["type"] == "openvpn-client" {
		if _, ok := ob["on_demand"]; !ok {
			ob["on_demand"] = true
		}
	}
	return keepAlive(quicIdle(ob))
}

// QUICIdle is after how long without a packet from the server a TUIC or
// Hysteria node's connection counts as dead. Such a node carries everything
// on one QUIC connection; when its path dies (a mobile network that moves
// the port, UDP that is throttled) neither side is told, and the core's own
// 30 seconds held every request until then (the stall record of
// 2026-12-29). The nodes' own keep-alive (10 s) keeps a quiet connection
// well inside it. Measured with a path cut silently: through again after
// 15.7 s in place of 30.7 s, and a connection left quiet for 45 s stays.
//
// Not Hysteria2: its handshake imitates Chrome's, whose 30 seconds are part
// of the imitation, and the core keeps to them whatever is asked
// (quic-go's chromeMaxIdleTimeout). There the stall monitor's reset acts.
const QUICIdle = "15s"

func quicIdle(ob map[string]any) map[string]any {
	switch ob["type"] {
	case "tuic", "hysteria":
		if _, ok := ob["idle_timeout"]; !ok {
			ob["idle_timeout"] = QUICIdle
		}
	}
	return ob
}

// TCP keep-alive of the outbounds, as Clash clients set it: the probes start
// after 15 seconds idle and repeat every 30 (the core's own are 5 minutes and
// 75 seconds). Mobile networks drop idle connections within a few minutes,
// which left long connections (messaging, push) dead until they timed out.
const (
	KeepAliveIdle     = "15s"
	KeepAliveInterval = "30s"
)

// keepAlive sets the TCP keep-alive of an outbound that dials TCP, unless it
// has its own. A hop that dials through another (detour) ignores it.
func keepAlive(ob map[string]any) map[string]any {
	switch ob["type"] {
	case "wireguard", "openvpn-client", "selector", "urltest", "block", "dns":
		return ob
	}
	if _, ok := ob["tcp_keep_alive"]; !ok {
		ob["tcp_keep_alive"] = KeepAliveIdle
	}
	if _, ok := ob["tcp_keep_alive_interval"]; !ok {
		ob["tcp_keep_alive_interval"] = KeepAliveInterval
	}
	return ob
}

// BuildTest generates a config for latency tests: one outbound per node (one
// per hop for a chain proxy) and a single local mixed inbound. Each node is
// reached by authenticating with its own username (see TestUser), so one port
// serves every node. member looks up the members of chain proxies.
// groupDNS (may be nil) are the subscriptions' own DNS servers, used to
// look up their nodes' server names as in the main config.
func BuildTest(s store.Settings, nodes []store.Profile, member func(int64) (store.Profile, bool), groupDNS map[int64]store.GroupDNS, clashAPI, secret string, port int) (map[string]any, error) {
	directDNS, err := parseDNS(s.DirectDNS, TagDNSDirect)
	if err != nil {
		return nil, err
	}
	outbounds := []any{}
	users := []any{}
	rules := []any{}
	var tunnelDNS, dnsRules []any
	used := map[string]bool{TagDirect: true}
	for _, n := range nodes {
		used[TestTag(n.ID)] = true
	}
	resolve := newNodeDNS(s.DNSOverrides, groupDNS) // as in the main config
	for _, n := range nodes {
		obs, groups, err := expand(n, TestTag(n.ID), member, used)
		if err != nil {
			return nil, err
		}
		bindInterface(obs, n, nodeInterface(n, member), nil)
		if err := resolve.apply(obs, groups); err != nil {
			return nil, err
		}
		for _, ob := range obs {
			outbounds = append(outbounds, ob)
		}
		users = append(users, map[string]any{"username": TestUser(n.ID), "password": secret})
		rules = append(rules, map[string]any{"auth_user": []string{TestUser(n.ID)}, "outbound": TestTag(n.ID)})
		// A tunnel that carries IP packets (WireGuard, MASQUE) is given addresses, not names:
		// the core looks the test's host up itself. Asked of the direct DNS server, the answer
		// is the one for here, not for where the tunnel ends, and the test fails as often as
		// not. So the name is asked through the tunnel, as it is while connected.
		for _, ob := range obs {
			if ob["tag"] != TestTag(n.ID) || !endpointTypes[str(ob["type"])] {
				continue
			}
			// An OpenVPN client refuses every connection until its tunnel is
			// up ("endpoint is not ready yet"), which a test that starts at
			// once always meets. On demand, the first request waits for the
			// tunnel instead (the time measured is the second request's).
			if str(ob["type"]) == "openvpn-client" {
				ob["on_demand"] = true
			}
			through, err := parseDNS(s.RemoteDNS, "dns-"+TestTag(n.ID))
			if err != nil || through["type"] == "local" || through["type"] == "dhcp" {
				through, _ = parseDNS("https://1.1.1.1/dns-query", "dns-"+TestTag(n.ID))
			}
			through["detour"] = TestTag(n.ID)
			directResolver(through)
			tunnelDNS = append(tunnelDNS, through)
			dnsRules = append(dnsRules, map[string]any{"auth_user": []string{TestUser(n.ID)}, "server": through["tag"]})
		}
	}
	outbounds = append(outbounds, keepAlive(map[string]any{"type": "direct", "tag": TagDirect}))
	strategy := "ipv4_only"
	if s.EnableIPv6 {
		strategy = "prefer_ipv4"
	}
	cfg := map[string]any{
		"log": map[string]any{"level": "error", "timestamp": true},
		"dns": map[string]any{"servers": append(append([]any{directDNS}, resolve.dnsServers()...), tunnelDNS...), "strategy": strategy},
		"inbounds": []any{map[string]any{
			"type":        "mixed",
			"tag":         "test-in",
			"listen":      "127.0.0.1",
			"listen_port": port,
			"users":       users,
		}},
		"outbounds": outbounds,
		"route": map[string]any{
			"rules":                   rules,
			"final":                   TagDirect,
			"auto_detect_interface":   bindDefault(s),
			"default_domain_resolver": TagDNSDirect,
		},
		"experimental": map[string]any{
			"clash_api": map[string]any{"external_controller": clashAPI, "secret": secret},
		},
	}
	// with the TUN on, the system's default route is the TUN: the tests bind
	// to the adapter behind it, or their connections would go through the
	// running core (and its fake addresses)
	if s.TunEnabled {
		if nic := physicalDefault(); nic != "" {
			route := cfg["route"].(map[string]any)
			delete(route, "auto_detect_interface")
			route["default_interface"] = nic
		}
	}
	if len(dnsRules) > 0 {
		dns := cfg["dns"].(map[string]any)
		dns["rules"] = dnsRules
		dns["final"] = TagDNSDirect
	}
	withBootstrap(cfg, s.DNSOverrides)
	if s.TunEnabled {
		tunSafeDNS(cfg) // tundns.go
	}
	withEndpoints(cfg)
	if err := withGost(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func TestTag(id int64) string { return "node-" + strconv.FormatInt(id, 10) }

// TestUser is the inbound username that routes a test request to node id.
func TestUser(id int64) string { return "n" + strconv.FormatInt(id, 10) }

// remoteServer is a remote DNS server (asked through the proxy) at addr.
func remoteServer(addr, tag string) (map[string]any, error) {
	srv, err := parseDNS(addr, tag)
	if err != nil {
		return nil, err
	}
	if srv["type"] != "local" {
		srv["detour"] = TagProxy
		directResolver(srv)
	}
	return srv, nil
}

// ---- DNS address parsing ----

// parseDNS accepts "local", "dhcp", "1.1.1.1", "udp://", "tcp://", "tls://",
// "quic://", "https://" and "h3://" addresses.
func parseDNS(addr, tag string) (map[string]any, error) {
	addr = strings.TrimSpace(addr)
	switch strings.ToLower(addr) {
	case "", "local":
		return map[string]any{"type": "local", "tag": tag}, nil
	case "dhcp", "dhcp://auto":
		return map[string]any{"type": "dhcp", "tag": tag}, nil
	}
	if !strings.Contains(addr, "://") {
		addr = "udp://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil {
		return nil, err
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf(i18n.T("无效 DNS 地址 %q"), addr)
	}
	// (the core calls DNS over HTTP/3 "h3"; up to 3.1.0 this said "http3",
	// which the core refuses, and with it the whole configuration)
	types := map[string]string{"udp": "udp", "tcp": "tcp", "tls": "tls", "quic": "quic", "https": "https", "h3": "h3"}
	typ, ok := types[strings.ToLower(u.Scheme)]
	if !ok {
		return nil, fmt.Errorf(i18n.T("不支持的 DNS 协议 %q"), u.Scheme)
	}
	server := map[string]any{"type": typ, "tag": tag, "server": u.Hostname()}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil {
			return nil, fmt.Errorf(i18n.T("无效 DNS 端口 %q"), u.Port())
		}
		server["server_port"] = port
	}
	if (typ == "https" || typ == "h3") && u.Path != "" && u.Path != "/dns-query" {
		server["path"] = u.Path
	}
	return server, nil
}

type MissingRuleSetsError struct{ Names []string }

func (e *MissingRuleSetsError) Error() string {
	return i18n.T("缺少规则集: ") + strings.Join(e.Names, ", ")
}

// MissingRuleSets lists the rule-sets of names whose files are not in dir.
// One downloaded from an address must also have been looked at when it was
// downloaded (ruleset.Valid): a file that an earlier version made from
// whatever the address answered with is not there.
func MissingRuleSets(dir string, names []string) []string {
	var missing []string
	for _, n := range names {
		if !HasRuleSet(dir, n) {
			missing = append(missing, n)
		}
	}
	return missing
}

// HasRuleSet reports whether the file of a rule-set is in dir and can be
// used (see MissingRuleSets).
func HasRuleSet(dir, name string) bool {
	if IsURLRuleSet(name) {
		return ruleset.Valid(dir, name)
	}
	st, err := os.Stat(filepath.Join(dir, name+".srs"))
	return err == nil && st.Size() > 0
}

// RuleSetURL expands the mirror template ({kind} = geoip|geosite, {name} = rule-set tag).
func RuleSetURL(mirror, name string) string {
	kind := "geosite"
	if strings.HasPrefix(name, "geoip-") {
		kind = "geoip"
	}
	return strings.NewReplacer("{kind}", kind, "{name}", name).Replace(mirror)
}

// AutoTestGroups lists the automatic policy groups of a config built from in
// (those in the config: a group without usable members is left out), with
// when to test them, for the clock that tests them (autotest).
func AutoTestGroups(in Input, cfg map[string]any) []autotest.Group {
	_, ntags, ptags := in.Tags()
	inConfig := map[string]bool{}
	// (WireGuard, WARP, MASQUE and OpenVPN nodes are endpoints in the config,
	// see withEndpoints: members of a group like any other)
	for _, key := range []string{"outbounds", "endpoints"} {
		obs, _ := cfg[key].([]any)
		for _, ob := range obs {
			m, _ := ob.(map[string]any)
			if tag, _ := m["tag"].(string); tag != "" {
				inConfig[tag] = true
			}
		}
	}
	var out []autotest.Group
	for _, pi := range in.Policies {
		p := pi.Policy
		tag := ptags[p.ID]
		if !p.Automatic() || !inConfig[tag] {
			continue
		}
		g := autotest.Group{Tag: tag, Policy: p.ID, Every: time.Duration(p.TestInterval()) * time.Minute, Times: p.DailyTimes()}
		pinned := false
		if p.IsPinned() {
			for _, m := range pi.Members {
				if t := ntags[m.ID]; m.ID == p.Pinned && t != "" && inConfig[t] {
					pinned = true
				}
			}
		}
		if p.Picked() || pinned {
			g.Speed, g.Fallback = p.Mode == store.PolicySpeed, p.Mode == store.PolicyFallback
			g.Members = map[int64]string{}
			for _, m := range pi.Members {
				if t := ntags[m.ID]; t != "" && inConfig[t] {
					g.Members[m.ID] = t
					g.Order = append(g.Order, m.ID)
				}
			}
			_, g.HasPick = g.Members[p.Selected]
			if pinned {
				g.Pinned = p.Pinned
			}
		}
		// every automatic group is tested right after connecting: until its
		// first test the core uses what the last results said (startMembers)
		g.Now = true
		out = append(out, g)
	}
	return out
}
