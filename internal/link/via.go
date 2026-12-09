package link

// Nodes reached through another node, as Clash configs write them: a proxy
// with dialer-proxy (the node, or the group, it dials through) and a relay
// proxy-group (its proxies in order, the last one the exit). The node keeps
// the outbound it dials through under ViaKey (nested for longer chains); the
// config builder turns that into hops, as for a chain proxy, and removes it.

import (
	"encoding/json"
	"fmt"
	"strings"

	"nextbox/internal/i18n"
)

// ViaKey holds, in a node's outbound, the outbound of the node it dials
// through. It is NextBox's own and never reaches the core.
const ViaKey = "nextbox_via"

// MaxVia is the most hops a node may dial through (store.MaxChainLength - 1).
const MaxVia = 4

// Via is the outbound ob dials through, nil for none.
func Via(ob map[string]any) map[string]any {
	v, _ := ob[ViaKey].(map[string]any)
	return v
}

// Hops are the outbounds of ob in dialing order, the node it dials through
// first and ob last, each without ViaKey.
func Hops(ob map[string]any) []map[string]any {
	var hops []map[string]any
	for cur := ob; cur != nil && len(hops) <= MaxVia; cur = Via(cur) {
		h := make(map[string]any, len(cur))
		for k, v := range cur {
			if k != ViaKey {
				h[k] = v
			}
		}
		hops = append([]map[string]any{h}, hops...)
	}
	return hops
}

// clashGroup is a proxy-group as dialer-proxy and relay need it.
type clashGroup struct {
	Type    string
	Proxies []string
}

// clashVia gives the nodes their dialer-proxy and adds one node per relay
// group; the notes say what could not be resolved.
func clashVia(nodes []*Node, raws []map[string]any, groupList []any) ([]*Node, []string) {
	byName := map[string]*Node{}
	for _, n := range nodes {
		byName[n.Name] = n
	}
	groups := map[string]clashGroup{}
	var relays []string
	for _, item := range groupList {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		g := cmap(m)
		name := g.s("name")
		if name == "" {
			continue
		}
		cg := clashGroup{Type: strings.ToLower(g.s("type")), Proxies: g.list("proxies")}
		groups[name] = cg
		if cg.Type == "relay" {
			relays = append(relays, name)
		}
	}
	// node is the node a name means for dialing: a proxy, or the first one a
	// group reaches (what Clash selects until told otherwise)
	var node func(name string, depth int) *Node
	node = func(name string, depth int) *Node {
		if n := byName[name]; n != nil {
			return n
		}
		g, ok := groups[name]
		if !ok || depth > 8 || g.Type == "relay" {
			return nil
		}
		for _, p := range g.Proxies {
			if n := node(p, depth+1); n != nil {
				return n
			}
		}
		return nil
	}
	var notes []string
	for i, n := range nodes {
		d := strings.TrimSpace(cmap(raws[i]).s("dialer-proxy"))
		if d == "" {
			continue
		}
		via := node(d, 0)
		switch {
		case via == nil || via == n:
			notes = append(notes, fmt.Sprintf(i18n.T("%s：找不到中转节点 %s，改为直接连接"), n.Name, d))
		case len(Hops(via.Outbound)) >= MaxVia:
			notes = append(notes, fmt.Sprintf(i18n.T("%s：中转层数太多，改为直接连接"), n.Name))
		default:
			n.Outbound[ViaKey] = cloneOutbound(via.Outbound)
		}
	}
	for _, name := range relays {
		var hops []*Node
		for _, p := range groups[name].Proxies {
			if n := node(p, 0); n != nil {
				hops = append(hops, n)
			}
		}
		if len(hops) < 2 || len(hops) > MaxVia+1 {
			notes = append(notes, fmt.Sprintf(i18n.T("%s：relay 组需要 2 到 %d 个节点"), name, MaxVia+1))
			continue
		}
		var ob map[string]any
		for _, h := range hops {
			next := cloneOutbound(h.Outbound)
			delete(next, ViaKey) // the relay decides how each hop is reached
			if ob != nil {
				next[ViaKey] = ob
			}
			ob = next
		}
		n := &Node{Name: name, Outbound: ob}
		nodes = append(nodes, n)
		byName[name] = n
	}
	return nodes, notes
}

// cloneOutbound is a deep copy of an outbound.
func cloneOutbound(ob map[string]any) map[string]any {
	b, _ := json.Marshal(ob)
	var out map[string]any
	json.Unmarshal(b, &out)
	return out
}
