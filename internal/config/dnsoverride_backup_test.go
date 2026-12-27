package config

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"nextbox/internal/store"
)

// The server of a DNS override that gives no answer, with the built core: the
// first query for one of its domains waits 4 seconds and is answered by the
// remote DNS, the next ones at once, and the log says so once.
func TestDNSOverrideBackupEndToEnd(t *testing.T) {
	bin := singBox(t)
	sets, _ := filepath.Abs(filepath.Join("..", "..", "build", "bin", "config", "rule-set"))
	for _, name := range []string{ChinaSites, ChinaIPs, ForeignSites} {
		if _, err := os.Stat(filepath.Join(sets, name+".srs")); err != nil {
			t.Skip("rule-sets not downloaded: " + sets)
		}
	}
	const first, second = "a.dns-override.test", "b.dns-override.test"
	names := map[string]string{first: "93.184.216.40", second: "93.184.216.41"}
	direct := newFakeDNSWith(t, names)
	remote := newFakeDNSWith(t, names)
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
	s.RemoteDNS = "udp://" + remote.addr()
	s.DNSOverrides = []store.DNSOverride{
		{Domains: []string{"nas.home.arpa"}, IPs: []string{"192.168.1.20"}},
		{Domains: []string{"dns-override.test"}, Server: "udp://" + dead.LocalAddr().String()},
	}
	p := &store.Profile{ID: 1, Name: "node", Type: "http", Outbound: map[string]any{"type": "http", "server": "127.0.0.1", "server_port": nodePort}}
	cfg, err := Build(Input{Settings: s, Node: p, RuleSetDir: sets})
	if err != nil {
		t.Fatal(err)
	}
	delete(cfg, "experimental")
	dns := cfg["dns"].(map[string]any)
	for _, srv := range dns["servers"].([]any) {
		if m := srv.(map[string]any); m["tag"] == TagDNSRemote || m["tag"] == TagDNSBackup {
			delete(m, "detour") // the fake servers are asked directly
		}
	}
	backups := dns["backup"].(map[string]string)
	if backups["dns-override-2"] != TagDNSRemote {
		t.Fatalf("backup of the override's server: %q (%v)", backups["dns-override-2"], backups)
	}
	if _, has := backups[TagDNSHosts]; has {
		t.Errorf("fixed addresses got a backup: %v", backups)
	}
	dnsPort := freePort(t)
	cfg["inbounds"] = append(cfg["inbounds"].([]any), map[string]any{"type": "direct", "tag": "dns-in", "listen": "127.0.0.1", "listen_port": dnsPort, "network": "udp"})
	route := cfg["route"].(map[string]any)
	route["rules"] = append([]any{map[string]any{"inbound": "dns-in", "action": "hijack-dns"}}, route["rules"].([]any)...)
	coreLog := filepath.Join(t.TempDir(), "core.log")
	cfg["log"] = map[string]any{"level": "warn", "output": coreLog}
	stop := runCore(t, bin, cfg, s.MixedPort)
	defer stop()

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
	got, took := lookup(first)
	t.Logf("the first query: %s after %v", got, took.Round(100*time.Millisecond))
	if got != names[first] {
		t.Fatalf("%s: got %q, want %s from the remote DNS", first, got, names[first])
	}
	if took < 3*time.Second || took > 6*time.Second {
		t.Errorf("the first query took %v, want the override's 4 s and then the remote DNS", took)
	}
	if remote.count(first) == 0 {
		t.Errorf("%s: the remote DNS was not asked", first)
	}
	got, took = lookup(second)
	t.Logf("the next query: %s after %v", got, took.Round(10*time.Millisecond))
	if got != names[second] || took > time.Second {
		t.Errorf("%s: got %q after %v, want it at once", second, got, took)
	}

	logged, _ := os.ReadFile(coreLog)
	told := 0
	for _, line := range strings.Split(string(logged), "\n") {
		if n, ok := OverrideDNSDown(line); ok {
			told++
			if n != 1 {
				t.Errorf("the line names override %d, want 1: %s", n, line)
			}
		}
		if RemoteDNSBackupUsed(line) || RemoteDNSDown(line) {
			t.Errorf("taken for a line about the remote DNS: %s", line)
		}
	}
	if told != 1 {
		t.Errorf("the log says %d times that the override's server is silent, want 1:\n%s", told, logged)
	}
}

// Which servers of the overrides get a backup, and how the core's lines are read.
func TestDNSOverrideBackupConfig(t *testing.T) {
	node := sampleProfiles(t)[0]
	s := store.DefaultSettings()
	s.RouteMode = "global"
	s.DNSOverrides = []store.DNSOverride{
		{Domains: []string{"a.example"}, Server: "https://dns.example.org/dns-query"},
		{Domains: []string{"b.example"}, Server: "local"},
		{Domains: []string{"c.example"}, Server: "rcode://refused"},
		{Domains: []string{"d.example"}, Server: "10.8.0.53", ViaProxy: true},
	}
	cfg, err := Build(Input{Settings: s, Node: &node, ClashAPI: "127.0.0.1:9090", Secret: "x"})
	if err != nil {
		t.Fatal(err)
	}
	backups, _ := cfg["dns"].(map[string]any)["backup"].(map[string]string)
	for tag, want := range map[string]string{"dns-override-1": TagDNSRemote, "dns-override-2": "", "dns-override-3": "", "dns-override-4": TagDNSRemote} {
		if backups[tag] != want {
			t.Errorf("backup of %s: %q, want %q", tag, backups[tag], want)
		}
	}
	// without a proxy the direct DNS stands in
	s.RouteMode = "direct"
	cfg, err = Build(Input{Settings: s, Node: &node, ClashAPI: "127.0.0.1:9090", Secret: "x"})
	if err != nil {
		t.Fatal(err)
	}
	backups, _ = cfg["dns"].(map[string]any)["backup"].(map[string]string)
	if backups["dns-override-1"] != TagDNSDirect {
		t.Errorf("direct mode: backup of dns-override-1 is %q, want %s", backups["dns-override-1"], TagDNSDirect)
	}
	if bin := singBox(t); bin != "" {
		check(t, bin, cfg)
	}

	for line, want := range map[string]int{
		"WARN dns: DNS server dns-override-3 did not answer (context deadline exceeded): its backup dns-remote is asked for 30s": 2,
		"WARN dns: DNS server dns-override-12 did not answer (EOF): its backup dns-direct is asked for 1m0s":                     11,
		"WARN dns: DNS server dns-override-3 did not answer, nor did its backup dns-remote (context deadline exceeded)":          -1,
		"WARN dns: DNS server dns-remote did not answer (context deadline exceeded): its backup dns-remote-backup is asked":      -1,
		"INFO dns: exchange dns-override-3": -1,
	} {
		n, ok := OverrideDNSDown(line)
		if (want < 0) == ok || (ok && n != want) {
			t.Errorf("%q → %d, %v; want %d", line, n, ok, want)
		}
	}
}
