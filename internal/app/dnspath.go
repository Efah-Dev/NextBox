package app

import (
	"nextbox/internal/config"
	"nextbox/internal/store"
)

// DNSPath is the DNS query path for the settings s (设置 → DNS shows it for
// the settings being edited, before they are saved): the steps of the DNS
// rules the core would get, in order, each with the server that answers
// (config.DNSStep). The config is made as for a connection, with the node in
// use (its subscription may have its own DNS); without one, or when it cannot
// be used, a stand-in node.
func (a *App) DNSPath(s store.Settings) ([]config.DNSStep, error) {
	s.Normalize()
	stand := store.Profile{ID: -1, Name: "-", Outbound: map[string]any{"type": "socks", "server": "127.0.0.1", "server_port": 1080}}
	policy, members, err := a.policyForConnect()
	if err != nil {
		policy, members = store.Policy{}, nil
	}
	build := func(node store.Profile) ([]config.DNSStep, error) {
		var steps []config.DNSStep
		in := config.Input{
			Settings: s, Node: &node, Member: a.store.Profile, RuleSetDir: a.ruleSetDir(),
			SkipMissingRuleSets: true, GroupDNS: a.store.GroupDNS(), DNSTrace: &steps,
		}
		// a policy group in use decides whose remote DNS it is, as for a
		// connection (config.Input.RemoteDNSGroup)
		if policy.ID != 0 && node.ID > 0 {
			in.Main, in.Policies = policy.ID, []config.PolicyInput{{Policy: policy, Members: members}}
		}
		if _, err := config.Build(in); err != nil {
			return nil, err
		}
		return steps, nil
	}
	// the node a connection would start with (startLocked): the selected
	// one, or, with only a policy group chosen, that group's first member
	var node *store.Profile
	if id := a.store.SelectedID(); id != 0 {
		if p, ok := a.store.Profile(id); ok {
			node = &p
		}
	}
	if policy.ID != 0 && node == nil {
		node = &members[0]
	}
	if node != nil {
		if steps, err := build(*node); err == nil {
			return steps, nil
		}
	}
	return build(stand)
}
