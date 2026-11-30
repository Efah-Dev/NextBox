package core

// The download speed test: a file is downloaded through each node in turn,
// for at most a time and an amount, using the temporary core of the URL test
// (config.BuildTest: one proxy user per node). One node at a time, so that
// the nodes do not share the line.

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"nextbox/internal/config"
	"nextbox/internal/speedtest"
	"nextbox/internal/store"
)

// SpeedResult is the result for one node (shared with Android: speedtest).
type SpeedResult = speedtest.Result

// SpeedLimits are the time and amount per node, and the file.
var SpeedLimits = speedtest.Limits

// SpeedProgress receives the events of a speed test.
type SpeedProgress struct {
	Start  func(id int64)
	Tick   func(r SpeedResult) // a few times per second while downloading
	Result func(r SpeedResult)
	// Member and GroupDNS: as for the URL test (Progress).
	Member   func(id int64) (store.Profile, bool)
	GroupDNS map[int64]store.GroupDNS
}

// TestSpeed tests the nodes one after another.
func TestSpeed(ctx context.Context, bin, workDir string, s store.Settings, nodes []store.Profile, p SpeedProgress) {
	if len(nodes) == 0 || ctx.Err() != nil {
		return
	}
	err := speedBatch(ctx, bin, workDir, s, nodes, p)
	if err == nil || ctx.Err() != nil {
		return
	}
	// the core refused a node: find it by halves, as the URL test does
	if len(nodes) == 1 {
		p.Start(nodes[0].ID)
		p.Result(SpeedResult{ID: nodes[0].ID, Error: firstLine(err.Error())})
		return
	}
	mid := len(nodes) / 2
	TestSpeed(ctx, bin, workDir, s, nodes[:mid], p)
	TestSpeed(ctx, bin, workDir, s, nodes[mid:], p)
}

func speedBatch(ctx context.Context, bin, workDir string, s store.Settings, nodes []store.Profile, prog SpeedProgress) error {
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
	limit, maxBytes, file := SpeedLimits(s)
	for _, n := range nodes {
		if ctx.Err() != nil {
			return nil
		}
		prog.Start(n.ID)
		proxy := &url.URL{Scheme: "http", User: url.UserPassword(config.TestUser(n.ID), api.Secret), Host: "127.0.0.1:" + strconv.Itoa(proxyPort)}
		r := speedtest.Download(ctx, proxy, file, limit, maxBytes, time.Duration(s.TestTimeout)*time.Millisecond, func(r SpeedResult) {
			r.ID = n.ID
			prog.Tick(r)
		})
		if ctx.Err() != nil {
			return nil // stopped: the node half done is not reported
		}
		r.ID = n.ID
		prog.Result(r)
	}
	return nil
}
