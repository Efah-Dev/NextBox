package app

// The stall monitor (package stall) in this app: what it asks of the running
// core, and what the interface asks of it.

import (
	"cmp"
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
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"nextbox/internal/config"
	"nextbox/internal/core"
	"nextbox/internal/geo"
	"nextbox/internal/i18n"
	"nextbox/internal/link"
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

// stallProbeTimeout is how long a probe may take. A test address that is
// silent leaves its fallback two thirds of it (geo.MeasureEither): a node
// that is not slow (stall.SlowMs) has to get an answer in that time.
const stallProbeTimeout = 3 * time.Second

func (a *App) startStallMonitor(s store.Settings) {
	a.newStallMonitor(s)
	go a.stall.Run(a.ctx)
}

// newStallMonitor makes the monitor; Run is the caller's.
func (a *App) newStallMonitor(s store.Settings) {
	a.stall = stall.New(stallEnv{a: a, own: &ownProbes{}}, a.stallDir(), stallTuning)
	a.stall.Configure(!s.StallMonitorOff, !s.StallQuiet, !s.StallNoRecover)
}

// stallEnv is the App as the monitor sees it.
type stallEnv struct {
	a   *App
	own *ownProbes // nil: every connection to a test address counts as the monitor's
}

// ownProbes remembers when the monitor's probes through the TUN were on their
// way. There they go the way of all traffic and look like anybody's: a
// connection to a test address that began while one was on its way is the
// probe's, any other one is the user's (who may well be using that site, the
// fallback address is www.google.com or www.gstatic.com).
type ownProbes struct {
	mu    sync.Mutex
	spans [][2]time.Time // from, to (zero: still on its way); the last few
}

// begin notes a probe that starts now; the function it gives notes its end.
func (o *ownProbes) begin() func() {
	if o == nil {
		return func() {}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.spans) >= 16 {
		o.spans = append(o.spans[:0], o.spans[len(o.spans)-15:]...)
	}
	from := time.Now()
	o.spans = append(o.spans, [2]time.Time{from})
	return func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		for i := range o.spans {
			if o.spans[i][0].Equal(from) && o.spans[i][1].IsZero() {
				o.spans[i][1] = time.Now()
			}
		}
	}
}

// during reports whether a connection that began at t began during a probe
// (the core's clock is this machine's; a second either way for what lies
// between the request and the core's table).
func (o *ownProbes) during(t time.Time) bool {
	if o == nil || t.IsZero() {
		return true
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, s := range o.spans {
		if !t.Before(s[0].Add(-time.Second)) && (s[1].IsZero() || !t.After(s[1].Add(time.Second))) {
			return true
		}
	}
	return false
}

// Reset: the core closes connections that go through a node and has the node
// forget the ones it kept open to its server. First only the node in use
// (other nodes the rules send traffic through are fine as far as anybody
// knows), then every node. A direct connection is never closed, and the
// network is not reset: neither had anything to do with the stall.
func (e stallEnv) Reset(ctx context.Context, scope stall.ResetScope) error {
	api, err := e.a.currentAPI()
	if err != nil {
		return err
	}
	if scope != stall.ResetNode {
		return api.ResetProxied(ctx)
	}
	e.a.mu.Lock()
	id, tag := e.a.runningID, e.a.nodeTags[e.a.runningID]
	e.a.mu.Unlock()
	if tag == "" {
		// rather nothing than everybody's connections
		return errors.New("the node in use has no outbound of its own")
	}
	if err := api.ResetOutbound(ctx, tag); err != nil {
		return err
	}
	// A chain, or a node with a front or a landing node, is several
	// outbounds, and the connection that went dead may be the one an earlier
	// hop keeps to its server: each of them is told. (The connections
	// themselves are closed by now; a hop whose tag is not the one the config
	// gave it, two nodes of one name, waits for the second reset.)
	if p, ok := e.a.store.Profile(id); ok {
		hops, _ := config.Expand(p, tag, e.a.store.Profile, nil)
		for _, hop := range hops {
			if t, _ := hop["tag"].(string); t != "" && t != tag {
				if err := api.ResetOutbound(ctx, t); err != nil {
					e.a.log(i18n.T("断流监控：") + fmt.Sprintf(i18n.T("重置“%s”没有成功：%s"), t, err.Error()))
				}
			}
		}
	}
	return nil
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
	var testHosts []string
	if s := e.a.store.Settings(); s.TunEnabled {
		for _, raw := range []string{s.TestURL, geo.FallbackTestURL(s.TestURL)} {
			if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
				testHosts = append(testHosts, u.Hostname())
			}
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
			Probe: (stallOwnPort && strings.HasSuffix(c.Metadata.Type, "/"+config.TagProbe)) || (slices.Contains(testHosts, c.Metadata.Host) && e.own.during(start)),
			TCP:   c.Metadata.Network == "tcp",
			Dest:  cmp.Or(c.Metadata.Host, c.Metadata.DestinationIP) + ":" + c.Metadata.DestinationPort,
		})
	}
	return out, nil
}

func (e stallEnv) Check(ctx context.Context, kind string) (int, error) {
	a := e.a
	s := a.store.Settings()
	timeout := stallProbeTimeout
	// (a test address can fail where the way works: its fallback is asked
	// beside it, and either one answering is an answer)
	ask := func(via *url.URL) (int, error) {
		r, err := geo.MeasureEither(ctx, via, s.TestURL, timeout)
		return r.MS, err
	}
	// through the running core to the node in use, whatever the rules say:
	// the port the exit check has (config.Probe)
	node := func() (int, error) {
		a.mu.Lock()
		p := a.probe
		a.mu.Unlock()
		if p == nil {
			return 0, stall.ErrSkip
		}
		return ask(&url.URL{Scheme: "http", User: url.UserPassword(p.User, p.Password), Host: "127.0.0.1:" + strconv.Itoa(p.Port)})
	}
	switch kind {
	case stall.CheckPath:
		if !s.TunEnabled {
			return node()
		}
		// With the TUN on, the way the user's traffic goes (this process is
		// not kept out of it): that finds a TUN that passes nothing. But the
		// rules may send the test address straight out, and then it answers
		// while the node is dead: the node is asked as well, beside it, and
		// has to answer too.
		type answer struct {
			ms  int
			err error
		}
		defer e.own.begin()()
		byNode := make(chan answer, 1)
		go func() {
			ms, err := node()
			byNode <- answer{ms, err}
		}()
		ms, err := ask(nil)
		n := <-byNode
		switch {
		case err != nil:
			return 0, err
		case errors.Is(n.err, stall.ErrSkip):
			return ms, nil
		case n.err != nil:
			return 0, fmt.Errorf("%s%w", i18n.T("经节点探测："), n.err)
		}
		return max(ms, n.ms), nil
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
		// (an address that did not answer counts; one that could not be
		// asked, see freshTest, does not)
		last := stall.ErrSkip
		for _, u := range stall.DirectURLs {
			ms, err := a.freshTest(ctx, kind, direct, u)
			if err == nil {
				return ms, nil
			}
			if !errors.Is(err, stall.ErrSkip) {
				last = err
			}
		}
		return 0, last
	case stall.CheckNode, stall.CheckOther:
		node, ok := a.stallNode(kind == stall.CheckOther)
		if !ok {
			return 0, stall.ErrSkip
		}
		// a core of our own connecting with such a node would throw the
		// user's connection off: the ordinary tests leave it out as well
		if a.oneSession(node) {
			return 0, stall.ErrOneSession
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
	asked := false
	core.TestURL(ctx, a.corePath(), filepath.Join(a.cacheDir(), "stall-"+kind), s, []store.Profile{node}, core.Progress{
		Start:    func(int64) { asked = true },
		Result:   func(r core.LatencyResult) { res = r },
		Member:   a.store.Profile,
		GroupDNS: a.store.GroupDNS(),
		// whether the node works is the question, not whether the test
		// address does (the direct check has addresses of its own)
		Fallback: kind != stall.CheckDirect,
	})
	if !asked {
		// The check's own core did not come up (a port was taken, a file
		// could not be written, no time was left): nothing was asked, so
		// nothing was measured. That is not a way that is dead. (Once it
		// counted as one: a direct check that could not start made "the
		// device's network is down" of a stall.)
		a.log(i18n.T("断流监控：") + fmt.Sprintf(i18n.T("对照“%s”没能开始，不算数：%s"), stall.CheckName(kind), res.Error))
		return 0, stall.ErrSkip
	}
	if res.Latency <= 0 {
		return 0, errors.New(res.Error)
	}
	// (the first request's time: what a probe has to get done, see stall.SlowMs)
	return max(res.Latency, res.First), nil
}

// oneSession reports whether a core of our own must not connect with the node
// while the connection is up (store.OneSession): the node itself, a member
// of its chain, or a node it is dialed through or leaves through.
func (a *App) oneSession(p store.Profile) bool {
	if store.OneSession(p) {
		return true
	}
	for _, m := range a.store.Members(p) {
		if store.OneSession(m) {
			return true
		}
	}
	for _, id := range []int64{p.Front, p.Landing} {
		if m, ok := a.store.Profile(id); id != 0 && ok && store.OneSession(m) {
			return true
		}
	}
	for via := link.Via(p.Outbound); via != nil; via = link.Via(via) {
		if t, _ := via["type"].(string); store.OneSession(store.Profile{Type: t}) {
			return true
		}
	}
	return false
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
	server := func(p store.Profile) string { return p.Host() } // (a WireGuard node's is its peer's)
	var best store.Profile
	for _, p := range a.store.Profiles(cur.GroupID) {
		if p.ID == cur.ID || p.Info || p.IsChain() || p.Latency <= 0 || server(p) == server(cur) || a.oneSession(p) {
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
		info.UDP = stall.NodeUDP(p.Type, p.Outbound) || link.OverUDP(p.Outbound)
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
		// the monitor was switched on while this core was running: its debug
		// pages are opened when it starts, and it is not restarted for them
		return "", stall.ErrNoSnapshot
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

// StallRecord is one of them in full. The sites and addresses its log lines
// and its checks' errors name are hidden unless keepHosts is set.
func (a *App) StallRecord(id string, keepHosts bool) (*stall.Record, error) {
	r, err := a.stall.Store().Load(id)
	if err != nil || keepHosts {
		return r, err
	}
	r.HideHosts()
	return r, nil
}

// DismissStall puts the card of the last stall away.
func (a *App) DismissStall() { a.stall.Dismiss() }

// ClearStalls removes every record; the one of a stall that is going on
// stays (stall.Monitor.Clear).
func (a *App) ClearStalls() {
	a.stall.Clear()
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
