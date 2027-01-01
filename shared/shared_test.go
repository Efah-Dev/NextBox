package shared_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"nextbox/internal/config"
	"nextbox/internal/ruleset"
	"nextbox/shared"
)

// The catalogue of site categories and IP regions fits together: what is
// bundled, what is offered first and what has a hint are names of its lists,
// and so is everything the scenes use.
func TestRuleSetCatalog(t *testing.T) {
	var c ruleset.Catalog
	if err := json.Unmarshal(shared.RuleSets, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Geosite) < 1500 || len(c.GeoIP) < 200 || c.Version == "" {
		t.Fatalf("%d site categories, %d IP regions, version %q", len(c.Geosite), len(c.GeoIP), c.Version)
	}
	for name, list := range map[string][]string{"geosite": c.Geosite, "geoip": c.GeoIP} {
		if !slices.IsSorted(list) || len(slices.Compact(slices.Clone(list))) != len(list) {
			t.Errorf("%s is not sorted, or has a name twice", name)
		}
	}
	if err := ruleset.CheckCatalog(c); err != nil {
		t.Error(err)
	}
	// the four inside the program
	if !slices.Equal(c.Bundled, []string{"geosite-cn", "geosite-geolocation-!cn", "geoip-cn", "geosite-category-ads-all"}) {
		t.Errorf("bundled: %v", c.Bundled)
	}
	for _, tag := range c.Bundled {
		if !ruleset.Has(tag) {
			t.Errorf("%s is said to be bundled and is not", tag)
		}
	}
	if len(c.Common) < 30 || len(slices.Compact(slices.Sorted(slices.Values(c.Common)))) != len(c.Common) {
		t.Errorf("common: %d names, or one twice", len(c.Common))
	}

	// what NextBox itself asks for by name exists
	if err := ruleset.LoadCatalog(shared.RuleSets); err != nil {
		t.Fatal(err)
	}
	defer ruleset.LoadCatalog([]byte(`{}`))
	tags := []string{config.ForeignSites, config.ChinaSites, config.ChinaIPs, "geosite-category-ads-all"}
	for _, d := range config.SceneDefs {
		tags = append(tags, d.Sets...)
		for _, sv := range d.Services {
			for _, site := range sv.Sites {
				tags = append(tags, "geosite-"+site)
			}
		}
	}
	for _, tag := range tags {
		if !ruleset.Known(tag) {
			t.Errorf("%s is used by NextBox and is not in the catalogue", tag)
		}
	}
	if ruleset.Known("geosite-netfilx") || ruleset.Known("geoip-zz") {
		t.Error("a name that does not exist is in the catalogue")
	}

	// a hint written in Chinese has its English in the dictionary
	var en map[string]string
	if err := json.Unmarshal(shared.I18nEN, &en); err != nil {
		t.Fatal(err)
	}
	han := regexp.MustCompile(`\p{Han}`)
	for name, hint := range c.Hints {
		if strings.TrimSpace(hint) == "" {
			t.Errorf("empty hint for %s", name)
		}
		if han.MatchString(hint) && en[hint] == "" {
			t.Errorf("the hint of %s, %q, has no English in i18n/en.json", name, hint)
		}
	}
}
