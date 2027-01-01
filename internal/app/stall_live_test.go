package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nextbox/internal/core"
	"nextbox/internal/stall"
	"nextbox/internal/store"
)

// holdable passes connections on to target until it is told to hold them:
// then it still accepts, and says nothing. That is what a node that went
// away looks like from here (no refusal, only silence).
type holdable struct {
	l      net.Listener
	target string
	hold   atomic.Bool
	mu     sync.Mutex
	open   []net.Conn
}

func newHoldable(t *testing.T, target string) *holdable {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h := &holdable{l: l, target: target}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			h.mu.Lock()
			h.open = append(h.open, c)
			h.mu.Unlock()
			if h.hold.Load() {
				continue
			}
			go func() {
				up, err := net.Dial("tcp", h.target)
				if err != nil {
					c.Close()
					return
				}
				h.mu.Lock()
				h.open = append(h.open, up)
				h.mu.Unlock()
				go io.Copy(up, c)
				io.Copy(c, up)
				c.Close()
				up.Close()
			}()
		}
	}()
	t.Cleanup(func() { l.Close(); h.drop() })
	return h
}

func (h *holdable) port() int { return h.l.Addr().(*net.TCPAddr).Port }

// drop closes what is open.
func (h *holdable) drop() {
	h.mu.Lock()
	for _, c := range h.open {
		c.Close()
	}
	h.open = nil
	h.mu.Unlock()
}

// liveCore is the core the live tests run: the one that was built here, or
// the one NEXTBOX_CORE names (a worktree has none of its own).
func liveCore(t *testing.T) string {
	bin := os.Getenv("NEXTBOX_CORE")
	if bin == "" {
		bin, _ = filepath.Abs(filepath.Join("..", "..", "build", "bin", "core", "NextBoxCore.exe"))
	}
	if _, err := os.Stat(bin); err != nil {
		t.Skip("the core is not built: " + bin)
	}
	return bin
}

// startLive connects an App on base with a quick stall monitor of its own.
// The monitor reads what this sets for the test (stallOwnPort, stallTuning,
// stall.DirectURLs) until its last tick and its last check: at the end of the
// test it is stopped and waited for before they are put back.
func startLive(t *testing.T, base string, st *store.Store, directURL string) (*App, context.Context) {
	t.Helper()
	old, oldURLs := stallTuning, stall.DirectURLs
	// (the traffic of these tests goes in through the probe's port: see stallOwnPort)
	stallOwnPort = false
	stallTuning = stall.Defaults()
	stallTuning.Grace, stallTuning.SampleEvery, stallTuning.PendingAge = 2*time.Second, 2*time.Second, 3*time.Second
	stallTuning.ProbeEvery, stallTuning.Tail, stallTuning.TailEvery = 2*time.Second, 4*time.Second, 2*time.Second
	stall.DirectURLs = []string{directURL}
	ctx, cancel := context.WithCancel(context.Background())
	a := &App{ctx: ctx, baseDir: base, store: st, logs: newLogBuffer(500)}
	a.newStallMonitor(st.Settings())
	ran := make(chan struct{})
	go func() {
		a.stall.Run(ctx)
		close(ran)
	}()
	a.logs.sink = a.stall.Log
	t.Cleanup(func() {
		a.Disconnect()
		cancel()
		<-ran
		a.stall.Wait()
		stallOwnPort = true
		stallTuning, stall.DirectURLs = old, oldURLs
	})
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	return a, ctx
}

// TestStallLive runs the monitor against real cores: a node (a core that
// takes SOCKS) behind a forwarder the test can silence, the App connected to
// it. Silencing the forwarder must be found as a stall of the node; letting
// it pass again ends the stall, and the record tells what happened.
func TestStallLive(t *testing.T) {
	bin := liveCore(t)
	if testing.Short() {
		t.Skip("takes about a minute")
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/big" {
			// A download that takes a moment, as real traffic does. Since sing-box
			// 1.15.0-beta.6 a finished connection leaves the core's table at once
			// (before, it stayed for a few seconds), so an answer of a few bytes
			// is never seen receiving by the monitor.
			flusher, _ := w.(http.Flusher)
			chunk := make([]byte, 16<<10)
			for i := 0; i < 12; i++ {
				if _, err := w.Write(chunk); err != nil {
					return
				}
				if flusher != nil {
					flusher.Flush()
				}
				select {
				case <-r.Context().Done():
					return
				case <-time.After(150 * time.Millisecond):
				}
			}
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()

	// the node
	nodePort, _ := core.FreePort()
	apiPort, _ := core.FreePort()
	api := core.NewAPI("127.0.0.1:"+strconv.Itoa(apiPort), "s")
	node, err := core.Start(context.Background(), bin, t.TempDir(), map[string]any{
		"log":          map[string]any{"level": "error"},
		"inbounds":     []any{map[string]any{"type": "mixed", "listen": "127.0.0.1", "listen_port": nodePort}},
		"outbounds":    []any{map[string]any{"type": "direct"}},
		"experimental": map[string]any{"clash_api": map[string]any{"external_controller": api.Addr, "secret": api.Secret}},
	}, api, core.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer node.Stop()
	way := newHoldable(t, "127.0.0.1:"+strconv.Itoa(nodePort))

	// the App, with the core where it looks for it
	base := t.TempDir()
	os.MkdirAll(filepath.Join(base, "core"), 0o755)
	if err := os.Link(bin, filepath.Join(base, "core", "NextBoxCore.exe")); err != nil {
		b, err := os.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(base, "core", "NextBoxCore.exe"), b, 0o755)
	}
	st, err := store.Open(filepath.Join(base, "config"))
	if err != nil {
		t.Fatal(err)
	}
	mixed, _ := core.FreePort()
	s := st.Settings()
	s.MixedPort, s.SystemProxy, s.TunEnabled, s.RouteMode = mixed, false, false, "global"
	s.TestURL, s.TestTimeout = target.URL, 3000
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	p, err := st.SaveProfile(store.Profile{GroupID: st.Groups()[0].ID, Name: "Hidden Node 7", Type: "socks", Outbound: map[string]any{"type": "socks", "server": "127.0.0.1", "server_port": way.port()}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSelected(p.ID); err != nil {
		t.Fatal(err)
	}

	a, ctx := startLive(t, base, st, target.URL)
	a.mu.Lock()
	probe, debugAddr := a.probe, a.debugAddr
	a.mu.Unlock()
	if probe == nil || debugAddr == "" {
		t.Fatalf("probe %v, debug pages %q", probe, debugAddr)
	}

	// what the core's tasks are doing can be read
	snap, err := stallEnv{a: a}.Snapshot(ctx)
	if err != nil || !strings.Contains(snap, "goroutine ") {
		t.Fatalf("the core's tasks: %v\n%.200s", err, snap)
	}
	t.Logf("the core's tasks: %d bytes", len(snap))

	// a user: a request through the core to the node, over and over
	via := &url.URL{Scheme: "http", User: url.UserPassword(probe.User, probe.Password), Host: "127.0.0.1:" + strconv.Itoa(probe.Port)}
	go func() {
		for ctx.Err() == nil {
			go func() {
				c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(via), DisableKeepAlives: true}, Timeout: 40 * time.Second}
				if resp, err := c.Get(target.URL + "/big"); err == nil {
					io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
				}
			}()
			select {
			case <-ctx.Done():
			case <-time.After(400 * time.Millisecond):
			}
		}
	}()
	wait := func(what string, limit time.Duration, ok func(stall.State) bool) stall.State {
		t.Helper()
		end := time.Now().Add(limit)
		for time.Now().Before(end) {
			if s := a.StallState(); ok(s) {
				return s
			}
			time.Sleep(300 * time.Millisecond)
		}
		t.Fatalf("%s: not within %s.\nlog:\n%s", what, limit, strings.Join(a.logs.Snapshot().Lines, "\n"))
		return stall.State{}
	}

	time.Sleep(8 * time.Second) // all is well for a while
	if s := a.StallState(); s.Now != nil || s.Last != nil {
		t.Fatalf("a stall while all is well: %+v", s)
	}
	// the node goes silent
	way.hold.Store(true)
	way.drop()
	silent := time.Now()
	now := wait("the stall", 40*time.Second, func(s stall.State) bool { return s.Now != nil && s.Now.Verdict != "" })
	t.Logf("found %.0f s after the node went silent: %s — %s", time.Since(silent).Seconds(), now.Now.Label, now.Now.Text)
	if now.Now.Verdict != stall.VerdictNode {
		t.Errorf("verdict %q, want the node", now.Now.Verdict)
	}
	// and comes back
	way.hold.Store(false)
	way.drop()
	last := wait("the recovery", 30*time.Second, func(s stall.State) bool { return s.Now == nil && s.Last != nil })
	time.Sleep(7 * time.Second) // the tail
	rec, err := a.StallRecord(last.Last.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("record: %s, %s; checks:", rec.Dur, rec.Label)
	for _, c := range rec.Checks {
		t.Logf("  %s: %s %s", c.Label, c.Result, c.Err)
	}
	rep, err := a.StallReport(rec.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rep.Body, "Hidden Node") {
		t.Errorf("the report names the node:\n%s", rep.Body)
	}
	t.Logf("report:\n%s\n%s", rep.Title, rep.Body)
	if len(a.StallRecords()) != 1 {
		t.Errorf("%d records", len(a.StallRecords()))
	}
}
