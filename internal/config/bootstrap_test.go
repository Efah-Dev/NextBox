package config

import (
	"testing"

	"nextbox/internal/store"
)

func dnsServerByTag(cfg map[string]any, tag string) map[string]any {
	for _, x := range cfg["dns"].(map[string]any)["servers"].([]any) {
		if s := x.(map[string]any); s["tag"] == tag {
			return s
		}
	}
	return nil
}

// A direct DNS written as a name made sing-box refuse to start (missing
// domain resolver); a DNS override with addresses for it was ignored.
func TestBootstrapDNSNames(t *testing.T) {
	bin := singBox(t)
	node := sampleProfiles(t)[0]
	s := store.DefaultSettings()
	s.DirectDNS = "https://dns.alidns.com/dns-query"
	s.RemoteDNS = "https://ns1.fdn.fr/dns-query"
	cfg, err := Build(Input{Settings: s, Node: &node, ClashAPI: "127.0.0.1:9090", Secret: "x", RuleSetDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if r := dnsServerByTag(cfg, TagDNSDirect)["domain_resolver"]; r != TagDNSBootstrap {
		t.Fatalf("direct DNS resolver = %v", r)
	}
	if b := dnsServerByTag(cfg, TagDNSBootstrap); b == nil || b["server"] != BootstrapDNS {
		t.Fatalf("bootstrap server = %v", b)
	}
	if r := dnsServerByTag(cfg, TagDNSRemote)["domain_resolver"]; r != TagDNSDirect {
		t.Fatalf("remote DNS resolver = %v", r)
	}
	check(t, bin, cfg)

	// fixed addresses in the DNS overrides win
	s.DNSOverrides = []store.DNSOverride{{Domains: []string{"dns.alidns.com"}, IPs: []string{"223.5.5.5"}}}
	cfg, err = Build(Input{Settings: s, Node: &node, ClashAPI: "127.0.0.1:9090", Secret: "x", RuleSetDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if r := dnsServerByTag(cfg, TagDNSDirect)["domain_resolver"]; r != TagDNSBootHosts {
		t.Fatalf("direct DNS resolver with override = %v", r)
	}
	if dnsServerByTag(cfg, TagDNSBootstrap) != nil {
		t.Fatal("bootstrap server added though nothing uses it")
	}
	check(t, bin, cfg)

	// the test core too
	tc, err := BuildTest(s, []store.Profile{node}, nil, nil, "127.0.0.1:9091", "x", 20000)
	if err != nil {
		t.Fatal(err)
	}
	if r := dnsServerByTag(tc, TagDNSDirect)["domain_resolver"]; r != TagDNSBootHosts {
		t.Fatalf("test core direct DNS resolver = %v", r)
	}
	check(t, bin, tc)
}
