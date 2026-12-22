package ruleset

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// What an address answers with is looked at: three things are rule-sets.
func TestRead(t *testing.T) {
	source := `{"version": 2, "rules": [
  {"domain": ["a.example"], "domain_suffix": ["b.example", "c.example"], "domain_keyword": "d", "domain_regex": ["^e"]},
  {"ip_cidr": ["10.0.0.0/8", "192.168.0.0/16"], "port": [80, 443], "invert": true},
  {"type": "logical", "mode": "and", "rules": [{"domain_suffix": ["f.example"]}, {"process_name": ["x.exe"], "network": "udp"}]}]}`
	for _, c := range []struct {
		name, body, contentType string
		format                  string
		domains, ips, other     int
		skipped                 int
		kinds                   []string
		refused                 string // part of the error when it is no rule-set
	}{
		{name: "a binary rule-set", body: "SRS\x03binary", format: Binary, domains: -1, ips: -1, other: -1},
		{name: "a binary rule-set a server calls a page", body: "SRS\x03binary", contentType: "text/html", format: Binary, domains: -1, ips: -1, other: -1},
		{name: "a source rule-set", body: source, contentType: "application/json", format: Source, domains: 6, ips: 2, other: 4},
		{name: "a source rule-set after a mark and spaces", body: "\xef\xbb\xbf \n" + source, format: Source, domains: 6, ips: 2, other: 4},
		{name: "a source rule-set with comments", body: "{\n// by hand\n\"version\": 2, \"rules\": []}", format: Source, domains: -1, ips: -1, other: -1},
		{name: "a Clash list", body: "+.a.example\nb.example\n10.0.0.0/8\n", contentType: "text/plain; charset=utf-8", format: Clash, domains: 2, ips: 1},
		{name: "a Clash payload", body: "payload:\n  - DOMAIN-SUFFIX,a.example\n  - GEOIP,CN\n  - IP-ASN,1\n  - PROCESS-NAME,x.exe\n", format: Clash, domains: 1, other: 1, skipped: 2, kinds: []string{"GEOIP", "IP-ASN"}},
		{name: "the page that shows a file", body: "\n\n<!DOCTYPE html>\n<html><body>a.example</body></html>", refused: "网页"},
		{name: "a list a server calls a page", body: "a.example\nb.example\n", contentType: "text/html; charset=utf-8", refused: "网页"},
		{name: "nothing", body: " \n\t", refused: "空的"},
		{name: "JSON that is something else", body: `{"message": "Not Found", "status": "404"}`, refused: "不是规则集"},
		{name: "a text about something else", body: "Hello there\nthis is not a list\n", refused: "不是规则集"},
		{name: "Clash's binary format", body: "MRS\x01", refused: "mrs"},
	} {
		info, src, err := Read([]byte(c.body), c.contentType)
		if c.refused != "" {
			if err == nil || !strings.Contains(err.Error(), c.refused) {
				t.Errorf("%s: want it refused (%s), got %+v %v", c.name, c.refused, info, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if info.Format != c.format || info.Domains != c.domains || info.IPs != c.ips || info.Other != c.other || info.Skipped != c.skipped || !slices.Equal(info.SkippedKinds, c.kinds) && len(c.kinds)+len(info.SkippedKinds) > 0 {
			t.Errorf("%s: %+v", c.name, info)
		}
		if info.SkippedKinds == nil {
			t.Errorf("%s: skippedKinds must be a list, also when empty", c.name)
		}
		if (src == nil) != (c.format == Binary) {
			t.Errorf("%s: source %q", c.name, src)
		}
	}
}

// A file counts only with the mark that says it was looked at.
func TestValid(t *testing.T) {
	dir := t.TempDir()
	if Valid(dir, "url-1") {
		t.Fatal("a file that is not there is valid")
	}
	writeFile(t, dir, "url-1.srs", "SRS")
	if Valid(dir, "url-1") {
		t.Fatal("a file without its mark is valid")
	}
	if err := MarkValid(dir, "url-1", Info{URL: "https://a.example/x", Format: Clash, Domains: 3}); err != nil {
		t.Fatal(err)
	}
	if !Valid(dir, "url-1") {
		t.Fatal("a marked file is not valid")
	}
	if info, ok := Marked(dir, "url-1"); !ok || info.Format != Clash || info.Domains != 3 || info.URL != "https://a.example/x" {
		t.Errorf("what the mark says: %+v %v", info, ok)
	}
	// a mark without its file, and an empty file
	MarkValid(dir, "url-2", Info{})
	writeFile(t, dir, "url-3.srs", "")
	MarkValid(dir, "url-3", Info{})
	if Valid(dir, "url-2") || Valid(dir, "url-3") {
		t.Error("a mark alone, or an empty file, is valid")
	}
}

func TestCatalog(t *testing.T) {
	defer LoadCatalog([]byte(`{}`))
	if !Known("geosite-anything") || !Known("geoip-zz") {
		t.Error("without a catalogue every name exists")
	}
	c := `{"version":"2026-01-01","geosite":["cn","netflix","category-games@cn"],"geoip":["cn","jp"],"bundled":["geosite-cn","geoip-cn"],"common":["netflix"],"hints":{"netflix":"Netflix"}}`
	if err := LoadCatalog([]byte(c)); err != nil {
		t.Fatal(err)
	}
	for tag, want := range map[string]bool{
		"geosite-netflix": true, "geosite-netfilx": false, "geosite-category-games@cn": true, "geosite-jp": false,
		"geoip-jp": true, "geoip-netflix": false, "url-1a2b3c": true, "something-else": true,
	} {
		if Known(tag) != want {
			t.Errorf("Known(%s) = %v, want %v", tag, !want, want)
		}
	}
	if string(CatalogJSON()) != c {
		t.Error("the catalogue is not given back as it was loaded")
	}
	var cat Catalog
	cat.Geosite, cat.GeoIP = []string{"cn", "netflix"}, []string{"cn"}
	cat.Bundled, cat.Common, cat.Hints = []string{"geosite-cn", "geoip-cn"}, []string{"netflix"}, map[string]string{"cn": "x"}
	if err := CheckCatalog(cat); err != nil {
		t.Errorf("a catalogue that fits: %v", err)
	}
	cat.Bundled, cat.Common, cat.Hints = []string{"geosite-cn", "geoip-jp"}, []string{"netfilx"}, map[string]string{"gone": "x"}
	if err := CheckCatalog(cat); err == nil || !strings.Contains(err.Error(), "bundled geoip-jp") || !strings.Contains(err.Error(), "common netfilx") || !strings.Contains(err.Error(), "hint gone") {
		t.Errorf("a catalogue that does not fit: %v", err)
	}
}

func TestUncountable(t *testing.T) {
	if !Uncountable(errors.New("unable to decompile binary AdGuard rules to rule-set.")) {
		t.Error("a rule-set made from an AdGuard list is good, only not readable back")
	}
	if Uncountable(errors.New("zlib: invalid header")) || Uncountable(nil) {
		t.Error("a broken file is not a good rule-set")
	}
}
