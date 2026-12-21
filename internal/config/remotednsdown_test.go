package config

import "testing"

// The lines are NextBox-core's (dns/nextbox_failfast.go); the tests with the
// built core check them against what it really writes.
func TestRemoteDNSLines(t *testing.T) {
	type want struct{ down, backup bool }
	for line, w := range map[string]want{
		// the backup is asked: nothing the user has to do
		"+0800 2026-12-21 22:10:01 WARN dns: DNS server dns-remote did not answer (context deadline exceeded): its backup dns-remote-backup is asked for 30s": {backup: true},
		"WARN dns: DNS server dns-remote-global did not answer (EOF): its backup dns-remote-backup is asked for 1m0s":                                         {backup: true},
		// nothing answers
		"WARN dns: DNS server dns-remote did not answer, nor did its backup dns-remote-backup (context deadline exceeded)":                                                    {down: true},
		"WARN dns: DNS server dns-remote-backup did not answer (context deadline exceeded): for 30s the names it would have resolved before routing are left to the outbound": {down: true},
		"WARN dns: DNS server dns-remote did not answer (context deadline exceeded): for 30s the names it would have resolved before routing are left to the outbound":        {down: true},
		// other servers and other lines
		"WARN dns: DNS server dns-direct did not answer (context deadline exceeded): for 30s …": {},
		"ERROR dns: lookup failed for www.example.com: context deadline exceeded":               {},
		"INFO outbound/direct[direct]: outbound connection to dns-remote did not answer":        {},
		"": {},
	} {
		if got := RemoteDNSDown(line); got != w.down {
			t.Errorf("RemoteDNSDown(%q) = %v", line, got)
		}
		if got := RemoteDNSBackupUsed(line); got != w.backup {
			t.Errorf("RemoteDNSBackupUsed(%q) = %v", line, got)
		}
	}
}
