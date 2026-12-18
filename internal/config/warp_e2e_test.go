package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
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

	"nextbox/internal/store"
)

// TestWARPMASQUEEndToEnd runs the core with the configuration NextBox writes
// for a WARP MASQUE node, against Cloudflare itself, and asks Cloudflare
// through it who is asking.
//
//	NEXTBOX_WARP_E2E=denied           a device key made here and enrolled nowhere: Cloudflare must
//	                                  turn it away, and nothing may get through
//	NEXTBOX_WARP_E2E=on               a registered device: the answer must say "warp=on"
//	NEXTBOX_WARP_E2E_NODE             the file with the node (its outbound as JSON), for "on"
//	NEXTBOX_WARP_E2E_VERSION          3 (default, QUIC) or 2
//	NEXTBOX_WARP_E2E_PUBLIC_KEY       the endpoint's key, for "denied"
//
// The core only listens on a local port here; nothing touches the system
// proxy and TUN is off.
func TestWARPMASQUEEndToEnd(t *testing.T) {
	expect := os.Getenv("NEXTBOX_WARP_E2E")
	if expect == "" {
		t.Skip("NEXTBOX_WARP_E2E is not set")
	}
	bin := singBox(t)
	var outbound map[string]any
	switch expect {
	case "on":
		content, err := os.ReadFile(os.Getenv("NEXTBOX_WARP_E2E_NODE"))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(content, &outbound); err != nil {
			t.Fatal(err)
		}
	case "denied":
		device, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		private, _ := x509.MarshalECPrivateKey(device)
		outbound = map[string]any{
			"type": "masque-client", "server": "162.159.198.1", "server_port": 443,
			"cloudflare": map[string]any{"private_key": base64.StdEncoding.EncodeToString(private), "public_key": os.Getenv("NEXTBOX_WARP_E2E_PUBLIC_KEY")},
			"address":    []any{"172.16.0.2/32"}, "mtu": 1280,
		}
		if os.Getenv("NEXTBOX_WARP_E2E_VERSION") == "2" {
			outbound["server"], outbound["version"] = "162.159.198.2", 2
		}
	default:
		t.Fatal("NEXTBOX_WARP_E2E must be on or denied")
	}
	node := store.Profile{ID: 1, Name: "WARP MASQUE", Type: "masque-client", Outbound: outbound}
	s := store.DefaultSettings()
	s.RouteMode = "global"
	s.TunEnabled = false
	s.SystemProxy = false
	s.MixedPort = 20897
	cfg, err := Build(Input{Settings: s, Node: &node, ClashAPI: "127.0.0.1:20896", Secret: "x", RuleSetDir: t.TempDir()})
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
	coreLog := func() string {
		content, _ := os.ReadFile(logFile.Name())
		// the keys stay out of what is printed
		return string(content)
	}
	defer func() {
		core.Process.Kill()
		core.Wait()
		logFile.Close()
		if t.Failed() {
			t.Logf("core log:\n%s", coreLog())
		}
	}()
	for range 80 {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:20897", 200*time.Millisecond)
		if err == nil {
			conn.Close()
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	proxy, _ := url.Parse("http://127.0.0.1:20897")
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}, Timeout: 20 * time.Second}
	// the tunnel is made after the core has started: asked again until it is there, or
	// until the core has said why it is not
	var (
		response *http.Response
		trace    string
	)
	refused := func() bool {
		log := coreLog()
		return strings.Contains(log, "access denied") || strings.Contains(log, "unknown certificate")
	}
	for deadline := time.Now().Add(25 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
		response, err = client.Get("https://www.cloudflare.com/cdn-cgi/trace")
		if err == nil {
			body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
			response.Body.Close()
			trace = string(body)
			if response.StatusCode == http.StatusOK {
				break
			}
		}
		if expect == "denied" && refused() {
			break
		}
	}
	switch expect {
	case "on":
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatal("nothing came through: ", err)
		}
		if !strings.Contains(trace, "warp=on") && !strings.Contains(trace, "warp=plus") {
			t.Fatalf("not through WARP:\n%s", trace)
		}
		for _, line := range strings.Split(trace, "\n") {
			if strings.HasPrefix(line, "warp=") || strings.HasPrefix(line, "colo=") || strings.HasPrefix(line, "http=") {
				t.Log(line)
			}
		}
	case "denied":
		if err == nil && response.StatusCode == http.StatusOK {
			t.Fatalf("a key enrolled nowhere got through:\n%s", trace)
		}
		log := coreLog()
		var said string
		for _, line := range strings.Split(log, "\n") {
			if strings.Contains(line, "access denied") || strings.Contains(line, "unknown certificate") {
				said = strings.TrimSpace(line)
				break
			}
		}
		if said == "" {
			t.Fatal("the core does not say that Cloudflare turned the key away")
		}
		if i := strings.Index(said, "endpoint/"); i >= 0 {
			said = said[i:]
		}
		t.Log("the core says: ", said)
	}
}
