package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"nextbox/internal/ruleset"
	"nextbox/internal/store"
)

const testCatalog = `{"geosite":["cn","geolocation-!cn","netflix","youtube","category-ads-all"],"geoip":["cn","jp"]}`

func ruleSettings() store.Settings {
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	for i := range s.Scenes {
		s.Scenes[i].Enabled = false
	}
	s.Rules = []store.Rule{
		{Kind: "geosite", Values: []string{"netflix", "netfilx"}, Target: store.TargetProxy},
		{Kind: store.KindSet, Name: "我的广告", Target: store.TargetBlock, Items: []store.RuleItem{
			{Kind: store.KindURL, Values: []string{"https://lists.example/dir/ads.list"}},
			{Kind: "geosite", Values: []string{"youtube"}},
		}},
		{Kind: store.KindSet, Name: "", Target: store.TargetDirect, Items: []store.RuleItem{
			{Kind: store.KindURL, Values: []string{"https://lists.example/dir/second.srs?x=1"}},
			{Kind: "geoip", Values: []string{"jp", "zz"}},
		}},
	}
	s.Normalize()
	return s
}

// Rule-sets that cannot be used are named by what the user calls them, with
// the reason: a name that does not exist, a file that did not come, or what
// the download said.
func TestNameRuleSets(t *testing.T) {
	if err := ruleset.LoadCatalog([]byte(testCatalog)); err != nil {
		t.Fatal(err)
	}
	defer ruleset.LoadCatalog([]byte(`{}`))
	s := ruleSettings()
	dir := t.TempDir()
	first, second := URLRuleSetTag("https://lists.example/dir/ads.list"), URLRuleSetTag("https://lists.example/dir/second.srs?x=1")
	// there: netflix; there but never looked at: the first list; everything else is not
	os.WriteFile(filepath.Join(dir, "geosite-netflix.srs"), []byte("SRS"), 0o644)
	os.WriteFile(filepath.Join(dir, first+".srs"), []byte("SRS"), 0o644)
	missing := MissingRuleSets(dir, RequiredRuleSets(s))
	got := map[string]MissingRuleSet{}
	for _, m := range NameRuleSets(s, missing, map[string]string{second: "这个地址返回的是网页"}) {
		got[m.Tag] = m
	}
	want := map[string]MissingRuleSet{
		"geosite-netfilx": {Name: "netfilx", Reason: "没有这个网站分类"},
		"geosite-youtube": {Name: "我的广告", Reason: "还没有下载到"},
		first:             {Name: "我的广告", Reason: "还没有下载到可用的规则文件"},
		second:            {Name: "second.srs", Reason: "这个地址返回的是网页"},
		"geoip-jp":        {Name: "jp", Reason: "还没有下载到"},
		"geoip-zz":        {Name: "zz", Reason: "没有这个 IP 归属地"},
		ForeignSites:      {Name: "geolocation-!cn", Reason: "还没有下载到"},
	}
	if len(got) != len(want) {
		t.Errorf("missing: %+v", got)
	}
	for tag, w := range want {
		if m := got[tag]; m.Name != w.Name || m.Reason != w.Reason {
			t.Errorf("%s: %+v, want %+v", tag, m, w)
		}
	}
	if _, there := got["geosite-netflix"]; there {
		t.Error("a rule-set that is there is listed as missing")
	}
	if list := NameRuleSets(s, nil, nil); list == nil || len(list) != 0 {
		t.Errorf("nothing missing: %v", list)
	}

	// the config says which it went without, and has none of them in it
	ps := sampleProfiles(t)
	var unused []string
	cfg, err := Build(Input{Settings: s, Node: &ps[0], RuleSetDir: dir, SkipMissingRuleSets: true, ClashAPI: "127.0.0.1:9090", Secret: "x", UnusedRuleSets: &unused})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(unused)
	slices.Sort(missing)
	if !slices.Equal(unused, missing) {
		t.Errorf("the config went without %v, missing are %v", unused, missing)
	}
	if text := marshal(t, cfg["route"]); strings.Contains(text, first) || strings.Contains(text, "netfilx") || !strings.Contains(text, "geosite-netflix") {
		t.Errorf("route: %s", text)
	}
	// looked at when downloaded: used
	ruleset.MarkValid(dir, first, ruleset.Info{Format: ruleset.Clash})
	unused = nil
	cfg, _ = Build(Input{Settings: s, Node: &ps[0], RuleSetDir: dir, SkipMissingRuleSets: true, ClashAPI: "127.0.0.1:9090", Secret: "x", UnusedRuleSets: &unused})
	if slices.Contains(unused, first) || !strings.Contains(marshal(t, cfg["route"]), first) {
		t.Errorf("a rule-set that was looked at is not used: %v", unused)
	}
	// a clean config says so
	for _, tag := range unused {
		os.WriteFile(filepath.Join(dir, tag+".srs"), []byte("SRS"), 0o644)
		ruleset.MarkValid(dir, tag, ruleset.Info{})
	}
	unused = []string{"left from before"}
	if _, err := Build(Input{Settings: s, Node: &ps[0], RuleSetDir: dir, SkipMissingRuleSets: true, ClashAPI: "127.0.0.1:9090", Secret: "x", UnusedRuleSets: &unused}); err != nil || len(unused) != 0 {
		t.Errorf("a clean config: %v %v", unused, err)
	}
}

// A site category or an IP region that does not exist is refused by name
// when it is new; what was saved before there was a catalogue still saves.
func TestCheckRuleNames(t *testing.T) {
	old := ruleSettings() // has netfilx and zz
	if err := CheckRuleNames(old, old); err != nil {
		t.Errorf("without a catalogue: %v", err)
	}
	if err := ruleset.LoadCatalog([]byte(testCatalog)); err != nil {
		t.Fatal(err)
	}
	defer ruleset.LoadCatalog([]byte(`{}`))
	if err := CheckRuleNames(old, old); err != nil {
		t.Errorf("names that were there before: %v", err)
	}
	next := old
	next.Rules = append(slices.Clone(old.Rules), store.Rule{Kind: "geosite", Values: []string{"youtube", "Netflix "}, Target: store.TargetProxy})
	if err := CheckRuleNames(old, next); err != nil {
		t.Errorf("names that exist: %v", err)
	}
	next.Rules = append(slices.Clone(old.Rules), store.Rule{Kind: "geosite", Values: []string{"youtube", "yuotube"}, Target: store.TargetProxy})
	if err := CheckRuleNames(old, next); err == nil || err.Error() != "没有「yuotube」这个网站分类" {
		t.Errorf("a new name that does not exist: %v", err)
	}
	next.Rules = append(slices.Clone(old.Rules), store.Rule{Kind: store.KindSet, Name: "x", Target: store.TargetProxy, Items: []store.RuleItem{{Kind: "geoip", Values: []string{"jp", "JPN"}}}})
	if err := CheckRuleNames(old, next); err == nil || err.Error() != "没有「jpn」这个 IP 归属地" {
		t.Errorf("a new region that does not exist: %v", err)
	}
	// other kinds are not names of the catalogue
	next.Rules = append(slices.Clone(old.Rules), store.Rule{Kind: "suffix", Values: []string{"yuotube"}, Target: store.TargetProxy})
	if err := CheckRuleNames(old, next); err != nil {
		t.Errorf("a domain: %v", err)
	}
	// the same wrong name in settings that never had it
	if err := CheckRuleNames(store.DefaultSettings(), old); err == nil {
		t.Error("a wrong name is new to settings that did not have it")
	}
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
