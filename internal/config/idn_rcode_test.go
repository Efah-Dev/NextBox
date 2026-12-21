package config

import (
	"encoding/json"
	"strings"
	"testing"

	"nextbox/internal/store"
)

func idnNode() *store.Profile {
	return &store.Profile{ID: 1, Name: "n", Type: "http", Outbound: map[string]any{"type": "http", "server": "192.0.2.1", "server_port": 8080}}
}

// A name in another script is given to the core in its ASCII form, in rules
// and in DNS overrides alike; the settings keep it as written.
func TestASCIIDomain(t *testing.T) {
	if got := ASCIIDomain("www.例子.com"); got != "www.xn--fsqu00a.com" {
		t.Errorf("got %q", got)
	}
	if got := ASCIIDomain("plain.example"); got != "plain.example" {
		t.Errorf("got %q", got)
	}
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.Rules = append(s.Rules, store.Rule{Kind: "suffix", Values: []string{"例子.com"}, Target: store.TargetDirect})
	s.DNSOverrides = []store.DNSOverride{{Domains: []string{"例子.net"}, Server: "tls://dns.example"}}
	cfg, err := Build(Input{Settings: s, Node: idnNode(), RuleSetDir: t.TempDir(), SkipMissingRuleSets: true})
	if err != nil {
		t.Fatal(err)
	}
	js, _ := json.Marshal(cfg)
	for _, want := range []string{`"xn--fsqu00a.com"`, `"xn--fsqu00a.net"`} {
		if !strings.Contains(string(js), want) {
			t.Errorf("config lacks %s", want)
		}
	}
	if strings.Contains(string(js), "例子") {
		t.Error("a name went to the core in its own script")
	}
}

// An override whose address cannot be used is left out and told; the others
// and the connection stay. "rcode://…" blocks its domains.
func TestDNSOverrideSkippedAndRcode(t *testing.T) {
	s := store.DefaultSettings()
	s.DNSOverrides = []store.DNSOverride{
		{Domains: []string{"bad.example"}, Server: "wat://nothing"},
		{Domains: []string{"ads.example"}, Server: "rcode://success"},
		{Domains: []string{"odd.example"}, Server: "rcode://whatever"},
		{Domains: []string{"good.example"}, Server: "https://dns.example/dns-query"},
	}
	var skipped []string
	cfg, err := Build(Input{Settings: s, Node: idnNode(), RuleSetDir: t.TempDir(), SkipMissingRuleSets: true, SkippedDNS: &skipped})
	if err != nil {
		t.Fatalf("a bad override stopped the config: %v", err)
	}
	if len(skipped) != 2 || !strings.HasPrefix(skipped[0], "bad.example: ") || !strings.HasPrefix(skipped[1], "odd.example: ") {
		t.Errorf("skipped: %q", skipped)
	}
	// the core itself takes the configuration
	check(t, singBox(t), cfg)
	js, _ := json.Marshal(cfg)
	for _, want := range []string{`"action":"predefined"`, `"rcode":"NOERROR"`, `"good.example"`} {
		if !strings.Contains(string(js), want) {
			t.Errorf("config lacks %s", want)
		}
	}
	if strings.Contains(string(js), "bad.example") {
		t.Error("the bad override is in the config")
	}
	for addr, ok := range map[string]bool{"rcode://refused": true, "tls://1.1.1.1": true, "1.1.1.1": true, "rcode://nope": false, "wat://x": false, "https://": false} {
		if err := CheckDNSServer(addr); (err == nil) != ok {
			t.Errorf("CheckDNSServer(%q) = %v", addr, err)
		}
	}
}
