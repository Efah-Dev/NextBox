package autotest

import (
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu   sync.Mutex
	at   map[string][]time.Duration
	why  []Why
	from time.Time
}

func newRecorder() *recorder { return &recorder{at: map[string][]time.Duration{}, from: time.Now()} }

func (r *recorder) test(g Group, why Why) {
	r.mu.Lock()
	r.at[g.Tag] = append(r.at[g.Tag], time.Since(r.from))
	r.why = append(r.why, why)
	r.mu.Unlock()
}

func (r *recorder) count(tag string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.at[tag])
}

func TestInterval(t *testing.T) {
	r := newRecorder()
	c := Start([]Group{{Tag: "a", Every: 40 * time.Millisecond}, {Tag: "", Every: time.Millisecond}}, r.test)
	defer c.Stop()
	if c.Len() != 1 {
		t.Fatalf("groups = %d", c.Len())
	}
	time.Sleep(190 * time.Millisecond)
	if n := r.count("a"); n < 3 || n > 5 {
		t.Errorf("tests in 190 ms at 40 ms: %d", n)
	}
}

// A network change tests at once (after settling) and restarts the interval.
func TestNetworkChangeRestartsInterval(t *testing.T) {
	Settle = 20 * time.Millisecond
	r := newRecorder()
	c := Start([]Group{{Tag: "a", Every: 200 * time.Millisecond}}, r.test)
	defer c.Stop()
	time.Sleep(150 * time.Millisecond)
	// three changes in a row are one test
	c.NetworkChanged()
	time.Sleep(5 * time.Millisecond)
	c.NetworkChanged()
	c.NetworkChanged()
	time.Sleep(60 * time.Millisecond) // ~210 ms: tested by the change, not the old interval
	if n := r.count("a"); n != 1 {
		t.Fatalf("tests after the change: %d", n)
	}
	r.mu.Lock()
	first := r.at["a"][0]
	r.mu.Unlock()
	if first < 170*time.Millisecond {
		t.Errorf("tested at %v, before the change settled", first)
	}
	// the old interval (due at 200 ms) did not fire; the new one comes 200 ms after the change
	time.Sleep(100 * time.Millisecond) // ~310 ms
	if n := r.count("a"); n != 1 {
		t.Errorf("tests before the new interval: %d", n)
	}
	time.Sleep(130 * time.Millisecond) // ~440 ms
	if n := r.count("a"); n != 2 {
		t.Errorf("tests after the new interval: %d", n)
	}
}

func TestStop(t *testing.T) {
	Settle = 10 * time.Millisecond
	r := newRecorder()
	c := Start([]Group{{Tag: "a", Every: 30 * time.Millisecond}}, r.test)
	c.NetworkChanged()
	c.Stop()
	time.Sleep(80 * time.Millisecond)
	if n := r.count("a"); n != 0 {
		t.Errorf("tests after Stop: %d", n)
	}
	var nilClock *Clock
	nilClock.NetworkChanged()
	nilClock.Stop()
}

// A daily group is tested when one of its times comes (by the wall clock),
// once however long it slept past it, and not for a time already past at the start.
func TestDailyTimes(t *testing.T) {
	defer func(n func() time.Time, tk time.Duration) { now, tick = n, tk }(now, tick)
	var mu sync.Mutex
	clock := time.Date(2026, 12, 5, 20, 59, 0, 0, time.Local)
	now = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	set := func(t time.Time) { mu.Lock(); clock = t; mu.Unlock() }
	tick = 10 * time.Millisecond
	r := newRecorder()
	// 08:00 already passed today; 21:00 comes in a minute
	c := Start([]Group{{Tag: "d", Times: []int{8 * 60, 21 * 60}}}, r.test)
	defer c.Stop()
	time.Sleep(40 * time.Millisecond)
	if n := r.count("d"); n != 0 {
		t.Fatalf("tested before 21:00: %d", n)
	}
	set(time.Date(2026, 12, 5, 21, 0, 30, 0, time.Local))
	time.Sleep(40 * time.Millisecond)
	if n := r.count("d"); n != 1 {
		t.Fatalf("tests at 21:00: %d", n)
	}
	// asleep from 22:00 until 08:30 the next day: one test for 08:00
	set(time.Date(2026, 12, 6, 8, 30, 0, 0, time.Local))
	time.Sleep(40 * time.Millisecond)
	if n := r.count("d"); n != 2 {
		t.Fatalf("tests after waking at 08:30: %d", n)
	}
	// woken long after the time: no test
	set(time.Date(2026, 12, 6, 23, 59, 0, 0, time.Local))
	time.Sleep(40 * time.Millisecond)
	if n := r.count("d"); n != 2 {
		t.Errorf("tested 3 hours after 21:00: %d", n)
	}
}

func TestNextTime(t *testing.T) {
	at := time.Date(2026, 12, 5, 21, 0, 0, 0, time.Local)
	if got := NextTime([]int{21 * 60, 8 * 60}, at); !got.Equal(time.Date(2026, 12, 6, 8, 0, 0, 0, time.Local)) {
		t.Errorf("after 21:00: %v", got)
	}
	if got := NextTime([]int{21 * 60}, at.Add(-time.Minute)); !got.Equal(at) {
		t.Errorf("at 20:59: %v", got)
	}
}

// A group that was never tested is tested right after the start.
func TestStartNow(t *testing.T) {
	defer func(d time.Duration) { StartDelay = d }(StartDelay)
	StartDelay = 10 * time.Millisecond
	r := newRecorder()
	c := Start([]Group{{Tag: "s", Every: time.Hour, Speed: true, Now: true}}, r.test)
	defer c.Stop()
	time.Sleep(50 * time.Millisecond)
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.why) != 1 || r.why[0] != Started {
		t.Errorf("tests at the start: %v", r.why)
	}
}

func TestCandidates(t *testing.T) {
	lat := map[int64]int{1: 120, 2: 40, 3: -1, 4: 80, 5: 300, 6: 60}
	got := Candidates(lat, 5, 3)
	want := []int64{2, 6, 4, 5} // the three fastest, and the current one to compare
	if !slices.Equal(got, want) {
		t.Errorf("candidates = %v, want %v", got, want)
	}
	if got := Candidates(lat, 3, 2); !slices.Equal(got, []int64{2, 6}) {
		t.Errorf("a broken current member is not tested: %v", got)
	}
}

func TestChoose(t *testing.T) {
	lat := map[int64]int{1: 50, 2: 60, 3: -1, 4: 90}
	cases := []struct {
		name    string
		current int64
		speed   map[int64]int64
		want    int64
	}{
		{"much faster", 1, map[int64]int64{1: 10, 2: 13}, 2},
		{"within the margin", 1, map[int64]int64{1: 10, 2: 11}, 1},
		{"current broken", 3, map[int64]int64{1: 10, 2: 11}, 2},
		{"current failed its download", 1, map[int64]int64{1: 0, 2: 5}, 2},
		{"latency check only, current works", 2, nil, 2},
		{"latency check only, current broken", 3, nil, 1},
		{"never picked", 0, map[int64]int64{4: 7, 2: 6}, 4},
	}
	for _, c := range cases {
		if got := Choose(c.current, lat, c.speed); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	if got := Choose(1, map[int64]int{1: -1, 2: 0}, nil); got != 0 {
		t.Errorf("nothing works: %d", got)
	}
}

// A fallback group takes the first member, in their order, that works.
func TestChooseFirst(t *testing.T) {
	lat := map[int64]int{1: -1, 2: 300, 3: 50}
	if got := ChooseFirst([]int64{1, 2, 3}, lat); got != 2 {
		t.Errorf("got %d", got)
	}
	if got := ChooseFirst([]int64{1}, lat); got != 0 {
		t.Errorf("none works: %d", got)
	}
}

// watchers counts the goroutines that wait for the daily times.
func watchers() int {
	buf := make([]byte, 1<<20)
	return strings.Count(string(buf[:runtime.Stack(buf, true)]), "watchTimes")
}

// Stop ends the goroutine that waits for the daily times (NB-21): up to
// 3.1.1 one stayed behind for every connection that had a daily group, since
// a stopped ticker's channel never closes. Stopping twice is harmless.
func TestStopEndsDailyWatcher(t *testing.T) {
	base := watchers()
	for i := 0; i < 8; i++ {
		c := Start([]Group{{Tag: "d", Times: []int{8 * 60}}, {Tag: "i", Every: time.Hour}}, func(Group, Why) {})
		// (a goroutine that has not run yet does not show its function)
		for n := 0; i == 0 && n < 100 && watchers() != base+1; n++ {
			time.Sleep(10 * time.Millisecond)
		}
		if i == 0 && watchers() != base+1 {
			t.Fatalf("no watcher while the clock runs: %d, before %d", watchers(), base)
		}
		c.Stop()
		c.Stop()
	}
	for i := 0; i < 100 && watchers() > base; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if n := watchers(); n != base {
		t.Errorf("%d watchers left after 8 clocks were stopped", n-base)
	}
	var none *Clock
	none.Stop()
}
