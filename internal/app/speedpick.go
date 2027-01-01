package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"nextbox/internal/autotest"
	"nextbox/internal/core"
	"nextbox/internal/i18n"
	"nextbox/internal/store"
)

// A download-speed policy group (下载最快) is a selector whose member NextBox
// picks: the latency of every member is tested, then the download speed of
// the few with the lowest latency (and of the member in use, to compare),
// and the group moves to the fastest when it is clearly faster (autotest.
// Choose). After a network change only the latency is tested: the member in
// use stays unless it stopped working. The tests run as an ordinary test of
// the window would (its progress and results show in the node list), one at
// a time with the user's own tests.

// slotWait is how long an automatic test waits for a test of the user's to end.
const slotWait = 10 * time.Minute

// testSlot waits until no other test runs and takes its place; the context
// ends with StopTest, the core stopping, or release.
func (a *App) testSlot(proc *core.Process) (ctx context.Context, release func(), ok bool) {
	give := time.Now().Add(slotWait)
	for {
		a.mu.Lock()
		if a.testCancel == nil {
			ctx, cancel := context.WithCancel(a.ctx)
			a.testCancel = cancel
			a.mu.Unlock()
			go func() {
				select {
				case <-proc.Done():
					cancel()
				case <-ctx.Done():
				}
			}()
			return ctx, func() {
				cancel()
				a.mu.Lock()
				a.testCancel = nil
				a.mu.Unlock()
				a.emitState()
			}, true
		}
		a.mu.Unlock()
		if time.Now().After(give) {
			return nil, nil, false
		}
		select {
		case <-proc.Done():
			return nil, nil, false
		case <-time.After(5 * time.Second):
		}
	}
}

// pickBySpeed tests a download-speed or fallback group and moves it to the
// member chosen.
func (a *App) pickBySpeed(proc *core.Process, g autotest.Group, latencyOnly bool) {
	p, ok := a.store.Policy(g.Policy)
	if !ok || len(g.Members) == 0 {
		return
	}
	ctx, release, ok := a.testSlot(proc)
	if !ok {
		a.log(fmt.Sprintf(i18n.T("分组代理“%s”：有其他测试在进行，跳过这次测速"), p.Name))
		return
	}
	defer release()

	var nodes []store.Profile
	// (not the OpenVPN members: the running core holds their one session)
	for _, n := range store.WithoutOneSession(store.WithoutInfo(a.store.ProfilesByIDs(mapKeys(g.Members)))) {
		if a.chainError(n) == nil {
			nodes = append(nodes, n)
		}
	}
	// a member the user fixed: only its latency is checked
	if p.IsPinned() {
		latencyOnly = true
	}
	current := p.Selected
	if name, err := proc.API.SelectedProxy(ctx, g.Tag); err == nil {
		for id, tag := range g.Members {
			if tag == name {
				current = id
			}
		}
	}
	s := a.store.Settings()
	groupDNS := a.store.GroupDNS()
	defer a.clearCache()

	// every member's latency
	lat := map[int64]int{}
	a.emit("latency-begin", a.testBegin(nodes, "url"))
	a.emitState()
	core.TestURL(ctx, a.corePath(), a.cacheDir(), s, nodes, core.Progress{
		Start: func(id int64) { a.emit("latency-start", id) },
		Result: func(r core.LatencyResult) {
			r.Kind = "url"
			if !r.Skipped {
				a.store.SetLatency(r.ID, r.Latency, r.Error, time.Now().Unix(), r.Kind)
				lat[r.ID] = r.Latency
			}
			a.emit("latency", r)
		},
		Member:   a.store.Profile,
		GroupDNS: groupDNS,
	})
	a.emit("latency-done")
	if ctx.Err() != nil {
		return
	}

	// the download speed of the few with the lowest latency
	var speed map[int64]int64
	if !latencyOnly {
		speed = map[int64]int64{}
		var cand []store.Profile
		for _, id := range autotest.Candidates(lat, current, p.Top()) {
			if i := slices.IndexFunc(nodes, func(n store.Profile) bool { return n.ID == id }); i >= 0 {
				cand = append(cand, nodes[i])
			}
		}
		a.emit("speed-begin", a.testBegin(cand, ""))
		core.TestSpeed(ctx, a.corePath(), a.cacheDir(), s, cand, core.SpeedProgress{
			Start: func(id int64) { a.emit("speed-start", id) },
			Tick:  func(r core.SpeedResult) { a.emit("speed-tick", r) },
			Result: func(r core.SpeedResult) {
				a.setSpeed(r)
				speed[r.ID] = r.Speed
			},
			Member:   a.store.Profile,
			GroupDNS: groupDNS,
		})
		a.emit("speed-done")
		if ctx.Err() != nil {
			return
		}
	}
	a.store.Flush()

	if a.keepPinned(proc, ctx, p, g, current, lat) {
		return
	}
	pick := autotest.Choose(current, lat, speed)
	if g.Fallback {
		pick = autotest.ChooseFirst(g.Order, lat) // the first that works, in their order
	}
	if pick == 0 {
		a.log(fmt.Sprintf(i18n.T("分组代理“%s”：没有可用的节点"), p.Name))
		return
	}
	if pick != current {
		if err := proc.API.SelectProxy(ctx, g.Tag, g.Members[pick]); err != nil {
			a.log(i18n.T("分组代理测速失败: ") + g.Tag + ": " + err.Error())
			return
		}
		name := g.Members[pick]
		if n, ok := a.store.Profile(pick); ok {
			name = n.Name
		}
		a.log(fmt.Sprintf(i18n.T("分组代理“%s”改用 %s"), p.Name, name))
	}
	// the next connection starts with it
	if pick != p.Selected {
		a.store.SetPolicySelected(p.ID, pick)
	}
	a.emitState()
}

func mapKeys[K comparable, V any](m map[K]V) []K {
	out := make([]K, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// keepPinned handles a test of a group with a member the user fixed: it
// stays while it answers; after it failed twice in a row the group goes back
// to picking by itself, and says so once. false: the group is not pinned (any
// more) and picks as usual.
func (a *App) keepPinned(proc *core.Process, ctx context.Context, p store.Policy, g autotest.Group, current int64, lat map[int64]int) bool {
	tag, ok := g.Members[p.Pinned]
	if !p.IsPinned() || !ok {
		return false
	}
	// An OpenVPN member is never tested (pickBySpeed leaves it out: the
	// running core holds its one session), so there is no result to judge
	// it by: it stays as the user fixed it, and is not counted as failed.
	if n, ok := a.store.Profile(p.Pinned); ok && store.OneSession(n) {
		if current != p.Pinned {
			proc.API.SelectProxy(ctx, g.Tag, tag)
		}
		a.emitState()
		return true
	}
	a.mu.Lock()
	if a.pinFails == nil {
		a.pinFails = map[int64]int{}
	}
	if lat[p.Pinned] > 0 {
		delete(a.pinFails, p.ID)
	} else {
		a.pinFails[p.ID]++
	}
	fails := a.pinFails[p.ID]
	a.mu.Unlock()
	if fails == 0 {
		if current != p.Pinned {
			proc.API.SelectProxy(ctx, g.Tag, tag)
		}
		a.emitState()
		return true
	}
	if fails < 2 {
		a.log(fmt.Sprintf(i18n.T("分组代理“%s”：固定的节点这次测试失败"), p.Name))
		a.emitState()
		return true
	}
	name := tag
	if n, ok := a.store.Profile(p.Pinned); ok {
		name = n.Name
	}
	a.store.SetPolicyPinned(p.ID, 0)
	a.mu.Lock()
	delete(a.pinFails, p.ID)
	a.mu.Unlock()
	msg := fmt.Sprintf(i18n.T("固定的节点 %s 连续两次测试失败，分组代理“%s”已恢复自动选择"), name, p.Name)
	a.log(msg)
	a.notice(msg, "warn")
	if !p.Picked() {
		go a.restartIfRunning() // a latency group is a urltest again
		return true
	}
	return false // picks now, as a download-speed or fallback group does
}
