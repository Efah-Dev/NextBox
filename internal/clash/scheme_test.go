package clash

import (
	"testing"

	"nextbox/internal/store"
)

const schemeSample = `
proxies:
  - {name: "HK 01", type: ss, server: a.example, port: 1, cipher: aes-128-gcm, password: x}
proxy-groups:
  - {name: Proxy, type: select, proxies: ["HK 01", DIRECT]}
rules:
  - DOMAIN-SUFFIX,google.com,Proxy
  - GEOIP,CN,DIRECT
  - MATCH,Proxy
`

func subWithNodes(t *testing.T, st *store.Store, name string) store.Group {
	t.Helper()
	g, _ := st.AddGroup(store.Group{Name: name, URL: "https://example.com/" + name})
	if _, err := st.AddProfiles(g.ID, []store.Profile{{Name: "HK 01", Type: "shadowsocks", Outbound: map[string]any{"type": "shadowsocks"}}}); err != nil {
		t.Fatal(err)
	}
	return g
}

func fromRules(rules []store.Rule, id int64) int {
	n := 0
	for _, r := range rules {
		if r.From == id {
			n++
		}
	}
	return n
}

// The rules of a subscription go into a scheme of its own; only the user
// taking them over switches to it.
func TestApplyMakesScheme(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a, b := subWithNodes(t, st, "AA"), subWithNodes(t, st, "BB")
	ex, _ := Parse(schemeSample)
	if ex.Final != "Proxy" {
		t.Fatalf("final %q", ex.Final)
	}
	opt := store.ClashImport{Groups: true, Rules: true}

	// an update in the background: the scheme is made, the one in use stays
	sum, err := Apply(st, ex, a, opt, false)
	if err != nil || sum.Scheme != "AA" || sum.Switched {
		t.Fatalf("%+v %v", sum, err)
	}
	s := st.Settings()
	if s.SchemeID != 0 || fromRules(s.Rules, a.ID) != 0 || s.SubScheme(a.ID) < 0 {
		t.Fatalf("the table in use changed: %+v", s.Rules)
	}
	// taken over by the user: switched, and the last step is the subscription's
	sum, err = Apply(st, ex, b, opt, true)
	if err != nil || sum.Scheme != "BB" || !sum.Switched {
		t.Fatalf("%+v %v", sum, err)
	}
	s = st.Settings()
	if s.SchemeID != s.SubScheme(b.ID) || fromRules(s.Rules, b.ID) != 2 || fromRules(s.Rules, a.ID) != 0 {
		t.Fatalf("BB's table: %+v", s.Rules)
	}
	if store.TargetPolicy(s.FinalTarget) == 0 {
		t.Errorf("last step %q", s.FinalTarget)
	}
	// an update replaces its rules there and says nothing about a scheme
	sum, _ = Apply(st, ex, b, opt, false)
	if s = st.Settings(); sum.Scheme != "" || fromRules(s.Rules, b.ID) != 2 || len(s.SchemeList(nil)) != 3 {
		t.Errorf("update: %+v %+v", sum, s.SchemeList(nil))
	}
	// no rules any more: the scheme goes, and the first one is in use
	if _, err := Apply(st, ex, b, store.ClashImport{Groups: true}, false); err != nil {
		t.Fatal(err)
	}
	if s = st.Settings(); s.SubScheme(b.ID) >= 0 || s.SchemeID != 0 || len(s.SchemeList(nil)) != 2 {
		t.Errorf("after dropping the rules: %+v", s.SchemeList(nil))
	}
}

// Rule sets a version before 3.1 put into the one table stay there: an
// upgrade changes no routing.
func TestApplyKeepsMixedRules(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g := subWithNodes(t, st, "AA")
	s := st.Settings()
	s.Rules = append([]store.Rule{{Kind: store.KindSet, Name: "AA · old", Target: store.TargetProxy, From: g.ID,
		Items: []store.RuleItem{{Kind: "suffix", Values: []string{"old.example"}}}}}, s.Rules...)
	st.SaveSettings(s)
	ex, _ := Parse(schemeSample)
	sum, err := Apply(st, ex, g, store.ClashImport{Groups: true, Rules: true}, false)
	if err != nil || sum.Scheme != "" {
		t.Fatalf("%+v %v", sum, err)
	}
	s = st.Settings()
	if len(s.Schemes) != 0 || fromRules(s.Rules, g.ID) != 2 || s.Rules[1].From != g.ID {
		t.Errorf("rules moved: %+v schemes %+v", s.Rules, s.Schemes)
	}
	for _, r := range s.Rules {
		if r.Name == "AA · old" {
			t.Errorf("the old rule set stayed")
		}
	}
}
