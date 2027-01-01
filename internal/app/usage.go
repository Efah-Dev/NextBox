package app

// What each node has carried (the 用量 of a node): read from the core's list
// of connections, each of which names the node it goes through. The total
// the core counts (/traffic) cannot be used for this: it holds the direct
// connections too, and the connections that go through other nodes than the
// one chosen on the home page (rules sent to a node, policy groups, and
// those opened before the node was switched).

import (
	"context"

	"nextbox/internal/core"
)

// usageBook remembers how much every open connection had carried when it
// was last looked at.
type usageBook struct {
	seen map[string][2]int64 // by connection: up, down
}

// add takes a look at the connections and returns what each node carried
// since the look before (up, down), by node ID. byTag has the nodes of the
// running core by their outbound tag; a connection that goes through none
// of them (direct, blocked, answered by the core) is nobody's.
//
// A connection counts for the node it was opened through for as long as it
// lives. What it carried between the last look and its end is not seen, and
// neither is one that came and went between two looks: the numbers are a
// little low rather than somebody else's.
func (b *usageBook) add(conns []core.Connection, byTag map[string]int64) map[int64][2]int64 {
	out := map[int64][2]int64{}
	seen := make(map[string][2]int64, len(conns))
	for _, c := range conns {
		was, known := b.seen[c.ID]
		seen[c.ID] = [2]int64{c.Upload, c.Download}
		id := int64(0)
		for _, tag := range c.Chains {
			if n, ok := byTag[tag]; ok {
				id = n
				break
			}
		}
		if id == 0 {
			continue
		}
		up, down := c.Upload, c.Download
		if known {
			up, down = up-was[0], down-was[1]
		}
		if up < 0 || down < 0 || up+down == 0 {
			continue
		}
		n := out[id]
		out[id] = [2]int64{n[0] + up, n[1] + down}
	}
	b.seen = seen // the ones that ended are forgotten
	return out
}

// usageLoop books the traffic of proc's connections on their nodes, each
// time look says that something passed.
func (a *App) usageLoop(ctx context.Context, proc *core.Process, look <-chan struct{}) {
	// the nodes of this core: the tags are given at its start and stay
	a.mu.Lock()
	byTag := make(map[string]int64, len(a.nodeTags))
	if a.proc == proc {
		for id, tag := range a.nodeTags {
			byTag[tag] = id
		}
	}
	a.mu.Unlock()
	if len(byTag) == 0 {
		return // everything direct: nothing to book
	}
	var book usageBook
	for {
		select {
		case <-ctx.Done():
			return
		case <-proc.Done():
			return
		case <-look:
		}
		conns, err := proc.API.Connections(ctx)
		if err != nil {
			continue
		}
		a.bookUsage(&book, conns.Connections, byTag)
	}
}

func (a *App) bookUsage(book *usageBook, conns []core.Connection, byTag map[string]int64) {
	for id, n := range book.add(conns, byTag) {
		a.store.AddTraffic(id, n[0], n[1])
	}
}
