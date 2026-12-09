package app

import (
	"context"
	"net"
	"slices"
	"strings"
	"time"

	"nextbox/internal/autotest"
	"nextbox/internal/core"
	"nextbox/internal/i18n"
)

// startAutoTest tests the automatic policy groups of the running core on
// NextBox's clock (see autotest): every interval or at their daily times,
// and after a network change. A download-speed group is tested by NextBox
// (pickBySpeed); the core tests a latency group itself.
func (a *App) startAutoTest(proc *core.Process, groups []autotest.Group, timeoutMs int) *autotest.Clock {
	// a group test runs its members side by side: one node's timeout and
	// some room for the many
	timeoutMs = max(timeoutMs, 3000) + 5000
	return autotest.Start(groups, func(g autotest.Group, why autotest.Why) {
		if g.Picked() {
			// a fallback group only needs the latency
			a.pickBySpeed(proc, g, why == autotest.Network || g.Fallback)
			return
		}
		tag := g.Tag
		err := proc.API.TestGroup(a.ctx, tag, timeoutMs)
		select {
		case <-proc.Done(): // stopped meanwhile
		default:
			if err != nil {
				a.log(i18n.T("分组代理测速失败: ") + tag + ": " + err.Error())
			}
		}
	})
}

// networkLoop tells the test clock when the computer moves to another
// network: other interfaces up, or other addresses on them.
func (a *App) networkLoop(ctx context.Context) {
	last := networkKey()
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		now := networkKey()
		if now == last {
			continue
		}
		last = now
		if now == "" {
			continue // no network: tested once one is back
		}
		a.mu.Lock()
		clock := a.autoTest
		a.mu.Unlock()
		a.log(i18n.T("网络已变化，重新测试分组代理"))
		clock.NetworkChanged()
	}
}

// networkKey describes the networks the computer is on: the interfaces that
// are up with their IPv4 addresses (IPv6 privacy addresses change by
// themselves), leaving out loopback and NextBox's own TUN interface.
func networkKey() string {
	ifs, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var parts []string
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || ifc.Name == "NextBox" {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, ad := range addrs {
			if ip, _, err := net.ParseCIDR(ad.String()); err == nil && ip.To4() != nil && !ip.IsLinkLocalUnicast() {
				parts = append(parts, ifc.Name+"="+ip.String())
			}
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, ",")
}
