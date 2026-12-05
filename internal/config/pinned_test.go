package config

import (
	"encoding/json"
	"strings"
	"testing"

	"nextbox/internal/store"
)

// A rule sent to one node: that node is loaded even from another group and
// the rule goes to it; a rule naming a node that is gone uses the selected
// node. The core accepts it.
func TestPinnedNode(t *testing.T) {
	bin := singBox(t)
	ps := sampleProfiles(t)
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.Rules = []store.Rule{
		{Kind: "suffix", Values: []string{"pinned.example"}, Target: store.NodeTarget(ps[2].ID)},
		{Kind: "suffix", Values: []string{"gone.example"}, Target: store.NodeTarget(9999)},
	}
	if got := UsedNodes(s); len(got) != 2 {
		t.Fatalf("used nodes %v", got)
	}
	cfg, err := Build(Input{Settings: s, Node: &ps[0], Pinned: []store.Profile{ps[2]}, ClashAPI: "127.0.0.1:9090", Secret: "x", SkipMissingRuleSets: true, RuleSetDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	_, tags, _ := Input{Node: &ps[0], Pinned: []store.Profile{ps[2]}}.Tags()
	via := map[string]string{} // step selector → its one target
	for _, o := range cfg["outbounds"].([]any) {
		m := o.(map[string]any)
		if list, ok := m["outbounds"].([]string); ok && len(list) == 1 {
			via[m["tag"].(string)] = list[0]
		}
	}
	var pinned, gone string
	for _, r := range cfg["route"].(map[string]any)["rules"].([]any) {
		b, _ := json.Marshal(r)
		m := r.(map[string]any)
		ob, _ := m["outbound"].(string)
		switch {
		case strings.Contains(string(b), "pinned.example"):
			pinned = via[ob]
		case strings.Contains(string(b), "gone.example"):
			gone = via[ob]
		}
	}
	if pinned != tags[ps[2].ID] || gone != TagProxy {
		t.Errorf("pinned rule → %q (want %q), gone → %q", pinned, tags[ps[2].ID], gone)
	}
	check(t, bin, cfg)
}
