package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"nextbox/internal/store"
)

// socksUDPQuery asks a DNS server for cloudflare.com over UDP through a
// SOCKS5 proxy and returns the size of the answer.
func socksUDPQuery(proxy string, server [4]byte, port uint16) (int, error) {
	control, err := net.DialTimeout("tcp", proxy, 3*time.Second)
	if err != nil {
		return 0, err
	}
	defer control.Close()
	control.SetDeadline(time.Now().Add(15 * time.Second))
	reply := make([]byte, 10)
	if _, err = control.Write([]byte{5, 1, 0}); err != nil {
		return 0, err
	}
	if _, err = io.ReadFull(control, reply[:2]); err != nil || reply[1] != 0 {
		return 0, fmt.Errorf("SOCKS5 greeting: %v %v", reply[:2], err)
	}
	if _, err = control.Write([]byte{5, 3, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return 0, err
	}
	if _, err = io.ReadFull(control, reply); err != nil || reply[1] != 0 || reply[3] != 1 {
		return 0, fmt.Errorf("SOCKS5 UDP associate: %v %v", reply, err)
	}
	relay := &net.UDPAddr{IP: net.IP(reply[4:8]), Port: int(reply[8])<<8 | int(reply[9])}
	if relay.IP.IsUnspecified() {
		relay.IP = net.IPv4(127, 0, 0, 1)
	}
	conn, err := net.DialUDP("udp", nil, relay)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	question := []byte{0x12, 0x34, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 10, 'c', 'l', 'o', 'u', 'd', 'f', 'l', 'a', 'r', 'e', 3, 'c', 'o', 'm', 0, 0, 1, 0, 1}
	packet := append([]byte{0, 0, 0, 1, server[0], server[1], server[2], server[3], byte(port >> 8), byte(port)}, question...)
	buffer := make([]byte, 1500)
	for attempt := 0; attempt < 4; attempt++ {
		if _, err = conn.Write(packet); err != nil {
			return 0, err
		}
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		n, readErr := conn.Read(buffer)
		if readErr != nil {
			err = readErr
			continue
		}
		if n < 10+12 || buffer[10] != 0x12 || buffer[11] != 0x34 || buffer[13]&0x0f != 0 || buffer[16]|buffer[17] == 0 {
			return 0, fmt.Errorf("not a DNS answer: % x", buffer[:min(n, 40)])
		}
		return n - 10, nil
	}
	return 0, err
}

// TestWARPMASQUEEndToEnd runs the core with the configuration NextBox writes
// for a WARP MASQUE node, against Cloudflare itself, and asks Cloudflare
// through it who is asking.
//
//	NEXTBOX_WARP_E2E=denied           a device key made here and enrolled nowhere: Cloudflare must
//	                                  turn it away, and nothing may get through
//	NEXTBOX_WARP_E2E=on               a registered device: the answer must say "warp=on"
//	NEXTBOX_WARP_E2E_NODE             the file with the node (its outbound as JSON), for "on"
//	NEXTBOX_WARP_E2E_IDLE             for "on": seconds to leave the tunnel alone before asking once more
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
		// more than a page: 20 MB, every byte of it
		const size = 20_000_000
		began := time.Now()
		big := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}, Timeout: 3 * time.Minute}
		response, err = big.Get("https://speed.cloudflare.com/__down?bytes=20000000")
		if err != nil {
			t.Fatal("download: ", err)
		}
		got, err := io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if err != nil || got != size {
			// (the status tells a refusal by the site from a tunnel that broke)
			t.Fatalf("download: HTTP %d, %d of %d bytes, %v", response.StatusCode, got, size, err)
		}
		t.Logf("20 MB in %.1f s (%.1f Mbit/s)", time.Since(began).Seconds(), size*8/1e6/time.Since(began).Seconds())
		// IPv6 inside the tunnel: an address, so nothing is looked up
		if addrs, _ := outbound["address"].([]any); len(addrs) > 1 {
			response, err = client.Get("https://[2606:4700:4700::1111]/cdn-cgi/trace")
			if err != nil {
				t.Error("IPv6: ", err)
			} else {
				body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
				response.Body.Close()
				if !strings.Contains(string(body), "warp=on") || !strings.Contains(string(body), "ip=2") {
					t.Errorf("IPv6: not through WARP:\n%s", body)
				} else {
					t.Log("IPv6: warp=on")
				}
			}
		}
		// UDP: a DNS question to 1.1.1.1 through the SOCKS5 side of the local port
		if answer, err := socksUDPQuery("127.0.0.1:20897", [4]byte{1, 1, 1, 1}, 53); err != nil {
			t.Error("UDP: ", err)
		} else {
			t.Logf("UDP: a DNS answer of %d bytes", answer)
		}
		// left alone for a while (NEXTBOX_WARP_E2E_IDLE, seconds), the tunnel must still carry
		if idle, _ := strconv.Atoi(os.Getenv("NEXTBOX_WARP_E2E_IDLE")); idle > 0 {
			client.CloseIdleConnections()
			time.Sleep(time.Duration(idle) * time.Second)
			began := time.Now()
			response, err = client.Get("https://www.cloudflare.com/cdn-cgi/trace")
			if err != nil {
				t.Fatalf("after %d s of nothing: %v", idle, err)
			}
			body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
			response.Body.Close()
			if !strings.Contains(string(body), "warp=on") {
				t.Fatalf("after %d s of nothing, not through WARP:\n%s", idle, body)
			}
			t.Logf("after %d s of nothing: warp=on in %d ms", idle, time.Since(began).Milliseconds())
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
