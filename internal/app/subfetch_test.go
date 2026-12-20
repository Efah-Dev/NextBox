package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"nextbox/internal/config"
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
