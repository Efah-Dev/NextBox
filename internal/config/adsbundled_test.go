package config

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"nextbox/internal/ruleset"
	"nextbox/internal/store"
)

// With the ad list that is inside the program (NB-26) the "block ads" step
// is in the config of a first start without a network, and the core takes
// the file and blocks a well-known ad domain with it. Up to 3.1.1 the list
// had to be downloaded first: without a network the step was left out.
func TestBundledAdListBlocks(t *testing.T) {
	dir := t.TempDir()
	if err := ruleset.Install(adsRuleSet, filepath.Join(dir, adsRuleSet+".srs")); err != nil {
		t.Fatalf("the ad list is not inside the program: %v", err)
	}
	node := sampleProfiles(t)[3]
	s := store.DefaultSettings()
	s.RouteMode = "global"
	s.BlockAds = true
	var unused []string
	cfg, err := Build(Input{Settings: s, Node: &node, ClashAPI: "127.0.0.1:9090", Secret: "x", RuleSetDir: dir, SkipMissingRuleSets: true, UnusedRuleSets: &unused})
	if err != nil || len(unused) != 0 {
		t.Fatalf("%v, left out: %v", err, unused)
	}
	blocks := false
	for _, r := range cfg["route"].(map[string]any)["rules"].([]any) {
		m := r.(map[string]any)
		if sets, _ := m["rule_set"].([]string); m["action"] == "reject" && len(sets) == 1 && sets[0] == adsRuleSet {
			blocks = true
		}
	}
	if !blocks {
		t.Fatalf("no step blocks by the ad list: %v", cfg["route"])
	}
	bin := singBox(t)
	check(t, bin, cfg)
	for host, want := range map[string]bool{"doubleclick.net": true, "example.com": false} {
		out, _ := exec.Command(bin, "rule-set", "match", "-f", "binary", filepath.Join(dir, adsRuleSet+".srs"), host).CombinedOutput()
		if got := strings.Contains(string(out), "match rules"); got != want {
			t.Errorf("%s: in the ad list %v, want %v (%s)", host, got, want, out)
		}
	}
}
