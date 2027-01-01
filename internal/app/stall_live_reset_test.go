package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nextbox/internal/config"
	"nextbox/internal/core"
	"nextbox/internal/stall"
	"nextbox/internal/store"
)

// socksTo is a node for the test: a SOCKS5 server that takes every
// connection to target, whatever address was asked for.
func socksTo(t *testing.T, target string) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				buf := make([]byte, 262)
				// greeting: version, number of methods, methods
				if _, err := io.ReadFull(c, buf[:2]); err != nil {
					return
				}
				if _, err := io.ReadFull(c, buf[:buf[1]]); err != nil {
					return
				}
				c.Write([]byte{5, 0})
				// request: version, command, reserved, address type, address, port
				if _, err := io.ReadFull(c, buf[:4]); err != nil {
					return
				}
				n := 0
				switch buf[3] {
				case 1:
					n = 4
				case 4:
					n = 16
				case 3:
					if _, err := io.ReadFull(c, buf[:1]); err != nil {
						return
					}
					n = int(buf[0])
				}
				if _, err := io.ReadFull(c, buf[:n+2]); err != nil {
					return
				}
				up, err := net.Dial("tcp", target)
				if err != nil {
					c.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
					return
				}
				defer up.Close()
				c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
				go io.Copy(up, c)
				io.Copy(c, up)
			}()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

// flow is a download that goes on until its connection is closed.
type flow struct {
	got  atomic.Int64
	over atomic.Bool
}

func (s *flow) run(ctx context.Context, proxy *url.URL, addr string) {
	defer s.over.Store(true)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	resp, err := (&http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		s.got.Add(int64(n))
		if err != nil {
			return
		}
	}
}

// flows reports whether the flow receives something within a second.
func (s *flow) flows() bool {
	from := s.got.Load()
	for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if s.got.Load() > from {
			return !s.over.Load()
		}
	}
	return false
}

// ends reports whether the flow is over within limit.
func (s *flow) ends(limit time.Duration) bool {
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if s.over.Load() {
			return true
		}
	}
	return s.over.Load()
}

// The monitor's first reset is of the node in use and of nothing else. With
// the real core and three downloads that go on: one through the node in use,
// one through another node (a rule sends its address there), one direct.
// After the first reset only the first is closed; after the second (every
// proxied connection) the other node's is closed too, and the direct one
// still goes on. (Once the first reset closed every proxied connection, and
// the second every connection there was.)
func TestStallLiveResetIsNarrow(t *testing.T) {
	bin := liveCore(t)
	if testing.Short() {
		t.Skip("starts the core")
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/flow" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		flusher, _ := w.(http.Flusher)
		chunk := make([]byte, 1024)
		for {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
	}))
	// (closed after the App is stopped, see startLive: until then a download is still running)
	t.Cleanup(target.Close)
	targetAddr := strings.TrimPrefix(target.URL, "http://")

	base := t.TempDir()
	os.MkdirAll(filepath.Join(base, "core"), 0o755)
	if err := os.Link(bin, filepath.Join(base, "core", "NextBoxCore.exe")); err != nil {
		b, err := os.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(base, "core", "NextBoxCore.exe"), b, 0o755)
	}
	st, err := store.Open(filepath.Join(base, "config"))
	if err != nil {
		t.Fatal(err)
	}
	node := func(name string) store.Profile {
		return store.Profile{Name: name, Type: "socks", Outbound: map[string]any{"type": "socks", "server": "127.0.0.1", "server_port": socksTo(t, targetAddr)}}
	}
	added, err := st.AddProfiles(st.Groups()[0].ID, []store.Profile{node("Node A"), node("Node B")})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSelected(added[0].ID); err != nil {
		t.Fatal(err)
	}
	// what goes to port 8101 goes through node B, what goes to the target's
	// own port goes direct, the rest through the node in use (rules by port:
	// they need no rule set from the network, as rules by address do)
	const viaA, viaB = "198.51.100.2:80", "198.51.100.2:8101"
	_, targetPort, _ := net.SplitHostPort(targetAddr)
	mixed, _ := core.FreePort()
	s := st.Settings()
	s.MixedPort, s.SystemProxy, s.TunEnabled, s.RouteMode, s.BlockAds = mixed, false, false, "rule", false
	s.TestURL, s.TestTimeout = target.URL, 3000
	for i := range s.Scenes {
		s.Scenes[i].Enabled = false
	}
	s.Rules = []store.Rule{
		{Kind: "port", Values: []string{"8101"}, Target: store.NodeTarget(added[1].ID), Name: "b"},
		{Kind: "port", Values: []string{targetPort}, Target: store.TargetDirect, Name: "local"},
	}
	s.FinalTarget = store.TargetProxy
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if sets := config.RequiredRuleSets(st.Settings()); len(sets) != 0 {
		t.Skipf("these settings need rule sets from the network: %v", sets)
	}

	a, ctx := startLive(t, base, st, target.URL)
	proxy := &url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(mixed)}
	inUse, other, direct := &flow{}, &flow{}, &flow{}
	go inUse.run(ctx, proxy, "http://"+viaA+"/flow")
	go other.run(ctx, proxy, "http://"+viaB+"/flow")
	go direct.run(ctx, proxy, target.URL+"/flow")
	for name, st := range map[string]*flow{"through the node in use": inUse, "through the other node": other, "direct": direct} {
		ok := false
		for i := 0; i < 10 && !ok; i++ {
			ok = st.flows()
		}
		if !ok {
			t.Fatalf("the download %s does not run.\nlog:\n%s", name, strings.Join(a.logs.Snapshot().Lines, "\n"))
		}
	}
	// each goes the way it is meant to
	a.mu.Lock()
	tagA, tagB := a.nodeTags[added[0].ID], a.nodeTags[added[1].ID]
	a.mu.Unlock()
	conns, err := a.GetConnections()
	if err != nil {
		t.Fatal(err)
	}
	ways := map[string][]string{}
	for _, c := range conns.Connections {
		ways[c.Metadata.DestinationIP+":"+c.Metadata.DestinationPort] = c.Chains
	}
	if !slices.Contains(ways[viaA], tagA) || !slices.Contains(ways[viaB], tagB) || slices.Contains(ways[viaB], tagA) || !slices.Contains(ways[targetAddr], config.TagDirect) {
		t.Fatalf("the downloads do not go as set up: %v (nodes %q and %q)", ways, tagA, tagB)
	}

	env := stallEnv{a: a}
	if err := env.Reset(ctx, stall.ResetNode); err != nil {
		t.Fatal(err)
	}
	if !inUse.ends(3 * time.Second) {
		t.Error("the first reset did not close the connection through the node in use")
	}
	time.Sleep(300 * time.Millisecond)
	if !other.flows() {
		t.Error("the first reset closed a connection through another node")
	}
	if !direct.flows() {
		t.Error("the first reset closed a direct connection")
	}
	if err := env.Reset(ctx, stall.ResetProxied); err != nil {
		t.Fatal(err)
	}
	if !other.ends(3 * time.Second) {
		t.Error("the second reset did not close the connection through the other node")
	}
	time.Sleep(300 * time.Millisecond)
	if !direct.flows() {
		t.Error("the second reset closed a direct connection")
	}
}
