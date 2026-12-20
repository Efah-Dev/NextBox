package app

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"nextbox/internal/i18n"
)

// Serious errors, shown to the user as a report of its own (the interface's
// ReportDialog) instead of a toast that is gone in a moment:
//
//   - the proxy core ended by itself while connected (watch), and
//   - NextBox's own process ended in a panic: the Go runtime writes the
//     trace to config\crash\nextbox.log (debug.SetCrashOutput), and the next
//     start finds it there.
//
// Nothing is sent anywhere. The report is text the user can copy, and its
// detail passes the redactor of the diagnostics export: no server
// addresses, passwords or subscription links.

// CrashReport is one such error.
type CrashReport struct {
	Kind    string `json:"kind"`    // "core": the proxy core exited; "app": NextBox itself ended in a panic
	What    string `json:"what"`    // one line, for people
	Time    int64  `json:"time"`    // unix seconds
	Version string `json:"version"` // NextBox and the core
	Doing   string `json:"doing"`   // how it was running: mode, route mode, the node's type
	Detail  string `json:"detail"`  // the last log lines or the trace, redacted
}

func (a *App) crashDir() string { return filepath.Join(a.dataDir(), "crash") }

// armCrashOutput keeps the trace of a panic of this process, and takes the
// one a previous run left (called once, at start).
func (a *App) armCrashOutput() {
	dir := a.crashDir()
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	path := filepath.Join(dir, "nextbox.log")
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		at := time.Now()
		if st, err := os.Stat(path); err == nil {
			at = st.ModTime()
		}
		// a copy is kept beside it, for a look later; the next crash replaces it
		os.WriteFile(filepath.Join(dir, "nextbox-last.log"), b, 0o644)
		a.setCrash(&CrashReport{
			Kind: "app", What: i18n.T("NextBox 上次运行时意外退出"), Time: at.Unix(),
			Version: a.crashVersion(), Detail: a.redactor().Text(tail(string(b), 60)),
		})
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return
	}
	// the runtime keeps its own handle; this one can go
	debug.SetCrashOutput(f, debug.CrashOptions{})
	f.Close()
}

// coreCrashed makes the report of a core that ended by itself.
func (a *App) coreCrashed(reason string) {
	s := a.store.Settings()
	doing := []string{i18n.T("系统代理")}
	if s.TunEnabled {
		doing[0] = i18n.T("TUN 模式")
	}
	switch s.RouteMode {
	case "rule":
		doing = append(doing, i18n.T("规则分流"))
	case "direct":
		doing = append(doing, i18n.T("全部直连"))
	default:
		doing = append(doing, i18n.T("全局代理"))
	}
	if p, ok := a.store.Profile(a.store.SelectedID()); ok && p.Type != "" {
		doing = append(doing, i18n.T("节点类型 ")+p.Type)
	}
	what := i18n.T("代理内核意外退出")
	if reason != "" {
		what += "（" + reason + "）"
	}
	lines := a.logs.Snapshot().Lines
	if len(lines) > 60 {
		lines = lines[len(lines)-60:]
	}
	rep := &CrashReport{
		Kind: "core", What: what, Time: time.Now().Unix(), Version: a.crashVersion(),
		Doing: strings.Join(doing, " · "), Detail: a.redactor().Text(strings.Join(lines, "\n")),
	}
	a.setCrash(rep)
	a.emit("crash", rep)
}

// ErrorReport makes the same kind of report for an error the user wants to
// tell about (报告问题 on an error message): the message, and the last log
// lines, redacted.
func (a *App) ErrorReport(what string) CrashReport {
	lines := a.logs.Snapshot().Lines
	if len(lines) > 40 {
		lines = lines[len(lines)-40:]
	}
	r := a.redactor()
	return CrashReport{
		Kind: "error", What: r.Text(strings.TrimSpace(what)), Time: time.Now().Unix(), Version: a.crashVersion(),
		Detail: r.Text(strings.Join(lines, "\n")),
	}
}

func (a *App) crashVersion() string {
	v := "NextBox " + Version
	if info := a.GetCoreInfo(); info.Found && info.Version != "" {
		if info.Edition != "" {
			v += " · NextBox-core " + info.Edition + "（sing-box " + info.Version + "）"
		} else {
			v += " · sing-box " + info.Version
		}
	}
	return v
}

func (a *App) setCrash(r *CrashReport) {
	a.crashMu.Lock()
	a.crash = r
	a.crashMu.Unlock()
}

// TakeCrash returns the serious error that has not been shown yet, once.
func (a *App) TakeCrash() *CrashReport {
	a.crashMu.Lock()
	defer a.crashMu.Unlock()
	r := a.crash
	a.crash = nil
	return r
}

// tail returns the last n lines of s.
func tail(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\r\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
