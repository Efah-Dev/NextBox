package app

// Where the traffic of the connected node leaves: shown on the home page
// (日志卡片右下角) with a status light.

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"

	"nextbox/internal/geo"
	"nextbox/internal/i18n"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// ExitInfo is the result of the last check through the running core.
type ExitInfo struct {
	NodeID   int64  `json:"nodeId"`
	Checking bool   `json:"checking"`
	IP       string `json:"ip"`
	Country  string `json:"country"`
	ASN      int    `json:"asn,omitempty"` // the network of IP, looked up after it
	Org      string `json:"org,omitempty"`
	Latency  int    `json:"latency"` // ms; -1 failed
	Error    string `json:"error,omitempty"`
	// Failed is the request that failed: geo.ProbeStepTest (no test URL
	// answered: the node is down) or geo.ProbeStepTrace (where it leaves).
	Failed string `json:"failed,omitempty"`
	// TestError is set when the test URL did not answer through the node but
	// the fallback test URL did: the node works, the test URL does not.
	TestError string `json:"testError,omitempty"`
	At        int64  `json:"at"` // unix ms
}

// After a failed check the next one comes this soon, before the failure is
// shown: right after connecting or switching, the first request (no DNS
// cache, new handshakes) is the slowest.
const exitRetry = 3 * time.Second

// A check is repeated every few minutes, and sooner after a failed one
// (a single slow connection should not show a failure for minutes).
const (
	exitRecheck      = 5 * time.Minute
	exitRetryOnError = 30 * time.Second
)

func (a *App) GetExitInfo() ExitInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.proc == nil {
		return ExitInfo{}
	}
	return a.exit
}

// RefreshExit checks again now (the status pill was clicked).
func (a *App) RefreshExit() { go a.checkExit() }

func (a *App) setExit(e ExitInfo) {
	a.mu.Lock()
	a.exit = e
	a.mu.Unlock()
	wruntime.EventsEmit(a.ctx, "exit", e)
}

// checkExit asks, through the running core's probe port (straight to the
// node in use, see config.TagProbe), how long a request to the test URL
// takes and which address and country requests come from.
func (a *App) checkExit() (ok bool) {
	a.exitMu.Lock()
	defer a.exitMu.Unlock()
	a.mu.Lock()
	proc, node, probe := a.proc, a.runningID, a.probe
	a.mu.Unlock()
	if proc == nil {
		return true
	}
	stale := func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.proc != proc || a.runningID != node
	}
	a.setExit(ExitInfo{NodeID: node, Checking: true})
	s := a.store.Settings()
	proxy := &url.URL{Scheme: "http", Host: proxyAddr(s)}
	if probe != nil {
		proxy = &url.URL{Scheme: "http", User: url.UserPassword(probe.User, probe.Password), Host: "127.0.0.1:" + strconv.Itoa(probe.Port)}
	}
	timeout := time.Duration(max(s.TestTimeout, 3000)) * time.Millisecond
	// the test URL and its fallback (two requests each), the location (up
	// to three services), then the ASN
	ctx, cancel := context.WithTimeout(a.ctx, 8*timeout+5*time.Second)
	defer cancel()
	r, err := geo.ProbeExit(ctx, proxy, s.TestURL, timeout)
	if err != nil && !stale() {
		// once more before a failure is shown
		select {
		case <-ctx.Done():
		case <-time.After(exitRetry):
			r, err = geo.ProbeExit(ctx, proxy, s.TestURL, timeout)
		}
	}
	e := ExitInfo{NodeID: node, Latency: r.MS, IP: r.IP, Country: r.Country, At: time.Now().UnixMilli()}
	if r.TestErr != nil {
		e.TestError = r.TestErr.Error()
	}
	if err != nil {
		e.Latency, e.Error, e.Failed = -1, err.Error(), geo.ProbeStepTest
		var pe *geo.ProbeError
		if errors.As(err, &pe) {
			e.Failed = pe.Step
			if pe.Step == geo.ProbeStepTrace {
				e.Latency = r.MS // the node works, only the location is unknown
			}
		}
	}
	if err != nil || r.TestErr != nil {
		a.log(i18n.T("落地检测：") + r.Log)
	}
	// the node may have changed or the core stopped meanwhile
	if stale() {
		return true
	}
	a.setExit(e)
	if e.IP == "" {
		return e.Error == ""
	}
	// then the network (ASN) of the exit IP, which is shown once known
	n, ok := a.cachedNetwork(e.IP)
	if !ok {
		var err error
		if n, err = geo.ExitNetwork(ctx, proxy, e.IP, timeout); err != nil {
			return true // the IP is shown without it
		}
		a.cacheNetwork(e.IP, n)
	}
	a.mu.Lock()
	same := a.proc == proc && a.runningID == node && a.exit.IP == e.IP
	a.mu.Unlock()
	if same {
		e.ASN, e.Org = n.ASN, n.Org
		a.setExit(e)
	}
	return true
}

// ASNs of exit IPs, kept for a day.
const asnTTL = 24 * time.Hour

type cachedASN struct {
	net geo.Network
	at  time.Time
}

func (a *App) cachedNetwork(ip string) (geo.Network, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.asnCache[ip]
	if !ok || time.Since(c.at) > asnTTL {
		return geo.Network{}, false
	}
	return c.net, true
}

func (a *App) cacheNetwork(ip string, n geo.Network) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.asnCache == nil || len(a.asnCache) > 200 {
		a.asnCache = map[string]cachedASN{}
	}
	a.asnCache[ip] = cachedASN{n, time.Now()}
}

// exitLoop checks after connecting and then every few minutes.
func (a *App) exitLoop(ctx context.Context) {
	time.Sleep(500 * time.Millisecond) // let the system proxy settle
	for {
		wait := exitRecheck
		if !a.checkExit() {
			wait = exitRetryOnError
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}
