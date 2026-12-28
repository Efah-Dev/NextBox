package config

import (
	"testing"

	"nextbox/internal/store"
)

// With the switch on and FakeIP in use, only the overrides a subscription
// brought whose server is asked directly are left out.
func TestSubOverridesUnderFakeIP(t *testing.T) {
	list := []store.DNSOverride{
		{Domains: []string{"sub-direct.example"}, Server: "https://dns.example/dns-query", From: 5},
		{Domains: []string{"sub-proxy.example"}, Server: "https://dns.example/dns-query", From: 5, ViaProxy: true},
		{Domains: []string{"sub-private.example"}, Server: "10.8.0.53", From: 5},
		{Domains: []string{"sub-hosts.example"}, IPs: []string{"203.0.113.1"}, From: 5},
		{Domains: []string{"sub-block.example"}, Server: "rcode://refused", From: 5},
		{Domains: []string{"mine.example"}, Server: "https://dns.example/dns-query"},
	}
	names := func(in []store.DNSOverride) string {
		out := ""
		for _, o := range in {
			out += o.Domains[0] + " "
		}
		return out
	}
	s := store.DefaultSettings()
	s.DNSOverrides = list
	if got := names(subOverridesForFake(s, true)); got != names(list) {
		t.Errorf("switch off: %s", got)
	}
	s.FakeOverSubDNS = true
	if got := names(subOverridesForFake(s, false)); got != names(list) {
		t.Errorf("no FakeIP: %s", got)
	}
	want := "sub-proxy.example sub-private.example sub-hosts.example sub-block.example mine.example "
	if got := names(subOverridesForFake(s, true)); got != want {
		t.Errorf("switch on with FakeIP: %s", got)
	}
}
