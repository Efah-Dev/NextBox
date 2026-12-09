package config

import (
	"slices"
	"testing"
	"time"

	"nextbox/internal/autotest"
	"nextbox/internal/store"
)

// A download-speed group (下载最快) is a selector NextBox picks the member of,
// starting from its last pick; the clock gets its members and daily times,
// and is asked to test at once when it has no pick yet.
func TestSpeedPolicyGroup(t *testing.T) {
	bin := singBox(t)
	nodes := sampleProfiles(t)
	s := store.DefaultSettings()
	s.RouteMode = "global"
	speed := store.Policy{ID: 200, Name: "下载最快", Mode: store.PolicySpeed, Schedule: store.ScheduleDaily, Times: []string{"21:00", "8:00"}, Selected: nodes[4].ID}
	fresh := store.Policy{ID: 201, Name: "新的", Mode: store.PolicySpeed, Interval: 5}
	daily := store.Policy{ID: 202, Name: "延迟", Mode: store.PolicyAuto, Schedule: store.ScheduleDaily}
	in := Input{
		Settings: s, Node: &nodes[0], ClashAPI: "127.0.0.1:9090", Secret: "x", SkipMissingRuleSets: true,
		Policies: []PolicyInput{
			{Policy: speed, Members: []store.Profile{nodes[1], nodes[4]}},
			{Policy: fresh, Members: []store.Profile{nodes[1], nodes[4]}},
			{Policy: daily, Members: []store.Profile{nodes[1], nodes[4]}},
		},
		Main: speed.ID,
	}
	cfg, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	check(t, bin, cfg)
	_, ntags, ptags := in.Tags()
	var ob map[string]any
	for _, o := range cfg["outbounds"].([]any) {
		if m := o.(map[string]any); m["tag"] == ptags[speed.ID] {
			ob = m
		}
	}
	if ob["type"] != "selector" || ob["default"] != ntags[nodes[4].ID] {
		t.Fatalf("speed group outbound: %v", ob)
	}

	groups := AutoTestGroups(in, cfg)
	if len(groups) != 3 {
		t.Fatalf("groups: %+v", groups)
	}
	g := groups[0]
	if !g.Speed || !g.Now || !g.HasPick || g.Policy != speed.ID || len(g.Members) != 2 || g.Members[nodes[4].ID] != ntags[nodes[4].ID] {
		t.Errorf("speed group: %+v", g)
	}
	if !slices.Equal(g.Times, []int{8 * 60, 21 * 60}) {
		t.Errorf("times: %v", g.Times)
	}
	// every group is tested right after connecting, a picked speed group by
	// latency only; never picked: a full test; at least every 30 minutes
	if !g.StartLatencyOnly(autotest.Started) || g.StartLatencyOnly(autotest.Scheduled) {
		t.Error("picked speed group at the start")
	}
	if f := groups[1]; !f.Speed || !f.Now || f.HasPick || f.StartLatencyOnly(autotest.Started) || f.Every != 30*time.Minute || f.Times != nil {
		t.Errorf("fresh speed group: %+v", f)
	}
	// a daily group without times tests at 21:00
	if d := groups[2]; d.Speed || !d.Now || !slices.Equal(d.Times, []int{21 * 60}) {
		t.Errorf("daily latency group: %+v", d)
	}
}

func TestPolicyTidy(t *testing.T) {
	p := store.Policy{Mode: "speed", Schedule: "daily", Times: []string{"21:00", "7:05", "bad", "21:00", "24:00"}, SpeedTop: 99}
	p.Tidy()
	if !slices.Equal(p.Times, []string{"07:05", "21:00"}) || p.SpeedTop != store.MaxSpeedTop || p.Mode != store.PolicySpeed {
		t.Errorf("tidied: %+v", p)
	}
	q := store.Policy{Mode: "weird", Schedule: "hourly", Times: []string{"10:00"}}
	q.Tidy()
	if q.Mode != store.PolicyAuto || q.Schedule != "" || q.Times != nil {
		t.Errorf("tidied: %+v", q)
	}
}
