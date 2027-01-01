// Package stall notices a connection that is up but passes nothing (断流),
// tells whose fault it is and keeps a record of that time, for the user to
// read and to send along with a report.
//
// How a stall is found. Nothing is sent while things work: the monitor only
// looks at the connections of the running core. When it finds, twice
// within three quarters of a minute, connections through a proxy that have
// received nothing (whether they sent something or not: a connection whose
// way to the node hangs has sent nothing yet), and no connection through a
// proxy has received anything in between, it starts to probe. What counts
// is that time, not the age of one connection, and not every look: when a
// node cannot be reached at all, the core gives each connection up after
// five seconds, and on a device nobody is using the apps try again only now
// and then, with nothing in the table in between. The probe is a small request the way the user's traffic goes. Three probes failing in a row is a stall. A probe that
// answers means some site is down, not the connection, and the monitor
// leaves it alone for a minute.
//
// Whose fault. At the moment a stall is declared a few checks run side by
// side (Check* below): does the core still answer, does the network work
// without the proxy, does a fresh connection reach the node, does another
// node work. Verdict puts them together.
//
// The package is shared by NextBox for Windows and for Android: what differs
// (how to list connections, how to probe) is behind Env.
package stall

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"nextbox/internal/i18n"
)

// The checks. CheckPath is also the probe.
const (
	CheckPath   = "path"   // a request the way the user's traffic goes, through the running core
	CheckCore   = "core"   // the core's control interface answers
	CheckDirect = "direct" // the network without the proxy
	CheckNode   = "node"   // the node in use, by a connection of its own (not the running core's)
	CheckOther  = "other"  // another node, the same way
	CheckDNS    = "dns"    // a name is resolved the way apps do it (TUN / VPN)
	CheckPort   = "port"   // through the local proxy port, when the traffic goes through the TUN
	CheckAgain  = "again"  // the node once more by a connection of its own, after the resets did not help
)

// The verdicts.
const (
	VerdictNet     = "net"     // the device's own network
	VerdictNode    = "node"    // the node does not answer
	VerdictSlow    = "slow"    // the node answers a connection of its own, too slowly for a probe
	VerdictConn    = "conn"    // the connections to the node went dead; a new one works
	VerdictBlip    = "blip"    // over by the time it was looked at
	VerdictCore    = "core"    // the core does not answer its control interface
	VerdictStuck   = "stuck"   // new connections to the node work, the running core cannot get through even after its connections were dropped twice
	VerdictDNS     = "dns"     // names are not resolved
	VerdictTun     = "tun"     // the local port works, the TUN does not
	VerdictUnknown = "unknown" // nothing stood out
)

// SlowMs: a node whose first request over a connection of its own takes this
// long (the check waits up to six seconds; Env.Check answers CheckNode with
// that first request's time, the connecting and the handshakes included,
// which is what a probe has to get done in its three seconds) is slow, and
// that is why the probes fail: not the core being stuck.
const SlowMs = 2000

// Ours reports whether a verdict says the program may be at fault.
func Ours(v string) bool { return v == VerdictCore || v == VerdictStuck }

// Reportable reports whether a record of this verdict is worth sending to
// us: the node's and the network's own troubles are not.
func Reportable(v string) bool {
	return v == VerdictCore || v == VerdictStuck || v == VerdictTun || v == VerdictUnknown
}

// ErrSkip is what Env.Check answers for a check that cannot be made here.
var ErrSkip = errors.New("skip")

// DirectURLs answer wherever there is internet, also where the test address
// of the settings does not: for CheckDirect, tried in order. HTTPS: Android
// lets an app make no plain HTTP request.
var DirectURLs = []string{
	"https://connectivitycheck.platform.hicloud.com/generate_204",
	"https://wifi.vivo.com.cn/generate_204",
	"https://captive.apple.com/hotspot-detect.html",
}

// Conn is one connection of the running core.
type Conn struct {
	ID    string
	Up    int64
	Down  int64
	Start time.Time // zero when unknown
	Proxy bool      // goes through the node in use, the one the probe asks (not direct, not blocked, not another node of the rules)
	// Probe: the monitor's own request (the probe's port, or to the test
	// address). It says nothing about the user's traffic: a probe that got
	// its first bytes and then timed out is not a connection that works.
	Probe bool
	TCP   bool
}

// Info is what was going on, for the record. The texts are worded already.
type Info struct {
	App      string `json:"app"`      // "3.0.0"
	Core     string `json:"core"`     // "NextBox-core 1.0.0"
	OS       string `json:"os"`       // "Windows 11 24H2"
	Mode     string `json:"mode"`     // "TUN 模式"
	Route    string `json:"route"`    // "规则分流"
	NodeType string `json:"nodeType"` // "VLESS Reality"
	NodeName string `json:"nodeName"` // shown on this device only, never in a report
	Network  string `json:"network"`  // "Wi-Fi", "移动网络"; "" when not known
	Since    int64  `json:"since"`    // connected since (unix seconds)
}

// Env is the app the monitor runs in.
type Env interface {
	// Conns lists the connections of the running core. An error: the core
	// did not answer.
	Conns(ctx context.Context) ([]Conn, error)
	// Check runs one check and returns how long it took, in ms. ErrSkip when
	// it cannot be made.
	Check(ctx context.Context, kind string) (int, error)
	Info() Info
	// Network names the networks the device is on; another value means it
	// moved.
	Network() string
	// Snapshot is what every task of the core is doing right now.
	Snapshot(ctx context.Context) (string, error)
	// Reset makes the running core drop the connections that go through a
	// node, also the ones it keeps open to the node itself: what is asked
	// next opens new ones. With all, the direct connections go as well (the
	// second try; an app that cannot tell them apart drops all both times).
	Reset(ctx context.Context, all bool) error
	// Redact removes what is private (servers, passwords) from text.
	Redact(text string) string
	// Say writes a line to the app's log.
	Say(line string)
	// Changed is called when what the app should show has changed.
	Changed(State)
}

// Tuning is how patient the monitor is.
type Tuning struct {
	SampleEvery  time.Duration // how often the connections are looked at
	PendingAge   time.Duration // a connection this old with nothing received is waiting (younger: it has only just been opened)
	Suspects     int           // looks that find waiting connections, with nothing received in between, before probing
	Window       time.Duration // … within this time of each other
	ProbeEvery   time.Duration
	ProbeTimeout time.Duration
	Fails        int           // probes failing in a row that make a stall
	Grace        time.Duration // after connecting, waking or moving to another network
	Quiet        time.Duration // after a probe that answered; twice as long each time it happens again, up to QuietMax
	QuietMax     time.Duration
	Tail         time.Duration // how long a recovered connection is still probed
	TailEvery    time.Duration
	Before       time.Duration // how much of the log before the stall is kept
	CheckTimeout time.Duration
	CardEvery    time.Duration // at most one card in this time
	WakeGap      time.Duration // a tick this late: the device slept
	Keep         int           // records kept
	KeepFor      time.Duration
}

// Defaults are the values the apps use.
func Defaults() Tuning {
	return Tuning{
		SampleEvery: 4 * time.Second, PendingAge: 2 * time.Second, Suspects: 2, Window: 45 * time.Second,
		ProbeEvery: 3 * time.Second, ProbeTimeout: 3 * time.Second, Fails: 3,
		Grace: 15 * time.Second, Quiet: time.Minute, QuietMax: 10 * time.Minute, Tail: 30 * time.Second, TailEvery: 6 * time.Second,
		Before: time.Minute, CheckTimeout: 12 * time.Second, CardEvery: 10 * time.Minute,
		WakeGap: 10 * time.Second, Keep: 20, KeepFor: 7 * 24 * time.Hour,
	}
}

// The states of one probe on the record's time line.
const (
	ProbeFail = 0
	ProbeOK   = 1
	ProbeNone = 2 // looked, nothing to tell
)

// Probe is one mark on the time line of a record.
type Probe struct {
	At int64 `json:"at"`
	S  int   `json:"s"`
}

// Check is the result of one check.
type Check struct {
	Kind   string `json:"kind"`
	OK     bool   `json:"ok"`
	Skip   bool   `json:"skip,omitempty"`
	Ms     int    `json:"ms,omitempty"`
	Label  string `json:"label"`
	Result string `json:"result"`
	Err    string `json:"err,omitempty"`
}

// Note is something that happened around the stall: another network, a sleep.
type Note struct {
	At   int64  `json:"at"`
	Text string `json:"text"`
}

// Record is one stall.
type Record struct {
	ID       string   `json:"id"`
	Start    int64    `json:"start"`
	End      int64    `json:"end"` // 0 while it lasts
	Seconds  int      `json:"seconds"`
	Dur      string   `json:"dur"`
	Verdict  string   `json:"verdict"` // "" until the checks are done
	Label    string   `json:"label"`
	Text     string   `json:"text"`
	Info     Info     `json:"info"`
	Pending  int      `json:"pending"`
	Probes   []Probe  `json:"probes"`
	Checks   []Check  `json:"checks"`
	Notes    []Note   `json:"notes"`
	Logs     []string `json:"logs"`
	Snapshot bool     `json:"snapshot"`        // the core's tasks at that time are kept beside the record
	Reset    bool     `json:"reset,omitempty"` // the core was told to drop its connections (VerdictConn)
	EndedBy  string   `json:"endedBy,omitempty"`
}

// Brief is a record as lists and cards show it.
type Brief struct {
	ID      string `json:"id"`
	Start   int64  `json:"start"`
	End     int64  `json:"end"`
	Seconds int    `json:"seconds"`
	Dur     string `json:"dur"`
	Verdict string `json:"verdict"`
	Label   string `json:"label"`
	Text    string `json:"text"`
}

func (r *Record) Brief() Brief {
	return Brief{ID: r.ID, Start: r.Start, End: r.End, Seconds: r.Seconds, Dur: r.Dur, Verdict: r.Verdict, Label: r.Label, Text: r.Text}
}

// State is what the app shows: a stall going on, and the last one that ended
// if it has not been put away.
type State struct {
	Now  *Brief `json:"now,omitempty"`
	Last *Brief `json:"last,omitempty"`
}

const (
	phaseWatch = iota
	phaseProbe // probing: suspected or declared
	phaseTail  // recovered, still probing for the record
)

type logLine struct {
	at   time.Time
	line string
}

// Monitor watches one app's connection. Tick drives it; everything else may
// be called from anywhere, and on a nil Monitor does nothing.
type Monitor struct {
	env   Env
	store *Store
	tune  Tuning
	// Clock is the time for what is told from outside (Log, Calm); a test sets it.
	Clock func() time.Time

	mu        sync.Mutex
	on        bool
	notify    bool
	connected bool
	paused    bool
	epoch     int
	logs      []logLine
	notes     []Note
	cur       *Record // the stall being probed or recorded; its fields are read and written under mu
	card      *Record
	lastCard  time.Time
	calmFrom  time.Time // Calm was called: grace from here
	said      []string  // the last lines of its own, for Debug
	looked    string    // what the last look found, for Debug

	// only Tick touches what follows
	seenEpoch  int
	lastTick   time.Time
	lastSample time.Time
	grace      time.Time
	quiet      time.Time
	phase      int
	track      tracker
	seenOK     bool
	suspects   int
	suspectAt  time.Time
	lastWait   time.Time     // the last look that found waiting connections
	quietFor   time.Duration // how long the next answered probe keeps it quiet
	silent     int
	fails      int
	// what was done about connections that went dead (under mu): 0 nothing,
	// 1 the connections through the node were dropped, 2 all of them, 3 the
	// node was asked once more; and the probes that failed since the last step
	resetStage      int
	failsAfterReset int
	resetFor        *Record   // the stall they were dropped for: another one starts from nothing
	resetAt         time.Time // when the last drop was done: a probe begun right then says nothing yet
	firstFail       time.Time
	freshFrom       time.Time // a connection opened after this that got an answer: the way works
	lastProbe       time.Time
	declared        bool
	tailUntil       time.Time
	samples         []Probe
	netKey          string
	checksDone      chan struct{}
}

// New makes a monitor that keeps its records in dir.
func New(env Env, dir string, tune Tuning) *Monitor {
	return &Monitor{env: env, store: &Store{Dir: dir}, tune: tune, on: true, notify: true, Clock: time.Now}
}

// Store gives the records.
func (m *Monitor) Store() *Store { return m.store }

// Configure turns the monitor and its cards on or off.
func (m *Monitor) Configure(on, notify bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	changed := m.notify && !notify && m.card != nil
	m.on, m.notify = on, notify
	if !notify {
		m.card = nil
	}
	m.mu.Unlock()
	if changed {
		m.env.Changed(m.State())
	}
}

// Connected tells that the connection was made, or is gone.
func (m *Monitor) Connected(up bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.connected = up
	if up {
		m.epoch++
	}
	m.mu.Unlock()
}

// Pause stops the watching for a while (the screen is off); the connection
// stays.
func (m *Monitor) Pause(paused bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.paused = paused
	m.mu.Unlock()
}

// Log takes a line of the app's log; the lines around a stall go into its
// record.
func (m *Monitor) Log(line string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.logs = append(m.logs, logLine{m.Clock(), line})
	if len(m.logs) > 1200 {
		m.logs = append([]logLine(nil), m.logs[len(m.logs)-800:]...)
	}
	m.mu.Unlock()
}

// Calm tells of something the user did that explains a pause: another node,
// a reload of the config. The watching starts over after the grace time.
func (m *Monitor) Calm(text string) {
	if m == nil {
		return
	}
	now := m.Clock()
	m.mu.Lock()
	m.calmFrom = now
	if text != "" {
		m.notes = append(m.notes, Note{now.Unix(), text})
		if len(m.notes) > 40 {
			m.notes = m.notes[len(m.notes)-40:]
		}
	}
	m.mu.Unlock()
}

// State is what there is to show now.
func (m *Monitor) State() State {
	if m == nil {
		return State{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var s State
	if m.cur != nil && m.stalling() {
		b := m.cur.Brief()
		s.Now = &b
	}
	if m.card != nil {
		b := m.card.Brief()
		s.Last = &b
	}
	return s
}

// stalling reports whether cur is a declared stall that has not ended; mu
// is held.
func (m *Monitor) stalling() bool { return m.cur != nil && m.cur.Start != 0 && m.cur.End == 0 }

// Dismiss puts the card of the last stall away.
func (m *Monitor) Dismiss() {
	if m == nil {
		return
	}
	m.mu.Lock()
	had := m.card != nil
	m.card = nil
	m.mu.Unlock()
	if had {
		m.env.Changed(m.State())
	}
}

// Run ticks until ctx ends.
func (m *Monitor) Run(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			m.Tick(now)
		}
	}
}

// Tick looks at how things are at now. It is called about once a second, by
// one caller.
func (m *Monitor) Tick(now time.Time) {
	m.mu.Lock()
	on, connected, paused, epoch := m.on, m.connected, m.paused, m.epoch
	calm := m.calmFrom
	m.calmFrom = time.Time{}
	m.mu.Unlock()
	gap, first := now.Sub(m.lastTick), m.lastTick.IsZero()
	prev := m.lastTick
	m.lastTick = now

	if !on || !connected || paused || epoch != m.seenEpoch {
		// the connection went away, or is another one: what was going on ends here
		if m.phase != phaseWatch {
			m.stop(now, i18n.T("连接被断开或重新连接"))
		}
		m.reset()
		if connected && epoch != m.seenEpoch {
			m.seenEpoch = epoch
			m.grace = now.Add(m.tune.Grace)
			m.netKey = m.env.Network()
		}
		return
	}
	if !first && gap > m.tune.WakeGap {
		// the device slept: nothing of the time before tells anything now
		m.note(now, i18n.T("设备休眠后恢复"))
		if m.phase != phaseWatch {
			m.stop(prev, i18n.T("设备休眠"))
		}
		m.reset()
		m.grace = now.Add(m.tune.Grace)
		return
	}
	if !calm.IsZero() && m.phase == phaseWatch {
		m.suspects, m.silent = 0, 0
		m.grace = now.Add(m.tune.Grace)
	}
	if key := m.env.Network(); key != m.netKey {
		if m.netKey != "" && key != "" {
			m.note(now, i18n.T("网络发生了变化"))
			if m.phase == phaseWatch {
				m.suspects, m.silent = 0, 0
				m.grace = now.Add(m.tune.Grace)
			}
		}
		if key != "" {
			m.netKey = key
		}
	}
	switch m.phase {
	case phaseWatch:
		m.watch(now)
	case phaseProbe:
		m.probe(now)
	case phaseTail:
		m.tail(now)
	}
}

func (m *Monitor) reset() {
	m.phase = phaseWatch
	m.track = tracker{}
	m.seenOK, m.suspects, m.silent, m.fails = false, 0, 0, 0
	m.firstFail, m.lastProbe, m.suspectAt, m.lastSample, m.lastWait = time.Time{}, time.Time{}, time.Time{}, time.Time{}, time.Time{}
	m.quietFor = m.tune.Quiet
	m.declared = false
	m.samples = nil
	m.grace, m.quiet = time.Time{}, time.Time{}
	m.forgetResets()
	m.mu.Lock()
	m.cur = nil
	m.mu.Unlock()
}

// say writes a line to the app's log and keeps it for Debug.
func (m *Monitor) say(line string) {
	m.mu.Lock()
	m.said = append(m.said, m.Clock().Format("15:04:05")+" "+line)
	if len(m.said) > 12 {
		m.said = m.said[len(m.said)-12:]
	}
	m.mu.Unlock()
	m.env.Say(line)
}

// Debug tells in a few lines what the monitor is doing: for finding out why
// it did, or did not, see a stall.
func (m *Monitor) Debug() string {
	if m == nil {
		return "no monitor"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return fmt.Sprintf("on=%v connected=%v paused=%v phase=%d seenOK=%v suspects=%d fails=%d | last look: %s | %s",
		m.on, m.connected, m.paused, m.phase, m.seenOK, m.suspects, m.fails, m.looked, strings.Join(m.said, " ; "))
}

func (m *Monitor) note(now time.Time, text string) {
	m.mu.Lock()
	m.notes = append(m.notes, Note{now.Unix(), text})
	if len(m.notes) > 40 {
		m.notes = m.notes[len(m.notes)-40:]
	}
	m.mu.Unlock()
}

func (m *Monitor) sample(now time.Time, s int) {
	m.samples = append(m.samples, Probe{now.Unix(), s})
	if len(m.samples) > 20 {
		m.samples = m.samples[len(m.samples)-20:]
	}
}

// watch looks at the connections.
func (m *Monitor) watch(now time.Time) {
	if now.Before(m.grace) || now.Before(m.quiet) || now.Sub(m.lastSample) < m.tune.SampleEvery {
		return
	}
	m.lastSample = now
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	conns, err := m.env.Conns(ctx)
	cancel()
	if err != nil {
		m.silent++
		m.looked = now.Format("15:04:05") + " no answer: " + short(err.Error())
		m.sample(now, ProbeNone)
		if m.silent >= m.tune.Suspects && m.seenOK {
			m.begin(now, now, 0, i18n.T("内核没有回应，开始探测"))
		}
		return
	}
	m.silent = 0
	pending, flowing := m.track.feed(conns, now, m.tune.PendingAge)
	proxied := 0
	for _, c := range conns {
		if c.Proxy {
			proxied++
		}
	}
	m.looked = fmt.Sprintf("%s %d connections, %d through a proxy, %d waiting, receiving=%v", now.Format("15:04:05"), len(conns), proxied, pending, flowing)
	switch {
	case flowing:
		m.seenOK = true
		m.suspects = 0
		m.sample(now, ProbeOK)
	case pending == 0 || !m.seenOK:
		// nothing in the table says nothing: between two tries there is none
		if now.Sub(m.lastWait) > m.tune.Window {
			m.suspects = 0
		}
		m.sample(now, ProbeNone)
	default:
		m.sample(now, ProbeNone)
		if m.suspects == 0 || now.Sub(m.lastWait) > m.tune.Window {
			m.suspects, m.suspectAt = 0, now
		}
		m.suspects++
		m.lastWait = now
		if m.suspects >= m.tune.Suspects {
			m.begin(now, m.suspectAt, pending, fmt.Sprintf(i18n.T("%d 条连接一直没有收到数据，开始探测"), pending))
		}
	}
}

// begin starts probing.
func (m *Monitor) begin(now, since time.Time, pending int, why string) {
	m.say(why)
	m.phase = phaseProbe
	m.fails, m.firstFail, m.lastProbe, m.declared = 0, time.Time{}, time.Time{}, false
	m.suspectAt = since
	m.freshFrom = now
	m.forgetResets()
	rec := &Record{Pending: pending, Probes: append([]Probe(nil), m.samples...)}
	m.mu.Lock()
	m.cur = rec
	m.mu.Unlock()
	m.probe(now)
}

func (m *Monitor) addProbe(now time.Time, s int) {
	m.mu.Lock()
	if m.cur != nil {
		m.cur.Probes = append(m.cur.Probes, Probe{now.Unix(), s})
		if n := len(m.cur.Probes); n > 240 {
			m.cur.Probes = m.cur.Probes[n-240:]
		}
	}
	m.mu.Unlock()
}

func (m *Monitor) probe(now time.Time) {
	every := m.tune.ProbeEvery
	if m.declared && now.Sub(m.firstFail) > 5*time.Minute {
		every *= 5
	}
	if now.Sub(m.lastProbe) < every {
		return
	}
	m.lastProbe = now
	ctx, cancel := context.WithTimeout(context.Background(), m.tune.ProbeTimeout)
	_, err := m.env.Check(ctx, CheckPath)
	cancel()
	if err == nil || errors.Is(err, ErrSkip) {
		m.addProbe(now, ProbeOK)
		if !m.declared {
			m.say(i18n.T("探测正常：不是断流"))
			m.calm(now)
			return
		}
		m.recovered(now)
		return
	}
	// The probe asks one address. When connections opened since then got
	// their answers through the node, the way works and it is that address
	// which does not answer: no stall, or the end of one.
	if m.answered(now) {
		m.addProbe(now, ProbeOK)
		if !m.declared {
			m.say(i18n.T("探测没有回应，但新开的连接收到了数据：不是断流"))
			m.calm(now)
			return
		}
		m.recovered(now)
		return
	}
	m.fails++
	m.addProbe(now, ProbeFail)
	if m.firstFail.IsZero() {
		m.firstFail = now
	}
	// the connections through the node were dropped and it is still stuck:
	// once, everything is dropped; and when that did not help either, the
	// node is asked once more, to tell a node that comes and goes from a core
	// that cannot get through
	m.mu.Lock()
	again, confirm := false, false
	var rec *Record
	// (only for the stall the connections were dropped for, and only probes
	// that began a moment after the drop was done: one begun before it, or
	// while a tunnel was still coming up again, says nothing about the drop)
	if m.declared && m.resetFor != nil && m.resetFor == m.cur && !m.resetAt.IsZero() && now.Sub(m.resetAt) >= m.tune.ProbeEvery {
		switch m.resetStage {
		case 1:
			if m.failsAfterReset++; m.failsAfterReset >= 2 {
				m.resetStage, m.failsAfterReset, again = 2, 0, true
				m.resetAt = time.Time{}
			}
		case 2:
			if m.failsAfterReset++; m.failsAfterReset >= 2 {
				m.resetStage, confirm, rec = 3, true, m.cur
			}
		}
	}
	m.mu.Unlock()
	if again {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := m.env.Reset(ctx, true); err == nil {
				m.say(i18n.T("仍然不通，已重置全部连接"))
			}
			m.mu.Lock()
			if m.resetStage == 2 {
				m.resetAt = m.Clock()
			}
			m.mu.Unlock()
		}()
	}
	if confirm && rec != nil {
		m.say(i18n.T("重置后仍然不通，再测一次当前节点"))
		m.checksDone = make(chan struct{})
		go m.confirm(rec, m.checksDone)
	}
	m.say(fmt.Sprintf(i18n.T("探测 #%d 失败：%s"), m.fails, m.env.Redact(short(err.Error()))))
	if !m.declared && m.fails >= m.tune.Fails {
		m.declare(now)
	}
}

// calm goes back to watching after a suspicion that was none. Some site does
// not answer and something keeps trying: it is looked into less and less often.
func (m *Monitor) calm(now time.Time) {
	m.forgetResets()
	m.phase = phaseWatch
	m.suspects, m.silent = 0, 0
	if m.quietFor < m.tune.Quiet {
		m.quietFor = m.tune.Quiet
	}
	m.quiet = now.Add(m.quietFor)
	m.quietFor = min(2*m.quietFor, max(m.tune.QuietMax, m.tune.Quiet))
	m.mu.Lock()
	m.cur = nil
	m.mu.Unlock()
}

// forgetResets: what was done about one stall's dead connections does not
// carry over to the next suspicion.
func (m *Monitor) forgetResets() {
	m.mu.Lock()
	m.resetStage, m.failsAfterReset, m.resetFor, m.resetAt = 0, 0, nil, time.Time{}
	m.mu.Unlock()
}

// answered reports whether a connection through the node that was opened
// after the probing began (after the stall was declared) has received
// something. The monitor's own requests do not count.
func (m *Monitor) answered(now time.Time) bool {
	if m.freshFrom.IsZero() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	conns, err := m.env.Conns(ctx)
	cancel()
	if err != nil {
		return false
	}
	for _, c := range conns {
		if c.Proxy && !c.Probe && c.Down > 0 && c.Start.After(m.freshFrom) {
			return true
		}
	}
	return false
}

// declare makes the suspicion a stall: the app is told, the checks start.
func (m *Monitor) declare(now time.Time) {
	m.declared = true
	m.freshFrom = now
	m.forgetResets()
	m.quietFor = m.tune.Quiet
	start := m.firstFail
	if !m.suspectAt.IsZero() && m.suspectAt.Before(start) {
		start = m.suspectAt
	}
	info := m.env.Info()
	m.mu.Lock()
	rec := m.cur
	rec.ID = start.Format("20060102-150405")
	rec.Start = start.Unix()
	rec.Info = info
	rec.Seconds = int(now.Sub(start).Seconds())
	rec.Dur = Duration(rec.Seconds)
	m.mu.Unlock()
	m.say(i18n.T("记为断流，开始对照"))
	m.checksDone = make(chan struct{})
	go m.runChecks(rec, m.checksDone)
	m.env.Changed(m.State())
}

// runChecks makes the checks side by side, then puts them together.
func (m *Monitor) runChecks(rec *Record, done chan struct{}) {
	defer close(done)
	kinds := []string{CheckCore, CheckDirect, CheckNode, CheckOther, CheckDNS, CheckPort}
	res := make([]Check, len(kinds)+1)
	var wg sync.WaitGroup
	one := func(i int, kind string) {
		defer wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), m.tune.CheckTimeout)
		defer cancel()
		ms, err := m.env.Check(ctx, kind)
		res[i] = m.result(kind, ms, err)
	}
	for i, k := range kinds {
		wg.Add(1)
		go one(i, k)
	}
	wg.Wait()
	// once more the way the traffic goes: a short break may be over by now
	wg.Add(1)
	one(len(kinds), CheckPath)
	var kept []Check
	for _, c := range res {
		if !c.Skip {
			kept = append(kept, c)
			m.say(i18n.T("对照：") + c.Label + " · " + c.Result)
		}
	}
	v := Verdict(res)
	snap := false
	// what the core's tasks are doing, whenever the core may be at fault: it
	// is silent or stuck, nothing stood out, or the node failed and no other
	// node was seen working
	otherFine := false
	for _, c := range res {
		otherFine = otherFine || (c.Kind == CheckOther && c.OK)
	}
	if v == VerdictCore || v == VerdictConn || v == VerdictUnknown || (v == VerdictNode && !otherFine) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		text, err := m.env.Snapshot(ctx)
		cancel()
		if err == nil && text != "" && m.store.SaveSnapshot(rec.ID, text) == nil {
			snap = true
		}
	}
	// The core holds connections that go nowhere while a new one to the node
	// works (one shared connection gone dead carries every request with
	// it): it is told to drop them all, so that what is asked next opens new
	// ones. After the snapshot, which shows them as they were stuck. Whether
	// the program is at fault shows afterwards: when that does not help
	// (probe, confirm).
	// (not for a stall that ended while the checks ran: the way works again,
	// and dropping its connections now would be the only harm done)
	m.mu.Lock()
	over := rec.End != 0 || m.cur != rec
	m.mu.Unlock()
	reset, how := false, connOver
	if v == VerdictConn && !over {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := m.env.Reset(ctx, false)
		cancel()
		if reset = err == nil; reset {
			how = connReset
			m.say(i18n.T("已重置内核的连接"))
		} else {
			how = connLeft
			m.say(i18n.T("重置内核的连接失败：") + m.env.Redact(short(err.Error())))
		}
	}
	m.mu.Lock()
	if reset {
		// (probe: everything is dropped when this was not enough)
		m.resetStage, m.failsAfterReset, m.resetFor, m.resetAt = 1, 0, rec, m.Clock()
	}
	rec.Checks = kept
	rec.Snapshot, rec.Reset = snap, reset
	rec.Verdict, rec.Label, rec.Text = v, VerdictName(v), explain(v, res, snap, how)
	showing := m.cur == rec || m.card == rec
	ended := rec.End != 0
	m.mu.Unlock()
	if ended {
		m.store.Save(rec, &m.mu)
	}
	if showing {
		m.env.Changed(m.State())
	}
}

// confirm: the connections were dropped twice and the probes still fail.
// The node is asked once more by a connection of its own (and the network
// without the proxy): only when that still works is it the running core that
// cannot get through.
func (m *Monitor) confirm(rec *Record, done chan struct{}) {
	defer close(done)
	res := make([]Check, 2)
	var wg sync.WaitGroup
	for i, kind := range []string{CheckDirect, CheckNode} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), m.tune.CheckTimeout)
			defer cancel()
			ms, err := m.env.Check(ctx, kind)
			res[i] = m.result(kind, ms, err)
		}()
	}
	wg.Wait()
	direct, node := res[0], res[1]
	v := VerdictStuck
	switch {
	case !direct.Skip && !direct.OK:
		v = VerdictNet
	case node.Skip:
		return // nothing new is known: the record stays as it is
	case !node.OK:
		v = VerdictNode
	case node.Ms >= SlowMs:
		v = VerdictSlow
	default:
		// The node answers a new connection now. The probes that failed were
		// made before that: the way is asked once more, after the node, and
		// only when it still fails is it the core. (A node that comes back
		// between a probe and this check is a node that came back.)
		ctx, cancel := context.WithTimeout(context.Background(), m.tune.CheckTimeout)
		_, err := m.env.Check(ctx, CheckPath)
		cancel()
		if err == nil || errors.Is(err, ErrSkip) {
			return
		}
	}
	again := node
	again.Kind, again.Label = CheckAgain, CheckName(CheckAgain)
	m.say(i18n.T("对照：") + again.Label + " · " + again.Result)
	m.mu.Lock()
	// (a stall that ended by itself meanwhile was the connections after all;
	// one the user ended by connecting again is still worth the answer)
	if rec.Verdict != VerdictConn || (rec.End != 0 && rec.EndedBy == "") {
		m.mu.Unlock()
		return
	}
	all := append(append([]Check(nil), rec.Checks...), again)
	rec.Checks = all
	rec.Verdict, rec.Label = v, VerdictName(v)
	rec.Text = explain(v, append(all, node), rec.Snapshot, connLeft)
	showing := m.cur == rec || m.card == rec
	ended := rec.End != 0
	m.mu.Unlock()
	if ended {
		m.store.Save(rec, &m.mu)
	}
	if showing {
		m.env.Changed(m.State())
	}
}

func (m *Monitor) result(kind string, ms int, err error) Check {
	c := Check{Kind: kind, Label: CheckName(kind)}
	switch {
	case errors.Is(err, ErrSkip):
		c.Skip = true
	case err != nil:
		c.Err = m.env.Redact(short(err.Error()))
		c.Result = i18n.T("不通")
		if kind == CheckCore {
			c.Result = i18n.T("没有回应")
		}
	default:
		c.OK, c.Ms = true, ms
		word := i18n.T("正常")
		if kind == CheckCore {
			word = i18n.T("有回应")
		}
		c.Result = fmt.Sprintf("%s · %d ms", word, ms)
	}
	return c
}

// recovered: a probe answered after a stall.
func (m *Monitor) recovered(now time.Time) {
	m.mu.Lock()
	rec := m.cur
	rec.End = now.Unix()
	rec.Seconds = int(rec.End - rec.Start)
	rec.Dur = Duration(rec.Seconds)
	// A core that cannot get through stays that way until it is started
	// again. One that is through again by itself had connections that took
	// long to come back: the node's line after all.
	if rec.Verdict == VerdictStuck {
		rec.Verdict, rec.Label, rec.Text = VerdictConn, VerdictName(VerdictConn), explain(VerdictConn, rec.Checks, rec.Snapshot, connOver)
	}
	if m.notify && (m.lastCard.IsZero() || now.Sub(m.lastCard) >= m.tune.CardEvery) {
		m.card, m.lastCard = rec, now
	}
	m.mu.Unlock()
	m.forgetResets()
	m.say(fmt.Sprintf(i18n.T("已恢复，断流 %s"), rec.Dur))
	m.phase = phaseTail
	m.tailUntil = now.Add(m.tune.Tail)
	m.lastProbe = now
	m.fill(rec, now)
	m.store.Save(rec, &m.mu)
	m.env.Changed(m.State())
}

func (m *Monitor) tail(now time.Time) {
	if now.Sub(m.lastProbe) >= m.tune.TailEvery && now.Before(m.tailUntil) {
		m.lastProbe = now
		ctx, cancel := context.WithTimeout(context.Background(), m.tune.ProbeTimeout)
		_, err := m.env.Check(ctx, CheckPath)
		cancel()
		if err == nil {
			m.addProbe(now, ProbeOK)
		} else {
			m.addProbe(now, ProbeFail)
		}
	}
	if now.Before(m.tailUntil) {
		return
	}
	m.finish(now)
}

// stop ends what is going on because the connection or the device stopped,
// not because a probe answered.
func (m *Monitor) stop(now time.Time, why string) {
	if !m.declared {
		return
	}
	m.mu.Lock()
	rec := m.cur
	ended := rec == nil || rec.End != 0
	if !ended {
		rec.End = now.Unix()
		rec.Seconds = int(rec.End - rec.Start)
		rec.Dur = Duration(rec.Seconds)
		rec.EndedBy = why
		if m.notify && (m.lastCard.IsZero() || now.Sub(m.lastCard) >= m.tune.CardEvery) {
			m.card, m.lastCard = rec, now
		}
	}
	m.mu.Unlock()
	if rec == nil {
		return
	}
	m.finish(now)
}

// finish writes the record down for good.
func (m *Monitor) finish(now time.Time) {
	m.mu.Lock()
	rec := m.cur
	m.mu.Unlock()
	if rec == nil || rec.Start == 0 {
		return
	}
	// the checks are long done by now; a core that hangs must not hold this up
	if m.checksDone != nil {
		select {
		case <-m.checksDone:
		case <-time.After(m.tune.CheckTimeout + 8*time.Second):
		}
	}
	m.mu.Lock()
	if rec.Verdict == "" {
		rec.Verdict, rec.Label, rec.Text = VerdictUnknown, VerdictName(VerdictUnknown), Explain(VerdictUnknown, nil, false)
	}
	m.cur = nil
	m.mu.Unlock()
	m.fill(rec, now)
	m.store.Save(rec, &m.mu)
	m.store.Prune(m.tune.Keep, m.tune.KeepFor, now)
	m.phase = phaseWatch
	m.declared = false
	m.suspects, m.silent, m.fails = 0, 0, 0
	m.firstFail, m.suspectAt = time.Time{}, time.Time{}
	m.forgetResets()
	m.env.Changed(m.State())
}

// fill puts the log lines and the notes of the record's time into it.
func (m *Monitor) fill(rec *Record, now time.Time) {
	m.mu.Lock()
	from := time.Unix(rec.Start, 0).Add(-m.tune.Before)
	var span []logLine
	for _, l := range m.logs {
		if !l.at.Before(from) && !l.at.After(now) {
			span = append(span, l)
		}
	}
	lines := cutLogs(span, time.Unix(rec.Start, 0), logBudget)
	var notes []Note
	for _, n := range m.notes {
		if n.At >= from.Unix() && n.At <= now.Unix() {
			notes = append(notes, n)
		}
	}
	m.mu.Unlock()
	text := m.env.Redact(strings.Join(lines, "\n"))
	m.mu.Lock()
	rec.Logs = nil
	if text != "" {
		rec.Logs = strings.Split(text, "\n")
	}
	rec.Notes = notes
	m.mu.Unlock()
}

// tracker remembers what each connection had received at the last look.
type tracker struct {
	seen map[string]connSeen
}

type connSeen struct {
	down  int64
	first time.Time
}

// feed takes the connections as they are now. pending: connections through
// a proxy that have received nothing for age. flowing:
// one of them has received something since the last look.
func (t *tracker) feed(conns []Conn, now time.Time, age time.Duration) (pending int, flowing bool) {
	next := make(map[string]connSeen, len(conns))
	started := t.seen != nil
	for _, c := range conns {
		if !c.Proxy || c.Probe {
			continue
		}
		prev, known := t.seen[c.ID]
		first := prev.first
		if !known {
			first = now
			if !c.Start.IsZero() && c.Start.Before(now) {
				first = c.Start
			}
		}
		next[c.ID] = connSeen{c.Down, first}
		switch {
		case known && c.Down > prev.down:
			flowing = true
		case !known && started && c.Down > 0:
			flowing = true // opened and answered since the last look
		case c.TCP && c.Down == 0 && now.Sub(first) >= age:
			pending++
		}
	}
	t.seen = next
	return pending, flowing
}

// Verdict puts the checks together.
func Verdict(checks []Check) string {
	by := map[string]Check{}
	for _, c := range checks {
		if c.Kind != "" && !c.Skip {
			by[c.Kind] = c
		}
	}
	bad := func(k string) bool { c, ok := by[k]; return ok && !c.OK }
	good := func(k string) bool { c, ok := by[k]; return ok && c.OK }
	switch {
	case bad(CheckCore):
		return VerdictCore
	case bad(CheckDirect):
		return VerdictNet
	case bad(CheckNode):
		return VerdictNode
	case good(CheckPath):
		return VerdictBlip // it works again: whatever it was is over
	case !bad(CheckPath):
		return VerdictUnknown // never looked at
	case good(CheckNode) && by[CheckNode].Ms >= SlowMs:
		return VerdictSlow
	case good(CheckNode) && bad(CheckDNS):
		return VerdictDNS
	case good(CheckNode) && good(CheckPort):
		return VerdictTun
	case good(CheckNode):
		// The running core does not get through while a new connection
		// does: its connections to the node went dead. They are dropped;
		// only when that does not help is it the core (confirm).
		return VerdictConn
	}
	return VerdictUnknown
}

// VerdictName is the verdict in a few words.
func VerdictName(v string) string {
	switch v {
	case VerdictNet:
		return i18n.T("本地网络")
	case VerdictNode:
		return i18n.T("节点无响应")
	case VerdictCore:
		return i18n.T("内核无响应")
	case VerdictSlow:
		return i18n.T("节点响应慢")
	case VerdictConn:
		return i18n.T("节点连接中断")
	case VerdictBlip:
		return i18n.T("短暂波动")
	case VerdictStuck:
		return i18n.T("内核连接卡住")
	case VerdictDNS:
		return i18n.T("DNS 解析")
	case VerdictTun:
		return i18n.T("TUN / 路由")
	case "":
		return i18n.T("正在判断")
	}
	return i18n.T("原因不明")
}

// CheckName names a check.
func CheckName(kind string) string {
	switch kind {
	case CheckPath:
		return i18n.T("对照结束时经过代理")
	case CheckCore:
		return i18n.T("内核控制接口")
	case CheckDirect:
		return i18n.T("不走代理，直接探测")
	case CheckNode:
		return i18n.T("当前节点（新开一条连接）")
	case CheckOther:
		return i18n.T("换一个节点")
	case CheckDNS:
		return i18n.T("域名解析")
	case CheckPort:
		return i18n.T("本地代理端口")
	case CheckAgain:
		return i18n.T("重置后再测当前节点")
	}
	return kind
}

// Explain says in a sentence or two what the verdict rests on and what to do.
func Explain(v string, checks []Check, snapshot bool) string {
	return explain(v, checks, snapshot, connReset)
}

// What became of connections that went dead (VerdictConn).
const (
	connReset = iota // the core was told to drop them
	connLeft         // it could not be told: connecting again does it
	connOver         // the way was through again before anything was done
)

// explain is Explain; how: one of the conn* values (VerdictConn).
func explain(v string, checks []Check, snapshot bool, how int) string {
	by := map[string]Check{}
	for _, c := range checks {
		if !c.Skip {
			by[c.Kind] = c
		}
	}
	kept := ""
	if snapshot {
		kept = i18n.T("已经存下内核当时的运行快照。")
	}
	switch v {
	case VerdictNet:
		return i18n.T("不走代理也连不上：是这台设备的网络断了，和节点、NextBox 都没有关系。")
	case VerdictNode:
		if o, ok := by[CheckOther]; ok && o.OK {
			return i18n.T("直连正常，别的节点也正常，只有当前节点连不上。可以换个节点，或者联系机场。")
		} else if ok {
			return i18n.T("直连正常，当前节点连不上，试过的另一个节点也不通：可能是机场或线路的问题。")
		}
		return i18n.T("直连正常，当前节点连不上。可以换个节点试试。")
	case VerdictCore:
		return i18n.T("内核没有回应控制接口。这多半是程序的问题，请反馈给我们。") + kept
	case VerdictSlow:
		return fmt.Sprintf(i18n.T("当前节点能连上，但回应用了 %.1f 秒：是节点或线路太慢。可以换个节点。"), float64(by[CheckNode].Ms)/1000)
	case VerdictConn:
		switch how {
		case connLeft:
			return i18n.T("到这个节点的旧连接断了，新开一条是通的。重新连接可以恢复。")
		case connOver:
			return i18n.T("到这个节点的旧连接断了，新开一条是通的，之后自己恢复了。偶尔出现不用管，经常出现可以换个节点。")
		}
		return i18n.T("到这个节点的旧连接断了，新开一条是通的，已自动重新连接。偶尔出现不用管，经常出现可以换个节点。")
	case VerdictBlip:
		return i18n.T("探测时不通，检查时已经恢复：多半是节点或网络的短暂波动。")
	case VerdictStuck:
		return i18n.T("重置连接以后仍然不通，新开到这个节点的连接却一直是通的：多半是程序的问题，请把这条记录反馈给我们。") + kept
	case VerdictDNS:
		return i18n.T("节点是通的，域名解析却没有回应：多半是 DNS 设置的问题。")
	case VerdictTun:
		return i18n.T("本地代理端口是通的，经过 TUN 的流量却不通：多半是 TUN 或路由的问题。")
	case "":
		return i18n.T("正在检查原因…")
	}
	return i18n.T("没能判断出原因。") + kept
}

// logBudget is how many log lines a record keeps.
const logBudget = 400

// cutLogs picks the lines of a record: all of them when they fit. Otherwise
// the lines that are written for every single connection go first; and when
// that is still too much, what is kept is the time before the stall, its
// beginning and its end, with a line that says how much is left out between
// them. (The first and the last lines alone, as before, cut the beginning of
// a long stall away: the part worth reading.)
func cutLogs(lines []logLine, start time.Time, budget int) []string {
	text := func(ls []logLine) []string {
		out := make([]string, len(ls))
		for i, l := range ls {
			out[i] = l.line
		}
		return out
	}
	if len(lines) <= budget {
		return text(lines)
	}
	kept := lines[:0:0]
	for _, l := range lines {
		if !logNoise(l.line) {
			kept = append(kept, l)
		}
	}
	left := fmt.Sprintf(i18n.T("（每条连接各自的调试日志不在其中：%d 行）"), len(lines)-len(kept))
	if len(kept) <= budget {
		return append([]string{left}, text(kept)...)
	}
	// before the stall, its first half minute, its end
	first := len(kept)
	for i, l := range kept {
		if !l.at.Before(start) {
			first = i
			break
		}
	}
	before, begin := budget/8, budget*3/8
	a0 := max(0, first-before)
	a1 := min(len(kept), first+begin)
	for i := first; i < a1; i++ {
		if kept[i].at.Sub(start) > 30*time.Second {
			a1 = i
			break
		}
	}
	b0 := max(a1, len(kept)-(budget-(a1-a0)))
	// (what is not used after the stall's beginning goes to the time before it)
	a0 = max(0, a0-(budget-(a1-a0)-(len(kept)-b0)))
	out := []string{left}
	if a0 > 0 {
		out = append(out, fmt.Sprintf(i18n.T("… 省略 %d 行 …"), a0))
	}
	out = append(out, text(kept[a0:a1])...)
	if b0 > a1 {
		out = append(out, fmt.Sprintf(i18n.T("… 省略 %d 行 …"), b0-a1))
	}
	return append(out, text(kept[b0:])...)
}

var logPerRecord = regexp.MustCompile(`dns: (exchanged|cached) [A-Z]+ `)

// logNoise reports whether a line of the core's log is one of those written
// for every connection or every answer: the routing steps, the closing of
// connections, each record of a DNS answer.
func logNoise(line string) bool {
	switch {
	case strings.Contains(line, "TRACE"):
		return true
	case strings.Contains(line, "DEBUG") && (strings.Contains(line, "router: ") || strings.Contains(line, "connection: ")):
		return true
	case strings.Contains(line, "ERROR"), strings.Contains(line, "WARN"), strings.Contains(line, "FATAL"):
		return false // (whatever it is about: what went wrong is what the record is for)
	case strings.Contains(line, "inbound connection from "), strings.Contains(line, "inbound packet connection from "):
		return true
	}
	return logPerRecord.MatchString(line)
}

// Duration words a length of time.
func Duration(seconds int) string {
	if seconds < 60 {
		return fmt.Sprintf(i18n.T("%d 秒"), seconds)
	}
	if seconds < 3600 {
		return fmt.Sprintf(i18n.T("%d 分 %02d 秒"), seconds/60, seconds%60)
	}
	return fmt.Sprintf(i18n.T("%d 小时 %02d 分"), seconds/3600, seconds%3600/60)
}

// short keeps the first line of an error, not too long.
func short(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120]) + "…"
	}
	return s
}
