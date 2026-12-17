package clash

import "testing"

// A subscription's Clash or sing-box file is text from outside: parsing it
// must never panic.
func FuzzParse(f *testing.F) {
	for _, s := range []string{
		"dns:\n  enable: true\n  nameserver: [223.5.5.5, 'https://doh.pub/dns-query']\n  nameserver-policy: {'+.example.com': 1.1.1.1}\n  fallback: [8.8.8.8]\nhosts: {example.com: 192.0.2.1}\n",
		"proxy-groups:\n  - {name: g, type: url-test, proxies: [a, b], url: 'http://x', interval: 300}\nrules:\n  - DOMAIN-SUFFIX,example.com,g\n  - MATCH,DIRECT\n",
		"rule-providers:\n  r: {type: http, behavior: domain, url: 'https://example.com/r.mrs', format: mrs}\nrules: [\"RULE-SET,r,DIRECT\"]\n",
		`{"dns":{"servers":[{"tag":"a","address":"tls://1.1.1.1"}]},"route":{"rules":[{"domain":["a"],"outbound":"x"}]}}`,
		"dns: 1\nhosts: []\nproxy-groups: {}\nrules: 3\n", "payload:\n  - '+.example.com'\n  - 192.0.2.0/24\n",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if ex, err := Parse(s); err == nil && ex != nil {
			NodeHosts(ex, []string{"example.com"})
		}
		ParseSingBox(s)
		ProviderToSource([]byte(s))
		MrsToSrs(s)
	})
}
