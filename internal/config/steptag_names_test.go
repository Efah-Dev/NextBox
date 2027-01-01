package config

import (
	"path/filepath"
	"strings"
	"testing"

	"nextbox/internal/ruleset"
	"nextbox/internal/store"
)

// A node or policy group named like the outbound of a routing step
// ("nb-step:rule:0") gets another tag: it was a second outbound with that
// tag, and the core refused to start (NB-32).
func TestNamesLikeStepTags(t *testing.T) {
	nodes := sampleProfiles(t)
	sets := t.TempDir()
	for _, name := range []string{ChinaSites, ChinaIPs, ForeignSites} {
		if err := ruleset.Install(name, filepath.Join(sets, name+".srs")); err != nil {
			t.Fatal(err)
		}
	}
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.Scenes = []store.Scene{{ID: "cn", Enabled: true}}
	s.BlockAds = false
	s.Rules = []store.Rule{{Kind: "suffix", Values: []string{"example.org"}, Target: store.TargetDirect}, {Kind: store.KindScene, Values: []string{"cn"}}}
	cases := map[string]func(in *Input){
		"node":   func(in *Input) { in.Node.Name = "nb-step:rule:0" },
		"others": func(in *Input) { in.Nodes[0].Name, in.Nodes[1].Name = "nb-step:scene:cn", " nb-step:rule:0 " },
		"policy": func(in *Input) {
			in.Policies = []PolicyInput{{Policy: store.Policy{ID: 500, Name: "nb-step:rule:0", Mode: store.PolicySelect}, Members: []store.Profile{nodes[1]}}}
		},
		"plain names": func(in *Input) {},
	}
	var cfgs []map[string]any
	for name, change := range cases {
		n := nodes[3]
		in := Input{Settings: s, Node: &n, Nodes: []store.Profile{nodes[4], nodes[5]}, ClashAPI: "127.0.0.1:9090", Secret: "x", RuleSetDir: sets}
		change(&in)
		cfg, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		cfgs = append(cfgs, cfg)
		seen := map[string]bool{}
		steps := 0
		for _, o := range cfg["outbounds"].([]any) {
			tag := o.(map[string]any)["tag"].(string)
			if seen[tag] {
				t.Errorf("%s: the tag %q is there twice", name, tag)
			}
			seen[tag] = true
			// only the steps' own outbounds read as steps (the connections
			// page names the rule a connection matched from them)
			if _, _, _, ok := ParseStepTag(tag); ok {
				steps++
			}
		}
		if steps != 2 || !seen[StepTag(Entry{Source: "rule", Index: 0})] || !seen[StepTag(Entry{Source: "scene", Scene: "cn"})] {
			t.Errorf("%s: %d outbounds read as steps, want the rule's and the scene's: %v", name, steps, seen)
		}
		// the tags the app switches nodes by are the ones in the config
		_, ntags, ptags := in.Tags()
		for _, tag := range ntags {
			if !seen[tag] || strings.TrimSpace(tag) != tag {
				t.Errorf("%s: node tag %q is not in the config", name, tag)
			}
		}
		for _, tag := range ptags {
			if !seen[tag] {
				t.Errorf("%s: policy tag %q is not in the config", name, tag)
			}
		}
	}
	// a name that needs nothing keeps its tag
	if tags := NodeTags([]store.Profile{{ID: 7, Name: "nb-step"}, {ID: 8, Name: "nb-step:rule:1"}}); tags[7] != "nb-step" || tags[8] != "nb-step:rule:1 #8" {
		t.Errorf("tags: %v", tags)
	}
	bin := singBox(t)
	for _, cfg := range cfgs {
		check(t, bin, cfg)
	}
}
