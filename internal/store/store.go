package store

import (
	"encoding/json"
	"errors"
	"nextbox/internal/errtext"
	"nextbox/internal/i18n"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"nextbox/internal/vault"
)

type data struct {
	NextID         int64      `json:"nextId"`
	Groups         []*Group   `json:"groups"`
	Profiles       []*Profile `json:"profiles"`
	SelectedID     int64      `json:"selectedId"`
	CurrentGroupID int64      `json:"currentGroupId"`
	Policies       []*Policy  `json:"policies,omitempty"`
	// SelectedPolicy is the policy group used for the connection instead of
	// the node SelectedID (0 = the node). SelectedID stays as it was, for
	// when the user picks a node again.
	SelectedPolicy int64 `json:"selectedPolicy,omitempty"`
	// KeywordScheme is the version of the keyword condition the policy
	// groups are written in (see upgrade).
	KeywordScheme int `json:"keywordScheme,omitempty"`
}

// keywordScheme 1: in a policy group's keyword condition a space means "all
// of these words" and only "," "，" ";" "；" "|" mean "any of these", as in
// the node search (Policy.KeywordTerms). Before, the space meant "any" too.
const keywordScheme = 1

// upgrade brings a node list written by an older version (the one on disk, or
// one in a backup) to the forms of this one. A keyword condition written
// when a space meant "any of these" keeps finding the same nodes: its
// spaces become commas.
func (d *data) upgrade() {
	if d.KeywordScheme >= keywordScheme {
		return
	}
	for _, p := range d.Policies {
		if p.Match == PolicyKeyword {
			p.Keyword = spacedKeywords(p.Keyword)
		}
	}
	d.KeywordScheme = keywordScheme
}

// Store keeps all user data in memory and persists it as JSON files in Dir.
// Every exported method is safe for concurrent use; returned values are copies.
type Store struct {
	Dir string

	mu       sync.RWMutex
	data     data
	settings Settings

	// see crypt.go
	encryption string
	locked     bool               // waiting for the password; nothing is saved meanwhile
	sealed     vault.Envelope     // the locked file
	key        *vault.PasswordKey // for EncryptPassword

	// regionOf finds a node's region for SortByRegion (SetRegionFunc)
	regionOf func(Profile) string
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{Dir: dir, settings: DefaultSettings()}
	if err := s.loadProfiles(); err != nil {
		return nil, err
	}
	s.data.upgrade()
	s.settings.ThemeScale = 0 // a settings file without it predates the v2.1 level scales
	if err := readJSON(filepath.Join(dir, "settings.json"), &s.settings); errors.Is(err, os.ErrNotExist) {
		s.settings.ThemeScale = ThemeScale
		s.settings.RouteView = "cards" // a new install; older ones keep what they showed
		// 3.0: a new installation starts with the two colours (pink to blue). Not in
		// DefaultSettings: a settings file of a one-colour theme does not name the
		// style at all, and must stay one colour.
		s.settings.ThemeStyle = "duo"
		// 3.0.4: a new installation resolves through the proxy (ResolveRemote). The
		// smart way asks the direct DNS first for every name no list knows, so a
		// DNS in mainland China saw those names (a DNS leak, as the leak tests
		// say). Not in DefaultSettings: a settings file that does not name the
		// choice is one of somebody who has the smart way, and keeps it.
		s.settings.ResolveDNS = ResolveRemote
	} else if err != nil {
		return nil, err
	}
	s.settings.fillDefaults()
	s.ensureGroupLocked()
	for _, g := range s.data.Groups {
		// usage saved before UsageAt existed: it came with the last update at the latest
		if g.Usage != nil && g.UsageAt == 0 {
			g.UsageAt = g.UpdatedAt
		}
		// sorting by server was dropped in 2.6.0: back to the normal order
		if g.SortBy == SortByServer {
			g.SortBy, g.SortDir = "", ""
		}
		// the subscription's remote DNS taken before SubRemote existed stays in use
		if g.Clash != nil && g.Clash.SubDNS && !g.Clash.SubRemote && g.DNS != nil && g.DNS.Remote != "" {
			g.Clash.SubRemote = true
		}
	}
	return s, nil
}

// ensureGroupLocked keeps at least one group around (a placeholder default
// group) and makes sure the current group exists.
func (s *Store) ensureGroupLocked() {
	if len(s.data.Groups) == 0 {
		// fixed name; the UI shows default groups translated, by their flag
		s.data.Groups = []*Group{{ID: s.nextIDLocked(), Name: "默认分组", Default: true}}
	}
	if s.groupLocked(s.data.CurrentGroupID) == nil {
		s.data.CurrentGroupID = s.data.Groups[0].ID
	}
}

// dropEmptyDefaultLocked removes the placeholder group once the user has a
// group of their own, unless nodes were imported into it.
func (s *Store) dropEmptyDefaultLocked() {
	groups := s.data.Groups[:0]
	for _, g := range s.data.Groups {
		if g.Default && !s.groupHasProfilesLocked(g.ID) {
			continue
		}
		groups = append(groups, g)
	}
	s.data.Groups = groups
}

func (s *Store) groupHasProfilesLocked(id int64) bool {
	for _, p := range s.data.Profiles {
		if p.GroupID == id {
			return true
		}
	}
	return false
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomicMode(path, b, 0o644)
}

func (s *Store) saveDataLocked() error {
	if s.locked {
		return nil // the real list is still sealed on disk
	}
	b, err := s.encodeDataLocked()
	if err != nil {
		return err
	}
	return writeFileAtomic(s.profilesPath(), b)
}

func (s *Store) nextIDLocked() int64 {
	s.data.NextID++
	return s.data.NextID
}

// ---- settings ----

func (s *Store) Settings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Store) SaveSettings(v Settings) error {
	v.fillDefaults()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = v
	return s.saveSettingsLocked()
}

func (s *Store) saveSettingsLocked() error {
	return writeJSON(filepath.Join(s.Dir, "settings.json"), &s.settings)
}

// ---- groups ----

func (s *Store) groupLocked(id int64) *Group {
	for _, g := range s.data.Groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

func (s *Store) Groups() []Group {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Group, 0, len(s.data.Groups))
	for _, g := range s.data.Groups {
		out = append(out, localGroup(*g))
	}
	return out
}

func (s *Store) Group(id int64) (Group, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if g := s.groupLocked(id); g != nil {
		return localGroup(*g), true
	}
	return Group{}, false
}

// localGroup puts the reasons a group keeps of its last update into the
// language the app speaks now: they were written in the one it spoke then.
func localGroup(g Group) Group {
	g.UpdateError = errtext.Local(g.UpdateError)
	for i := range g.LinkState {
		if g.LinkState[i].Error != "" {
			states := append([]LinkState(nil), g.LinkState...)
			for j := range states {
				states[j].Error = errtext.Local(states[j].Error)
			}
			g.LinkState = states
			break
		}
	}
	return g
}

func (s *Store) AddGroup(g Group) (Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g.ID = s.nextIDLocked()
	g.Default = false
	s.dropEmptyDefaultLocked()
	s.data.Groups = append(s.data.Groups, &g)
	s.ensureGroupLocked()
	return g, s.saveDataLocked()
}

func (s *Store) UpdateGroup(g Group) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.groupLocked(g.ID)
	if old == nil {
		return errors.New(i18n.T("分组不存在"))
	}
	*old = g
	return s.saveDataLocked()
}

// SetFavorite gives the nodes their star or takes it away. A node that was
// only kept for its star (Gone, in a group that does not keep what still
// works) stays until the next update of its subscription.
func (s *Store) SetFavorite(ids []int64, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	want := map[int64]bool{}
	for _, id := range ids {
		want[id] = true
	}
	changed := false
	for _, p := range s.data.Profiles {
		if want[p.ID] && p.Favorite != on {
			p.Favorite, changed = on, true
		}
	}
	if !changed {
		return nil
	}
	return s.saveDataLocked()
}

// Favorites are the nodes with a star, of every group, in the store's order.
func (s *Store) Favorites() []Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Profile{}
	for _, p := range s.data.Profiles {
		if p.Favorite {
			out = append(out, s.handOut(p))
		}
	}
	return out
}

// SetUpdateError notes why the last update of a subscription failed, or
// with "" that it got through (Group.UpdateError).
func (s *Store) SetUpdateError(groupID int64, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(groupID)
	if g == nil || g.UpdateError == msg {
		return
	}
	g.UpdateError = msg
	s.saveDataLocked()
}

func (s *Store) DeleteGroup(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	groups := s.data.Groups[:0]
	for _, g := range s.data.Groups {
		if g.ID != id {
			groups = append(groups, g)
		}
	}
	s.data.Groups = groups
	profiles := s.data.Profiles[:0]
	for _, p := range s.data.Profiles {
		if p.GroupID != id {
			profiles = append(profiles, p)
		} else if p.ID == s.data.SelectedID {
			s.data.SelectedID = 0
		}
	}
	s.data.Profiles = profiles
	// deleting the last group brings back the placeholder default group
	s.ensureGroupLocked()
	return s.saveDataLocked()
}

// ReorderGroups puts the groups into the order of ids (NextBox for Android
// drags its group chips). Groups missing from ids keep their relative order
// after the listed ones.
func (s *Store) ReorderGroups(ids []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	byID := map[int64]*Group{}
	for _, g := range s.data.Groups {
		byID[g.ID] = g
	}
	ordered := make([]*Group, 0, len(s.data.Groups))
	for _, id := range ids {
		if g, ok := byID[id]; ok {
			ordered = append(ordered, g)
			delete(byID, id)
		}
	}
	for _, g := range s.data.Groups {
		if _, ok := byID[g.ID]; ok {
			ordered = append(ordered, g)
		}
	}
	s.data.Groups = ordered
	return s.saveDataLocked()
}

func (s *Store) CurrentGroupID() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.CurrentGroupID
}

func (s *Store) SetCurrentGroup(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.groupLocked(id) == nil {
		return errors.New(i18n.T("分组不存在"))
	}
	s.data.CurrentGroupID = id
	return s.saveDataLocked()
}

// ---- profiles ----

func (s *Store) profileLocked(id int64) *Profile {
	for _, p := range s.data.Profiles {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (s *Store) Profiles(groupID int64) []Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Profile{}
	for _, p := range s.data.Profiles {
		if groupID == 0 || p.GroupID == groupID {
			out = append(out, s.handOut(p))
		}
	}
	return out
}

func (s *Store) Profile(id int64) (Profile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if p := s.profileLocked(id); p != nil {
		return s.handOut(p), true
	}
	return Profile{}, false
}

func (s *Store) ProfilesByIDs(ids []int64) []Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Profile{}
	for _, id := range ids {
		if p := s.profileLocked(id); p != nil {
			out = append(out, s.handOut(p))
		}
	}
	return out
}

// handOut is the copy of a node the store gives out, with Info, Risk, Front
// and Landing set. The caller holds the lock.
func (s *Store) handOut(p *Profile) Profile {
	c := *p
	c.Info = c.IsInfo()
	c.Risk = c.Risks()
	c.Front, c.Landing = s.throughLocked(p)
	return c
}

// throughLocked gives the nodes p is dialed through and leaves through, as
// its group says: not for a chain proxy or an information entry, not for the
// front or landing node itself, and not a node that is gone or is a chain.
func (s *Store) throughLocked(p *Profile) (front, landing int64) {
	if p.IsChain() || len(p.Outbound) == 0 {
		return 0, 0
	}
	g := s.groupLocked(p.GroupID)
	if g == nil || (g.Front == 0 && g.Landing == 0) || p.IsInfo() {
		return 0, 0
	}
	usable := func(id int64) int64 {
		if id == 0 || id == p.ID {
			return 0
		}
		if m := s.profileLocked(id); m == nil || m.IsChain() || len(m.Outbound) == 0 {
			return 0
		}
		return id
	}
	front, landing = usable(g.Front), usable(g.Landing)
	if landing == front {
		landing = 0
	}
	return front, landing
}

// SaveProfile inserts the profile when ID is 0, otherwise replaces it.
func (s *Store) SaveProfile(p Profile) (Profile, error) {
	p.Info = false
	p.Risk = nil
	p.Front, p.Landing = 0, 0
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(p.GroupID)
	if g == nil {
		return p, errors.New(i18n.T("分组不存在"))
	}
	// a node the user adds to a subscription's group is their own: updates keep it
	p.Own = len(g.Links()) > 0
	if p.ID == 0 {
		p.ID = s.nextIDLocked()
		s.data.Profiles = append(s.data.Profiles, &p)
	} else if old := s.profileLocked(p.ID); old != nil {
		if old.GroupID == p.GroupID {
			p.Own = old.Own // an edit changes nothing about where the node came from
		}
		*old = p
	} else {
		return p, errors.New(i18n.T("节点不存在"))
	}
	return p, s.saveDataLocked()
}

func (s *Store) AddProfiles(groupID int64, list []Profile) ([]Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(groupID)
	if g == nil {
		return nil, errors.New(i18n.T("分组不存在"))
	}
	own := len(g.Links()) > 0 // (see SaveProfile)
	out := make([]Profile, 0, len(list))
	for _, p := range list {
		p := p
		p.ID = s.nextIDLocked()
		p.GroupID = groupID
		p.Own = own
		s.data.Profiles = append(s.data.Profiles, &p)
		out = append(out, p)
	}
	return out, s.saveDataLocked()
}

// ReplaceGroupProfiles swaps the content of a subscription group. Nodes whose
// name and type survive the update keep their ID, so the selection, chain
// proxies using them and their statistics are preserved.
//
// The group takes the order of list and its manual order is cleared, unless
// keepOrder is set: then surviving nodes keep the order they had and new ones
// are appended (used by background updates, which cannot ask the user).
func (s *Store) ReplaceGroupProfiles(groupID int64, list []Profile, keepOrder bool) error {
	return s.ReplaceGroupProfilesExcept(groupID, list, keepOrder, nil)
}

// ReplaceGroupProfilesExcept is ReplaceGroupProfiles for an update in which
// some links of the subscription could not be read (failed, by Profile.Link):
// the nodes of those links stay as they are.
//
// Nodes the update did not bring are removed, but for two kinds, which stay
// marked Gone: favourites, and in a group that keeps what still works
// (Group.KeepWorking) the nodes whose last test got through. The nodes the
// user added to the group themself (Profile.Own) are not the update's to
// remove at all: they stay as they are.
func (s *Store) ReplaceGroupProfilesExcept(groupID int64, list []Profile, keepOrder bool, failed map[int]bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(groupID)
	if g == nil {
		return errors.New(i18n.T("分组不存在"))
	}
	old := map[string][]*Profile{} // the nodes there were, by type and name, in their order
	var oldOrder []*Profile
	kept := s.data.Profiles[:0]
	for _, p := range s.data.Profiles {
		if p.GroupID == groupID {
			old[p.Type+"|"+p.Name] = append(old[p.Type+"|"+p.Name], p)
			oldOrder = append(oldOrder, p)
		} else {
			kept = append(kept, p)
		}
	}
	fresh := make([]*Profile, 0, len(list))
	byID := map[int64]*Profile{}
	excluded := map[string]bool{}
	for _, k := range g.Excluded {
		excluded[k] = true
	}
	// A node keeps its ID when the update has one of its type and name.
	// There may be several of one name (always could, and with duplicates
	// kept also of one server): each node of the update then takes one of
	// the old ones for itself, the one with the same server first and the
	// rest in their order, so that a chain proxy or a rule that points at
	// one of the twins stays with it over every update.
	named := map[string]int{}
	for i := range list {
		named[list[i].Type+"|"+list[i].Name]++
	}
	prevOf := make([]*Profile, len(list))
	taken := map[int64]bool{}
	outbound := func(p *Profile) string {
		b, _ := json.Marshal(p.Outbound)
		return string(b)
	}
	for _, sameServer := range []bool{true, false} {
		for i := range list {
			k := list[i].Type + "|" + list[i].Name
			if prevOf[i] != nil || excluded[k] || (sameServer && len(old[k]) < 2 && named[k] < 2) {
				continue
			}
			ob := ""
			if sameServer {
				ob = outbound(&list[i])
			}
			for _, prev := range old[k] {
				if !taken[prev.ID] && (!sameServer || outbound(prev) == ob) {
					prevOf[i], taken[prev.ID] = prev, true
					break
				}
			}
		}
	}
	// A node the subscription gave another name is the same node when what it
	// connects to is the same to the letter: it keeps its ID, and with it the
	// star, the selection and its place in chains and rules (3.0.6; before,
	// a renamed favourite stayed behind as "no longer in the subscription"
	// beside its own copy). The user's own nodes are left out of this.
	byOutbound := map[string][]*Profile{}
	for _, prev := range oldOrder {
		if !taken[prev.ID] && !prev.Own && len(prev.Chain) == 0 {
			k := prev.Type + "|" + outbound(prev)
			byOutbound[k] = append(byOutbound[k], prev)
		}
	}
	if len(byOutbound) > 0 {
		for i := range list {
			if prevOf[i] != nil || excluded[list[i].Type+"|"+list[i].Name] {
				continue
			}
			k := list[i].Type + "|" + outbound(&list[i])
			for _, prev := range byOutbound[k] {
				if !taken[prev.ID] {
					prevOf[i], taken[prev.ID] = prev, true
					break
				}
			}
		}
	}
	// A node that got another name and another server at once has nothing
	// left to be known by but where it stood and how it is called (3.0.7;
	// before, it came as a new node and a favourite stayed behind as gone).
	// It is taken for the old one when the type is the same and the names
	// read alike, and either it stands where the old one stood in a link that
	// brought as many nodes as last time, or it carries the same number and
	// no other node could be meant on either side.
	slotOld, slotNew := map[int][]*Profile{}, map[int][]int{}
	if len(g.SubOrder) > 0 {
		at := map[int64]*Profile{}
		for _, prev := range oldOrder {
			at[prev.ID] = prev
		}
		for _, id := range g.SubOrder {
			if prev := at[id]; prev != nil {
				slotOld[prev.Link] = append(slotOld[prev.Link], prev)
			}
		}
	}
	for i := range list {
		if !excluded[list[i].Type+"|"+list[i].Name] {
			slotNew[list[i].Link] = append(slotNew[list[i].Link], i)
		}
	}
	movable := func(prev *Profile) bool { return !taken[prev.ID] && !prev.Own && !prev.Gone && len(prev.Chain) == 0 }
	alike := func(prev *Profile, i int) bool {
		return prevOf[i] == nil && prev.Type == list[i].Type && prev.Link == list[i].Link && alikeNames(prev.Name, list[i].Name)
	}
	for link, olds := range slotOld {
		news := slotNew[link]
		if len(olds) != len(news) {
			continue
		}
		for k, prev := range olds {
			if i := news[k]; movable(prev) && alike(prev, i) {
				prevOf[i], taken[prev.ID] = prev, true
			}
		}
	}
	for _, prev := range oldOrder {
		if !movable(prev) {
			continue
		}
		found := -1
		for _, i := range slotNew[prev.Link] {
			if alike(prev, i) && sameNumber(prev.Name, list[i].Name) {
				if found >= 0 {
					found = -2 // two could be meant
					break
				}
				found = i
			}
		}
		if found < 0 {
			continue
		}
		// and the new one could mean no other old node
		for _, other := range oldOrder {
			if other != prev && movable(other) && alike(other, found) && sameNumber(other.Name, list[found].Name) {
				found = -1
				break
			}
		}
		if found >= 0 {
			prevOf[found], taken[prev.ID] = prev, true
		}
	}
	for i, p := range list {
		p := p
		if excluded[p.Type+"|"+p.Name] {
			continue // deleted as dead, not to come back
		}
		p.GroupID = groupID
		if prev := prevOf[i]; prev != nil {
			p.ID = prev.ID
			p.Upload, p.Download = prev.Upload, prev.Download
			p.Interface = prev.Interface
			p.Favorite = prev.Favorite
			// the server may have moved: keep the country and the test results
			// only for an unchanged outbound
			if sameOutbound(prev.Outbound, p.Outbound) {
				p.Country, p.CountryIP, p.CountrySource, p.CountryAt = prev.Country, prev.CountryIP, prev.CountrySource, prev.CountryAt
				p.CopyResults(*prev)
			}
		} else {
			p.ID = s.nextIDLocked()
		}
		fresh = append(fresh, &p)
		byID[p.ID] = &p
	}
	g.SubOrder = make([]int64, len(fresh))
	for i, p := range fresh {
		g.SubOrder[i] = p.ID
	}
	// what the update did not bring and stays all the same, after the
	// subscription's own
	stays := map[int64]bool{}
	for _, p := range oldOrder {
		if taken[p.ID] {
			continue
		}
		switch {
		case p.Own:
			// the user's own node: no subscription decides about it
		case failed[p.Link]:
			// its link could not be read this time: nothing is known about it
		case p.Favorite || g.KeepWorking && p.Latency > 0:
			p.Gone = true
		default:
			continue
		}
		stays[p.ID] = true
		fresh = append(fresh, p)
		byID[p.ID] = p
	}
	if keepOrder {
		ordered := make([]*Profile, 0, len(fresh))
		for _, p := range oldOrder {
			if n, ok := byID[p.ID]; ok {
				ordered = append(ordered, n)
				delete(byID, p.ID)
			}
		}
		for _, p := range fresh {
			if _, ok := byID[p.ID]; ok {
				ordered = append(ordered, p)
			}
		}
		fresh = ordered
	} else {
		g.ManualOrder = false
	}
	if g.SortDir != "" {
		// a sorted group stays sorted: new nodes go where the sort puts them
		s.sortLocked(g, fresh, g.SortBy, g.SortDir)
		g.ManualOrder = true
	}
	for _, p := range oldOrder {
		if !taken[p.ID] && !stays[p.ID] && p.ID == s.data.SelectedID {
			s.data.SelectedID = 0
		}
	}
	s.data.Profiles = append(kept, fresh...)
	return s.saveDataLocked()
}

func sameOutbound(a, b map[string]any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// ReorderProfiles puts the nodes of a group into the order of ids. Nodes of
// the group missing from ids keep their relative order after the listed ones.
func (s *Store) ReorderProfiles(groupID int64, ids []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(groupID)
	if g == nil {
		return errors.New(i18n.T("分组不存在"))
	}
	var idx []int
	items := map[int64]*Profile{}
	var rest []*Profile
	for i, p := range s.data.Profiles {
		if p.GroupID == groupID {
			idx = append(idx, i)
			items[p.ID] = p
			rest = append(rest, p)
		}
	}
	ordered := make([]*Profile, 0, len(idx))
	for _, id := range ids {
		if p, ok := items[id]; ok {
			ordered = append(ordered, p)
			delete(items, id)
		}
	}
	for _, p := range rest {
		if _, ok := items[p.ID]; ok {
			ordered = append(ordered, p)
		}
	}
	for k, i := range idx {
		s.data.Profiles[i] = ordered[k]
	}
	if g.URL != "" {
		g.ManualOrder = true
	}
	g.SortBy, g.SortDir = "", "" // the user's own order now
	return s.saveDataLocked()
}

// ChainsUsing returns the chain proxies that have any of ids as a member,
// leaving out those in ids themselves.
func (s *Store) ChainsUsing(ids []int64) []Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	set := map[int64]bool{}
	for _, id := range ids {
		set[id] = true
	}
	out := []Profile{}
	for _, p := range s.data.Profiles {
		if !p.IsChain() || set[p.ID] {
			continue
		}
		for _, m := range p.Chain {
			if set[m] {
				out = append(out, *p)
				break
			}
		}
	}
	return out
}

// Members returns the member nodes of a chain proxy in order; a member that
// no longer exists is returned with ID 0 at its position.
func (s *Store) Members(p Profile) []Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Profile, len(p.Chain))
	for i, id := range p.Chain {
		if m := s.profileLocked(id); m != nil {
			out[i] = *m
		}
	}
	return out
}

// SetCountry records where a node is. Like SetLatency it reaches the disk
// with the next save or Flush.
func (s *Store) SetCountry(id int64, code, ip, source string, at int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.profileLocked(id); p != nil {
		p.Country, p.CountryIP, p.CountrySource, p.CountryAt = code, ip, source, at
	}
}

func (s *Store) DeleteProfiles(ids []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	del := map[int64]bool{}
	for _, id := range ids {
		del[id] = true
	}
	kept := s.data.Profiles[:0]
	for _, p := range s.data.Profiles {
		if !del[p.ID] {
			kept = append(kept, p)
		}
	}
	s.data.Profiles = kept
	if del[s.data.SelectedID] {
		s.data.SelectedID = 0
	}
	return s.saveDataLocked()
}

// SetLatency records a test result; kind is "tcp" or "url".
func (s *Store) SetLatency(id int64, latency int, errMsg string, at int64, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.profileLocked(id); p != nil {
		p.Latency, p.LatencyError, p.TestedAt, p.LatencyKind = latency, errMsg, at, kind
	}
}

// SetSpeed records a download speed test result (bytes per second, or 0
// with errMsg and reason, the word for why); call Flush to save.
func (s *Store) SetSpeed(id int64, speed int64, errMsg, reason string, at int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.profileLocked(id); p != nil {
		p.Speed, p.SpeedError, p.SpeedReason, p.SpeedAt = speed, errMsg, reason, at
	}
}

// SetExit records where a node's traffic leaves (or why that could not be
// found); call Flush to save.
func (s *Store) SetExit(id int64, ip, country, errMsg string, at int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.profileLocked(id); p != nil {
		p.ExitIP, p.ExitCountry, p.ExitError, p.ExitAt = ip, country, errMsg, at
	}
}

// SetUnlock records an unlock check; call Flush afterwards to persist it.
func (s *Store) SetUnlock(id int64, results []UnlockResult, at int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.profileLocked(id); p != nil {
		p.Unlock, p.UnlockAt = results, at
	}
}

// ClearResults forgets the latency and / or download speed results of the
// given nodes and saves; it returns how many nodes had a result to clear.
func (s *Store) ClearResults(ids []int64, latency, speed bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, id := range ids {
		p := s.profileLocked(id)
		if p == nil {
			continue
		}
		had := false
		if latency && (p.Latency != 0 || p.TestedAt != 0) {
			p.Latency, p.LatencyError, p.LatencyKind, p.TestedAt = 0, "", "", 0
			had = true
		}
		// (the exit goes with the latency: both are what a test through the node found)
		if latency && p.ExitAt != 0 {
			p.ExitIP, p.ExitCountry, p.ExitError, p.ExitAt = "", "", "", 0
			had = true
		}
		if speed && (p.Speed != 0 || p.SpeedError != "" || p.SpeedAt != 0) {
			p.Speed, p.SpeedError, p.SpeedReason, p.SpeedAt = 0, "", "", 0
			had = true
		}
		if had {
			n++
		}
	}
	if n == 0 {
		return 0, nil
	}
	return n, s.saveDataLocked()
}

func (s *Store) AddTraffic(id int64, up, down int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.profileLocked(id); p != nil {
		p.Upload += up
		p.Download += down
	}
}

// Flush persists in-memory changes made by SetLatency / AddTraffic.
func (s *Store) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveDataLocked()
}

func (s *Store) SelectedID() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data.SelectedID
}

func (s *Store) SetSelected(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.profileLocked(id)
	if id != 0 && p == nil {
		return errors.New(i18n.T("节点不存在"))
	}
	if p != nil && p.IsInfo() {
		return errors.New(i18n.T("这是订阅里的信息条目，不是节点"))
	}
	s.data.SelectedID = id
	s.data.SelectedPolicy = 0 // picking a node stops using a policy group
	return s.saveDataLocked()
}

// SelectedPolicy is the policy group the connection uses, 0 when it uses the
// node SelectedID (also when the group has been deleted since).
func (s *Store) SelectedPolicy() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.policyLocked(s.data.SelectedPolicy) == nil {
		return 0
	}
	return s.data.SelectedPolicy
}

// SetSelectedPolicy makes the connection use a policy group (0: the node).
func (s *Store) SetSelectedPolicy(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id != 0 && s.policyLocked(id) == nil {
		return errors.New(i18n.T("分组代理不存在"))
	}
	s.data.SelectedPolicy = id
	return s.saveDataLocked()
}

// ---- policy groups ----

func (s *Store) Policies() []Policy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Policy, 0, len(s.data.Policies))
	for _, p := range s.data.Policies {
		out = append(out, *p)
	}
	return out
}

func (s *Store) policyLocked(id int64) *Policy {
	for _, p := range s.data.Policies {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (s *Store) Policy(id int64) (Policy, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if p := s.policyLocked(id); p != nil {
		return *p, true
	}
	return Policy{}, false
}

// SavePolicy adds (ID 0) or replaces a policy group.
func (s *Store) SavePolicy(p Policy) (Policy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == 0 {
		p.ID = s.nextIDLocked()
		s.data.Policies = append(s.data.Policies, &p)
	} else if old := s.policyLocked(p.ID); old != nil {
		*old = p
	} else {
		return Policy{}, errors.New(i18n.T("分组代理不存在"))
	}
	return p, s.saveDataLocked()
}

// MovePolicy puts a policy group at place to (from 0) among the others: the
// order they are listed in everywhere (the cards, the targets of a rule, the
// tray menu), and the order a backup carries. A place past the end is the end.
func (s *Store) MovePolicy(id int64, to int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	from := -1
	for i, p := range s.data.Policies {
		if p.ID == id {
			from = i
			break
		}
	}
	if from < 0 {
		return errors.New(i18n.T("分组代理不存在"))
	}
	to = max(0, min(to, len(s.data.Policies)-1))
	if to == from {
		return nil
	}
	p := s.data.Policies[from]
	rest := append(s.data.Policies[:from:from], s.data.Policies[from+1:]...)
	list := make([]*Policy, 0, len(rest)+1)
	list = append(list, rest[:to]...)
	list = append(list, p)
	list = append(list, rest[to:]...)
	s.data.Policies = list
	return s.saveDataLocked()
}

func (s *Store) DeletePolicy(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.data.Policies[:0]
	for _, p := range s.data.Policies {
		if p.ID != id {
			kept = append(kept, p)
		}
	}
	s.data.Policies = kept
	if s.data.SelectedPolicy == id {
		s.data.SelectedPolicy = 0
	}
	return s.saveDataLocked()
}

// SetPolicySelected records the node chosen in a policy group in select mode.
// SetPolicyPinned fixes a member of an automatic policy group; 0 lets go.
func (s *Store) SetPolicyPinned(id, node int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.policyLocked(id)
	if p == nil {
		return errors.New(i18n.T("分组代理不存在"))
	}
	p.Pinned = node
	return s.saveDataLocked()
}

func (s *Store) SetPolicySelected(id, node int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.policyLocked(id)
	if p == nil {
		return errors.New(i18n.T("分组代理不存在"))
	}
	p.Selected = node
	return s.saveDataLocked()
}

// GroupDNS lists the subscriptions that have a DNS of their own, by group ID
// (for config.Input).
func (s *Store) GroupDNS() map[int64]GroupDNS {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[int64]GroupDNS{}
	for _, g := range s.data.Groups {
		var d GroupDNS
		if !g.DNS.Empty() {
			d = GroupDNS{Remote: g.DNS.Remote, Resolver: g.DNS.Resolver}
		} else {
			d.Resolver = g.AutoResolver()
		}
		d.Hosts = g.NodeHosts
		if !d.Empty() {
			out[g.ID] = d
		}
	}
	return out
}

// SetGroupDNS sets a subscription's own DNS by hand (nil or empty: the
// global DNS again). Updates of the subscription no longer replace it with
// the one it names.
func (s *Store) SetGroupDNS(id int64, d *GroupDNS) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(id)
	if g == nil {
		return errors.New(i18n.T("分组不存在"))
	}
	if d != nil {
		c := GroupDNS{Remote: strings.TrimSpace(d.Remote), Resolver: strings.TrimSpace(d.Resolver)}
		d = &c
	}
	if d.Empty() {
		d = nil
	}
	g.DNS = d
	// cleared by hand: the global DNS, not the one the subscription names
	g.NoSubDNS = d == nil
	if g.Clash != nil {
		g.Clash.SubDNS, g.Clash.SubRemote = false, false
	}
	return s.saveDataLocked()
}

// UseSubscriptionDNS switches a subscription between the DNS it names
// (SuggestedDNS, kept in step on every update while on) and the global DNS.
func (s *Store) UseSubscriptionDNS(id int64, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(id)
	if g == nil {
		return errors.New(i18n.T("分组不存在"))
	}
	if g.Clash == nil {
		g.Clash = &ClashImport{}
	}
	// the switch in Settings → DNS takes all of it
	g.Clash.SubDNS = on && !g.SuggestedDNS.Empty()
	g.Clash.SubRemote = g.Clash.SubDNS
	g.NoSubDNS = !on
	g.DNS = nil
	if g.Clash.SubDNS {
		d := *g.SuggestedDNS
		g.DNS = &d
	}
	return s.saveDataLocked()
}

// SetInterface sets the network adapter of nodes ("" = the default one).
func (s *Store) SetInterface(ids []int64, nic string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range ids {
		if p := s.profileLocked(id); p != nil && !p.IsChain() {
			p.Interface = nic
		}
	}
	return s.saveDataLocked()
}

// Dead lists the nodes of a group whose last test failed (timed out, could
// not be resolved or connected), and how many were never tested.
func (s *Store) Dead(groupID int64) (dead []Profile, untested int) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.data.Profiles {
		if p.GroupID != groupID || p.IsChain() {
			continue
		}
		switch {
		case p.Latency < 0:
			dead = append(dead, *p)
		case p.Latency == 0 && p.TestedAt == 0:
			untested++
		}
	}
	return dead, untested
}

// DeleteDead deletes the nodes of a group whose last test failed; exclude
// keeps them out of later updates of the subscription. It returns how many.
func (s *Store) DeleteDead(groupID int64, exclude bool) (int, error) {
	dead, _ := s.Dead(groupID)
	if len(dead) == 0 {
		return 0, nil
	}
	ids := make([]int64, len(dead))
	for i, p := range dead {
		ids[i] = p.ID
	}
	if exclude {
		if err := s.Exclude(groupID, dead); err != nil {
			return 0, err
		}
	}
	return len(ids), s.DeleteProfiles(ids)
}

// Exclude keeps nodes of a subscription out of its later updates.
func (s *Store) Exclude(groupID int64, nodes []Profile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(groupID)
	if g == nil || g.URL == "" {
		return nil
	}
	for _, p := range nodes {
		if k := p.Type + "|" + p.Name; !slices.Contains(g.Excluded, k) {
			g.Excluded = append(g.Excluded, k)
		}
	}
	return s.saveDataLocked()
}

// SetHideDead says whether the apps leave the nodes of a group whose last
// test failed out of its list (Group.HideDead).
func (s *Store) SetHideDead(groupID int64, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(groupID)
	if g == nil {
		return errors.New(i18n.T("分组不存在"))
	}
	g.HideDead = on
	return s.saveDataLocked()
}

// ClearExcluded lets an update bring back every node of a subscription.
func (s *Store) ClearExcluded(groupID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.groupLocked(groupID)
	if g == nil {
		return errors.New(i18n.T("分组不存在"))
	}
	g.Excluded = nil
	return s.saveDataLocked()
}
