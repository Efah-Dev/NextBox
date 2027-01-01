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
	errs    map[string]error         // what a check answers instead (ErrOneSession)
	hold    map[string]chan struct{} // a check of this kind waits until the channel is closed
	ms      map[string]int           // how long a check takes (40 ms when not said)
	onCheck func(kind string)        // before a check is answered (the mutex is held)
	network string
	states  []State
	said    []string
	asked   []string
	// Reset: how often it was asked, what it then does (the mutex is held), what it answers
	resets      int
	onReset     func()
	resetErr    error
	resetAlls   int // the second try: every proxied connection
	onResetAll  func()
	resetAllErr error
	scopes      []ResetScope // what was asked for, in order
	udp         bool         // the node is carried over UDP
	snapErr     error
}

func (e *fakeEnv) Conns(context.Context) ([]Conn, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]Conn(nil), e.conns...), e.connErr
}

func (e *fakeEnv) Check(_ context.Context, kind string) (int, error) {
	e.mu.Lock()
	held := e.hold[kind]
	e.mu.Unlock()
	if held != nil {
		<-held
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked = append(e.asked, kind)
	if e.onCheck != nil {
		e.onCheck(kind)
	}
	if err := e.errs[kind]; err != nil {
		return 0, err
	}
	if e.skip[kind] {
		return 0, ErrSkip
	}
	if e.fail[kind] {
		return 0, errors.New("dial tcp 203.0.113.7:443: i/o timeout")
	}
	if ms := e.ms[kind]; ms > 0 {
		return ms, nil
	}
	return 40, nil
}

func (e *fakeEnv) Info() Info {
	e.mu.Lock()
	defer e.mu.Unlock()
	return Info{App: "3.0.0", Core: "NextBox-core 1.0.0", OS: "Windows 11", Mode: "TUN 模式", Route: "规则分流", NodeType: "VLESS Reality", NodeName: "My Secret Airport 01", UDP: e.udp}
}
func (e *fakeEnv) Network() string { e.mu.Lock(); defer e.mu.Unlock(); return e.network }
func (e *fakeEnv) Snapshot(context.Context) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.snapErr != nil {
		return "", e.snapErr
	}
	return "goroutine 1 [select]:\nmain.main()", nil
}
func (e *fakeEnv) Reset(_ context.Context, scope ResetScope) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.scopes = append(e.scopes, scope)
	if scope == ResetProxied {
		e.resetAlls++
		if e.onResetAll != nil {
			e.onResetAll()
		}
		return e.resetAllErr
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
	// the checks run beside the test and ask for the time
	clock sync.Mutex
}

func newRig(t *testing.T) *rig {
	t.Helper()
	env := &fakeEnv{fail: map[string]bool{}, skip: map[string]bool{CheckDNS: true, CheckPort: true}, network: "eth=10.0.0.2"}
	r := &rig{t: t, env: env, now: time.Date(2026, 12, 20, 21, 13, 0, 0, time.Local)}
	r.m = New(env, t.TempDir(), Defaults())
	r.m.Clock = func() time.Time { r.clock.Lock(); defer r.clock.Unlock(); return r.now }
	r.m.Connected(true)
	// (the checks write the record while they run: they are done before the directory goes)
	t.Cleanup(r.m.bg.Wait)
	return r
}

// run lets seconds pass, one tick each.
func (r *rig) run(seconds int) {
	for i := 0; i < seconds; i++ {
		r.clock.Lock()
		r.now = r.now.Add(time.Second)
		r.clock.Unlock()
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

// The node answers a connection of its own, the running core gets nowhere:
// its connections to the node went dead (one shared connection carries every
// request with it, the record of 2026-12-26). The core is told to drop them,
// once, and the next probe through it works again. That is the node's line,
// not the program: the record says so and asks for no report.
func TestDeadConnectionsAreReset(t *testing.T) {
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
	if rec.Verdict != VerdictConn || !rec.Reset || !rec.Snapshot || rec.Text != Explain(VerdictConn, nil, true) || rec.Reportable() {
		t.Errorf("record: verdict %q, reset %v, snapshot %v, text %q", rec.Verdict, rec.Reset, rec.Snapshot, rec.Text)
	}
	if Ours(rec.Verdict) || Reportable(rec.Verdict) {
		t.Errorf("connections that went dead are held against the program")
	}
	if _, body := Report(rec, false); !strings.Contains(body, "已自动重新连接") || strings.Contains(body, "反馈给我们") {
		t.Errorf("the report of connections that went dead:\n%s", body)
	}
}

// Dropping the connections through the node was not enough (a session the
// node's client keeps to itself): after two more probes everything is
// dropped, once. Still the node's line.
func TestDeadConnectionsSecondReset(t *testing.T) {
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
	s := r.m.State()
	if s.Now != nil || s.Last == nil {
		t.Fatalf("no recovery after the second reset: %+v", s)
	}
	if s.Last.Verdict != VerdictConn {
		t.Errorf("verdict %q after a recovery by the second reset", s.Last.Verdict)
	}
}

// settle lets time pass until the verdict is want (the resets and the last
// check run beside the ticks).
func (r *rig) settle(want string) *Brief {
	r.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if now := r.m.State().Now; now != nil && now.Verdict == want {
			return now
		}
		r.run(3)
		time.Sleep(20 * time.Millisecond)
	}
	r.t.Fatalf("the verdict did not become %q: %+v; said: %v", want, r.m.State().Now, r.env.said)
	return nil
}

// Only when both resets did not help and the node still answers a
// connection of its own is it the running core that cannot get through:
// then, and only then, the record asks to be sent to us.
func TestCoreStuckAfterResets(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true })
	// (until it is declared, and no further: the resets and the last check follow by themselves)
	for i := 0; i < 40 && r.m.State().Now == nil; i++ {
		r.run(1)
	}
	r.checks()
	if now := r.m.State().Now; now == nil || now.Verdict != VerdictConn {
		t.Fatalf("before the resets were tried: %+v", now)
	}
	now := r.settle(VerdictStuck)
	r.env.mu.Lock()
	first, second := r.env.resets, r.env.resetAlls
	r.env.mu.Unlock()
	if first != 1 || second != 1 {
		t.Fatalf("resets before the core was blamed: %d and %d", first, second)
	}
	if !Ours(now.Verdict) || !Reportable(now.Verdict) || !strings.Contains(now.Text, "反馈给我们") {
		t.Errorf("a stuck core: %+v", now)
	}
	// the user connects again: that is how a stuck core ends
	r.m.Connected(false)
	r.run(2)
	r.m.Connected(true)
	r.env.set(func() { r.env.fail[CheckPath] = false })
	r.flowing(40)
	rec, err := r.m.Store().Load(now.ID)
	if err != nil {
		t.Fatal(err)
	}
	again := false
	for _, c := range rec.Checks {
		again = again || (c.Kind == CheckAgain && c.OK)
	}
	if rec.Verdict != VerdictStuck || !again || !rec.Snapshot {
		t.Errorf("record: verdict %q, checks %+v, snapshot %v", rec.Verdict, rec.Checks, rec.Snapshot)
	}
}

// A core that is through again by itself was not stuck: its connections took
// long to come back. The record says the connection, and asks for nothing.
func TestStuckThatEndsByItself(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true })
	for i := 0; i < 40 && r.m.State().Now == nil; i++ {
		r.run(1)
	}
	r.checks()
	now := r.settle(VerdictStuck)
	r.env.set(func() { r.env.fail[CheckPath] = false })
	r.run(4)
	r.flowing(40)
	rec, err := r.m.Store().Load(now.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Verdict != VerdictConn || rec.EndedBy != "" || strings.Contains(rec.Text, "反馈给我们") {
		t.Errorf("record: verdict %q, ended by %q, text %q", rec.Verdict, rec.EndedBy, rec.Text)
	}
}

// The node comes back between the last probe that failed and the check after
// the resets. Asked after the node, the way works too: nothing is held
// against the core, and the next probe ends the stall.
func TestNodeBackBeforeTheLastCheck(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() {
		r.env.fail[CheckPath] = true
		// (the second time the node is asked is the check after the resets)
		asked := 0
		r.env.onCheck = func(kind string) {
			if kind == CheckNode {
				if asked++; asked == 2 {
					r.env.fail[CheckPath] = false
				}
			}
		}
	})
	for i := 0; i < 40 && r.m.State().Now == nil; i++ {
		r.run(1)
	}
	r.checks()
	deadline := time.Now().Add(5 * time.Second)
	for r.m.State().Now != nil && time.Now().Before(deadline) {
		if v := r.m.State().Now.Verdict; v == VerdictStuck {
			t.Fatalf("a node that came back was held against the core; said: %v", r.env.said)
		}
		r.run(3)
		time.Sleep(20 * time.Millisecond)
	}
	s := r.m.State()
	if s.Now != nil || s.Last == nil || s.Last.Verdict != VerdictConn {
		t.Fatalf("after the node came back: %+v; said: %v", s, r.env.said)
	}
}

// What was done about one stall does not carry over to the next suspicion:
// after connections were dropped once and that cured it, a later probe that
// fails twice and then answers drops nothing and asks the node nothing.
func TestResetsDoNotCarryOver(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() {
		r.env.fail[CheckPath] = true
		r.env.onReset = func() { r.env.fail[CheckPath] = false }
	})
	r.run(40)
	r.checks()
	r.run(6)
	if s := r.m.State(); s.Now != nil || s.Last == nil {
		t.Fatalf("the first stall did not end: %+v", s)
	}
	r.flowing(90)
	// a second suspicion: two probes fail, the third answers
	r.waiting(3)
	fails := 0
	r.env.set(func() {
		r.env.onReset = nil
		r.env.fail[CheckPath] = true
		r.env.onCheck = func(kind string) {
			if kind == CheckPath {
				if fails++; fails > 2 {
					r.env.fail[CheckPath] = false
				}
			}
		}
	})
	r.run(30)
	time.Sleep(50 * time.Millisecond)
	r.env.mu.Lock()
	first, all, asked := r.env.resets, r.env.resetAlls, strings.Join(r.env.asked, " ")
	r.env.mu.Unlock()
	if first != 1 || all != 0 {
		t.Errorf("a suspicion that was none dropped connections: %d and %d times; said: %v", first, all, r.env.said)
	}
	if n := strings.Count(asked, CheckNode); n != 1 {
		t.Errorf("the node was asked %d times", n)
	}
	if len(r.m.Store().List()) != 1 {
		t.Errorf("%d records", len(r.m.Store().List()))
	}
}

// The monitor's own request is not the user's traffic: a probe that got its
// first bytes and then timed out does not end a stall.
func TestOwnRequestsDoNotCount(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	r.run(9)
	r.env.set(func() {
		r.env.conns = append(r.env.conns, Conn{ID: "probe", Up: 300, Down: 1200, Start: r.now, Proxy: true, Probe: true, TCP: true})
	})
	r.run(40)
	r.checks()
	if now := r.m.State().Now; now == nil || now.Verdict != VerdictNode {
		t.Fatalf("the probe's own connection ended the stall: %+v; said: %v", r.m.State(), r.env.said)
	}
}

// The node answered once and is gone again when it is asked after the
// resets: a node that comes and goes, not the core.
func TestNodeComesAndGoes(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() {
		r.env.fail[CheckPath] = true
		r.env.onResetAll = func() { r.env.fail[CheckNode] = true }
	})
	r.run(40)
	r.checks()
	now := r.settle(VerdictNode)
	if Ours(now.Verdict) || Reportable(now.Verdict) {
		t.Errorf("a node that comes and goes is held against the program: %+v", now)
	}
}

// A node that takes three seconds by a connection of its own does not answer
// a probe in time either: it is slow, and nothing is dropped for that.
func TestSlowNodeIsNotTheCore(t *testing.T) {
	r := newRig(t)
	r.env.ms = map[string]int{CheckNode: 3100}
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true })
	r.run(40)
	r.checks()
	now := r.m.State().Now
	if now == nil || now.Verdict != VerdictSlow || r.env.resets != 0 {
		t.Fatalf("state %+v, resets %d", now, r.env.resets)
	}
	if !strings.Contains(now.Text, "3.1") || Reportable(now.Verdict) {
		t.Errorf("a slow node: %+v", now)
	}
}

// The probes ask one address. When that address does not answer while new
// connections through the node get their answers, nothing is wrong with the
// way: no stall, before one is declared; and the end of one after.
func TestProbeAddressSilent(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true })
	r.run(9) // probing has begun
	r.env.set(func() {
		r.env.conns = append(r.env.conns, Conn{ID: "new", Up: 300, Down: 1200, Start: r.now, Proxy: true, TCP: true})
	})
	r.run(40)
	if s := r.m.State(); s.Now != nil || s.Last != nil || len(r.m.Store().List()) != 0 {
		t.Fatalf("a stall though new connections answered: %+v; said: %v", s, r.env.said)
	}

	r = newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	r.run(40)
	r.checks()
	if r.m.State().Now == nil {
		t.Fatalf("no stall; said: %v", r.env.said)
	}
	r.env.set(func() {
		r.env.conns = append(r.env.conns, Conn{ID: "new", Up: 300, Down: 1200, Start: r.now, Proxy: true, TCP: true})
	})
	r.run(5)
	if s := r.m.State(); s.Now != nil || s.Last == nil {
		t.Fatalf("the stall goes on though new connections answer: %+v", s)
	}
}

// A node that does not answer is no reason to drop anything; and a reset
// that fails leaves the record with the advice to connect again.
func TestResetOnlyForDeadConnections(t *testing.T) {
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
	if now == nil || now.Verdict != VerdictConn || r.env.resets != 1 {
		t.Fatalf("state %+v, resets %d", now, r.env.resets)
	}
	if now.Text != explain(VerdictConn, nil, told{snapshot: true, how: connLeft}) || !strings.Contains(now.Text, "重置没有成功") || !strings.Contains(now.Text, "重新连接可以恢复") {
		t.Errorf("text after a failed reset: %q", now.Text)
	}
}

// A record keeps the log around the stall: its beginning and its end, not
// the first and the last lines of a long one.
func TestCutLogs(t *testing.T) {
	t0 := time.Date(2026, 12, 29, 7, 33, 0, 0, time.Local)
	var lines []logLine
	add := func(at time.Time, text string) {
		lines = append(lines, logLine{at, at.Format("15:04:05") + " " + text})
	}
	for i := 0; i < 90; i++ { // a minute and a half before, a line a second and the noise of each connection
		at := t0.Add(time.Duration(i) * time.Second)
		add(at, "INFO outbound/tuic[x]: outbound connection to a.example.com:443")
		add(at, "DEBUG router: match[3] => sniff")
		add(at, "TRACE connection: connection upload closed")
		add(at, "INFO dns: exchanged A a.example.com. 300 IN A 203.0.113.7")
	}
	start := t0.Add(90 * time.Second)
	add(start, "WARN the stall begins here")
	for i := 1; i < 600; i++ { // ten minutes of it
		add(start.Add(time.Duration(i)*time.Second), "ERROR outbound/tuic[x]: context deadline exceeded")
	}
	add(start.Add(600*time.Second), "INFO [NextBox] recovered")
	if got := cutLogs(lines[:300], start, 400); len(got) != 300 {
		t.Errorf("a log that fits was cut to %d lines", len(got))
	}
	got := cutLogs(lines, start, 400)
	text := strings.Join(got, "\n")
	if len(got) > 404 || len(got) < 300 {
		t.Errorf("%d lines kept", len(got))
	}
	for _, want := range []string{"the stall begins here", "recovered", "省略", "outbound connection to a.example.com"} {
		if !strings.Contains(text, want) {
			t.Errorf("the cut log lacks %q", want)
		}
	}
	for _, not := range []string{"router: match", "TRACE", "IN A 203.0.113.7"} {
		if strings.Contains(text, not) {
			t.Errorf("the cut log keeps %q", not)
		}
	}
	// a stall near the end of what is kept: the room that is left goes to the time before it
	late := cutLogs(lines[:360+40], t0.Add(89*time.Second), 100)
	if len(late) < 95 || len(late) > 104 {
		t.Errorf("%d lines kept of a log that is mostly before the stall, with room for 100", len(late))
	}
	// what went wrong is never one of the lines left out
	for _, line := range []string{
		"ERROR inbound/mixed[mixed-in]: process connection from 127.0.0.1:50211: EOF",
		"WARN dns: DNS server dns-remote did not answer",
		"INFO outbound/tuic[x]: outbound connection to a.example.com:443",
	} {
		if logNoise(line) {
			t.Errorf("left out: %s", line)
		}
	}
	for _, line := range []string{"INFO inbound/tun[tun-in]: inbound connection from 172.19.0.1:44950", "DEBUG router: match[3] => sniff", "TRACE connection: connection upload closed"} {
		if !logNoise(line) {
			t.Errorf("kept: %s", line)
		}
	}
	// without the per-connection lines it fits: nothing else goes
	few := cutLogs(lines[:420], start, 400)
	if len(few) != 1+90+60 || strings.Contains(strings.Join(few, "\n"), "省略") {
		t.Errorf("%d lines of 420 kept", len(few))
	}
}

// A node that cannot be reached at all: the core gives every connection up
// after five seconds, so none of them ever grows old, and others take their
// place.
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
	r.m.Configure(true, false, true)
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
		{"over already", []Check{c(CheckCore, true), c(CheckDirect, true), c(CheckNode, true), c(CheckPath, true)}, VerdictBlip},
		{"slow node", []Check{c(CheckCore, true), c(CheckDirect, true), {Kind: CheckNode, OK: true, Ms: 2600}, c(CheckPath, false)}, VerdictSlow},
		{"path not asked", []Check{c(CheckCore, true), c(CheckDirect, true), c(CheckNode, true), {Kind: CheckPath, Skip: true}}, VerdictUnknown},
		{"dns", []Check{c(CheckCore, true), c(CheckDirect, true), c(CheckNode, true), c(CheckDNS, false), c(CheckPath, false)}, VerdictDNS},
		{"tun", []Check{c(CheckCore, true), c(CheckDirect, true), c(CheckNode, true), c(CheckDNS, true), c(CheckPort, true), c(CheckPath, false)}, VerdictTun},
		{"connections gone dead", []Check{c(CheckCore, true), c(CheckDirect, true), c(CheckNode, true), c(CheckPort, false), c(CheckPath, false)}, VerdictConn},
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
