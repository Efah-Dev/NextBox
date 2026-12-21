package config

import (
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

// A remote DNS that cannot be reached through the node (its server does not
// get to 1.1.1.1, say), and a backup that cannot either, must not take the
// sites down with them. A name outside
// the lists is looked up before routing; when that fails the connection
// goes on by its name and the node resolves it. Before NextBox-core 1.0.1
// the core closed such a connection after its 10 s timeout, in the smart and
// in the remote mode, while the sites of the foreign list kept working.
func TestRemoteDNSUnreachable(t *testing.T) {
	bin := singBox(t)
	sets, _ := filepath.Abs(filepath.Join("..", "..", "build", "bin", "config", "rule-set"))
	for _, name := range []string{ChinaSites, ChinaIPs, ForeignSites} {
		if _, err := os.Stat(filepath.Join(sets, name+".srs")); err != nil {
			t.Skip("rule-sets not downloaded: " + sets)
		}
	}
	const (
		unknown = "www.smart-resolve.test"
		other   = "api.smart-resolve.test"
		cnHost  = "cdn.smart-resolve.test"
	)
	for _, mode := range []string{store.ResolveSmart, store.ResolveRemote} {
		t.Run(mode, func(t *testing.T) {
			// 114.114.114.114 is in mainland China, the others are not
			direct := newFakeDNSWith(t, map[string]string{unknown: "93.184.216.34", other: "93.184.216.35", cnHost: "114.114.114.114"})
			dead, err := net.ListenPacket("udp", "127.0.0.1:0") // never answers
			if err != nil {
				t.Fatal(err)
			}
			defer dead.Close()
			dead2, err := net.ListenPacket("udp", "127.0.0.1:0") // the backup: never answers either
			if err != nil {
				t.Fatal(err)
			}
			defer dead2.Close()
			nodePort := tunnelNode(t)
			s := store.DefaultSettings()
			s.RouteMode = "rule"
			s.MixedPort = freePort(t)
			s.DirectDNS = "udp://" + direct.addr()
			s.RemoteDNS = "udp://" + dead.LocalAddr().String()
			s.RemoteDNSBackup = "udp://" + dead2.LocalAddr().String()
			s.ResolveDNS = mode
			p := &store.Profile{ID: 1, Name: "node", Type: "http", Outbound: map[string]any{"type": "http", "server": "127.0.0.1", "server_port": nodePort}}
			cfg, err := Build(Input{Settings: s, Node: p, RuleSetDir: sets})
			if err != nil {
				t.Fatal(err)
			}
			delete(cfg, "experimental")
			coreLog := filepath.Join(t.TempDir(), "core.log")
			cfg["log"] = map[string]any{"level": "warn", "output": coreLog}
			for _, srv := range cfg["dns"].(map[string]any)["servers"].([]any) {
				if m := srv.(map[string]any); m["tag"] == TagDNSRemote || m["tag"] == TagDNSBackup {
					delete(m, "detour")
				}
			}
			stop := runCore(t, bin, cfg, s.MixedPort)
			defer stop()
			wait := 20 * time.Second
			get := func(host string) (string, time.Duration) {
				at := time.Now()
				c := &http.Client{Timeout: wait, Transport: &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(s.MixedPort)})}}
				resp, err := c.Get("http://" + host + ":9/")
				if err != nil {
					return "error: " + err.Error(), time.Since(at)
				}
				defer resp.Body.Close()
				b, _ := io.ReadAll(resp.Body)
				return string(b), time.Since(at)
			}
			// the first connection waits for the lookup's timeout, then goes on by name
			got, took := get(unknown)
			t.Logf("%s: first %q after %v", mode, got, took.Round(100*time.Millisecond))
			if got != "via node" {
				t.Fatalf("%s: got %q, want the node", unknown, got)
			}
			if took > 8*time.Second {
				t.Errorf("%s: the first connection took %v", unknown, took)
			}
			// the next ones do not wait: the server is left alone for a while
			for _, host := range []string{unknown, other} {
				got, took = get(host)
				t.Logf("%s: then %s %q after %v", mode, host, got, took.Round(10*time.Millisecond))
				if got != "via node" {
					t.Errorf("%s: got %q, want the node", host, got)
				}
				if took > 2*time.Second {
					t.Errorf("%s: took %v though the server is known not to answer", host, took)
				}
			}
			// the core says so once, in words the apps know (RemoteDNSDown)
			told, backupTold := 0, 0
			logged, _ := os.ReadFile(coreLog)
			for _, line := range strings.Split(string(logged), "\n") {
				if RemoteDNSDown(line) {
					told++
				}
				if RemoteDNSBackupUsed(line) {
					backupTold++
				}
			}
			if told != 1 || backupTold != 1 {
				t.Errorf("the core's log says %d times that nothing answers and %d times that the backup is asked, want once each:\n%s", told, backupTold, logged)
			}
			// with the smart mode a name the direct DNS places in mainland
			// China still goes direct (to a closed port there: no answer, but
			// not through the node)
			if mode == store.ResolveSmart {
				wait = 3 * time.Second
				if got, _ := get(cnHost); got == "via node" {
					t.Errorf("%s went through the node", cnHost)
				}
			}
		})
	}
}
