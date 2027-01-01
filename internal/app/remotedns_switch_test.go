package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"nextbox/internal/config"
	"nextbox/internal/core"
	"nextbox/internal/store"
)

// The remote DNS is written into the config for what the connection uses
// (NB-08). Going over to a node or policy group whose subscription has
// another one is not a switch inside the running core: switchNode and
// switchPolicy say no, so that their callers restart it, and the log says
// why. The core is not asked to switch.
func TestSwitchRestartsForAnotherRemoteDNS(t *testing.T) {
	a, _ := testApp(t)
	var calls atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer api.Close()
	g1, _ := a.store.AddGroup(store.Group{Name: "one"})
	g2, _ := a.store.AddGroup(store.Group{Name: "two"})
	n1, _ := a.store.AddProfiles(g1.ID, []store.Profile{vless("a", "a.example.com")})
	n2, _ := a.store.AddProfiles(g2.ID, []store.Profile{vless("b", "b.example.com"), vless("c", "c.example.com")})
	if err := a.store.SetGroupDNS(g2.ID, &store.GroupDNS{Remote: "192.0.2.22"}); err != nil {
		t.Fatal(err)
	}
	other, _ := a.store.SavePolicy(store.Policy{Name: "two", Match: store.PolicyManual, Members: []int64{n2[0].ID, n2[1].ID}, Mode: store.PolicySelect})
	mixed, _ := a.store.SavePolicy(store.Policy{Name: "mixed", Match: store.PolicyManual, Members: []int64{n1[0].ID, n2[0].ID}, Mode: store.PolicySelect})
	// the running config: node a of subscription one in use (the DNS of the
	// settings), both policy groups and node b loaded
	in := config.Input{Node: &n1[0], GroupDNS: a.store.GroupDNS(), Policies: []config.PolicyInput{
		{Policy: other, Members: a.policyMembers(other)}, {Policy: mixed, Members: a.policyMembers(mixed)},
	}}
	a.proc = &core.Process{API: core.NewAPI(strings.TrimPrefix(api.URL, "http://"), "x")}
	a.runningID = n1[0].ID
	a.loaded = map[int64]loadedNode{n2[0].ID: {tag: "b", outbound: a.outboundKey(n2[0])}}
	a.policyTags = map[int64]string{other.ID: "two", mixed.ID: "mixed"}
	a.remoteDNS = remoteDNSOwner{group: in.RemoteDNSGroup(0, g1.ID), of: in.RemoteDNSGroup}
	if a.remoteDNS.group != 0 {
		t.Fatalf("the running config's remote DNS belongs to group %d", a.remoteDNS.group)
	}
	said := func() int {
		return strings.Count(strings.Join(a.logs.Snapshot().Lines, "\n"), "远程 DNS")
	}
	if a.switchNode(n2[0].ID) || calls.Load() != 0 || said() != 1 {
		t.Errorf("a node of the subscription with its own DNS: switched without a restart (core asked %d times, said %d times)", calls.Load(), said())
	}
	if a.switchPolicy(other.ID) || calls.Load() != 0 || said() != 2 {
		t.Errorf("a group of that subscription: switched without a restart (core asked %d times, said %d times)", calls.Load(), said())
	}
	// what keeps the DNS of the settings is a switch as before
	if a.remoteDNSChanges(mixed.ID, 0) || a.remoteDNSChanges(0, g1.ID) || said() != 2 {
		t.Error("a group of several subscriptions, or a node of the same one, asks for a restart")
	}
	// and the other way: from the subscription's own DNS back to the settings'
	a.remoteDNS.group = g2.ID
	if !a.remoteDNSChanges(mixed.ID, 0) || !a.remoteDNSChanges(0, g1.ID) || a.remoteDNSChanges(other.ID, 0) || a.remoteDNSChanges(0, g2.ID) {
		t.Error("leaving the subscription's own DNS")
	}
	// direct mode has no remote DNS: nothing to restart for
	a.remoteDNS = remoteDNSOwner{}
	if a.remoteDNSChanges(other.ID, 0) {
		t.Error("direct mode")
	}
	a.proc = nil
}
