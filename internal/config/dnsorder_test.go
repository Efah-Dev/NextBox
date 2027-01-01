package config

import (
	"encoding/binary"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"nextbox/internal/ruleset"
	"nextbox/internal/store"
)

// dnsRuleLabels says what each DNS rule of a config does, in order:
// "reject a.test", "dns-direct b.test", "dns-fakeip b.test A"; a rule for
// the names that match two lists at once, "dns-direct b.test&x.test".
func dnsRuleLabels(cfg map[string]any) []string {
	var out []string
	for _, raw := range cfg["dns"].(map[string]any)["rules"].([]any) {
		r := raw.(map[string]any)
		what := fmt.Sprint(r["server"])
		if r["action"] != nil {
			what = fmt.Sprint(r["action"])
		}
		names := append(append([]string{}, strs(r["domain"])...), strs(r["domain_suffix"])...)
		if r["type"] == "logical" && r["mode"] == "and" {
			var parts []string
			for _, sub := range r["rules"].([]any) {
				m := sub.(map[string]any)
				parts = append(parts, strings.Join(append(append([]string{}, strs(m["domain"])...), strs(m["domain_suffix"])...), ","))
			}
			names = []string{strings.Join(parts, "&")}
		}
		label := strings.TrimSpace(what + " " + strings.Join(names, ","))
		if r["query_type"] != nil {
			label += " A"
		}
		out = append(out, label)
	}
	return out
}

func strs(v any) []string {
	s, _ := v.([]string)
	return s
}

// The DNS rules follow the steps in the user's order, as the route rules do
// (NB-02): a step that lets a name through, above one that blocks its parent
// domain, answers it. Up to 3.1.1 every blocking step came first.
func TestDNSRulesFollowStepOrder(t *testing.T) {
	node := sampleProfiles(t)[3]
	direct := func(name string) store.Rule {
		return store.Rule{Kind: "domain", Values: []string{name}, Target: store.TargetDirect}
	}
	proxy := func(name string) store.Rule {
		return store.Rule{Kind: "domain", Values: []string{name}, Target: store.TargetProxy}
	}
	block := func(name string) store.Rule {
		return store.Rule{Kind: "suffix", Values: []string{name}, Target: store.TargetBlock}
	}
	// a step without names (an IP range) has no DNS rule and changes nothing
	ip := store.Rule{Kind: "cidr", Values: []string{"192.0.2.0/24"}, Target: store.TargetDirect}
	cases := []struct {
		name         string
		rules        []store.Rule
		plain, faked []string // the rules without and with FakeIP
	}{
		{"allow above block", []store.Rule{direct("ok.example.test"), block("example.test")},
			[]string{"dns-direct ok.example.test", "reject example.test"},
			// (the names that get no fake address come after the blocking step:
			// one of them that it covers is refused like any other)
			[]string{"dns-direct ok.example.test", "reject example.test", "dns-direct x.test", "dns-fakeip A"}},
		{"block above allow", []store.Rule{block("example.test"), direct("ok.example.test")},
			[]string{"reject example.test", "dns-direct ok.example.test"},
			[]string{"reject example.test", "dns-direct x.test", "dns-direct ok.example.test", "dns-fakeip A"}},
		{"mixed", []store.Rule{block("a.test"), ip, proxy("ok.b.test"), block("b.test"), direct("c.test"), proxy("d.test")},
			[]string{"reject a.test", "dns-remote ok.b.test", "reject b.test", "dns-direct c.test", "dns-remote d.test"},
			// the other query types of a step that gets fake addresses do not go
			// on to the blocking step below it; the last such step needs no rule
			// and a step above that block that would answer with a fake address
			// sends those among its own names to the direct DNS itself
			[]string{"reject a.test", "dns-direct ok.b.test&x.test", "dns-fakeip ok.b.test A", "dns-remote ok.b.test", "reject b.test", "dns-direct x.test", "dns-direct c.test", "dns-fakeip d.test A", "dns-fakeip A"}},
		{"proxied steps, then a block", []store.Rule{proxy("a.test"), direct("b.test"), proxy("c.test"), block("d.test")},
			[]string{"dns-remote a.test", "dns-direct b.test", "dns-remote c.test", "reject d.test"},
			[]string{"dns-direct a.test&x.test", "dns-fakeip a.test A", "dns-remote a.test", "dns-direct b.test", "dns-direct c.test&x.test", "dns-fakeip c.test A", "dns-remote c.test", "reject d.test", "dns-direct x.test", "dns-fakeip A"}},
		{"only blocks", []store.Rule{block("a.test"), block("b.test")},
			[]string{"reject a.test", "reject b.test"},
			[]string{"reject a.test", "reject b.test", "dns-direct x.test", "dns-fakeip A"}},
	}
	var cfgs []map[string]any
	for _, c := range cases {
		for _, fake := range []bool{false, true} {
			s := store.DefaultSettings()
			s.RouteMode = "rule"
			s.Scenes = nil
			s.BlockAds = false
			s.TunEnabled, s.TunFakeIP = fake, fake
			s.FakeIPExclude = "x.test"
			s.Rules = c.rules
			var steps []DNSStep
			cfg, err := Build(Input{Settings: s, Node: &node, ClashAPI: "127.0.0.1:9090", Secret: "x", RuleSetDir: t.TempDir(), SkipMissingRuleSets: true, DNSTrace: &steps})
			if err != nil {
				t.Fatal(err)
			}
			want := c.plain
			if fake {
				want = c.faked
			}
			if got := dnsRuleLabels(cfg); !slices.Equal(got, want) {
				t.Errorf("%s, FakeIP %v:\ngot  %q\nwant %q", c.name, fake, got, want)
			}
			// the query path shows the same order: one step per step of the
			// user's (Index is its place in the rules), the excluded names where
			// their rule is: in front of the first step that answers and has no
			// blocking step below it
			var path, wantPath []string
			for _, st := range steps {
				switch st.Kind {
				case "entry":
					path = append(path, fmt.Sprintf("%d %s", st.Index, st.Server))
				case "fakeip-exclude":
					path = append(path, "exclude")
				}
			}
			excluded := !fake
			for i, r := range c.rules {
				if r.Kind == "cidr" {
					continue
				}
				server := map[string]string{store.TargetBlock: "block", store.TargetDirect: "direct", store.TargetProxy: "remote"}[r.Target]
				if fake && server == "remote" {
					server = "fakeip"
				}
				blockBelow := slices.ContainsFunc(c.rules[i+1:], func(r store.Rule) bool { return r.Target == store.TargetBlock })
				if server != "block" && !excluded && !blockBelow {
					excluded = true
					wantPath = append(wantPath, "exclude")
				}
				wantPath = append(wantPath, fmt.Sprintf("%d %s", i, server))
			}
			if !excluded {
				wantPath = append(wantPath, "exclude")
			}
			if !slices.Equal(path, wantPath) {
				t.Errorf("%s, FakeIP %v: the query path is %q, want %q", c.name, fake, path, wantPath)
			}
			cfgs = append(cfgs, cfg)
		}
	}
	bin := singBox(t) // (skips without a core: the rules were compared first)
	for _, cfg := range cfgs {
		check(t, bin, cfg)
	}
}

// askA sends an A query for name to the DNS server at addr; it returns the
// answer's code (-1 for none) and the address in it.
func askA(addr, name string) (int, string) {
	c, err := net.Dial("udp", addr)
	if err != nil {
		return -1, ""
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	q := []byte{0x12, 0x34, 0x01, 0x00, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, label := range strings.Split(name, ".") {
		q = append(q, byte(len(label)))
		q = append(q, label...)
	}
	c.Write(append(q, 0, 0, 1, 0, 1))
	buf := make([]byte, 1500)
	n, err := c.Read(buf)
	if err != nil || n < 12 {
		return -1, ""
	}
	if binary.BigEndian.Uint16(buf[6:8]) == 0 {
		return int(buf[3] & 0x0f), ""
	}
	return int(buf[3] & 0x0f), net.IP(buf[n-4 : n]).String()
}

// The same with the real core answering DNS queries, as it does for the apps
// in TUN mode: the name let through above the blocking step gets its address
// from the direct DNS, the rest of the blocked domain is refused.
func TestDNSStepOrderEndToEnd(t *testing.T) {
	bin := singBox(t)
	node := sampleProfiles(t)[3]
	allow := store.Rule{Kind: "domain", Values: []string{"ok.example.test"}, Target: store.TargetDirect}
	block := store.Rule{Kind: "suffix", Values: []string{"example.test"}, Target: store.TargetBlock}
	const refused = 5
	for _, c := range []struct {
		name    string
		rules   []store.Rule
		code    int
		address string
	}{
		{"allow above block", []store.Rule{allow, block}, 0, "192.0.2.22"},
		{"block above allow", []store.Rule{block, allow}, refused, ""},
	} {
		direct := newFakeDNSWith(t, map[string]string{"ok.example.test": "192.0.2.22", "other.example.test": "192.0.2.23"})
		s := store.DefaultSettings()
		s.RouteMode = "rule"
		s.Scenes = nil
		s.BlockAds = false
		s.DirectDNS = "udp://" + direct.addr()
		s.MixedPort = freePort(t)
		s.Rules = c.rules
		cfg, err := Build(Input{Settings: s, Node: &node, RuleSetDir: t.TempDir(), SkipMissingRuleSets: true})
		if err != nil {
			t.Fatal(err)
		}
		delete(cfg, "experimental")
		// a way in for DNS queries, in place of the TUN
		pc, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		dnsPort := pc.LocalAddr().(*net.UDPAddr).Port
		pc.Close()
		cfg["inbounds"] = append(cfg["inbounds"].([]any), map[string]any{"type": "direct", "tag": "dns-in", "listen": "127.0.0.1", "listen_port": dnsPort, "network": "udp"})
		route := cfg["route"].(map[string]any)
		route["rules"] = append([]any{map[string]any{"inbound": "dns-in", "action": "hijack-dns"}}, route["rules"].([]any)...)
		stop := runCore(t, bin, cfg, s.MixedPort)
		at := fmt.Sprintf("127.0.0.1:%d", dnsPort)
		code, address := -1, ""
		for i := 0; i < 20 && code == -1; i++ { // (the UDP inbound may come up after the TCP one)
			if code, address = askA(at, "ok.example.test"); code == -1 {
				time.Sleep(200 * time.Millisecond)
			}
		}
		other, _ := askA(at, "other.example.test")
		stop()
		if code != c.code || address != c.address {
			t.Errorf("%s: ok.example.test got code %d, address %q; want %d, %q", c.name, code, address, c.code, c.address)
		}
		if c.code == 0 && direct.count("ok.example.test") == 0 {
			t.Errorf("%s: the direct DNS was not asked", c.name)
		}
		if other != refused || direct.count("other.example.test") != 0 {
			t.Errorf("%s: other.example.test got code %d (the direct DNS asked %d times), want it refused", c.name, other, direct.count("other.example.test"))
		}
	}
}

// With FakeIP, the names that get no fake address (Settings.FakeIPExclude)
// follow the steps like every other name, with the real core: one that a
// blocking step covers is refused, also when that step stands below the
// first step that answers (it got its address from the direct DNS there
// while the exclusion came in front of that step); one under a step above
// the block gets its real address; so does one no step covers.
func TestFakeIPExcludedNamesEndToEnd(t *testing.T) {
	bin := singBox(t)
	node := sampleProfiles(t)[3]
	sets := t.TempDir()
	if err := ruleset.Install(ChinaSites, filepath.Join(sets, ChinaSites+".srs")); err != nil {
		t.Fatal(err)
	}
	direct := newFakeDNSWith(t, map[string]string{
		"ok.b.test": "192.0.2.51", "keep.ok.b.test": "192.0.2.52", "time.b.test": "192.0.2.53", "free.test": "192.0.2.54"})
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.Scenes = nil
	s.BlockAds = false
	s.TunEnabled, s.TunFakeIP = true, true
	s.FakeIPExclude = "keep.ok.b.test\ntime.b.test\nfree.test"
	s.DirectDNS = "udp://" + direct.addr()
	s.MixedPort = freePort(t)
	s.Rules = []store.Rule{
		// (by names and by a site category: two rules in one for the core)
		{Kind: store.KindSet, Name: "ok", Target: store.TargetProxy, Items: []store.RuleItem{
			{Kind: "suffix", Values: []string{"ok.b.test"}}, {Kind: "geosite", Values: []string{"cn"}}}},
		{Kind: "suffix", Values: []string{"b.test"}, Target: store.TargetBlock},
	}
	var steps []DNSStep
	cfg, err := Build(Input{Settings: s, Node: &node, RuleSetDir: sets, DNSTrace: &steps})
	if err != nil {
		t.Fatal(err)
	}
	// the query path: the step, the block, then the names without a fake address
	var path []string
	for _, st := range steps {
		path = append(path, st.Kind+":"+st.Server)
	}
	if want := []string{"entry:fakeip", "entry:block", "fakeip-exclude:direct", "fakeip:fakeip", "final:remote", "node:direct"}; !slices.Equal(path, want) {
		t.Errorf("query path %q, want %q", path, want)
	}
	check(t, bin, cfg)
	delete(cfg, "experimental")
	// a way in for DNS queries in place of the TUN, which needs rights
	var ins []any
	for _, in := range cfg["inbounds"].([]any) {
		if in.(map[string]any)["type"] != "tun" {
			ins = append(ins, in)
		}
	}
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dnsPort := pc.LocalAddr().(*net.UDPAddr).Port
	pc.Close()
	cfg["inbounds"] = append(ins, map[string]any{"type": "direct", "tag": "dns-in", "listen": "127.0.0.1", "listen_port": dnsPort, "network": "udp"})
	route := cfg["route"].(map[string]any)
	route["rules"] = append([]any{map[string]any{"inbound": "dns-in", "action": "hijack-dns"}}, route["rules"].([]any)...)
	stop := runCore(t, bin, cfg, s.MixedPort)
	defer stop()
	at := fmt.Sprintf("127.0.0.1:%d", dnsPort)
	code, address := -1, ""
	for i := 0; i < 20 && code == -1; i++ { // (the UDP inbound may come up after the TCP one)
		if code, address = askA(at, "ok.b.test"); code == -1 {
			time.Sleep(200 * time.Millisecond)
		}
	}
	const refused = 5
	if code != 0 || !strings.HasPrefix(address, "198.18.") && !strings.HasPrefix(address, "198.19.") {
		t.Errorf("ok.b.test (the step above the block): code %d, address %q; want a fake address", code, address)
	}
	for _, c := range []struct {
		name, why string
		code      int
		address   string
	}{
		{"keep.ok.b.test", "excluded, under the step above the block", 0, "192.0.2.52"},
		{"time.b.test", "excluded, under the block alone", refused, ""},
		{"free.test", "excluded, under no step", 0, "192.0.2.54"},
		{"other.b.test", "under the block", refused, ""},
	} {
		code, address := askA(at, c.name)
		if code != c.code || address != c.address {
			t.Errorf("%s (%s): code %d, address %q; want %d, %q", c.name, c.why, code, address, c.code, c.address)
		}
		if asked := direct.count(c.name) > 0; asked != (c.code == 0) {
			t.Errorf("%s (%s): the direct DNS asked %d times", c.name, c.why, direct.count(c.name))
		}
	}
}
