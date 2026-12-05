package app

import (
	"context"
	"errors"
	"log"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"nextbox/internal/core"
	"nextbox/internal/i18n"
	"nextbox/internal/store"
	"nextbox/internal/unlock"
)

// UnlockService names a service of the unlock check, for the page.
type UnlockService struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// UnlockServices lists the services the unlock check asks, in order.
func (a *App) UnlockServices() []UnlockService {
	var out []UnlockService
	for _, s := range unlock.Services {
		out = append(out, UnlockService{s.ID, s.Name})
	}
	return out
}

// CheckUnlock asks the streaming and AI services through each node (one test
// at a time, like the latency and speed tests). Events: "unlock-begin",
// "unlock-start", "unlock" (core.UnlockResult) and "unlock-done"; the
// results are saved on the nodes.
func (a *App) CheckUnlock(ids []int64) error {
	nodes := store.WithoutInfo(a.store.ProfilesByIDs(ids))
	if len(nodes) == 0 {
		return errors.New(i18n.T("没有要测试的节点"))
	}
	a.mu.Lock()
	if a.testCancel != nil {
		a.mu.Unlock()
		return errors.New(i18n.T("正在测试，请稍候"))
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.testCancel = cancel
	a.mu.Unlock()
	wruntime.EventsEmit(a.ctx, "unlock-begin", a.testBegin(nodes, ""))
	a.emitState()
	s := a.store.Settings()
	go func() {
		defer func() {
			cancel()
			a.mu.Lock()
			a.testCancel = nil
			a.mu.Unlock()
			if err := a.store.Flush(); err != nil {
				log.Println("save unlock results:", err)
			}
			wruntime.EventsEmit(a.ctx, "unlock-done")
			a.emitState()
		}()
		usable := nodes[:0:0]
		for _, n := range nodes {
			if err := a.chainError(n); err != nil {
				wruntime.EventsEmit(a.ctx, "unlock", core.UnlockResult{ID: n.ID, Error: err.Error()})
				continue
			}
			usable = append(usable, n)
		}
		err := core.CheckUnlock(ctx, a.corePath(), a.cacheDir(), s, usable, core.UnlockProgress{
			Start: func(id int64) { wruntime.EventsEmit(a.ctx, "unlock-start", id) },
			Result: func(r core.UnlockResult) {
				a.store.SetUnlock(r.ID, r.Results, r.At)
				wruntime.EventsEmit(a.ctx, "unlock", r)
			},
			Member:   a.store.Profile,
			GroupDNS: a.store.GroupDNS(),
		})
		if err != nil && ctx.Err() == nil {
			a.log(i18n.T("解锁检测失败: ") + err.Error())
			for _, n := range usable {
				wruntime.EventsEmit(a.ctx, "unlock", core.UnlockResult{ID: n.ID, Error: err.Error()})
			}
		}
		a.clearCache()
	}()
	return nil
}
