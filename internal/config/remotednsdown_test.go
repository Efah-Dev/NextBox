package config

import "testing"

func TestRemoteDNSDown(t *testing.T) {
	for line, want := range map[string]bool{
		"+0800 2026-12-21 22:10:01 WARN dns: DNS server dns-remote did not answer (context deadline exceeded): for 30s the names it would have resolved before routing are left to the outbound": true,
		"WARN dns: DNS server dns-remote-global did not answer (EOF): for 1m0s the names …":                                                                                                      true,
		"WARN dns: DNS server dns-direct did not answer (context deadline exceeded): for 30s …":                                                                                                  false,
		"ERROR dns: lookup failed for www.example.com: context deadline exceeded":                                                                                                                false,
		"INFO outbound/direct[direct]: outbound connection to dns-remote did not answer":                                                                                                         false,
		"": false,
	} {
		if got := RemoteDNSDown(line); got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
}
