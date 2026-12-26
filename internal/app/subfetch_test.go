package app

import (
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"nextbox/internal/config"
	"nextbox/internal/core"
	"nextbox/internal/store"
)

// A subscription is always downloaded with a User-Agent: its own, else the
// one of the settings. Without one some sites answer 403, and others pick
// the format by it.
func TestSubscriptionUserAgent(t *testing.T) {
	var mu sync.Mutex
	var got []string
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.Header.Get("User-Agent"))
		mu.Unlock()
		if r.Header.Get("User-Agent") == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		io.WriteString(w, "trojan://pw@example.com:443#node\n")
	}))
	defer web.Close()

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{ctx: context.Background(), store: st, logs: newLogBuffer(100)}

	// a new subscription (no group yet) and a group without its own
	for _, own := range []string{"", "  "} {
		if _, err := a.fetchSubscription(web.URL, own); err != nil {
			t.Fatalf("own %q: %v", own, err)
		}
	}
	if _, err := a.fetchSubscription(web.URL, "clash.meta"); err != nil {
		t.Fatal(err)
	}
	s := st.Settings()
	s.SubUserAgent = "my-client/1.0"
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := a.fetchSubscription(web.URL, ""); err != nil {
		t.Fatal(err)
	}
	want := []string{store.DefaultSubUserAgent, store.DefaultSubUserAgent, "clash.meta", "my-client/1.0"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("User-Agent sent:\n got %q\nwant %q", got, want)
	}
	if ua := subUserAgent("", store.Settings{}); ua != store.DefaultSubUserAgent {
		t.Errorf("no setting at all: %q", ua)
	}
}

// Without the TUN a direct request needs no proxy; with it, the request goes
// through the running core's direct account.
func TestDirectProxy(t *testing.T) {
	a := &App{}
	if p := a.directProxy(); p != "" {
		t.Errorf("not running: %q", p)
	}
	a.probe = &config.Probe{Port: 1234, User: "nextbox", Password: "pw"}
	a.tunActive = true
	if p := a.directProxy(); p != "" {
		t.Errorf("TUN set but not running: %q", p)
	}
}

// While connected a subscription is downloaded through the node itself (the
// exit check's inbound), not through the port the routing rules apply to;
// when the node does not get it, directly.
func TestSubscriptionThroughNode(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "trojan://pw@example.com:443#node\n")
	}))
	defer web.Close()
	var mu sync.Mutex
	var users []string
	nodeWorks := true
	// the core's inbound: a proxy that asks who it is
	inbound := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := ""
		if h := strings.TrimPrefix(r.Header.Get("Proxy-Authorization"), "Basic "); h != "" {
			if b, err := base64.StdEncoding.DecodeString(h); err == nil {
				user, _, _ = strings.Cut(string(b), ":")
			}
		}
		mu.Lock()
		users = append(users, user)
		works := nodeWorks
		mu.Unlock()
		if user != config.ProbeDirectUser && !works {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		res, err := http.Get(r.URL.String())
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		io.Copy(w, res.Body)
	}))
	defer inbound.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(inbound.URL, "http://"))
	n, _ := strconv.Atoi(port)

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := &App{ctx: context.Background(), store: st, logs: newLogBuffer(100)}
	a.proc = new(core.Process)
	a.probe = &config.Probe{Port: n, User: "nextbox", Password: "pw"}
	seen := func() string {
		mu.Lock()
		defer mu.Unlock()
		s := strings.Join(users, "|")
		users = nil
		return s
	}

	if _, err := a.fetchSubscription(web.URL, ""); err != nil {
		t.Fatal(err)
	}
	if got := seen(); got != "nextbox" {
		t.Errorf("connected: asked as %q, want the node's account once", got)
	}
	// the node does not get it: directly (no TUN, so past the core altogether)
	mu.Lock()
	nodeWorks = false
	mu.Unlock()
	if _, err := a.fetchSubscription(web.URL, ""); err != nil {
		t.Fatalf("after the node failed: %v", err)
	}
	if got := seen(); got != "nextbox" {
		t.Errorf("node down: asked as %q, want the node's account once and then no proxy", got)
	}
	// with the TUN up "directly" is the core's direct account
	a.tunActive = true
	if _, err := a.fetchSubscription(web.URL, ""); err != nil {
		t.Fatalf("TUN, after the node failed: %v", err)
	}
	if got := seen(); got != "nextbox|"+config.ProbeDirectUser {
		t.Errorf("TUN, node down: asked as %q", got)
	}
	a.tunActive = false
	// set to always through the node: no second way
	s := st.Settings()
	s.SubFetch = "proxy"
	st.SaveSettings(s)
	if _, err := a.fetchSubscription(web.URL, ""); err == nil {
		t.Error("always through the node, node down: no error")
	}
	seen()
	// set to direct: the node is not asked
	s.SubFetch = "direct"
	st.SaveSettings(s)
	if _, err := a.fetchSubscription(web.URL, ""); err != nil {
		t.Fatal(err)
	}
	if got := seen(); got != "" {
		t.Errorf("direct: asked the core as %q", got)
	}
}
