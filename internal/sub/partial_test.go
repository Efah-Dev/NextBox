package sub

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// NB-30: a subscription over the size limit is an error, also when it is
// small on the wire and over the limit once unpacked. Before, it was cut at
// the limit and read as a shorter list, and the update removed the nodes
// past the cut.
func TestTooLargeIsAnError(t *testing.T) {
	old := maxBody
	maxBody = 4096
	defer func() { maxBody = old }()
	first := "trojan://pass@one.example.com:443#first\n"
	last := "trojan://pass@two.example.com:443#last\n"
	body := func(size int) []byte {
		pad := size - len(first) - len(last)
		return []byte(first + strings.Repeat(" ", pad-1) + "\n" + last)
	}
	serve := func(b []byte) (*Result, error) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write(b)
		}))
		defer srv.Close()
		return Fetch(context.Background(), srv.URL+"/s", "x", "")
	}
	for _, size := range []int{4095, 4096} {
		res, err := serve(body(size))
		if err != nil || len(res.Nodes) != 2 {
			t.Errorf("%d bytes: %v, %v", size, res, err)
		}
	}
	if res, err := serve(body(4097)); err == nil {
		t.Errorf("one byte over the limit: read %d nodes, want an error", len(res.Nodes))
	}
	zip := func(b []byte) []byte {
		var out bytes.Buffer
		w := gzip.NewWriter(&out)
		w.Write(b)
		w.Close()
		return out.Bytes()
	}
	if res, err := serve(zip(body(4096))); err != nil || len(res.Nodes) != 2 {
		t.Errorf("packed, at the limit unpacked: %v, %v", res, err)
	}
	if res, err := serve(zip(body(9000))); err == nil {
		t.Errorf("packed, over the limit unpacked: read %d nodes, want an error", len(res.Nodes))
	}
}

// NB-14: a Clash configuration one of whose proxy-providers does not
// download is read in part, and says so: the caller must not take its nodes
// for the whole list.
func TestProviderDownIsPartial(t *testing.T) {
	var base string
	var down atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/clash":
			w.Write([]byte("mixed-port: 7890\nproxy-providers:\n" +
				"  one: {type: http, url: '" + base + "/p1'}\n" +
				"  two: {type: http, url: '" + base + "/p2'}\n" +
				"proxy-groups:\n  - {name: Proxy, type: select, use: [one, two]}\n"))
		case "/p1":
			w.Write([]byte("proxies:\n  - {name: HK 1, type: trojan, server: h.example, port: 443, password: p}\n"))
		case "/p2":
			if down.Load() {
				http.Error(w, "busy", http.StatusServiceUnavailable)
				return
			}
			w.Write([]byte("proxies:\n  - {name: US 1, type: trojan, server: u.example, port: 443, password: p}\n"))
		case "/plain":
			w.Write([]byte("trojan://pass@one.example.com:443#plain\n"))
		}
	}))
	defer srv.Close()
	base = srv.URL
	fetch := func(u string) (*Result, error) { return Fetch(context.Background(), u, "clash.meta", "") }

	res, err := fetch(base + "/clash")
	if err != nil || len(res.Nodes) != 2 || res.Partial != nil {
		t.Fatalf("both providers up: %+v, %v", res, err)
	}
	down.Store(true)
	res, err = fetch(base + "/clash")
	if err != nil || len(res.Nodes) != 1 {
		t.Fatalf("one provider down: %+v, %v", res, err)
	}
	if p := res.Partial; p == nil || p.Sources != 2 || p.Failed != 1 {
		t.Errorf("one provider down: partial %+v, want 1 of 2", p)
	}
	// of several links: which one, and the sum
	all, how, err := FetchLinks([]string{base + "/plain", base + "/clash"}, fetch)
	if err != nil || len(all.Nodes) != 2 {
		t.Fatalf("two links: %+v, %v", all, err)
	}
	if how[0].Partial != nil || how[1].Partial == nil || how[1].Partial.Failed != 1 {
		t.Errorf("two links: %+v and %+v", how[0].Partial, how[1].Partial)
	}
	if p := all.Partial; p == nil || p.Sources != 2 || p.Failed != 1 {
		t.Errorf("two links: the sum is %+v", p)
	}
	down.Store(false)
	if all, how, _ = FetchLinks([]string{base + "/plain", base + "/clash"}, fetch); all.Partial != nil || how[1].Partial != nil {
		t.Errorf("all up again: still partial")
	}
}

// A proxy-provider that answers 200 with something that is no list of nodes
// (an error page, an empty body, a message) counts like one that did not
// answer: the read is partial. (Found in review: it counted as read, and
// the update removed the nodes that provider had.) A list that is one and
// has nothing for NextBox was read: empty, only kinds it skips, or all of
// it left out by the provider's filter. Counted as failed too, a provider
// that is empty for good would keep its subscription partial for ever.
func TestProviderWithoutNodesIsPartial(t *testing.T) {
	for _, c := range []struct {
		name, body string
		read       bool
	}{
		{"an HTML page", "<html><body>503 busy, try later</body></html>", false},
		{"an HTML page with a link", "<!DOCTYPE html>\n<html><body>\n<a href=\"https://example.com/renew\">renew</a>\n</body></html>", false},
		{"an empty body", "", false},
		{"a blank body", " \n\n", false},
		{"a message", "token is invalid", false},
		{"an error as JSON", `{"error":"expired","code":403}`, false},
		{"a Clash configuration without a list", "mixed-port: 7890\nmode: rule\n", false},
		{"an empty list", "proxies: []\n", true},
		{"a list of kinds NextBox skips", "proxies:\n  - {name: X 1, type: no-such-protocol, server: x.example, port: 443}\n", true},
		{"links NextBox skips", "nosuchscheme://abc@x.example:443#X 1\nnosuchscheme://abc@y.example:443#X 2\n", true},
		{"links NextBox skips, base64", "bm9zdWNoc2NoZW1lOi8vYWJjQHguZXhhbXBsZTo0NDMjWCAxCg==", true},
		{"a sing-box configuration without nodes", `{"outbounds":[{"type":"direct","tag":"direct"}]}`, true},
	} {
		if got := isNodeList(c.body); got != c.read {
			t.Errorf("%s: isNodeList = %v, want %v", c.name, got, c.read)
		}
		var base string
		var bad atomic.Bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/clash":
				w.Write([]byte("mixed-port: 7890\nproxy-providers:\n" +
					"  one: {type: http, url: '" + base + "/p1'}\n" +
					"  two: {type: http, url: '" + base + "/p2', filter: 'US'}\n" +
					"proxy-groups:\n  - {name: Proxy, type: select, use: [one, two]}\n"))
			case "/p1":
				w.Write([]byte("proxies:\n  - {name: HK 1, type: trojan, server: h.example, port: 443, password: p}\n"))
			case "/p2":
				if bad.Load() {
					w.Write([]byte(c.body))
					return
				}
				w.Write([]byte("proxies:\n  - {name: JP 1, type: trojan, server: j.example, port: 443, password: p}\n"))
			}
		}))
		base = srv.URL
		// read, with every node of it filtered out: not partial
		res, err := Fetch(context.Background(), base+"/clash", "clash.meta", "")
		if err != nil || len(res.Nodes) != 1 || res.Partial != nil {
			t.Errorf("%s: a provider whose nodes the filter leaves out: %+v, %v", c.name, res, err)
		}
		bad.Store(true)
		res, err = Fetch(context.Background(), base+"/clash", "clash.meta", "")
		srv.Close()
		if err != nil || len(res.Nodes) != 1 {
			t.Errorf("%s: %+v, %v", c.name, res, err)
			continue
		}
		switch p := res.Partial; {
		case c.read && p != nil:
			t.Errorf("%s: partial %+v, want read in full", c.name, p)
		case !c.read && (p == nil || p.Sources != 2 || p.Failed != 1):
			t.Errorf("%s: partial %+v, want 1 of 2", c.name, p)
		}
	}
}
