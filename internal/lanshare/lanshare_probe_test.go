package lanshare

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestProbeTargets(t *testing.T) {
	_, n24, _ := net.ParseCIDR("192.168.1.23/24")
	n24.IP = net.ParseIP("192.168.1.23")
	got := probeTargets([]*net.IPNet{n24})
	if len(got) != 253 || got[0] != "192.168.1.1" || got[len(got)-1] != "192.168.1.254" {
		t.Fatalf("/24: %d addresses, %v … %v", len(got), got[0], got[len(got)-1])
	}
	for _, a := range got {
		if a == "192.168.1.23" {
			t.Fatal("this device's own address is asked")
		}
	}
	// a wider network is asked around this device's address only
	n16 := &net.IPNet{IP: net.ParseIP("10.20.30.40"), Mask: net.CIDRMask(16, 32)}
	if got := probeTargets([]*net.IPNet{n16}); len(got) != 253 || got[0] != "10.20.30.1" {
		t.Fatalf("/16: %d addresses from %v", len(got), got[0])
	}
	// a smaller one within its bounds
	n28 := &net.IPNet{IP: net.ParseIP("192.168.5.34"), Mask: net.CIDRMask(28, 32)}
	if got := probeTargets([]*net.IPNet{n28}); len(got) != 13 || got[0] != "192.168.5.33" || got[len(got)-1] != "192.168.5.46" {
		t.Fatalf("/28: %v", got)
	}
}

// A share is found by asking its address on the known port, without any
// broadcast.
func TestProbeFindsShare(t *testing.T) {
	s, err := Receive("phone", "android", []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	if s.Port != SharePort {
		t.Skipf("port %d is taken on this machine", SharePort)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// the share answers on both addresses and is still one device
	found := probe(ctx, []string{"127.0.0.2", "127.0.0.1"})
	if len(found) != 1 || found[0].Device != "phone" || found[0].Port != SharePort {
		t.Fatalf("found %+v", found)
	}
}
