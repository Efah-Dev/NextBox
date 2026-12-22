package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nextbox/internal/ruleset"
	"nextbox/internal/store"
)

// A third-party ad-blocking list: downloaded like a rule-set by address (in
// every mode), the built-in one stands in until it is on disk.
func TestAdBlockSource(t *testing.T) {
	ps := sampleProfiles(t)
	s := store.DefaultSettings()
	s.RouteMode, s.BlockAds, s.AdBlockSource = "global", true, "anti-ad"
	u := adBlockURL(s)
	tag := URLRuleSetTag(u)
	if got := URLRuleSets(s); got[tag] != u {
		t.Fatalf("not downloaded in global mode: %v", got)
	}
	dir := t.TempDir()
	uses := func() string {
		cfg, err := Build(Input{Settings: s, Node: &ps[0], RuleSetDir: dir, SkipMissingRuleSets: true, ClashAPI: "127.0.0.1:9090", Secret: "x"})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(cfg["route"].(map[string]any)["rule_set"])
		return string(b)
	}
	if got := uses(); strings.Contains(got, tag) {
		t.Errorf("used the list before it was downloaded: %s", got)
	}
	// a file nobody looked at when it was downloaded (an earlier version
	// wrote whatever the address answered with) is not the list yet
	os.WriteFile(filepath.Join(dir, tag+".srs"), []byte("SRS"), 0o644)
	if got := uses(); strings.Contains(got, tag) {
		t.Errorf("used a file that was never looked at: %s", got)
	}
	if err := ruleset.MarkValid(dir, tag, ruleset.Info{Format: ruleset.Binary}); err != nil {
		t.Fatal(err)
	}
	if got := uses(); !strings.Contains(got, tag) {
		t.Errorf("downloaded list not used: %s", got)
	}
	s.AdBlockSource = "unknown"
	if adsSet(s) != adsRuleSet {
		t.Error("an unknown source is not the built-in list")
	}
}
