package app

// After the computer slept, the connections that went through a node are
// often dead: the server or a router on the way dropped them while nothing
// was sent, and nothing told this side. Programs then wait on them until
// they time out. So once the computer is awake again, the core closes the
// connections through the nodes (direct ones stay), as the stall monitor
// does when it finds such a connection (3.1).

import (
	"context"
	"fmt"
	"time"

	"nextbox/internal/i18n"
)

const (
	// wakeTick is how often the clock is looked at.
	wakeTick = 5 * time.Second
	// wakeGap is how long the computer must have been asleep: a pause that
	// short of this kills no connection.
	wakeGap = time.Minute
)

// watchWake notices that the computer slept: the ticker did not fire for
// much longer than its period while the clock on the wall went on.
func (a *App) watchWake(ctx context.Context) {
	ticker := time.NewTicker(wakeTick)
	defer ticker.Stop()
	last := time.Now().Round(0) // the wall clock: the other one stops while asleep
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		now := time.Now().Round(0)
		slept := now.Sub(last) - wakeTick
		last = now
		if slept >= wakeGap {
			a.resetAfterWake(ctx, slept)
		}
	}
}

// resetAfterWake closes the connections through the nodes of a running core.
func (a *App) resetAfterWake(ctx context.Context, slept time.Duration) {
	if !a.isRunning() {
		return
	}
	api, err := a.currentAPI()
	if err != nil {
		return
	}
	// the network comes back a moment after the computer does
	select {
	case <-ctx.Done():
		return
	case <-time.After(3 * time.Second):
	}
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := api.ResetProxied(c); err != nil {
		a.log(err.Error())
		return
	}
	a.log(fmt.Sprintf(i18n.T("电脑休眠了 %d 分钟，已重置经过节点的连接"), int(slept.Minutes())))
}
