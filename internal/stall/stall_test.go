package stall

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeEnv is an app whose connections and checks the test sets.
type fakeEnv struct {
	mu      sync.Mutex
	conns   []Conn
	connErr error
	fail    map[string]bool // checks that fail
	skip    map[string]bool
	network string
	states  []State
	said    []string
	asked   []string
	// Reset: how often it was asked, what it then does (the mutex is held), what it answers
	resets     int
	onReset    func()
	resetErr   error
	resetAlls  int // the second try: everything
	onResetAll func()
}

func (e *fakeEnv) Conns(context.Context) ([]Conn, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]Conn(nil), e.conns...), e.connErr
}

func (e *fakeEnv) Check(_ context.Context, kind string) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked = append(e.asked, kind)
	if e.skip[kind] {
		return 0, ErrSkip
	}
	if e.fail[kind] {
		return 0, errors.New("dial tcp 203.0.113.7:443: i/o timeout")
	}
	return 40, nil
}

func (e *fakeEnv) Info() Info {
	return Info{App: "3.0.0", Core: "NextBox-core 1.0.0", OS: "Windows 11", Mode: "TUN 模式", Route: "规则分流", NodeType: "VLESS Reality", NodeName: "My Secret Airport 01"}
}
func (e *fakeEnv) Network() string { e.mu.Lock(); defer e.mu.Unlock(); return e.network }
func (e *fakeEnv) Snapshot(context.Context) (string, error) {
	return "goroutine 1 [select]:\nmain.main()", nil
}
func (e *fakeEnv) Reset(_ context.Context, all bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if all {
		e.resetAlls++
		if e.onResetAll != nil {
			e.onResetAll()
		}
		return nil
	}
	e.resets++
	if e.onReset != nil {
		e.onReset()
	}
	return e.resetErr
}
func (e *fakeEnv) Redact(s string) string { return strings.ReplaceAll(s, "203.0.113.7", "<server-1>") }
func (e *fakeEnv) Say(line string)        { e.mu.Lock(); e.said = append(e.said, line); e.mu.Unlock() }
func (e *fakeEnv) Changed(s State)        { e.mu.Lock(); e.states = append(e.states, s); e.mu.Unlock() }
func (e *fakeEnv) set(f func())           { e.mu.Lock(); f(); e.mu.Unlock() }
func (e *fakeEnv) last() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.states) == 0 {
		return State{}
	}
	return e.states[len(e.states)-1]
}

// rig is a monitor with a clock the test moves.
type rig struct {
	t   *testing.T
	m   *Monitor
	env *fakeEnv
	now time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	env := &fakeEnv{fail: map[string]bool{}, skip: map[string]bool{CheckDNS: true, CheckPort: true}, network: "eth=10.0.0.2"}
	r := &rig{t: t, env: env, now: time.Date(2026, 12, 20, 21, 13, 0, 0, time.Local)}
	r.m = New(env, t.TempDir(), Defaults())
	r.m.Clock = func() time.Time { return r.now }
	r.m.Connected(true)
	return r
}

// run lets seconds pass, one tick each.
func (r *rig) run(seconds int) {
	for i := 0; i < seconds; i++ {
		r.now = r.now.Add(time.Second)
		r.m.Tick(r.now)
	}
}

// flowing: a connection that keeps receiving.
func (r *rig) flowing(seconds int) {
	for i := 0; i < seconds; i++ {
		r.env.set(func() {
			r.env.conns = []Conn{{ID: "a", Up: 100, Down: r.now.Unix(), Start: r.now.Add(-time.Minute), Proxy: true, TCP: true}}
		})
		r.run(1)
	}
}

// waiting: connections that sent and got nothing, since from.
func (r *rig) waiting(n int) {
	from := r.now
	r.env.set(func() {
		r.env.conns = nil
		for i := 0; i < n; i++ {
			// the first has sent its request; the others still wait for their way to the node
			r.env.conns = append(r.env.conns, Conn{ID: "w" + string(rune('0'+i)), Up: int64(517 * (1 - min(i, 1))), Start: from, Proxy: true, TCP: true})
		}
	})
}

func (r *rig) checks() {
	r.t.Helper()
	if r.m.checksDone == nil {
		r.t.Fatal("no checks were started")
	}
	select {
	case <-r.m.checksDone:
	case <-time.After(5 * time.Second):
		r.t.Fatal("the checks did not end")
	}
}

func TestNodeStall(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	if s := r.m.State(); s.Now != nil || s.Last != nil {
		t.Fatalf("something shown while all is well: %+v", s)
	}
	r.m.Log("21:13:31 INFO before the stall, to a.example.com")
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	r.run(40)
	r.checks()
	now := r.m.State().Now
	if now == nil {
		t.Fatalf("no stall after 40 s of waiting connections and failing probes; said: %v", r.env.said)
	}
	if now.Verdict != VerdictNode {
		t.Fatalf("verdict %q, want node", now.Verdict)
	}
	r.m.Log("21:14:10 ERROR dial tcp 203.0.113.7:443: i/o timeout")
	// it works again
	r.env.set(func() { r.env.fail[CheckPath] = false })
	r.run(4)
	s := r.m.State()
	if s.Now != nil || s.Last == nil {
		t.Fatalf("after the recovery: %+v", s)
	}
	if s.Last.Seconds < 20 || s.Last.Seconds > 60 {
		t.Errorf("the stall lasted %d s", s.Last.Seconds)
	}
	r.flowing(40)
	recs := r.m.Store().List()
	if len(recs) != 1 {
		t.Fatalf("%d records", len(recs))
	}
	rec, err := r.m.Store().Load(recs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Verdict != VerdictNode || rec.Pending != 3 || rec.Info.NodeType != "VLESS Reality" || rec.Snapshot {
		t.Errorf("record: %+v", rec)
	}
	logs := strings.Join(rec.Logs, "\n")
	if !strings.Contains(logs, "before the stall") || !strings.Contains(logs, "<server-1>") || strings.Contains(logs, "203.0.113.7") {
		t.Errorf("log lines of the record:\n%s", logs)
	}
	var ok, bad int
	for _, p := range rec.Probes {
		switch p.S {
		case ProbeOK:
			ok++
		case ProbeFail:
			bad++
		}
	}
	if ok < 3 || bad < 3 {
		t.Errorf("time line: %d fine, %d failed: %+v", ok, bad, rec.Probes)
	}
	// the report: no node name, no site unless asked for
	title, body := Report(rec, false)
	if !strings.Contains(title, "VLESS Reality") || !strings.Contains(title, "3.0.0") {
		t.Errorf("title %q", title)
	}
	if strings.Contains(body, "Secret Airport") || strings.Contains(body, "a.example.com") || !strings.Contains(body, "●●●.com") {
		t.Errorf("report gives away too much, or hides nothing:\n%s", body)
	}
	if _, kept := Report(rec, true); !strings.Contains(kept, "a.example.com") {
		t.Error("the sites were asked to stay")
	}
	r.m.Dismiss()
	if r.m.State().Last != nil {
		t.Error("the card stays after Dismiss")
	}
}

// A node that cannot be reached at all: the core gives every connection up
// after five seconds, so none of them ever grows old, and others take their
// place.
// The node answers a connection of its own, the running core gets nowhere:
// its connections are stuck (one shared connection gone dead, the record of
// 2026-12-26). The core is told to drop them, once, and the next probe
// through it works again.
func TestStuckCoreIsReset(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() {
		r.env.fail[CheckPath] = true
		r.env.onReset = func() { r.env.fail[CheckPath] = false } // new connections work
	})
	r.run(40)
	r.checks()
	if r.env.resets != 1 || r.env.resetAlls != 0 {
		t.Fatalf("the core was told to drop its connections %d times, all of them %d times; said: %v", r.env.resets, r.env.resetAlls, r.env.said)
	}
	r.run(6)
	s := r.m.State()
	if s.Now != nil || s.Last == nil {
		t.Fatalf("no recovery after the reset: %+v; said: %v", s, r.env.said)
	}
	r.flowing(40)
	rec, err := r.m.Store().Load(s.Last.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Verdict != VerdictStuck || !rec.Reset || !rec.Snapshot || rec.Text != ExplainReset(true) {
		t.Errorf("record: verdict %q, reset %v, snapshot %v, text %q", rec.Verdict, rec.Reset, rec.Snapshot, rec.Text)
	}
	if _, body := Report(rec, false); !strings.Contains(body, "已自动重置连接") {
		t.Errorf("the report does not say that the connections were dropped:\n%s", body)
	}
}

// Dropping the connections through the node was not enough (a session the
// node's client keeps to itself): after two more probes everything is
// dropped, once.
func TestStuckCoreSecondReset(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() {
		r.env.fail[CheckPath] = true
		r.env.onResetAll = func() { r.env.fail[CheckPath] = false }
	})
	r.run(40)
	r.checks()
	deadline := time.Now().Add(3 * time.Second)
	for r.m.State().Now != nil && time.Now().Before(deadline) {
		r.run(3)
		time.Sleep(20 * time.Millisecond) // (the second reset runs beside the ticks)
	}
	r.env.mu.Lock()
	first, second := r.env.resets, r.env.resetAlls
	r.env.mu.Unlock()
	if first != 1 || second != 1 {
		t.Fatalf("resets: %d of the node's connections, %d of all; said: %v", first, second, r.env.said)
	}
	if s := r.m.State(); s.Now != nil || s.Last == nil {
		t.Fatalf("no recovery after the second reset: %+v", s)
	}
}

// A node that does not answer is no reason to drop anything; and a reset
// that fails leaves the record with the old advice.
func TestResetOnlyWhenStuck(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	r.run(40)
	r.checks()
	if r.env.resets != 0 {
		t.Fatalf("a dead node made the core drop its connections")
	}

	r = newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true; r.env.resetErr = errors.New("the core did not answer") })
	r.run(40)
	r.checks()
	now := r.m.State().Now
	if now == nil || now.Verdict != VerdictStuck || r.env.resets != 1 {
		t.Fatalf("state %+v, resets %d", now, r.env.resets)
	}
	if now.Text != Explain(VerdictStuck, nil, true) {
		t.Errorf("text after a failed reset: %q", now.Text)
	}
}

func TestNodeGoneConnectionsChurn(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	for i := 0; i < 45 && r.m.State().Now == nil; i++ {
		born := r.now.Add(-time.Duration(i%5) * time.Second)
		r.env.set(func() {
			r.env.conns = []Conn{
				{ID: "c" + born.Format("150405"), Start: born, Proxy: true, TCP: true},
				{ID: "d" + born.Format("150405"), Start: born.Add(-time.Second), Proxy: true, TCP: true},
			}
		})
		r.run(1)
	}
	if r.m.State().Now == nil {
		t.Fatalf("connections that come and go without ever receiving anything were not seen as a stall: %s", r.m.Debug())
	}
}

// A phone nobody is using: an app tries now and then, the core gives the
// try up after five seconds, and between two tries nothing is in the table.
func TestNodeGoneFewTries(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	for i := 0; i < 120 && r.m.State().Now == nil; i++ {
		r.env.set(func() {
			r.env.conns = nil
			if at := i % 25; at < 5 { // a try every 25 seconds
				r.env.conns = []Conn{{ID: "try" + string(rune('a'+i/25)), Start: r.now.Add(-time.Duration(at) * time.Second), Proxy: true, TCP: true}}
			}
		})
		r.run(1)
	}
	if r.m.State().Now == nil {
		t.Fatalf("a node that is gone was not noticed from a try now and then: %s", r.m.Debug())
	}
}

func TestDeadSiteIsNoStall(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(2)
	r.run(120)
	if r.m.State().Now != nil || len(r.m.Store().List()) != 0 {
		t.Fatal("a site that does not answer was taken for a stall")
	}
	// and it is not probed over and over
	n := 0
	for _, k := range r.env.asked {
		if k == CheckPath {
			n++
		}
	}
	if n == 0 || n > 3 {
		t.Errorf("%d probes in two minutes", n)
	}
}

func TestNothingWhileIdle(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	// long-lived connections that are quiet now, a direct one that waits
	r.env.set(func() {
		r.env.conns = []Conn{
			{ID: "a", Up: 100, Down: 900, Start: r.now.Add(-time.Hour), Proxy: true, TCP: true},
			{ID: "d", Up: 100, Start: r.now.Add(-time.Hour), TCP: true},
		}
		r.env.fail[CheckPath] = true
	})
	r.run(120)
	if len(r.env.asked) != 0 {
		t.Errorf("probed with nothing waiting: %v", r.env.asked)
	}
}

func TestNeverWorked(t *testing.T) {
	r := newRig(t)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true })
	r.run(120)
	if len(r.env.asked) != 0 || r.m.State().Now != nil {
		t.Error("a connection that never passed anything is a bad node, not a stall")
	}
}

func TestCoreSilent(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.env.set(func() {
		r.env.connErr = errors.New("context deadline exceeded")
		r.env.fail[CheckPath], r.env.fail[CheckCore] = true, true
	})
	r.run(40)
	r.checks()
	now := r.m.State().Now
	if now == nil || now.Verdict != VerdictCore {
		t.Fatalf("state %+v; said %v", now, r.env.said)
	}
	if b, err := r.m.Store().Snapshot(now.ID); err != nil || !strings.Contains(string(b), "goroutine 1") {
		t.Errorf("the core's tasks were not kept: %v", err)
	}
	// the user reconnects: the record ends there
	r.m.Connected(false)
	r.run(1)
	r.m.Connected(true)
	r.run(1)
	recs := r.m.Store().List()
	if len(recs) != 1 || recs[0].End == 0 {
		t.Fatalf("records after reconnecting: %+v", recs)
	}
	rec, _ := r.m.Store().Load(recs[0].ID)
	if rec.EndedBy == "" || !rec.Snapshot {
		t.Errorf("record: endedBy %q, snapshot %v", rec.EndedBy, rec.Snapshot)
	}
	if r.m.State().Now != nil {
		t.Error("still shown as going on")
	}
}

func TestSleepIsNoStall(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true })
	r.run(5)
	r.now = r.now.Add(2 * time.Hour) // the lid was closed
	r.run(10)
	if r.m.State().Now != nil || len(r.m.Store().List()) != 0 {
		t.Error("waking up was taken for a stall")
	}
}

func TestOneCardInTenMinutes(t *testing.T) {
	r := newRig(t)
	stall := func() {
		r.flowing(30)
		r.waiting(3)
		r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
		r.run(40)
		r.checks()
		r.env.set(func() { r.env.fail[CheckPath] = false })
		r.run(4)
	}
	stall()
	if r.m.State().Last == nil {
		t.Fatal("no card for the first stall")
	}
	r.m.Dismiss()
	r.flowing(40)
	stall()
	if r.m.State().Last != nil {
		t.Error("a second card within ten minutes")
	}
	r.flowing(40)
	if n := len(r.m.Store().List()); n != 2 {
		t.Errorf("%d records, want both", n)
	}
	r.m.Configure(true, false)
	r.now = r.now.Add(5 * time.Second)
	r.flowing(700)
	stall()
	if r.m.State().Last != nil {
		t.Error("a card with the cards turned off")
	}
}

func TestVerdict(t *testing.T) {
	c := func(kind string, ok bool) Check { return Check{Kind: kind, OK: ok} }
	for _, tc := range []struct {
		name   string
		checks []Check
		want   string
	}{
		{"core silent", []Check{c(CheckCore, false), c(CheckDirect, false), c(CheckPath, false)}, VerdictCore},
		{"no network", []Check{c(CheckCore, true), c(CheckDirect, false), c(CheckNode, false), c(CheckPath, false)}, VerdictNet},
		{"node", []Check{c(CheckCore, true), c(CheckDirect, true), c(CheckNode, false), c(CheckOther, true), c(CheckPath, false)}, VerdictNode},
		{"over already", []Check{c(CheckCore, true), c(CheckDirect, true), c(CheckNode, true), c(CheckPath, true)}, VerdictUnknown},
		{"dns", []Check{c(CheckCore, true), c(CheckDirect, true), c(CheckNode, true), c(CheckDNS, false), c(CheckPath, false)}, VerdictDNS},
		{"tun", []Check{c(CheckCore, true), c(CheckDirect, true), c(CheckNode, true), c(CheckDNS, true), c(CheckPort, true), c(CheckPath, false)}, VerdictTun},
		{"stuck", []Check{c(CheckCore, true), c(CheckDirect, true), c(CheckNode, true), c(CheckPort, false), c(CheckPath, false)}, VerdictStuck},
		{"node not checked", []Check{c(CheckCore, true), c(CheckDirect, true), {Kind: CheckNode, Skip: true}, c(CheckPath, false)}, VerdictUnknown},
	} {
		if got := Verdict(tc.checks); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestTracker(t *testing.T) {
	var tr tracker
	t0 := time.Unix(1000, 0)
	conns := []Conn{
		{ID: "old", Up: 10, Down: 50, Start: t0.Add(-time.Hour), Proxy: true, TCP: true},
		{ID: "direct", Up: 10, Start: t0.Add(-time.Hour), TCP: true},
		{ID: "udp", Up: 10, Start: t0.Add(-time.Hour), Proxy: true},
		{ID: "young", Up: 10, Start: t0.Add(-2 * time.Second), Proxy: true, TCP: true},
		{ID: "stuck", Up: 10, Start: t0.Add(-20 * time.Second), Proxy: true, TCP: true},
		{ID: "dialing", Start: t0.Add(-9 * time.Second), Proxy: true, TCP: true}, // nothing sent yet: its way to the node hangs
	}
	if p, f := tr.feed(conns, t0, 8*time.Second); p != 2 || f {
		t.Errorf("first look: %d waiting, flowing %v", p, f)
	}
	conns[0].Down = 60
	if p, f := tr.feed(conns, t0.Add(4*time.Second), 8*time.Second); p != 2 || !f {
		t.Errorf("second look: %d waiting, flowing %v", p, f)
	}
	if p, f := tr.feed(conns, t0.Add(8*time.Second), 8*time.Second); p != 3 || f {
		t.Errorf("third look: %d waiting, flowing %v", p, f)
	}
}

func TestMaskHosts(t *testing.T) {
	for in, want := range map[string]string{
		"connection to www.example.com:443":             "connection to ●●●.com:443",
		"dial tcp 203.0.113.7:443: i/o timeout":         "dial tcp ●●●:443: i/o timeout",
		"listening on 127.0.0.1:2080":                   "listening on 127.0.0.1:2080",
		"*net.OpError at outbound.go:142 in sing-box":   "*net.OpError at outbound.go:142 in sing-box",
		"lookup api.some-site.co.uk: no such host":      "lookup ●●●.uk: no such host",
		"router: found process path: C:\\app\\game.exe": "router: found process path: C:\\app\\game.exe",
	} {
		if got := MaskHosts(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

func TestStorePrune(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	for i := 0; i < 25; i++ {
		at := now.Add(-time.Duration(i) * 9 * time.Hour)
		if err := s.Save(&Record{ID: at.Format("20060102-150405"), Start: at.Unix()}, nil); err != nil {
			t.Fatal(err)
		}
	}
	s.SaveSnapshot(now.Format("20060102-150405"), "x")
	s.Prune(20, 7*24*time.Hour, now)
	list := s.List()
	if len(list) != 19 { // 7 days of 9 hours: 0 … 18
		t.Errorf("%d records kept", len(list))
	}
	if list[0].Start != now.Unix() {
		t.Error("the newest is not first")
	}
	if _, err := s.Load("../../secret"); err == nil {
		t.Error("an id that is a path was read")
	}
	s.Clear()
	if len(s.List()) != 0 {
		t.Error("records left after Clear")
	}
	if _, err := s.Snapshot(now.Format("20060102-150405")); err == nil {
		t.Error("a snapshot left after Clear")
	}
}
