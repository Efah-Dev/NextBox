package store

import (
	"strings"
	"testing"
)

// The old default direct DNS (plain DNS to 223.5.5.5) becomes AliDNS over
// HTTPS, once; a server the user chose stays.
func TestMigrateDNS(t *testing.T) {
	cases := map[string]string{
		"223.5.5.5":         DefaultDirectDNS,
		" 223.5.5.5 ":       DefaultDirectDNS,
		"udp://223.5.5.5":   DefaultDirectDNS,
		"":                  DefaultDirectDNS,
		"119.29.29.29":      "119.29.29.29",
		"local":             "local",
		"tls://223.5.5.5":   "tls://223.5.5.5",
		"https://doh.pub/x": "https://doh.pub/x",
	}
	for from, want := range cases {
		s := Settings{DirectDNS: from}
		s.Normalize()
		if s.DirectDNS != want || s.DNSScheme != DNSScheme {
			t.Errorf("%q: got %q (scheme %d), want %q", from, s.DirectDNS, s.DNSScheme, want)
		}
	}
	// once migrated, plain 223.5.5.5 chosen again sticks
	s := Settings{DirectDNS: LegacyDirectDNS, DNSScheme: DNSScheme}
	s.Normalize()
	if s.DirectDNS != LegacyDirectDNS {
		t.Errorf("a chosen 223.5.5.5 was changed to %q", s.DirectDNS)
	}
	if d := DefaultSettings(); d.DirectDNS != DefaultDirectDNS || d.DNSScheme != DNSScheme || !d.TunFakeIP {
		t.Errorf("defaults: %q %d fakeip %v", d.DirectDNS, d.DNSScheme, d.TunFakeIP)
	}
}

// Subscriptions update in the background and tests wait 8 seconds, also for
// settings made before; a timeout chosen by the user stays; the old default
// User-Agent (which named sing-box) moves to the new one.
func TestMigrateDefaults(t *testing.T) {
	s := Settings{TestTimeout: 5000, SubUserAgent: "NextBox/2.4.1 (sing-box; ClashMeta compatible)"}
	s.Normalize()
	if !s.SubAutoUpdate || s.TestTimeout != DefaultTestTimeout || s.DefaultsScheme != DefaultsScheme || s.SubUserAgent != DefaultSubUserAgent {
		t.Fatalf("migrated: %+v", s)
	}
	s = Settings{TestTimeout: 3000, SubUserAgent: "clash.meta"}
	s.Normalize()
	if s.TestTimeout != 3000 || s.SubUserAgent != "clash.meta" {
		t.Errorf("chosen values changed: %d %q", s.TestTimeout, s.SubUserAgent)
	}
	// once migrated, turning the updates off sticks
	s = Settings{DefaultsScheme: DefaultsScheme, TestTimeout: 5000}
	s.Normalize()
	if s.SubAutoUpdate || s.TestTimeout != 5000 {
		t.Errorf("migrated twice: %+v", s)
	}
	if d := DefaultSettings(); !d.SubAutoUpdate || d.TestTimeout != DefaultTestTimeout || strings.Contains(d.SubUserAgent, "sing-box") {
		t.Errorf("defaults: %v %d %q", d.SubAutoUpdate, d.TestTimeout, d.SubUserAgent)
	}
}

// The DNS a subscription names resolves its node names unless turned off or
// replaced by hand; its hosts are given for its nodes in any case.
func TestGroupDNSAuto(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g, err := st.AddGroup(Group{Name: "sub", URL: "https://sub.example"})
	if err != nil {
		t.Fatal(err)
	}
	g.SuggestedDNS = &GroupDNS{Remote: "https://dns.airport.example/dns-query"}
	g.NodeHosts = map[string][]string{"a.node.example": {"203.0.113.7"}}
	if err := st.UpdateGroup(g); err != nil {
		t.Fatal(err)
	}
	if d := st.GroupDNS()[g.ID]; d.Resolver != "https://dns.airport.example/dns-query" || d.Remote != "" || len(d.Hosts) != 1 {
		t.Fatalf("auto: %+v", d)
	}
	st.UseSubscriptionDNS(g.ID, false)
	if d := st.GroupDNS()[g.ID]; d.Resolver != "" || len(d.Hosts) != 1 {
		t.Fatalf("turned off: %+v", d)
	}
	st.UseSubscriptionDNS(g.ID, true)
	if d := st.GroupDNS()[g.ID]; d.Remote == "" {
		t.Fatalf("turned on: %+v", d)
	}
	st.SetGroupDNS(g.ID, nil)
	if d := st.GroupDNS()[g.ID]; d.Resolver != "" || d.Remote != "" {
		t.Fatalf("cleared by hand: %+v", d)
	}
}

// Ports and networks of rules, as typed or as Clash writes them.
func TestNormalizePortNetwork(t *testing.T) {
	cases := map[[2]string]string{
		{"port", "443"}: "443", {"port", " 1000-2000 "}: "1000-2000", {"port", "1000:2000"}: "1000-2000", {"port", "80-80"}: "80",
		{"port", "0"}: "", {"port", "2000-1000"}: "", {"port", "70000"}: "", {"port", "http"}: "",
		{"network", "UDP"}: "udp", {"network", "icmp"}: "", {"srcip", "10.0.0.1"}: "10.0.0.1/32",
	}
	for in, want := range cases {
		if got := NormalizeValue(in[0], in[1]); got != want {
			t.Errorf("%v: got %q, want %q", in, got, want)
		}
	}
}
