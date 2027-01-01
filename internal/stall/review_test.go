package stall

// What the review of 3.1.1 found (NB-43 … NB-57, NB-66), each as a scenario.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (e *fakeEnv) count(kind string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, k := range e.asked {
		if k == kind {
			n++
		}
	}
	return n
}

func (e *fakeEnv) saidAll() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.said, " | ")
}

func (e *fakeEnv) resetCounts() (node, all int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.resets, e.resetAlls
}

// declared lets time pass until a stall is declared.
func (r *rig) declared() *Brief {
	r.t.Helper()
	for i := 0; i < 60 && r.m.State().Now == nil; i++ {
		r.run(1)
	}
	now := r.m.State().Now
	if now == nil {
		r.t.Fatalf("no stall; said: %s", r.env.saidAll())
	}
	return now
}

func marks(rec *Record) string {
	var b []byte
	for _, p := range rec.Probes {
		b = append(b, "x+."[p.S%3])
	}
	return string(b)
}

func noteTexts(rec *Record) string {
	var out []string
	for _, n := range rec.Notes {
		out = append(out, n.Text)
	}
	return strings.Join(out, " | ")
}

// ---------------------------------------------------------------- NB-45

// A probe or two have failed, and then the user switches to another node, or
// the device moves to another network: what failed was the old way. The new
// one gets its grace time, is not declared stalled on the old failures, and
// none of its connections is dropped.
func TestSwitchDropsSuspicion(t *testing.T) {
	for _, tc := range []struct {
		name          string
		fails         int
		calm, network bool
	}{
		{"one failure, node and network", 1, true, true},
		{"two failures, node and network", 2, true, true},
		{"one failure, node", 1, true, false},
		{"two failures, network", 2, false, true},
	} {
		r := newRig(t)
		r.flowing(30)
		r.waiting(3)
		r.env.set(func() { r.env.fail[CheckPath] = true })
		for i := 0; i < 40 && r.m.fails < tc.fails; i++ {
			r.run(1)
		}
		if r.m.fails != tc.fails || r.m.declared {
			t.Fatalf("%s: setup: %d failures, declared %v", tc.name, r.m.fails, r.m.declared)
		}
		if tc.network {
			r.env.set(func() { r.env.network = "wlan=192.168.1.5" })
		}
		if tc.calm {
			r.m.Calm("切换了节点")
		}
		asked := r.env.count(CheckPath)
		// the grace time: nothing is asked, nothing is declared
		r.run(int(r.m.tune.Grace/time.Second) - 1)
		if r.m.State().Now != nil || r.env.count(CheckPath) != asked {
			t.Errorf("%s: within the grace time after the switch: stall %v, %d more probes; said: %s", tc.name, r.m.State().Now != nil, r.env.count(CheckPath)-asked, r.env.saidAll())
		}
		if node, all := r.env.resetCounts(); node+all != 0 {
			t.Errorf("%s: %d resets of the new way's connections", tc.name, node+all)
		}
		if n := len(r.m.Store().List()); n != 0 {
			t.Errorf("%s: %d records of a suspicion", tc.name, n)
		}
		// and a way that is really dead is still found, from nothing
		r.run(40)
		r.checks()
		if r.m.State().Now == nil {
			t.Errorf("%s: the new way is dead and was not found; said: %s", tc.name, r.env.saidAll())
		}
	}
}

// A stall is going on, and the node or the network changes: the stall ends
// there, and its record says with what.
func TestSwitchEndsStall(t *testing.T) {
	for _, network := range []bool{false, true} {
		r := newRig(t)
		r.flowing(30)
		r.waiting(3)
		r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
		now := r.declared()
		r.checks()
		want := "切换了节点"
		if network {
			want = "网络发生了变化"
			r.env.set(func() { r.env.network = "wlan=192.168.1.5" })
		} else {
			r.m.Calm(want)
		}
		r.run(1)
		if r.m.State().Now != nil {
			t.Fatalf("%s: the stall goes on", want)
		}
		rec, err := r.m.Store().Load(now.ID)
		if err != nil {
			t.Fatal(err)
		}
		if rec.End == 0 || rec.EndedBy != want || rec.Verdict != VerdictNode {
			t.Errorf("%s: record: end %d, ended by %q, verdict %q", want, rec.End, rec.EndedBy, rec.Verdict)
		}
		asked := r.env.count(CheckPath)
		r.run(int(r.m.tune.Grace/time.Second) - 2)
		if r.env.count(CheckPath) != asked {
			t.Errorf("%s: probed within the grace time", want)
		}
	}
}

// The checks of a stall are on their way when the node is switched. What they
// find is about the node that runs now: nothing is reset for it and no
// verdict is written from it.
func TestStaleChecksDoNothing(t *testing.T) {
	r := newRig(t)
	gate := make(chan struct{})
	r.env.hold = map[string]chan struct{}{CheckNode: gate}
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true }) // the node is fine: dead connections, a reset
	now := r.declared()
	r.m.Calm("切换了节点")
	r.run(1)
	close(gate)
	r.m.bg.Wait()
	if node, all := r.env.resetCounts(); node+all != 0 {
		t.Fatalf("checks begun before the switch reset the new node's connections: %d and %d", node, all)
	}
	rec, err := r.m.Store().Load(now.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Verdict != VerdictUnknown || !rec.NoReport || rec.Reportable() || rec.EndedBy != "切换了节点" || rec.Reset {
		t.Errorf("record: verdict %q, no report %v, ended by %q, reset %v, text %q", rec.Verdict, rec.NoReport, rec.EndedBy, rec.Reset, rec.Text)
	}
	if !strings.Contains(rec.Text, "还没来得及判断") {
		t.Errorf("text %q", rec.Text)
	}
}

// The same for the second reset and for the check after the resets.
func TestStaleResetAndConfirm(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true })
	r.declared()
	r.checks()
	r.m.mu.Lock()
	rec, gen := r.m.cur, r.m.gen
	r.m.resetStage = 2
	r.m.mu.Unlock()
	r.m.bg.Add(1)
	r.m.resetAll(rec, gen-1, r.now)
	if _, all := r.env.resetCounts(); all != 0 {
		t.Fatal("a second reset of an earlier generation was done")
	}
	r.m.mu.Lock()
	r.m.resetStage = 3
	r.m.mu.Unlock()
	r.m.bg.Add(1)
	r.m.confirm(rec, make(chan struct{}), gen-1, r.now)
	if v := r.m.State().Now.Verdict; v != VerdictConn {
		t.Fatalf("a check of an earlier generation wrote the verdict %q", v)
	}
}

// ---------------------------------------------------------------- NB-46

// The second reset fails. It was not done, so the probes that go on failing
// prove nothing about the core: the record stays with the connection, says
// that the reset did not succeed, and the node is not asked again.
func TestSecondResetFails(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true; r.env.resetAllErr = errors.New("HTTP 500") })
	now := r.declared()
	r.checks()
	for i := 0; i < 20; i++ {
		r.run(3)
		time.Sleep(10 * time.Millisecond)
		if s := r.m.State().Now; s == nil || s.Verdict != VerdictConn {
			t.Fatalf("after a second reset that failed: %+v; said: %s", s, r.env.saidAll())
		}
	}
	r.m.bg.Wait()
	if node, all := r.env.resetCounts(); node != 1 || all != 1 {
		t.Fatalf("resets: %d and %d", node, all)
	}
	if n := r.env.count(CheckNode); n != 1 {
		t.Errorf("the node was asked %d times: the check after the resets ran though one of them failed", n)
	}
	rec, err := r.m.Store().Load(now.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Verdict != VerdictConn || rec.Reportable() || !strings.Contains(rec.Text, "重置没有成功") || !strings.Contains(noteTexts(rec), "重置没有成功") {
		t.Errorf("record: verdict %q, text %q, notes %q", rec.Verdict, rec.Text, noteTexts(rec))
	}
}

// ---------------------------------------------------------------- NB-47

// Automatic recovery switched off: the monitor records and judges, and no
// connection is ever dropped. The record says that they were left alone.
func TestRecoveryOff(t *testing.T) {
	r := newRig(t)
	r.m.Configure(true, true, false)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true })
	now := r.declared()
	r.checks()
	for i := 0; i < 20; i++ {
		r.run(3)
	}
	r.m.bg.Wait()
	if node, all := r.env.resetCounts(); node+all != 0 {
		t.Fatalf("connections were reset with the recovery switched off: %d and %d", node, all)
	}
	s := r.m.State().Now
	if s == nil || s.Verdict != VerdictConn || !strings.Contains(s.Text, "自动恢复关着") || !strings.Contains(s.Text, "重新连接可以恢复") {
		t.Fatalf("state: %+v", s)
	}
	rec, _ := r.m.Store().Load(now.ID)
	if rec.Reset || rec.Reportable() {
		t.Errorf("record: reset %v, reportable %v", rec.Reset, rec.Reportable())
	}
}

// The card on the home page has no say in it: with the cards off the
// connections are still reset (that switch once read as "only record").
// First the node's, then every proxied one: never more.
func TestResetScopes(t *testing.T) {
	r := newRig(t)
	r.m.Configure(true, false, true)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true })
	r.declared()
	r.checks()
	r.settle(VerdictStuck)
	r.env.mu.Lock()
	scopes := append([]ResetScope(nil), r.env.scopes...)
	r.env.mu.Unlock()
	if len(scopes) != 2 || scopes[0] != ResetNode || scopes[1] != ResetProxied {
		t.Fatalf("resets asked for: %v, want the node's, then the proxied ones", scopes)
	}
	if !strings.Contains(r.env.saidAll(), "已重置当前节点的连接") || !strings.Contains(r.env.saidAll(), "已重置全部代理连接") {
		t.Errorf("said: %s", r.env.saidAll())
	}
}

// ---------------------------------------------------------------- NB-48

// A probe that could not be made is not an answer. A stall stays open over
// it, and a suspicion goes back to being watched without the quiet time
// growing.
func TestSkippedProbeIsNoAnswer(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	now := r.declared()
	r.checks()
	r.env.set(func() { r.env.skip[CheckPath] = true })
	r.run(40)
	if s := r.m.State(); s.Now == nil || s.Last != nil {
		t.Fatalf("a probe that was not made ended the stall: %+v; said: %s", s, r.env.saidAll())
	}
	// a real answer ends it; in the tail a skip is drawn as not measured
	r.env.set(func() { r.env.skip[CheckPath] = false; r.env.fail[CheckPath] = false })
	r.run(4)
	if s := r.m.State(); s.Now != nil || s.Last == nil {
		t.Fatalf("no recovery: %+v", s)
	}
	r.env.set(func() { r.env.skip[CheckPath] = true })
	r.run(40)
	rec, err := r.m.Store().Load(now.ID)
	if err != nil {
		t.Fatal(err)
	}
	line := marks(rec)
	end := strings.LastIndexByte(line, '+')
	if !strings.Contains(line[:end], ".") || strings.Contains(line[end:], "x") || !strings.HasSuffix(line, ".") {
		t.Errorf("time line %s: skipped probes are drawn as answers or as failures", line)
	}

	// a suspicion
	r = newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.skip[CheckPath] = true })
	r.run(40)
	if r.m.State().Now != nil || len(r.m.Store().List()) != 0 {
		t.Fatal("a stall from probes that were not made")
	}
	if n := r.env.count(CheckPath); n != 1 {
		t.Errorf("%d probes in 40 s", n)
	}
	if r.m.quietFor != r.m.tune.Quiet {
		t.Errorf("the quiet time grew to %v after a probe that told nothing", r.m.quietFor)
	}
}

// ---------------------------------------------------------------- NB-43

// A node carried over UDP that does not answer: the server may be down, or
// the network drops UDP. Both are said; for other nodes only the first.
func TestUDPNodeWording(t *testing.T) {
	for _, udp := range []bool{true, false} {
		r := newRig(t)
		r.env.udp = udp
		r.flowing(30)
		r.waiting(3)
		r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
		r.declared()
		r.checks()
		now := r.m.State().Now
		if now.Verdict != VerdictNode || strings.Contains(now.Text, "UDP") != udp {
			t.Errorf("udp %v: verdict %q, text %q", udp, now.Verdict, now.Text)
		}
	}
	for _, tc := range []struct {
		kind string
		ob   map[string]any
		want bool
	}{
		{"hysteria2", nil, true},
		{"tuic", nil, true},
		{"wireguard", nil, true},
		{"vless", map[string]any{"transport": map[string]any{"type": "quic"}}, true},
		{"vless", map[string]any{"transport": map[string]any{"type": "ws"}}, false},
		{"naive", map[string]any{"quic": true}, true},
		{"naive", map[string]any{}, false},
		{"masque-client", map[string]any{}, true},
		{"masque-client", map[string]any{"version": float64(2)}, false},
		{"trojan", nil, false},
	} {
		if got := NodeUDP(tc.kind, tc.ob); got != tc.want {
			t.Errorf("NodeUDP(%s, %v) = %v", tc.kind, tc.ob, got)
		}
	}
}

// ---------------------------------------------------------------- NB-53

// The node takes one session a login and is not asked by a connection of our
// own. Then nothing tells the node from the core: the cause is unknown, the
// record says why, nothing is reset, and it is not one to send to us.
func TestOneSessionNodeIsUnknown(t *testing.T) {
	r := newRig(t)
	r.env.errs = map[string]error{CheckNode: ErrOneSession}
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true })
	now := r.declared()
	r.checks()
	s := r.m.State().Now
	if s.Verdict != VerdictUnknown || !s.NoReport || !strings.Contains(s.Text, "没法单独再测") {
		t.Fatalf("state: %+v", s)
	}
	r.run(30)
	r.m.bg.Wait()
	if node, all := r.env.resetCounts(); node+all != 0 {
		t.Errorf("resets: %d and %d", node, all)
	}
	rec, _ := r.m.Store().Load(now.ID)
	if rec.Reportable() || !Reportable(rec.Verdict) {
		t.Errorf("record: reportable %v (verdict %q)", rec.Reportable(), rec.Verdict)
	}
	for _, c := range rec.Checks {
		if c.Kind == CheckNode {
			t.Errorf("a row for a check that was not made: %+v", c)
		}
	}
}

// ---------------------------------------------------------------- NB-56

// The control interface did not answer while the traffic passes again: that
// is not a dead core. And a core that is only busy answers the second time.
func TestCoreSilentButPathWorks(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() {
		r.env.fail[CheckPath], r.env.fail[CheckCore] = true, true
		// by the time the way is asked after the other checks, it works again
		r.env.onCheck = func(kind string) {
			if kind == CheckDirect {
				r.env.fail[CheckPath] = false
			}
		}
	})
	now := r.declared()
	r.checks()
	rec, err := r.m.Store().Load(now.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Verdict != VerdictBlip || Ours(rec.Verdict) || rec.Reportable() || !strings.Contains(rec.Text, "控制接口当时没有回应") {
		t.Fatalf("record: verdict %q, text %q", rec.Verdict, rec.Text)
	}
	row := false
	for _, c := range rec.Checks {
		row = row || (c.Kind == CheckCore && !c.OK)
	}
	if !row {
		t.Errorf("the row of the control interface is gone: %+v", rec.Checks)
	}
	if n := r.env.count(CheckCore); n != 2 {
		t.Errorf("the control interface was asked %d times, want twice", n)
	}

	// busy once, then it answers: the way is dead, the node fine, so it is the connections
	r = newRig(t)
	r.flowing(30)
	r.waiting(3)
	asked := 0
	r.env.set(func() {
		r.env.fail[CheckPath], r.env.fail[CheckCore] = true, true
		r.env.onCheck = func(kind string) {
			if kind == CheckCore {
				if asked++; asked == 2 {
					r.env.fail[CheckCore] = false
				}
			}
		}
	})
	r.declared()
	r.checks()
	if v := r.m.State().Now.Verdict; v != VerdictConn {
		t.Errorf("a core that answered the second time: verdict %q", v)
	}
}

// ---------------------------------------------------------------- NB-54, NB-66

// The record is on disk from the moment the stall is declared, whole each
// time it is written. A stall the program does not outlive is found by the
// next start and shown as interrupted.
func TestRecordSavedAsItGoes(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.m.Log("21:13:31 INFO before the stall")
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true; r.env.snapErr = ErrNoSnapshot })
	now := r.declared()
	list := r.m.Store().List()
	if len(list) != 1 || list[0].ID != now.ID || list[0].End != 0 {
		t.Fatalf("right after the stall was declared: %+v", list)
	}
	r.checks()
	rec, err := r.m.Store().Load(now.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Verdict != VerdictConn || len(rec.Checks) == 0 || len(rec.Logs) == 0 || !rec.Reset || !strings.Contains(noteTexts(rec), "已重置当前节点的连接") {
		t.Errorf("after the checks: verdict %q, %d checks, %d log lines, reset %v, notes %q", rec.Verdict, len(rec.Checks), len(rec.Logs), rec.Reset, noteTexts(rec))
	}
	// NB-66: no snapshot because the monitor was switched on after connecting
	if rec.Snapshot || !strings.Contains(noteTexts(rec), "没有快照：监控是连接后才打开的") {
		t.Errorf("snapshot %v, notes %q", rec.Snapshot, noteTexts(rec))
	}
	// it goes on; after the second reset it is written again, and now and then while it lasts
	r.settle(VerdictStuck)
	r.run(45)
	r.m.bg.Wait()
	rec, _ = r.m.Store().Load(now.ID)
	if rec.Verdict != VerdictStuck || rec.End != 0 || rec.Seconds < 30 || !strings.Contains(noteTexts(rec), "已重置全部代理连接") {
		t.Errorf("while it lasts: verdict %q, end %d, %d s, notes %q", rec.Verdict, rec.End, rec.Seconds, noteTexts(rec))
	}
	files, _ := os.ReadDir(r.m.Store().Dir)
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".tmp") {
			t.Errorf("left behind: %s", f.Name())
		}
	}
	// the program is gone; the next one finds the record
	next := New(r.env, r.m.Store().Dir, Defaults())
	list = next.Store().List()
	if len(list) != 1 || list[0].End == 0 || !list[0].Interrupted || list[0].EndedBy != "程序退出时还没恢复" || list[0].Verdict != VerdictStuck {
		t.Fatalf("after a restart: %+v", list)
	}
	if list[0].Seconds < 30 || list[0].Dur == "" {
		t.Errorf("an interrupted stall of %d s (%q)", list[0].Seconds, list[0].Dur)
	}

	// one that was interrupted before its checks were done
	s := &Store{Dir: t.TempDir()}
	s.Save(&Record{ID: "20261220-211300", Start: 1797772380, Seconds: 9, Probes: []Probe{{1797772392, ProbeFail}}}, nil)
	s.CloseInterrupted()
	rec, err = s.Load("20261220-211300")
	if err != nil {
		t.Fatal(err)
	}
	if !rec.Interrupted || rec.End != 1797772392 || rec.Seconds != 12 || rec.Verdict != VerdictUnknown || rec.Reportable() {
		t.Errorf("record: %+v", rec)
	}
}

// A record that cannot be written is said, not dropped in silence.
func TestSaveFailureIsLogged(t *testing.T) {
	r := newRig(t)
	blocked := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocked, []byte("x"), 0o600)
	r.m.store = &Store{Dir: filepath.Join(blocked, "stalls")} // a folder that cannot be made
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	r.declared()
	r.checks()
	if !strings.Contains(r.env.saidAll(), "断流记录没有存下") {
		t.Errorf("said: %s", r.env.saidAll())
	}
}

// The core's tasks of a record that is gone, or was never written, and what a
// writing that was cut short left behind, go with Prune and Clear.
func TestStoreSweepsOrphans(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	for _, clear := range []bool{false, true} {
		s := &Store{Dir: t.TempDir()}
		kept := now.Add(-time.Hour).Format("20060102-150405")
		s.Save(&Record{ID: kept, Start: now.Add(-time.Hour).Unix()}, nil)
		s.SaveSnapshot(kept, "x")
		s.SaveSnapshot("20261201-000000", "orphan")
		os.WriteFile(filepath.Join(s.Dir, "20261201-000000.json.tmp"), []byte("{"), 0o600)
		os.WriteFile(filepath.Join(s.Dir, "notes.txt"), []byte("not ours"), 0o600)
		if clear {
			s.Clear()
		} else {
			s.Prune(20, 7*24*time.Hour, now)
		}
		if _, err := s.Snapshot("20261201-000000"); err == nil {
			t.Errorf("clear %v: the snapshot of no record is still there", clear)
		}
		if _, err := os.Stat(filepath.Join(s.Dir, "20261201-000000.json.tmp")); err == nil {
			t.Errorf("clear %v: a half-written file is still there", clear)
		}
		if _, err := os.Stat(filepath.Join(s.Dir, "notes.txt")); err != nil {
			t.Errorf("clear %v: a file that is not a record's was removed", clear)
		}
		if _, err := s.Snapshot(kept); (err == nil) == clear {
			t.Errorf("clear %v: the snapshot of a record that is kept: %v", clear, err)
		}
	}
}

// ---------------------------------------------------------------- NB-55

// With the sites not to be kept, none is left: not in the errors of the
// checks either, no IPv6 address, and nothing after a link's question mark.
func TestReportHidesHosts(t *testing.T) {
	rec := &Record{
		ID: "20261220-211300", Start: 1797772380, End: 1797772410, Label: "节点无响应", Dur: "30 秒",
		Checks: []Check{
			{Kind: CheckDNS, Label: CheckName(CheckDNS), Result: "不通", Err: "lookup check.example.test: no such host"},
			{Kind: CheckPath, Label: CheckName(CheckPath), Result: "不通", Err: "dial tcp 198.51.100.9:443: i/o timeout"},
			{Kind: CheckNode, Label: CheckName(CheckNode), Result: "不通", Err: "dial tcp [2001:db8::1337]:443: connect: network is unreachable"},
		},
		Logs: []string{
			"21:13:05 INFO outbound connection to check.example.test:443",
			"21:13:06 ERROR dial tcp [2001:db8::1337]:443: i/o timeout",
			"21:13:07 ERROR dial tcp 198.51.100.9:443: i/o timeout",
			"21:13:08 INFO GET https://my.example.org/path?token=abc123",
		},
	}
	_, body := Report(rec, false)
	for _, s := range []string{"check.example.test", "2001:db8::1337", "198.51.100.9", "my.example.org", "token=abc123"} {
		if strings.Contains(body, s) {
			t.Errorf("%s is in the report", s)
		}
	}
	for _, s := range []string{"21:13:05", "21:13:08", "●●●.test", "[●●●]:443", "https://●●●.org/…"} {
		if !strings.Contains(body, s) {
			t.Errorf("%s is not in the report:\n%s", s, body)
		}
	}
	// the record itself is not changed by that, and gives everything when asked to
	if _, kept := Report(rec, true); !strings.Contains(kept, "check.example.test: no such host") || !strings.Contains(kept, "token=abc123") {
		t.Error("the sites were asked to stay")
	}
	rec.HideHosts()
	if strings.Contains(rec.Checks[0].Err, "example") || strings.Contains(rec.Logs[1], "2001") {
		t.Errorf("HideHosts: %q, %q", rec.Checks[0].Err, rec.Logs[1])
	}
}

func TestMaskHostsAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"dial tcp [2001:db8::1337]:443: i/o timeout":        "dial tcp [●●●]:443: i/o timeout",
		"20:41:02 INFO connected":                           "20:41:02 INFO connected",
		"20:41:02 ERROR read udp 2001:db8:0:1::5: refused":  "20:41:02 ERROR read udp ●●●: refused",
		"to fe80::1ff:fe23:4567:890a%eth0 failed":           "to ●●●%eth0 failed",
		"listening on [::1]:2080 and ::1":                   "listening on [::1]:2080 and ::1",
		"2001:db8:85a3:0:0:8a2e:370:7334 answered":          "●●● answered",
		"hardware address 00:1a:2b:3c:4d:5e":                "hardware address 00:1a:2b:3c:4d:5e",
		"GET https://a.example.com/sub?token=abc&flag=1 ok": "GET https://●●●.com/… ok",
		"socks5://user:secret@198.51.100.7:1080 refused":    "socks5://●●●:1080 refused",
		"took 12:30 and 1:2":                                "took 12:30 and 1:2",
	} {
		if got := MaskHosts(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

// ---------------------------------------------------------------- NB-57

// A probe has just answered (some site is down, not the way), and the quiet
// time began. Then the way really dies: other connections begin to wait.
// That ends the quiet time; once the stall was found a minute late.
func TestStallDuringQuietTime(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(2)
	for i := 0; i < 40 && r.env.count(CheckPath) == 0; i++ {
		r.run(1)
	}
	if left := r.m.quiet.Sub(r.now); left < 50*time.Second {
		t.Fatalf("setup: quiet for %v", left)
	}
	began := r.now
	r.env.set(func() {
		r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true
		for _, id := range []string{"n0", "n1", "n2"} {
			r.env.conns = append(r.env.conns, Conn{ID: id, Up: 517, Start: began, Proxy: true, TCP: true})
		}
	})
	now := r.declared()
	if late := r.now.Sub(began); late > 30*time.Second {
		t.Errorf("declared %v after it began", late)
	}
	if late := time.Unix(now.Start, 0).Sub(began); late > 12*time.Second {
		t.Errorf("the record begins %v after the stall did", late)
	}
}

// The same site, tried again and again over new connections, is still that
// site: the quiet time holds, and it is not probed every few seconds.
func TestQuietTimeHoldsForTheSameSite(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	for i := 0; i < 150; i++ {
		born := r.now.Add(-time.Duration(i%5) * time.Second)
		r.env.set(func() {
			r.env.conns = []Conn{
				{ID: "t" + born.Format("150405"), Up: 517, Start: born, Proxy: true, TCP: true, Dest: "dead.example.com:443"},
				{ID: "u" + born.Format("150405"), Up: 517, Start: born.Add(-2 * time.Second), Proxy: true, TCP: true, Dest: "dead.example.com:443"},
			}
		})
		r.run(1)
	}
	if n := r.env.count(CheckPath); n == 0 || n > 3 {
		t.Errorf("%d probes in two and a half minutes for one site that does not answer", n)
	}
	if r.m.State().Now != nil {
		t.Error("a site that does not answer was taken for a stall")
	}
}

// Recovered, and down again at once: the probes of the tail find it. The
// first record is closed and a new stall begins with them; once the tail
// only drew them, and the stall was found most of a minute later.
func TestDownAgainInTheTail(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	first := r.declared()
	r.checks()
	r.env.set(func() { r.env.fail[CheckPath] = false })
	for i := 0; i < 10 && r.m.State().Now != nil; i++ {
		r.run(1)
	}
	if r.m.State().Now != nil {
		t.Fatal("no recovery")
	}
	r.env.set(func() { r.env.fail[CheckPath] = true })
	began := r.now
	var second *Brief
	for i := 0; i < 60 && second == nil; i++ {
		r.run(1)
		second = r.m.State().Now
	}
	if second == nil {
		t.Fatalf("down again and not found within a minute; said: %s", r.env.saidAll())
	}
	if late := r.now.Sub(began); late > 20*time.Second {
		t.Errorf("declared again %v after it began", late)
	}
	if late := time.Unix(second.Start, 0).Sub(began); second.ID == first.ID || late > 8*time.Second {
		t.Errorf("the second record %s begins %v after the stall did (the first was %s)", second.ID, late, first.ID)
	}
	r.checks()
	old, err := r.m.Store().Load(first.ID)
	if err != nil || old.End == 0 || old.Verdict != VerdictNode {
		t.Errorf("the first record: %+v, %v", old, err)
	}
	if n := len(r.m.Store().List()); n != 2 {
		t.Errorf("%d records", n)
	}
	// one probe that fails in the tail and the next that answers: nothing
	r = newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	r.declared()
	r.checks()
	r.env.set(func() { r.env.fail[CheckPath] = false })
	for i := 0; i < 10 && r.m.State().Now != nil; i++ {
		r.run(1)
	}
	fails := 0
	r.env.set(func() {
		r.env.onCheck = func(kind string) {
			if kind == CheckPath {
				fails++
				r.env.fail[CheckPath] = fails == 1
			}
		}
	})
	r.flowing(60)
	if r.m.State().Now != nil || len(r.m.Store().List()) != 1 {
		t.Errorf("one failed probe in the tail made another stall; said: %s", r.env.saidAll())
	}
}

// ---------------------------------------------------------------- NB-50, NB-49

// Waiting is also: going on sending while nothing comes back, over two
// looks. UDP has no handshake to wait for, and a TCP connection may get
// stuck after its first bytes.
func TestTrackerSendingWithoutAnswer(t *testing.T) {
	var tr tracker
	t0 := time.Unix(1000, 0)
	look := func(i int, conns ...Conn) (int, bool) {
		return tr.feed(conns, t0.Add(time.Duration(i)*4*time.Second), 2*time.Second)
	}
	quic := func(up int64) Conn { return Conn{ID: "quic", Up: up, Start: t0, Proxy: true} }
	half := func(up int64) Conn { return Conn{ID: "half", Up: up, Down: 12, Start: t0, Proxy: true, TCP: true} }
	idle := Conn{ID: "idle", Up: 900, Down: 4000, Start: t0, Proxy: true, TCP: true}
	if p, _ := look(0, quic(1200), half(500), idle); p != 0 {
		t.Errorf("first look: %d waiting", p)
	}
	if p, _ := look(1, quic(2400), half(900), idle); p != 0 {
		t.Errorf("sent more once: %d waiting (a request and its answer may lie on either side of a look)", p)
	}
	if p, f := look(2, quic(3600), half(1300), idle); p != 2 || f {
		t.Errorf("sent more twice, nothing back: %d waiting, flowing %v", p, f)
	}
	if len(tr.waiting) != 2 {
		t.Errorf("waiting: %v", tr.waiting)
	}
	// silent for a look: not counted at that look, and not forgotten
	if p, _ := look(3, quic(3600), half(1300), idle); p != 0 {
		t.Errorf("nothing sent since the last look: %d waiting", p)
	}
	if p, _ := look(4, quic(4800), half(1300), idle); p != 1 {
		t.Errorf("sending again: %d waiting", p)
	}
	// an answer clears it
	q := quic(6000)
	q.Down = 800
	if p, f := look(5, q, half(1300), idle); p != 0 || !f {
		t.Errorf("answered: %d waiting, flowing %v", p, f)
	}
	q.Up = 7000
	if p, _ := look(6, q, half(1300), idle); p != 0 {
		t.Errorf("one look after an answer: %d waiting", p)
	}
}

// With nothing but such connections, and the way dead, it is found.
func TestStallOfSendingConnections(t *testing.T) {
	for _, tcp := range []bool{false, true} {
		r := newRig(t)
		r.flowing(30)
		from := r.now
		r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
		for i := 0; i < 60 && r.m.State().Now == nil; i++ {
			c := Conn{ID: "h", Up: int64(500 + 100*i), Start: from, Proxy: true, TCP: tcp}
			if tcp {
				c.Down = 12
			}
			r.env.set(func() { r.env.conns = []Conn{c} })
			r.run(1)
		}
		if r.m.State().Now == nil {
			t.Errorf("tcp %v: a connection that goes on sending and gets nothing back was not seen as waiting: %s", tcp, r.m.Debug())
		}
	}
}

// Nothing was ever received: no stall, nothing probed (a node that never
// worked is a bad node). The log says once that the monitor saw it.
func TestNeverWorkedIsSaid(t *testing.T) {
	for _, silent := range []bool{false, true} {
		r := newRig(t)
		if silent {
			r.env.set(func() { r.env.connErr = errors.New("context deadline exceeded") })
		} else {
			r.waiting(3)
		}
		r.env.set(func() { r.env.fail[CheckPath] = true })
		r.run(120)
		if len(r.env.asked) != 0 || r.m.State().Now != nil {
			t.Errorf("core silent %v: probed, or a stall", silent)
		}
		if n := strings.Count(r.env.saidAll(), "连接后还没有收到过数据"); n != 1 {
			t.Errorf("core silent %v: said %d times; said: %s", silent, n, r.env.saidAll())
		}
	}
}
