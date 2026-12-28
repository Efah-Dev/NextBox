package store

import (
	"encoding/json"
	"testing"
)

func ruleOf(v string, from int64) Rule {
	return Rule{Kind: "suffix", Values: []string{v}, Target: TargetDirect, From: from}
}

// own is the place of the n-th rule that is not a step.
func own(rules []Rule, n int) *Rule {
	for i := range rules {
		if !rules[i].IsStep() {
			if n == 0 {
				return &rules[i]
			}
			n--
		}
	}
	return &Rule{}
}

func ownValues(rules []Rule) string {
	out := ""
	for _, r := range rules {
		if !r.IsStep() {
			out += r.Values[0] + " "
		}
	}
	return out
}

// The table in use stays in Rules, Scenes and FinalTarget; the others wait in
// the list, and switching swaps them.
func TestSchemeSwitch(t *testing.T) {
	s := DefaultSettings()
	s.Rules = []Rule{ruleOf("a.example", 0)}
	s.FinalTarget = TargetDirect
	s.fillDefaults()
	if len(s.Schemes) != 0 || !s.HasScheme(0) || s.HasScheme(1) {
		t.Fatalf("settings without schemes: %+v", s.Schemes)
	}
	if l := s.SchemeList(nil); len(l) != 1 || l[0].Name != DefaultSchemeName() || !l[0].Active || l[0].Rules != 1 {
		t.Fatalf("list %+v", l)
	}
	id := s.AddScheme("公司", -1)
	if id != 1 || s.SchemeID != 0 || ownValues(s.Rules) != "a.example " {
		t.Fatalf("adding a scheme changed the one in use: %d %+v", id, s)
	}
	if !s.UseScheme(id) || s.SchemeID != id || ownValues(s.Rules) != "" || s.FinalTarget != "" {
		t.Fatalf("after switching: %+v", s.Rules)
	}
	// the new table has every step in its place
	if n := len(s.Rules); n != len(DefaultScenes())+1 {
		t.Errorf("steps of an empty table: %+v", s.Rules)
	}
	s.Rules = append([]Rule{ruleOf("b.example", 0)}, s.Rules...)
	s.fillDefaults()
	if !s.UseScheme(0) || ownValues(s.Rules) != "a.example " || s.FinalTarget != TargetDirect {
		t.Fatalf("back on the first: %+v", s.Rules)
	}
	l := s.SchemeList(nil)
	if len(l) != 2 || l[1].Name != "公司" || l[1].Rules != 1 || l[1].Active {
		t.Errorf("list %+v", l)
	}
	// through a settings file
	b, _ := json.Marshal(s)
	var back Settings
	json.Unmarshal(b, &back)
	back.fillDefaults()
	if ownValues(back.Rules) != "a.example " || !back.UseScheme(id) || ownValues(back.Rules) != "b.example " {
		t.Errorf("after saving and reading: %+v", back.Rules)
	}
	// a copy is the user's own and does not share its values
	back.UseScheme(0)
	c := back.AddScheme("公司", 0)
	own(back.Rules, 0).Values[0] = "changed.example"
	back.UseScheme(c)
	if ownValues(back.Rules) != "a.example " || back.SchemeName(c, nil) != "公司 2" {
		t.Errorf("copy: %q %+v", back.SchemeName(c, nil), back.Rules)
	}
	// deleting the one in use goes back to the first; the first stays
	if back.DeleteScheme(0) || !back.DeleteScheme(c) || back.SchemeID != 0 || ownValues(back.Rules) != "changed.example " {
		t.Errorf("delete: %+v", back)
	}
	if !back.RenameScheme(0, "家里") || back.SchemeName(0, nil) != "家里" {
		t.Errorf("rename: %+v", back.Schemes)
	}
}

// Settings whose only scheme is the unnamed first one are saved without the
// list, as before there were schemes.
func TestSchemeListGoesWhenUnused(t *testing.T) {
	s := DefaultSettings()
	s.fillDefaults()
	id := s.AddScheme("", -1)
	if s.SchemeName(id, nil) != "方案" {
		t.Errorf("name %q", s.SchemeName(id, nil))
	}
	s.UseScheme(id)
	s.DeleteScheme(id)
	if s.Schemes != nil || s.SchemeID != 0 {
		t.Errorf("list left: %+v", s.Schemes)
	}
	b, _ := json.Marshal(s)
	var m map[string]any
	json.Unmarshal(b, &m)
	if _, ok := m["schemes"]; ok {
		t.Errorf("schemes in the file")
	}
}

// A policy group that goes is taken out of every scheme, not only the one in use.
func TestSchemeTargets(t *testing.T) {
	s := DefaultSettings()
	s.fillDefaults()
	id := s.AddScheme("x", -1)
	s.SchemeRules(id, func(r []Rule) []Rule {
		return append([]Rule{{Kind: "suffix", Values: []string{"a.example"}, Target: PolicyTarget(7)}}, r...)
	})
	s.SetSchemeFinal(id, PolicyTarget(7))
	if !s.DropPolicy(7) {
		t.Fatal("not found in the other scheme")
	}
	s.UseScheme(id)
	if own(s.Rules, 0).Target != TargetProxy || s.FinalTarget != "" {
		t.Errorf("after dropping: %+v final %q", own(s.Rules, 0), s.FinalTarget)
	}
}

func TestSubScheme(t *testing.T) {
	s := DefaultSettings()
	s.fillDefaults()
	id := s.AddSubScheme(5, "AA", TargetDirect)
	if id < 0 || s.SubScheme(5) != id || s.AddSubScheme(5, "AA", "") != id {
		t.Fatalf("sub scheme %d %+v", id, s.Schemes)
	}
	// it is called as the subscription is, and cannot be renamed or deleted
	if s.SchemeName(id, map[int64]string{5: "AA 新名字"}) != "AA 新名字" || s.RenameScheme(id, "x") || s.DeleteScheme(id) {
		t.Errorf("a subscription's scheme was changed: %+v", s.Schemes)
	}
	s.SchemeRules(id, func(r []Rule) []Rule { return InsertSubRules(r, []Rule{ruleOf("sub.example", 5)}) })
	// gone with the subscription while only its rules are in it
	c := s
	c.Schemes = append([]Scheme(nil), s.Schemes...)
	if c.DropSubScheme(5, "AA") || c.SubScheme(5) >= 0 || c.Schemes != nil {
		t.Errorf("not removed: %+v", c.Schemes)
	}
	// kept as the user's own when they added rules to it
	s.SchemeRules(id, func(r []Rule) []Rule { return append([]Rule{ruleOf("mine.example", 0)}, r...) })
	s.UseScheme(id)
	if !s.DropSubScheme(5, "AA") || s.SubScheme(5) >= 0 || s.SchemeID != id || ownValues(s.Rules) != "mine.example " {
		t.Errorf("kept scheme: %+v %+v", s.Schemes, s.Rules)
	}
	if l := s.SchemeList(nil); len(l) != 2 || l[1].Name != "AA" || l[1].From != 0 {
		t.Errorf("list %+v", l)
	}
}

// Rules of subscriptions that an earlier version put into one table are
// moved out only when asked.
func TestSplitSubRules(t *testing.T) {
	s := DefaultSettings()
	s.Rules = []Rule{ruleOf("mine.example", 0), ruleOf("a1.example", 5), ruleOf("b1.example", 6), ruleOf("a2.example", 5)}
	s.FinalTarget = TargetDirect
	s.fillDefaults()
	if m := s.MixedSubRules(); len(m) != 2 || m[0] != 5 || m[1] != 6 {
		t.Fatalf("mixed %v", m)
	}
	if n := s.SplitSubRules(map[int64]string{5: "AA", 6: "BB"}); n != 2 {
		t.Fatalf("made %d", n)
	}
	if ownValues(s.Rules) != "mine.example " || s.SchemeID != 0 || len(s.MixedSubRules()) != 0 {
		t.Errorf("the table in use: %+v", s.Rules)
	}
	a := s.SubScheme(5)
	s.UseScheme(a)
	if ownValues(s.Rules) != "a1.example a2.example " || s.FinalTarget != TargetDirect {
		t.Errorf("AA: %+v final %q", s.Rules, s.FinalTarget)
	}
	if s.Rules[len(s.Rules)-1].Kind != KindScene {
		t.Errorf("the rules of the subscription come before the bypass: %+v", s.Rules)
	}
}

// The marks of where rules and DNS overrides came from follow the groups of
// an imported backup.
func TestRemapFrom(t *testing.T) {
	s := DefaultSettings()
	s.Rules = []Rule{ruleOf("a.example", 5), ruleOf("gone.example", 9), ruleOf("mine.example", 0)}
	s.DNSOverrides = []DNSOverride{{Domains: []string{"x.example"}, Server: "1.1.1.1", From: 5}}
	s.fillDefaults()
	s.AddSubScheme(5, "AA", "")
	theirs := IDMap{Groups: map[int64]int64{5: 50}}
	if !RemapImported(&s, theirs, theirs, true, false, true) {
		t.Fatal("nothing changed")
	}
	if own(s.Rules, 0).From != 50 || own(s.Rules, 1).From != 0 || s.DNSOverrides[0].From != 50 || s.SubScheme(50) < 0 || s.SubScheme(5) >= 0 {
		t.Errorf("after the import: %+v %+v %+v", s.Rules, s.DNSOverrides, s.Schemes)
	}
	// the rules stayed and the list under them was replaced
	replaced := IDMap{Replaced: true, WasGroups: map[int64]int64{50: 500}}
	RemapImported(&s, IDMap{}, replaced, false, false, false)
	if own(s.Rules, 0).From != 500 || s.DNSOverrides[0].From != 500 {
		t.Errorf("after replacing the list: %+v %+v", s.Rules, s.DNSOverrides)
	}
	// nothing imported that touches them: as they were
	if RemapImported(&s, IDMap{}, IDMap{}, false, false, false) || own(s.Rules, 0).From != 500 {
		t.Errorf("changed without a reason: %+v", s.Rules)
	}
}

// The list counts a table's steps as the page shows them: with the steps
// that are off hidden, they do not count.
func TestSchemeStepsFollowHiddenSteps(t *testing.T) {
	s := DefaultSettings()
	s.Rules = []Rule{ruleOf("a.example", 0), {Kind: "suffix", Values: []string{"b.example"}, Target: TargetDirect, Disabled: true}}
	s.fillDefaults()
	all := s.SchemeList(nil)[0]
	if all.Steps != len(s.Rules)+2 || all.Rules != 2 {
		t.Fatalf("every step shown: %+v, table of %d", all, len(s.Rules))
	}
	on := 2 + 1 // the two fixed steps and the rule that is on
	if s.BlockAds {
		on++
	}
	for _, c := range s.Scenes {
		if c.Enabled {
			on++
		}
	}
	s.RouteHideOff = true
	if got := s.SchemeList(nil)[0]; got.Steps != on || got.Rules != 2 || on >= all.Steps {
		t.Fatalf("steps that are off hidden: %+v, want %d steps (of %d)", got, on, all.Steps)
	}
}
