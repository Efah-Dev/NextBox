package app

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"nextbox/internal/store"
)

// The rule tester is given a name or an address, not a connection: a step
// that matches by port, protocol, source address or program is one it cannot
// judge (NB-27). It used to go past such a step without a word; now the
// result says which steps a real connection might have been caught by.
func TestRouteTesterSaysWhatItCannotJudge(t *testing.T) {
	a, _ := testApp(t)
	s := a.store.Settings()
	s.RouteMode = "rule"
	s.BlockAds = false
	s.Scenes = nil
	s.Rules = []store.Rule{
		{Kind: "suffix", Values: []string{"first.example"}, Target: store.TargetDirect},
		{Kind: "port", Values: []string{"443", "8443"}, Target: store.TargetDirect},
		{Kind: store.KindSet, Name: "办公", Target: store.TargetBlock, Items: []store.RuleItem{
			{Kind: "suffix", Values: []string{"office.example"}}, {Kind: "process", Values: []string{"work.exe"}}, {Kind: "network", Values: []string{"udp"}}}},
		{Kind: "suffix", Values: []string{"example.com"}, Target: store.TargetProxy},
		{Kind: "process", Values: []string{"late.exe"}, Target: store.TargetDirect},
	}
	if err := a.store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	// (the store may put its own steps among the rules: the places are looked up)
	at := func(name string) int {
		return slices.IndexFunc(a.store.Settings().Rules, func(r store.Rule) bool {
			return r.Name == name || (len(r.Values) > 0 && r.Values[0] == name)
		})
	}
	port, set, late := at("443"), at("办公"), at("late.exe")
	if port < 0 || set < 0 || late < 0 {
		t.Fatalf("rules: %+v", a.store.Settings().Rules)
	}
	// numbered as the route page numbers them: the first step is the LAN one
	step := func(i int) string { return "第 " + strconv.Itoa(i+2) + " 步" }

	// caught before any such step: nothing to say
	m, err := a.TestRoute("www.first.example")
	if err != nil || m.Source != "rule" || m.Note != "" || m.Unsure != nil {
		t.Errorf("before the steps in question: %+v, %v", m, err)
	}
	// caught after two of them: both are named, with what they match by
	m, err = a.TestRoute("https://www.example.com/path")
	if err != nil || m.Source != "rule" || m.Target != store.TargetProxy || !slices.Equal(m.Unsure, []int{port, set}) {
		t.Fatalf("after two steps: %+v, %v", m, err)
	}
	lines := strings.Split(m.Note, "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], step(port)+"「443, 8443」") || !strings.Contains(lines[0], "按端口的条件") ||
		!strings.Contains(lines[1], step(set)+"「办公」") || !strings.Contains(lines[1], "按网络协议 / 程序的条件") {
		t.Errorf("note: %q", m.Note)
	}
	// the part of such a step the tester can judge still matches, and then
	// only the steps before it are in question
	m, _ = a.TestRoute("mail.office.example")
	if m.Source != "rule" || m.Index != set || !slices.Equal(m.Unsure, []int{port}) {
		t.Errorf("the set's own domain: %+v", m)
	}
	// nothing matched: every such step is named with the last step
	m, _ = a.TestRoute("192.0.2.9")
	if m.Source != "final" || !slices.Equal(m.Unsure, []int{port, set, late}) || strings.Count(m.Note, "判断不了") != 3 {
		t.Errorf("nothing matched: %+v", m)
	}
}
