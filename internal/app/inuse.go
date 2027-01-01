package app

// The nodes the running core works with (3.1.1).
//
// The core has its own copy of every node it was started with. An edit of
// one, an update of its subscription that moves it to another server, or
// its removal changes the list and not the core: the connection went on
// through the old server until somebody reconnected. Only an edit of the
// running node itself restarted the core; a node that a policy group uses,
// that a rule sends traffic to, or that other nodes are dialed through
// (front, landing, a hop of a chain proxy) was never looked at.
//
// So a start notes how each node it loads connects (usedNodes), and whatever
// changes nodes asks afterwards whether one that is in use is no longer the
// same (reconnectIfUsed): then the core is restarted, with a line in the log
// that says why.

import (
	"fmt"
	"maps"
	"slices"

	"nextbox/internal/config"
	"nextbox/internal/i18n"
	"nextbox/internal/store"
)

// usedNode is a node as the running core was started with it.
type usedNode struct {
	name string
	// key is usedKey at the start
	key string
	// always: a member of a policy group the configuration uses, or a node a
	// rule sends traffic to by itself. Such a node is in use whichever node
	// is the running one; the others are only while they are it.
	always bool
}

// usedKey identifies how a node connects, with everything it is dialed
// through (outboundKey: its own outbound, the hops of a chain proxy, the
// front and landing node of its group) and the network adapter it is bound
// to. Not its name: a node a subscription renames is the same node.
func (a *App) usedKey(p store.Profile) string {
	return a.outboundKey(p) + "|" + p.Interface
}

// usedNodes notes the nodes of a configuration that is being started.
func (a *App) usedNodes(in config.Input) map[int64]usedNode {
	all, _, _ := in.Tags()
	used := make(map[int64]usedNode, len(all))
	for _, p := range all {
		used[p.ID] = usedNode{name: p.Name, key: a.usedKey(p)}
	}
	always := func(p store.Profile) {
		u := used[p.ID]
		u.always = true
		used[p.ID] = u
	}
	for _, pi := range in.Policies {
		for _, m := range pi.Members {
			always(m)
		}
	}
	for _, p := range in.Pinned {
		always(p)
	}
	return used
}

// usedChange tells, in a line for the log, that a node the running core
// works with connects another way now or is no longer there; "" when none
// does, when no core runs, and when a restart would have nothing to connect
// with.
//
// The running node itself being gone is no reason: deleting it (or an
// update that no longer lists it) leaves the connection as it is, as it
// always did, until the user picks another node. A restart could only end
// in "no node selected".
func (a *App) usedChange() string {
	a.mu.Lock()
	running, viaPolicy := a.runningID, a.runningPolicy != 0
	used := maps.Clone(a.used)
	if a.proc == nil {
		used = nil
	}
	a.mu.Unlock()
	var changed, gone []string
	for _, id := range slices.Sorted(maps.Keys(used)) {
		u := used[id]
		if !u.always && id != running {
			continue // loaded, not in use: switching to it looks at it again (switchNode)
		}
		p, ok := a.store.Profile(id)
		switch {
		case !ok && id == running && !viaPolicy:
		case !ok:
			gone = append(gone, u.name)
		case a.usedKey(p) != u.key:
			changed = append(changed, p.Name)
		}
	}
	if len(changed)+len(gone) == 0 {
		return ""
	}
	if !a.hasTarget() {
		return ""
	}
	if _, _, err := a.policyForConnect(); err != nil {
		return ""
	}
	switch {
	case len(changed)+len(gone) > 1:
		return fmt.Sprintf(i18n.T("正在使用的 %d 个节点改了或不在了，重新连接"), len(changed)+len(gone))
	case len(gone) == 1:
		return fmt.Sprintf(i18n.T("正在使用的节点“%s”不在了，重新连接"), gone[0])
	}
	return fmt.Sprintf(i18n.T("正在使用的节点“%s”改了，重新连接"), changed[0])
}

// reconnectIfUsed restarts the running core when a node it works with was
// changed or removed (usedChange), and says so in the log. Called after
// whatever changes nodes: an edit, a deletion, an update of a subscription.
// While several subscriptions are updated together the restart waits for
// the last of them, like the one for changed routing (updateSubscriptions).
func (a *App) reconnectIfUsed() {
	why := a.usedChange()
	if why == "" {
		return
	}
	a.mu.Lock()
	hold := a.holdRestart > 0
	said := hold && a.heldUsed
	a.heldRestart = a.heldRestart || hold
	a.heldUsed = a.heldUsed || hold
	if !hold {
		// said and decided once: the restart that comes notes the nodes
		// anew. (Not while it waits for the end of a batch: what is noted
		// stays until a restart is really on its way, so that a restart
		// which got lost is asked for again by the next look.)
		a.used = nil
	}
	a.mu.Unlock()
	if !said {
		a.log(why)
	}
	if !hold {
		reconnectUsed(a)
	}
}

// reconnectUsed does the restart reconnectIfUsed decided on, in the
// background: the caller is answering the interface. (A variable: the tests
// count it instead of starting a core.)
var reconnectUsed = func(a *App) {
	go func() {
		if err := a.restartIfRunning(); err != nil {
			a.log(err.Error())
		}
	}()
}
