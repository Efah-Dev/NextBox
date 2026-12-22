package clash

import (
	"slices"
	"strings"
	"testing"
)

// What an address answers with is not always a rule provider: only lines
// that are rules count, and a text that is mostly something else is refused
// instead of becoming a rule-set of "domains" that match nothing.
func TestReadProviderRefusesOtherText(t *testing.T) {
	page := "<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<title>geosite/category-ads-all.list at main</title>\n" +
		"<script>window.x = {a: 1, b: 2}</script>\n</head>\n<body class=\"logged-out\">\n<div>ads.example.com</div>\n</body>\n</html>\n"
	prose := "This repository holds lists of domains\nSee the wiki for details\nLicense: MIT\nupdated daily\n"
	for name, body := range map[string]string{"a web page": page, "a text about something else": prose, "nothing": "\n\n# only a comment\n"} {
		if p, err := ReadProvider([]byte(body)); err == nil {
			t.Errorf("%s was read as a rule provider: %s", name, p.Source)
		}
	}
	// a list with a few lines that are no rules is still a list
	list := "example.com\n+.example.org\n*.example.net\n.example.io\n10.0.0.0/8\n2001:db8::/32\nwhat is this\nlocalhost\n"
	p, err := ReadProvider([]byte(list))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"rules":[{"domain":["example.com"]},{"domain_suffix":["example.org","example.net","example.io"]},{"ip_cidr":["10.0.0.0/8","2001:db8::/32"]}],"version":2}`
	if string(p.Source) != want || p.Skipped != 2 || len(p.SkippedKinds) != 0 {
		t.Errorf("list: %s, skipped %d %v", p.Source, p.Skipped, p.SkippedKinds)
	}
	// more lines that are nothing than lines that are rules: not a list
	if _, err := ReadProvider([]byte("example.com\nfirst line of text\nsecond line of text\n")); err == nil {
		t.Error("a text with one domain in it was read as a list")
	}
}

// The rule types a rule-set cannot match by are left out, counted and named.
func TestReadProviderSkipped(t *testing.T) {
	body := `payload:
  - DOMAIN-SUFFIX,example.com
  - DOMAIN,www.example.org
  - DOMAIN-KEYWORD,example
  - DOMAIN-SUFFIX,cn
  - IP-CIDR,1.2.3.0/24,no-resolve
  - IP-CIDR6,2001:db8::/32
  - GEOIP,CN
  - IP-ASN,13335,no-resolve
  - GEOIP,US
  - PROCESS-NAME,a.exe
  - AND,((DOMAIN,a.example),(NETWORK,UDP)),x
  - DOMAIN-SUFFIX,not a domain
  - IP-CIDR,not-a-range
`
	p, err := ReadProvider([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"rules":[{"domain":["www.example.org"]},{"domain_suffix":["example.com","cn"]},{"domain_keyword":["example"]},{"ip_cidr":["1.2.3.0/24","2001:db8::/32"]},{"process_name":["a.exe"]}],"version":2}`
	if string(p.Source) != want {
		t.Errorf("source: %s", p.Source)
	}
	if p.Skipped != 6 || !slices.Equal(p.SkippedKinds, []string{"GEOIP", "IP-ASN", "AND"}) {
		t.Errorf("skipped %d %v", p.Skipped, p.SkippedKinds)
	}
	// only rules of types that cannot be used: nothing to make a rule-set of
	if p, err := ReadProvider([]byte("GEOIP,CN\nIP-ASN,13335\n")); err == nil || p.Skipped != 2 {
		t.Errorf("only unusable rules: %v, skipped %d", err, p.Skipped)
	}
}

func TestHostName(t *testing.T) {
	for v, want := range map[string]bool{
		"example.com": true, "a-b.example.co.uk": true, "_dmarc.example.com": true, "例子.测试": true, "example.com.": true,
		"example": false, "hello world.com": false, "<div>example.com</div>": false, "https://example.com/x": false,
		"example..com": false, ".example.com": false, "a b": false, "": false, strings.Repeat("a", 64) + ".com": false,
	} {
		if got := hostName(v, false); got != want {
			t.Errorf("hostName(%q) = %v, want %v", v, got, want)
		}
	}
	if !hostName("cn", true) || hostName("c n", true) {
		t.Error("a name of one label counts where the line says it is a name")
	}
}
