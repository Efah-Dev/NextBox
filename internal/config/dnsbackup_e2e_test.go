package config

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"nextbox/internal/store"
)

// The backup of the remote DNS, with the built core: the remote DNS never
// answers (a node whose server does not get to it), the backup does. A
// connection made by name is resolved through the backup, and so is a
// program's own query — what a TUN without fake addresses hands the core,
// and what had nobody else to ask before NextBox-core 1.0.2. The first query
// waits for the remote DNS's share of the time; the next ones go to the
// backup at once.
func TestRemoteDNSBackupEndToEnd(t *testing.T) {
	bin := singBox(t)
	sets, _ := filepath.Abs(filepath.Join("..", "..", "build", "bin", "config", "rule-set"))
	for _, name := range []string{ChinaSites, ChinaIPs, ForeignSites} {
		if _, err := os.Stat(filepath.Join(sets, name+".srs")); err != nil {
			t.Skip("rule-sets not downloaded: " + sets)
		}
	}
	const (
		site  = "www.dns-backup.test"
		other = "api.dns-backup.test"
		asked = "app.dns-backup.test"
	)
	names := map[string]string{site: "93.184.216.34", other: "93.184.216.35", asked: "93.184.216.36"}
	direct := newFakeDNSWith(t, names) // not in mainland China: the smart mode goes on to the remote DNS
	backup := newFakeDNSWith(t, names)
	dead, err := net.ListenPacket("udp", "127.0.0.1:0") // never answers
	if err != nil {
		t.Fatal(err)
	}
	defer dead.Close()
	nodePort := tunnelNode(t)
	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.MixedPort = freePort(t)
	s.DirectDNS = "udp://" + direct.addr()
	s.RemoteDNS = "udp://" + dead.LocalAddr().String()
	s.RemoteDNSBackup = "udp://" + backup.addr()
	p := &store.Profile{ID: 1, Name: "node", Type: "http", Outbound: map[string]any{"type": "http", "server": "127.0.0.1", "server_port": nodePort}}
	cfg, err := Build(Input{Settings: s, Node: p, RuleSetDir: sets})
	if err != nil {
		t.Fatal(err)
	}
	delete(cfg, "experimental")
	// the fake servers are asked directly (UDP does not pass the HTTP node)
	dns := cfg["dns"].(map[string]any)
	for _, srv := range dns["servers"].([]any) {
		if m := srv.(map[string]any); m["tag"] == TagDNSRemote || m["tag"] == TagDNSBackup {
			delete(m, "detour")
		}
	}
	if got := dns["backup"].(map[string]string)[TagDNSRemote]; got != TagDNSBackup {
		t.Fatalf("backup of the remote DNS: %q", got)
	}
	// the programs' own queries, as a TUN hands them over: a DNS inbound
	dnsPort := freePort(t)
	cfg["inbounds"] = append(cfg["inbounds"].([]any), map[string]any{"type": "direct", "tag": "dns-in", "listen": "127.0.0.1", "listen_port": dnsPort, "network": "udp"})
	route := cfg["route"].(map[string]any)
	route["rules"] = append([]any{map[string]any{"inbound": "dns-in", "action": "hijack-dns"}}, route["rules"].([]any)...)
	coreLog := filepath.Join(t.TempDir(), "core.log")
	cfg["log"] = map[string]any{"level": "warn", "output": coreLog}
	stop := runCore(t, bin, cfg, s.MixedPort)
	defer stop()

	// a program's own query: the first waits for the remote DNS (4 s of the
	// 10 a query has), the backup answers
	resolver := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		return net.Dial("udp", "127.0.0.1:"+strconv.Itoa(dnsPort))
	}}
	lookup := func(host string) (string, time.Duration) {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		at := time.Now()
		ips, err := resolver.LookupIP(ctx, "ip4", host+".")
		if err != nil {
			return "error: " + err.Error(), time.Since(at)
		}
		return ips[0].String(), time.Since(at)
	}
	got, took := lookup(asked)
	t.Logf("a program's query: %s after %v", got, took.Round(100*time.Millisecond))
	if got != names[asked] {
		t.Fatalf("%s: got %q, want %s from the backup", asked, got, names[asked])
	}
	if took < 3*time.Second || took > 6*time.Second {
		t.Errorf("the first query took %v, want the remote DNS's 4 s and then the backup", took)
	}
	if backup.count(asked) == 0 {
		t.Errorf("%s: the backup was not asked", asked)
	}
	// the remote DNS is left alone now: the next query does not wait
	got, took = lookup(other)
	t.Logf("the next query: %s after %v", got, took.Round(10*time.Millisecond))
	if got != names[other] || took > time.Second {
		t.Errorf("%s: got %q after %v", other, got, took)
	}

	// a connection by name (the system proxy): looked up through the backup
	// without waiting, and sent through the node
	c := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(s.MixedPort)})}}
	at := time.Now()
	resp, err := c.Get("http://" + site + ":9/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	t.Logf("a connection by name: %q after %v", body, time.Since(at).Round(10*time.Millisecond))
	if string(body) != "via node" || time.Since(at) > 2*time.Second {
		t.Errorf("%s: got %q after %v, want the node at once", site, body, time.Since(at))
	}
	if backup.count(site) == 0 {
		t.Errorf("%s: the backup was not asked", site)
	}

	// the log says once that the backup is asked, and never that nothing answers
	logged, _ := os.ReadFile(coreLog)
	used, down := 0, 0
	for _, line := range strings.Split(string(logged), "\n") {
		if RemoteDNSBackupUsed(line) {
			used++
		}
		if RemoteDNSDown(line) {
			down++
		}
	}
	if used != 1 || down != 0 {
		t.Errorf("the log says %d times that the backup is asked and %d times that nothing answers, want 1 and 0:\n%s", used, down, logged)
	}
}

// What the configuration says about backups: the remote DNS has one unless
// the backup names the same server; a subscription's own DNS falls back on
// the remote DNS of the settings first.
func TestRemoteDNSBackupConfig(t *testing.T) {
	node := &store.Profile{ID: 1, GroupID: 7, Name: "node", Type: "http", Outbound: map[string]any{"type": "http", "server": "127.0.0.1", "server_port": 1}}
	build := func(change func(*store.Settings), groups map[int64]store.GroupDNS) (map[string]string, map[string]string) {
		t.Helper()
		s := store.DefaultSettings()
		s.RouteMode = "rule"
		if change != nil {
			change(&s)
		}
		cfg, err := Build(Input{Settings: s, Node: node, RuleSetDir: t.TempDir(), SkipMissingRuleSets: true, GroupDNS: groups})
		if err != nil {
			t.Fatal(err)
		}
		dns := cfg["dns"].(map[string]any)
		servers := map[string]string{}
		for _, srv := range dns["servers"].([]any) {
			m := srv.(map[string]any)
			servers[m["tag"].(string)], _ = m["server"].(string)
			if m["tag"] == TagDNSBackup && m["detour"] != TagProxy {
				t.Errorf("the backup is not asked through the node: %v", m)
			}
		}
		backups, _ := dns["backup"].(map[string]string)
		return backups, servers
	}
	// the default: Cloudflare's, backed by Google's
	backups, servers := build(nil, nil)
	if backups[TagDNSRemote] != TagDNSBackup || servers[TagDNSBackup] != "8.8.8.8" {
		t.Errorf("default: backups %v, servers %v", backups, servers)
	}
	// another remote DNS is backed by Cloudflare's
	backups, servers = build(func(s *store.Settings) { s.RemoteDNS = "https://8.8.8.8/dns-query" }, nil)
	if backups[TagDNSRemote] != TagDNSBackup || servers[TagDNSBackup] != "1.1.1.1" {
		t.Errorf("Google's remote DNS: backups %v, servers %v", backups, servers)
	}
	// one's own
	backups, servers = build(func(s *store.Settings) { s.RemoteDNSBackup = "tls://9.9.9.9" }, nil)
	if backups[TagDNSRemote] != TagDNSBackup || servers[TagDNSBackup] != "9.9.9.9" {
		t.Errorf("own backup: backups %v, servers %v", backups, servers)
	}
	// the same server twice is no backup
	backups, servers = build(func(s *store.Settings) { s.RemoteDNSBackup = " HTTPS://1.1.1.1/dns-query " }, nil)
	if len(backups) != 0 || servers[TagDNSBackup] != "" {
		t.Errorf("the same server as backup: backups %v, servers %v", backups, servers)
	}
	// direct mode has no remote DNS, so nothing to back
	backups, _ = build(func(s *store.Settings) { s.RouteMode = "direct" }, nil)
	if len(backups) != 0 {
		t.Errorf("direct mode: backups %v", backups)
	}
	// a subscription's own DNS: then the settings' remote DNS, then the backup
	sub := map[int64]store.GroupDNS{7: {Remote: "tls://10.8.0.53"}}
	for _, mode := range []string{store.ResolveSmart, store.ResolveRemote, store.ResolveDirect} {
		backups, servers = build(func(s *store.Settings) { s.ResolveDNS = mode }, sub)
		if backups[TagDNSRemote] != TagDNSRouting || backups[TagDNSRouting] != TagDNSBackup ||
			servers[TagDNSRemote] != "10.8.0.53" || servers[TagDNSRouting] != "1.1.1.1" || servers[TagDNSBackup] != "8.8.8.8" {
			t.Errorf("subscription DNS, %s: backups %v, servers %v", mode, backups, servers)
		}
	}
	// an address that cannot be used does not keep the core from starting: the
	// backup is the one NextBox picks (the settings refuse such an address)
	backups, servers = build(func(s *store.Settings) { s.RemoteDNSBackup = "abc://nowhere" }, nil)
	if backups[TagDNSRemote] != TagDNSBackup || servers[TagDNSBackup] != "8.8.8.8" {
		t.Errorf("unusable backup address: backups %v, servers %v", backups, servers)
	}
	if CheckBackupDNS("abc://nowhere") == nil || CheckBackupDNS("") != nil || CheckBackupDNS(" tls://9.9.9.9 ") != nil {
		t.Error("CheckBackupDNS")
	}
}

func TestAutoBackupDNS(t *testing.T) {
	const cloudflare, google = "https://1.1.1.1/dns-query", "https://8.8.8.8/dns-query"
	for remote, want := range map[string]string{
		"https://1.1.1.1/dns-query":                google,
		"tls://1.0.0.1":                            google,
		"1.1.1.1":                                  google,
		"HTTPS://Cloudflare-DNS.com/dns-query":     google,
		"tls://one.one.one.one:853":                google,
		"https://[2606:4700:4700::1111]/dns-query": google,
		"https://8.8.8.8/dns-query":                cloudflare,
		"https://dns.google/dns-query":             cloudflare,
		"tls://9.9.9.9":                            cloudflare,
		"udp://10.8.0.53:5353":                     cloudflare,
		"local":                                    cloudflare,
		"":                                         cloudflare,
	} {
		if got := AutoBackupDNS(remote); got != want {
			t.Errorf("%q: %s, want %s", remote, got, want)
		}
	}
}
