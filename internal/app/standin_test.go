package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"nextbox/internal/core"
	"nextbox/internal/ruleset"
)

// The built-in ad list (NB-26): without a file, and without a network, the
// copy inside the program is taken; once connected the list is downloaded as
// it was before it was bundled; and what comes in its place when the
// download goes wrong (a page) never replaces the file that works.
func TestAdListStandsInUntilDownloaded(t *testing.T) {
	const ads = "geosite-category-ads-all"
	a, _ := testApp(t)
	var hits atomic.Int32
	body := atomic.Pointer[string]{}
	// the mirror, which is also the "proxy" the download goes through once
	// connected (it answers whatever address it is asked for)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if b := body.Load(); b != nil {
			io.WriteString(w, *b)
			return
		}
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	s := a.store.Settings()
	s.RouteMode, s.BlockAds, s.MixedPort = "global", true, port
	if err := a.store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(a.ruleSetDir(), ads+".srs")

	// a first start, the default (local) mirror: the copy, and nobody is asked
	if left := a.ensureRuleSets(); len(left) != 0 || !ruleset.IsBundledCopy(ads, file) || hits.Load() != 0 {
		t.Fatalf("first start: missing %v, the bundled copy in place %v, %d requests", left, ruleset.IsBundledCopy(ads, file), hits.Load())
	}
	// not connected: nothing is downloaded
	a.refreshStandIns()
	if hits.Load() != 0 {
		t.Fatal("downloaded without a connection")
	}
	// connected, and a mirror of the user's that answers with a page: the copy stays
	s = a.store.Settings()
	s.RuleSetMirror = srv.URL + "/{name}.srs"
	a.store.SaveSettings(s)
	a.proc = new(core.Process)
	defer func() { a.proc = nil }()
	page := "<html>please log in</html>"
	body.Store(&page)
	a.refreshStandIns()
	if hits.Load() != 1 || !ruleset.IsBundledCopy(ads, file) {
		t.Fatalf("a page for the list: %d requests, the bundled copy still in place %v", hits.Load(), ruleset.IsBundledCopy(ads, file))
	}
	if _, err := os.Stat(file + ".fresh"); err == nil {
		t.Error("the page was left beside the list")
	}
	// (a download that just failed is not asked for again at once)
	a.refreshStandIns()
	if hits.Load() != 1 {
		t.Errorf("asked again right after a failure: %d requests", hits.Load())
	}
	a.noteRuleSet(ads, nil)
	// the list itself: it replaces the copy, and is not asked for again
	fresh := "SRS\x03newer list"
	body.Store(&fresh)
	a.refreshStandIns()
	if b, _ := os.ReadFile(file); string(b) != fresh || hits.Load() != 2 {
		t.Fatalf("the list was not taken: %q, %d requests", b, hits.Load())
	}
	a.refreshStandIns()
	if hits.Load() != 2 {
		t.Errorf("a downloaded list is downloaded again: %d requests", hits.Load())
	}
	// 更新规则集 (which asks for every list needed) downloads it as before
	a.ruleSetMu.Lock()
	err := a.fetchRuleSetsLocked([]string{ads}, "")
	a.ruleSetMu.Unlock()
	if err != nil || hits.Load() != 3 {
		t.Errorf("update: %v, %d requests", err, hits.Load())
	}
	// no file and a mirror that is down: the copy again, said in the log
	body.Store(nil)
	os.Remove(file)
	a.proc = nil
	if left := a.ensureRuleSets(); len(left) != 0 || !ruleset.IsBundledCopy(ads, file) {
		t.Errorf("mirror down: missing %v, the bundled copy in place %v", left, ruleset.IsBundledCopy(ads, file))
	}
	if log := strings.Join(a.logs.Snapshot().Lines, "\n"); !strings.Contains(log, "已改用内置规则集: "+ads) || !strings.Contains(log, "已加载内置规则集: "+ads) {
		t.Errorf("log: %s", log)
	}
}
