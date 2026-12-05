package config

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"nextbox/internal/store"
)

// The smart resolve with the real core (ResolveSmart): a name no list knows
// is asked of the direct DNS first. An address in mainland China is kept
// (the connection goes direct, the remote DNS is never asked); any other
// answer is dropped and the remote DNS decides (here: through the node).
func TestSmartResolveEndToEnd(t *testing.T) {
	bin := singBox(t)
	sets, _ := filepath.Abs(filepath.Join("..", "..", "build", "bin", "config", "rule-set"))
	for _, name := range []string{ChinaSites, ChinaIPs, ForeignSites} {
		if _, err := os.Stat(filepath.Join(sets, name+".srs")); err != nil {
			t.Skip("rule-sets not downloaded: " + sets)
		}
	}
	const (
		cnHost      = "cdn.smart-resolve.test"
		foreignHost = "www.smart-resolve.test"
	)
	// 114.114.114.114 is in mainland China, 93.184.216.34 is not
	direct := newFakeDNSWith(t, map[string]string{cnHost: "114.114.114.114", foreignHost: "93.184.216.34"})
	remote := newFakeDNSWith(t, map[string]string{foreignHost: "93.184.216.34"})
	nodePort := tunnelNode(t)
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.MixedPort = freePort(t)
	s.DirectDNS = "udp://" + direct.addr()
	s.RemoteDNS = "udp://" + remote.addr()
	if s.ResolveDNS != store.ResolveSmart {
		t.Fatalf("default resolve is %q", s.ResolveDNS)
	}
	p := &store.Profile{ID: 1, Name: "node", Type: "http", Outbound: map[string]any{"type": "http", "server": "127.0.0.1", "server_port": nodePort}}
	cfg, err := Build(Input{Settings: s, Node: p, RuleSetDir: sets})
	if err != nil {
		t.Fatal(err)
	}
	delete(cfg, "experimental")
	// the fake remote DNS is asked directly (UDP does not pass the HTTP node)
	for _, srv := range cfg["dns"].(map[string]any)["servers"].([]any) {
		if m := srv.(map[string]any); m["tag"] == TagDNSRemote {
			delete(m, "detour")
		}
	}
	stop := runCore(t, bin, cfg, s.MixedPort)
	defer stop()
	get := func(host string, timeout time.Duration) string {
		c := &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(s.MixedPort)})}}
		resp, err := c.Get("http://" + host + ":9/")
		if err != nil {
			return ""
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	// abroad: the direct answer is dropped, the remote DNS asked, the node used
	if got := get(foreignHost, 8*time.Second); got != "via node" {
		t.Errorf("%s: got %q, want the node", foreignHost, got)
	}
	if direct.count(foreignHost) == 0 || remote.count(foreignHost) == 0 {
		t.Errorf("%s: direct asked %d, remote asked %d; want both", foreignHost, direct.count(foreignHost), remote.count(foreignHost))
	}
	// mainland China: the direct answer is kept and the connection goes
	// direct (to a closed port there: it fails, but not through the node)
	if got := get(cnHost, 3*time.Second); got == "via node" {
		t.Errorf("%s went through the node", cnHost)
	}
	if direct.count(cnHost) == 0 {
		t.Errorf("%s: the direct DNS was not asked", cnHost)
	}
	if n := remote.count(cnHost); n != 0 {
		t.Errorf("%s: the remote DNS was asked %d times", cnHost, n)
	}
}

// With FakeIP (TUN), the smart rules come before the fake addresses: a name
// whose direct answer is in mainland China gets that real address.
func TestSmartResolveRules(t *testing.T) {
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.TunEnabled, s.TunFakeIP = true, true
	p := &store.Profile{ID: 1, Name: "node", Type: "http", Outbound: map[string]any{"type": "http", "server": "127.0.0.1", "server_port": 1}}
	sets, _ := filepath.Abs(filepath.Join("..", "..", "build", "bin", "config", "rule-set"))
	if _, err := os.Stat(filepath.Join(sets, ChinaIPs+".srs")); err != nil {
		t.Skip("rule-sets not downloaded: " + sets)
	}
	cfg, err := Build(Input{Settings: s, Node: p, RuleSetDir: sets})
	if err != nil {
		t.Fatal(err)
	}
	rules := cfg["dns"].(map[string]any)["rules"].([]any)
	at := map[string]int{}
	for i, r := range rules {
		m := r.(map[string]any)
		switch {
		case m["action"] == "evaluate":
			at["evaluate"] = i
		case m["action"] == "respond":
			at["respond"] = i
		case m["server"] == TagFakeIP && m["rule_set"] == nil && m["domain_suffix"] == nil:
			at["fakeip"] = i
		}
	}
	if _, ok := at["evaluate"]; !ok || at["evaluate"]+1 != at["respond"] || at["respond"] > at["fakeip"] {
		t.Fatalf("rule order %v in %v", at, rules)
	}
	// the lookup before routing leaves the server to these rules
	for _, r := range cfg["route"].(map[string]any)["rules"].([]any) {
		if m := r.(map[string]any); m["action"] == "resolve" && m["server"] != nil {
			t.Errorf("resolve names a server: %v", m)
		}
	}
	check(t, singBox(t), cfg)
}
