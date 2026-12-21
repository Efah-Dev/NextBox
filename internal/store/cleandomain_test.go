package store

import "testing"

func TestCleanDomain(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.quora.com/":               "www.quora.com",
		"HTTPS://SleazyFork.org/scripts?q=a#x": "sleazyfork.org",
		"*.greasyfork.org":                     "greasyfork.org",
		"+.example.com":                        "example.com",
		".example.com.":                        "example.com",
		"www.顶级机场.com:8443":                    "www.顶级机场.com",
		"user:pw@host.example:443/path":        "host.example",
		"example.com":                          "example.com",
		"https://":                             "",
		"  ":                                   "",
	} {
		if got := CleanDomain(in); got != want {
			t.Errorf("CleanDomain(%q) = %q, want %q", in, got, want)
		}
	}
	// the rule kinds that hold names use it; a keyword is left as typed
	if got := NormalizeValue("suffix", "https://A.example/x"); got != "a.example" {
		t.Errorf("suffix: %q", got)
	}
	if got := NormalizeValue("domain", "*.b.example"); got != "b.example" {
		t.Errorf("domain: %q", got)
	}
	if got := NormalizeValue("keyword", "Goo/gle"); got != "goo/gle" {
		t.Errorf("keyword: %q", got)
	}
}
