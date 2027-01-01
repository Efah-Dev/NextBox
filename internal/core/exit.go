package core

import (
	"context"
	"net/url"
	"strconv"
	"sync"
	"time"

	"nextbox/internal/config"
	"nextbox/internal/geo"
	"nextbox/internal/store"
)

// ExitResult is where one node's traffic leaves, or why that was not found.
type ExitResult struct {
	ID      int64  `json:"id"`
	IP      string `json:"ip"`
	Country string `json:"country"`
	Error   string `json:"error,omitempty"`
	At      int64  `json:"at,omitempty"` // when it was looked up (unix seconds), once saved
}

// ExitProgress receives the events of a lookup of exits.
type ExitProgress struct {
	Start  func(id int64)
	Result func(r ExitResult)
	// Member and GroupDNS: as for the URL test (Progress).
	Member   func(id int64) (store.Profile, bool)
	GroupDNS map[int64]store.GroupDNS
}

// LookupExits asks through each node where its traffic leaves
// (geo.LocateFamily; family is store.Settings.ExitFamily), as many at a time
// as the URL test measures.
func LookupExits(ctx context.Context, bin, workDir string, s store.Settings, nodes []store.Profile, family string, p ExitProgress) {
	if len(nodes) == 0 || ctx.Err() != nil {
		return
	}
	err := exitBatch(ctx, bin, workDir, s, nodes, family, p)
	if err == nil || ctx.Err() != nil {
		return
	}
	// the core refused a node: find it by halves, as the URL test does
	if len(nodes) == 1 {
		p.Start(nodes[0].ID)
		p.Result(ExitResult{ID: nodes[0].ID, Error: firstLine(err.Error())})
		return
	}
	mid := len(nodes) / 2
	LookupExits(ctx, bin, workDir, s, nodes[:mid], family, p)
	LookupExits(ctx, bin, workDir, s, nodes[mid:], family, p)
}

func exitBatch(ctx context.Context, bin, workDir string, s store.Settings, nodes []store.Profile, family string, prog ExitProgress) error {
	apiPort, err := FreePort()
	if err != nil {
		return err
	}
	proxyPort, err := FreePort()
	if err != nil {
		return err
	}
	api := NewAPI("127.0.0.1:"+strconv.Itoa(apiPort), RandomSecret())
	cfg, err := config.BuildTest(s, nodes, prog.Member, prog.GroupDNS, api.Addr, api.Secret, proxyPort)
	if err != nil {
		return err
	}
	p, err := Start(ctx, bin, workDir, cfg, api, Options{})
	if err != nil {
		return err
	}
	defer p.Stop()
	// (its own patience: the answer comes after a new connection through the
	// node and a TLS handshake behind it, which a latency test's time may not cover)
	timeout := time.Duration(max(s.TestTimeout, 6000)) * time.Millisecond
	sem := make(chan struct{}, max(1, s.TestConcurrency))
	var wg sync.WaitGroup
	for _, n := range nodes {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(n store.Profile) {
			defer func() { <-sem; wg.Done() }()
			prog.Start(n.ID)
			proxy := &url.URL{Scheme: "http", User: url.UserPassword(config.TestUser(n.ID), api.Secret), Host: "127.0.0.1:" + strconv.Itoa(proxyPort)}
			loc, err := geo.LocateFamily(ctx, proxy, timeout, family)
			if ctx.Err() != nil {
				return // stopped: nothing is said about the node half done
			}
			r := ExitResult{ID: n.ID, IP: loc.IP, Country: loc.Country}
			if err != nil {
				r = ExitResult{ID: n.ID, Error: firstLine(geo.SimplifyErr(err).Error())}
			}
			prog.Result(r)
		}(n)
	}
	wg.Wait()
	return nil
}
