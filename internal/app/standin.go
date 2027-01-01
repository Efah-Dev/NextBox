package app

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"nextbox/internal/config"
	"nextbox/internal/i18n"
	"nextbox/internal/ruleset"
)

// The built-in ad list is inside the program (3.1.1), so that ads are blocked
// on a first start without a network. Its copy only stands in
// (ruleset.StandIn): the list changes upstream all the time, and was always
// downloaded. fetchRuleSetsLocked takes the copy when there is no file; here
// the download follows once the connection is up.

// refreshStandIns downloads, right after connecting and through the proxy,
// the rule-sets that are still the copy from inside the program though a
// newer one is to be had. The core takes up a rule-set file that changed by
// itself. A download that fails leaves the copy in use and is tried again
// with the next connection.
func (a *App) refreshStandIns() {
	s := a.store.Settings()
	file := func(name string) string { return filepath.Join(a.ruleSetDir(), name+".srs") }
	var tags []string
	for _, name := range config.RequiredRuleSets(s) {
		if ruleset.StandIn(name) && ruleset.IsBundledCopy(name, file(name)) && !a.failedLately(name) && !sameLately(file(name)) {
			tags = append(tags, name)
		}
	}
	if len(tags) == 0 || !a.isRunning() {
		return
	}
	a.ruleSetMu.Lock()
	a.fetchRuleSetsLocked(tags, "http://"+proxyAddr(s))
	a.ruleSetMu.Unlock()
	// A download that worked and brought the very bytes that are inside the
	// program leaves a file that still looks like the copy: without a note
	// of it the list was downloaded again at every connect, for as long as
	// upstream had nothing newer.
	for _, name := range tags {
		if !a.failedLately(name) && ruleset.IsBundledCopy(name, file(name)) {
			os.WriteFile(file(name)+sameMark, nil, 0o644)
		}
	}
}

// sameMark is the file beside a rule-set that says when a download last
// brought the same list as the copy inside the program; standInAskEvery is
// how long the list is then left alone.
const (
	sameMark        = ".same"
	standInAskEvery = 24 * time.Hour
)

func sameLately(file string) bool {
	fi, err := os.Stat(file + sameMark)
	return err == nil && time.Since(fi.ModTime()) < standInAskEvery
}

// downloadRuleSet downloads a site category or IP region as dest. What came
// is looked at first: a page in its place (a network that wants a login, a
// mirror's error page) leaves the file that is there alone. The core refuses
// to start with a file that is no rule-set.
func (a *App) downloadRuleSet(client *http.Client, u, dest string) error {
	fresh := dest + ".fresh"
	defer os.Remove(fresh)
	if err := downloadFile(a.ctx, client, u, fresh); err != nil {
		return err
	}
	f, err := os.Open(fresh)
	if err != nil {
		return err
	}
	head := make([]byte, 3)
	_, err = io.ReadFull(f, head)
	f.Close()
	if err != nil || !ruleset.IsBinary(head) {
		return errors.New(i18n.T("这个文件不是规则集"))
	}
	return os.Rename(fresh, dest)
}
