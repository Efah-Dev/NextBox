package store

import (
	"errors"
	"strconv"
	"strings"

	"nextbox/internal/i18n"
)

// PolicyForGroup returns the policy group that is the whole of a group (its
// Match is PolicyAll): what a rule points at to use "this subscription". It
// is made when there is none, named after the group and picking the member
// with the lowest latency; the user can change both afterwards.
func (s *Store) PolicyForGroup(groupID int64) (Policy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(groupID)
	if g == nil {
		return Policy{}, errors.New(i18n.T("分组不存在"))
	}
	for _, p := range s.data.Policies {
		if p.Match == PolicyAll && p.GroupID == groupID {
			return *p, nil
		}
	}
	name := strings.TrimSpace(g.Name)
	if g.Default || name == "" {
		name = i18n.T("默认分组")
	}
	taken := func(name string) bool {
		for _, p := range s.data.Policies {
			if strings.TrimSpace(p.Name) == name {
				return true
			}
		}
		return false
	}
	// a policy group of that name is something else: this one says what it is
	if taken(name) {
		name += i18n.T(" · 全部")
		for base, n := name, 2; taken(name); n++ {
			name = base + " " + strconv.Itoa(n)
		}
	}
	p := &Policy{ID: s.nextIDLocked(), Name: name, Match: PolicyAll, GroupID: groupID, Mode: PolicyAuto}
	s.data.Policies = append(s.data.Policies, p)
	return *p, s.saveDataLocked()
}

// PolicyDups are policy groups that are one group several times over: the
// copies that importing a backup again used to make. One of them stays.
type PolicyDups struct {
	Name  string `json:"name"`
	Count int    `json:"count"` // how many there are, the one that stays included
	// Keep is the one that stays: the one a rule, the last step or the
	// connection uses (Used), else the first. Drop are the others.
	Keep int64   `json:"keep"`
	Drop []int64 `json:"drop"`
	Used bool    `json:"used"`
}

// DuplicatePolicies lists the policy groups that have the same name. Policy
// groups made from different subscriptions (the proxy groups of two Clash
// subscriptions are often called the same) are not copies of one another.
func (s *Store) DuplicatePolicies() []PolicyDups {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.duplicatePoliciesLocked()
}

func (s *Store) duplicatePoliciesLocked() []PolicyDups {
	used := map[int64]bool{s.data.SelectedPolicy: true}
	for _, r := range s.settings.Rules {
		used[TargetPolicy(r.Target)] = true
	}
	for _, sc := range s.settings.Scenes {
		used[TargetPolicy(sc.Target)] = true
	}
	used[TargetPolicy(s.settings.FinalTarget)] = true
	delete(used, 0)

	sets := map[string][]*Policy{}
	var keys []string
	for _, p := range s.data.Policies {
		k := strings.TrimSpace(p.Name)
		if p.From != 0 {
			// made by a subscription: one of that name for each subscription
			k += "\x00" + strconv.FormatInt(p.GroupID, 10)
		}
		if _, ok := sets[k]; !ok {
			keys = append(keys, k)
		}
		sets[k] = append(sets[k], p)
	}
	out := []PolicyDups{}
	for _, k := range keys {
		list := sets[k]
		if len(list) < 2 {
			continue
		}
		keep := list[0]
		for _, p := range list {
			if used[p.ID] {
				keep = p
				break
			}
		}
		d := PolicyDups{Name: strings.TrimSpace(keep.Name), Count: len(list), Keep: keep.ID, Used: used[keep.ID], Drop: []int64{}}
		for _, p := range list {
			if p.ID != keep.ID {
				d.Drop = append(d.Drop, p.ID)
			}
		}
		out = append(out, d)
	}
	return out
}

// MergeDuplicatePolicies removes the copies DuplicatePolicies lists. Rules,
// the last step and the connection that used a copy use the one that stays.
// It returns how many policy groups went, and whether the routing was
// pointed elsewhere (more than one of the copies was in use).
func (s *Store) MergeDuplicatePolicies() (removed int, rerouted bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	to := map[int64]int64{} // removed → kept
	for _, d := range s.duplicatePoliciesLocked() {
		for _, id := range d.Drop {
			to[id] = d.Keep
		}
	}
	if len(to) == 0 {
		return 0, false, nil
	}
	before := s.settings.Clone()
	repointed := s.settings.MapTargets(func(t string) string {
		if k, ok := to[TargetPolicy(t)]; ok {
			return PolicyTarget(k)
		}
		return t
	})
	rerouted = repointed
	if repointed {
		if err := s.saveSettingsLocked(); err != nil {
			s.settings = before // nothing was merged then
			return 0, false, err
		}
	}
	if k, ok := to[s.data.SelectedPolicy]; ok {
		s.data.SelectedPolicy, rerouted = k, true
	}
	kept := s.data.Policies[:0]
	for _, p := range s.data.Policies {
		if _, gone := to[p.ID]; !gone {
			kept = append(kept, p)
		}
	}
	s.data.Policies = kept
	if err := s.saveDataLocked(); err != nil {
		if repointed {
			// the copies are still there: the rules go to them again
			s.settings = before
			s.saveSettingsLocked()
		}
		return 0, false, err
	}
	return len(to), rerouted, nil
}
