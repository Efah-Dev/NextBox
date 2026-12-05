package core

// The unlock check: each node's answers from the streaming and AI services
// (package unlock), through the temporary core of the URL test. A few nodes
// at a time; each node asks all services at once.

import (
	"context"
	"net/url"
	"strconv"
	"sync"
	"time"

	"nextbox/internal/config"
	"nextbox/internal/store"
	"nextbox/internal/unlock"
)

// UnlockResult is the result for one node.
type UnlockResult struct {
	ID      int64                `json:"id"`
	Results []store.UnlockResult `json:"results,omitempty"`
	Error   string               `json:"error,omitempty"`
	At      int64                `json:"at"`
}

// UnlockProgress receives the events of an unlock check.
type UnlockProgress struct {
	Start    func(id int64)
	Result   func(r UnlockResult)
	Member   func(id int64) (store.Profile, bool)
	GroupDNS map[int64]store.GroupDNS
}

// CheckUnlock checks the nodes, three at a time.
func CheckUnlock(ctx context.Context, bin, workDir string, s store.Settings, nodes []store.Profile, p UnlockProgress) error {
	if len(nodes) == 0 {
		return nil
	}
	apiPort, err := FreePort()
	if err != nil {
		return err
	}
	proxyPort, err := FreePort()
	if err != nil {
		return err
	}
	api := NewAPI("127.0.0.1:"+strconv.Itoa(apiPort), RandomSecret())
	cfg, err := config.BuildTest(s, nodes, p.Member, p.GroupDNS, api.Addr, api.Secret, proxyPort)
	if err != nil {
		return err
	}
	proc, err := Start(ctx, bin, workDir, cfg, api, Options{})
	if err != nil {
		return err
	}
	defer proc.Stop()
	timeout := max(time.Duration(s.TestTimeout)*time.Millisecond*2, 8*time.Second)
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for _, n := range nodes {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(n store.Profile) {
			defer func() { <-sem; wg.Done() }()
			p.Start(n.ID)
			proxy := &url.URL{Scheme: "http", User: url.UserPassword(config.TestUser(n.ID), api.Secret), Host: "127.0.0.1:" + strconv.Itoa(proxyPort)}
			res := unlock.Check(ctx, proxy, timeout)
			if ctx.Err() != nil {
				return
			}
			p.Result(UnlockResult{ID: n.ID, Results: res, At: time.Now().Unix()})
		}(n)
	}
	wg.Wait()
	return nil
}
