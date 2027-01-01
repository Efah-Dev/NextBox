package ruleset

import (
	"os"
	"path/filepath"
	"testing"
)

// The built-in ad list is inside the program (NB-26): on a first start
// without a network the "block ads" step has its list. The copy is a binary
// rule-set as the upstream publishes it, and only stands in until the list
// can be downloaded.
func TestAdListBundled(t *testing.T) {
	const ads = "geosite-category-ads-all"
	if !Has(ads) || !StandIn(ads) {
		t.Fatalf("bundled %v, stands in %v", Has(ads), StandIn(ads))
	}
	for _, name := range []string{"geosite-cn", "geoip-cn", "geosite-geolocation-!cn"} {
		if !Has(name) || StandIn(name) {
			t.Errorf("%s: bundled %v, stands in %v", name, Has(name), StandIn(name))
		}
	}
	dest := filepath.Join(t.TempDir(), ads+".srs")
	if IsBundledCopy(ads, dest) {
		t.Error("a file that is not there is the bundled copy")
	}
	if err := Install(ads, dest); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(dest)
	if !IsBinary(b) || len(b) < 1000 || !IsBundledCopy(ads, dest) {
		t.Errorf("the installed copy: %d bytes, binary %v, the bundled copy %v", len(b), IsBinary(b), IsBundledCopy(ads, dest))
	}
	os.WriteFile(dest, append(b, 0), 0o644)
	if IsBundledCopy(ads, dest) || IsBundledCopy("geosite-none", dest) || IsBinary([]byte("<html>")) {
		t.Error("another file is taken for the bundled copy, or a page for a rule-set")
	}
}
