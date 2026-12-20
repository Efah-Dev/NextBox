package config

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"nextbox/internal/store"
)

// The exit check's inbound goes straight to the node in use, whatever the
// rules say: here the site would go direct (a LAN address, and the last step
// goes direct too), yet through the probe port it reaches the node.
func TestProbeGoesToTheNode(t *testing.T) {
	bin := singBox(t)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "direct") }))
	defer web.Close()
	// the "node": an HTTP proxy that opens the tunnel (CONNECT) and answers
	// the request sent through it itself
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n")
		if _, err := http.ReadRequest(rw.Reader); err != nil {
			return
		}
		io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 8\r\nConnection: close\r\n\r\nvia node")
	}))
	defer node.Close()
	nodeURL, _ := url.Parse(node.URL)
	nodePort, _ := strconv.Atoi(nodeURL.Port())

	s := store.DefaultSettings()
	s.RouteMode = "rule"
	s.FinalTarget = store.TargetDirect
	s.MixedPort = freePort(t)
	p := &store.Profile{ID: 1, Name: "node", Type: "http", Outbound: map[string]any{"type": "http", "server": "127.0.0.1", "server_port": nodePort}}
	probe := &Probe{Port: freePort(t), User: "nextbox", Password: "secret"}
	cfg, err := Build(Input{Settings: s, Node: p, RuleSetDir: t.TempDir(), SkipMissingRuleSets: true, Probe: probe})
	if err != nil {
		t.Fatal(err)
	}
	delete(cfg, "experimental")
	stop := runCore(t, bin, cfg, probe.Port)
	defer stop()

	get := func(proxy *url.URL) string {
		t.Helper()
		c := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}}
		resp, err := c.Get(web.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	if got := get(&url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(s.MixedPort)}); got != "direct" {
		t.Errorf("mixed port: got %q, want the rules (direct)", got)
	}
	probeURL := &url.URL{Scheme: "http", User: url.UserPassword(probe.User, probe.Password), Host: "127.0.0.1:" + strconv.Itoa(probe.Port)}
	if got := get(probeURL); got != "via node" {
		t.Errorf("probe port: got %q, want the node", got)
	}
	// the direct account of the same port leaves directly: with the TUN up it is
	// the only way a request of NextBox itself gets past the node
	directURL := &url.URL{Scheme: "http", User: url.UserPassword(ProbeDirectUser, probe.Password), Host: probeURL.Host}
	if got := get(directURL); got != "direct" {
		t.Errorf("direct account: got %q, want direct", got)
	}
	// without the password the probe port refuses
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: probeURL.Host})}}
	if resp, err := c.Get(web.URL); err == nil {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(b) == "via node" || string(b) == "direct" {
			t.Error("the probe port answered without its password")
		}
	}
}
