package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"nextbox/internal/core"
	"nextbox/internal/stall"
	"nextbox/internal/store"
)

// udpRelay passes datagrams between clients and a UDP server, a flow per
// client port. cut: the flows that exist pass nothing any more, in either
// direction, and nobody is told; flows that begin afterwards pass. That is
// a QUIC connection whose path died (a mobile network that moved the port,
// UDP that is throttled) while the server itself is fine.
type udpRelay struct {
	front *net.UDPConn
	to    *net.UDPAddr
	mu    sync.Mutex
	flows map[string]*net.UDPConn
	dead  map[string]bool
}

func newUDPRelay(t *testing.T, port int) *udpRelay {
	front, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	r := &udpRelay{front: front, to: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}, flows: map[string]*net.UDPConn{}, dead: map[string]bool{}}
	go func() {
		buf := make([]byte, 65536)
		for {
			n, from, err := front.ReadFromUDP(buf)
			if err != nil {
				return
			}
			key := from.String()
			r.mu.Lock()
			flow, dead := r.flows[key], r.dead[key]
			if flow == nil && !dead {
				if flow, err = net.DialUDP("udp4", nil, r.to); err == nil {
					r.flows[key] = flow
					go func(flow *net.UDPConn, from *net.UDPAddr, key string) {
						back := make([]byte, 65536)
						for {
							n, err := flow.Read(back)
							if err != nil {
								return
							}
							r.mu.Lock()
							dead := r.dead[key]
							r.mu.Unlock()
							if !dead {
								front.WriteToUDP(back[:n], from)
							}
						}
					}(flow, from, key)
				}
			}
			r.mu.Unlock()
			if flow != nil && !dead {
				flow.Write(buf[:n])
			}
		}
	}()
	t.Cleanup(func() {
		front.Close()
		r.mu.Lock()
		for _, f := range r.flows {
			f.Close()
		}
		r.mu.Unlock()
	})
	return r
}

func (r *udpRelay) port() int { return r.front.LocalAddr().(*net.UDPAddr).Port }

func (r *udpRelay) cut() {
	r.mu.Lock()
	for key := range r.flows {
		r.dead[key] = true
	}
	r.mu.Unlock()
}

// keyPair writes a self-signed certificate and its key into dir.
func keyPair(t *testing.T, dir string) (cert, key string) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "example.org"}, DNSNames: []string{"example.org"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cert, key = filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600)
	return cert, key
}

// The case users reported as a bug of the program (3.1.0 called it 内核连接卡住
// and asked for a report): a node that carries everything on one QUIC
// connection, whose path dies while the node itself is fine. With real
// cores: the monitor finds it, sees that a new connection to the node works,
// calls it the node's connection that broke (not the core), has the core
// drop its connections, and the traffic goes on. The record asks for no
// report. (The node keeps its connection for a minute by its own setting,
// so that it is the monitor that must act: with NextBox's own 15 seconds
// the core is through again by itself at about the time the checks run.)
func TestStallLiveDeadConnection(t *testing.T) {
	bin, _ := filepath.Abs(filepath.Join("..", "..", "build", "bin", "core", "NextBoxCore.exe"))
	if _, err := os.Stat(bin); err != nil {
		t.Skip("the core is not built: " + bin)
	}
	if testing.Short() {
		t.Skip("takes about a minute")
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/big" {
			flusher, _ := w.(http.Flusher)
			chunk := make([]byte, 16<<10)
			for i := 0; i < 12; i++ {
				if _, err := w.Write(chunk); err != nil {
					return
				}
				if flusher != nil {
					flusher.Flush()
				}
				select {
				case <-r.Context().Done():
					return
				case <-time.After(150 * time.Millisecond):
				}
			}
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()

	// the node: TUIC, behind the relay
	const id = "6ba7b810-9dad-41d1-80b4-00c04fd430c8"
	certDir := t.TempDir()
	cert, key := keyPair(t, certDir)
	nodePort, _ := core.FreePort()
	apiPort, _ := core.FreePort()
	api := core.NewAPI("127.0.0.1:"+strconv.Itoa(apiPort), "s")
	node, err := core.Start(context.Background(), bin, t.TempDir(), map[string]any{
		"log": map[string]any{"level": "error"},
		"inbounds": []any{map[string]any{"type": "tuic", "listen": "127.0.0.1", "listen_port": nodePort, "congestion_control": "cubic",
			"users": []any{map[string]any{"uuid": id, "password": "p"}},
			"tls":   map[string]any{"enabled": true, "server_name": "example.org", "certificate_path": cert, "key_path": key, "alpn": []string{"h3"}}}},
		"outbounds":    []any{map[string]any{"type": "direct"}},
		"experimental": map[string]any{"clash_api": map[string]any{"external_controller": api.Addr, "secret": api.Secret}},
	}, api, core.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer node.Stop()
	way := newUDPRelay(t, nodePort)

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
	s.MixedPort, s.SystemProxy, s.TunEnabled, s.RouteMode = mixed, false, false, "global"
	s.TestURL, s.TestTimeout = target.URL, 3000
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	p, err := st.SaveProfile(store.Profile{GroupID: st.Groups()[0].ID, Name: "Hidden Node 9", Type: "tuic", Outbound: map[string]any{
		"type": "tuic", "server": "127.0.0.1", "server_port": way.port(), "uuid": id, "password": "p", "congestion_control": "cubic", "idle_timeout": "1m",
		"tls": map[string]any{"enabled": true, "server_name": "example.org", "insecure": true, "alpn": []any{"h3"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSelected(p.ID); err != nil {
		t.Fatal(err)
	}

	old, oldURLs := stallTuning, stall.DirectURLs
	// (the traffic of this test goes in through the probe's port: see stallOwnPort)
	stallOwnPort = false
	defer func() { stallOwnPort = true }()
	stallTuning = stall.Defaults()
	stallTuning.Grace, stallTuning.SampleEvery, stallTuning.PendingAge = 2*time.Second, 2*time.Second, 3*time.Second
	stallTuning.ProbeEvery, stallTuning.Tail, stallTuning.TailEvery = 2*time.Second, 4*time.Second, 2*time.Second
	stall.DirectURLs = []string{target.URL}
	defer func() { stallTuning, stall.DirectURLs = old, oldURLs }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &App{ctx: ctx, baseDir: base, store: st, logs: newLogBuffer(500)}
	a.startStallMonitor(st.Settings())
	a.logs.sink = a.stall.Log
	if err := a.Connect(); err != nil {
		t.Fatal(err)
	}
	defer a.Disconnect()
	a.mu.Lock()
	probe := a.probe
	a.mu.Unlock()
	if probe == nil {
		t.Fatal("no probe port")
	}

	// a user: a request through the core to the node, over and over
	via := &url.URL{Scheme: "http", User: url.UserPassword(probe.User, probe.Password), Host: "127.0.0.1:" + strconv.Itoa(probe.Port)}
	get := func(timeout time.Duration) error {
		c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(via), DisableKeepAlives: true}, Timeout: timeout}
		resp, err := c.Get(target.URL + "/big")
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		_, err = io.Copy(io.Discard, resp.Body)
		return err
	}
	if err := get(10 * time.Second); err != nil {
		t.Fatalf("the TUIC node does not pass traffic: %v\nlog:\n%s", err, strings.Join(a.logs.Snapshot().Lines, "\n"))
	}
	go func() {
		for ctx.Err() == nil {
			go get(40 * time.Second)
			select {
			case <-ctx.Done():
			case <-time.After(400 * time.Millisecond):
			}
		}
	}()
	wait := func(what string, limit time.Duration, ok func(stall.State) bool) stall.State {
		t.Helper()
		end := time.Now().Add(limit)
		for time.Now().Before(end) {
			if s := a.StallState(); ok(s) {
				return s
			}
			time.Sleep(300 * time.Millisecond)
		}
		t.Fatalf("%s: not within %s.\nmonitor: %s\nlog:\n%s", what, limit, a.stall.Debug(), strings.Join(a.logs.Snapshot().Lines, "\n"))
		return stall.State{}
	}

	time.Sleep(8 * time.Second) // all is well for a while
	if s := a.StallState(); s.Now != nil || s.Last != nil {
		t.Fatalf("a stall while all is well: %+v", s)
	}
	// the path of the connection dies; the node stays
	way.cut()
	cutAt := time.Now()
	seen := map[string]bool{}
	first := wait("the stall", 45*time.Second, func(s stall.State) bool {
		if s.Now != nil {
			seen[s.Now.Verdict] = true
		}
		if s.Last != nil {
			seen[s.Last.Verdict] = true
		}
		return (s.Now != nil && s.Now.Verdict != "") || s.Last != nil
	})
	it := first.Now
	if it == nil {
		it = first.Last
	}
	t.Logf("judged %.0f s after the path died: %s — %s", time.Since(cutAt).Seconds(), it.Label, it.Text)
	last := wait("the recovery", 40*time.Second, func(s stall.State) bool {
		if s.Now != nil {
			seen[s.Now.Verdict] = true
		}
		return s.Now == nil && s.Last != nil
	})
	t.Logf("through again %.0f s after the path died (the core alone would have waited a minute)", time.Since(cutAt).Seconds())
	if err := get(10 * time.Second); err != nil {
		t.Errorf("after the recovery a request still fails: %v", err)
	}
	time.Sleep(6 * time.Second) // the tail
	rec, err := a.StallRecord(last.Last.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Verdict != stall.VerdictConn || !rec.Reset {
		t.Errorf("record: verdict %q (%s), reset %v; checks %+v", rec.Verdict, rec.Label, rec.Reset, rec.Checks)
	}
	if seen[stall.VerdictStuck] || seen[stall.VerdictCore] || stall.Reportable(rec.Verdict) {
		t.Errorf("a path that died was held against the program: verdicts seen %v", seen)
	}
	if _, body := stall.Report(rec, false); strings.Contains(body, "反馈给我们") || strings.Contains(body, "Hidden Node") {
		t.Errorf("the report:\n%s", body)
	}
	if time.Since(cutAt) > 50*time.Second {
		t.Errorf("it took %.0f s", time.Since(cutAt).Seconds())
	}
}
