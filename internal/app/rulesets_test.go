package app

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"nextbox/internal/config"
	"nextbox/internal/ruleset"
	"nextbox/internal/store"
	"nextbox/shared"
)

// fakeCore stands in for the core's rule-set commands (tests have no core):
// compiling writes a binary of the source, and reading one back gives the
// source again.
func fakeCore(t *testing.T) {
	t.Helper()
	compile, decompile := compileRuleSet, decompileRuleSet
	t.Cleanup(func() { compileRuleSet, decompileRuleSet = compile, decompile })
	compileRuleSet = func(_ context.Context, _, src, dest string) error {
		b, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		var doc struct {
			Rules []json.RawMessage `json:"rules"`
		}
		if json.Unmarshal(b, &doc) != nil || doc.Rules == nil {
			return fmt.Errorf("decode config: not a rule-set")
		}
		return os.WriteFile(dest, append([]byte("SRS\x03"), b...), 0o644)
	}
	decompileRuleSet = func(_ context.Context, _, path string) ([]byte, error) {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if strings.Contains(string(b), "adguard") {
			return nil, fmt.Errorf("unable to decompile binary AdGuard rules to rule-set.")
		}
		if !json.Valid(b[4:]) {
			return nil, fmt.Errorf("read rule-set: unexpected end")
		}
		return b[4:], nil
	}
}

// ruleSite serves what addresses of rule-sets answer with.
func ruleSite(t *testing.T) *httptest.Server {
	web := httptest.NewServer(http.HandlerFunc(ruleSiteAnswers))
	t.Cleanup(web.Close)
	return web
}

// ruleSiteAnswers is what the addresses of the test answer with.
func ruleSiteAnswers(w http.ResponseWriter, r *http.Request) {
	source := `{"version":2,"rules":[{"domain_suffix":["a.example","b.example"],"ip_cidr":["10.0.0.0/8"]}]}`
	switch r.URL.Path {
	case "/owner/repo/blob/main/ads.list": // the page that shows a file
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, "<!DOCTYPE html>\n<html><body><table><tr><td>ads.example.com</td></tr></table></body></html>")
	case "/owner/repo/main/ads.list":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, "# ads\n+.ads.example.com\ntrack.example.org\nDOMAIN-KEYWORD,adserver\n192.0.2.0/24\nGEOIP,CN\nIP-ASN,13335\n")
	case "/source.json":
		io.WriteString(w, source)
	case "/binary.srs":
		io.WriteString(w, "SRS\x03"+source)
	case "/broken.srs":
		io.WriteString(w, "SRS\x03{broken")
	case "/adguard.srs": // made from an AdGuard list: good, and not readable back
		io.WriteString(w, "SRS\x03adguard rules")
	case "/notes.txt":
		io.WriteString(w, "These are my notes\nnothing to see here\n")
	case "/empty":
	default:
		http.NotFound(w, r)
	}
}

// The check of a rule-set address looks at what the address answers with,
// says what it found, and only then lets the file count as there.
func TestInspectRuleSetURL(t *testing.T) {
	a, _ := testApp(t)
	fakeCore(t)
	web := ruleSite(t)
	there := func(u string) bool { return config.HasRuleSet(a.ruleSetDir(), config.URLRuleSetTag(u)) }

	for path, want := range map[string]string{
		"/owner/repo/blob/main/ads.list": "这个地址返回的是网页，不是规则文件",
		"/notes.txt":                     "这个文件不是规则集",
		"/empty":                         "这个地址返回的内容是空的",
		"/broken.srs":                    "这个文件不是规则集",
		"/nowhere":                       "HTTP 404",
	} {
		info, err := a.InspectRuleSetURL(web.URL + path)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want it refused (%s), got %+v %v", path, want, info, err)
		}
		if there(web.URL + path) {
			t.Errorf("%s: refused, and its file counts as there", path)
		}
		if a.CheckRuleSetURL(web.URL+path) == nil {
			t.Errorf("%s: the check without an answer let it through", path)
		}
	}
	if _, err := a.InspectRuleSetURL("lists.example/ads"); err == nil {
		t.Error("something that is no address was looked up")
	}

	for _, c := range []struct {
		path string
		want RuleSetInfo
	}{
		{"/owner/repo/main/ads.list", RuleSetInfo{Format: ruleset.Clash, Domains: 3, IPs: 1, Skipped: 2, SkippedKinds: []string{"GEOIP", "IP-ASN"}}},
		{"/source.json", RuleSetInfo{Format: ruleset.Source, Domains: 2, IPs: 1, SkippedKinds: []string{}}},
		{"/binary.srs", RuleSetInfo{Format: ruleset.Binary, Domains: 2, IPs: 1, SkippedKinds: []string{}}},
		{"/adguard.srs", RuleSetInfo{Format: ruleset.Binary, Domains: -1, IPs: -1, Other: -1, SkippedKinds: []string{}}},
	} {
		u := "  " + web.URL + c.path + " "
		info, err := a.InspectRuleSetURL(u)
		if err != nil {
			t.Errorf("%s: %v", c.path, err)
			continue
		}
		c.want.URL = strings.TrimSpace(u)
		if info.URL != c.want.URL || info.Rewritten || info.Format != c.want.Format || info.Domains != c.want.Domains || info.IPs != c.want.IPs ||
			info.Other != c.want.Other || info.Skipped != c.want.Skipped || !slices.Equal(info.SkippedKinds, c.want.SkippedKinds) {
			t.Errorf("%s: %+v, want %+v", c.path, info, c.want)
		}
		if !there(c.want.URL) {
			t.Errorf("%s: looked at and found good, but its file does not count as there", c.path)
		}
		if err := a.CheckRuleSetURL(u); err != nil {
			t.Errorf("%s: the check without an answer: %v", c.path, err)
		}
	}
	// as the interface gets it
	info, _ := a.InspectRuleSetURL(web.URL + "/owner/repo/main/ads.list")
	if b, _ := json.Marshal(info); string(b) != `{"url":"`+web.URL+`/owner/repo/main/ads.list","rewritten":false,"format":"clash","domains":3,"ips":1,"other":0,"skipped":2,"skippedKinds":["GEOIP","IP-ASN"]}` {
		t.Errorf("as JSON: %s", b)
	}
}

// The address of a page on GitHub is the address of its file by the time it
// is asked: the check says so. (Every connection of this test ends at a
// server of its own, whatever name is asked for: nothing leaves the
// computer.)
func TestInspectRewritesPageAddress(t *testing.T) {
	a, _ := testApp(t)
	fakeCore(t)
	web := httptest.NewTLSServer(http.HandlerFunc(ruleSiteAnswers))
	t.Cleanup(web.Close)
	var asked []string
	transport := http.DefaultTransport
	http.DefaultTransport = &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			asked = append(asked, addr)
			return (&net.Dialer{}).DialContext(ctx, network, web.Listener.Addr().String())
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	t.Cleanup(func() { http.DefaultTransport = transport })

	info, err := a.InspectRuleSetURL("http://github.com/owner/repo/blob/main/ads.list?raw=true")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(asked, []string{"raw.githubusercontent.com:443"}) {
		t.Errorf("asked %v, want the file's own address only", asked)
	}
	if info.URL != "https://raw.githubusercontent.com/owner/repo/main/ads.list" || !info.Rewritten || info.Format != ruleset.Clash {
		t.Errorf("a page address: %+v", info)
	}
}

// A file an earlier version wrote from whatever its address answered with is
// not there: the status names it, and the next look for missing rule-sets
// downloads it again and looks at it this time.
func TestStoredRuleSetIsCheckedAgain(t *testing.T) {
	a, sh := testApp(t)
	fakeCore(t)
	web := ruleSite(t)
	good, page := web.URL+"/owner/repo/main/ads.list", web.URL+"/owner/repo/blob/main/ads.list"
	s := a.store.Settings()
	s.RouteMode = "rule"
	for i := range s.Scenes {
		s.Scenes[i].Enabled = false
	}
	s.Rules = []store.Rule{
		{Kind: store.KindSet, Name: "我的广告", Target: store.TargetBlock, Items: []store.RuleItem{{Kind: store.KindURL, Values: []string{good}}}},
		{Kind: store.KindSet, Name: "另一个", Target: store.TargetBlock, Items: []store.RuleItem{{Kind: store.KindURL, Values: []string{page}}}},
	}
	if err := a.store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	s = a.store.Settings()
	goodTag, pageTag := config.URLRuleSetTag(good), config.URLRuleSetTag(page)
	// both files are there, as the version before left them: valid rule-sets
	// made of a web page, line by line
	os.MkdirAll(a.ruleSetDir(), 0o755)
	for _, tag := range []string{goodTag, pageTag} {
		os.WriteFile(filepath.Join(a.ruleSetDir(), tag+".srs"), []byte("SRS\x03old"), 0o644)
	}
	// (the third rule-set needed is the bundled list of foreign sites, which
	// the first look for missing rule-sets installs)
	st := a.RuleSetStatus()
	if st.Needed != 3 || st.Present != 0 || len(st.Missing) != 3 || st.UpdatedAt != 0 {
		t.Fatalf("status before: %+v", st)
	}
	for _, m := range st.Missing {
		if config.IsURLRuleSet(m.Tag) && (m.Reason != "还没有下载到可用的规则文件" || (m.Name != "我的广告" && m.Name != "另一个")) {
			t.Errorf("missing before: %+v", m)
		}
	}

	left := a.ensureRuleSets()
	if !slices.Equal(left, []string{pageTag}) {
		t.Fatalf("still missing after the download: %v, want only the page (%s)", left, pageTag)
	}
	if b, _ := os.ReadFile(filepath.Join(a.ruleSetDir(), goodTag+".srs")); strings.Contains(string(b), "old") {
		t.Error("the old file was kept instead of the new download")
	}
	st = a.RuleSetStatus()
	if st.Present != 2 || len(st.Missing) != 1 || st.UpdatedAt == 0 {
		t.Fatalf("status after: %+v", st)
	}
	if m := st.Missing[0]; m.Name != "另一个" || m.Tag != pageTag || !strings.Contains(m.Reason, "这个地址返回的是网页") {
		t.Errorf("what is missing and why: %+v", m)
	}
	if b, _ := json.Marshal(st.Missing[0]); !strings.HasPrefix(string(b), `{"name":"另一个","tag":"`+pageTag+`","reason":"这个地址返回的是网页`) {
		t.Errorf("as JSON: %s", b)
	}

	// what a start of the core goes without is kept and told; a clean start clears it
	a.setRuleSetsUnused(s, left)
	told := sh.got("rulesets-unused")
	if len(told) != 1 {
		t.Fatalf("events: %v", sh.events)
	}
	if b, _ := json.Marshal(told[0]); !strings.HasPrefix(string(b), `{"items":[{"name":"另一个","tag":"`+pageTag+`","reason":"`) {
		t.Errorf("the event: %s", b)
	}
	if got := a.GetState().RuleSetsUnused; len(got) != 1 || got[0].Tag != pageTag {
		t.Errorf("the state: %+v", got)
	}
	if !slices.ContainsFunc(a.logs.Snapshot().Lines, func(l string) bool { return strings.Contains(l, "另一个（这个地址返回的是网页") }) {
		t.Errorf("the log does not name it: %v", a.logs.Snapshot().Lines)
	}
	a.setRuleSetsUnused(s, nil)
	if got := a.GetState().RuleSetsUnused; len(got) != 0 || len(sh.got("rulesets-unused")) != 1 {
		t.Errorf("after a clean start: %+v", got)
	}
	if b, _ := json.Marshal(a.GetState()); strings.Contains(string(b), "ruleSetsUnused") {
		t.Error("the state of a clean start still names unused rule-sets")
	}
}

// A site category or an IP region that does not exist is refused by name
// when the interface saves it; a backup that has one is taken as it is, and
// the status reports it.
func TestUnknownCategoryNames(t *testing.T) {
	if err := ruleset.LoadCatalog(shared.RuleSets); err != nil {
		t.Fatal(err)
	}
	defer ruleset.LoadCatalog([]byte(`{}`))
	a, _ := testApp(t)
	withRule := func(kind, value string) store.Settings {
		s := a.store.Settings()
		s.Rules = append(slices.Clone(s.Rules), store.Rule{Kind: kind, Values: []string{value}, Target: store.TargetProxy})
		return s
	}
	if err := a.SaveSettings(withRule("geosite", "netfilx")); err == nil || err.Error() != "没有「netfilx」这个网站分类" {
		t.Errorf("a site category that does not exist: %v", err)
	}
	if err := a.SaveSettings(withRule("geoip", "zz")); err == nil || err.Error() != "没有「zz」这个 IP 归属地" {
		t.Errorf("an IP region that does not exist: %v", err)
	}
	if len(ownRules(a.store.Settings().Rules)) != 0 {
		t.Error("refused settings were saved")
	}
	for _, ok := range [][2]string{{"geosite", "netflix"}, {"geosite", "category-games@cn"}, {"geosite", "geolocation-!cn"}, {"geoip", "jp"}} {
		if err := a.SaveSettings(withRule(ok[0], ok[1])); err != nil {
			t.Errorf("%s %s: %v", ok[0], ok[1], err)
		}
	}

	// from a backup: taken, saved again without complaint, and reported
	// (the mode stays global here, so that nothing is downloaded by the test)
	doc := `{"app":"NextBox","version":2,"platform":"windows","settings":{"rules":[{"kind":"geosite","values":["netfilx"],"target":"proxy"}]}}`
	if _, err := a.ImportBackup(writeFile(t, "old.json", []byte(doc)), BackupOptions{Rules: true}); err != nil {
		t.Fatalf("a backup with a name that does not exist: %v", err)
	}
	s := a.store.Settings()
	if own := ownRules(s.Rules); len(own) != 1 || own[0].Values[0] != "netfilx" {
		t.Fatalf("rules after the import: %+v", own)
	}
	s.Theme = "dark"
	if err := a.SaveSettings(s); err != nil {
		t.Errorf("settings that had the name already: %v", err)
	}
	s.RouteMode = "rule" // as the status sees it once rule mode is on
	missing := a.missingRuleSets(s, config.MissingRuleSets(a.ruleSetDir(), config.RequiredRuleSets(s)))
	if !slices.ContainsFunc(missing, func(m config.MissingRuleSet) bool {
		return m.Tag == "geosite-netfilx" && m.Name == "netfilx" && m.Reason == "没有这个网站分类"
	}) {
		t.Errorf("the name that does not exist is not reported: %+v", missing)
	}
}

// With the core that is built here (when there is one): a source rule-set
// compiles, reads back with the same counts, and a broken one is said to be
// broken in words without colour codes.
func TestRuleSetCommandsWithCore(t *testing.T) {
	core, err := filepath.Abs(filepath.Join("..", "..", "build", "bin", "core", "NextBoxCore.exe"))
	if _, statErr := os.Stat(core); err != nil || statErr != nil {
		t.Skip("no core built in build/bin/core")
	}
	dir := t.TempDir()
	src, bin := filepath.Join(dir, "a.json"), filepath.Join(dir, "a.srs")
	p, _, err := ruleset.Read([]byte("+.a.example\nb.example\nDOMAIN-KEYWORD,c\n10.0.0.0/8\nPROCESS-NAME,x.exe\n"), "text/plain")
	if err != nil || p.Domains != 3 || p.IPs != 1 || p.Other != 1 {
		t.Fatalf("read: %+v %v", p, err)
	}
	_, source, _ := ruleset.Read([]byte("+.a.example\nb.example\nDOMAIN-KEYWORD,c\n10.0.0.0/8\nPROCESS-NAME,x.exe\n"), "")
	os.WriteFile(src, source, 0o644)
	if err := runCompileRuleSet(context.Background(), core, src, bin); err != nil {
		t.Fatal(err)
	}
	back, err := runDecompileRuleSet(context.Background(), core, bin)
	if err != nil {
		t.Fatal(err)
	}
	var info ruleset.Info
	info.Count(back)
	if info.Domains != 3 || info.IPs != 1 || info.Other != 1 {
		t.Errorf("read back: %+v from %s", info, back)
	}
	os.WriteFile(bin, []byte("SRS\x03{broken"), 0o644)
	if _, err := runDecompileRuleSet(context.Background(), core, bin); err == nil || strings.ContainsAny(err.Error(), "\x1b[") || strings.Contains(err.Error(), "FATAL") {
		t.Errorf("a broken rule-set: %v", err)
	}
	os.WriteFile(src, []byte(`{"rules":"none"}`), 0o644)
	if err := runCompileRuleSet(context.Background(), core, src, bin); err == nil {
		t.Error("something that is no rule-set compiled")
	}
}
