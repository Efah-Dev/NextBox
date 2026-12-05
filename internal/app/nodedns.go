package app

import (
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"nextbox/internal/config"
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
	if gid, host, ok := a.lookups.Failed(line); ok {
		wruntime.EventsEmit(a.ctx, "node-dns-failed", NodeLookupFailed{GroupID: gid, Host: host})
	}
}
