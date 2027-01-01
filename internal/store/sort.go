package store

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The orders a group's nodes can be sorted by (Group.SortBy).
const (
	SortByName   = "name"
	SortByType   = "type"
	SortByServer = "server"
	// SortByTransport is what a node adds to its protocol ("WS · TLS",
	// "Reality"); nodes that add nothing stay last in both directions
	SortByTransport = "transport"
	SortByRegion    = "region" // needs SetRegionFunc
	// SortBySpeed is the saved download speed; untested and failed nodes stay
	// last in both directions, as with latency
	SortBySpeed = "speed"
	// SortByPort orders by the server's port (3.1.1).
	SortByPort = "port"
	// SortByFavorite puts the nodes with a star first (3.0.6).
	SortByFavorite = "favorite"
)

// Directions of a sort (Group.SortDir); "" is the group's normal order: the
// subscription's (manual groups: the order the nodes were added in).
const (
	SortAsc  = "asc"
	SortDesc = "desc"
)

// SetRegionFunc tells the store how to find a node's region, for
// SortByRegion. Without it, nodes are not sorted by region.
func (s *Store) SetRegionFunc(f func(Profile) string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.regionOf = f
}

// SortGroup puts a group's nodes in an order and remembers it on the group:
// by one of the SortBy* keys, dir SortAsc or SortDesc; dir "" returns to the
// normal order (the key is still remembered, the apps show it). by
// "default" (or "") is the normal order with no key. Subscription updates
// sort again by what is remembered; reordering by hand forgets it.
func (s *Store) SortGroup(groupID int64, by, dir string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(groupID)
	if by == "default" {
		by = ""
	}
	if dir != SortAsc && dir != SortDesc || by == "" {
		dir = ""
	}
	if g != nil {
		g.SortBy, g.SortDir = by, dir
		if g.URL != "" {
			g.ManualOrder = dir != ""
		}
	}
	var idx []int
	var items []*Profile
	for i, p := range s.data.Profiles {
		if p.GroupID == groupID {
			idx = append(idx, i)
			items = append(items, p)
		}
	}
	s.sortLocked(g, items, by, dir)
	for k, i := range idx {
		s.data.Profiles[i] = items[k]
	}
	return s.saveDataLocked()
}

// sortLocked orders the nodes of group g: the normal order first, then by
// the key, so that equal keys keep the normal order.
func (s *Store) sortLocked(g *Group, items []*Profile, by, dir string) {
	subPos := map[int64]int{}
	if g != nil {
		for i, id := range g.SubOrder {
			subPos[id] = i
		}
	}
	// the subscription's order, nodes added by hand after it as they were added
	sort.SliceStable(items, func(i, j int) bool {
		pi, iok := subPos[items[i].ID]
		pj, jok := subPos[items[j].ID]
		if iok != jok {
			return iok
		}
		if iok {
			return pi < pj
		}
		return items[i].ID < items[j].ID
	})
	if dir == "" {
		return
	}
	desc := dir == SortDesc
	var cmp func(a, b *Profile) int
	switch by {
	case SortByLatency:
		// reversed here, not below: untested and failed nodes stay last
		slowFirst := desc
		cmp = func(a, b *Profile) int {
			ka, kb := latencyKey(a.Latency), latencyKey(b.Latency)
			if slowFirst && a.Latency > 0 && b.Latency > 0 {
				ka, kb = -ka, -kb
			}
			return ka - kb
		}
		desc = false
	case SortBySpeed:
		// reversed here: nodes without a speed stay last
		fastFirst := desc
		cmp = func(a, b *Profile) int {
			ka, kb := speedKey(a), speedKey(b)
			if ka < 0 || kb < 0 {
				return int(kb>>63) - int(ka>>63) // -1 (none) sorts after any speed
			}
			if fastFirst {
				return cmpInt64(kb, ka)
			}
			return cmpInt64(ka, kb)
		}
		desc = false
	case SortByType:
		cmp = func(a, b *Profile) int { return strings.Compare(strings.ToLower(a.Type), strings.ToLower(b.Type)) }
	case SortByServer:
		cmp = func(a, b *Profile) int { return NaturalCompare(a.Server(), b.Server()) }
	case SortByPort:
		cmp = func(a, b *Profile) int { return a.Port() - b.Port() }
	case SortByTransport:
		// reversed here: nodes that add nothing to their protocol stay last
		back := desc
		cmp = func(a, b *Profile) int {
			ka, kb := transportKey(a), transportKey(b)
			if ka == "" || kb == "" {
				switch {
				case ka != "":
					return -1
				case kb != "":
					return 1
				}
				return 0
			}
			if back {
				return strings.Compare(kb, ka)
			}
			return strings.Compare(ka, kb)
		}
		desc = false
	case SortByRegion:
		if s.regionOf == nil {
			return
		}
		region := func(p *Profile) string {
			if r := s.regionOf(*p); r != "" {
				return r
			}
			return "￿" // not recognised: last
		}
		cmp = func(a, b *Profile) int { return strings.Compare(region(a), region(b)) }
	case SortByName:
		cmp = func(a, b *Profile) int { return NaturalCompare(a.Name, b.Name) }
	case SortByFavorite:
		// favourites first whichever way; the others keep the normal order
		cmp = func(a, b *Profile) int {
			switch {
			case a.Favorite == b.Favorite:
				return 0
			case a.Favorite:
				return -1
			}
			return 1
		}
		desc = false
	default:
		return
	}
	sort.SliceStable(items, func(i, j int) bool {
		if desc {
			return cmp(items[j], items[i]) < 0
		}
		return cmp(items[i], items[j]) < 0
	})
}

// transportKey is what the lists show of a node beside its protocol, in
// lower case: the transport, what the newer protocols travel over, ShadowTLS,
// TLS or Reality, and a relay in front ("ws · tls", "reality", "" for plain
// TCP). The apps make the words themselves (Session.transportLabel,
// transportLabel in Kotlin); this is the same in the same order, so that
// what sorts together reads the same.
func transportKey(p *Profile) string {
	ob := p.Outbound
	lower := func(v any) string { s, _ := v.(string); return strings.ToLower(s) }
	var parts []string
	if tr, ok := ob["transport"].(map[string]any); ok {
		if t := lower(tr["type"]); t != "" {
			parts = append(parts, t)
		}
	}
	switch p.Type {
	case "mieru":
		udp := lower(ob["transport"]) == "udp"
		if bindings, _ := ob["port_bindings"].([]any); len(bindings) > 0 {
			udp = true
			for _, b := range bindings {
				m, _ := b.(map[string]any)
				udp = udp && lower(m["transport"]) == "udp"
			}
		}
		if udp {
			parts = append(parts, "udp")
		} else {
			parts = append(parts, "tcp")
		}
	case "trusttunnel":
		switch lower(ob["upstream_protocol"]) {
		case "http3", "h3":
			parts = append(parts, "http/3")
		case "auto":
			parts = append(parts, "http/3 · http/2")
		default:
			parts = append(parts, "http/2")
		}
	}
	if v, ok := ob["shadowtls"]; ok && v != nil && v != false && v != "" {
		parts = append(parts, "shadowtls")
	}
	if tls, ok := ob["tls"].(map[string]any); ok && tls["enabled"] == true {
		if reality, _ := tls["reality"].(map[string]any); reality["enabled"] == true {
			parts = append(parts, "reality")
		} else {
			switch p.Type {
			case "hysteria", "hysteria2", "tuic", "anytls", "naive", "shadowtls", "juicity", "trusttunnel", "masque-client":
			default:
				parts = append(parts, "tls")
			}
		}
	}
	if v, ok := ob["nextbox_via"]; ok && v != nil && v != false && v != "" {
		parts = append(parts, "~") // a relay: after the same without one
	}
	return strings.Join(parts, " · ")
}

func latencyKey(l int) int {
	switch {
	case l > 0:
		return l
	case l == 0:
		return 1 << 30
	default:
		return 1<<30 + 1
	}
}

// NaturalCompare compares names the way people read them: runs of digits by
// their value ("日本2" before "日本10"), letters without case, and a flag
// emoji (or spaces) in front not at all.
func NaturalCompare(a, b string) int {
	a, b = trimName(a), trimName(b)
	for a != "" && b != "" {
		ra, _ := utf8.DecodeRuneInString(a)
		rb, _ := utf8.DecodeRuneInString(b)
		if isDigit(ra) && isDigit(rb) {
			na, nb := digits(a), digits(b)
			if c := compareNumbers(a[:na], b[:nb]); c != 0 {
				return c
			}
			a, b = a[na:], b[nb:]
			continue
		}
		la, lb := unicode.ToLower(ra), unicode.ToLower(rb)
		if la != lb {
			if la < lb {
				return -1
			}
			return 1
		}
		a, b = a[utf8.RuneLen(ra):], b[utf8.RuneLen(rb):]
	}
	switch {
	case a == "" && b == "":
		return 0
	case a == "":
		return -1
	default:
		return 1
	}
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func digits(s string) int {
	n := 0
	for n < len(s) && isDigit(rune(s[n])) {
		n++
	}
	return n
}

// compareNumbers compares two runs of digits by value.
func compareNumbers(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// trimName drops the flag emoji (two regional indicators) and the spaces a
// node name starts with.
func trimName(s string) string {
	for {
		s = strings.TrimLeftFunc(s, unicode.IsSpace)
		r, n := utf8.DecodeRuneInString(s)
		if r < 0x1F1E6 || r > 0x1F1FF {
			return s
		}
		s = s[n:]
	}
}

// SortAfterTest orders a group once a test of the whole group is done. A
// group the user sorted (SortGroup: by a heading, either way) stays sorted
// that way, by the new results; only a group in its own order is ordered as
// Settings.SortAfterTest says: by latency, back to the normal order, or
// (anything else, "none") left as it is. Up to 3.0.4 the setting was applied
// to every group, so "the normal order" undid a sort chosen by a heading
// after every test.
func (s *Store) SortAfterTest(groupID int64, choice string) error {
	if g, ok := s.Group(groupID); ok && g.SortDir != "" {
		return s.SortGroup(groupID, g.SortBy, g.SortDir)
	}
	switch choice {
	case SortByLatency:
		return s.SortGroup(groupID, SortByLatency, SortAsc)
	case SortDefault:
		return s.SortGroup(groupID, "", "")
	}
	return nil
}

// speedKey is a node's measured download speed, -1 when it has none.
func speedKey(p *Profile) int64 {
	if p.SpeedAt == 0 || p.SpeedError != "" || p.Speed <= 0 {
		return -1
	}
	return p.Speed
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
