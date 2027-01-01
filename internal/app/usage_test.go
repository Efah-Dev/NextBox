package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"nextbox/internal/core"
	"nextbox/internal/store"
)

// A connection is booked on the node in its chain, for what it carried since
// the last look; direct connections are nobody's, and a node's usage does not
// depend on which node is chosen on the home page.
func TestUsageBookedByConnection(t *testing.T) {
	a, _ := testApp(t)
	g := a.store.Groups()[0]
	nodes, err := a.store.AddProfiles(g.ID, []store.Profile{vless("one", "one.example.com"), vless("two", "two.example.com")})
	if err != nil {
		t.Fatal(err)
	}
	one, two := nodes[0].ID, nodes[1].ID
	byTag := map[string]int64{"one": one, "two": two}
	conn := func(id string, up, down int64, chain ...string) core.Connection {
		return core.Connection{ID: id, Upload: up, Download: down, Chains: chain}
	}
	usage := func(id int64) [2]int64 {
		p, _ := a.store.Profile(id)
		return [2]int64{p.Upload, p.Download}
	}
	var book usageBook

	// the chosen node, a rule's own node, a direct download and a blocked one
	a.bookUsage(&book, []core.Connection{
		conn("a", 10, 100, "one", "proxy"),
		conn("b", 1, 2, "two", "nb-step:rule:0"),
		conn("c", 5, 5000, "direct"),
		conn("d", 3, 0, "block"),
	}, byTag)
	if usage(one) != [2]int64{10, 100} || usage(two) != [2]int64{1, 2} {
		t.Fatalf("first look: one %v, two %v", usage(one), usage(two))
	}
	// "a" went on, "b" ended, one more through a policy group; the direct one grew
	a.bookUsage(&book, []core.Connection{
		conn("a", 30, 400, "one", "proxy"),
		conn("c", 5, 90000, "direct"),
		conn("e", 7, 8, "one", "auto", "proxy"),
	}, byTag)
	if usage(one) != [2]int64{37, 408} || usage(two) != [2]int64{1, 2} {
		t.Fatalf("second look: one %v, two %v", usage(one), usage(two))
	}
	// nothing passed: nothing is booked twice
	a.bookUsage(&book, []core.Connection{conn("a", 30, 400, "one", "proxy"), conn("e", 7, 8, "one", "auto", "proxy")}, byTag)
	if usage(one) != [2]int64{37, 408} {
		t.Fatalf("third look: one %v", usage(one))
	}
	if len(book.seen) != 2 {
		t.Errorf("%d connections remembered, 2 are open", len(book.seen))
	}
}

// With real cores: a download through the node and a larger one that goes
// direct, at the same time. The node's usage is the first one's size.
func TestUsageLive(t *testing.T) {
	bin := os.Getenv("NEXTBOX_CORE")
	if bin == "" {
		bin, _ = filepath.Abs(filepath.Join("..", "..", "build", "bin", "core", "NextBoxCore.exe"))
	}
	if _, err := os.Stat(bin); err != nil {
		t.Skip("the core is not built: " + bin)
	}
	if testing.Short() {
		t.Skip("starts two cores")
	}
	const chunk, viaNode, direct = 16 << 10, 16, 64 // chunks of each download
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("chunks"))
		flusher, _ := w.(http.Flusher)
		buf := make([]byte, chunk)
		for i := 0; i < n; i++ {
			if _, err := w.Write(buf); err != nil {
				return
			}
			flusher.Flush()
			time.Sleep(2400 * time.Millisecond / time.Duration(n))
		}
	}))
	defer target.Close()

	// the node: a core that takes SOCKS
	nodePort, _ := core.FreePort()
	apiPort, _ := core.FreePort()
	api := core.NewAPI("127.0.0.1:"+strconv.Itoa(apiPort), "s")
	node, err := core.Start(context.Background(), bin, t.TempDir(), map[string]any{
		"log":          map[string]any{"level": "error"},
		"inbounds":     []any{map[string]any{"type": "mixed", "listen": "127.0.0.1", "listen_port": nodePort}},
		"outbounds":    []any{map[string]any{"type": "direct"}},
		"experimental": map[string]any{"clash_api": map[string]any{"external_controller": api.Addr, "secret": api.Secret}},
	}, api, core.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer node.Stop()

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
	mixed, _ := core.FreePort()
	s := st.Settings()
	s.MixedPort, s.SystemProxy, s.TunEnabled, s.RouteMode, s.StallMonitorOff = mixed, false, false, "global", true
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	p, err := st.SaveProfile(store.Profile{GroupID: st.Groups()[0].ID, Name: "Usage Node", Type: "socks", Outbound: map[string]any{"type": "socks", "server": "127.0.0.1", "server_port": nodePort}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSelected(p.ID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx, baseDir: base, store: st, logs: newLogBuffer(500), shell: &testShell{}}
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect()
	a.mu.Lock()
	probe := a.probe
	a.mu.Unlock()
	if probe == nil {
		t.Fatal("no way to the node")
	}

	// An address of this computer goes direct through the proxy port, and to
	// the node through the port the exit check has: one download each way.
	get := func(via *url.URL, chunks int) {
		c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(via), DisableKeepAlives: true}, Timeout: 30 * time.Second}
		resp, err := c.Get(target.URL + "/?chunks=" + strconv.Itoa(chunks))
		if err != nil {
			t.Error(err)
			return
		}
		n, _ := io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if n != int64(chunks)*chunk {
			t.Errorf("read %d bytes of %d", n, chunks*chunk)
		}
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		get(&url.URL{Scheme: "http", User: url.UserPassword(probe.User, probe.Password), Host: "127.0.0.1:" + strconv.Itoa(probe.Port)}, viaNode)
	}()
	go func() {
		defer wg.Done()
		get(&url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(mixed)}, direct)
	}()
	wg.Wait()
	time.Sleep(2500 * time.Millisecond) // the look after the last second with traffic

	got, _ := st.Profile(p.ID)
	t.Logf("through the node: %d bytes, direct: %d bytes; booked on the node: %d down, %d up", viaNode*chunk, direct*chunk, got.Download, got.Upload)
	// (the last bytes of a connection that ends between two looks are not seen)
	if got.Download < viaNode*chunk/2 || got.Download > viaNode*chunk*5/4 {
		t.Errorf("booked on the node: %d bytes down, %d went through it (and %d direct)", got.Download, viaNode*chunk, direct*chunk)
	}
}
