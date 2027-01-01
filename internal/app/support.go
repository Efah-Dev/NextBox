package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"nextbox/internal/i18n"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"nextbox/internal/config"
	"nextbox/internal/ruleset"
	"nextbox/internal/store"
	"nextbox/internal/sys"
)

// LogBatch is a run of consecutive log lines. Next is the number of lines
// appended so far, up to and including the last one, so the UI can tell which
// lines of a batch it already got from GetLogs.
type LogBatch struct {
	Lines []string `json:"lines"`
	Next  int64    `json:"next"`
}

// logBuffer keeps the most recent log lines for the log page. New lines are
// delivered to onFlush in batches, so a busy core does not flood the UI with
// one event per line.
type logBuffer struct {
	mu      sync.Mutex
	lines   []string
	max     int
	total   int64 // lines appended so far
	pending []string
	onFlush func(LogBatch)
	sink    func(string) // optional, receives every line (log file)
}

func newLogBuffer(max int) *logBuffer { return &logBuffer{max: max} }

func (b *logBuffer) Append(line string) {
	b.mu.Lock()
	b.total++
	b.lines = append(b.lines, line)
	if len(b.lines) > b.max {
		b.lines = append([]string(nil), b.lines[len(b.lines)-b.max:]...)
	}
	b.pending = append(b.pending, line)
	if len(b.pending) == 1 {
		time.AfterFunc(200*time.Millisecond, b.flush)
	}
	b.mu.Unlock()
	if b.sink != nil {
		b.sink(line)
	}
}

func (b *logBuffer) flush() {
	b.mu.Lock()
	// pending is always the tail of everything appended, so it ends at total
	batch, cb := LogBatch{Lines: b.pending, Next: b.total}, b.onFlush
	b.pending = nil
	b.mu.Unlock()
	if cb != nil && len(batch.Lines) > 0 {
		cb(batch)
	}
}

func (b *logBuffer) Snapshot() LogBatch {
	b.mu.Lock()
	defer b.mu.Unlock()
	return LogBatch{Lines: append([]string{}, b.lines...), Next: b.total}
}

func (b *logBuffer) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = nil
}

// ensureRuleSets fetches the rule-sets the current settings need but which
// are not on disk yet, and returns those still missing afterwards. Failures
// are only logged: the caller carries on without the affected rules.
func (a *App) ensureRuleSets() []string {
	a.ruleSetMu.Lock()
	defer a.ruleSetMu.Unlock()
	s := a.store.Settings()
	// the chosen ad-blocking list is not waited for (refreshAdList, after connecting)
	names := config.WithoutTag(config.RequiredRuleSets(s), config.AdBlockTag(s))
	missing := config.MissingRuleSets(a.ruleSetDir(), names)
	if len(missing) == 0 {
		return nil
	}
	a.fetchRuleSetsLocked(missing, "")
	return config.MissingRuleSets(a.ruleSetDir(), names)
}

// fetchRuleSetsLocked makes the named .srs files available. With the local
// mirror the bundled copies are used; everything else is downloaded, and a
// failed download falls back to the bundled copy when there is no file yet.
// proxy is an optional "http://host:port". The caller holds ruleSetMu.
func (a *App) fetchRuleSetsLocked(names []string, proxy string) error {
	mirror := a.store.Settings().RuleSetMirror
	dir := a.ruleSetDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.log(i18n.T("规则集获取失败: ") + err.Error())
		return err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxy != "" {
		if pu, err := url.Parse(proxy); err == nil {
			transport.Proxy = http.ProxyURL(pu)
		}
	}
	client := &http.Client{Transport: transport, Timeout: 20 * time.Second}
	urls := config.URLRuleSets(a.store.Settings())
	var errs []error
	for _, name := range names {
		dest := filepath.Join(dir, name+".srs")
		if config.IsURLRuleSet(name) {
			u, ok := urls[name]
			if !ok {
				continue
			}
			_, err := a.fetchURLRuleSet(client, u, dest, false)
			a.noteRuleSet(name, err)
			if err != nil {
				err = fmt.Errorf(i18n.T("下载规则集 %s 失败: %w"), u, err)
				a.log(err.Error())
				errs = append(errs, err)
				continue
			}
			a.log(i18n.T("规则集已下载: ") + u)
			continue
		}
		// (a bundled copy that only stands in, the ad list's, is taken when
		// there is no file yet; once there is one the list is downloaded as
		// before it was bundled, see refreshStandIns)
		if _, statErr := os.Stat(dest); mirror == store.LocalRuleSetMirror && ruleset.Has(name) && !(ruleset.StandIn(name) && statErr == nil) {
			if err := ruleset.Install(name, dest); err != nil {
				a.log(i18n.T("规则集获取失败: ") + err.Error())
				errs = append(errs, err)
				continue
			}
			a.log(i18n.T("已加载内置规则集: ") + name)
			continue
		}
		remote := mirror
		if remote == store.LocalRuleSetMirror {
			remote = store.RemoteRuleSetMirror
		}
		err := a.downloadRuleSet(client, config.RuleSetURL(remote, name), dest)
		if err == nil {
			a.noteRuleSet(name, nil)
			a.log(i18n.T("规则集已下载: ") + name)
			continue
		}
		// (a name that does not exist is said as that, not as a failed download)
		if ruleset.Known(name) {
			a.noteRuleSet(name, fmt.Errorf(i18n.T("下载失败: %w"), err))
		}
		err = fmt.Errorf(i18n.T("下载规则集 %s 失败: %w（可在设置中更换镜像）"), name, err)
		a.log(err.Error())
		if _, statErr := os.Stat(dest); statErr != nil && ruleset.Has(name) && ruleset.Install(name, dest) == nil {
			a.log(i18n.T("已改用内置规则集: ") + name)
			continue
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// fetchURLRuleSet downloads the rule-set that a rule set of the user names by
// its address, looks at what came (ruleset.Read: a web page or any other
// text is refused) and writes it as dest. A binary rule-set (.srs) is kept as
// it is; a source rule-set (.json) is compiled into one with the core, which
// also checks it: either way the core only ever loads binary files. A Clash
// rule provider (YAML payload or plain list, not mrs) is converted into a
// source rule-set first. With count, a binary rule-set is read back with the
// core to say how much is in it (which also tells a broken one). A file that
// was written this way is marked as looked at (ruleset.MarkValid).
func (a *App) fetchURLRuleSet(client *http.Client, u, dest string, count bool) (ruleset.Info, error) {
	body, contentType, err := ruleset.Download(a.ctx, client, u)
	if err != nil {
		return ruleset.Info{URL: u}, err
	}
	info, source, err := ruleset.Read(body, contentType)
	info.URL = u
	if err != nil {
		return info, err
	}
	fresh := dest + ".new"
	defer os.Remove(fresh)
	if info.Format == ruleset.Binary {
		if err := os.WriteFile(fresh, body, 0o644); err != nil {
			return info, err
		}
		if count {
			decompiled, err := decompileRuleSet(a.ctx, a.corePath(), fresh)
			switch {
			case err == nil:
				info.Count(decompiled)
			case ruleset.Uncountable(err):
				// a good rule-set that has no source form: its counts stay -1
			default:
				return info, errors.New(i18n.T("这个文件不是规则集") + ": " + err.Error())
			}
		}
	} else {
		src := dest + ".src"
		defer os.Remove(src)
		if err := os.WriteFile(src, source, 0o644); err != nil {
			return info, err
		}
		if err := compileRuleSet(a.ctx, a.corePath(), src, fresh); err != nil {
			return info, errors.New(i18n.T("这个文件不是规则集") + ": " + err.Error())
		}
	}
	if err := os.Rename(fresh, dest); err != nil {
		return info, err
	}
	tag := strings.TrimSuffix(filepath.Base(dest), ".srs")
	return info, ruleset.MarkValid(filepath.Dir(dest), tag, info)
}

// The core's own rule-set commands (variables: tests have no core to run).
var (
	compileRuleSet   = runCompileRuleSet
	decompileRuleSet = runDecompileRuleSet
)

// runCompileRuleSet turns a source rule-set (JSON) into a binary one.
func runCompileRuleSet(ctx context.Context, core, src, dest string) error {
	out := dest + ".compiled"
	if err := runRuleSetCommand(ctx, core, "compile", "--output", out, src); err != nil {
		os.Remove(out)
		return err
	}
	return os.Rename(out, dest)
}

// runDecompileRuleSet reads a binary rule-set back into its source (JSON).
func runDecompileRuleSet(ctx context.Context, core, path string) ([]byte, error) {
	out := path + ".json"
	defer os.Remove(out)
	if err := runRuleSetCommand(ctx, core, "decompile", "--output", out, path); err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}

// coreFatal is how the core starts the line it gives up with ("FATAL[0000] ").
var coreFatal = regexp.MustCompile(`^FATAL\[\d+\]\s*`)

// runRuleSetCommand runs "<core> rule-set <args>"; its error is the last
// line the core printed, without the colours and the "FATAL" in front.
func runRuleSetCommand(ctx context.Context, core string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, core, append([]string{"rule-set", "--disable-color"}, args...)...)
	sys.PrepareCmd(cmd)
	if b, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(b))
		if i := strings.LastIndex(msg, "\n"); i >= 0 {
			msg = msg[i+1:]
		}
		if msg = coreFatal.ReplaceAllString(strings.TrimSpace(msg), ""); msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}

// RuleSetInfo is what the rule-set at an address turned out to be
// (InspectRuleSetURL).
type RuleSetInfo = ruleset.Info

// CheckRuleSetURL downloads the rule-set at u right away (through the proxy
// when connected), so that the rule set dialog can say whether it works.
// InspectRuleSetURL is the same and also says what it found.
func (a *App) CheckRuleSetURL(u string) error {
	_, err := a.InspectRuleSetURL(u)
	return err
}

// InspectRuleSetURL downloads the rule-set at u right away (through the
// proxy when connected) and says what it is: the address really used (the
// page of a file on GitHub becomes the address of the file), its format, and
// how much it matches by. An address that answers with a web page, or with
// anything else that is no rule-set, fails with the reason. A rule-set the
// running core was started without is put to use at once.
func (a *App) InspectRuleSetURL(u string) (RuleSetInfo, error) {
	given := strings.TrimSpace(u)
	u = store.NormalizeValue(store.KindURL, given)
	if u == "" {
		return RuleSetInfo{}, errors.New(i18n.T("请输入以 http:// 或 https:// 开头的规则集地址"))
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if a.isRunning() {
		if pu, err := url.Parse("http://" + proxyAddr(a.store.Settings())); err == nil {
			transport.Proxy = http.ProxyURL(pu)
		}
	}
	tag := config.URLRuleSetTag(u)
	a.ruleSetMu.Lock()
	err := os.MkdirAll(a.ruleSetDir(), 0o755)
	var info RuleSetInfo
	if err == nil {
		info, err = a.fetchURLRuleSet(&http.Client{Transport: transport, Timeout: 20 * time.Second}, u,
			filepath.Join(a.ruleSetDir(), tag+".srs"), true)
	}
	a.ruleSetMu.Unlock()
	info.URL, info.Rewritten = u, u != given
	if info.SkippedKinds == nil {
		info.SkippedKinds = []string{}
	}
	a.noteRuleSet(tag, err)
	if err != nil {
		return info, err
	}
	go a.useFetchedRuleSets()
	return info, nil
}

// noteRuleSet remembers why the last download of a rule-set failed (nil: it
// did not), for the lists that say which rule-sets are missing.
func (a *App) noteRuleSet(tag string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err == nil {
		delete(a.ruleSetWhy, tag)
		delete(a.ruleSetFailed, tag)
		return
	}
	if a.ruleSetWhy == nil {
		a.ruleSetWhy, a.ruleSetFailed = map[string]string{}, map[string]time.Time{}
	}
	a.ruleSetFailed[tag] = time.Now()
	reason := err.Error()
	if i := strings.IndexByte(reason, '\n'); i >= 0 {
		reason = reason[:i]
	}
	a.ruleSetWhy[tag] = reason
}

// ruleSetRetryAfter is how long a rule-set whose download failed is left
// alone by the refresh in the background (a connect asks again at once).
const ruleSetRetryAfter = time.Hour

// failedLately reports whether the download of a rule-set failed within
// ruleSetRetryAfter.
func (a *App) failedLately(tag string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	at, failed := a.ruleSetFailed[tag]
	return failed && time.Since(at) < ruleSetRetryAfter
}

// missingRuleSets names the rule-sets of tags with the reason each is not
// there.
func (a *App) missingRuleSets(s store.Settings, tags []string) []config.MissingRuleSet {
	a.mu.Lock()
	why := maps.Clone(a.ruleSetWhy)
	a.mu.Unlock()
	return config.NameRuleSets(s, tags, why)
}

// setRuleSetsUnused records which rule-sets the core that was just started
// does without (none: a clean start) and tells the interface when there are
// some: their rules match less than the user thinks, or nothing.
func (a *App) setRuleSetsUnused(s store.Settings, tags []string) {
	list := a.missingRuleSets(s, tags)
	a.mu.Lock()
	a.ruleSetsUnused = list
	a.mu.Unlock()
	if len(list) == 0 {
		return
	}
	said := make([]string, len(list))
	for i, m := range list {
		said[i] = m.Name + "（" + m.Reason + "）"
	}
	a.log(i18n.T("规则集不可用，已暂时跳过相关规则: ") + strings.Join(said, i18n.T("、")))
	a.emit("rulesets-unused", map[string]any{"items": list})
}

// useFetchedRuleSets puts rule-sets to use that the running core was started
// without and that are there now (the check of an address, an update, the
// refresh in the background): the core is restarted with them, the way a
// chosen ad-blocking list is taken up once it is downloaded.
func (a *App) useFetchedRuleSets() {
	a.mu.Lock()
	unused, running := a.ruleSetsUnused, a.proc != nil
	a.mu.Unlock()
	if !running {
		return
	}
	for _, m := range unused {
		if config.HasRuleSet(a.ruleSetDir(), m.Tag) {
			a.log(i18n.T("规则集已就绪，重新载入: ") + m.Name)
			a.restartIfRunning()
			return
		}
	}
}

// retryUnusedRuleSets tries again to get the site categories and IP regions
// the running core was started without (through the proxy now), and takes up
// whatever is there by now, the rule-sets from addresses included (those are
// asked for again by refreshAdList). Names that do not exist are not asked
// for again; nor, unless now, is one whose download failed a moment ago.
func (a *App) retryUnusedRuleSets(now bool) {
	a.mu.Lock()
	unused, running := a.ruleSetsUnused, a.proc != nil
	a.mu.Unlock()
	if !running || len(unused) == 0 {
		return
	}
	var tags []string
	for _, m := range unused {
		if !config.IsURLRuleSet(m.Tag) && ruleset.Known(m.Tag) && (now || !a.failedLately(m.Tag)) {
			tags = append(tags, m.Tag)
		}
	}
	if len(tags) > 0 {
		a.ruleSetMu.Lock()
		a.fetchRuleSetsLocked(tags, "http://"+proxyAddr(a.store.Settings()))
		a.ruleSetMu.Unlock()
	}
	a.useFetchedRuleSets()
}

func downloadFile(ctx context.Context, client *http.Client, u, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	tmp := dest + ".download"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(resp.Body, 64<<20))
	f.Close()
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dest)
}

// ---------------------------------------------------------------- rule-sets

func (a *App) UpdateRuleSets() (string, error) {
	s := a.store.Settings()
	names := config.RequiredRuleSets(s)
	if len(names) == 0 {
		return i18n.T("当前设置不需要规则集"), nil
	}
	proxy := ""
	if a.isRunning() {
		proxy = "http://" + proxyAddr(s)
	}
	a.ruleSetMu.Lock()
	err := a.fetchRuleSetsLocked(names, proxy)
	a.ruleSetMu.Unlock()
	if err != nil {
		go a.useFetchedRuleSets() // the ones that did come
		return "", err
	}
	go a.restartIfRunning()
	return fmt.Sprintf(i18n.T("已更新 %d 个规则集"), len(names)), nil
}

// AdBlockSources lists the ad-blocking lists the "block ads" step can use.
func (a *App) AdBlockSources() []config.AdBlockSource { return config.AdBlockSources }

// refreshAdList downloads the rule-sets given by an address (the chosen
// ad-blocking list, and the ones in the user's rule sets) again once they
// are a day old (through the proxy while connected). The core reloads a
// rule-set file when it changes, so no restart is needed. One that is not
// there because its download failed is asked for again after an hour, or at
// once with now (right after connecting: the proxy may reach what the
// direct way did not).
func (a *App) refreshAdList(now bool) {
	s := a.store.Settings()
	adTag := config.AdBlockTag(s)
	for tag := range config.URLRuleSets(s) {
		// (a file an earlier version wrote without looking at it is not there)
		had := config.HasRuleSet(a.ruleSetDir(), tag)
		info, err := os.Stat(filepath.Join(a.ruleSetDir(), tag+".srs"))
		if had && err == nil && time.Since(info.ModTime()) < 24*time.Hour {
			continue
		}
		if !now && a.failedLately(tag) {
			continue
		}
		proxy := ""
		if a.isRunning() {
			proxy = "http://" + proxyAddr(s)
		}
		a.ruleSetMu.Lock()
		a.fetchRuleSetsLocked([]string{tag}, proxy)
		a.ruleSetMu.Unlock()
		// the list was not there: the core blocks with the built-in one until restarted
		if tag == adTag && !had && config.HasRuleSet(a.ruleSetDir(), tag) {
			a.restartIfRunning()
		}
	}
}

// refreshRuleSets is what is done about rule-sets while NextBox runs, right
// after connecting (now) and every now and then: the lists given by an
// address are renewed once a day, and what the running core was started
// without is asked for again (through the proxy now) and taken up when it
// comes.
func (a *App) refreshRuleSets(now bool) {
	if now {
		a.refreshStandIns()
	}
	a.refreshAdList(now)
	a.retryUnusedRuleSets(now)
}
