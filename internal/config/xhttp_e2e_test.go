package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nextbox/internal/link"
	"nextbox/internal/store"
)

// TestXHTTPEndToEnd takes share links of XHTTP nodes that really exist (the
// interop setup of NextBox-core: an Xray-core server on the loopback), builds
// the configuration NextBox would write for each, runs the core with it and
// fetches a page through it.
//
//	NEXTBOX_E2E_LINKS  the links, one per line
//	NEXTBOX_E2E_URL    what to fetch
//	NEXTBOX_E2E_SHA256 the checksum of what must come back
//
// The core only listens on a local port here; nothing touches the system
// proxy and TUN is off.
func TestXHTTPEndToEnd(t *testing.T) {
	links := strings.Fields(os.Getenv("NEXTBOX_E2E_LINKS"))
	if len(links) == 0 {
		t.Skip("NEXTBOX_E2E_LINKS is not set")
	}
	bin := singBox(t)
	for _, raw := range links {
		n, err := link.Parse(raw)
		if err != nil {
			t.Errorf("%s: %v", raw, err)
			continue
		}
		t.Run(n.Name, func(t *testing.T) {
			content, _ := json.Marshal(n.Outbound)
			var outbound map[string]any
			json.Unmarshal(content, &outbound)
			node := store.Profile{ID: 1, Name: n.Name, Type: n.Type(), Outbound: outbound}
			s := store.DefaultSettings()
			s.RouteMode = "global"
			s.TunEnabled = false
			s.SystemProxy = false
			s.MixedPort = 20899
			cfg, err := Build(Input{Settings: s, Node: &node, ClashAPI: "127.0.0.1:20898", Secret: "x", RuleSetDir: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			written, _ := json.MarshalIndent(cfg, "", "  ")
			path := filepath.Join(dir, "config.json")
			os.WriteFile(path, written, 0o600)
			logFile, _ := os.Create(filepath.Join(dir, "core.log"))
			core := exec.Command(bin, "run", "-c", path, "-D", dir)
			core.Stdout, core.Stderr = logFile, logFile
			if err := core.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				core.Process.Kill()
				core.Wait()
				logFile.Close()
				if t.Failed() {
					log, _ := os.ReadFile(logFile.Name())
					t.Logf("core log:\n%s\n--- outbound ---\n%s", log, content)
				}
			}()
			for range 80 {
				conn, err := net.DialTimeout("tcp", "127.0.0.1:20899", 200*time.Millisecond)
				if err == nil {
					conn.Close()
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			proxy, _ := url.Parse("http://127.0.0.1:20899")
			client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}, Timeout: 30 * time.Second}
			for round := range 3 {
				response, err := client.Get(os.Getenv("NEXTBOX_E2E_URL"))
				if err != nil {
					t.Fatalf("round %d: %v", round, err)
				}
				sum := sha256.New()
				size, err := io.Copy(sum, response.Body)
				response.Body.Close()
				if err != nil || hex.EncodeToString(sum.Sum(nil)) != os.Getenv("NEXTBOX_E2E_SHA256") {
					t.Fatalf("round %d: %d bytes, %v: not what the server sends", round, size, err)
				}
			}
		})
	}
}
