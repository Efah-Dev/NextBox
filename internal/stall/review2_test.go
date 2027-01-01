package stall

// What a second review found in the changes for NB-43 … NB-57: each as a
// scenario.

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"testing"
	"time"
)

// conn1 is one connection that waits, opened at born.
func conn1(id, dest string, born time.Time) []Conn {
	return []Conn{{ID: id, Up: 517, Start: born, Proxy: true, TCP: true, Dest: dest}}
}

// ---------------------------------------------------------------- 1

// The node, the connection or the network changes while a probe is on its
// way. That probe asked a way that is no more: it is not counted, no reset is
// made on its word and no stall declared.
func TestChangeDuringProbe(t *testing.T) {
	// the probe that would lead to the second reset
	for _, what := range []string{"node", "reconnect", "network"} {
		r := newRig(t)
		r.flowing(30)
		r.waiting(3)
		r.env.set(func() { r.env.fail[CheckPath] = true })
		r.declared()
		r.checks()
		if node, all := r.env.resetCounts(); node != 1 || all != 0 {
			t.Fatalf("%s: setup: resets %d and %d", what, node, all)
		}
		done := false
		r.env.set(func() {
			r.env.onCheck = func(kind string) {
				if kind != CheckPath || done {
					return
				}
				r.m.mu.Lock()
				stage, n := r.m.resetStage, r.m.failsAfterReset
				r.m.mu.Unlock()
				if stage != 1 || n != 1 {
					return
				}
				done = true // it happens while this probe is on its way
				switch what {
				case "node":
					r.m.Calm("切换了节点")
				case "reconnect":
					r.m.Connected(false)
					r.m.Connected(true)
				default:
					r.env.network = "wlan=192.168.9.9" // (the mutex is held)
				}
			}
		})
		for i := 0; i < 30 && !done; i++ {
			r.run(1)
		}
		if !done {
			t.Fatalf("%s: setup: the probe before the second reset was never made", what)
		}
		r.m.bg.Wait()
		r.run(2)
		r.m.bg.Wait()
		if _, all := r.env.resetCounts(); all != 0 {
			t.Errorf("%s: every proxied connection was reset after the change; said: %s", what, r.env.saidAll())
		}
	}

	// the third probe of a suspicion
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	n := 0
	r.env.set(func() {
		r.env.fail[CheckPath] = true
		r.env.onCheck = func(kind string) {
			if kind != CheckPath {
				return
			}
			if n++; n == 3 {
				r.m.Calm("切换了节点")
			}
			if n == 4 {
				r.env.fail[CheckPath] = false // the new node works
			}
		}
	})
	shown := false
	for i := 0; i < 40; i++ {
		r.run(1)
		shown = shown || r.m.State().Now != nil
	}
	r.m.bg.Wait()
	if shown || len(r.m.Store().List()) != 0 || r.env.count(CheckNode) != 0 {
		t.Errorf("a stall was declared for the new node on a probe of the old one: shown %v, %d records, %d node checks; said: %s",
			shown, len(r.m.Store().List()), r.env.count(CheckNode), r.env.saidAll())
	}

	// in the tail: a probe that fails across a switch is no failure of the new node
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
	r.env.set(func() {
		r.env.fail[CheckPath] = true
		r.env.onCheck = func(kind string) {
			if kind == CheckPath {
				r.m.Calm("切换了节点")
			}
		}
	})
	r.run(20)
	if strings.Contains(r.env.saidAll(), "恢复后又不通了") || r.m.State().Now != nil {
		t.Errorf("probes of the tail that failed across a switch began a new stall; said: %s", r.env.saidAll())
	}
}

// ---------------------------------------------------------------- 2

// The probe never answers through this node while traffic passes (both test
// addresses are out of its reach): a stall ends because new connections get
// their answers. Then the probe is no witness, and the tail only draws it:
// it must not make a new stall of every pause in the traffic.
func TestTailWithAProbeThatNeverAnswers(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(2)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	r.declared()
	r.checks()
	for i := 0; i < 600; i++ {
		if i%60 < 5 { // a page is opened once a minute: new connections that get their answers
			born := r.now
			r.env.set(func() {
				r.env.conns = []Conn{{ID: fmt.Sprintf("p%d", i), Up: 300, Down: 9000 + int64(i), Start: born, Proxy: true, TCP: true, Dest: "ok.example.com:443"}}
			})
		} else {
			r.env.set(func() { r.env.conns = nil })
		}
		r.run(1)
	}
	r.m.bg.Wait()
	if n, checks := len(r.m.Store().List()), r.env.count(CheckNode); n != 1 || checks != 1 {
		t.Errorf("%d records and %d runs of the checks in ten minutes, want one of each; said: %s", n, checks, r.env.saidAll())
	}
}

// And with a probe that can be believed, a failure of it in the tail is none
// while new connections get their answers.
func TestTailFailureWithTrafficPassing(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
	r.declared()
	r.checks()
	r.env.set(func() { r.env.fail[CheckPath] = false })
	for i := 0; i < 10 && r.m.State().Now != nil; i++ {
		r.run(1)
	}
	r.env.set(func() { r.env.fail[CheckPath] = true })
	for i := 0; i < 40; i++ {
		born := r.now
		r.env.set(func() {
			r.env.conns = []Conn{{ID: fmt.Sprintf("p%d", i), Up: 300, Down: 9000, Start: born, Proxy: true, TCP: true}}
		})
		r.run(1)
	}
	if r.m.State().Now != nil || len(r.m.Store().List()) != 1 || strings.Contains(r.env.saidAll(), "恢复后又不通了") {
		t.Errorf("a new suspicion while connections get their answers; said: %s", r.env.saidAll())
	}
}

// ---------------------------------------------------------------- 3

// Sites that are down, tried in turn over new connections: each new one ends
// the quiet time early, but not for ever. (Once every one of them did: a
// probe every twelve seconds, 150 in half an hour, whatever the quiet time
// had grown to.) The same when the app cannot tell where a connection goes.
func TestDeadSitesInTurn(t *testing.T) {
	for _, sites := range []int{1, 2, 3, 50, 0} {
		r := newRig(t)
		r.flowing(30)
		start := r.now
		for i := 0; i < 1800; i++ {
			turn := i / 6 // another try every six seconds
			dest := ""
			if sites > 0 {
				dest = fmt.Sprintf("dead%d.example.com:443", turn%sites)
			}
			r.env.set(func() {
				r.env.conns = conn1(fmt.Sprintf("c%d", turn), dest, start.Add(time.Duration(turn*6)*time.Second))
			})
			r.run(1)
		}
		if n := r.env.count(CheckPath); n == 0 || n > 12 {
			t.Errorf("%d sites that are down, tried in turn: %d probes in half an hour", sites, n)
		}
		if r.m.State().Now != nil || len(r.m.Store().List()) != 0 {
			t.Errorf("%d sites: taken for a stall", sites)
		}
	}
}

// ---------------------------------------------------------------- 4

// Trouble that begins in a quiet time is found in it: a core that stops
// answering (also when the quiet time has grown to its ten minutes), and a
// node that answered one probe between failures and is gone again.
func TestTroubleInTheQuietTime(t *testing.T) {
	silent := func(r *rig) {
		r.env.set(func() {
			r.env.connErr = errors.New("context deadline exceeded")
			r.env.fail[CheckPath], r.env.fail[CheckCore] = true, true
		})
	}
	late := func(r *rig) time.Duration {
		began := r.now
		for i := 0; i < 900 && r.m.State().Now == nil; i++ {
			r.run(1)
		}
		return r.now.Sub(began)
	}

	r := newRig(t)
	r.flowing(30)
	r.waiting(2)
	for i := 0; i < 40 && r.env.count(CheckPath) == 0; i++ {
		r.run(1)
	}
	if left := r.m.quiet.Sub(r.now); left < 50*time.Second {
		t.Fatalf("setup: quiet for %v", left)
	}
	silent(r)
	if d := late(r); d > 40*time.Second {
		t.Errorf("a core that went silent in the quiet time was found %v later", d)
	}

	// the quiet time at its longest, over one site that stays down
	r = newRig(t)
	r.flowing(30)
	start := r.now
	site := func(i int) {
		turn := i / 6
		r.env.set(func() {
			r.env.conns = conn1(fmt.Sprintf("c%d", turn), "dead.example.com:443", start.Add(time.Duration(turn*6)*time.Second))
		})
		r.run(1)
	}
	i := 0
	for ; r.m.quietFor < r.m.tune.QuietMax && i < 7200; i++ {
		site(i)
	}
	for probes := r.env.count(CheckPath); r.env.count(CheckPath) == probes && i < 20000; i++ {
		site(i)
	}
	if left := r.m.quiet.Sub(r.now); left < 9*time.Minute {
		t.Fatalf("setup: quiet for %v", left)
	}
	silent(r)
	if d := late(r); d > 40*time.Second {
		t.Errorf("with ten minutes of quiet time running, a silent core was found %v later", d)
	}

	// fail, fail, answer: a node that comes and goes excuses nobody
	r = newRig(t)
	r.flowing(30)
	sites := func() {
		from := r.now
		r.env.set(func() {
			r.env.conns = nil
			for i := 0; i < 3; i++ {
				r.env.conns = append(r.env.conns, Conn{ID: fmt.Sprintf("s%d-%d", i, from.Unix()), Up: 517, Start: from, Proxy: true, TCP: true, Dest: fmt.Sprintf("site%d.example.com:443", i)})
			}
		})
	}
	sites()
	n := 0
	r.env.set(func() {
		r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true
		r.env.onCheck = func(kind string) {
			if kind == CheckPath {
				n++
				r.env.fail[CheckPath] = n != 3 // the third answers, all after it fail
			}
		}
	})
	for i := 0; i < 60 && n < 3; i++ {
		r.run(1)
	}
	if r.m.State().Now != nil {
		t.Fatal("setup: a stall though the third probe answered")
	}
	began := r.now
	for i := 0; i < 900 && r.m.State().Now == nil; i++ {
		if i%5 == 0 {
			sites() // the user tries the same sites again
		}
		r.run(1)
	}
	if d := r.now.Sub(began); d > 40*time.Second {
		t.Errorf("down again after one probe that answered between failures: found %v later", d)
	}
}

// ---------------------------------------------------------------- 5

// The device sleeps while the checks are on their way, and they end before
// the first tick after it wakes. What they found is from before the sleep:
// nothing is reset on it and no verdict written.
func TestChecksOverASleep(t *testing.T) {
	r := newRig(t)
	gate := make(chan struct{})
	r.env.hold = map[string]chan struct{}{CheckNode: gate}
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true })
	now := r.declared()
	r.clock.Lock()
	r.now = r.now.Add(2 * time.Hour) // asleep: no tick
	r.clock.Unlock()
	close(gate)
	r.m.bg.Wait()
	node, all := r.env.resetCounts()
	rec, _ := r.m.Store().Load(now.ID)
	if node+all != 0 || rec.Verdict != "" {
		t.Errorf("checks begun before two hours of sleep: %d resets, verdict %q", node+all, rec.Verdict)
	}
	r.run(2)
	rec, _ = r.m.Store().Load(now.ID)
	if rec.EndedBy != "设备休眠" || rec.End == 0 || rec.Reportable() {
		t.Errorf("after the wake: ended by %q, end %d, reportable %v", rec.EndedBy, rec.End, rec.Reportable())
	}
}

// ---------------------------------------------------------------- 6

// What MaskHosts must not leave, and what it must leave alone.
func TestMaskHostsLeavesNothing(t *testing.T) {
	for _, c := range []struct{ in, gone, want string }{
		{"dial tcp 64:ff9b::192.0.2.33:443: i/o timeout", "0.2.33", "dial tcp ●●●:443: i/o timeout"},
		{"dial tcp [64:ff9b::192.0.2.33]:443: i/o timeout", "0.2.33", "dial tcp [●●●]:443: i/o timeout"},
		{"dial udp ::ffff:c000:221:53: timeout", "c000", ""},
		{"dial tcp [::ffff:192.0.2.33]:443", "192.0.2.33", "dial tcp [●●●]:443"},
		{"peer ::2 and ::192.0.2.1", "::2", "peer ●●● and ●●●"},
		{"dial tcp [fe80::1234%eth0]:443", "1234", ""},
		{"connect 2001:db8::1.443 refused", "db8", "connect ●●●.443 refused"},
		{"to 192.0.2.9:443 via 2001:DB8::ABCD", "ABCD", "to ●●●:443 via ●●●"},
		{"server 2001:db8::", "db8", "server ●●●"},
		{"dns: exchanged A DC01.CORP.EXAMPLE.COM. 300", "EXAMPLE", "dns: exchanged A ●●●.COM. 300"},
		{"outbound connection to Www.Example.Com:443", "Example", "outbound connection to ●●●.Com:443"},
		{"outbound connection to www.notion.so:443", "notion", ""},
		{"outbound connection to files.example.zip:443", "example", ""},
		{"lookup secret-project.example.go: no such host", "secret-project", "lookup ●●●.go: no such host"},
		{"host xn--fiqs8s.xn--fiqz9s lookup", "fiqs8s", ""},
		{"name 例子.测试 not found", "例子", "name ●●●.测试 not found"},
		{"Get \"https://example.com/sub%3Ftoken=SECRET123\": EOF", "SECRET123", "Get \"https://●●●.com/…\": EOF"},
		{"Get \"https://example.com/link/SECRETTOKEN/clash\": EOF", "SECRETTOKEN", ""},
		{"fetch example.com/api?token=SECRET123 failed", "SECRET123", "fetch ●●●.com/api failed"},
		{"fetch example.com/api%3Ftoken=SECRET123 failed", "SECRET123", ""},
		{"ws://user:p@ss@host.example.com/x", "ss@", "ws://●●●.com/…"},
		{"request to HTTPS://EXAMPLE.ORG/PATH?Q=1", "EXAMPLE", ""},
		{"proxy http://192.0.2.9:8080 refused", "192.0.2.9", "proxy http://●●●:8080 refused"},
		{"see https://example.com/a/b.", "/a/b", "see https://●●●.com/…."},
	} {
		out := MaskHosts(c.in)
		if strings.Contains(out, c.gone) || (c.want != "" && out != c.want) {
			t.Errorf("%q → %q: %q must be gone (want %q)", c.in, out, c.gone, c.want)
		}
	}
	for _, in := range []string{
		"20:41:02 INFO started", "2026-12-20 20:41:02.123 +0800", "sing-box 1.15.0-beta.7", "NextBox 3.1.1 on Windows 10.0.26100",
		"took 1:02:03", "mac aa:bb:cc:dd:ee:ff", "*net.OpError at outbound.go:142 in sing-box", "router.go:123",
		"context deadline exceeded (Client.Timeout exceeded)", "outbound/vless[proxy]: open connection", "HTTP/1.1 502",
		"rule-set geosite-cn.srs", "inbound/mixed[mixed-in]: 127.0.0.1:50123", "[::1]:9090", "v1.2.3.4", "e.g. this",
		"12:00:00: fail", "read: connection reset by peer", "std::string and Foo::Bar", "http://127.0.0.1:9090/",
	} {
		if out := MaskHosts(in); out != in {
			t.Errorf("%q was changed to %q", in, out)
		}
	}
}

// An error is cut between words: half a name or half an address is not known
// for one any more by what hides them.
func TestShortCutsBetweenWords(t *testing.T) {
	for _, c := range []struct{ in, gone string }{
		{"dial tcp: lookup a-rather-long-subdomain-name-for-the-test.of-the-cut.at-one-hundred-and-twenty.runes.padding-pad.secretsite.example.com: no such host", "secretsite"},
		{"read tcp 10.0.0.2:51234->203.0.113.77:443: wsarecv: An existing connection was forcibly closed by the remote host. (and more and more text) 198.51.100.200:443", "198.51"},
	} {
		cut := short(c.in)
		if out := MaskHosts(cut); strings.Contains(out, c.gone) || !strings.HasSuffix(cut, "…") || len([]rune(cut)) > 121 {
			t.Errorf("%q → %q → %q", c.in, cut, out)
		}
	}
	if s := "short enough"; short(s) != s {
		t.Error("a short line was cut")
	}
}

// ---------------------------------------------------------------- 7

// afterLocker is a mutex that calls after once, right after it is unlocked.
type afterLocker struct {
	sync.Mutex
	after func()
}

func (l *afterLocker) Unlock() {
	l.Mutex.Unlock()
	if f := l.after; f != nil {
		l.after = nil
		f()
	}
}

// Two writers of one record: the one that read it later must not be
// overwritten by the one that read it first.
func TestSaveKeepsTheNewerState(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	rec := &Record{ID: "20261220-211300", Start: 1}
	l := &afterLocker{}
	other := make(chan struct{})
	l.after = func() {
		// the first writer has read the record and not yet written it: the
		// stall ends and a second writer comes
		go func() {
			defer close(other)
			l.Lock()
			rec.End, rec.EndedBy = 99, "切换了节点"
			l.Mutex.Unlock()
			if err := s.Save(rec, l); err != nil {
				t.Error(err)
			}
		}()
		select {
		case <-other: // (it got in between: the order is then the wrong one)
		case <-time.After(200 * time.Millisecond):
		}
	}
	if err := s.Save(rec, l); err != nil {
		t.Fatal(err)
	}
	<-other
	got, err := s.Load(rec.ID)
	if err != nil || got.End != 99 {
		t.Errorf("the file holds end %d, the record ended at 99 (%v)", got.End, err)
	}
}

// ---------------------------------------------------------------- 8

// The records are cleared while a stall lasts: the older ones go, the one of
// the stall stays whole (with the core's tasks it names). Cleared while a
// stall that has ended is still being drawn, that record goes and does not
// come back.
func TestClearDuringStall(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.m.Store().Save(&Record{ID: "20261219-080000", Start: r.now.Add(-24 * time.Hour).Unix(), End: r.now.Add(-24*time.Hour).Unix() + 9}, nil)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true; r.env.resetErr = errors.New("no") })
	now := r.declared()
	r.checks()
	r.m.Clear()
	list := r.m.Store().List()
	if len(list) != 1 || list[0].ID != now.ID || list[0].End != 0 {
		t.Fatalf("after Clear during a stall: %+v", list)
	}
	r.run(45)
	rec, err := r.m.Store().Load(now.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, serr := r.m.Store().Snapshot(now.ID); !rec.Snapshot || serr != nil {
		t.Errorf("the record says snapshot %v, the file: %v", rec.Snapshot, serr)
	}
	// it ends; in its tail the records are cleared again
	r.env.set(func() { r.env.fail[CheckPath] = false })
	for i := 0; i < 10 && r.m.State().Now != nil; i++ {
		r.run(1)
	}
	if r.m.State().Last == nil {
		t.Fatal("no card after the recovery")
	}
	r.m.Clear()
	if r.m.State().Last != nil || len(r.m.Store().List()) != 0 {
		t.Fatalf("after Clear in the tail: card %v, %d records", r.m.State().Last != nil, len(r.m.Store().List()))
	}
	r.flowing(60)
	r.m.bg.Wait()
	if n := len(r.m.Store().List()); n != 0 {
		t.Errorf("%d records came back after Clear", n)
	}
}

// ---------------------------------------------------------------- 9

// The node could not be asked, for whatever reason: the cause is unknown
// because it was not looked for, and that is nothing to send to us.
func TestNodeNotAskedIsNotReportable(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() { r.env.fail[CheckPath] = true; r.env.skip[CheckNode] = true; r.env.skip[CheckOther] = true })
	now := r.declared()
	r.checks()
	rec, _ := r.m.Store().Load(now.ID)
	if rec.Verdict != VerdictUnknown || !rec.NoReport || rec.Reportable() || rec.Text != Explain(VerdictUnknown, nil, rec.Snapshot) {
		t.Errorf("verdict %q, no report %v, text %q", rec.Verdict, rec.NoReport, rec.Text)
	}
	if node, all := r.env.resetCounts(); node+all != 0 {
		t.Errorf("resets: %d and %d", node, all)
	}
}

// ---------------------------------------------------------------- 10, 11

// Everything at once: for the race detector (Debug among the callers), and
// for locks taken the wrong way round.
func TestEverythingAtOnce(t *testing.T) {
	r := newRig(t)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	spin := func(f func(i int)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; ; i++ {
				select {
				case <-stop:
					return
				default:
				}
				f(i)
				time.Sleep(time.Duration(rand.Intn(300)) * time.Microsecond)
			}
		}()
	}
	spin(func(i int) {
		if i%20 == 0 {
			r.m.Calm("切换了节点")
		}
	})
	spin(func(i int) { r.m.Configure(i%50 != 0, i%3 != 0, i%4 != 0) })
	spin(func(i int) {
		if i%40 == 0 {
			r.m.Connected(false)
			r.m.Connected(true)
		}
	})
	spin(func(i int) { r.m.Pause(i%97 == 0) })
	spin(func(i int) { r.m.State(); r.m.Dismiss(); _ = r.m.Debug() })
	spin(func(i int) { r.m.Log("21:13:31 INFO line to a.example.com") })
	spin(func(i int) {
		for _, b := range r.m.Store().List() {
			r.m.Store().Load(b.ID)
		}
		if i%200 == 0 {
			r.m.Clear()
		}
	})
	spin(func(i int) {
		r.env.set(func() {
			r.env.fail[CheckPath] = i%7 != 0
			r.env.fail[CheckNode] = i%5 == 0
			r.env.fail[CheckCore] = i%11 == 0
			if i%13 == 0 {
				r.env.network = fmt.Sprintf("eth=10.0.0.%d", i%3)
			}
		})
	})
	end := time.Now().Add(2 * time.Second)
	for time.Now().Before(end) {
		from := r.now
		r.env.set(func() {
			r.env.conns = nil
			for i := 0; i < 3; i++ {
				r.env.conns = append(r.env.conns, Conn{ID: fmt.Sprintf("w%d-%d", i, from.Unix()/20), Up: 517, Down: (from.Unix() / 45) % 2 * 100, Start: from.Add(-5 * time.Second), Proxy: true, TCP: true})
			}
		})
		r.run(1)
	}
	close(stop)
	done := make(chan struct{})
	go func() { wg.Wait(); r.m.bg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the goroutines did not end")
	}
}

// A tick that took long (it waited for checks that hang) is not a sleep.
func TestLongTickIsNoSleep(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	took := false
	r.env.set(func() {
		r.env.fail[CheckPath] = true
		r.env.onCheck = func(kind string) {
			if kind == CheckPath && !took {
				took = true
				r.clock.Lock()
				r.now = r.now.Add(15 * time.Second) // this probe holds the tick up that long
				r.clock.Unlock()
			}
		}
	})
	r.run(30)
	if strings.Contains(r.env.saidAll(), "休眠") || r.m.State().Now == nil {
		t.Errorf("a tick of 15 s was taken for a sleep; said: %s", r.env.saidAll())
	}
	r.m.bg.Wait()
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	for _, n := range r.m.notes {
		if strings.Contains(n.Text, "休眠") {
			t.Errorf("note: %s", n.Text)
		}
	}
}

// A stall that ends because the monitor was switched off, or paused, says so.
func TestEndReasons(t *testing.T) {
	for want, how := range map[string]func(r *rig){
		"关闭了断流监控":    func(r *rig) { r.m.Configure(false, true, true) },
		"监控暂停了":      func(r *rig) { r.m.Pause(true) },
		"连接被断开或重新连接": func(r *rig) { r.m.Connected(false) },
	} {
		r := newRig(t)
		r.flowing(30)
		r.waiting(3)
		r.env.set(func() { r.env.fail[CheckPath], r.env.fail[CheckNode] = true, true })
		now := r.declared()
		r.checks()
		how(r)
		r.run(1)
		rec, err := r.m.Store().Load(now.ID)
		if err != nil || rec.EndedBy != want {
			t.Errorf("ended by %q, want %q (%v)", rec.EndedBy, want, err)
		}
	}
}

// A reset that was made is in the log, also when the node is switched while
// it is on its way.
func TestResetIsLoggedAcrossASwitch(t *testing.T) {
	r := newRig(t)
	r.flowing(30)
	r.waiting(3)
	r.env.set(func() {
		r.env.fail[CheckPath] = true
		r.env.onResetAll = func() { r.m.Calm("切换了节点") }
	})
	r.declared()
	r.checks()
	for i := 0; i < 20; i++ {
		r.run(1)
		if _, all := r.env.resetCounts(); all > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	r.m.bg.Wait()
	if _, all := r.env.resetCounts(); all != 1 || !strings.Contains(r.env.saidAll(), "已重置全部代理连接") {
		t.Errorf("second resets %d; said: %s", all, r.env.saidAll())
	}
}
