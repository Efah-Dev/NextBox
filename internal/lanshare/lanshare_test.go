package lanshare

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestShareOnce(t *testing.T) {
	data := []byte(`{"app":"NextBox","version":2}`)
	s, err := Start(data, Summary{Nodes: 3}, "PC", "windows", true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	host := net.JoinHostPort("127.0.0.1", strconv.Itoa(s.Port))
	ctx := context.Background()
	m, err := Inspect(ctx, host)
	if err != nil || m.Summary.Nodes != 3 || !m.Secret {
		t.Fatalf("inspect: %v %+v", err, m)
	}
	if _, _, err := Fetch(ctx, host, s.Code, ""); err == nil {
		t.Fatal("fetched without the QR secret")
	}
	wrong := "000000"
	if s.Code == wrong {
		wrong = "111111"
	}
	if _, _, err := Fetch(ctx, host, wrong, s.Secret); err == nil || !strings.Contains(err.Error(), "4") {
		t.Fatalf("wrong code: %v", err)
	}
	got, _, err := Fetch(ctx, host, s.Code, s.Secret)
	if err != nil || string(got) != string(data) {
		t.Fatalf("fetch: %v %s", err, got)
	}
	if st, peer := s.Status(); st != Done || peer != "127.0.0.1" {
		t.Fatalf("status %s %s", st, peer)
	}
	time.Sleep(400 * time.Millisecond)
	if _, _, err := Fetch(ctx, host, s.Code, s.Secret); err == nil {
		t.Fatal("a share gave its data twice")
	}
	h, c, k, ok := ParseURI(s.URI())
	if !ok || c != s.Code || k != s.Secret || !strings.HasSuffix(h, ":"+strconv.Itoa(s.Port)) {
		t.Fatalf("uri %s", s.URI())
	}
}

func TestShareGivesUp(t *testing.T) {
	s, err := Start([]byte("x"), Summary{}, "phone", "android", false)
	if err != nil {
		t.Fatal(err)
	}
	host := net.JoinHostPort("127.0.0.1", strconv.Itoa(s.Port))
	wrong := "000000"
	if s.Code == wrong {
		wrong = "111111"
	}
	for i := 0; i < MaxTries; i++ {
		Fetch(context.Background(), host, wrong, "")
	}
	if st, _ := s.Status(); st != Failed {
		t.Fatalf("status after %d wrong codes: %s", MaxTries, st)
	}
}

func TestDiscover(t *testing.T) {
	s, err := Start([]byte("x"), Summary{Nodes: 1}, "phone", "android", false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	found, err := Discover(context.Background(), 1500*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range found {
		if m.Device == "phone" && m.Port == s.Port {
			return
		}
	}
	t.Skipf("no broadcast answer here (firewall?): %+v", found)
}

// A computer pushes to a phone that waits: the code the phone shows opens
// it; a wrong one counts as a try; the backup arrives once.
func TestPushToReceiver(t *testing.T) {
	r, err := Receive("phone", "android", []string{"10.255.255.1", "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Stop()
	hosts := []string{net.JoinHostPort("10.255.255.1", strconv.Itoa(r.Port)), net.JoinHostPort("127.0.0.1", strconv.Itoa(r.Port))}
	ctx := context.Background()
	wrong := "000000"
	if r.Code == wrong {
		wrong = "111111"
	}
	if _, err := Push(ctx, hosts, wrong, []byte("x")); err == nil {
		t.Fatal("pushed with a wrong code")
	}
	m, err := Push(ctx, hosts, r.Code, []byte(`{"app":"NextBox"}`))
	if err != nil || m.Mode != ModeReceive {
		t.Fatalf("push: %v %+v", err, m)
	}
	if st, _ := r.Status(); st != Done || string(r.Received()) != `{"app":"NextBox"}` {
		t.Fatalf("status %s, got %q", st, r.Received())
	}
	if _, _, err := Fetch(ctx, hosts[1], r.Code, ""); err == nil {
		t.Fatal("fetched from a receiver")
	}
	s, _ := StartWith([]byte("y"), Summary{}, "pc", "windows", true, []string{"192.0.2.1", "127.0.0.1"})
	defer s.Stop()
	hs, code, secret, ok := ParseURIHosts(s.URI())
	if !ok || len(hs) != 2 {
		t.Fatalf("uri hosts %v", hs)
	}
	if got, _, err := FetchAny(ctx, hs, code, secret); err != nil || string(got) != "y" {
		t.Fatalf("fetch any: %v %s", err, got)
	}
}
