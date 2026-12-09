package config

import (
	"testing"

	"nextbox/internal/store"
)

// Before its first test a group uses what the last results say: the lowest
// latency first, the fastest download, the first that answered in order.
func TestStartMembers(t *testing.T) {
	ms := []store.Profile{{ID: 1, Latency: -1}, {ID: 2, Latency: 300, Speed: 5 << 20}, {ID: 3}, {ID: 4, Latency: 80, Speed: 1 << 20}}
	ids := func(ps []store.Profile) (out []int64) {
		for _, p := range ps {
			out = append(out, p.ID)
		}
		return
	}
	o, _ := startMembers(store.Policy{Mode: store.PolicyAuto}, ms)
	if got := ids(o); len(got) != 4 || got[0] != 4 || got[1] != 2 || got[2] != 3 || got[3] != 1 {
		t.Errorf("latency order %v", got)
	}
	if ids(ms)[0] != 1 {
		t.Error("the members were reordered in place")
	}
	if _, s := startMembers(store.Policy{Mode: store.PolicySpeed}, ms); s != 2 {
		t.Errorf("speed start %d", s)
	}
	if _, s := startMembers(store.Policy{Mode: store.PolicySpeed, Selected: 4}, ms); s != 4 {
		t.Errorf("speed keeps its pick: %d", s)
	}
	if o, s := startMembers(store.Policy{Mode: store.PolicyFallback}, ms); s != 2 || ids(o)[0] != 1 {
		t.Errorf("fallback start %d, order %v", s, ids(o))
	}
}
