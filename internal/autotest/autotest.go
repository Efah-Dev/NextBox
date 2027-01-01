// Package autotest runs the tests of the automatic policy groups (分组代理:
// 延迟最低 and 下载最快) on NextBox's own clock instead of the core's.
//
// The core tests an urltest group every interval and, when the network
// changes, once more right away, but it keeps its interval running: a group
// tested 10 minutes apart could be tested again a minute after a network
// change. Its clock cannot be reset from outside, so config.Build gives the
// groups an interval that never comes (CoreInterval) and NextBox asks for
// each test: every interval or at the group's daily times, and when the
// network changes (after Settle, for the new network to work), after which
// an interval starts again. The core still picks the fastest member of a
// latency group after a test (with its tolerance); a download-speed group is
// a selector whose member NextBox picks (Candidates, Choose).
package autotest

import (
	"slices"
	"sync"
	"time"
)

// CoreInterval is the urltest interval written into the config: the core's
// own clock, which NextBox replaces.
const CoreInterval = 24 * time.Hour

// Settle is how long a network change waits before the groups are tested:
// several changes in a row (Wi-Fi going away, cellular coming up) are one.
var Settle = 2 * time.Second

// StartDelay is how long after the start a group that asks for it (Now) is
// tested: the core has started its outbounds.
var StartDelay = 3 * time.Second

// Late is how long after a daily time its test may still run: a computer or
// phone asleep at that time tests when it wakes, unless it is much later.
var Late = 2 * time.Hour

// tick is how often the daily times are looked at. Their timers follow the
// wall clock this way: a phone's monotonic clock stops while it sleeps.
var tick = 30 * time.Second

// now is the wall clock (tests replace it).
var now = time.Now

// Group is an automatic policy group in the running core.
type Group struct {
	Tag    string        // its outbound
	Policy int64         // its store.Policy ID
	Every  time.Duration // its test interval, when it has no daily times
	Times  []int         // its daily times, minutes after midnight (local time)
	// Speed: a download-speed group (a selector NextBox picks the member of),
	// with its members' outbounds by node ID; Now asks for a test right after
	// the start (it has never been tested).
	Speed   bool
	Members map[int64]string
	Now     bool
	// Fallback: a fallback group (a selector NextBox moves to the first
	// member in Order that works); its members are in Members too.
	Fallback bool
	Order    []int64
	// HasPick: a download-speed group that picked a member before; its
	// test at the start only checks the latency (the download test keeps
	// its schedule)
	HasPick bool
	// Pinned: the member the user fixed (store.Policy.Pinned). The group is a
	// selector; its tests only measure the latency and keep that member.
	Pinned int64
}

// StartLatencyOnly reports whether a test of g for why measures only the
// latency: after a network change, for a fallback group, and at the start
// of a download-speed group that has a pick already.
func (g Group) StartLatencyOnly(why Why) bool {
	return why == Network || g.Fallback || (why == Started && g.HasPick)
}

// Picked reports whether NextBox picks the group's member (download speed,
// fallback) rather than the core.
func (g Group) Picked() bool { return g.Speed || g.Fallback || g.Pinned != 0 }

// ChooseFirst is the first member in order that answered the latency test,
// 0 when none did: a fallback group.
func ChooseFirst(order []int64, latency map[int64]int) int64 {
	for _, id := range order {
		if latency[id] > 0 {
			return id
		}
	}
	return 0
}

// Why a group is tested.
type Why int

const (
	Scheduled Why = iota // its interval passed, or one of its daily times came
	Network              // the network changed: a download-speed group only checks its member still works
	Started              // the group asked for a test at the start (Now)
)

// Clock tests the groups it was started with until Stop.
type Clock struct {
	test func(Group, Why)

	mu      sync.Mutex
	groups  []*group
	settle  *time.Timer
	ticker  *time.Ticker
	stopped bool
	// done is closed by Stop: a stopped ticker sends nothing more and its
	// channel is never closed, so the goroutine reading it (watchTimes)
	// stayed for good, one for every connection with a daily group
	done chan struct{}
}

type group struct {
	Group
	timer *time.Timer // interval groups
	last  time.Time   // daily groups: the daily time tested last
}

// Start begins the schedules of the groups; test tests one group (it may
// block until the test is done). A clock without groups does nothing.
func Start(groups []Group, test func(Group, Why)) *Clock {
	c := &Clock{test: test, done: make(chan struct{})}
	daily := false
	// a short interval can fire before its timer is stored: fire waits for the lock
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, g := range groups {
		if g.Tag == "" || (g.Every <= 0 && len(g.Times) == 0) {
			continue
		}
		e := &group{Group: g}
		if len(g.Times) > 0 {
			// a time that has already passed today is not tested now
			e.last = lastDue(g.Times, now())
			daily = true
		} else {
			e.timer = time.AfterFunc(g.Every, func() { c.fire(e) })
		}
		if g.Now {
			time.AfterFunc(StartDelay, func() { c.run(e, Started) })
		}
		c.groups = append(c.groups, e)
	}
	if daily {
		c.ticker = time.NewTicker(tick)
		go c.watchTimes(c.ticker)
	}
	return c
}

// lastDue is the latest daily time at or before t.
func lastDue(times []int, t time.Time) time.Time {
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	for i := len(times) - 1; i >= 0; i-- {
		if at := day.Add(time.Duration(times[i]) * time.Minute); !at.After(t) {
			return at
		}
	}
	// before the first time of today: the last time of yesterday
	return day.AddDate(0, 0, -1).Add(time.Duration(times[len(times)-1]) * time.Minute)
}

// NextTime is when a group with these daily times is tested next after t.
func NextTime(times []int, t time.Time) time.Time {
	if len(times) == 0 {
		return time.Time{}
	}
	times = slices.Sorted(slices.Values(times))
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	for _, m := range times {
		if at := day.Add(time.Duration(m) * time.Minute); at.After(t) {
			return at
		}
	}
	return day.AddDate(0, 0, 1).Add(time.Duration(times[0]) * time.Minute)
}

func (c *Clock) watchTimes(t *time.Ticker) {
	for {
		select {
		case <-t.C:
			c.checkTimes()
		case <-c.done:
			return
		}
	}
}

// checkTimes tests the daily groups whose time has come since they were
// last tested (once, however many times passed while asleep).
func (c *Clock) checkTimes() {
	t := now()
	var due []*group
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	for _, e := range c.groups {
		if len(e.Times) == 0 {
			continue
		}
		at := lastDue(e.Times, t)
		if at.After(e.last) {
			e.last = at
			if t.Sub(at) <= Late {
				due = append(due, e)
			}
		}
	}
	c.mu.Unlock()
	for _, e := range due {
		go c.test(e.Group, Scheduled)
	}
}

// fire tests a group whose interval has passed and starts the next one.
func (c *Clock) fire(e *group) {
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	e.timer.Reset(e.Every)
	c.mu.Unlock()
	c.test(e.Group, Scheduled)
}

func (c *Clock) run(e *group, why Why) {
	c.mu.Lock()
	stopped := c.stopped
	c.mu.Unlock()
	if !stopped {
		c.test(e.Group, why)
	}
}

// NetworkChanged tests every group once the network has settled and starts
// their intervals again from then (daily times stay as they are).
func (c *Clock) NetworkChanged() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped || len(c.groups) == 0 {
		return
	}
	if c.settle != nil {
		c.settle.Reset(Settle)
		return
	}
	c.settle = time.AfterFunc(Settle, c.retest)
}

func (c *Clock) retest() {
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return
	}
	c.settle = nil
	var groups []Group
	for _, e := range c.groups {
		if e.timer != nil {
			e.timer.Reset(e.Every)
		}
		groups = append(groups, e.Group)
	}
	c.mu.Unlock()
	for _, g := range groups {
		go c.test(g, Network)
	}
}

// Stop ends the clock; tests already asked for are not waited for.
func (c *Clock) Stop() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		return
	}
	c.stopped = true
	close(c.done)
	for _, e := range c.groups {
		if e.timer != nil {
			e.timer.Stop()
		}
	}
	if c.settle != nil {
		c.settle.Stop()
	}
	if c.ticker != nil {
		c.ticker.Stop()
	}
}

// Len is the number of groups the clock tests.
func (c *Clock) Len() int {
	if c == nil {
		return 0
	}
	return len(c.groups)
}

// ---------------------------------------------------------------- download-speed groups

// Margin is how much faster another member must download before a
// download-speed group moves to it: small differences between two tests
// would make it switch back and forth.
const Margin = 1.2

// Candidates are the members whose download speed is tested: the top with
// the lowest latency (latency in ms, 0 or less = failed), and the current
// member when it works, so that it can be compared.
func Candidates(latency map[int64]int, current int64, top int) []int64 {
	var alive []int64
	for id, ms := range latency {
		if ms > 0 {
			alive = append(alive, id)
		}
	}
	slices.SortFunc(alive, func(a, b int64) int {
		if latency[a] != latency[b] {
			return latency[a] - latency[b]
		}
		return int(a - b)
	})
	out := alive[:min(top, len(alive))]
	if latency[current] > 0 && !slices.Contains(out, current) {
		out = append(out, current)
	}
	return out
}

// Choose is the member a download-speed group uses after a test: the one
// that downloads fastest, unless the current member works and is within
// Margin of it. Without speeds (a latency check, or every download failed)
// a working current member stays and a broken one gives way to the member
// with the lowest latency. 0 when no member works.
func Choose(current int64, latency map[int64]int, speed map[int64]int64) int64 {
	var best int64
	for id, v := range speed {
		if v > 0 && latency[id] > 0 && (best == 0 || v > speed[best] || (v == speed[best] && id < best)) {
			best = id
		}
	}
	works := latency[current] > 0
	if best != 0 {
		if works && speed[current] > 0 && float64(speed[best]) < float64(speed[current])*Margin {
			return current
		}
		return best
	}
	if works {
		return current
	}
	for id, ms := range latency {
		if ms > 0 && (best == 0 || ms < latency[best] || (ms == latency[best] && id < best)) {
			best = id
		}
	}
	return best
}
