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
// leaves the connections that wait for it alone for a minute (it goes on
// looking: others that begin to wait end that minute). A probe that cannot
// be made tells nothing, either way.
//
// Whose fault. At the moment a stall is declared a few checks run side by
// side (Check* below): does the core still answer, does the network work
// without the proxy, does a fresh connection reach the node, does another
// node work. Verdict puts them together.
//
// What is not known is said so. A probe or a check that could not be made is
// neither an answer nor a failure (ErrSkip, ProbeNone), a reset that failed is
// not a reset, and a stall whose node could not be asked has no cause
// (VerdictUnknown) rather than a guessed one.
//
// Whose stall. A stall belongs to one connection, one node in use and one
// network. Each of them changing moves the monitor's generation on: what was
// going on ends there (a stall with that as its end, a suspicion without a
// trace), and a check or a reset that was begun before does nothing more.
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
// It is not an answer: nothing was measured.
var ErrSkip = errors.New("skip")

// ErrOneSession is the ErrSkip of CheckNode for a node whose server takes one
// session a login (an OpenVPN client, or a chain with one in it): a second
// connection of our own would throw the user's off, so the node is not asked
// again, and the stall stays without a cause.
var ErrOneSession = fmt.Errorf("%w: the node takes one session", ErrSkip)

// ErrNoSnapshot is what Env.Snapshot answers when the running core was started
// without the means to take one (the monitor was switched on after connecting).
var ErrNoSnapshot = errors.New("the running core has no debug pages")

// ResetScope is how much Env.Reset drops. Neither scope touches a direct
// connection, and neither resets the network.
type ResetScope int

const (
	// ResetNode: the connections that go through the node in use, and the
	// ones that node keeps open to its server. The first try.
	ResetNode ResetScope = iota + 1
	// ResetProxied: the connections through any node, and what every node
	// keeps open to its server. The second try.
	ResetProxied
)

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
	// Dest is where it goes (host:port), "" when not known. It is only
	// compared: connections that wait for the site a probe has just cleared
	// the node of are told from others that begin to wait.
	Dest string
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
	// UDP: the node reaches its server over UDP only (Hysteria, TUIC,
	// WireGuard …). Such a node going silent may be the network dropping UDP.
	UDP bool `json:"udp,omitempty"`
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
	// Snapshot is what every task of the core is doing right now;
	// ErrNoSnapshot when this core cannot be asked.
	Snapshot(ctx context.Context) (string, error)
	// Reset makes the running core drop connections that go through a node,
	// also the ones the node keeps open to its server: what is asked next
	// opens new ones. How many: see ResetScope. An error means it was not
	// done, and nothing is concluded from what follows.
	Reset(ctx context.Context, scope ResetScope) error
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
	// NoReport: not worth sending to us whatever the verdict says: the cause
	// is unknown because it could not be looked for (the node cannot be asked
	// again, or the stall ended before the checks did).
	NoReport bool `json:"noReport,omitempty"`
	// Interrupted: the program went away while the stall lasted; End is the
	// last moment the record was written.
	Interrupted bool `json:"interrupted,omitempty"`
}

// Reportable reports whether the record is worth sending to us.
func (r *Record) Reportable() bool { return Reportable(r.Verdict) && !r.NoReport }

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
	// as in Record
	EndedBy     string `json:"endedBy,omitempty"`
	NoReport    bool   `json:"noReport,omitempty"`
	Interrupted bool   `json:"interrupted,omitempty"`
}

func (r *Record) Brief() Brief {
	return Brief{ID: r.ID, Start: r.Start, End: r.End, Seconds: r.Seconds, Dur: r.Dur, Verdict: r.Verdict, Label: r.Label, Text: r.Text,
		EndedBy: r.EndedBy, NoReport: r.NoReport, Interrupted: r.Interrupted}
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
	recover   bool // connections that went dead may be dropped (Configure)
	connected bool
	paused    bool
	epoch     int
	// gen is the generation: it moves on whenever what a stall belongs to
	// does (the connection, the node in use, the network, a sleep). What runs
	// beside the ticks takes it along and does nothing once it has moved.
	gen      uint64
	calmWhy  string // what Calm was told
	logs     []logLine
	notes    []Note
	cur      *Record // the stall being probed or recorded; its fields are read and written under mu
	card     *Record
	lastCard time.Time
	calmFrom time.Time // Calm was called: grace from here
	said     []string  // the last lines of its own, for Debug
	looked   string    // what the last look found, for Debug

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
	bg              sync.WaitGroup  // the checks and resets that run beside the ticks
	quietKeys       map[string]bool // the connections that were waiting when a probe answered (calm)
	// quietBreaks: how often of late the watching was taken up again early (a
	// quiet time cut short, a probe that answered after others had failed)
	// and the next probe answered all the same. Three of them, and the quiet
	// time is kept in full; each one that is kept takes one off again.
	quietBreaks int
	brokeQuiet  bool      // the suspicion at hand began by cutting a quiet time short
	tailFails   int       // probes failing in a row after a recovery
	tailFailAt  time.Time // the first of them
	tailByProbe bool      // the stall ended by a probe that answered (not by new connections that did)
	gone        *Record   // a record the user cleared while it was still being drawn: not written again (under mu)
	dbg         debugView // what Tick last saw, for Debug (under mu)
	lastSave    time.Time // when the stall going on was last written down
	early       int       // looks that found trouble before anything was ever received
}

// debugView is the part of what only Tick touches that Debug tells of.
type debugView struct {
	phase, suspects, fails int
	seenOK                 bool
	looked                 string
}

// quietKeysMax: so many connections (or sites) are remembered as waiting for
// their own reasons.
const quietKeysMax = 64

// saveEvery: a stall that goes on is written down this often, so that one the
// program does not outlive still tells how long it had lasted.
const saveEvery = 30 * time.Second

// New makes a monitor that keeps its records in dir.
func New(env Env, dir string, tune Tuning) *Monitor {
	m := &Monitor{env: env, store: &Store{Dir: dir}, tune: tune, on: true, notify: true, recover: true, Clock: time.Now}
	// a stall the program did not outlive: its record says so from now on
	m.store.CloseInterrupted()
	return m
}

// Store gives the records.
func (m *Monitor) Store() *Store { return m.store }

// Configure turns the monitor and its cards on or off. recover: connections
// that went dead while a new one to the node works may be dropped (first the
// node's, then every proxied one); without it nothing is ever dropped, and
// the record only says what was found. The cards have no say in that.
func (m *Monitor) Configure(on, notify, recover bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	changed := m.notify && !notify && m.card != nil
	m.on, m.notify, m.recover = on, notify, recover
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
	m.gen++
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

// Calm tells that the node in use is another one now (the user's choice, a
// group's, a reload of the config): text says which. Whatever was going on
// was the other node's: a stall ends there with text as its end, a suspicion
// is dropped, a check or a reset still on its way does nothing more, and the
// watching starts over after the grace time.
func (m *Monitor) Calm(text string) {
	if m == nil {
		return
	}
	now := m.Clock()
	m.mu.Lock()
	m.calmFrom, m.calmWhy = now, text
	m.gen++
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
	calm, calmWhy := m.calmFrom, m.calmWhy
	m.calmFrom, m.calmWhy = time.Time{}, ""
	m.mu.Unlock()
	gap, first := now.Sub(m.lastTick), m.lastTick.IsZero()
	prev := m.lastTick
	m.lastTick = now
	defer func() {
		// A tick that took long (it waits for checks that hang) must not
		// read as a sleep at the next one: the time between two ticks is
		// counted from the end of the first.
		if end := m.Clock(); end.After(now) {
			m.lastTick = end
		}
		m.mu.Lock()
		m.dbg = debugView{m.phase, m.suspects, m.fails, m.seenOK, m.looked}
		m.mu.Unlock()
	}()

	if !on || !connected || paused || epoch != m.seenEpoch {
		// the connection went away, or is another one: what was going on ends here
		if m.phase != phaseWatch {
			why := i18n.T("连接被断开或重新连接")
			switch {
			case !on:
				why = i18n.T("关闭了断流监控")
			case connected && paused && epoch == m.seenEpoch:
				why = i18n.T("监控暂停了")
			}
			m.newGen() // (switched off, paused: Connected has moved it on by itself)
			m.stop(now, why)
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
		m.newGen()
		if m.phase != phaseWatch {
			m.stop(prev, i18n.T("设备休眠"))
		}
		m.reset()
		m.grace = now.Add(m.tune.Grace)
		return
	}
	// Another node, another network: in whatever phase. (Once they only
	// counted while watching: a probe that had failed before the switch was
	// held against the new node, which was declared stalled within its grace
	// time and had its connections dropped.)
	if !calm.IsZero() {
		if calmWhy == "" {
			calmWhy = i18n.T("切换了节点")
		}
		m.restart(now, calmWhy)
	}
	if key := m.env.Network(); key != m.netKey {
		if m.netKey != "" && key != "" {
			m.note(now, i18n.T("网络发生了变化"))
			m.newGen()
			m.restart(now, i18n.T("网络发生了变化"))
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

// newGen moves the generation on.
func (m *Monitor) newGen() {
	m.mu.Lock()
	m.gen++
	m.mu.Unlock()
}

// current reports whether gen is still the generation.
func (m *Monitor) current(gen uint64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.gen == gen
}

// restart: what was being looked at is another node's or another network's
// business now. A declared stall ends here, with why; a suspicion is
// dropped; the watching starts over after the grace time.
func (m *Monitor) restart(now time.Time, why string) {
	if m.phase != phaseWatch {
		m.stop(now, why)
	}
	seen := m.seenOK
	m.reset()
	m.seenOK = seen // (this connection has passed traffic: that stays true)
	m.grace = now.Add(m.tune.Grace)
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
	m.quietKeys, m.tailFails, m.tailFailAt, m.lastSave, m.early = nil, 0, time.Time{}, time.Time{}, 0
	m.quietBreaks, m.brokeQuiet = 0, false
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
	return fmt.Sprintf("on=%v recover=%v connected=%v paused=%v gen=%d phase=%d seenOK=%v suspects=%d fails=%d | last look: %s | %s",
		m.on, m.recover, m.connected, m.paused, m.gen, m.dbg.phase, m.dbg.seenOK, m.dbg.suspects, m.dbg.fails, m.dbg.looked, strings.Join(m.said, " ; "))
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
	if now.Before(m.grace) || now.Sub(m.lastSample) < m.tune.SampleEvery {
		return
	}
	// A probe answered a short while ago: the connections that were waiting
	// then wait for their site, not for the node, and are left alone for a
	// while. The looking goes on all the same: when others begin to wait,
	// that is news, and the quiet time ends. (Once nothing was looked at
	// until it was over, a minute at first and up to ten: a stall that began
	// right after an answered probe was found that much later.)
	quiet := now.Before(m.quiet)
	if !quiet && !m.quiet.IsZero() {
		// a quiet time that was kept in full: see quietBreaks
		m.quiet, m.quietBreaks = time.Time{}, max(0, m.quietBreaks-1)
	}
	// (not for ever: when the watching was taken up early three times and
	// each time the probe answered, the quiet time is kept)
	mayBreak := m.quietBreaks < 3
	m.lastSample = now
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	conns, err := m.env.Conns(ctx)
	cancel()
	if err != nil {
		// (a core that stops answering is news in a quiet time as well)
		if quiet && !mayBreak {
			return
		}
		m.silent++
		m.looked = now.Format("15:04:05") + " no answer: " + short(m.env.Redact(err.Error()))
		m.sample(now, ProbeNone)
		if m.silent >= m.tune.Suspects {
			switch {
			case !m.seenOK:
				m.never()
			default:
				if quiet {
					m.quiet, m.brokeQuiet = time.Time{}, true
				}
				m.begin(now, now, 0, i18n.T("内核没有回应，开始探测"))
			}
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
	if quiet {
		if flowing || !mayBreak || !m.track.others(m.quietKeys) {
			if flowing {
				m.seenOK = true
				m.sample(now, ProbeOK)
			} else {
				m.sample(now, ProbeNone)
			}
			return
		}
		m.say(i18n.T("又有别的连接收不到数据，重新观察"))
		m.quiet, m.suspects, m.brokeQuiet = time.Time{}, 0, true
	}
	switch {
	case flowing:
		m.seenOK = true
		m.suspects, m.brokeQuiet = 0, false
		m.sample(now, ProbeOK)
	case pending == 0 || !m.seenOK:
		// nothing in the table says nothing: between two tries there is none
		if now.Sub(m.lastWait) > m.tune.Window {
			m.suspects = 0
		}
		if pending > 0 {
			m.never()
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

// never: connections wait, or the core is silent, and nothing has been
// received since connecting. A node that never worked is a bad node, not a
// stall, and nothing is probed; the log gets one line, so that it shows the
// monitor saw it.
func (m *Monitor) never() {
	if m.early++; m.early == 3 {
		m.say(i18n.T("连接后还没有收到过数据：这不算断流，不探测"))
	}
}

// begin starts probing.
func (m *Monitor) begin(now, since time.Time, pending int, why string) {
	m.open(now, since, pending, why)
	m.probe(now)
}

// open makes the record of a suspicion; the probing is the caller's.
func (m *Monitor) open(now, since time.Time, pending int, why string) {
	m.say(why)
	m.phase = phaseProbe
	m.fails, m.firstFail, m.lastProbe, m.declared = 0, time.Time{}, time.Time{}, false
	m.suspectAt = since
	m.freshFrom = now
	m.tailFails, m.lastSave = 0, time.Time{}
	m.forgetResets()
	rec := &Record{Pending: pending, Probes: append([]Probe(nil), m.samples...)}
	m.mu.Lock()
	m.cur = rec
	m.mu.Unlock()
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
	if m.declared && now.Sub(m.lastSave) >= saveEvery {
		m.mu.Lock()
		rec := m.cur
		rec.Seconds = int(now.Unix() - rec.Start)
		rec.Dur = Duration(rec.Seconds)
		m.mu.Unlock()
		m.lastSave = now
		m.save(rec, now)
	}
	// The probe takes seconds, and the node, the connection or the network
	// may change while it is on its way. Then it has asked a way that is no
	// more, or half of each: it is not counted, and nothing is done on its
	// word. The tick that follows ends what was going on. (Once the
	// generation was read after the probe: a switch during it was not seen,
	// and the stall was declared, or the second reset made, for the new node.)
	m.mu.Lock()
	gen := m.gen
	m.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), m.tune.ProbeTimeout)
	_, err := m.env.Check(ctx, CheckPath)
	cancel()
	if m.moved(gen) {
		return
	}
	// The probe asks one way in and a test address or two. When connections
	// opened since then got their answers through the node, the way works
	// and it is the probe that does not: no stall, or the end of one.
	if err == nil || m.answered(now) {
		m.addProbe(now, ProbeOK)
		if !m.declared {
			if err == nil {
				m.say(i18n.T("探测正常：不是断流"))
			} else {
				m.say(i18n.T("探测没有回应，但新开的连接收到了数据：不是断流"))
			}
			if err == nil && m.fails > 0 && m.quietBreaks < 3 {
				// It answered after it had failed: a way that comes and
				// goes, not a site that is down. Nothing that waits is
				// excused, and the watching goes on at once.
				m.brokeQuiet = true
				m.calm(now, false)
				m.quiet, m.quietKeys = time.Time{}, nil
				return
			}
			m.calm(now, true)
			return
		}
		m.recovered(now, err == nil)
		return
	}
	if errors.Is(err, ErrSkip) {
		// Not measured: that is neither an answer nor a failure. A suspicion
		// goes back to being watched, a stall stays open. (Once this counted
		// as an answer, and a stall was written down as recovered by a probe
		// that had not been made.)
		m.addProbe(now, ProbeNone)
		if !m.declared {
			m.say(i18n.T("这次没法探测，继续观察"))
			m.calm(now, false)
		}
		return
	}
	m.fails++
	m.addProbe(now, ProbeFail)
	if m.firstFail.IsZero() {
		m.firstFail = now
	}
	// the node's connections were dropped and it is still stuck: once, every
	// proxied connection is dropped; and when that did not help either, the
	// node is asked once more, to tell a node that comes and goes from a core
	// that cannot get through
	m.mu.Lock()
	again, confirm := false, false
	rec := m.cur
	// (only for the stall the connections were dropped for, and only probes
	// that began a moment after the drop was done: one begun before it, or
	// while a tunnel was still coming up again, says nothing about the drop)
	if m.declared && m.resetFor != nil && m.resetFor == m.cur && !m.resetAt.IsZero() && now.Sub(m.resetAt) >= m.tune.ProbeEvery {
		switch m.resetStage {
		case 1:
			if m.failsAfterReset++; m.failsAfterReset >= 2 {
				if m.recover {
					m.resetStage, m.failsAfterReset, again = 2, 0, true
					m.resetAt = time.Time{}
				} else {
					// switched off since: nothing more is dropped, and nothing
					// is concluded from what was
					m.resetStage, m.failsAfterReset, m.resetFor, m.resetAt = 0, 0, nil, time.Time{}
				}
			}
		case 2:
			if m.failsAfterReset++; m.failsAfterReset >= 2 {
				m.resetStage, confirm = 3, true
			}
		}
	}
	m.mu.Unlock()
	if again {
		m.bg.Add(1)
		go m.resetAll(rec, gen, m.Clock())
	}
	if confirm && rec != nil {
		m.say(i18n.T("重置后仍然不通，再测一次当前节点"))
		m.checksDone = make(chan struct{})
		m.bg.Add(1)
		go m.confirm(rec, m.checksDone, gen, m.Clock())
	}
	m.say(fmt.Sprintf(i18n.T("探测 #%d 失败：%s"), m.fails, short(m.env.Redact(err.Error()))))
	if !m.declared && m.fails >= m.tune.Fails {
		m.declare(now, gen)
	}
}

// moved reports whether what a stall belongs to has changed since gen was
// read: the generation, or the network (which only a tick notices).
func (m *Monitor) moved(gen uint64) bool {
	if !m.current(gen) {
		return true
	}
	key := m.env.Network()
	return key != "" && m.netKey != "" && key != m.netKey
}

// overslept reports whether more time has passed since start than what was
// begun then can have taken: the device slept meanwhile, and what was found
// is from before. (Only a tick notices a sleep; the checks may end before
// the first one after it.)
func (m *Monitor) overslept(start time.Time) bool {
	return m.Clock().Round(0).Sub(start.Round(0)) > 2*m.tune.CheckTimeout+15*time.Second
}

// resetAll is the second try for connections that went dead: every connection
// through a proxy is dropped. When that cannot be done, it was not done: the
// record says so, and the probes that follow are not held against the core.
// (Once the error was ignored, and a reset that never happened led on to "the
// core is stuck".)
func (m *Monitor) resetAll(rec *Record, gen uint64, start time.Time) {
	defer m.bg.Done()
	m.mu.Lock()
	stale := m.gen != gen || m.cur != rec || rec.End != 0
	m.mu.Unlock()
	if stale || m.overslept(start) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err := m.env.Reset(ctx, ResetProxied)
	cancel()
	at := m.Clock()
	// (said whatever happens next: a reset that was made is in the log, also
	// when the node was switched while it was on its way)
	if err != nil {
		m.note(at, i18n.T("重置没有成功"))
		m.say(i18n.T("重置没有成功：") + short(m.env.Redact(err.Error())))
	} else {
		m.note(at, i18n.T("已重置全部代理连接"))
		m.say(i18n.T("仍然不通，已重置全部代理连接"))
	}
	m.mu.Lock()
	if m.gen != gen || m.cur != rec || m.resetStage != 2 {
		m.mu.Unlock()
		return
	}
	if err != nil {
		m.resetStage, m.failsAfterReset, m.resetFor, m.resetAt = 0, 0, nil, time.Time{}
		if rec.Verdict == VerdictConn {
			rec.Text = explain(VerdictConn, rec.Checks, told{snapshot: rec.Snapshot, how: connLeft})
		}
	} else {
		m.resetAt = at
	}
	m.mu.Unlock()
	m.save(rec, at)
	m.env.Changed(m.State())
}

// calm goes back to watching after a suspicion that was none. Some site does
// not answer and something keeps trying: it is looked into less and less
// often (longer: each time the quiet time is twice as long; not after a probe
// that could not be made, which has told nothing).
func (m *Monitor) calm(now time.Time, longer bool) {
	m.forgetResets()
	m.phase = phaseWatch
	m.suspects, m.silent = 0, 0
	if m.quietFor < m.tune.Quiet {
		m.quietFor = m.tune.Quiet
	}
	m.quiet = now.Add(m.quietFor)
	if longer {
		m.quietFor = min(2*m.quietFor, max(m.tune.QuietMax, m.tune.Quiet))
	}
	// the connections that wait now are the ones this is about: see watch
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	if conns, err := m.env.Conns(ctx); err == nil {
		m.track.feed(conns, now, m.tune.PendingAge)
		m.lastSample = now
	}
	cancel()
	// A suspicion that began by cutting a quiet time short, and was none
	// again: what waits now is added to what waited before (several sites
	// that are down, tried in turn, are then all known), and it is counted.
	if m.brokeQuiet {
		m.quietBreaks++
	} else {
		m.quietKeys = nil
	}
	m.brokeQuiet = false
	if m.quietKeys == nil {
		m.quietKeys = map[string]bool{}
	}
	for _, k := range m.track.waiting {
		if len(m.quietKeys) >= quietKeysMax {
			break
		}
		m.quietKeys[k] = true
	}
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
func (m *Monitor) declare(now time.Time, gen uint64) {
	m.declared = true
	m.freshFrom = now
	m.forgetResets()
	m.quietFor = m.tune.Quiet
	m.quietBreaks, m.brokeQuiet = 0, false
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
	// (the record is in the list from now on: it says that it is being looked into)
	rec.Label, rec.Text = VerdictName(""), Explain("", nil, false)
	m.mu.Unlock()
	m.say(i18n.T("记为断流，开始对照"))
	// written down from here on, not only when it is over: a stall may
	// outlast the program
	m.lastSave = now
	m.save(rec, now)
	m.checksDone = make(chan struct{})
	m.bg.Add(1)
	go m.runChecks(rec, m.checksDone, gen, m.Clock())
	m.env.Changed(m.State())
}

// save writes the record as it stands. A record that cannot be written is
// said in the log: it is the one thing a stall leaves behind.
func (m *Monitor) save(rec *Record, now time.Time) {
	m.mu.Lock()
	gone := m.gone == rec
	m.mu.Unlock()
	if gone {
		return // the user cleared it: see Clear
	}
	m.fill(rec, now)
	if err := m.store.Save(rec, &m.mu); err != nil {
		m.say(i18n.T("断流记录没有存下：") + short(m.env.Redact(err.Error())))
	}
}

// Clear removes every record and puts the card away. The record of a stall
// that is going on stays (it would be written again in a moment, and the
// card that follows leads to it); one that has ended and is only being
// drawn to its end goes, and is not written again.
func (m *Monitor) Clear() {
	if m == nil {
		return
	}
	m.mu.Lock()
	keep := ""
	if rec := m.cur; rec != nil && rec.Start != 0 {
		if rec.End == 0 {
			keep = rec.ID
		} else {
			m.gone = rec
		}
	}
	m.card = nil
	m.mu.Unlock()
	m.store.clear(keep)
	m.env.Changed(m.State())
}

// Wait waits for the checks and resets that run beside the ticks: for an
// orderly end, after the ticking has stopped.
func (m *Monitor) Wait() {
	if m != nil {
		m.bg.Wait()
	}
}

// runChecks makes the checks side by side, then puts them together. gen: the
// generation they are made for; once it has moved, what they found is about
// another node or another network, and nothing is done with it. start: when
// they were begun (overslept).
func (m *Monitor) runChecks(rec *Record, done chan struct{}, gen uint64, start time.Time) {
	defer m.bg.Done()
	defer close(done)
	kinds := []string{CheckCore, CheckDirect, CheckNode, CheckOther, CheckDNS, CheckPort}
	res := make([]Check, len(kinds)+1)
	errs := make([]error, len(kinds)+1)
	var wg sync.WaitGroup
	one := func(i int, kind string) {
		defer wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), m.tune.CheckTimeout)
		defer cancel()
		ms, err := m.env.Check(ctx, kind)
		res[i], errs[i] = m.result(kind, ms, err), err
	}
	for i, k := range kinds {
		wg.Add(1)
		go one(i, k)
	}
	wg.Wait()
	// once more the way the traffic goes: a short break may be over by now
	wg.Add(1)
	one(len(kinds), CheckPath)
	// the control interface had a second or two to answer: a core that is
	// busy is asked once more before it is called silent
	if !res[0].OK && !res[0].Skip {
		wg.Add(1)
		one(0, CheckCore)
	}
	if !m.current(gen) || m.overslept(start) {
		return
	}
	var kept []Check
	for _, c := range res {
		if !c.Skip {
			kept = append(kept, c)
			m.say(i18n.T("对照：") + c.Label + " · " + c.Result)
		}
	}
	v := Verdict(res)
	m.mu.Lock()
	tell := told{udp: rec.Info.UDP}
	m.mu.Unlock()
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
			tell.snapshot = true
		} else if errors.Is(err, ErrNoSnapshot) {
			m.note(m.Clock(), i18n.T("没有快照：监控是连接后才打开的"))
		}
	}
	// The core holds connections that go nowhere while a new one to the node
	// works (one shared connection gone dead carries every request with
	// it): it is told to drop the ones of that node, so that what is asked
	// next opens new ones. After the snapshot, which shows them as they were
	// stuck. Whether the program is at fault shows afterwards: when that does
	// not help (probe, confirm). Only when the user lets it: see Configure.
	// (not for a stall that ended while the checks ran: the way works again,
	// and dropping its connections now would be the only harm done)
	m.mu.Lock()
	over := rec.End != 0 || m.cur != rec
	recover, stale := m.recover, m.gen != gen
	m.mu.Unlock()
	if stale || m.overslept(start) {
		return
	}
	reset := false
	tell.how = connOver
	if v == VerdictConn && !over {
		if !recover {
			tell.how = connOff
			m.say(i18n.T("自动恢复关着，没有重置连接"))
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err := m.env.Reset(ctx, ResetNode)
			cancel()
			if reset = err == nil; reset {
				tell.how = connReset
				m.note(m.Clock(), i18n.T("已重置当前节点的连接"))
				m.say(i18n.T("已重置当前节点的连接"))
			} else {
				tell.how = connLeft
				m.note(m.Clock(), i18n.T("重置没有成功"))
				m.say(i18n.T("重置没有成功：") + short(m.env.Redact(err.Error())))
			}
		}
	}
	text, noReport := explain(v, res, tell), false
	// the node was not asked: then there is no telling the node from the
	// core, and nothing for us to learn from the record either
	if v == VerdictUnknown && res[2].Skip {
		noReport = true
		if errors.Is(errs[2], ErrOneSession) {
			text = i18n.T("这种节点连接着的时候没法单独再测，判断不出原因。")
		}
	}
	m.mu.Lock()
	if m.gen != gen {
		m.mu.Unlock()
		return
	}
	if reset {
		// (probe: every proxied connection is dropped when this was not enough)
		m.resetStage, m.failsAfterReset, m.resetFor, m.resetAt = 1, 0, rec, m.Clock()
	}
	rec.Checks = kept
	rec.Snapshot, rec.Reset = tell.snapshot, reset
	rec.Verdict, rec.Label, rec.Text, rec.NoReport = v, VerdictName(v), text, noReport
	showing := m.cur == rec || m.card == rec
	m.mu.Unlock()
	m.save(rec, m.Clock())
	if showing {
		m.env.Changed(m.State())
	}
}

// confirm: the connections were dropped twice and the probes still fail.
// The node is asked once more by a connection of its own (and the network
// without the proxy): only when that still works is it the running core that
// cannot get through.
func (m *Monitor) confirm(rec *Record, done chan struct{}, gen uint64, start time.Time) {
	defer m.bg.Done()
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
		// between a probe and this check is a node that came back; and a way
		// that cannot be asked has told nothing.)
		ctx, cancel := context.WithTimeout(context.Background(), m.tune.CheckTimeout)
		_, err := m.env.Check(ctx, CheckPath)
		cancel()
		if err == nil || errors.Is(err, ErrSkip) {
			return
		}
	}
	again := node
	again.Kind, again.Label = CheckAgain, CheckName(CheckAgain)
	if m.overslept(start) {
		return
	}
	m.mu.Lock()
	// (another node or network since: not this stall's answer any more; a
	// stall that ended by itself meanwhile was the connections after all; and
	// one whose second reset turned out not to have been done proves nothing)
	if m.gen != gen || rec.Verdict != VerdictConn || rec.End != 0 || m.resetFor != rec || m.resetStage != 3 {
		m.mu.Unlock()
		return
	}
	all := append(append([]Check(nil), rec.Checks...), again)
	rec.Checks = all
	rec.Verdict, rec.Label = v, VerdictName(v)
	rec.Text = explain(v, append(all, node), told{snapshot: rec.Snapshot, how: connLeft, udp: rec.Info.UDP})
	showing := m.cur == rec || m.card == rec
	m.mu.Unlock()
	m.say(i18n.T("对照：") + again.Label + " · " + again.Result)
	m.save(rec, m.Clock())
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
		c.Err = short(m.env.Redact(err.Error()))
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

// recovered: a stall is over. byProbe: the probe itself answered; otherwise
// new connections got their answers while the probe still failed.
func (m *Monitor) recovered(now time.Time, byProbe bool) {
	m.mu.Lock()
	rec := m.cur
	rec.End = now.Unix()
	rec.Seconds = int(rec.End - rec.Start)
	rec.Dur = Duration(rec.Seconds)
	// A core that cannot get through stays that way until it is started
	// again. One that is through again by itself had connections that took
	// long to come back: the node's line after all.
	if rec.Verdict == VerdictStuck {
		rec.Verdict, rec.Label, rec.Text = VerdictConn, VerdictName(VerdictConn), explain(VerdictConn, rec.Checks, told{snapshot: rec.Snapshot, how: connOver})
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
	m.tailFails, m.tailByProbe = 0, byProbe
	m.save(rec, now)
	m.env.Changed(m.State())
}

func (m *Monitor) tail(now time.Time) {
	if now.Sub(m.lastProbe) >= m.tune.TailEvery && now.Before(m.tailUntil) {
		last := m.lastProbe
		m.lastProbe = now
		m.mu.Lock()
		gen := m.gen
		m.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), m.tune.ProbeTimeout)
		_, err := m.env.Check(ctx, CheckPath)
		cancel()
		if m.moved(gen) {
			return // see probe
		}
		// (connections opened since the probe before this one that got their
		// answers: the way works, whatever the probe says)
		m.freshFrom = last
		switch {
		case err == nil:
			m.addProbe(now, ProbeOK)
			m.tailFails = 0
		case errors.Is(err, ErrSkip):
			m.addProbe(now, ProbeNone) // not measured is not failed
		case m.answered(now):
			m.addProbe(now, ProbeOK)
			m.tailFails = 0
		default:
			m.addProbe(now, ProbeFail)
			if m.tailFails++; m.tailFails == 1 {
				m.tailFailAt = now
			}
			// (Only when the probe can be believed: a stall that ended
			// because connections got their answers while the probe went on
			// failing has a probe that tells nothing here, and the tail
			// only draws it. Else every pause in the traffic made a new
			// stall of a probe that never answers through this node.)
			if m.tailFails >= 2 && m.tailByProbe {
				// Down again: that is another stall, not the tail of this
				// one. Its record begins with the two probes that found it,
				// and the next one that fails declares it. (Once the tail
				// only drew them, and the watching began anew afterwards:
				// such a stall was found most of a minute late.)
				since := m.tailFailAt
				m.finish(now, true)
				m.open(now, since, 0, i18n.T("恢复后又不通了，重新探测"))
				m.fails, m.firstFail, m.lastProbe = 2, since, now
				m.freshFrom = since
				m.mu.Lock()
				m.cur.Probes = []Probe{{since.Unix(), ProbeFail}, {now.Unix(), ProbeFail}}
				m.mu.Unlock()
				return
			}
		}
	}
	if now.Before(m.tailUntil) {
		return
	}
	m.finish(now, true)
}

// stop ends what is going on because the connection, the node, the network
// or the device changed, not because a probe answered. The generation has
// moved on by then: checks still on their way will not be heard.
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
	m.finish(now, false)
}

// finish writes the record down for good. wait: its checks may still be on
// their way and are waited for (not after stop: they will not be heard).
func (m *Monitor) finish(now time.Time, wait bool) {
	m.mu.Lock()
	rec := m.cur
	m.mu.Unlock()
	if rec == nil || rec.Start == 0 {
		return
	}
	// the checks are long done by now; a core that hangs must not hold this up
	if wait && m.checksDone != nil {
		select {
		case <-m.checksDone:
		case <-time.After(m.tune.CheckTimeout + 8*time.Second):
		}
	}
	m.mu.Lock()
	if rec.Verdict == "" {
		rec.Verdict, rec.Label, rec.Text = VerdictUnknown, VerdictName(VerdictUnknown), Explain(VerdictUnknown, nil, false)
		if !wait {
			// it ended before it was looked into: there is nothing in it to learn from
			rec.Text, rec.NoReport = i18n.T("还没来得及判断原因就结束了。"), true
		}
	}
	m.cur = nil
	m.mu.Unlock()
	m.save(rec, now)
	m.store.Prune(m.tune.Keep, m.tune.KeepFor, now)
	m.phase = phaseWatch
	m.declared = false
	m.suspects, m.silent, m.fails = 0, 0, 0
	m.firstFail, m.suspectAt = time.Time{}, time.Time{}
	m.samples, m.tailFails = nil, 0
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

// tracker remembers what each connection had sent and received at the last
// look.
type tracker struct {
	seen    map[string]connSeen
	waiting []string // the connections that were waiting at the last look: where they go, or which they are
}

type connSeen struct {
	down, up int64
	first    time.Time
	sent     int // looks at which it had sent more and received nothing, since it last received
}

// feed takes the connections as they are now. pending: connections through
// a proxy that wait: a TCP connection that has received nothing for age, or
// any connection that went on sending over two looks while nothing came back
// (one that got stuck half way; UDP, which has no handshake to wait for).
// flowing: one of them has received something since the last look.
func (t *tracker) feed(conns []Conn, now time.Time, age time.Duration) (pending int, flowing bool) {
	next := make(map[string]connSeen, len(conns))
	started := t.seen != nil
	t.waiting = nil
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
		seen, waits := connSeen{down: c.Down, up: c.Up, first: first}, false
		switch {
		case known && c.Down > prev.down:
			flowing = true
		case !known && started && c.Down > 0:
			flowing = true // opened and answered since the last look
		case c.TCP && c.Down == 0 && now.Sub(first) >= age:
			waits = true
		case known && c.Up > prev.up:
			// (twice: one look may fall between a request and its answer. A
			// connection that only sends, an upload, looks the same: that
			// costs a probe, which answers.)
			seen.sent = prev.sent + 1
			waits = seen.sent >= 2
		case known:
			seen.sent = prev.sent
		}
		next[c.ID] = seen
		if waits {
			pending++
			key := c.Dest
			if key == "" {
				key = c.ID
			}
			t.waiting = append(t.waiting, key)
		}
	}
	t.seen = next
	return pending, flowing
}

// others reports whether a connection waits that is not one of known.
func (t *tracker) others(known map[string]bool) bool {
	for _, k := range t.waiting {
		if !known[k] {
			return true
		}
	}
	return false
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
	case bad(CheckCore) && good(CheckPath):
		// The control interface was silent while the traffic passes: a core
		// that was busy for a moment, not one that is gone. The row stays in
		// the record.
		return VerdictBlip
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
	return explain(v, checks, told{snapshot: snapshot})
}

// What became of connections that went dead (VerdictConn).
const (
	connReset = iota // the core was told to drop them
	connLeft         // it was told and could not: connecting again does it
	connOver         // the way was through again before anything was done
	connOff          // the user does not want them dropped: connecting again does it
)

// told is what explain knows beside the checks.
type told struct {
	snapshot bool // the core's tasks were kept
	how      int  // one of the conn* values (VerdictConn)
	udp      bool // the node reaches its server over UDP only (VerdictNode)
}

// explain is Explain.
func explain(v string, checks []Check, t told) string {
	by := map[string]Check{}
	for _, c := range checks {
		if !c.Skip {
			by[c.Kind] = c
		}
	}
	snapshot, how := t.snapshot, t.how
	kept := ""
	if snapshot {
		kept = i18n.T("已经存下内核当时的运行快照。")
	}
	switch v {
	case VerdictNet:
		return i18n.T("不走代理也连不上：是这台设备的网络断了，和节点、NextBox 都没有关系。")
	case VerdictNode:
		// A server that is down and a network that drops UDP look the same
		// from here: for a node that is carried over UDP both are said.
		udp := ""
		if t.udp {
			udp = i18n.T("这种节点走 UDP，也可能是当前网络拦了 UDP，可以换个网络试试。")
		}
		if o, ok := by[CheckOther]; ok && o.OK {
			return i18n.T("直连正常，别的节点也正常，只有当前节点连不上。可以换个节点，或者联系机场。") + udp
		} else if ok {
			return i18n.T("直连正常，当前节点连不上，试过的另一个节点也不通：可能是机场或线路的问题。") + udp
		}
		return i18n.T("直连正常，当前节点连不上。可以换个节点试试。") + udp
	case VerdictCore:
		return i18n.T("内核没有回应控制接口。这多半是程序的问题，请反馈给我们。") + kept
	case VerdictSlow:
		return fmt.Sprintf(i18n.T("当前节点能连上，但回应用了 %.1f 秒：是节点或线路太慢。可以换个节点。"), float64(by[CheckNode].Ms)/1000)
	case VerdictConn:
		switch how {
		case connLeft:
			return i18n.T("到这个节点的旧连接断了，新开一条是通的。重置没有成功，重新连接可以恢复。")
		case connOff:
			return i18n.T("到这个节点的旧连接断了，新开一条是通的。自动恢复关着，没有动连接，重新连接可以恢复。")
		case connOver:
			return i18n.T("到这个节点的旧连接断了，新开一条是通的，之后自己恢复了。偶尔出现不用管，经常出现可以换个节点。")
		}
		return i18n.T("到这个节点的旧连接断了，新开一条是通的，已自动重新连接。偶尔出现不用管，经常出现可以换个节点。")
	case VerdictBlip:
		if c, ok := by[CheckCore]; ok && !c.OK {
			return i18n.T("探测时不通，检查时已经恢复：多半是节点或网络的短暂波动。") + i18n.T("内核的控制接口当时没有回应，流量是通的。")
		}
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

// short keeps the first line of an error, not too long. It is cut between
// words: half a name or half an address would not be known for one any more
// by what hides them (MaskHosts, and the app's own redaction before it).
func short(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	r := []rune(s)
	if len(r) <= 120 {
		return s
	}
	cut := 120
	for cut > 0 && r[cut] != ' ' {
		cut--
	}
	if cut == 0 {
		cut = 120 // one word, longer than that
	}
	return strings.TrimRight(string(r[:cut]), " ") + "…"
}
