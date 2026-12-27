package app

import (
	"strings"
	"testing"
)

// What an update says came and went is counted by the nodes themselves: one
// that kept its place under another name and server is neither new nor
// removed, and a favourite the update left behind is still there.
func TestUpdateCountsNodes(t *testing.T) {
	a, _ := testApp(t)
	web := newSubscription(t, "Air", "trojan://pw@a1.example.com:443#香港 01\ntrojan://pw@a2.example.com:443#香港 02\ntrojan://pw@b1.example.com:443#日本 01\ntrojan://pw@c1.example.com:443#美国 01\n")
	if _, err := a.AddSubscriptionAuto(web.server.URL+"/s", ""); err != nil {
		t.Fatal(err)
	}
	g := a.store.Groups()[0]
	byName := map[string]int64{}
	for _, p := range a.store.Profiles(g.ID) {
		byName[p.Name] = p.ID
	}
	a.store.SetFavorite([]int64{byName["香港 02"], byName["美国 01"]}, true)

	// 香港 02 and 日本 01 get another name and server; 美国 01 gives way to 英国 01
	web.set("Air", "trojan://pw@a1.example.com:443#香港 01\ntrojan://pw@x2.example.com:443#香港 02 IEPL\ntrojan://pw@y1.example.com:443#日本 01 东京\ntrojan://pw@z1.example.com:443#英国 01\n")
	msg, err := a.UpdateSubscription(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "5 个节点") || !strings.Contains(msg, "新增 1 · 移除 0") {
		t.Errorf("one node came (英国 01) and the favourite 美国 01 stayed: %q", msg)
	}

	// the favourite loses its star and the next update takes it away; nothing comes
	a.store.SetFavorite([]int64{byName["美国 01"]}, false)
	msg, err = a.UpdateSubscription(g.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(msg, "4 个节点") || !strings.Contains(msg, "新增 0 · 移除 1") {
		t.Errorf("one node went: %q", msg)
	}

	// nothing changed: nothing is said about coming and going
	if msg, _ = a.UpdateSubscription(g.ID); strings.Contains(msg, "新增") {
		t.Errorf("an update that changed nothing: %q", msg)
	}
}
