package app

import (
	"strings"
	"time"

	"nextbox/internal/config"
	"nextbox/internal/core"
	"nextbox/internal/i18n"
	"nextbox/internal/store"
)

// How the nodes' server names are looked up (config/nodedns.go): the counts
// of the DNS override list, the hint when a name cannot be looked up, and the
// TCP test, which cannot ask another DNS than the system's.

// DNSOverrideHits gives, for each override in list (saved or being edited),
// how many nodes it looks up the server of ("含 N 个节点").
func (a *App) DNSOverrideHits(list []store.DNSOverride) []config.OverrideHits {
	return config.NodeOverrideCounts(list, a.store.Profiles(0))
}

// ownNodeDNS reports whether a node's server name is looked up with another
// DNS than the direct one (an override, its subscription's): the TCP test
// dials with the system's DNS, so such a node gets a URL test instead.
func ownNodeDNS(n store.Profile, s store.Settings, groups map[int64]store.GroupDNS) bool {
	return config.NodeResolver(s.DNSOverrides, groups, config.ServerName(n), n.GroupID) != ""
}

// LookupFailedText is the latency error of a node whose server name could not
// be looked up; the node lists show it in place of 超时.
func LookupFailedText() string { return i18n.T("解析失败") }

// NodeLookupFailed is the "node-dns-failed" event: a node's server name could
// not be looked up with the direct DNS, so its subscription may need its own.
type NodeLookupFailed struct {
	GroupID int64  `json:"groupId"`
	Host    string `json:"host"`
}

// watchLookups starts watching the core's log for the nodes of a new connection.
func (a *App) watchLookups(in config.Input) {
	subs := map[int64]bool{}
	for _, g := range a.store.Groups() {
		subs[g.ID] = g.URL != ""
	}
	a.lookups.Reset(in, subs)
}

// coreLog takes a line of the core's log.
func (a *App) coreLog(line string) {
	a.logs.Append(line)
	if config.RemoteDNSBackupUsed(line) {
		a.log(config.RemoteDNSBackupText())
	}
	if config.RemoteDNSDown(line) {
		// said once in a while, not at every pause of the core
		now := time.Now().Unix()
		if last := a.dnsDownTold.Load(); now-last > 600 && a.dnsDownTold.CompareAndSwap(last, now) {
			a.log(config.RemoteDNSDownText())
			a.notice(config.RemoteDNSDownText(), "warn")
		}
	}
	if n, down := config.OverrideDNSDown(line); down {
		// the server of a DNS override is silent and the default DNS answers
		// in its place: told once in a while, with the server it is about
		if list := a.store.Settings().DNSOverrides; n < len(list) {
			server, now := strings.TrimSpace(list[n].Server), time.Now().Unix()
			if last, told := a.ovDownTold.Load(server); !told || now-last.(int64) > 600 {
				a.ovDownTold.Store(server, now)
				a.log(config.OverrideDNSDownText(server))
				a.notice(config.OverrideDNSDownText(server), "warn")
			}
		}
	}
	f, ok := a.lookups.Failed(line)
	if !ok {
		return
	}
	// the nodes with that server name show 解析失败 instead of a timeout
	now := time.Now().Unix()
	for _, id := range f.Nodes {
		a.store.SetLatency(id, -1, LookupFailedText(), now, "url")
		a.emit("latency", core.LatencyResult{ID: id, Latency: -1, Error: LookupFailedText(), Kind: "url"})
	}
	if f.Warn {
		a.emit("node-dns-failed", NodeLookupFailed{GroupID: f.Group, Host: f.Host})
	}
}
