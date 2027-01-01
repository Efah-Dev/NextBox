package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"nextbox/internal/core"
	"nextbox/internal/ruleset"
)

// While upstream has the very list that is inside the program, a download
// that worked leaves a file that still looks like the copy. It is not
// downloaded again at every connect for that: once a day.
func TestAdListSameAsTheCopyAskedOnceADay(t *testing.T) {
	const ads = "geosite-category-ads-all"
	a, _ := testApp(t)
	var hits atomic.Int32
	var list atomic.Pointer[[]byte]
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write(*list.Load())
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
	if left := a.ensureRuleSets(); len(left) != 0 || !ruleset.IsBundledCopy(ads, file) {
		t.Fatalf("first start: missing %v", left)
	}
	copyBytes, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	list.Store(&copyBytes)
	s = a.store.Settings()
	s.RuleSetMirror = srv.URL + "/{name}.srs"
	a.store.SaveSettings(s)
	a.proc = new(core.Process) // connected
	defer func() { a.proc = nil }()

	a.refreshStandIns()
	if hits.Load() != 1 || !ruleset.IsBundledCopy(ads, file) {
		t.Fatalf("the first connect: %d requests", hits.Load())
	}
	for i := 0; i < 3; i++ { // the connects after it
		a.refreshStandIns()
	}
	if hits.Load() != 1 {
		t.Errorf("downloaded again at every connect: %d requests", hits.Load())
	}
	// a day later it is asked for again, and a newer list is taken
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(file+sameMark, old, old); err != nil {
		t.Fatal(err)
	}
	newer := []byte("SRS\x03newer list")
	list.Store(&newer)
	a.refreshStandIns()
	if b, _ := os.ReadFile(file); hits.Load() != 2 || string(b) != string(newer) {
		t.Errorf("a day later: %d requests, the newer list taken %v", hits.Load(), string(b) == string(newer))
	}
}
