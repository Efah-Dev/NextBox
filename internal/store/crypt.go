package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nextbox/internal/i18n"
	"nextbox/internal/vault"
)

// profiles.json can be kept encrypted (设置 → 数据与备份): bound to the
// Windows account, which needs no password, or with a start-up password.
// settings.json holds nothing secret and stays readable.
const (
	EncryptNone     = ""
	EncryptWindows  = "windows"
	EncryptPassword = "password"
)

func (s *Store) profilesPath() string { return filepath.Join(s.Dir, "profiles.json") }

// loadProfiles reads profiles.json. A password-protected file leaves the
// store locked until Unlock.
func (s *Store) loadProfiles() error {
	b, err := os.ReadFile(s.profilesPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	env, encrypted := vault.Parse(b)
	switch {
	case !encrypted:
		return json.Unmarshal(b, &s.data)
	case env.KDF == vault.KDFWindows:
		plain, err := vault.OpenWindows(env)
		if err != nil {
			return err
		}
		s.encryption = EncryptWindows
		return json.Unmarshal(plain, &s.data)
	default:
		s.encryption = EncryptPassword
		s.locked = true
		s.sealed = env
		return nil
	}
}

// encodeDataLocked returns profiles.json as it is written to disk (sealed),
// and the plain list it was made of.
func (s *Store) encodeDataLocked() (plain, sealed []byte, err error) {
	plain, err = json.MarshalIndent(&s.data, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	switch s.encryption {
	case EncryptWindows:
		sealed, err = vault.SealWindows(plain)
	case EncryptPassword:
		if s.key == nil {
			return nil, nil, errors.New(i18n.T("配置已锁定"))
		}
		sealed, err = s.key.Seal(plain)
	default:
		sealed = plain
	}
	return plain, sealed, err
}

// writeFileAtomic replaces path with b: the new content is written beside it
// and flushed to disk before it takes the file's place, so a crash or a power
// cut leaves either the old file or the new one, never an empty or a half
// written one (without the flush, the rename can reach the disk before the
// data does).
func writeFileAtomic(path string, b []byte) error {
	return writeFileAtomicMode(path, b, 0o600)
}

func writeFileAtomicMode(path string, b []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// Encryption reports how profiles.json is stored (Encrypt*).
func (s *Store) Encryption() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.encryption
}

// Locked reports whether the node list waits for its password.
func (s *Store) Locked() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.locked
}

// Unlock opens a password-protected node list.
func (s *Store) Unlock(password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.locked {
		return nil
	}
	plain, key, err := vault.Decrypt(s.sealed, password)
	if errors.Is(err, vault.ErrPassword) {
		return errors.New(i18n.T("密码错误"))
	}
	if err != nil {
		return err
	}
	var d data
	if err := json.Unmarshal(plain, &d); err != nil {
		return err
	}
	d.upgrade()
	s.data, s.key, s.locked, s.sealed = d, key, false, vault.Envelope{}
	s.ensureGroupLocked()
	s.rememberLocked()
	return nil
}

// SetEncryption changes how profiles.json is stored and rewrites it.
// password is needed for EncryptPassword (also to change it).
func (s *Store) SetEncryption(mode, password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return errors.New(i18n.T("配置已锁定"))
	}
	old, oldKey := s.encryption, s.key
	switch mode {
	case EncryptNone, EncryptWindows:
		s.key = nil
	case EncryptPassword:
		if len([]rune(password)) < 6 {
			return errors.New(i18n.T("密码至少 6 位"))
		}
		key, err := vault.NewPasswordKey(password)
		if err != nil {
			return err
		}
		s.key = key
	default:
		return errors.New(i18n.T("未知的加密方式"))
	}
	s.encryption = mode
	// (the list itself does not change here: there is nothing of it to undo)
	if err := s.writeDataLocked(); err != nil {
		// the file is still kept the old way, with the old key: so is memory,
		// or the next save would bring the new password in after all
		s.encryption, s.key = old, oldKey
		return err
	}
	return nil
}

// ---- backup ----

// ExportData returns the node list (groups, nodes, policy groups) as plain
// JSON, the "profiles" part of a backup.
func (s *Store) ExportData() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.locked {
		return nil, errors.New(i18n.T("配置已锁定"))
	}
	// without what the subscriptions' last updates skipped: that describes an
	// update on this computer, not the node list
	d := s.data
	d.Groups = make([]*Group, len(s.data.Groups))
	for i, g := range s.data.Groups {
		c := *g
		c.Skipped = nil
		d.Groups[i] = &c
	}
	return json.Marshal(&d)
}

// DataSummary counts what a node list holds.
type DataSummary struct {
	Groups        int `json:"groups"`
	Subscriptions int `json:"subscriptions"`
	Nodes         int `json:"nodes"`
	Chains        int `json:"chains"`
	Policies      int `json:"policies"`
}

// SummarizeData reads a node list from a backup.
func SummarizeData(raw []byte) (DataSummary, error) {
	var d data
	if err := json.Unmarshal(raw, &d); err != nil {
		return DataSummary{}, err
	}
	sum := DataSummary{Groups: len(d.Groups), Policies: len(d.Policies)}
	for _, g := range d.Groups {
		if g.URL != "" {
			sum.Subscriptions++
		}
	}
	for _, p := range d.Profiles {
		if p.IsChain() {
			sum.Chains++
		} else {
			sum.Nodes++
		}
	}
	return sum, nil
}

// ImportData adds the node list of a backup. With replace the current list
// is dropped first and the backup's IDs are kept. Otherwise the backup is
// added to the list, and what is here already is found again instead of
// being copied, so that importing a backup twice leaves the list as one
// import does: a subscription by its address, a group of one's own by its
// name, their nodes and chain proxies by how they connect or what they are
// called, a policy group by its name (see merge). It returns how the IDs of
// the backup were mapped, for the rules of the backup's settings.
func (s *Store) ImportData(raw []byte, replace bool) (IDMap, error) {
	var in data
	if err := json.Unmarshal(raw, &in); err != nil {
		return IDMap{}, err
	}
	in.upgrade()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return IDMap{}, errors.New(i18n.T("配置已锁定"))
	}
	if replace {
		m := IDMap{Policies: map[int64]int64{}, Nodes: map[int64]int64{}, Groups: map[int64]int64{}}
		maxID := in.NextID
		for _, g := range in.Groups {
			maxID = max(maxID, g.ID)
			m.Groups[g.ID] = g.ID
		}
		for _, p := range in.Profiles {
			maxID = max(maxID, p.ID)
			m.Nodes[p.ID] = p.ID
		}
		for _, p := range in.Policies {
			maxID = max(maxID, p.ID)
			m.Policies[p.ID] = p.ID
		}
		in.NextID = maxID
		old := s.data
		s.data = in
		s.ensureGroupLocked()
		// where what was here is in the new list, for the routing that stays
		// (Settings.KeepTargets)
		was := s.merge(&old, false)
		m.Replaced, m.WasPolicies, m.WasNodes, m.WasGroups = true, was.Policies, was.Nodes, was.Groups
		m.Stats = ImportStats{Replaced: true}
		return m, s.saveDataLocked()
	}
	m := s.merge(&in, true)
	s.dropEmptyDefaultLocked()
	s.ensureGroupLocked()
	return m, s.saveDataLocked()
}

// MatchData tells which groups, nodes and policy groups of a backup's node
// list are here already, without importing anything (the IDs of the ones
// that are not are missing from the maps): for the rules of a backup that
// are imported without its nodes.
func (s *Store) MatchData(raw []byte) (IDMap, error) {
	var in data
	if err := json.Unmarshal(raw, &in); err != nil {
		return IDMap{}, err
	}
	in.upgrade()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return IDMap{}, errors.New(i18n.T("配置已锁定"))
	}
	return s.merge(&in, false), nil
}

// defaultGroupName is the fixed name of the placeholder group (its flag is
// what the apps go by; they show it translated).
const defaultGroupName = "默认分组"

// ownName is the name a group of one's own is found again by.
func ownName(g *Group) string {
	if g.Default {
		return defaultGroupName
	}
	return strings.TrimSpace(g.Name)
}

// merge finds what of a node list is in the store already and, with add,
// adds the rest. It returns where every ID of in is in the store (not
// mapped: not here, and not added).
//
//   - A subscription is here when one has its address. Its nodes are the
//     ones here of the same type and name; others are not added (the next
//     update of the subscription decides what it has).
//   - A group of one's own (no address) is here when one has its name, each
//     one here standing for one of in, in order. Its nodes are found by how
//     they connect (DupKey), else by type and name, and stay as they are
//     here; the ones not found are added to that group. A chain proxy is
//     found by its name and takes the hops in has.
//   - A policy group is here when one has its name (of several, the one of
//     the same subscription first): it keeps its ID and takes what in says.
func (s *Store) merge(in *data, add bool) IDMap {
	m := IDMap{Policies: map[int64]int64{}, Nodes: map[int64]int64{}, Groups: map[int64]int64{}}
	st := &m.Stats

	subs := map[string]*Group{}  // subscriptions here, by address
	own := map[string][]*Group{} // groups of one's own here, by name, not yet taken
	for _, g := range s.data.Groups {
		if u := strings.TrimSpace(g.URL); u != "" {
			subs[u] = g
		} else {
			own[ownName(g)] = append(own[ownName(g)], g)
		}
	}
	sameSub := map[int64]bool{}     // groups of in that are a subscription here
	sameOwn := map[int64]bool{}     // groups of in that are a group of one's own here
	newGroups := map[int64]*Group{} // added groups by their new ID: the ones of in
	for _, g := range in.Groups {
		if u := strings.TrimSpace(g.URL); u != "" {
			if have, ok := subs[u]; ok {
				m.Groups[g.ID] = have.ID
				sameSub[g.ID] = true
				st.GroupsFound++
				continue
			}
		} else if list := own[ownName(g)]; len(list) > 0 {
			own[ownName(g)] = list[1:]
			m.Groups[g.ID] = list[0].ID
			sameOwn[g.ID] = true
			st.GroupsFound++
			continue
		}
		if !add {
			continue
		}
		ng := *g
		ng.ID = s.nextIDLocked()
		ng.Default = false
		m.Groups[g.ID] = ng.ID
		s.data.Groups = append(s.data.Groups, &ng)
		newGroups[ng.ID] = g
		st.GroupsAdded++
	}

	// the nodes here, by group: each stands for one node of in, in order
	// (twins of the same name or the same server keep apart)
	byName := map[string][]*Profile{}
	byDup := map[string][]*Profile{}
	for _, p := range s.data.Profiles {
		k := groupKey(p.GroupID, p.Type, p.Name)
		byName[k] = append(byName[k], p)
		if d := DupKey(p); d != "" {
			k = groupKey(p.GroupID, "", d)
			byDup[k] = append(byDup[k], p)
		}
	}
	taken := map[int64]bool{}
	take := func(list []*Profile) *Profile {
		for _, p := range list {
			if !taken[p.ID] {
				taken[p.ID] = true
				return p
			}
		}
		return nil
	}
	// in a group of one's own, the nodes that connect the same way first:
	// a name may have been given to another server since
	exact := map[int64]*Profile{}
	for _, p := range in.Profiles {
		if !sameOwn[p.GroupID] {
			continue
		}
		if d := DupKey(p); d != "" {
			if have := take(byDup[groupKey(m.Groups[p.GroupID], "", d)]); have != nil {
				exact[p.ID] = have
			}
		}
	}
	type foundChain struct {
		have *Profile
		hops []int64 // as in has them
	}
	var chains []foundChain
	var added []*Profile
	for _, p := range in.Profiles {
		gid, ok := m.Groups[p.GroupID]
		if !ok {
			continue
		}
		byThatName := byName[groupKey(gid, p.Type, p.Name)]
		switch {
		case sameSub[p.GroupID]:
			if have := take(byThatName); have != nil {
				m.Nodes[p.ID] = have.ID
			} else if n := len(byThatName); n > 0 {
				m.Nodes[p.ID] = byThatName[n-1].ID // more of that name than here
			}
			continue
		case sameOwn[p.GroupID]:
			have := exact[p.ID]
			if have == nil {
				have = take(byThatName)
			}
			if have != nil {
				m.Nodes[p.ID] = have.ID
				if p.IsChain() {
					chains = append(chains, foundChain{have, p.Chain})
				}
				continue
			}
		}
		if !add {
			continue
		}
		np := *p
		np.ID = s.nextIDLocked()
		np.GroupID = gid
		m.Nodes[p.ID] = np.ID
		added = append(added, &np)
		st.NodesAdded++
	}
	for _, p := range added {
		for i, hop := range p.Chain {
			p.Chain[i] = m.Nodes[hop] // 0 when lost: the chain shows as broken
		}
		s.data.Profiles = append(s.data.Profiles, p)
	}
	if add {
		for _, c := range chains {
			hops := make([]int64, len(c.hops))
			whole := len(hops) > 0
			for i, hop := range c.hops {
				if hops[i] = m.Nodes[hop]; hops[i] == 0 {
					whole = false
				}
			}
			// a chain that lost a hop on the way leaves the one here as it is
			if whole {
				c.have.Chain = hops
			}
		}
		// the subscription order of the groups added (what their normal order is)
		for _, g := range s.data.Groups {
			if imported, ok := newGroups[g.ID]; ok {
				// its front and landing nodes, where they are here now
				g.Front, g.Landing = m.Nodes[imported.Front], m.Nodes[imported.Landing]
				g.SubOrder = nil
				for _, id := range imported.SubOrder {
					if n := m.Nodes[id]; n != 0 {
						g.SubOrder = append(g.SubOrder, n)
					}
				}
			}
		}
	}

	byPolicy := map[string][]*Policy{} // the policy groups here, by name
	for _, p := range s.data.Policies {
		byPolicy[strings.TrimSpace(p.Name)] = append(byPolicy[strings.TrimSpace(p.Name)], p)
	}
	takenPolicy := map[int64]bool{}
	for _, p := range in.Policies {
		np := *p
		np.GroupID = m.Groups[p.GroupID]
		np.From = m.Groups[p.From]
		np.Selected = m.Nodes[p.Selected]
		np.Pinned = m.Nodes[p.Pinned]
		np.Members = nil
		for _, member := range p.Members {
			if id := m.Nodes[member]; id != 0 {
				np.Members = append(np.Members, id)
			}
		}
		var have *Policy
		for _, c := range byPolicy[strings.TrimSpace(p.Name)] {
			if takenPolicy[c.ID] {
				continue
			}
			if have == nil {
				have = c
			}
			if c.From == np.From {
				have = c
				break
			}
		}
		if have != nil {
			takenPolicy[have.ID] = true
			m.Policies[p.ID] = have.ID
			st.PoliciesUpdated++
			if add {
				np.ID = have.ID
				if np.Selected == 0 {
					np.Selected = have.Selected // the choice made here, when the backup's is not here
				}
				*have = np
			}
			continue
		}
		if !add {
			continue
		}
		np.ID = s.nextIDLocked()
		m.Policies[p.ID] = np.ID
		s.data.Policies = append(s.data.Policies, &np)
		st.PoliciesAdded++
	}
	return m
}

// IDMap says how the IDs of an imported backup were mapped: rules point at
// policy groups and nodes by ID.
type IDMap struct {
	Policies map[int64]int64
	Nodes    map[int64]int64
	Groups   map[int64]int64

	// Replaced: the import replaced the list instead of adding to it. Then
	// Was* say where the policy groups, nodes and groups that were here
	// before are in the new list (found as merge finds them; the ones that
	// are gone are missing), for what still points at them by their old IDs.
	Replaced    bool
	WasPolicies map[int64]int64
	WasNodes    map[int64]int64
	WasGroups   map[int64]int64

	Stats ImportStats
}

// ImportStats counts what an import did to the node list.
type ImportStats struct {
	Replaced bool `json:"replaced"`
	// What was added: groups, nodes (chain proxies too) and policy groups.
	GroupsAdded   int `json:"groupsAdded"`
	NodesAdded    int `json:"nodesAdded"`
	PoliciesAdded int `json:"policiesAdded"`
	// What was here already: the groups found again (and added to, when the
	// backup had more nodes for them), and the policy groups that took what
	// the backup says.
	GroupsFound     int `json:"groupsFound"`
	PoliciesUpdated int `json:"policiesUpdated"`
}

// Told says in a few words what the import did to the node list, for its
// message. total is how many nodes and chain proxies the backup has: an
// import that found nothing here already says just that, as before.
func (st ImportStats) Told(total int) string {
	if st.Replaced || st.GroupsFound+st.PoliciesUpdated == 0 {
		return fmt.Sprintf(i18n.T("%d 个节点"), total)
	}
	var msg string
	switch {
	case st.PoliciesUpdated > 0 && st.GroupsFound > 0:
		msg = fmt.Sprintf(i18n.T("更新了 %d 个分组代理和 %d 个分组"), st.PoliciesUpdated, st.GroupsFound)
	case st.PoliciesUpdated > 0:
		msg = fmt.Sprintf(i18n.T("更新了 %d 个分组代理"), st.PoliciesUpdated)
	default:
		msg = fmt.Sprintf(i18n.T("更新了 %d 个分组"), st.GroupsFound)
	}
	var fresh []string
	if n := st.GroupsAdded; n > 0 {
		fresh = append(fresh, fmt.Sprintf(i18n.T("%d 个分组"), n))
	}
	if n := st.NodesAdded; n > 0 {
		fresh = append(fresh, fmt.Sprintf(i18n.T("%d 个节点"), n))
	}
	if n := st.PoliciesAdded; n > 0 {
		fresh = append(fresh, fmt.Sprintf(i18n.T("%d 个分组代理"), n))
	}
	if len(fresh) == 0 {
		return msg + i18n.T("，没有新增")
	}
	return msg + i18n.T("，新增 ") + strings.Join(fresh, i18n.T("、"))
}

// ImportMessage is what an import of a backup reports: nodes is what
// ImportStats.Told says ("" when the node list was not imported), parts the
// other parts taken (分流规则, 外观, 设置).
func ImportMessage(nodes string, parts []string, st ImportStats) string {
	head := i18n.T("已导入：")
	switch {
	case nodes == "":
		return head + strings.Join(parts, i18n.T("、"))
	case len(parts) == 0:
		return head + nodes
	case st.Replaced || st.GroupsFound+st.PoliciesUpdated == 0:
		return head + strings.Join(append([]string{nodes}, parts...), i18n.T("、"))
	}
	// what happened to the node list is a sentence of its own: after the rest
	return head + strings.Join(parts, i18n.T("、")) + i18n.T("；") + nodes
}

func groupKey(group int64, typ, name string) string {
	return strconv.FormatInt(group, 10) + "|" + typ + "|" + name
}

// SealAtRest keeps b the way profiles.json is kept (plain, bound to the
// Windows account, or with the start-up password): the local backups.
func (s *Store) SealAtRest(plain []byte) ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	switch s.encryption {
	case EncryptWindows:
		return vault.SealWindows(plain)
	case EncryptPassword:
		if s.key == nil {
			return nil, errors.New(i18n.T("配置已锁定"))
		}
		return s.key.Seal(plain)
	}
	return plain, nil
}

// OpenAtRest opens what SealAtRest wrote (with the current key, for a
// password; a backup sealed before the password changed cannot be opened).
func (s *Store) OpenAtRest(b []byte) ([]byte, error) {
	env, sealed := vault.Parse(b)
	if !sealed {
		return b, nil
	}
	if env.KDF == vault.KDFWindows {
		return vault.OpenWindows(env)
	}
	s.mu.RLock()
	key := s.key
	s.mu.RUnlock()
	if key == nil {
		return nil, errors.New(i18n.T("配置已锁定"))
	}
	plain, err := key.Open(env)
	if errors.Is(err, vault.ErrPassword) {
		return nil, errors.New(i18n.T("这份备份是用以前的启动密码加密的，无法打开"))
	}
	return plain, err
}
