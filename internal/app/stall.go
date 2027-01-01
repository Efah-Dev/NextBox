package app

// The stall monitor (package stall) in this app: what it asks of the running
// core, and what the interface asks of it.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"nextbox/internal/config"
	"nextbox/internal/core"
	"nextbox/internal/geo"
	"nextbox/internal/i18n"
	"nextbox/internal/stall"
	"nextbox/internal/store"
)

func (a *App) stallDir() string { return filepath.Join(a.dataDir(), "stalls") }

// how patient the monitor is; a test makes it quicker
var stallTuning = stall.Defaults()

// stallOwnPort: what comes in through the probe's port is the monitor's own
// and not counted as traffic. A test on one machine switches it off: its
// traffic can only reach its node that way (a loopback address goes direct
// through the proxy port).
var stallOwnPort = true

func (a *App) startStallMonitor(s store.Settings) {
	a.stall = stall.New(stallEnv{a}, a.stallDir(), stallTuning)
	a.stall.Configure(!s.StallMonitorOff, !s.StallQuiet)
	go a.stall.Run(a.ctx)
}

// stallEnv is the App as the monitor sees it.
type stallEnv struct{ a *App }

// Reset: the core closes the connections that go through a node and has the
// nodes forget the ones they kept open to their servers; the direct
// connections stay. With all, every connection goes and the network is reset
// (the Clash API's "close all").
func (e stallEnv) Reset(ctx context.Context, all bool) error {
	api, err := e.a.currentAPI()
	if err != nil {
		return err
	}
	if all {
		return api.CloseConnection(ctx, "")
	}
	return api.ResetProxied(ctx)
}

func (e stallEnv) Conns(ctx context.Context) ([]stall.Conn, error) {
	api, err := e.a.currentAPI()
	if err != nil {
		return nil, err
	}
	cs, err := api.Connections(ctx)
	if err != nil {
		return nil, err
	}
	// the monitor's own requests: through the probe's port, or (with the TUN
	// on, where the probe goes the way of all traffic) to the test address
	testHost := ""
	if s := e.a.store.Settings(); s.TunEnabled {
		if u, err := url.Parse(s.TestURL); err == nil {
			testHost = u.Hostname()
		}
	}
	out := make([]stall.Conn, 0, len(cs.Connections))
	for _, c := range cs.Connections {
		start, _ := time.Parse(time.RFC3339Nano, c.Start)
		out = append(out, stall.Conn{
			ID: c.ID, Up: c.Upload, Down: c.Download, Start: start,
			// through the node in use, which is what the probe asks; a
			// connection the rules send through another node says nothing
			// about this one
			Proxy: slices.Contains(c.Chains, config.TagProxy),
			Probe: (stallOwnPort && strings.HasSuffix(c.Metadata.Type, "/"+config.TagProbe)) || (testHost != "" && c.Metadata.Host == testHost),
			TCP:   c.Metadata.Network == "tcp",
		})
	}
	return out, nil
}

func (e stallEnv) Check(ctx context.Context, kind string) (int, error) {
	a := e.a
	s := a.store.Settings()
	timeout := 3 * time.Second
	// through the running core to the node in use, whatever the rules say:
	// the port the exit check has (config.Probe)
	node := func() (int, error) {
		a.mu.Lock()
		p := a.probe
		a.mu.Unlock()
		if p == nil {
			return 0, stall.ErrSkip
		}
		via := &url.URL{Scheme: "http", User: url.UserPassword(p.User, p.Password), Host: "127.0.0.1:" + strconv.Itoa(p.Port)}
		return geo.MeasureRTT(ctx, via, s.TestURL, timeout)
	}
	switch kind {
	case stall.CheckPath:
		// with the TUN on, the way the user's traffic goes: this process is
		// not kept out of it
		if s.TunEnabled {
			return geo.MeasureRTT(ctx, nil, s.TestURL, timeout)
		}
		return node()
	case stall.CheckPort:
		if !s.TunEnabled {
			return 0, stall.ErrSkip
		}
		return node()
	case stall.CheckCore:
		api, err := a.currentAPI()
		if err != nil {
			return 0, err
		}
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		t0 := time.Now()
		if err := api.Ping(ctx); err != nil {
			return 0, err
		}
		return int(time.Since(t0).Milliseconds()), nil
	case stall.CheckDNS:
		if !s.TunEnabled {
			return 0, stall.ErrSkip // through the proxy port the core is given names, not addresses
		}
		u, err := url.Parse(s.TestURL)
		if err != nil || u.Hostname() == "" || net.ParseIP(u.Hostname()) != nil {
			return 0, stall.ErrSkip
		}
		// Go's own resolver: it asks the adapter's DNS server (with the TUN
		// on, the core) and not the cache Windows keeps
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		t0 := time.Now()
		if _, err := (&net.Resolver{PreferGo: true}).LookupHost(ctx, u.Hostname()); err != nil {
			return 0, err
		}
		return int(time.Since(t0).Milliseconds()), nil
	case stall.CheckDirect:
		direct := store.Profile{ID: -21, Name: "direct", Type: "direct", Outbound: map[string]any{"type": "direct"}}
		var last error
		for _, u := range stall.DirectURLs {
			ms, err := a.freshTest(ctx, kind, direct, u)
			if err == nil {
				return ms, nil
			}
			last = err
		}
		return 0, last
	case stall.CheckNode, stall.CheckOther:
		node, ok := a.stallNode(kind == stall.CheckOther)
		if !ok {
			return 0, stall.ErrSkip
		}
		return a.freshTest(ctx, kind, node, s.TestURL)
	}
	return 0, stall.ErrSkip
}

// freshTest measures node with a core of its own, the way the nodes page
// does: nothing of the running core is in its way.
func (a *App) freshTest(ctx context.Context, kind string, node store.Profile, testURL string) (int, error) {
	s := a.store.Settings()
	s.TestURL = testURL
	s.TestTimeout = min(max(s.TestTimeout, 3000), 6000)
	s.TestConcurrency = 1
	res := core.LatencyResult{ID: node.ID, Latency: -1, Error: i18n.T("超时")}
	core.TestURL(ctx, a.corePath(), filepath.Join(a.cacheDir(), "stall-"+kind), s, []store.Profile{node}, core.Progress{
		Start:    func(int64) {},
		Result:   func(r core.LatencyResult) { res = r },
		Member:   a.store.Profile,
		GroupDNS: a.store.GroupDNS(),
	})
	if res.Latency <= 0 {
		return 0, errors.New(res.Error)
	}
	// (the first request's time: what a probe has to get done, see stall.SlowMs)
	return max(res.Latency, res.First), nil
}

// stallNode is the node the connection uses; or, for other, another node of
// its group that worked when last tested and sits on another server.
func (a *App) stallNode(other bool) (store.Profile, bool) {
	a.mu.Lock()
	id := a.runningID
	a.mu.Unlock()
	cur, ok := a.store.Profile(id)
	if !ok || !other {
		return cur, ok
	}
	server := func(p store.Profile) string { s, _ := p.Outbound["server"].(string); return s }
	var best store.Profile
	for _, p := range a.store.Profiles(cur.GroupID) {
		if p.ID == cur.ID || p.Info || p.IsChain() || p.Latency <= 0 || server(p) == server(cur) {
			continue
		}
		if best.ID == 0 || p.Latency < best.Latency {
			best = p
		}
	}
	return best, best.ID != 0
}

func (e stallEnv) Info() stall.Info {
	a := e.a
	s := a.store.Settings()
	info := stall.Info{App: Version, Mode: i18n.T("系统代理")}
	if s.TunEnabled {
		info.Mode = i18n.T("TUN 模式")
	}
	switch s.RouteMode {
	case "rule":
		info.Route = i18n.T("规则分流")
	case "direct":
		info.Route = i18n.T("全部直连")
	default:
		info.Route = i18n.T("全局代理")
	}
	if c := a.GetCoreInfo(); c.Found && c.Edition != "" {
		info.Core = "NextBox-core " + c.Edition
	} else if c.Found {
		info.Core = "sing-box " + c.Version
	}
	v := windows.RtlGetVersion()
	name := "Windows " + strconv.Itoa(int(v.MajorVersion))
	if v.MajorVersion == 10 && v.BuildNumber >= 22000 {
		name = "Windows 11" // it still calls itself 10.0
	}
	info.OS = fmt.Sprintf("%s build %d", name, v.BuildNumber)
	if p, ok := a.stallNode(false); ok {
		info.NodeName, info.NodeType = p.Name, stall.NodeKind(p.Type, p.Outbound)
	}
	a.mu.Lock()
	if !a.startedAt.IsZero() {
		info.Since = a.startedAt.Unix()
	}
	a.mu.Unlock()
	return info
}

func (e stallEnv) Network() string { return networkKey() }

// Snapshot asks the core's debug pages what each of its tasks is doing.
func (e stallEnv) Snapshot(ctx context.Context) (string, error) {
	e.a.mu.Lock()
	addr := e.a.debugAddr
	e.a.mu.Unlock()
	if addr == "" {
		return "", errors.New("the core has no debug pages")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/debug/pprof/goroutine?debug=2", nil)
	if err != nil {
		return "", err
	}
	// straight to the core: not through a proxy, the system's or our own
	resp, err := (&http.Client{Transport: &http.Transport{Proxy: nil}}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil && len(b) == 0 {
		return "", err
	}
	return e.a.redactor().Text(string(b)), nil
}

func (e stallEnv) Redact(text string) string { return e.a.redactor().Text(text) }
func (e stallEnv) Say(line string)           { e.a.log(i18n.T("断流监控：") + line) }
func (e stallEnv) Changed(s stall.State)     { e.a.emit("stall", s) }

// ---------------------------------------------------------------- for the interface

// StallState is the stall going on, and the last one whose card is not put away.
func (a *App) StallState() stall.State { return a.stall.State() }

// StallRecords lists the stalls kept, the newest first.
func (a *App) StallRecords() []stall.Brief { return a.stall.Store().List() }

// StallRecord is one of them in full. The sites its log lines name are
// hidden unless keepHosts is set.
func (a *App) StallRecord(id string, keepHosts bool) (*stall.Record, error) {
	r, err := a.stall.Store().Load(id)
	if err != nil || keepHosts {
		return r, err
	}
	for i, l := range r.Logs {
		r.Logs[i] = stall.MaskHosts(l)
	}
	return r, nil
}

// DismissStall puts the card of the last stall away.
func (a *App) DismissStall() { a.stall.Dismiss() }

// ClearStalls removes every record.
func (a *App) ClearStalls() {
	a.stall.Dismiss()
	a.stall.Store().Clear()
	a.emit("stall", a.stall.State())
}

// StallReportText is a record worded for an issue.
type StallReportText struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"` // the new issue page, with the title filled in
}

// StallReport words the record id; the sites its log lines name stay only
// when keepHosts is set.
func (a *App) StallReport(id string, keepHosts bool) (StallReportText, error) {
	r, err := a.stall.Store().Load(id)
	if err != nil {
		return StallReportText{}, err
	}
	title, body := stall.Report(r, keepHosts)
	return StallReportText{Title: title, Body: body, URL: stall.IssueURL + "?title=" + url.QueryEscape(title)}, nil
}

// ExportStallDiagnostics writes the diagnostics package with the record id in
// it, and the core's tasks of that time when they were taken.
func (a *App) ExportStallDiagnostics(id string) (string, error) {
	r, err := a.stall.Store().Load(id)
	if err != nil {
		return "", err
	}
	_, body := stall.Report(r, false)
	extra := map[string][]byte{"stall.md": []byte(body)}
	if b, err := a.stall.Store().Snapshot(id); err == nil {
		extra["stall-core-tasks.txt"] = b
	}
	return a.exportDiagnostics(strings.TrimSpace(r.Label+" · "+r.Dur), extra)
}
