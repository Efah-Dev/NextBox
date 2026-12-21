package store

import (
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"nextbox/internal/geo"
)

// Rule sends traffic that matches any of Values to Target. Rules apply in
// rule mode only and are checked in order, before the scenes.
//
// A rule set (Kind KindSet, v2.3) is a named rule of its own: Items lists
// what it matches, of any kinds at once (domains, IPs, programs, site
// categories, remote rule-sets ...), and everything it matches goes to its
// one Target. Values is empty for it.
type Rule struct {
	Kind     string   `json:"kind"` // one of RuleKinds, or KindSet
	Values   []string `json:"values"`
	Target   string   `json:"target"` // TargetProxy, TargetDirect, TargetBlock or PolicyTarget(id)
	Disabled bool     `json:"disabled,omitempty"`
	// App is the service of the catalog (服务目录) the rule was set from, such as
	// "youtube"; only a label for that look, the rule matches by Kind and Values.
	App string `json:"app,omitempty"`
	// Name is what the user calls the rule (v2.3): the connections page shows
	// it for the connections the rule matched. Every rule set has one.
	Name  string     `json:"name,omitempty"`
	Items []RuleItem `json:"items,omitempty"` // a rule set's contents
	// From is the subscription (group ID) whose Clash rules made this rule
	// set; an update of the subscription replaces it. 0 = made by the user.
	From int64 `json:"from,omitempty"`
}

// RuleItem is one part of a rule set: values of one kind (one of
// ItemKinds), any of which matches.
type RuleItem struct {
	Kind   string   `json:"kind"`
	Values []string `json:"values"`
}

// KindSet is a rule set; KindURL an item of one that is a sing-box rule-set
// (binary .srs or source .json) downloaded from Values[0].
const (
	KindSet = "set"
	KindURL = "url"
)

// ItemKinds are the kinds a rule set's items can have.
var ItemKinds = append(append([]string(nil), RuleKinds...), KindURL)

// IsSet reports whether r is a rule set.
func (r Rule) IsSet() bool { return r.Kind == KindSet }

// Empty reports whether a rule (not a step) matches nothing yet: a rule
// without values or a rule set without items.
func (r Rule) Empty() bool {
	if r.IsStep() {
		return false
	}
	if r.IsSet() {
		for _, it := range r.Items {
			if len(it.Values) > 0 {
				return false
			}
		}
		return true
	}
	return len(r.Values) == 0
}

// Steps of the route that are not rules of their own but have a place among
// them: ad blocking, and a scene (Values[0] is its ID). They keep the order
// the user gives them; their state lives in BlockAds and Scenes.
const (
	KindAds   = "ads"
	KindScene = "scene"
)

// IsStep reports whether r only marks the place of ad blocking or a scene.
func (r Rule) IsStep() bool { return r.Kind == KindAds || r.Kind == KindScene }

// RuleKinds are the things a rule can match.
// "package" (an Android app) is only used by NextBox for Android.
var RuleKinds = []string{"geosite", "suffix", "domain", "keyword", "regex", "geoip", "cidr", "process", "package", "port", "network", "srcip"}

const (
	TargetProxy  = "proxy" // the node selected on the home page
	TargetDirect = "direct"
	TargetBlock  = "block"
)

// PolicyTarget is the rule target that sends traffic to a policy group.
func PolicyTarget(id int64) string { return "policy:" + strconv.FormatInt(id, 10) }

// NodeTarget is the rule target that sends traffic to one node, whatever
// node is selected (2.6.0).
func NodeTarget(id int64) string { return "node:" + strconv.FormatInt(id, 10) }

// TargetNode returns the node a target names, or 0.
func TargetNode(target string) int64 {
	if v, ok := strings.CutPrefix(target, "node:"); ok {
		id, _ := strconv.ParseInt(v, 10, 64)
		return id
	}
	return 0
}

// TargetPolicy returns the policy group a target names, or 0.
func TargetPolicy(target string) int64 {
	if v, ok := strings.CutPrefix(target, "policy:"); ok {
		id, _ := strconv.ParseInt(v, 10, 64)
		return id
	}
	return 0
}

// MapTargets passes every target of the routing (rules, scenes and the
// last step, "everything else") through fix; it reports whether one changed.
func (s *Settings) MapTargets(fix func(string) string) bool {
	changed := false
	set := func(t *string) {
		if n := fix(*t); n != *t {
			*t, changed = n, true
		}
	}
	for i := range s.Rules {
		set(&s.Rules[i].Target)
	}
	for i := range s.Scenes {
		set(&s.Scenes[i].Target)
	}
	if s.FinalTarget != "" {
		set(&s.FinalTarget)
		if s.FinalTarget == TargetProxy {
			s.FinalTarget = ""
		}
	}
	return changed
}

// DropPolicy sends what went to the policy group id to the selected node
// (the group was deleted); it reports whether anything used it.
func (s *Settings) DropPolicy(id int64) bool {
	target := PolicyTarget(id)
	return s.MapTargets(func(t string) string {
		if t == target {
			return TargetProxy
		}
		return t
	})
}

// Final is where the last step ("everything else") sends traffic in rule
// mode: TargetProxy, TargetDirect, a policy group or a node.
func (s Settings) Final() string {
	if s.FinalTarget == TargetDirect || TargetPolicy(s.FinalTarget) != 0 || TargetNode(s.FinalTarget) != 0 {
		return s.FinalTarget
	}
	return TargetProxy
}

// Scene is a ready-made set of rules that can be switched on as a whole (see
// config.SceneDefs for what each one matches).
type Scene struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
	Target  string `json:"target"`
	// Only picks some services of the scene (config.SceneDef.Services) by
	// their IDs; empty = the whole category.
	Only []string `json:"only,omitempty"`
}

// DefaultScenes lists every scene in display order with its default state.
func DefaultScenes() []Scene {
	return []Scene{
		{ID: "cn", Enabled: true, Target: TargetDirect},
		{ID: "ai", Target: TargetProxy},
		{ID: "media", Target: TargetProxy},
		{ID: "games", Target: TargetDirect},
	}
}

// mergeScenes keeps the user's state of the known scenes, in the default
// order, and adds scenes introduced by newer versions.
func mergeScenes(have []Scene) []Scene {
	byID := map[string]Scene{}
	for _, s := range have {
		byID[s.ID] = s
	}
	out := DefaultScenes()
	for i, d := range out {
		if s, ok := byID[d.ID]; ok {
			out[i].Enabled = s.Enabled
			out[i].Only = s.Only
			if s.Target != "" && d.ID != "cn" { // bypassing mainland China always goes direct
				out[i].Target = s.Target
			}
		}
	}
	return out
}

// DefaultFakeIPExclude are domains that must resolve to real addresses even
// with FakeIP on: Windows' connectivity check, local names, time servers and
// console / game NAT tests.
const DefaultFakeIPExclude = `msftconnecttest.com
msftncsi.com
lan
local
localhost
home.arpa
time.windows.com
ntp.org
stun.l.google.com
xboxlive.com
playstation.net
nintendo.net`

// The levels that reproduce the light and dark themes of earlier versions,
// on the scales of ThemeScale.
const (
	DefaultDarkLevel  = 60
	DefaultLightLevel = 20
	ThemeScale        = 2
)

// migrateLevels converts levels of the first scale (v2.0), whose end points
// were closer together, so that the colours stay as they were: the light
// scale gained a brighter part below DefaultLightLevel and reaches 1.55
// times as far towards grey; the dark scale reaches 1.55 times as far
// towards the lighter end (the black end is new and starts the same way).
func (s *Settings) migrateLevels() {
	if s.ThemeScale >= ThemeScale {
		return
	}
	s.LightLevel = DefaultLightLevel + int(float64(s.LightLevel)*float64(100-DefaultLightLevel)/155+0.5)
	if s.DarkLevel < DefaultDarkLevel {
		s.DarkLevel = DefaultDarkLevel - int(float64(DefaultDarkLevel-s.DarkLevel)/1.55+0.5)
	}
	s.ThemeScale = ThemeScale
}

// TestURLScheme 1: the default test URL is geo.DefaultTestURL (gstatic, as
// FlClash), no longer geo.GoogleTestURL.
const TestURLScheme = 1

// migrateTestURL moves settings that still have the old default test URL to
// the new one, once: choosing Google again afterwards sticks. A test URL the
// user picked (Cloudflare, their own) stays.
func (s *Settings) migrateTestURL() {
	if s.TestURLScheme >= TestURLScheme {
		return
	}
	if s.TestURL == geo.GoogleTestURL || s.TestURL == "" {
		s.TestURL = geo.DefaultTestURL
	}
	s.TestURLScheme = TestURLScheme
}

// DNSScheme 1: the direct DNS is AliDNS over HTTPS (DefaultDirectDNS), not
// plain DNS to 223.5.5.5. The direct DNS also resolves the node servers; some
// home broadband networks answer every plain DNS query themselves (whatever
// server it is sent to) and block the names of some airports' nodes, which
// encrypted DNS passes. (Clash clients such as FlClash resolve with DoH too.)
const DNSScheme = 1

// DefaultDirectDNS is the direct DNS of DNSScheme 1; LegacyDirectDNS the one
// before it. Both are written by address, so no other DNS has to find them.
const (
	DefaultDirectDNS = "https://223.5.5.5/dns-query"
	LegacyDirectDNS  = "223.5.5.5"
)

// migrateDNS moves the settings that kept the old default direct DNS to the
// new one, once; a server chosen by the user stays.
func (s *Settings) migrateDNS() {
	if s.DNSScheme >= DNSScheme {
		return
	}
	if d := strings.TrimSpace(s.DirectDNS); d == "" || d == LegacyDirectDNS || d == "udp://"+LegacyDirectDNS {
		s.DirectDNS = DefaultDirectDNS
	}
	s.DNSScheme = DNSScheme
}

// DefaultsScheme 1, as Clash clients such as FlClash: subscriptions are
// updated in the background (a subscription left alone keeps nodes the
// airport has replaced), and a latency test waits 8 seconds (in 5 some slow
// handshakes failed, such as VMess over TLS on a long path).
const DefaultsScheme = 1

// DefaultTestTimeout is the latency test timeout (ms) of DefaultsScheme 1;
// legacyTestTimeout the one before it.
const (
	DefaultTestTimeout = 8000
	legacyTestTimeout  = 5000
)

// migrateDefaults moves the settings to the defaults of DefaultsScheme, once;
// a test timeout chosen by the user stays.
func (s *Settings) migrateDefaults() {
	if s.DefaultsScheme >= DefaultsScheme {
		return
	}
	s.SubAutoUpdate = true
	if s.TestTimeout == legacyTestTimeout || s.TestTimeout <= 0 {
		s.TestTimeout = DefaultTestTimeout
	}
	s.DefaultsScheme = DefaultsScheme
}

// TrayScheme 1: the tray menu parts added in Windows 2.5.3, shown by default.
const TrayScheme = 1

// trayParts1 are the tray menu parts of TrayScheme 1.
var trayParts1 = []string{"speed", "traffic", "restart"}

// migrateTray shows the new tray menu parts also to users who chose their
// parts before (TrayItems lists the shown ones), once.
func (s *Settings) migrateTray() {
	if s.TrayScheme >= TrayScheme {
		return
	}
	if s.TrayItems != nil {
		for _, p := range trayParts1 {
			if !slices.Contains(s.TrayItems, p) {
				s.TrayItems = append(s.TrayItems, p)
			}
		}
	}
	s.TrayScheme = TrayScheme
}

func clamp(v, lo, hi int) int { return max(lo, min(hi, v)) }

// Normalize repairs settings read from elsewhere (a backup) the way Open
// does: defaults for missing values, rules of older versions converted.
func (s *Settings) Normalize() { s.fillDefaults() }

// ParseRuleValue reads one rule in the "kind:value" form of the text editor
// and of older versions ("google.com", "suffix:google.com", "geosite:netflix",
// "1.2.3.0/24", "process:chrome.exe" ...). ok is false for an unknown kind.
func ParseRuleValue(line string) (kind, value string, ok bool) {
	line = strings.TrimSpace(line)
	k, v, found := strings.Cut(line, ":")
	if found {
		if norm, known := kindAliases[strings.ToLower(strings.TrimSpace(k))]; known {
			return norm, strings.TrimSpace(v), true
		}
		if net.ParseIP(line) == nil && !strings.Contains(line, "/") && !strings.Contains(k, ".") {
			return "", "", false // "geosit:xx", but not an IPv6 address
		}
	}
	// no prefix: an IP / CIDR or a domain suffix
	if _, _, err := net.ParseCIDR(line); err == nil || net.ParseIP(line) != nil {
		return "cidr", line, true
	}
	return "suffix", line, true
}

var kindAliases = map[string]string{
	"geosite": "geosite", "suffix": "suffix", "domain_suffix": "suffix",
	"domain": "domain", "full": "domain", "keyword": "keyword", "domain_keyword": "keyword",
	"regex": "regex", "regexp": "regex", "domain_regex": "regex", "geoip": "geoip",
	"cidr": "cidr", "ip": "cidr", "ip_cidr": "cidr", "process": "process", "process_name": "process",
	"package": "package", "package_name": "package", "app": "package",
	"port": "port", "dst_port": "port", "network": "network", "srcip": "srcip", "source_ip_cidr": "srcip", "src_ip": "srcip",
}

// NormalizeValue tidies a rule value for its kind ("" drops it).
// CleanDomain is the domain name in what was typed or pasted into a domain
// box: a whole address ("https://www.example.com/page?x=1"), a name with a
// port, a wildcard ("*.example.com", Clash's "+.example.com") all give the
// name alone, in lower case. Names in other scripts are kept as written (the
// config turns them into their ASCII form). "" when there is no name in it.
func CleanDomain(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if i := strings.Index(v, "://"); i >= 0 {
		v = v[i+3:]
	}
	if i := strings.IndexAny(v, "/?#"); i >= 0 {
		v = v[:i]
	}
	if i := strings.LastIndex(v, "@"); i >= 0 {
		v = v[i+1:]
	}
	// a port ("example.com:8443"); an IPv6 address has more colons and is left alone
	if i := strings.LastIndex(v, ":"); i >= 0 && strings.Count(v, ":") == 1 {
		if _, err := strconv.Atoi(v[i+1:]); err == nil {
			v = v[:i]
		}
	}
	v = strings.TrimPrefix(strings.TrimPrefix(v, "*"), "+")
	return strings.Trim(v, ". 	")
}

func NormalizeValue(kind, v string) string {
	v = strings.TrimSpace(v)
	switch kind {
	case "suffix", "domain":
		v = CleanDomain(v)
	case "keyword":
		v = strings.ToLower(v)
	case "geosite", "geoip":
		v = strings.ToLower(v)
	case KindURL:
		if u, err := url.Parse(v); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return ""
		}
	case "port":
		// a port or a range ("443", "1000-2000"; Clash also "1000:2000")
		lo, hi, isRange := strings.Cut(strings.ReplaceAll(v, ":", "-"), "-")
		a, err1 := strconv.Atoi(strings.TrimSpace(lo))
		b, err2 := a, error(nil)
		if isRange {
			b, err2 = strconv.Atoi(strings.TrimSpace(hi))
		}
		if err1 != nil || err2 != nil || a < 1 || b > 65535 || a > b {
			return ""
		}
		if a == b {
			return strconv.Itoa(a)
		}
		return strconv.Itoa(a) + "-" + strconv.Itoa(b)
	case "network":
		if v = strings.ToLower(v); v != "tcp" && v != "udp" {
			return ""
		}
	case "cidr", "srcip":
		if ip := net.ParseIP(v); ip != nil {
			if ip.To4() != nil {
				v += "/32"
			} else {
				v += "/128"
			}
		}
		if _, _, err := net.ParseCIDR(v); err != nil {
			return "" // not an IP range, e.g. a bare "/32" left by an empty field
		}
	}
	return v
}

// cleanRules drops empty values and rules of unknown kinds. A rule without
// values matches nothing (see config.Entries) but stays for the editor.
func cleanRules(rules []Rule) []Rule {
	out := make([]Rule, 0, len(rules))
	known := map[string]bool{}
	for _, k := range RuleKinds {
		known[k] = true
	}
	itemKind := map[string]bool{}
	for _, k := range ItemKinds {
		itemKind[k] = true
	}
	for _, r := range rules {
		if r.IsStep() {
			out = append(out, r) // see placeSteps
			continue
		}
		r.Name = strings.TrimSpace(r.Name)
		if r.Target == "" {
			r.Target = TargetProxy
		}
		if r.IsSet() {
			// items of the same kind are merged; a set keeps its place even
			// while it has no items yet
			r.Values = []string{}
			byKind := map[string]int{}
			items := []RuleItem{}
			for _, it := range r.Items {
				if !itemKind[it.Kind] {
					continue
				}
				i, ok := byKind[it.Kind]
				if !ok {
					i = len(items)
					byKind[it.Kind] = i
					items = append(items, RuleItem{Kind: it.Kind, Values: []string{}})
				}
				items[i].Values = append(items[i].Values, it.Values...)
			}
			r.Items = items[:0]
			for _, it := range items {
				if it.Values = cleanValues(it.Kind, it.Values); len(it.Values) > 0 {
					r.Items = append(r.Items, it)
				}
			}
			out = append(out, r)
			continue
		}
		if !known[r.Kind] {
			continue
		}
		r.Items = nil
		r.Values = cleanValues(r.Kind, r.Values) // a rule still being filled in keeps its place
		out = append(out, r)
	}
	return out
}

// cleanValues normalises the values of one kind and drops empty and
// repeated ones.
func cleanValues(kind string, in []string) []string {
	values := []string{}
	seen := map[string]bool{}
	for _, v := range in {
		if v = NormalizeValue(kind, v); v != "" && !seen[v] {
			seen[v] = true
			values = append(values, v)
		}
	}
	return values
}

// placeSteps gives ad blocking and every scene exactly one place among the
// rules. Data of v2.0 and of the Android version has none: ad blocking then
// comes first and the scenes last, in the order they were checked in.
func placeSteps(rules []Rule, scenes []Scene) []Rule {
	known := map[string]bool{}
	for _, sc := range scenes {
		known[sc.ID] = true
	}
	seen := map[string]bool{}
	out := make([]Rule, 0, len(rules)+len(scenes)+1)
	for _, r := range rules {
		if !r.IsStep() {
			out = append(out, r)
			continue
		}
		scene := ""
		if r.Kind == KindScene {
			if len(r.Values) > 0 {
				scene = strings.ToLower(strings.TrimSpace(r.Values[0]))
			}
			if !known[scene] {
				continue
			}
		}
		if key := r.Kind + ":" + scene; !seen[key] {
			seen[key] = true
			out = append(out, stepRule(r.Kind, scene))
		}
	}
	if !seen[KindAds+":"] {
		out = append([]Rule{stepRule(KindAds, "")}, out...)
	}
	for _, sc := range sceneOrder {
		if known[sc] && !seen[KindScene+":"+sc] {
			out = append(out, stepRule(KindScene, sc))
		}
	}
	return out
}

// sceneOrder is the order the scenes were checked in before they could be
// moved (v2.0): the specific ones first, bypassing mainland China last.
var sceneOrder = []string{"ai", "media", "games", "cn"}

func stepRule(kind, scene string) Rule {
	r := Rule{Kind: kind, Values: []string{}}
	if kind == KindScene {
		r.Values = []string{scene}
	}
	return r
}

// migrateRules turns the rule lists of v1.2 (and of the Android version) into
// Rules, in the order they used to apply: block, proxy, then direct.
func (s *Settings) migrateRules() {
	if s.BlockRules == "" && s.ProxyRules == "" && s.DirectRules == "" {
		return
	}
	var added []Rule
	for _, list := range []struct{ text, target string }{
		{s.BlockRules, TargetBlock}, {s.ProxyRules, TargetProxy}, {s.DirectRules, TargetDirect},
	} {
		for _, line := range strings.Split(list.text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			kind, value, ok := ParseRuleValue(line)
			if !ok {
				continue
			}
			// consecutive values of the same kind become one rule
			if n := len(added); n > 0 && added[n-1].Kind == kind && added[n-1].Target == list.target {
				added[n-1].Values = append(added[n-1].Values, value)
				continue
			}
			added = append(added, Rule{Kind: kind, Values: []string{value}, Target: list.target})
		}
	}
	s.Rules = append(added, s.Rules...)
	s.BlockRules, s.ProxyRules, s.DirectRules = "", "", ""
}

// ---------------------------------------------------------------- policy groups

// Policy is a group of nodes that rules can send traffic to ("分组代理"),
// for example "the fastest Japanese node" for YouTube. Its members are chosen
// by a condition, so that they survive subscription updates.
type Policy struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Match is PolicyCountry (nodes in Country), PolicyKeyword (nodes whose
	// name contains any of the space separated Keyword) or PolicyManual
	// (the nodes in Members).
	Match   string  `json:"match"`
	Country string  `json:"country,omitempty"`
	Keyword string  `json:"keyword,omitempty"`
	Members []int64 `json:"members,omitempty"`
	GroupID int64   `json:"groupId,omitempty"` // only nodes of this group; 0 = all groups
	// Mode is PolicyAuto (the member with the lowest latency, tested
	// periodically), PolicySpeed (the member that downloads fastest, tested
	// periodically, see autotest.Choose), PolicyFallback (the first member
	// in their order that works, tested periodically, as a Clash fallback
	// group) or PolicySelect (Selected, chosen by the user).
	Mode string `json:"mode"`
	// Selected is the member chosen by the user (PolicySelect), or the one the
	// last download test picked (PolicySpeed), which a new connection starts with.
	Selected int64 `json:"selected,omitempty"`
	// Pinned is the member the user fixed in an automatic group (v2.7): the
	// group keeps it while the tests go on, until the user lets go or it
	// fails twice in a row. 0 = none.
	Pinned int64 `json:"pinned,omitempty"`
	// Interval is how often (minutes) an automatic group tests its members;
	// 0 = DefaultPolicyInterval.
	Interval int `json:"interval,omitempty"`
	// Schedule is "" (every Interval minutes) or ScheduleDaily (at Times,
	// "HH:MM" local time, every day).
	Schedule string   `json:"schedule,omitempty"`
	Times    []string `json:"times,omitempty"`
	// SpeedTop is how many members a PolicySpeed group tests the download
	// speed of: those with the lowest latency; 0 = DefaultSpeedTop.
	SpeedTop int `json:"speedTop,omitempty"`
	// From is the subscription (group ID) whose Clash proxy group made
	// this policy group; an update of the subscription replaces it.
	From int64 `json:"from,omitempty"`
}

const (
	PolicyCountry = "country"
	PolicyKeyword = "keyword"
	PolicyManual  = "manual"

	PolicyAuto   = "auto"
	PolicySpeed  = "speed"
	PolicySelect = "select"
	// PolicyFallback: the first member, in their order, that works
	PolicyFallback = "fallback"

	ScheduleDaily = "daily"
	// DefaultDailyTime is the time of a daily schedule that has none.
	DefaultDailyTime = "21:00"
	// DefaultSpeedTop and MaxSpeedTop: how many members a download test takes.
	DefaultSpeedTop = 5
	MaxSpeedTop     = 20
	// MinSpeedInterval (minutes) keeps a download test from running so often
	// that it uses up the traffic.
	MinSpeedInterval = 30

	// MaxPolicyMembers caps how many nodes one policy group loads into the core.
	MaxPolicyMembers = 100

	// DefaultPolicyInterval and MaxPolicyInterval are in minutes.
	DefaultPolicyInterval = 10
	MaxPolicyInterval     = 1440
)

// Automatic reports whether the group picks its member by testing (latency
// or download speed) rather than the user.
func (p Policy) Automatic() bool {
	return p.Mode == PolicyAuto || p.Mode == PolicySpeed || p.Mode == PolicyFallback
}

// Picked reports whether NextBox picks the member itself (a selector it
// moves) rather than the core (a urltest): download speed and fallback.
func (p Policy) Picked() bool { return p.Mode == PolicySpeed || p.Mode == PolicyFallback }

// IsPinned reports whether the user fixed a member of this automatic group.
func (p Policy) IsPinned() bool { return p.Pinned != 0 && p.Automatic() }

// TestInterval is how often (minutes) an automatic policy group tests its
// members (when it is not on a daily schedule).
func (p Policy) TestInterval() int {
	n := p.Interval
	switch {
	case n <= 0:
		n = DefaultPolicyInterval
	case n > MaxPolicyInterval:
		n = MaxPolicyInterval
	}
	if p.Mode == PolicySpeed {
		n = max(n, MinSpeedInterval)
	}
	return n
}

// DailyTimes are the times of a daily schedule, in minutes after midnight,
// in order; nil when the group tests every Interval minutes.
func (p Policy) DailyTimes() []int {
	if p.Schedule != ScheduleDaily {
		return nil
	}
	var out []int
	for _, t := range p.Times {
		if m, ok := ParseClock(t); ok && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		m, _ := ParseClock(DefaultDailyTime)
		out = []int{m}
	}
	slices.Sort(out)
	return out
}

// Top is how many members a download test takes.
func (p Policy) Top() int {
	if p.SpeedTop <= 0 {
		return DefaultSpeedTop
	}
	return min(p.SpeedTop, MaxSpeedTop)
}

// ParseClock reads "HH:MM" (also "H:MM") as minutes after midnight.
func ParseClock(s string) (int, bool) {
	h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok {
		return 0, false
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 || len(m) != 2 {
		return 0, false
	}
	return hh*60 + mm, true
}

// Tidy puts a policy group's test settings in their saved form: a known
// mode, the interval in range, the times as "HH:MM" in order.
func (p *Policy) Tidy() {
	if p.Mode != PolicySelect && p.Mode != PolicySpeed {
		p.Mode = PolicyAuto
	}
	p.Interval = max(0, min(p.Interval, MaxPolicyInterval))
	p.SpeedTop = max(0, min(p.SpeedTop, MaxSpeedTop))
	if p.Schedule != ScheduleDaily {
		p.Schedule, p.Times = "", nil
		return
	}
	times := p.DailyTimes()
	p.Times = nil
	for _, m := range times {
		p.Times = append(p.Times, fmt.Sprintf("%02d:%02d", m/60, m%60))
	}
}

// Keywords splits the keyword condition.
func (p Policy) Keywords() []string {
	var out []string
	for _, k := range strings.FieldsFunc(p.Keyword, func(r rune) bool { return r == ' ' || r == ',' || r == '，' || r == '|' }) {
		if k = strings.TrimSpace(k); k != "" {
			out = append(out, strings.ToLower(k))
		}
	}
	return out
}

// RemapGroups points the group lists of imported settings (the tray's
// hidden groups) at the groups as they were imported; others are dropped.
func (s *Settings) RemapGroups(m IDMap) {
	var out []int64
	for _, id := range s.TrayHiddenGroups {
		if n, ok := m.Groups[id]; ok {
			out = append(out, n)
		}
	}
	s.TrayHiddenGroups = out
}

// RemapTargets points the routing of an imported backup at the policy groups
// and nodes as they were imported (m); a target whose group or node did not
// come along goes to the selected node.
func (s *Settings) RemapTargets(m IDMap) {
	s.MapTargets(func(t string) string {
		if id := TargetPolicy(t); id != 0 {
			if n, ok := m.Policies[id]; ok {
				return PolicyTarget(n)
			}
			return TargetProxy
		}
		if id := TargetNode(t); id != 0 {
			if n, ok := m.Nodes[id]; ok && n != 0 {
				return NodeTarget(n)
			}
			return TargetProxy
		}
		return t
	})
}
