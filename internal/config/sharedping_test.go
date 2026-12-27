package config

import (
	"encoding/json"
	"strings"
	"testing"

	"nextbox/internal/store"
)

// The ping of the one HTTP/2 connection an HTTPS proxy node carries everything
// on is the core's own default (NextBox-core, protocol/http): the config says
// nothing about it unless the node does, and the core accepts every shape.
func TestSharedPing(t *testing.T) {
	tls := map[string]any{"enabled": true, "server_name": "example.com"}
	node := func(extra map[string]any) map[string]any {
		ob := map[string]any{"type": "http", "server": "example.com", "server_port": 443, "tls": tls}
		for k, v := range extra {
			ob[k] = v
		}
		return ob
	}
	grpc := map[string]any{"type": "vless", "server": "example.com", "server_port": 443, "uuid": "6ba7b810-9dad-41d1-80b4-00c04fd430c8", "tls": tls,
		"transport": map[string]any{"type": "grpc", "service_name": "x"}}
	ws := map[string]any{"type": "vless", "server": "example.com", "server_port": 443, "uuid": "6ba7b810-9dad-41d1-80b4-00c04fd430c8", "tls": tls,
		"transport": map[string]any{"type": "ws", "path": "/x"}}
	cases := []struct {
		name     string
		outbound map[string]any
		idle     any // keep_alive_period in the config (nil: none)
		wait     any
	}{
		{"https", node(nil), nil, nil},
		{"https, version 2", node(map[string]any{"version": float64(2)}), nil, nil},
		{"https, ping off", node(map[string]any{"keep_alive_period": "-1s"}), "-1s", nil},
		{"https, its own values", node(map[string]any{"keep_alive_period": "1m", "idle_timeout": "20s"}), "1m", "20s"},
		{"https, version 1", node(map[string]any{"version": float64(1)}), nil, nil},
		{"http without TLS", map[string]any{"type": "http", "server": "example.com", "server_port": 8080}, nil, nil},
		{"gRPC", grpc, nil, nil},
		{"WebSocket", ws, nil, nil},
		{"socks", map[string]any{"type": "socks", "server": "example.com", "server_port": 1080}, nil, nil},
	}
	var bin string
	t.Run("core", func(t *testing.T) { bin = singBox(t) }) // (skips only the check when the core is not built)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before, _ := json.Marshal(c.outbound)
			p := store.Profile{ID: 1, Name: c.name, Type: c.outbound["type"].(string), Outbound: c.outbound}
			s := store.DefaultSettings()
			s.RouteMode = "global"
			cfg, err := Build(Input{Settings: s, Node: &p, ClashAPI: "127.0.0.1:9090", Secret: "x"})
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			for _, o := range cfg["outbounds"].([]any) {
				if m := o.(map[string]any); m["type"] == c.outbound["type"] {
					got = m
				}
			}
			if got == nil {
				t.Fatal("the node is not in the config")
			}
			if got["keep_alive_period"] != c.idle || got["idle_timeout"] != c.wait {
				t.Errorf("keep_alive_period %v, idle_timeout %v; want %v, %v", got["keep_alive_period"], got["idle_timeout"], c.idle, c.wait)
			}
			if tr, ok := got["transport"].(map[string]any); ok {
				b, _ := json.Marshal(tr)
				if strings.Contains(string(b), "timeout") {
					t.Errorf("the transport got a ping: %s", b)
				}
			}
			// the saved node is not written to
			if after, _ := json.Marshal(c.outbound); string(after) != string(before) {
				t.Errorf("the node itself was changed:\n%s\n%s", before, after)
			}
			if bin != "" {
				check(t, bin, cfg)
			}
		})
	}
}
