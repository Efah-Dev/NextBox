package config

// The DNS query path (设置 → DNS): the steps of the DNS rules in the order
// the core goes through them, each with the server that answers. Build
// records them as it makes the rules (Input.DNSTrace), so the path shown is
// the one the core gets.

// DNSStep is one step of the DNS query path.
type DNSStep struct {
	// Kind: "hosts" (fixed addresses), "override" (a domain override with
	// its own server), "entry" (a routing step: Source, Index, Scene),
	// "fakeip-exclude", "smart", "fakeip" (the rest gets fake addresses),
	// "final" (the rest) or "node" (the addresses of the nodes).
	Kind   string   `json:"kind"`
	Source string   `json:"source,omitempty"` // Kind "entry": "ads", "rule" or "scene"
	Index  int      `json:"index"`            // Kind "entry", Source "rule": its place in Settings.Rules
	Scene  string   `json:"scene,omitempty"`  // Kind "entry", Source "scene"
	Values []string `json:"values,omitempty"` // the domains of hosts, override and fakeip-exclude
	// Server answering: "direct", "remote", "fakeip", "block", "hosts",
	// "override" (its own server) or "smart" (the direct DNS first, kept
	// for an address in mainland China, else on to the next steps).
	Server string `json:"server"`
	Addr   string `json:"addr,omitempty"`  // the server's address
	Proxy  bool   `json:"proxy,omitempty"` // asked through the proxy
	Sub    bool   `json:"sub,omitempty"`   // the subscription's own DNS (remote, node addresses)
	// Final with FakeIP on: only the queries that are not for an address
	// (A/AAAA) get here.
	OtherTypes bool `json:"otherTypes,omitempty"`
}

// dnsTrace collects the steps while Build makes the DNS rules.
type dnsTrace struct {
	steps     []DNSStep
	direct    string // the direct DNS's address
	remote    string // the remote DNS's address
	remoteSub bool   // the remote DNS is the subscription's own
}

// server fills in the server of a step from the tag of a DNS server.
func (t *dnsTrace) server(st DNSStep, tag string) DNSStep {
	if t == nil {
		return st
	}
	switch tag {
	case TagDNSDirect:
		st.Server, st.Addr = "direct", t.direct
	case TagDNSRemote:
		st.Server, st.Addr, st.Proxy, st.Sub = "remote", t.remote, t.remote != "local", t.remoteSub
	case TagFakeIP:
		st.Server = "fakeip"
	}
	return st
}

func (t *dnsTrace) add(st DNSStep) {
	if t != nil {
		t.steps = append(t.steps, st)
	}
}

// entryStep is the step of a routing entry.
func entryStep(e Entry) DNSStep {
	return DNSStep{Kind: "entry", Source: e.Source, Index: e.Index, Scene: e.Scene}
}
