package config

import (
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"nextbox/internal/store"
)

// fakeDNS is a UDP DNS server that knows some names (an A record each) and
// answers NXDOMAIN for every other; it counts the questions.
type fakeDNS struct {
	conn  net.PacketConn
	known map[string]net.IP
	mu    sync.Mutex
	asked map[string]int
}

// newFakeDNS knows the name known, at 127.0.0.1.
func newFakeDNS(t *testing.T, known string) *fakeDNS {
	return newFakeDNSWith(t, map[string]string{known: "127.0.0.1"})
}

func newFakeDNSWith(t *testing.T, names map[string]string) *fakeDNS {
	t.Helper()
	c, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]net.IP{}
	for n, ip := range names {
		known[strings.ToLower(n)] = net.ParseIP(ip).To4()
	}
	d := &fakeDNS{conn: c, known: known, asked: map[string]int{}}
	go d.serve()
	t.Cleanup(func() { c.Close() })
	return d
}

func (d *fakeDNS) addr() string { return d.conn.LocalAddr().String() }

func (d *fakeDNS) count(name string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.asked[strings.ToLower(name)]
}

func (d *fakeDNS) serve() {
	buf := make([]byte, 1500)
	for {
		n, from, err := d.conn.ReadFrom(buf)
		if err != nil {
			return
		}
		if resp := d.answer(buf[:n]); resp != nil {
			d.conn.WriteTo(resp, from)
		}
	}
}

// answer builds the reply to one query (one question, as resolvers send).
func (d *fakeDNS) answer(q []byte) []byte {
	if len(q) < 12 {
		return nil
	}
	var labels []string
	i := 12
	for i < len(q) && q[i] != 0 {
		l := int(q[i])
		if i+1+l > len(q) {
			return nil
		}
		labels = append(labels, string(q[i+1:i+1+l]))
		i += 1 + l
	}
	if i+5 > len(q) {
		return nil
	}
	qtype := binary.BigEndian.Uint16(q[i+1:])
	question := q[12 : i+5]
	name := strings.ToLower(strings.Join(labels, "."))
	d.mu.Lock()
	d.asked[name]++
	d.mu.Unlock()

	resp := make([]byte, 12, 64)
	copy(resp, q[:2])                       // id
	resp[2] = 0x84 | q[2]&0x01              // response, authoritative, recursion desired copied
	resp[3] = 0x80                          // recursion available
	binary.BigEndian.PutUint16(resp[4:], 1) // one question
	resp = append(resp, question...)
	ip, ok := d.known[name]
	switch {
	case !ok:
		resp[3] |= 3 // NXDOMAIN
	case qtype == 1: // A
		binary.BigEndian.PutUint16(resp[6:], 1)
		resp = append(resp, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4)
		resp = append(resp, ip...)
	}
	// AAAA and others of the known name: no records (NOERROR)
	return resp
}

// tunnelNode is an HTTP proxy "node" that answers every request sent through
// its tunnel with "via node".
func tunnelNode(t *testing.T) int {
	t.Helper()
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
	t.Cleanup(node.Close)
	u, _ := url.Parse(node.URL)
	port, _ := strconv.Atoi(u.Port())
	return port
}

// The node's server name is looked up where NextBox says (nodeDNS), with the
// real core: the subscription's resolver, a DNS override, and an unknown name
// that fails instead of reaching anything. The direct DNS points nowhere, so
// a working connection proves the right server answered. Each case runs with
// FakeIP on and off.
func TestNodeDNSEndToEnd(t *testing.T) {
	bin := singBox(t)
	const host = "node.nextbox.test"
	cases := []struct {
		name     string
		server   string
		groupDNS bool
		override bool
		want     string // "" : the request must fail
	}{
		{"subscription resolver", host, true, false, "via node"},
		{"dns override", host, false, true, "via node"},
		{"override before subscription", host, true, true, "via node"},
		{"nxdomain", "missing.nextbox.test", true, false, ""},
	}
	for _, fake := range []bool{false, true} {
		for _, tc := range cases {
			t.Run(tc.name+map[bool]string{false: "", true: " fakeip"}[fake], func(t *testing.T) {
				dns := newFakeDNS(t, host)
				nodePort := tunnelNode(t)
				s := store.DefaultSettings()
				s.RouteMode = "global"
				s.MixedPort = freePort(t)
				s.TunFakeIP = fake
				s.DirectDNS = "udp://127.0.0.1:9" // nothing answers there
				if tc.override {
					s.DNSOverrides = []store.DNSOverride{{Domains: []string{"nextbox.test"}, Server: "udp://" + dns.addr()}}
				}
				groups := map[int64]store.GroupDNS{}
				if tc.groupDNS {
					groups[7] = store.GroupDNS{Resolver: "udp://" + dns.addr()}
				}
				p := &store.Profile{ID: 1, GroupID: 7, Name: "node", Type: "http", Outbound: map[string]any{"type": "http", "server": tc.server, "server_port": nodePort}}
				cfg, err := Build(Input{Settings: s, Node: p, GroupDNS: groups, RuleSetDir: t.TempDir(), SkipMissingRuleSets: true})
				if err != nil {
					t.Fatal(err)
				}
				delete(cfg, "experimental")
				stop := runCore(t, bin, cfg, s.MixedPort)
				defer stop()

				c := &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(s.MixedPort)})}}
				// a site outside the override: an override also resolves the
				// sites it lists (here it would answer NXDOMAIN for them)
				resp, err := c.Get("http://example.invalid/")
				got := ""
				if err == nil {
					b, _ := io.ReadAll(resp.Body)
					resp.Body.Close()
					got = string(b)
				}
				// a node that cannot be reached is a 502 from the mixed inbound
				if (tc.want == "" && got == "via node") || (tc.want != "" && got != tc.want) {
					t.Errorf("got %q (err %v), want %q", got, err, tc.want)
				}
				if n := dns.count(tc.server); n == 0 {
					t.Errorf("the node's DNS server was not asked for %s", tc.server)
				}
			})
		}
	}
}
