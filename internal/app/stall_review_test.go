package app

// The stall monitor's side of the review of 3.1.1 that lives in this app
// (NB-44, 47, 52, 53, 55, 66). The monitor's own logic is tested in package
// stall; the live tests (stall_live*_test.go) run both against real cores.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"nextbox/internal/config"
	"nextbox/internal/core"
	"nextbox/internal/stall"
	"nextbox/internal/store"
)

// stallCore answers the core's control interface: it notes what was asked.
type stallCore struct {
	mu     sync.Mutex
	asked  []string
	refuse string // an outbound the core does not know of
	status int
	conns  string
	srv    *httptest.Server
}

func newStallCore(t *testing.T, a *App) *stallCore {
	f := &stallCore{status: http.StatusOK, conns: `{"connections":[]}`}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.asked = append(f.asked, r.Method+" "+r.URL.RequestURI())
		code, conns := f.status, f.conns
		if f.refuse != "" && r.URL.Query().Get("outbound") == f.refuse {
			code = http.StatusNotFound
		}
		f.mu.Unlock()
		switch {
		case code >= 300:
			w.WriteHeader(code)
		case r.Method == http.MethodGet && r.URL.Path == "/connections":
			w.Write([]byte(conns))
		default:
			w.Write([]byte(`{"closed":1}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	a.mu.Lock()
	a.proc = &core.Process{API: core.NewAPI(strings.TrimPrefix(f.srv.URL, "http://"), "s")}
	a.mu.Unlock()
	return f
}

func (f *stallCore) got() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.asked, "\n")
}

// NB-47: the first reset is of the node in use only, the second of every
// proxied connection. Neither closes "all connections" (the direct ones, with
// a reset of the network), as the second once did; and a node whose outbound
// is not known has nothing reset rather than everybody's connections.
func TestStallResetScopes(t *testing.T) {
	a, _ := testApp(t)
	f := newStallCore(t, a)
	a.mu.Lock()
	a.nodeTags, a.runningID = map[int64]string{7: "节点 A", 8: "节点 B"}, 7
	a.mu.Unlock()
	env := stallEnv{a: a}
	ctx := context.Background()
	if err := env.Reset(ctx, stall.ResetNode); err != nil {
		t.Fatal(err)
	}
	if err := env.Reset(ctx, stall.ResetProxied); err != nil {
		t.Fatal(err)
	}
	want := "DELETE /connections?scope=proxy&outbound=%E8%8A%82%E7%82%B9+A\nDELETE /connections?scope=proxy"
	if f.got() != want {
		t.Fatalf("asked:\n%s\nwant:\n%s", f.got(), want)
	}
	a.mu.Lock()
	a.runningID = 99
	a.mu.Unlock()
	if err := env.Reset(ctx, stall.ResetNode); err == nil || f.got() != want {
		t.Fatalf("a node without an outbound of its own: %v; asked:\n%s", err, f.got())
	}
	// a core that refuses has not reset anything
	f.mu.Lock()
	f.status = http.StatusInternalServerError
	f.mu.Unlock()
	if err := env.Reset(ctx, stall.ResetProxied); err == nil {
		t.Error("the core answered 500 and the reset counts as done")
	}
}

// The switch is a setting of its own, on unless switched off, that reaches
// the monitor and leaves a running core alone.
func TestStallRecoverSetting(t *testing.T) {
	a, _ := testApp(t)
	a.stall = stall.New(stallEnv{a: a}, a.stallDir(), stallTuning)
	s := a.store.Settings()
	if s.StallNoRecover {
		t.Fatal("automatic recovery is off in new settings")
	}
	a.stall.Configure(!s.StallMonitorOff, !s.StallQuiet, !s.StallNoRecover)
	if !strings.Contains(a.stall.Debug(), "recover=true") {
		t.Fatalf("monitor: %s", a.stall.Debug())
	}
	changed := s
	changed.StallNoRecover = true
	if !sameJSON(coreSettings(s), coreSettings(changed)) {
		t.Error("switching the recovery off would restart the core")
	}
	// the cards are another matter: switching them off leaves the recovery on
	s.StallQuiet = true
	if err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.stall.Debug(), "recover=true") {
		t.Errorf("cards off: %s", a.stall.Debug())
	}
	if err := a.SaveSettings(changed); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.stall.Debug(), "recover=false") || !a.store.Settings().StallNoRecover {
		t.Errorf("recovery off: %s", a.stall.Debug())
	}
}

// NB-53: a node whose server takes one session a login is not asked by a core
// of our own while the connection is up: not as the node in use, not inside a
// chain, and not as the "other node".
func TestStallLeavesOneSessionNodesAlone(t *testing.T) {
	a, _ := testApp(t)
	gid := a.store.Groups()[0].ID
	ovpn := store.Profile{Name: "ovpn", Type: "openvpn-client", Outbound: map[string]any{"type": "openvpn-client", "server": "192.0.2.10", "server_port": 1194}}
	added, err := a.store.AddProfiles(gid, []store.Profile{ovpn, vless("a", "192.0.2.1"), vless("b", "192.0.2.2")})
	if err != nil {
		t.Fatal(err)
	}
	chain, err := a.store.SaveProfile(store.Profile{GroupID: gid, Name: "chain", Type: store.TypeChain, Chain: []int64{added[1].ID, added[0].ID}})
	if err != nil {
		t.Fatal(err)
	}
	// the OpenVPN node tested best, the other VLESS node second
	a.store.SetLatency(added[0].ID, 20, "", 1, store.TestURL)
	a.store.SetLatency(added[2].ID, 90, "", 1, store.TestURL)
	env := stallEnv{a: a}
	// (no core is there to be started: a check that went on to start one is skipped for another reason)
	for name, id := range map[string]int64{"the node": added[0].ID, "a chain with it": chain.ID} {
		a.mu.Lock()
		a.runningID = id
		a.mu.Unlock()
		_, err := env.Check(context.Background(), stall.CheckNode)
		if !errors.Is(err, stall.ErrOneSession) || !errors.Is(err, stall.ErrSkip) {
			t.Errorf("%s: the check answered %v, want it skipped as a one-session node", name, err)
		}
	}
	a.mu.Lock()
	a.runningID = added[1].ID
	a.mu.Unlock()
	other, ok := a.stallNode(true)
	if !ok || other.ID != added[2].ID {
		t.Errorf("the other node: %q (%v), want the VLESS node b", other.Name, ok)
	}
	if cur, _ := a.stallNode(false); a.oneSession(cur) {
		t.Error("an ordinary node counts as one-session")
	}
	via := vless("relayed", "192.0.2.3")
	via.Outbound["nextbox_via"] = map[string]any{"type": "openvpn-client", "server": "192.0.2.10"}
	if !a.oneSession(via) {
		t.Error("a node dialed through an OpenVPN node does not count as one-session")
	}
}

// answering is a proxy that answers every plain request itself, with status;
// CONNECT (HTTPS) is refused.
func answering(t *testing.T, status int) (*config.Probe, *int) {
	n := new(int)
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		*n++
		mu.Unlock()
		if r.Method == http.MethodConnect {
			http.Error(w, "no", http.StatusBadGateway)
			return
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	p, _ := strconv.Atoi(port)
	return &config.Probe{Port: p, User: "nextbox", Password: "x"}, n
}

// NB-52: with the TUN on, the probe goes the way of all traffic, where the
// rules may send the test address straight out: it answers while the node is
// dead. The node is asked as well, through the probe's port, and its silence
// counts.
func TestStallProbeWithTunAsksTheNode(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer target.Close()
	a, _ := testApp(t)
	s := a.store.Settings()
	s.TunEnabled, s.TestURL = true, target.URL+"/generate_204"
	if err := a.store.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	env := stallEnv{a: a}
	ctx := context.Background()

	fine, asked := answering(t, http.StatusNoContent)
	a.mu.Lock()
	a.probe = fine
	a.mu.Unlock()
	if _, err := env.Check(ctx, stall.CheckPath); err != nil || *asked == 0 {
		t.Fatalf("both ways answer: %v; the node was asked %d times", err, *asked)
	}
	dead, _ := answering(t, http.StatusBadGateway)
	a.mu.Lock()
	a.probe = dead
	a.mu.Unlock()
	if _, err := env.Check(ctx, stall.CheckPath); err == nil || errors.Is(err, stall.ErrSkip) {
		t.Fatalf("the test address answers directly, the node does not: the probe says %v", err)
	}
	// and the check of the local port says the same
	if _, err := env.Check(ctx, stall.CheckPort); err == nil {
		t.Error("the port check answers though the node does not")
	}
	// without a probe port only the TUN's way can be asked
	a.mu.Lock()
	a.probe = nil
	a.mu.Unlock()
	if _, err := env.Check(ctx, stall.CheckPath); err != nil {
		t.Errorf("no probe port: %v", err)
	}
	// and with the TUN off there is nothing to ask at all: not measured
	s.TunEnabled = false
	a.store.SaveSettings(s)
	if _, err := env.Check(ctx, stall.CheckPath); !errors.Is(err, stall.ErrSkip) {
		t.Errorf("no probe port, no TUN: %v, want a skip", err)
	}
}

// The monitor's own requests are not the user's traffic: with the TUN on,
// those to the test address and to its fallback. And each connection says
// where it goes, for the monitor to tell one site from another.
func TestStallConnsOwnRequests(t *testing.T) {
	a, _ := testApp(t)
	f := newStallCore(t, a)
	s := a.store.Settings()
	s.TunEnabled, s.TestURL = true, "https://test.example.com/generate_204"
	a.store.SaveSettings(s)
	f.mu.Lock()
	f.conns = `{"connections":[
	 {"id":"1","metadata":{"network":"tcp","type":"tun/tun-in","host":"test.example.com","destinationIP":"198.51.100.1","destinationPort":"443"},"chains":["节点 A","proxy"]},
	 {"id":"2","metadata":{"network":"tcp","type":"tun/tun-in","host":"www.gstatic.com","destinationIP":"198.51.100.2","destinationPort":"443"},"chains":["节点 A","proxy"]},
	 {"id":"3","metadata":{"network":"udp","type":"tun/tun-in","host":"","destinationIP":"198.51.100.3","destinationPort":"53"},"chains":["节点 A","proxy"]},
	 {"id":"4","metadata":{"network":"tcp","type":"tun/tun-in","host":"site.example.org","destinationIP":"","destinationPort":"443"},"chains":["direct"]}]}`
	f.mu.Unlock()
	conns, err := stallEnv{a: a}.Conns(context.Background())
	if err != nil || len(conns) != 4 {
		t.Fatalf("%v, %d connections", err, len(conns))
	}
	if !conns[0].Probe || !conns[1].Probe || conns[2].Probe || conns[3].Probe {
		t.Errorf("own requests: %v %v %v %v", conns[0].Probe, conns[1].Probe, conns[2].Probe, conns[3].Probe)
	}
	// The user may be on those sites too (the fallback address is Google's):
	// only a connection that began while a probe was on its way is the
	// monitor's. One that began a minute before it is the user's.
	own := &ownProbes{}
	end := own.begin()
	during := time.Now().Format(time.RFC3339Nano)
	end()
	before := time.Now().Add(-time.Minute).Format(time.RFC3339Nano)
	f.mu.Lock()
	f.conns = `{"connections":[
	 {"id":"1","start":"` + during + `","metadata":{"network":"tcp","type":"tun/tun-in","host":"www.gstatic.com","destinationPort":"443"},"chains":["节点 A","proxy"]},
	 {"id":"2","start":"` + before + `","metadata":{"network":"tcp","type":"tun/tun-in","host":"www.gstatic.com","destinationPort":"443"},"chains":["节点 A","proxy"]},
	 {"id":"3","start":"` + before + `","metadata":{"network":"tcp","type":"tun/tun-in","host":"test.example.com","destinationPort":"443"},"chains":["节点 A","proxy"]}]}`
	f.mu.Unlock()
	seen, err := stallEnv{a: a, own: own}.Conns(context.Background())
	if err != nil || len(seen) != 3 {
		t.Fatalf("%v, %d connections", err, len(seen))
	}
	if !seen[0].Probe || seen[1].Probe || seen[2].Probe {
		t.Errorf("a connection during a probe, and two of the user's: %v %v %v", seen[0].Probe, seen[1].Probe, seen[2].Probe)
	}
	if conns[2].Dest != "198.51.100.3:53" || conns[3].Dest != "site.example.org:443" || conns[2].TCP || !conns[2].Proxy || conns[3].Proxy {
		t.Errorf("connections: %+v, %+v", conns[2], conns[3])
	}
}

// NB-66: the monitor was switched on while the core was running: that core
// has no debug pages, and the monitor is told so in a way it can say.
func TestStallSnapshotWithoutDebugPages(t *testing.T) {
	a, _ := testApp(t)
	if _, err := (stallEnv{a: a}).Snapshot(context.Background()); !errors.Is(err, stall.ErrNoSnapshot) {
		t.Fatalf("no debug pages: %v", err)
	}
}

// NB-55: the record as the interface gets it hides the sites its checks
// failed at as well, unless they are asked to stay.
func TestStallRecordHidesCheckErrors(t *testing.T) {
	a, _ := testApp(t)
	a.stall = stall.New(stallEnv{a: a}, a.stallDir(), stallTuning)
	rec := &stall.Record{ID: "20261220-211300", Start: 1797772380, End: 1797772410, Label: "节点无响应", Dur: "30 秒",
		Checks: []stall.Check{{Kind: stall.CheckNode, Label: "当前节点", Result: "不通", Err: "dial tcp [2001:db8::1337]:443: lookup check.example.test: no such host"}},
		Logs:   []string{"21:13:05 INFO outbound connection to check.example.test:443"}}
	if err := a.stall.Store().Save(rec, nil); err != nil {
		t.Fatal(err)
	}
	for _, keep := range []bool{false, true} {
		got, err := a.StallRecord(rec.ID, keep)
		if err != nil {
			t.Fatal(err)
		}
		text := got.Checks[0].Err + "\n" + got.Logs[0]
		if strings.Contains(text, "check.example.test") != keep || strings.Contains(text, "2001:db8::1337") != keep {
			t.Errorf("keep %v: %s", keep, text)
		}
		rep, err := a.StallReport(rec.ID, keep)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(rep.Body, "check.example.test") != keep || strings.Contains(rep.Body, "2001:db8::1337") != keep {
			t.Errorf("keep %v: the report:\n%s", keep, rep.Body)
		}
	}
}

// A chain, or a node that is dialed through another, is several outbounds:
// the first reset tells each of them to drop what it keeps open to its
// server, the exit first (that closes the connections). Nothing else is reset.
func TestStallResetEveryHop(t *testing.T) {
	a, _ := testApp(t)
	f := newStallCore(t, a)
	gid := a.store.Groups()[0].ID
	added, err := a.store.AddProfiles(gid, []store.Profile{vless("a", "192.0.2.1"), vless("b", "192.0.2.2"), vless("c", "192.0.2.3")})
	if err != nil {
		t.Fatal(err)
	}
	chain, err := a.store.SaveProfile(store.Profile{GroupID: gid, Name: "chain", Type: store.TypeChain, Chain: []int64{added[0].ID, added[1].ID, added[2].ID}})
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.nodeTags, a.runningID = map[int64]string{chain.ID: "链 1", added[0].ID: "a"}, chain.ID
	a.mu.Unlock()
	if err := (stallEnv{a: a}).Reset(context.Background(), stall.ResetNode); err != nil {
		t.Fatal(err)
	}
	want := []string{"链 1", "链 1 / 1", "链 1 / 2"}
	var got []string
	for _, line := range strings.Split(f.got(), "\n") {
		u, err := url.Parse(strings.TrimPrefix(line, "DELETE "))
		if err != nil || u.Path != "/connections" || u.Query().Get("scope") != "proxy" {
			t.Fatalf("asked: %s", line)
		}
		got = append(got, u.Query().Get("outbound"))
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("outbounds reset: %q, want %q", got, want)
	}
	// a hop the core does not know of is said and does not undo the reset
	f.mu.Lock()
	f.asked, f.refuse = nil, "链 1 / 2"
	f.mu.Unlock()
	if err := (stallEnv{a: a}).Reset(context.Background(), stall.ResetNode); err != nil {
		t.Errorf("the exit was reset, one hop was not: %v", err)
	}
	if log := strings.Join(a.logs.Snapshot().Lines, "\n"); !strings.Contains(log, "链 1 / 2") {
		t.Errorf("log:\n%s", log)
	}
}

// A check whose own core cannot start (here: there is none to start; a port
// that is taken or a file that cannot be written end the same way) has not
// measured anything. It is skipped and said, and never counts as a way that
// is dead: once a direct check that could not start made "the device's
// network is down" of a stall.
func TestStallCheckThatCannotStart(t *testing.T) {
	a, _ := testApp(t)
	gid := a.store.Groups()[0].ID
	added, err := a.store.AddProfiles(gid, []store.Profile{vless("a", "192.0.2.1"), vless("b", "192.0.2.2")})
	if err != nil {
		t.Fatal(err)
	}
	a.store.SetLatency(added[1].ID, 90, "", 1, store.TestURL)
	a.mu.Lock()
	a.runningID = added[0].ID
	a.mu.Unlock()
	env := stallEnv{a: a}
	for _, kind := range []string{stall.CheckDirect, stall.CheckNode, stall.CheckOther} {
		_, err := env.Check(context.Background(), kind)
		if !errors.Is(err, stall.ErrSkip) || errors.Is(err, stall.ErrOneSession) {
			t.Errorf("%s: a check that could not start answered %v, want a skip", kind, err)
		}
	}
	log := strings.Join(a.logs.Snapshot().Lines, "\n")
	if n := strings.Count(log, "没能开始，不算数"); n < 3 {
		t.Errorf("said %d times:\n%s", n, log)
	}
}

// Clearing the records goes through the monitor (it knows of a stall that is
// going on, see stall.Monitor.Clear).
func TestStallClearRecords(t *testing.T) {
	a, _ := testApp(t)
	a.stall = stall.New(stallEnv{a: a}, a.stallDir(), stallTuning)
	a.stall.Store().Save(&stall.Record{ID: "20261220-211300", Start: 1797772380, End: 1797772410}, nil)
	a.stall.Store().SaveSnapshot("20261220-211300", "x")
	if len(a.StallRecords()) != 1 {
		t.Fatal("setup")
	}
	a.ClearStalls()
	if _, err := a.stall.Store().Snapshot("20261220-211300"); len(a.StallRecords()) != 0 || err == nil {
		t.Errorf("%d records after clearing, snapshot: %v", len(a.StallRecords()), err)
	}
}

// A test address that is silent leaves its fallback two thirds of a probe's
// time. A node that is not slow by the monitor's measure has to get its
// answer in that: else the probes fail for a node that the check then finds
// fine, and its connections are reset for nothing.
func TestStallProbeLeavesTheFallbackTime(t *testing.T) {
	if left := stallProbeTimeout - stallProbeTimeout/3; left < stall.SlowMs*time.Millisecond {
		t.Errorf("the fallback has %v of a probe, a node counts as slow from %d ms", left, stall.SlowMs)
	}
	if stallTuning.ProbeTimeout < stallProbeTimeout {
		t.Errorf("the monitor gives a probe %v, the probe takes up to %v", stallTuning.ProbeTimeout, stallProbeTimeout)
	}
}
