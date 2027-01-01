package app

// Policy groups ("分组代理") and the rule tester.

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/net/publicsuffix"
	"net"
	"net/netip"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"nextbox/internal/config"
	"nextbox/internal/geo"
	"nextbox/internal/i18n"
	"nextbox/internal/store"
	"nextbox/internal/sys"
)

// nodeCountryCode is where a node is, as the UI shows it: the detected
// country for the current source, otherwise a guess from the name.
func nodeCountryCode(p store.Profile, source string) string {
	if p.Country != "" && p.CountrySource == source {
		return p.Country
	}
	return geo.Guess(p.Name)
}

// policyMembers returns the nodes a policy group currently holds, in order.
func (a *App) policyMembers(p store.Policy) []store.Profile {
	source := a.store.Settings().CountrySource
	var out []store.Profile
	add := func(n store.Profile) bool {
		if a.chainError(n) != nil || p.Skips(n) {
			return true
		}
		out = append(out, n)
		return len(out) < store.MaxPolicyMembers
	}
	switch p.Match {
	case store.PolicyManual:
		for _, n := range a.store.ProfilesByIDs(p.Members) {
			if !add(n) {
				break
			}
		}
		return out
	case store.PolicyAll:
		// the whole of one group, however many nodes it has; not what a
		// subscription lists that is no node (its usage, its web address)
		if p.GroupID == 0 {
			return nil
		}
		for _, n := range a.store.Profiles(p.GroupID) {
			if !n.Info && a.chainError(n) == nil && !p.Skips(n) {
				out = append(out, n)
			}
		}
		return out
	}
	keyword := p.KeywordMatcher()
	for _, n := range a.store.Profiles(p.GroupID) {
		match := false
		switch p.Match {
		case store.PolicyCountry:
			match = p.Country != "" && nodeCountryCode(n, source) == p.Country
		case store.PolicyKeyword:
			match = keyword.Match(n.Name, nodeCountryCode(n, source))
		}
		if match && !add(n) {
			break
		}
	}
	return out
}

// policyInputs resolves the policy groups the current rules use.
func (a *App) policyInputs(s store.Settings) []config.PolicyInput {
	var out []config.PolicyInput
	for _, id := range config.UsedPolicies(s) {
		p, ok := a.store.Policy(id)
		if !ok {
			a.log(i18n.T("规则用到的分组代理已被删除，改走当前节点"))
			continue
		}
		members := a.policyMembers(p)
		if len(members) == 0 {
			a.log(i18n.T("分组代理“") + p.Name + i18n.T("”没有可用节点，改走当前节点"))
			continue
		}
		out = append(out, config.PolicyInput{Policy: p, Members: members})
	}
	return out
}

// PolicyMember is a node of a policy group as the settings page lists it.
type PolicyMember struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Latency int    `json:"latency"`
	Country string `json:"country"`
}

type PolicyView struct {
	store.Policy
	Nodes []PolicyMember `json:"nodes"` // the matching nodes (Members holds a manual choice)
	// Now is the member the running core uses (0 when not connected or the
	// group is not used by any rule).
	Now int64 `json:"now"`
	// Rules counts the rules and scenes sending traffic here.
	Rules int `json:"rules"`
}

func (a *App) GetPolicies() []PolicyView {
	s := a.store.Settings()
	uses := map[int64]int{}
	for _, r := range s.Rules {
		uses[store.TargetPolicy(r.Target)]++
	}
	for _, sc := range s.Scenes {
		uses[store.TargetPolicy(sc.Target)]++
	}
	a.mu.Lock()
	proc, ptags, ntags := a.proc, a.policyTags, a.nodeTags
	a.mu.Unlock()
	byTag := map[string]int64{}
	for id, tag := range ntags {
		byTag[tag] = id
	}
	out := []PolicyView{}
	for _, p := range a.store.Policies() {
		v := PolicyView{Policy: p, Nodes: []PolicyMember{}, Rules: uses[p.ID]}
		for _, n := range a.policyMembers(p) {
			v.Nodes = append(v.Nodes, PolicyMember{ID: n.ID, Name: n.Name, Type: n.Type, Latency: n.Latency, Country: nodeCountryCode(n, s.CountrySource)})
		}
		if tag, ok := ptags[p.ID]; ok && proc != nil {
			ctx, cancel := context.WithTimeout(a.ctx, 2*time.Second)
			if now, err := proc.API.SelectedProxy(ctx, tag); err == nil {
				v.Now = byTag[now]
			}
			cancel()
		}
		out = append(out, v)
	}
	return out
}

// PreviewPolicy lists the nodes a policy group (as it is being edited, saved
// or not) holds: the editor shows what a condition finds as Go finds it.
func (a *App) PreviewPolicy(p store.Policy) []PolicyMember {
	source := a.store.Settings().CountrySource
	out := []PolicyMember{}
	for _, n := range a.policyMembers(p) {
		out = append(out, PolicyMember{ID: n.ID, Name: n.Name, Type: n.Type, Latency: n.Latency, Country: nodeCountryCode(n, source)})
	}
	return out
}

func (a *App) SavePolicy(p store.Policy) (store.Policy, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, errors.New(i18n.T("请填写名称"))
	}
	switch p.Match {
	case store.PolicyCountry:
		if p.Country == "" {
			return p, errors.New(i18n.T("请选择地区"))
		}
	case store.PolicyKeyword:
		if len(p.KeywordTerms()) == 0 {
			return p, errors.New(i18n.T("请填写关键词"))
		}
	case store.PolicyManual:
		if len(p.Members) == 0 {
			return p, errors.New(i18n.T("请至少选择一个节点"))
		}
	case store.PolicyAll:
		if _, ok := a.store.Group(p.GroupID); !ok {
			return p, errors.New(i18n.T("请选择分组"))
		}
	default:
		return p, errors.New(i18n.T("未知的筛选方式"))
	}
	p.Tidy()
	saved, err := a.store.SavePolicy(p)
	if err != nil {
		return saved, err
	}
	a.restartIfPolicyUsed(saved.ID)
	return saved, nil
}

// MovePolicy puts a policy group at another place in the list (from 0).
// Only the order it is shown in changes: nothing of the connection does.
func (a *App) MovePolicy(id int64, to int) error {
	if err := a.store.MovePolicy(id, to); err != nil {
		return err
	}
	a.emitState()
	return nil
}

// DeletePolicy removes a policy group; rules, scenes and the last step that
// used it send their traffic to the selected node instead.
func (a *App) DeletePolicy(id int64) error {
	if err := a.store.DeletePolicy(id); err != nil {
		return err
	}
	// (not SaveSettings: that one is the interface's and leaves the schemes
	// that are not in use alone, where the group may be named too)
	return a.changeSettings(func(s *store.Settings) error {
		if !s.DropPolicy(id) {
			return errNoChange
		}
		return nil
	})
}

// PolicyForGroup returns the policy group that is the whole of a group
// (store.PolicyAll), for a rule that is to use "this subscription"; it is
// made when there is none (named after the group, lowest latency).
func (a *App) PolicyForGroup(groupID int64) (store.Policy, error) {
	return a.store.PolicyForGroup(groupID)
}

// DuplicatePolicies lists the policy groups that are there several times
// under one name (the copies that importing a backup again used to make),
// with the one of each that MergeDuplicatePolicies keeps.
func (a *App) DuplicatePolicies() []store.PolicyDups {
	return a.store.DuplicatePolicies()
}

// MergeDuplicatePolicies removes those copies and returns how many went;
// what used a copy (rules, the last step, the connection) uses the one that
// stays.
func (a *App) MergeDuplicatePolicies() (int, error) {
	a.settingsMu.Lock() // (it points rules at the groups that stay: a change of the settings)
	n, rerouted, err := a.store.MergeDuplicatePolicies()
	a.settingsMu.Unlock()
	if n > 0 {
		a.emitState()
	}
	if err == nil && rerouted {
		go a.restartIfRunning() // the routing points at another group now
	}
	return n, err
}

func (a *App) restartIfPolicyUsed(id int64) {
	if id == a.store.SelectedPolicy() {
		go a.restartIfRunning()
		return
	}
	for _, used := range config.UsedPolicies(a.store.Settings()) {
		if used == id {
			go a.restartIfRunning()
			return
		}
	}
}

// PinPolicyNode fixes a member of an automatic policy group (node 0 lets go):
// the group keeps it, its tests go on. The core switches at once when the
// group is a selector already; a latency group becomes one with a restart.
func (a *App) PinPolicyNode(id, node int64) error {
	p, ok := a.store.Policy(id)
	if !ok {
		return errors.New(i18n.T("分组代理不存在"))
	}
	if !p.Automatic() {
		return a.SelectPolicyNode(id, node)
	}
	wasSelector := p.Picked() || p.IsPinned()
	if err := a.store.SetPolicyPinned(id, node); err != nil {
		return err
	}
	a.mu.Lock()
	delete(a.pinFails, id)
	proc, tag, nodeTag, lastTag := a.proc, a.policyTags[id], a.nodeTags[node], a.nodeTags[p.Selected]
	a.mu.Unlock()
	a.emitState()
	if proc == nil || tag == "" {
		return nil
	}
	switch {
	case node != 0 && wasSelector && nodeTag != "":
		if proc.API.SelectProxy(a.ctx, tag, nodeTag) == nil {
			go a.followPolicy() // the exit address and the tray follow at once
			return nil
		}
	case node == 0 && p.Picked():
		// back to NextBox's last pick; the next test picks again
		if lastTag != "" {
			proc.API.SelectProxy(a.ctx, tag, lastTag)
			go a.followPolicy()
		}
		return nil
	}
	return a.restartQuietly()
}

// SelectPolicyNode picks the node of a policy group in select mode. A running
// core switches at once when it has the node loaded.
func (a *App) SelectPolicyNode(id, node int64) error {
	if err := a.store.SetPolicySelected(id, node); err != nil {
		return err
	}
	a.mu.Lock()
	proc, tag, nodeTag := a.proc, a.policyTags[id], a.nodeTags[node]
	a.mu.Unlock()
	if proc == nil || tag == "" {
		return nil
	}
	if nodeTag != "" && proc.API.SelectProxy(a.ctx, tag, nodeTag) == nil {
		// the group the connection uses: the exit address, the traffic and the
		// tray follow at once instead of at the next look (policyPoll)
		go a.followPolicy()
		return nil
	}
	return a.restartQuietly()
}

// ---------------------------------------------------------------- rule tester

// RouteMatch tells where a domain or IP address would go.
type RouteMatch struct {
	Input string `json:"input"`
	// Source is "excluded" (a TUN exclusion), "private", "ads", "rule",
	// "scene" or "final".
	Source string `json:"source"`
	Index  int    `json:"index"` // the step in Settings.Rules (ads, rule, scene); -1 when it has none
	Scene  string `json:"scene"`
	Target string `json:"target"` // store.Target* / policy target; "final" uses the mode
	// Note explains a limit of the test, e.g. that IP rules cannot be checked
	// against a domain name.
	Note string `json:"note,omitempty"`
	// Resolved is the address the domain name was resolved to before the
	// steps that match IP addresses (as the core does), "" when it was not.
	Resolved string `json:"resolved,omitempty"`
	// Unsure are the steps (their places in Settings.Rules) the test went
	// past that also match by something it cannot judge: a port, TCP or UDP,
	// the source address, the program. A real connection may be caught by one
	// of them first; Note says so.
	Unsure []int `json:"unsure,omitempty"`
}

var hostOnly = regexp.MustCompile(`^[a-z0-9.\-_:\[\]]+$`)

// TestRoute checks a domain name or an IP address against the current rules
// in order, like the core would for a new connection. Rule-sets are looked up
// with the core's own "rule-set match" command.
func (a *App) TestRoute(input string) (RouteMatch, error) {
	host := strings.ToLower(strings.TrimSpace(input))
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	// a name in another script is tested in the form it has on the wire, as
	// the rules are (config.ASCIIDomain)
	host = config.ASCIIDomain(strings.Trim(host, "[]"))
	if host == "" || !hostOnly.MatchString(host) {
		return RouteMatch{}, errors.New(i18n.T("请输入网址、域名或 IP 地址"))
	}
	res := RouteMatch{Input: host, Index: -1}
	s := a.store.Settings()
	ip := net.ParseIP(host)
	if ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
		res.Source, res.Target = "private", store.TargetDirect
		return res, nil
	}
	if ip != nil {
		excl, _ := config.ParseCIDRs(s.TunExclude)
		for _, c := range excl {
			if p, err := netip.ParsePrefix(c); err == nil {
				if addr, ok := netip.AddrFromSlice(ip); ok && p.Contains(addr.Unmap()) {
					res.Source, res.Target = "excluded", store.TargetDirect
					return res, nil
				}
			}
		}
	}
	// Like the core, a domain name is resolved before the first step that
	// matches IP addresses (except known foreign sites, see
	// config.ForeignSites), and from then on the steps are checked against
	// both.
	isDomain := ip == nil
	var addrs []net.IP
	resolved := !isDomain
	if !isDomain {
		addrs = []net.IP{ip}
	}
	entries := config.Entries(s)
	china := slices.Contains(config.RuleSets(entries), config.ChinaSites)
	// the steps gone past that a real connection might have matched (unjudged)
	var unsure []config.Entry
	done := func() (RouteMatch, error) {
		for _, line := range unsureNotes(s, unsure) {
			res.Note = strings.TrimSpace(res.Note + "\n" + line)
		}
		for _, e := range unsure {
			res.Unsure = append(res.Unsure, e.Index)
		}
		return res, nil
	}
	for _, e := range entries {
		if !resolved && e.HasIP() {
			resolved = true
			switch {
			case a.ruleSetMatches(config.ForeignSites, host):
				res.Note = i18n.T("已知的境外网站不做解析，按域名交给后面的规则，按 IP 判断的规则（IP 段、IP 归属地）不会命中")
			case china && a.ruleSetMatches(config.ChinaSites, host):
				res.Note = i18n.T("国内网站名单里的域名不做解析，按域名判断，按 IP 判断的规则（IP 段、IP 归属地）不会命中")
			case s.ResolveDNS == store.ResolveSmart && china:
				// the direct DNS first: an address in mainland China is kept
				addrs = a.resolveDirect(s.DirectDNS, host)
				cn := false
				for _, ip := range addrs {
					if a.ruleSetMatches(config.ChinaIPs, ip.String()) {
						cn = true
						break
					}
				}
				if cn {
					res.Resolved = addrs[0].String()
				} else {
					addrs = nil
					res.Note = i18n.T("直连 DNS 解析出的不是国内地址，实际连接时改由远程 DNS 经代理解析；规则测试不经过代理查询，所以跳过了按 IP 判断的规则（IP 段、IP 归属地）")
				}
			case s.ResolveDNS != store.ResolveDirect:
				// the remote DNS goes through the proxy, which the tester does not use
				res.Note = i18n.T("解析方式是「接管 DNS 解析」，域名由远程 DNS 经代理解析；规则测试不经过代理查询，所以跳过了按 IP 判断的规则（IP 段、IP 归属地）")
			default:
				addrs = a.resolveDirect(s.DirectDNS, host)
				if len(addrs) > 0 {
					res.Resolved = addrs[0].String()
				} else {
					res.Note = i18n.T("直连 DNS 没有解析出这个域名的 IP，按 IP 判断的规则（IP 段、IP 归属地）已跳过")
				}
			}
		}
		if a.entryMatches(e, host, isDomain, addrs) {
			res.Source, res.Index, res.Scene, res.Target = e.Source, e.Index, e.Scene, e.Target
			return done()
		}
		if len(unjudged(e)) > 0 {
			unsure = append(unsure, e)
		}
	}
	res.Source, res.Target, res.Index = "final", "final", -1
	return done()
}

// unjudged names the kinds of conditions of a step that the rule tester
// cannot check: it has a name or an address, not a connection with a port,
// a protocol, a source and a program behind it.
func unjudged(e config.Entry) []string {
	var kinds []string
	for _, k := range []struct {
		values []string
		name   string
	}{
		{e.Ports(), i18n.T("端口")}, {e.Networks(), i18n.T("网络协议")}, {e.SourceIPs(), i18n.T("来源 IP")},
		{e.Processes(), i18n.T("程序")}, {e.Packages(), i18n.T("安卓应用")},
	} {
		if len(k.values) > 0 {
			kinds = append(kinds, k.name)
		}
	}
	return kinds
}

// unsureNotes are the lines of RouteMatch.Note for the steps the test went
// past though a real connection might match them (unjudged). A step is
// numbered as the route page numbers it with every step shown (the first is
// the LAN step) and named as the user named it.
func unsureNotes(s store.Settings, passed []config.Entry) []string {
	const most = 3
	var out []string
	for i, e := range passed {
		if i == most {
			out = append(out, fmt.Sprintf(i18n.T("另有 %d 步也是这样"), len(passed)-most))
			break
		}
		name := ""
		if e.Index >= 0 && e.Index < len(s.Rules) {
			r := s.Rules[e.Index]
			if name = r.Name; name == "" {
				name = strings.Join(r.Values[:min(2, len(r.Values))], ", ")
			}
		}
		out = append(out, fmt.Sprintf(i18n.T("第 %d 步「%s」里有按%s的条件，这里判断不了。实际可能在那一步就命中了"),
			e.Index+2, name, strings.Join(unjudged(e), " / ")))
	}
	return out
}

// resolveDirect looks a name up the way the core's direct DNS would: with
// the server given there when it is plain DNS (an address, udp:// or
// tcp://), with the system's resolver otherwise. It gives up after a few
// seconds.
func (a *App) resolveDirect(directDNS, host string) []net.IP {
	r := net.DefaultResolver
	addr := strings.TrimSpace(directDNS)
	network := "udp"
	switch {
	case strings.HasPrefix(addr, "udp://"):
		addr = strings.TrimPrefix(addr, "udp://")
	case strings.HasPrefix(addr, "tcp://"):
		addr, network = strings.TrimPrefix(addr, "tcp://"), "tcp"
	case strings.Contains(addr, "://"), addr == "", strings.EqualFold(addr, "local"), strings.EqualFold(addr, "dhcp"):
		addr = ""
	}
	if addr != "" {
		if _, _, err := net.SplitHostPort(addr); err != nil {
			addr = net.JoinHostPort(strings.Trim(addr, "[]"), "53")
		}
		r = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		}}
	}
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	ips, err := r.LookupIP(ctx, "ip4", host)
	if err != nil {
		return nil
	}
	return ips
}

// entryMatches reports whether a routing step matches a domain name (when
// isDomain) and its addresses, or an IP address (addrs alone).
func (a *App) entryMatches(e config.Entry, host string, isDomain bool, addrs []net.IP) bool {
	if isDomain {
		domain, suffix, keyword, regex := e.Domains()
		for _, d := range domain {
			if host == d {
				return true
			}
		}
		for _, d := range suffix {
			if host == d || strings.HasSuffix(host, "."+d) {
				return true
			}
		}
		for _, k := range keyword {
			if strings.Contains(host, k) {
				return true
			}
		}
		for _, r := range regex {
			if re, err := regexp.Compile(r); err == nil && re.MatchString(host) {
				return true
			}
		}
	}
	for _, ip := range addrs {
		for _, c := range e.CIDRs() {
			if _, n, err := net.ParseCIDR(c); err == nil && n.Contains(ip) {
				return true
			}
		}
	}
	for _, set := range e.RuleSetTags() {
		// a remote rule-set may hold domains and IP ranges alike
		if (isDomain && !strings.HasPrefix(set, "geoip-")) && a.ruleSetMatches(set, host) {
			return true
		}
		if strings.HasPrefix(set, "geosite-") {
			continue
		}
		for _, ip := range addrs {
			if a.ruleSetMatches(set, ip.String()) {
				return true
			}
		}
	}
	return false
}

func (a *App) ruleSetMatches(set, host string) bool {
	path := filepath.Join(a.ruleSetDir(), set+".srs")
	if !config.HasRuleSet(a.ruleSetDir(), set) {
		return false // as the core, which is started without it
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, a.corePath(), "rule-set", "match", "-f", "binary", path, host)
	sys.PrepareCmd(cmd)
	out, err := cmd.CombinedOutput() // the result is printed to stderr
	return err == nil && strings.Contains(string(out), "match rules")
}

// ---------------------------------------------------------------- picking programs

// RootDomain is the part of host that can be registered ("cdn.example.co.uk"
// → "example.co.uk"), for rules that cover a site with its subdomains; an IP
// address or a name without a known suffix comes back as it is.
func (a *App) RootDomain(host string) string {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if net.ParseIP(host) != nil {
		return host
	}
	if d, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return d
	}
	return host
}

// RunningPrograms lists the programs running now, for the program rules.
func (a *App) RunningPrograms() ([]sys.RunningProgram, error) {
	list, err := sys.RunningPrograms()
	if list == nil {
		list = []sys.RunningProgram{}
	}
	return list, err
}
