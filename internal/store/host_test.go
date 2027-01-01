package store

import (
	"encoding/json"
	"strings"
	"testing"
)

// A WireGuard (WARP) node has its server in its first peer, an OpenVPN node
// with several servers in a list (NB-59). Up to 3.1.1 such a node had no
// server at all: it sorted as an empty one, got no country by server, and
// two of them always counted as being on the same server.
func TestProfileHost(t *testing.T) {
	wg := map[string]any{"type": "wireguard", "peers": []any{
		map[string]any{"address": "198.51.100.7", "port": 51820}, map[string]any{"address": "198.51.100.8", "port": 1}}}
	ovpn := map[string]any{"type": "openvpn-client", "servers": []map[string]any{{"server": "b.example.com", "server_port": 1194}, {"server": "c.example.com", "server_port": 443}}}
	// as the store holds them, read back from JSON
	var stored map[string]any
	b, _ := json.Marshal(ovpn)
	json.Unmarshal(b, &stored)
	for _, c := range []struct {
		name         string
		outbound     map[string]any
		host, server string
		port         int
	}{
		{"server", map[string]any{"type": "vless", "server": "a.example.com", "server_port": 443}, "a.example.com", "a.example.com:443", 443},
		{"server from JSON", map[string]any{"type": "vless", "server": "2001:db8::1", "server_port": float64(8443)}, "2001:db8::1", "[2001:db8::1]:8443", 8443},
		{"server without a port", map[string]any{"type": "mieru", "server": "a.example.com"}, "a.example.com", "a.example.com", 0},
		{"peer", wg, "198.51.100.7", "198.51.100.7:51820", 51820},
		{"servers as made", ovpn, "b.example.com", "b.example.com:1194", 1194},
		{"servers from JSON", stored, "b.example.com", "b.example.com:1194", 1194},
		{"a server beside a list", map[string]any{"server": "a.example.com", "server_port": 1, "servers": stored["servers"]}, "a.example.com", "a.example.com:1", 1},
		{"a chain", nil, "", "", 0},
		{"odd values", map[string]any{"server": 5, "peers": "x", "servers": []any{"y"}}, "", "", 0},
	} {
		p := Profile{Outbound: c.outbound}
		if p.Host() != c.host || p.Server() != c.server || p.Port() != c.port {
			t.Errorf("%s: host %q, server %q, port %d; want %q, %q, %d", c.name, p.Host(), p.Server(), p.Port(), c.host, c.server, c.port)
		}
	}
}

// Sorting by server puts a WireGuard node where its peer's address belongs.
func TestSortByServerWithPeers(t *testing.T) {
	s := open(t, t.TempDir())
	g, _ := s.AddGroup(Group{Name: "sub", URL: "https://example.com/sub"})
	plain := func(name, server string) Profile {
		p := node(name)
		p.Outbound = map[string]any{"type": "vless", "server": server, "server_port": 443}
		return p
	}
	wg := node("wg")
	wg.Type = "wireguard"
	wg.Outbound = map[string]any{"type": "wireguard", "peers": []any{map[string]any{"address": "b.example.com", "port": 51820}}}
	s.ReplaceGroupProfiles(g.ID, []Profile{plain("c", "c.example.com"), wg, plain("a", "a.example.com")}, true)
	if err := s.SortGroup(g.ID, SortByServer, SortAsc); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range s.Profiles(g.ID) {
		got = append(got, p.Name)
	}
	if strings.Join(got, " ") != "a wg c" {
		t.Errorf("by server: %v", got)
	}
}
