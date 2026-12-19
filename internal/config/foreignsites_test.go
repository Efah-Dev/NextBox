package config

import (
	"os"
	"path/filepath"
	"testing"

	"nextbox/internal/store"
)

// The list of foreign sites is loaded for resolving names before the steps
// that match addresses. A rule that names the same list must not make it a
// second rule-set of the same tag: the core does not start with one.
func TestForeignSitesDefinedOnce(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"geosite-cn", "geoip-cn", ForeignSites, "geosite-google"} {
		os.WriteFile(filepath.Join(dir, n+".srs"), []byte("x"), 0o644)
	}
	node := sampleProfiles(t)[0]
	for _, own := range []bool{false, true} {
		s := store.DefaultSettings()
		s.RouteMode = "rule"
		s.BlockAds = false
		if own {
			s.Rules = append([]store.Rule{{Kind: store.KindSet, Name: "proxy", Target: store.TargetProxy, Items: []store.RuleItem{
				{Kind: "geosite", Values: []string{"google", "geolocation-!cn"}},
			}}}, s.Rules...)
		}
		cfg, err := Build(Input{Settings: s, Node: &node, ClashAPI: "127.0.0.1:9090", Secret: "x", RuleSetDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		count := map[string]int{}
		for _, rs := range cfg["route"].(map[string]any)["rule_set"].([]any) {
			count[rs.(map[string]any)["tag"].(string)]++
		}
		if count[ForeignSites] != 1 {
			t.Errorf("rule names the list: %v, %s defined %d times, want once", own, ForeignSites, count[ForeignSites])
		}
		for tag, n := range count {
			if n != 1 {
				t.Errorf("rule-set %s defined %d times", tag, n)
			}
		}
		required := map[string]int{}
		for _, n := range RequiredRuleSets(s) {
			required[n]++
		}
		if required[ForeignSites] != 1 {
			t.Errorf("rule names the list: %v, %s required %d times, want once", own, ForeignSites, required[ForeignSites])
		}
	}
}
