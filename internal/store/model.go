package store

import (
	"errors"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"nextbox/internal/geo"
	"nextbox/internal/i18n"
)

// Profile is one proxy node. The node itself is stored as a sing-box outbound
// object (without "tag"), so new protocols and fields need no model changes.
// LinkState is how the last update went for one link of a subscription.
type LinkState struct {
	Nodes int    `json:"nodes"`           // how many it listed
	Error string `json:"error,omitempty"` // why it could not be read, in a few words
	// Usage is the traffic and expiry this link's server told, if it did.
	Usage *SubscriptionInfo `json:"usage,omitempty"`
	// Partial: the link was read, but not all of it (see PartialRead).
	Partial *PartialRead `json:"partial,omitempty"`
}

// PartialRead says that an update read only part of a subscription: its
// configuration names further sources of nodes (the proxy-providers of a
// Clash configuration), and some of those could not be downloaded, or sent
// something that is no list of nodes (an error page, a message). What the
// update brought is then not the whole list, and the nodes there were are
// not removed for being missing from it (3.1.1; before, the nodes of a
// provider that did not answer once were deleted).
type PartialRead struct {
	Sources int `json:"sources"` // how many such sources there are
	Failed  int `json:"failed"`  // how many of them were not read: not downloaded, or the answer was no list of nodes
}

// Add counts the sources of another link in.
func (p *PartialRead) Add(o *PartialRead) *PartialRead {
	if o == nil {
		return p
	}
	if p == nil {
		c := *o
		return &c
	}
	return &PartialRead{Sources: p.Sources + o.Sources, Failed: p.Failed + o.Failed}
}

// Links are the addresses of a subscription, the first one first; nil for a
// group that is none.
func (g Group) Links() []string {
	if g.URL == "" {
		return nil
	}
	return append([]string{g.URL}, g.MoreURLs...)
}

// SetLinks gives a subscription its links: the first becomes URL, the others
// MoreURLs; empty lines and repeats are dropped. With other links than before
// what the last update noted about each (LinkState) is forgotten.
func (g *Group) SetLinks(links []string) error {
	was := g.Links()
	var clean []string
	for _, u := range links {
		if u = strings.TrimSpace(u); u == "" || slices.Contains(clean, u) {
			continue
		}
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			return errors.New(i18n.T("订阅地址必须以 http:// 或 https:// 开头"))
		}
		clean = append(clean, u)
	}
	g.URL, g.MoreURLs = "", nil
	if len(clean) > 0 {
		g.URL, g.MoreURLs = clean[0], clean[1:]
	}
	if !slices.Equal(g.Links(), was) {
		g.LinkState = nil
	}
	return nil
}

type Profile struct {
	ID       int64          `json:"id"`
	GroupID  int64          `json:"groupId"`
	Name     string         `json:"name"`
	Type     string         `json:"type"`
	Outbound map[string]any `json:"outbound"`

	// Latency in ms: 0 = not tested, -1 = failed.
	Latency      int    `json:"latency"`
	LatencyError string `json:"latencyError,omitempty"`
	LatencyKind  string `json:"latencyKind,omitempty"` // how it was measured: "tcp" or "url"
	TestedAt     int64  `json:"testedAt,omitempty"`
	// The last download speed test: bytes per second (0 = not tested or
	// failed, then SpeedError says why) and when. Kept until tested again or
	// cleared (Store.ClearResults), like the latency.
	Speed      int64  `json:"speed,omitempty"`
	SpeedError string `json:"speedError,omitempty"`
	// SpeedReason is why it failed, in a word (speedtest.Reason*, "http:403").
	SpeedReason string `json:"speedReason,omitempty"`
	SpeedAt     int64  `json:"speedAt,omitempty"`
	// The address the node's traffic leaves from, as 查出口 IP (or a URL test
	// that looked it up for the country) last found it, with its country
	// code; ExitError is why the last lookup found none. Kept like the
	// latency.
	ExitIP      string `json:"exitIp,omitempty"`
	ExitCountry string `json:"exitCountry,omitempty"`
	ExitError   string `json:"exitError,omitempty"`
	ExitAt      int64  `json:"exitAt,omitempty"`
	// ExitFamily is which kind of address that lookup asked for, as
	// Settings.ExitFamily was then ("", "4" or "6"). The apps show the exit
	// only while the setting is still the same: an IPv4 address found before
	// is not the answer to "IPv6 only".
	ExitFamily string `json:"exitFamily,omitempty"`
	// Favorite is the star the user gave the node (3.0.6). A favourite stays
	// when an update of its subscription no longer lists it.
	Favorite bool `json:"favorite,omitempty"`
	// Gone: the subscription no longer lists the node; it is still here
	// because it is a favourite or because the group keeps what still works
	// (Group.KeepWorking). An update that lists it again clears this.
	Gone bool `json:"gone,omitempty"`
	// Link is which link of the subscription the node came from, from 0
	// (Group.Links).
	Link int `json:"link,omitempty"`
	// Own: the user put the node into a subscription's group themself (an
	// import, a file, a node made by hand, a chain); the subscription did
	// not bring it. An update leaves it where it is (3.0.6). Set by the
	// store, never by a caller.
	Own bool `json:"own,omitempty"`
	// Info marks an information entry of the subscription, not a node
	// (IsInfo); set on the copies the store hands out, never saved.
	Info bool `json:"info,omitempty"`
	// Risk is what the node's own parameters make risky (Risks: RiskPlain,
	// RiskInsecure, RiskWeak); set on the copies the store hands out, never saved.
	Risk []string `json:"risk,omitempty"`
	// Front and Landing are the nodes this one is dialed through and leaves
	// through, as its group says (Group.Front, Group.Landing); 0 for a chain
	// proxy, for the front or landing node itself and when that node is gone.
	// Set on the copies the store hands out, never saved. A node dialed as a
	// hop (of a chain proxy, or as another node's front or landing) is dialed
	// plainly, whatever these say.
	Front   int64 `json:"front,omitempty"`
	Landing int64 `json:"landing,omitempty"`
	// The last unlock check (package unlock): one result per service, and when.
	Unlock   []UnlockResult `json:"unlock,omitempty"`
	UnlockAt int64          `json:"unlockAt,omitempty"`
	Upload   int64          `json:"upload"`
	Download int64          `json:"download"`

	// Chain lists the member nodes of a chain proxy by ID, entry first and
	// exit last. Type is TypeChain and Outbound is empty for such a profile.
	Chain []int64 `json:"chain,omitempty"`
	// Interface is the network adapter the node dials through (Windows, v2.7);
	// "" = the default one. Kept over subscription updates.
	Interface string `json:"interface,omitempty"`

	// Where the node is, as last detected: an ISO 3166 code ("JP"), the IP it
	// was looked up from, which IP that was (CountryExit or CountryServer,
	// see Settings.CountrySource) and when.
	Country       string `json:"country,omitempty"`
	CountryIP     string `json:"countryIp,omitempty"`
	CountrySource string `json:"countrySource,omitempty"`
	CountryAt     int64  `json:"countryAt,omitempty"`
}

// CopyResults takes the latency and download speed results of from (the
// same node before an edit or a subscription update).
func (p *Profile) CopyResults(from Profile) {
	p.Latency, p.LatencyError, p.LatencyKind, p.TestedAt = from.Latency, from.LatencyError, from.LatencyKind, from.TestedAt
	p.Speed, p.SpeedError, p.SpeedReason, p.SpeedAt = from.Speed, from.SpeedError, from.SpeedReason, from.SpeedAt
	p.ExitIP, p.ExitCountry, p.ExitError, p.ExitAt, p.ExitFamily = from.ExitIP, from.ExitCountry, from.ExitError, from.ExitAt, from.ExitFamily
	p.Unlock, p.UnlockAt = from.Unlock, from.UnlockAt
}

// DropResults forgets everything that was found out about the node: latency,
// download speed, exit, unlock check and country. For a node that now
// connects another way (an edit of its server): all of it was found for
// another server.
func (p *Profile) DropResults() {
	p.CopyResults(Profile{})
	p.Country, p.CountryIP, p.CountrySource, p.CountryAt = "", "", "", 0
}

// UnlockResult is what one service said about a node (package unlock).
type UnlockResult struct {
	Service string `json:"service"`
	Status  string `json:"status"` // yes, partial, no, unknown, failed
	Region  string `json:"region,omitempty"`
	Note    string `json:"note,omitempty"`
}

// TypeChain is the Type of a chain proxy.
const TypeChain = "chain"

// Limits on the number of nodes in a chain proxy.
const (
	MinChainLength = 2
	MaxChainLength = 8
)

// Sources of a node's country (Settings.CountrySource).
const (
	CountryExit   = "exit"   // the IP websites see, found through the node
	CountryServer = "server" // the node server's own IP, looked up locally
)

func (p *Profile) IsChain() bool { return p.Type == TypeChain }

// Host is the address of the node's server: its "server", else the address
// of its first peer (a WireGuard or WARP node has peers and no server), else
// the first of its "servers" (an OpenVPN node made from a profile with
// several). "" when it has none (a chain). Up to 3.1.1 a WireGuard node had
// no server for sorting, for its country by server, and for telling two
// nodes on one server apart.
func (p *Profile) Host() string {
	if host, _ := p.Outbound["server"].(string); host != "" {
		return host
	}
	if host, _ := firstOf(p.Outbound["peers"])["address"].(string); host != "" {
		return host
	}
	host, _ := firstOf(p.Outbound["servers"])["server"].(string)
	return host
}

// firstOf is the first object of a list in an outbound, as it was read from
// JSON or made by an importer; nil when there is none.
func firstOf(list any) map[string]any {
	switch l := list.(type) {
	case []any:
		if len(l) > 0 {
			m, _ := l[0].(map[string]any)
			return m
		}
	case []map[string]any:
		if len(l) > 0 {
			return l[0]
		}
	}
	return nil
}

// Server returns "host:port".
func (p *Profile) Server() string {
	host := p.Host()
	if port := p.Port(); port != 0 {
		return net.JoinHostPort(host, strconv.Itoa(port))
	}
	return host
}

// Port is the port of the node's server (of its first peer, for a
// WireGuard node; of the first server, for a node with a list of them); 0
// when it has none.
func (p *Profile) Port() int {
	num := func(v any) int {
		switch n := v.(type) {
		case float64:
			return int(n)
		case int:
			return n
		case int64:
			return int(n)
		}
		return 0
	}
	if n := num(p.Outbound["server_port"]); n != 0 {
		return n
	}
	if peers, ok := p.Outbound["peers"].([]any); ok && len(peers) > 0 {
		if peer, ok := peers[0].(map[string]any); ok {
			return num(peer["port"])
		}
	}
	return num(firstOf(p.Outbound["servers"])["server_port"])
}

type Group struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// AutoName: the name was not typed by the user but taken from the
	// subscription's server (its title) or, when it gives none, from the host
	// of its address. Such a name follows the server: an update that brings
	// another title renames the group. Renaming it by hand clears this.
	AutoName  bool              `json:"autoName,omitempty"`
	URL       string            `json:"url"` // subscription URL, empty for a manual group
	UserAgent string            `json:"userAgent,omitempty"`
	UpdatedAt int64             `json:"updatedAt,omitempty"`
	Usage     *SubscriptionInfo `json:"usage,omitempty"`
	// UsageAt is when Usage came (unix seconds): an update whose response
	// has no usage keeps the old one, which the apps then show with its age.
	UsageAt int64 `json:"usageAt,omitempty"`
	Default bool  `json:"default,omitempty"` // placeholder group created automatically
	// Excluded are nodes of the subscription ("type|name") the user deleted as
	// dead and asked not to bring back: updates leave them out (v2.7).
	Excluded []string `json:"excluded,omitempty"`
	// HideDead keeps the nodes whose last test failed out of the group's
	// list in the apps (3.0.5). They stay in the group, are tested with it
	// and show again once a test gets through.
	HideDead bool `json:"hideDead,omitempty"`
	// ManualOrder is set when the nodes of a subscription were reordered by
	// hand (dragged or sorted), so that an update can ask before resetting it.
	ManualOrder bool `json:"manualOrder,omitempty"`
	// SubOrder lists the node ids in the order of the subscription as last
	// updated, so that SortGroup can return to it.
	SubOrder []int64 `json:"subOrder,omitempty"`
	// SortBy and SortDir are how the nodes are sorted (see SortGroup): a
	// SortBy* key, and SortAsc / SortDesc, or "" for the normal order.
	SortBy  string `json:"sortBy,omitempty"`
	SortDir string `json:"sortDir,omitempty"`
	// Clash says which parts of a Clash subscription besides its nodes are
	// taken over on every update; nil until the user was asked.
	Clash *ClashImport `json:"clash,omitempty"`
	// Skipped is what the last update left out and why (skipped.go); nil when
	// every entry was taken. Not part of a backup.
	Skipped *SkipSummary `json:"skipped,omitempty"`
	// MoreURLs are the further links of a subscription (3.0.6): URL is the
	// first, and an update reads them all into the one list (Links). In a
	// link, {yyyy} {yy} {mm} {m} {dd} {d} stand for the day of the update
	// (sub.ExpandDates).
	MoreURLs []string `json:"moreUrls,omitempty"`
	// KeepWorking: an update keeps the nodes the subscription no longer lists
	// while their last test got through; they are marked (Profile.Gone).
	KeepWorking bool `json:"keepWorking,omitempty"`
	// LinkState is how the last update went for each link, in the order of
	// Links; nil for a subscription of one link.
	LinkState []LinkState `json:"linkState,omitempty"`
	// UpdateError is why the last update of the subscription failed, as the
	// apps show it with the subscription (3.0.6); "" once one gets through.
	UpdateError string `json:"updateError,omitempty"`
	// Partial is set while the last update that got through read only part
	// of the subscription (PartialRead, summed over its links): the apps say
	// so on its row, and the nodes it had before are still there. nil once
	// an update reads all of it.
	Partial *PartialRead `json:"partial,omitempty"`
	// DNS is the subscription's own DNS (订阅专属 DNS); nil = the global one.
	DNS *GroupDNS `json:"dns,omitempty"`
	// SuggestedDNS is the DNS the subscription names (Clash nameserver,
	// sing-box dns.servers), as of its last update; nil when it names none
	// but public ones. Settings → DNS offers it.
	SuggestedDNS *GroupDNS `json:"suggestedDns,omitempty"`
	// NoSubDNS is set when the user turned the subscription's DNS off (or
	// cleared a DNS typed in): its suggested DNS then stays unused. Otherwise
	// the server it names resolves its node names, as Clash clients do (see
	// Store.GroupDNS).
	NoSubDNS bool `json:"noSubDns,omitempty"`
	// NodeHosts are the fixed addresses the subscription gives the server
	// names of its own nodes (Clash hosts), as of its last update.
	NodeHosts map[string][]string `json:"nodeHosts,omitempty"`
	// Front and Landing (前置代理, 落地代理, 3.1) are nodes, by ID, that every
	// node of the group is used with: the connection goes to Front first,
	// from there to the node, and leaves through Landing. 0 = none. See
	// Profile.Front for what a node ends up with.
	Front   int64 `json:"front,omitempty"`
	Landing int64 `json:"landing,omitempty"`
}

// GroupDNS is the DNS of one subscription, used only for its own nodes: other
// subscriptions and the global settings are not affected.
type GroupDNS struct {
	// Remote replaces Settings.RemoteDNS while a node of the subscription is
	// the connected one.
	Remote string `json:"remote,omitempty"`
	// Resolver looks up the server names of its nodes (directly), instead of
	// Settings.DirectDNS.
	Resolver string `json:"resolver,omitempty"`
	// Hosts are fixed addresses of node server names (Group.NodeHosts); only
	// in the map Store.GroupDNS gives, never saved with the group.
	Hosts map[string][]string `json:"hosts,omitempty"`
}

// Empty reports whether d sets nothing.
func (d *GroupDNS) Empty() bool {
	return d == nil || (d.Remote == "" && d.Resolver == "" && len(d.Hosts) == 0)
}

// AutoResolver is the server a subscription names that resolves its node
// names when the user set none: Clash proxy-server-nameserver, else its
// nameserver (Clash clients look node names up with it then); "" when it
// names none or the user turned it off.
func (g *Group) AutoResolver() string {
	if !g.DNS.Empty() || g.NoSubDNS || g.SuggestedDNS == nil {
		return ""
	}
	if g.SuggestedDNS.Resolver != "" {
		return g.SuggestedDNS.Resolver
	}
	return g.SuggestedDNS.Remote
}

// ClashImport chooses the parts of a Clash subscription that are converted.
type ClashImport struct {
	Groups bool `json:"groups"` // proxy-groups → policy groups (分组代理)
	Rules  bool `json:"rules"`  // rules → rule sets, one per target
	DNS    bool `json:"dns"`    // nameserver-policy and hosts → DNS overrides
	// SubDNS takes the server the subscription names for its nodes' names
	// (Clash proxy-server-nameserver, a direct sing-box server) as
	// Group.DNS.Resolver; SubRemote takes its other one (Clash nameserver, a
	// sing-box server through the proxy) as Group.DNS.Remote. An airport's
	// DNS may not answer every site, so the remote one is only taken when
	// asked for (2.6.0; it came with SubDNS before).
	SubDNS    bool `json:"subDns"`
	SubRemote bool `json:"subRemote,omitempty"`
}

// SubscriptionInfo is parsed from the "subscription-userinfo" response header.
type SubscriptionInfo struct {
	Upload   int64 `json:"upload"`
	Download int64 `json:"download"`
	Total    int64 `json:"total"`
	Expire   int64 `json:"expire"`
}

// DNSOverride decides the addresses of some domains: with Server, a DNS
// server of its own answers them (for example the DNS of a provider that
// unlocks streaming sites); with IPs, they have fixed addresses, like a hosts
// file. Server and IPs are not used together.
type DNSOverride struct {
	// Domains are domain suffixes with Server (a domain and its
	// subdomains), full names with IPs.
	Domains  []string `json:"domains"`
	Server   string   `json:"server,omitempty"`   // same forms as RemoteDNS
	ViaProxy bool     `json:"viaProxy,omitempty"` // Server is asked through the proxy
	IPs      []string `json:"ips,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
	// From is the subscription (group ID) whose Clash DNS settings made
	// this override; an update of the subscription replaces it.
	From int64 `json:"from,omitempty"`
}

type Settings struct {
	Theme       string `json:"theme"` // auto | light | dark
	AccentColor string `json:"accentColor"`
	// ThemeStyle "duo": two colours, AccentColor and AccentColor2 (title bar,
	// main buttons, background glow); "" one colour
	ThemeStyle   string `json:"themeStyle,omitempty"`
	AccentColor2 string `json:"accentColor2,omitempty"`
	Language     string `json:"language"`
	// How far the light theme is dimmed and how deep the dark theme goes,
	// 0-100 (see DefaultSettings for the defaults).
	LightLevel int `json:"lightLevel"`
	DarkLevel  int `json:"darkLevel"`
	// ThemeScale is the version of the level scales: 2 since v2.1, whose
	// scales reach further both ways (older levels are converted once).
	ThemeScale   int      `json:"themeScale"`
	RecentColors []string `json:"recentColors,omitempty"` // custom accent colours, newest first

	ListenAddress string `json:"listenAddress"`
	MixedPort     int    `json:"mixedPort"`
	AllowLAN      bool   `json:"allowLan"`
	// LocalPort (Android, 3.1.1): the mixed port is open to the apps of the
	// phone (127.0.0.1) in VPN mode too. Without it, and without AllowLAN,
	// the VPN mode opens no port at all: an open port without a password
	// lets any app use the proxy, or find it. NextBox for Windows always
	// opens its port and does not read this.
	LocalPort   bool `json:"localPort,omitempty"`
	SystemProxy bool `json:"systemProxy"`

	TunEnabled     bool   `json:"tunEnabled"`
	TunStack       string `json:"tunStack"` // not used since the core is sing-box 1.15 (one TUN stack); kept for old settings files
	TunStrictRoute bool   `json:"tunStrictRoute"`
	TunMTU         int    `json:"tunMtu"`
	// FakeIP answers DNS queries for proxied domains with addresses from a
	// reserved range (TUN mode only); FakeIPExclude lists domain suffixes,
	// one per line, that always get real addresses.
	TunFakeIP     bool   `json:"tunFakeIp"`
	FakeIPExclude string `json:"fakeIpExclude"`
	// TunExclude lists IP ranges (one per line) that stay out of the TUN
	// interface and keep the routes Windows has for them, e.g. Tailscale's
	// 100.64.0.0/10.
	TunExclude string `json:"tunExclude"`

	RouteMode string `json:"routeMode"` // global | rule | direct
	BlockAds  bool   `json:"blockAds"`  // in every mode
	// AdBlockSource is the list ads are blocked by (config.AdBlockSources):
	// "" for the built-in one
	AdBlockSource string `json:"adBlockSource,omitempty"`
	// Rules and Scenes only apply in rule mode. Rules are checked in order;
	// ad blocking and each scene have a place among them (KindAds,
	// KindScene), so that the user decides what is checked first.
	Rules  []Rule  `json:"rules"`
	Scenes []Scene `json:"scenes"`
	// FinalTarget is where traffic no step matched goes in rule mode
	// (the last step, "everything else"): "" for the selected node,
	// TargetDirect or a policy group (PolicyTarget). See Final.
	FinalTarget string `json:"finalTarget,omitempty"`
	// Schemes are the routing schemes (3.1, schemes.go) and SchemeID the one
	// in use, whose table is Rules, Scenes and FinalTarget above. No list: one
	// scheme, the first (ID 0).
	Schemes  []Scheme `json:"schemes,omitempty"`
	SchemeID int64    `json:"schemeId,omitempty"`
	// The rule lists of v1.2 and of NextBox for Android (one rule per line);
	// converted into Rules when found, see migrateRules.
	DirectRules   string `json:"directRules,omitempty"`
	ProxyRules    string `json:"proxyRules,omitempty"`
	BlockRules    string `json:"blockRules,omitempty"`
	RuleSetMirror string `json:"ruleSetMirror"`
	// How the routing rules page looks: "cards" (the scene cards and a rule
	// list; new installs since 2.5) or "path" (the route, steps in order; ""
	// too, the default before 2.5). The service catalog of 2.2–2.4 ("apps")
	// is gone and becomes cards. RouteHideOff hides the steps that are
	// switched off (scenes, ad blocking). Display only.
	RouteView    string `json:"routeView,omitempty"`
	RouteHideOff bool   `json:"routeHideOff,omitempty"`
	// ResolveDNS is how domain names are resolved for the steps matching IP
	// addresses (IP ranges, IP regions, "bypass mainland China"):
	// ResolveSmart, ResolveRemote or ResolveDirect. A new installation starts
	// with ResolveRemote since 3.0.4 (Open); a settings file without the
	// choice means ResolveSmart, the default before. Known foreign sites are
	// never resolved for this (see config.ForeignSites).
	ResolveDNS string `json:"bypassResolve,omitempty"`
	// LegacyResolveDNS is the choice as saved before 2.6 ("bypassDns":
	// remote or direct), read once by Normalize.
	LegacyResolveDNS string `json:"bypassDns,omitempty"`

	RemoteDNS string `json:"remoteDns"`
	DirectDNS string `json:"directDns"`

	// RemoteDNSBackup is asked in place of RemoteDNS when that gives no
	// answer (a node whose server does not get to it). Empty: chosen by
	// NextBox, see config.BackupRemoteDNS.
	RemoteDNSBackup string `json:"remoteDnsBackup,omitempty"`

	// DNSScheme is the version of the default DNS servers the settings know
	// (see migrateDNS).
	DNSScheme int `json:"dnsScheme,omitempty"`
	// DefaultsScheme is the version of the other defaults the settings know
	// (see migrateDefaults).
	DefaultsScheme int `json:"defaultsScheme,omitempty"`
	// DNSOverrides (DNS 复写) decide the addresses of some domains before
	// the DNS servers above.
	DNSOverrides []DNSOverride `json:"dnsOverrides,omitempty"`
	// FakeOverSubDNS (订阅的复写不拦 FakeIP, 3.1): with FakeIP on, the overrides
	// a subscription brought whose server is asked directly are not used, so
	// their domains get FakeIP addresses like any other and the node resolves
	// them. Off unless the user turns it on: see config.subOverridesForFake.
	FakeOverSubDNS bool `json:"fakeOverSubDns,omitempty"`
	EnableIPv6     bool `json:"enableIpv6"`
	Sniff          bool `json:"sniff"`

	TestURL string `json:"testUrl"`
	// TestURLScheme is the version of the default test URL the settings
	// know (see migrateTestURL).
	TestURLScheme   int `json:"testUrlScheme,omitempty"`
	TestTimeout     int `json:"testTimeout"` // ms
	TestConcurrency int `json:"testConcurrency"`
	// TestMode is how a speed test measures: TestTCP (the time to reach the
	// server) or TestURL (a request through the node). Protocols over UDP and
	// chain proxies are always tested by URL.
	TestMode string `json:"testMode"`
	// SortAfterTest is what happens to the order of a group after a speed
	// test of it: SortDefault, SortByLatency or SortNone; SortAsk ("") until
	// the user has chosen, which the first test of a group asks once.
	SortAfterTest string `json:"sortAfterTest"`
	// HideRisk switches off the marks on nodes whose own parameters make them
	// risky (Profile.Risk); shown unless set (3.0.5).
	HideRisk bool `json:"hideRisk,omitempty"`
	// HideServer keeps the server addresses out of the node lists and the
	// home page (3.1); the editor of a node still shows its address.
	HideServer bool `json:"hideServer,omitempty"`
	// NextBox for Android (3.1): the connections through the node are closed
	// when the network changes and when the phone wakes from sleep, unless
	// these are set. (A connection that died while the phone slept otherwise
	// stays until it times out.)
	NoResetOnNetwork bool `json:"noResetOnNetwork,omitempty"`
	NoResetOnWake    bool `json:"noResetOnWake,omitempty"`
	// The download speed test: the file downloaded through each node, and
	// how long (seconds) and how much (MB) at most per node; 0 = defaults.
	SpeedTestURL     string `json:"speedTestUrl,omitempty"`
	SpeedTestSeconds int    `json:"speedTestSeconds,omitempty"`
	SpeedTestMB      int    `json:"speedTestMb,omitempty"`
	// ExitFamily is which address 查出口 IP asks for: "" whatever the node
	// uses by itself, "4" or "6" that kind only (a node often has an IPv6
	// exit beside the IPv4 one that shows).
	ExitFamily string `json:"exitFamily,omitempty"`

	// NextBox for Windows only (NextBox for Android leaves them alone):
	// Hotkeys are the system-wide key combinations, by action ("Ctrl+Alt+P");
	// TrayItems the parts of the tray menu that are shown (nil = all);
	// NodeView how the node page lists nodes ("list" or "grid").
	Hotkeys   map[string]string `json:"hotkeys,omitempty"`
	TrayItems []string          `json:"trayItems,omitempty"`
	// TrayScheme is the version of the tray parts TrayItems knows (see migrateTray).
	TrayScheme int    `json:"trayScheme,omitempty"`
	NodeView   string `json:"nodeView,omitempty"`
	// Mica lets the desktop show through the window (Windows 11)
	Mica bool `json:"mica,omitempty"`
	// SolidUI turns the glass of the Qt interface off: cards, menus and
	// dialogs are opaque (they are clear glass unless this is set)
	SolidUI bool `json:"solidUI,omitempty"`
	// GlassLevel is how clear that glass is, 1 (nearly solid) to 100 (as
	// clear as text over it stays readable); 0 = not chosen, the look it
	// had before there was a choice (45)
	GlassLevel int `json:"glassLevel,omitempty"`
	// Background is the background picture, a copy in the data folder
	// ("background-<unix>.<ext>", "" = none); BackgroundOpacity how solid the
	// cards over it are (percent, 0 = DefaultBackgroundOpacity); BackgroundBlur
	// how much the picture is blurred: "" (a little), "none" or "strong".
	Background        string `json:"background,omitempty"`
	BackgroundOpacity int    `json:"backgroundOpacity,omitempty"`
	BackgroundBlur    string `json:"backgroundBlur,omitempty"`
	// NoLocalBackup turns off the daily backup on this device (v2.7).
	NoLocalBackup bool `json:"noLocalBackup,omitempty"`

	SubUserAgent     string `json:"subUserAgent"`
	SubUpdateByProxy bool   `json:"subUpdateByProxy"`
	// SubFetch is how subscriptions are downloaded (v2.7): "" (auto: through
	// the proxy while connected, direct if that fails), "direct" or "proxy"
	// (while connected). SubUpdateByProxy of earlier versions means "proxy".
	SubFetch       string `json:"subFetch,omitempty"`
	SubAutoUpdate  bool   `json:"subAutoUpdate"`  // refresh subscriptions in the background
	SubUpdateHours int    `json:"subUpdateHours"` // ... once they are older than this
	// KeepDuplicates keeps the nodes of a subscription (or of an imported
	// Clash / sing-box config) that connect the same way as one before them
	// in its list; without it they are left out, and the update says which.
	KeepDuplicates bool `json:"keepDuplicates"`
	// DupPoliciesAsked: the interface has told once that there are policy
	// groups of the same name (the copies earlier versions made every time a
	// backup was imported again) and offered to merge them
	// (Store.MergeDuplicatePolicies).
	DupPoliciesAsked bool `json:"dupPoliciesAsked,omitempty"`
	AutoCheckUpdate  bool `json:"autoCheckUpdate"` // before 2.6.0; see UpdateMode
	// UpdateMode: "" checks GitHub once a day and asks whether to download a
	// new version (2.6.0, on for everyone); UpdateOff does not check.
	UpdateMode string `json:"updateMode,omitempty"`
	// UpdateIgnored is a version the user chose to skip: it is not offered again.
	UpdateIgnored string `json:"updateIgnored,omitempty"`
	// The tray menu (Windows): groups left out of it, and its node list
	// folded away.
	TrayHiddenGroups []int64 `json:"trayHiddenGroups,omitempty"`
	TrayNodesFolded  bool    `json:"trayNodesFolded,omitempty"`

	CountrySource      string `json:"countrySource"`      // CountryExit or CountryServer
	CountryNoticeShown bool   `json:"countryNoticeShown"` // the choice was explained once
	RuleTipShown       bool   `json:"ruleTipShown"`       // rule mode was explained on the home page
	// ServiceTipShown: the home page told once that the NextBox service on
	// this computer is the one of NextBox 2.x and has to be updated (Windows)
	ServiceTipShown bool `json:"serviceTipShown,omitempty"`
	// The stall monitor (3.0, package stall): it is on unless StallMonitorOff
	// is set; StallQuiet keeps its records without a card on the home page.
	// StallNoRecover (3.1.1): it only records; connections that went dead are
	// not reset (自动恢复 is on unless this is set).
	StallMonitorOff bool `json:"stallMonitorOff,omitempty"`
	StallQuiet      bool `json:"stallQuiet,omitempty"`
	StallNoRecover  bool `json:"stallNoRecover,omitempty"`

	LogLevel       string `json:"logLevel"`
	LogToFile      bool   `json:"logToFile"`    // also write the log to config/logs
	LogFileMaxMB   int    `json:"logFileMaxMb"` // start a new file beyond this size
	LogKeepDays    int    `json:"logKeepDays"`  // delete log files older than this; 0 keeps all
	LogViewLimit   int    `json:"logViewLimit"` // lines kept on the log page
	ConnectOnStart bool   `json:"connectOnStart"`
	AutoStart      bool   `json:"autoStart"`
	// AutoStartConnect connects to the last node when started by Windows.
	AutoStartConnect bool `json:"autoStartConnect"`
	// AutoStartShow opens the window when Windows starts NextBox; without
	// it a start by Windows stays in the tray.
	AutoStartShow bool `json:"autoStartShow,omitempty"`
	CloseToTray   bool `json:"closeToTray"` // the close button hides the window to the tray
	FindProcess   bool `json:"findProcess"` // resolve the process of each connection (small overhead)
}

const (
	// LocalRuleSetMirror uses the rule-sets bundled in the executable
	// (geosite-cn, geoip-cn, geosite-geolocation-!cn); anything else is fetched
	// from RemoteRuleSetMirror.
	LocalRuleSetMirror  = "local"
	RemoteRuleSetMirror = "https://testingcf.jsdelivr.net/gh/SagerNet/sing-{kind}@rule-set/{name}.srs"
)

// Settings.TestMode values.
const (
	TestTCP = "tcp"
	TestURL = "url"
)

// Settings.SortAfterTest values.
const (
	SortAsk       = "" // not chosen yet: asked on the first test of a group
	SortByLatency = "latency"
	SortNone      = "none"
	SortDefault   = "default" // back to the order of the subscription (Group.SubOrder)
)

// Settings.ResolveDNS values.
const (
	ResolveDirect = "direct" // the direct DNS: answers as the site is reached from here
	ResolveRemote = "remote" // the remote DNS, through the proxy: never tampered with
	// ResolveSmart asks the direct DNS first and keeps its answer when it is
	// an address in mainland China (the CDN node nearest to here); any other
	// answer (a foreign site, or a tampered one) is dropped and the remote
	// DNS asked instead. The direct DNS so sees every name that is in no
	// list, which is why it is no longer where a new installation starts.
	ResolveSmart = "smart"
)

// DefaultBackgroundOpacity is how solid the cards over a background picture
// are, in percent.
const DefaultBackgroundOpacity = 78

// DefaultSubUserAgent is the User-Agent subscriptions are downloaded with.
// Servers choose the format by it: this one gets a Clash Meta (mihomo)
// config, as Clash clients such as FlClash do. The one before also named
// sing-box, for which some servers send a config written for their own
// sing-box version, with fields this core does not take.
const DefaultSubUserAgent = "clash-verge/v2.4.2 NextBox (mihomo compatible)"

func DefaultSettings() Settings {
	return Settings{
		Theme:            "auto",
		AccentColor:      "#F472B6",
		AccentColor2:     "#60A5FA",
		Language:         "zh-CN",
		ListenAddress:    "127.0.0.1",
		MixedPort:        2030,
		SystemProxy:      true,
		CloseToTray:      true,
		TunStack:         "mixed",
		TunStrictRoute:   true,
		TunMTU:           9000,
		TunFakeIP:        true,
		FakeIPExclude:    DefaultFakeIPExclude,
		RouteMode:        "global", // nothing to set up; rule mode bypasses mainland China
		Scenes:           DefaultScenes(),
		Rules:            []Rule{},
		DarkLevel:        DefaultDarkLevel,
		LightLevel:       DefaultLightLevel,
		ThemeScale:       ThemeScale,
		AutoStartConnect: true,
		RuleSetMirror:    LocalRuleSetMirror,
		ResolveDNS:       ResolveSmart,
		RemoteDNS:        "https://1.1.1.1/dns-query",
		DirectDNS:        DefaultDirectDNS,
		DNSScheme:        DNSScheme,
		DefaultsScheme:   DefaultsScheme,
		Sniff:            true,
		TestURL:          geo.DefaultTestURL,
		TestURLScheme:    TestURLScheme,
		TrayScheme:       TrayScheme,
		TestTimeout:      DefaultTestTimeout,
		TestConcurrency:  16,
		TestMode:         TestURL,
		SubUserAgent:     DefaultSubUserAgent,
		SubAutoUpdate:    true,
		SubUpdateHours:   12,
		CountrySource:    CountryExit,
		LogLevel:         "info",
		LogFileMaxMB:     10,
		LogKeepDays:      7,
		LogViewLimit:     500,
	}
}

// fillDefaults repairs zero values left by older or hand-edited data files.
func (s *Settings) fillDefaults() {
	d := DefaultSettings()
	if s.RouteView == "apps" {
		s.RouteView = "cards"
	}
	if s.Theme == "" {
		s.Theme = d.Theme
	}
	if s.AccentColor2 == "" {
		s.AccentColor2 = d.AccentColor2
	}
	if s.ThemeStyle != "duo" {
		s.ThemeStyle = ""
	}
	if s.AccentColor == "" {
		s.AccentColor = d.AccentColor
	}
	if s.Language == "" {
		s.Language = d.Language
	}
	if s.ListenAddress == "" {
		s.ListenAddress = d.ListenAddress
	}
	if s.MixedPort <= 0 || s.MixedPort > 65535 {
		s.MixedPort = d.MixedPort
	}
	if s.TunStack == "" {
		s.TunStack = d.TunStack
	}
	if s.TunMTU <= 0 {
		s.TunMTU = d.TunMTU
	}
	if s.RouteMode != "rule" && s.RouteMode != "direct" {
		s.RouteMode = "global"
	}
	if s.Final() == TargetProxy {
		s.FinalTarget = ""
	}
	s.LightLevel = clamp(s.LightLevel, 0, 100)
	s.DarkLevel = clamp(s.DarkLevel, 0, 100)
	s.migrateLevels()
	s.migrateTestURL()
	s.migrateDNS()
	s.migrateDefaults()
	s.migrateTray()
	s.migrateRules()
	s.Scenes = mergeScenes(s.Scenes)
	s.Rules = placeSteps(cleanRules(splitSteam(s.Rules)), s.Scenes)
	s.tidySchemes()
	if s.RuleSetMirror == "" {
		s.RuleSetMirror = d.RuleSetMirror
	}
	// before 2.6 the choice was remote (the default) or direct: the direct
	// one stays, the remote one becomes the smart one, which asks it for
	// every site outside mainland China anyway
	if s.ResolveDNS == "" && s.LegacyResolveDNS == ResolveDirect {
		s.ResolveDNS = ResolveDirect
	}
	s.LegacyResolveDNS = ""
	if s.ResolveDNS != ResolveDirect && s.ResolveDNS != ResolveRemote {
		s.ResolveDNS = ResolveSmart
	}
	if s.RemoteDNS == "" {
		s.RemoteDNS = d.RemoteDNS
	}
	if s.DirectDNS == "" {
		s.DirectDNS = d.DirectDNS
	}
	if s.TestURL == "" {
		s.TestURL = d.TestURL
	}
	if s.TestTimeout <= 0 {
		s.TestTimeout = d.TestTimeout
	}
	if s.TestConcurrency <= 0 {
		s.TestConcurrency = d.TestConcurrency
	}
	if s.TestMode != TestTCP {
		s.TestMode = TestURL
	}
	switch s.SortAfterTest {
	case SortDefault, SortByLatency, SortNone:
	default:
		s.SortAfterTest = SortAsk
	}
	// the default of an older version follows the new one; a custom value stays
	if s.SubUserAgent == "" || (strings.HasPrefix(s.SubUserAgent, "NextBox/") && strings.HasSuffix(s.SubUserAgent, " (sing-box; ClashMeta compatible)")) {
		s.SubUserAgent = d.SubUserAgent
	}
	if s.CountrySource != CountryServer {
		s.CountrySource = CountryExit
	}
	if s.SubUpdateHours <= 0 {
		s.SubUpdateHours = d.SubUpdateHours
	}
	if s.LogLevel == "" {
		s.LogLevel = d.LogLevel
	}
	if s.LogFileMaxMB <= 0 {
		s.LogFileMaxMB = d.LogFileMaxMB
	}
	if s.LogKeepDays < 0 {
		s.LogKeepDays = 0
	}
	if s.LogViewLimit <= 0 {
		s.LogViewLimit = d.LogViewLimit
	}
}

// UpdateOff is the UpdateMode that does not look for new versions.
const UpdateOff = "off"

// HostName is what a subscription is called when nothing names it: the host
// of its address, without "www." (as link.Classify gives it).
func HostName(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

// placeholderNames are what a subscription added without a name was called
// before it took its server's (新订阅, in the three languages).
var placeholderNames = []string{"新订阅", "新訂閱", "New subscription"}

// NameFollows reports whether the name of a subscription is not the user's
// own and follows the server: an update that brings a title renames it.
// That is a name marked AutoName; and for a subscription added before names
// were marked, one that still is what it got without anybody typing it (the
// host of its address, or the placeholder).
func (g *Group) NameFollows() bool {
	if g.URL == "" {
		return false
	}
	name := strings.TrimSpace(g.Name)
	return g.AutoName || name == HostName(g.URL) || slices.Contains(placeholderNames, name)
}

// FollowTitle gives the group the name its server sends (title, "" for
// none) when its name follows the server; it reports whether the name
// changed.
func (g *Group) FollowTitle(title string) bool {
	title = strings.TrimSpace(title)
	if title == "" || !g.NameFollows() {
		return false
	}
	changed := title != g.Name
	g.Name, g.AutoName = title, true
	return changed
}
