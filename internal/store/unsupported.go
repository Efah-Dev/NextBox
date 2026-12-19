package store

// A backup made by a newer NextBox can hold nodes this version has no use
// for: NextBox 3 runs on NextBox-core, which has protocols that the sing-box
// of this version does not. Such a node would be listed here and then keep
// the core from starting ("unknown outbound type"), also for other nodes
// when a policy group has it. So they are left out when a node list is
// imported, and the import says how many.

// unsupportedKind names what p needs that this version does not have, ""
// when it has everything. The kinds are the ones NextBox 3.0 added.
func unsupportedKind(p *Profile) string {
	typ, _ := p.Outbound["type"].(string)
	if typ == "" {
		typ = p.Type
	}
	switch typ {
	case "mieru":
		return "mieru"
	case "juicity":
		return "Juicity"
	case "trusttunnel":
		return "TrustTunnel"
	case "masque-client":
		return "WARP (MASQUE)"
	}
	if t, _ := p.Outbound["transport"].(map[string]any); t != nil {
		if tt, _ := t["type"].(string); tt == "xhttp" {
			return "XHTTP"
		}
	}
	if typ == "vless" {
		if e, _ := p.Outbound["encryption"].(string); e != "" && e != "none" {
			return "VLESS Encryption"
		}
	}
	return ""
}

// dropUnsupported takes the nodes this version cannot use out of a node
// list, with the chain proxies that go through one, and what pointed at
// them (members of policy groups, the selected node). It returns what was
// left out, as "name (kind)".
func dropUnsupported(d *data) []string {
	gone := map[int64]bool{}
	var names []string
	for _, p := range d.Profiles {
		if p.IsChain() {
			continue
		}
		if kind := unsupportedKind(p); kind != "" {
			gone[p.ID] = true
			names = append(names, p.Name+" ("+kind+")")
		}
	}
	if len(gone) == 0 {
		return nil
	}
	// a chain through a node that is gone is gone too (and a chain through that one)
	for again := true; again; {
		again = false
		for _, p := range d.Profiles {
			if !p.IsChain() || gone[p.ID] {
				continue
			}
			for _, id := range p.Chain {
				if gone[id] {
					gone[p.ID] = true
					names = append(names, p.Name)
					again = true
					break
				}
			}
		}
	}
	kept := d.Profiles[:0:0]
	for _, p := range d.Profiles {
		if !gone[p.ID] {
			kept = append(kept, p)
		}
	}
	d.Profiles = kept
	for i, pol := range d.Policies {
		c := *pol
		c.Members = nil
		for _, id := range pol.Members {
			if !gone[id] {
				c.Members = append(c.Members, id)
			}
		}
		if gone[c.Selected] {
			c.Selected = 0
		}
		if gone[c.Pinned] {
			c.Pinned = 0
		}
		d.Policies[i] = &c
	}
	if gone[d.SelectedID] {
		d.SelectedID = 0
	}
	return names
}
