package config

import (
	"testing"

	"nextbox/internal/store"
)

// An OpenVPN node connects when it is used, not when the core starts, also
// as the member of a group; a node that says otherwise keeps its word.
func TestOpenVPNOnDemand(t *testing.T) {
	for _, own := range []any{nil, false} {
		ob := map[string]any{"type": "openvpn-client", "server": "vpn.example.com", "server_port": 1194}
		if own != nil {
			ob["on_demand"] = own
		}
		p := store.Profile{ID: 1, Name: "vpn", Type: "openvpn-client", Outbound: ob}
		s := store.DefaultSettings()
		s.RouteMode = "global"
		cfg, err := Build(Input{Settings: s, Node: &p, ClashAPI: "127.0.0.1:9090", Secret: "x"})
		if err != nil {
			t.Fatal(err)
		}
		eps, _ := cfg["endpoints"].([]any)
		if len(eps) != 1 {
			t.Fatalf("endpoints: %v", cfg["endpoints"])
		}
		want := own == nil
		if got := eps[0].(map[string]any)["on_demand"]; got != want {
			t.Errorf("on_demand %v, want %v (the node says %v)", got, want, own)
		}
	}
}
