package store

// Routing schemes (分流方案, 3.1): several routing tables under names, one of
// them in use.
//
// The table in use stays where it always was, in Settings.Rules, Scenes and
// FinalTarget: everything that builds a config or edits the rules reads and
// writes those, and a settings file opened by an older version still has its
// rules. Settings.Schemes lists every scheme; the entry of the one in use
// holds only its name, the others hold their table until they are used.
// Settings without the list have one scheme, the first (ID 0, "默认").
//
// A scheme can belong to a subscription (From): it is made when the Clash
// rules of the subscription are taken over, holds them, carries its name and
// goes with it. Rules the user adds to it stay over updates.

import (
	"slices"
	"strconv"
	"strings"

	"nextbox/internal/i18n"
)

// Scheme is a routing table under a name.
type Scheme struct {
	ID   int64  `json:"id"` // 0 = the first one
	Name string `json:"name,omitempty"`
	// From is the subscription (group ID) whose Clash rules made the scheme.
	From int64 `json:"from,omitempty"`
	// The table while the scheme is not the one in use.
	Rules       []Rule  `json:"rules,omitempty"`
	Scenes      []Scene `json:"scenes,omitempty"`
	FinalTarget string  `json:"finalTarget,omitempty"`
}

// MaxSchemes caps how many schemes there can be.
const MaxSchemes = 30

// SchemeInfo describes a scheme for the interface.
type SchemeInfo struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	From   int64  `json:"from"`
	Active bool   `json:"active"`
	Steps  int    `json:"steps"` // steps of its path, as the page counts them
	Rules  int    `json:"rules"` // its rules and rule sets
}

// DefaultSchemeName is what the first scheme is called until it is renamed.
func DefaultSchemeName() string { return i18n.T("默认") }

// schemeIndex is the place of scheme id in the list, -1 when it has none
// (the first scheme of settings that never had a second).
func (s *Settings) schemeIndex(id int64) int {
	return slices.IndexFunc(s.Schemes, func(c Scheme) bool { return c.ID == id })
}

// HasScheme reports whether there is a scheme id.
func (s *Settings) HasScheme(id int64) bool {
	return s.schemeIndex(id) >= 0 || (id == 0 && len(s.Schemes) == 0)
}

// listSchemes makes the list explicit: the first scheme gets its entry.
func (s *Settings) listSchemes() {
	if len(s.Schemes) == 0 {
		s.Schemes = []Scheme{{ID: 0}}
		s.SchemeID = 0
	}
}

// SchemeList lists the schemes, the user's own first and the ones of
// subscriptions after them. names gives the subscriptions' names (a scheme
// of a subscription is called as it is).
func (s *Settings) SchemeList(names map[int64]string) []SchemeInfo {
	list := s.Schemes
	if len(list) == 0 {
		list = []Scheme{{ID: 0}}
	}
	out := make([]SchemeInfo, 0, len(list))
	for _, c := range list {
		info := SchemeInfo{ID: c.ID, Name: strings.TrimSpace(c.Name), From: c.From, Active: c.ID == s.SchemeID}
		if n := names[c.From]; c.From != 0 && n != "" {
			info.Name = n
		}
		if info.Name == "" && c.ID == 0 {
			info.Name = DefaultSchemeName()
		}
		rules, scenes := c.Rules, c.Scenes
		if info.Active {
			rules, scenes = s.Rules, s.Scenes
		}
		scenes = mergeScenes(scenes)
		if len(rules) == 0 {
			// (a table that was never in use has its steps placed when it is)
			rules = placeSteps(nil, scenes)
		}
		info.Steps, info.Rules = s.countTable(rules, scenes)
		out = append(out, info)
	}
	slices.SortStableFunc(out, func(a, b SchemeInfo) int {
		switch {
		case (a.From != 0) == (b.From != 0):
			return 0
		case a.From == 0:
			return -1
		}
		return 1
	})
	return out
}

// countTable counts the steps of a table as the page shows them (with the
// local addresses first and "everything else" last; the steps that are off
// only while the page shows them, see RouteHideOff) and the rules and rule
// sets among them.
func (s *Settings) countTable(rules []Rule, scenes []Scene) (steps, own int) {
	steps = 2
	for _, r := range rules {
		if !r.IsStep() {
			own++
		}
		if s.RouteHideOff && !s.stepOn(r, scenes) {
			continue
		}
		steps++
	}
	return steps, own
}

// stepOn reports whether a step of a table does anything.
func (s *Settings) stepOn(r Rule, scenes []Scene) bool {
	switch r.Kind {
	case KindAds:
		return s.BlockAds
	case KindScene:
		if len(r.Values) == 0 {
			return false
		}
		id := strings.ToLower(strings.TrimSpace(r.Values[0]))
		for _, c := range scenes {
			if c.ID == id {
				return c.Enabled
			}
		}
		return false
	}
	return !r.Disabled
}

// AllRules lists the rules of every scheme, those of the one in use first
// (what a backup of the rules holds).
func (s *Settings) AllRules() []Rule {
	out := slices.Clone(s.Rules)
	for _, c := range s.Schemes {
		if c.ID != s.SchemeID {
			out = append(out, c.Rules...)
		}
	}
	return out
}

// SchemeCount is how many schemes there are (one when there is no list).
func (s *Settings) SchemeCount() int { return max(1, len(s.Schemes)) }

// SchemeName is the name of scheme id as SchemeList gives it.
func (s *Settings) SchemeName(id int64, names map[int64]string) string {
	for _, c := range s.SchemeList(names) {
		if c.ID == id {
			return c.Name
		}
	}
	return ""
}

// UseScheme makes scheme id the one in use: the table in use goes back into
// its entry and the table of id comes out. It reports whether id exists.
func (s *Settings) UseScheme(id int64) bool {
	if id == s.SchemeID && s.HasScheme(id) {
		return true
	}
	to := s.schemeIndex(id)
	if to < 0 {
		return false
	}
	if cur := s.schemeIndex(s.SchemeID); cur >= 0 {
		s.Schemes[cur].Rules, s.Schemes[cur].Scenes, s.Schemes[cur].FinalTarget = s.Rules, s.Scenes, s.FinalTarget
	}
	c := &s.Schemes[to]
	s.Rules, s.Scenes, s.FinalTarget = c.Rules, c.Scenes, c.FinalTarget
	c.Rules, c.Scenes, c.FinalTarget = nil, nil, ""
	s.SchemeID = id
	if s.Rules == nil {
		s.Rules = []Rule{}
	}
	s.Scenes = mergeScenes(s.Scenes)
	s.Rules = placeSteps(cleanRules(s.Rules), s.Scenes)
	return true
}

// nextSchemeID is an ID no scheme has.
func (s *Settings) nextSchemeID() int64 {
	id := int64(1)
	for _, c := range s.Schemes {
		id = max(id, c.ID+1)
	}
	return id
}

// AddScheme makes a scheme and returns its ID (-1 when there are too many):
// a copy of scheme copyOf, or with copyOf < 0 an empty table (every scene
// off but the bypass of mainland China, as a new installation has it). The
// scheme in use does not change.
func (s *Settings) AddScheme(name string, copyOf int64) int64 {
	s.listSchemes()
	if len(s.Schemes) >= MaxSchemes {
		return -1
	}
	c := Scheme{ID: s.nextSchemeID(), Name: s.freeSchemeName(strings.TrimSpace(name))}
	switch i := s.schemeIndex(copyOf); {
	case copyOf >= 0 && copyOf == s.SchemeID:
		c.Rules, c.Scenes, c.FinalTarget = cloneRules(s.Rules), slices.Clone(s.Scenes), s.FinalTarget
	case copyOf >= 0 && i >= 0:
		c.Rules, c.Scenes, c.FinalTarget = cloneRules(s.Schemes[i].Rules), slices.Clone(s.Schemes[i].Scenes), s.Schemes[i].FinalTarget
	default:
		c.Scenes = DefaultScenes()
		c.Rules = placeSteps(nil, c.Scenes)
	}
	// a copy of a subscription's scheme is the user's own: its rules no
	// longer follow the subscription
	for i := range c.Rules {
		c.Rules[i].From = 0
	}
	s.Schemes = append(s.Schemes, c)
	return c.ID
}

// freeSchemeName is name, or a name of its own when it is empty or taken
// ("方案 2", "默认 2").
func (s *Settings) freeSchemeName(name string) string {
	taken := map[string]bool{DefaultSchemeName(): true}
	for _, c := range s.Schemes {
		if n := strings.TrimSpace(c.Name); n != "" {
			taken[n] = true
		}
	}
	base := name
	if base == "" {
		base = i18n.T("方案")
	}
	if !taken[base] {
		return base
	}
	for n := 2; ; n++ {
		if c := base + " " + strconv.Itoa(n); !taken[c] {
			return c
		}
	}
}

func cloneRules(in []Rule) []Rule {
	out := make([]Rule, len(in))
	for i, r := range in {
		r.Values = slices.Clone(r.Values)
		r.Items = slices.Clone(r.Items)
		for j := range r.Items {
			r.Items[j].Values = slices.Clone(r.Items[j].Values)
		}
		out[i] = r
	}
	return out
}

// RenameScheme names scheme id; a scheme of a subscription keeps its name.
func (s *Settings) RenameScheme(id int64, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || !s.HasScheme(id) {
		return false
	}
	s.listSchemes()
	i := s.schemeIndex(id)
	if s.Schemes[i].From != 0 {
		return false
	}
	if strings.TrimSpace(s.Schemes[i].Name) != name {
		s.Schemes[i].Name = ""
		s.Schemes[i].Name = s.freeSchemeName(name)
	}
	return true
}

// DeleteScheme removes scheme id: not the first one, and not the one of a
// subscription (that goes with the subscription, see DropSubScheme). When it
// was in use the first one is used.
func (s *Settings) DeleteScheme(id int64) bool {
	i := s.schemeIndex(id)
	if id == 0 || i < 0 || s.Schemes[i].From != 0 {
		return false
	}
	s.removeScheme(id)
	return true
}

func (s *Settings) removeScheme(id int64) {
	if s.SchemeID == id {
		s.UseScheme(0)
	}
	s.Schemes = slices.DeleteFunc(s.Schemes, func(c Scheme) bool { return c.ID == id && id != 0 })
	if len(s.Schemes) == 1 && s.Schemes[0].ID == 0 && strings.TrimSpace(s.Schemes[0].Name) == "" {
		s.Schemes = nil // back to settings an older version reads the same way
	}
}

// SubScheme is the scheme of the subscription groupID, -1 when it has none.
func (s *Settings) SubScheme(groupID int64) int64 {
	if groupID == 0 {
		return -1
	}
	for _, c := range s.Schemes {
		if c.From == groupID {
			return c.ID
		}
	}
	return -1
}

// AddSubScheme makes the scheme of the subscription groupID, an empty table
// that goes to final when nothing matched, and returns its ID (-1 when there
// are too many schemes).
func (s *Settings) AddSubScheme(groupID int64, name, final string) int64 {
	if id := s.SubScheme(groupID); id >= 0 {
		return id
	}
	id := s.AddScheme(name, -1)
	if id < 0 {
		return -1
	}
	c := &s.Schemes[s.schemeIndex(id)]
	c.From, c.FinalTarget = groupID, final
	return id
}

// SchemeRules gives the rules of scheme id to edit: fn gets them and returns
// them changed. It reports whether id exists.
func (s *Settings) SchemeRules(id int64, fn func([]Rule) []Rule) bool {
	if id == s.SchemeID && s.HasScheme(id) {
		s.Rules = fn(s.Rules)
		return true
	}
	i := s.schemeIndex(id)
	if i < 0 {
		return false
	}
	s.Schemes[i].Rules = fn(s.Schemes[i].Rules)
	return true
}

// SetSchemeFinal sets where scheme id sends what nothing matched.
func (s *Settings) SetSchemeFinal(id int64, final string) {
	if id == s.SchemeID {
		s.FinalTarget = final
	} else if i := s.schemeIndex(id); i >= 0 {
		s.Schemes[i].FinalTarget = final
	}
}

// DropSubScheme is for a subscription that is gone or no longer brings rules:
// its rules leave every table, and its scheme goes too unless the user added
// rules of their own to it; then it stays as a scheme of the user's (kept
// reports that). name is what the scheme is called from then on.
func (s *Settings) DropSubScheme(groupID int64, name string) (kept bool) {
	if groupID == 0 {
		return false
	}
	drop := func(rules []Rule) []Rule {
		return slices.DeleteFunc(rules, func(r Rule) bool { return r.From == groupID })
	}
	s.Rules = drop(s.Rules)
	for i := range s.Schemes {
		s.Schemes[i].Rules = drop(s.Schemes[i].Rules)
	}
	id := s.SubScheme(groupID)
	if id < 0 {
		return false
	}
	own := false
	s.SchemeRules(id, func(rules []Rule) []Rule {
		own = slices.ContainsFunc(rules, func(r Rule) bool { return !r.IsStep() && !r.Empty() })
		return rules
	})
	if !own {
		s.removeScheme(id)
		return false
	}
	c := &s.Schemes[s.schemeIndex(id)]
	c.From, c.Name = 0, ""
	c.Name = s.freeSchemeName(strings.TrimSpace(name))
	return true
}

// MixedSubRules lists the subscriptions whose rules are in a table that is
// not their own scheme (where versions before 3.1 put them).
func (s *Settings) MixedSubRules() []int64 {
	var out []int64
	see := func(rules []Rule, owner int64) {
		for _, r := range rules {
			if r.From != 0 && r.From != owner && !slices.Contains(out, r.From) {
				out = append(out, r.From)
			}
		}
	}
	if len(s.Schemes) == 0 {
		see(s.Rules, 0)
		return out
	}
	for _, c := range s.Schemes {
		if c.ID == s.SchemeID {
			see(s.Rules, c.From)
		} else {
			see(c.Rules, c.From)
		}
	}
	return out
}

// SplitSubRules moves the rules of every subscription that are in another
// table into a scheme of that subscription (names gives the subscriptions'
// names); it returns how many schemes it made. The scheme in use stays, now
// without those rules.
func (s *Settings) SplitSubRules(names map[int64]string) int {
	made := 0
	for _, g := range s.MixedSubRules() {
		var moved []Rule
		final := ""
		take := func(rules []Rule, owner int64, tableFinal string) []Rule {
			if owner == g {
				return rules
			}
			before := len(moved)
			rules = slices.DeleteFunc(rules, func(r Rule) bool {
				if r.From == g {
					moved = append(moved, r)
					return true
				}
				return false
			})
			if len(moved) > before && final == "" {
				final = tableFinal
			}
			return rules
		}
		s.listSchemes()
		for i := range s.Schemes {
			c := &s.Schemes[i]
			if c.ID == s.SchemeID {
				s.Rules = take(s.Rules, c.From, s.FinalTarget)
			} else {
				c.Rules = take(c.Rules, c.From, c.FinalTarget)
			}
		}
		if len(moved) == 0 {
			continue
		}
		had := s.SubScheme(g) >= 0
		id := s.AddSubScheme(g, names[g], final)
		if id < 0 {
			// no room for another scheme: the rules stay where they were
			s.Rules = append(s.Rules, moved...)
			s.Rules = placeSteps(cleanRules(s.Rules), s.Scenes)
			break
		}
		s.SchemeRules(id, func(rules []Rule) []Rule { return insertSubRules(rules, moved) })
		if !had {
			made++
		}
	}
	return made
}

// insertSubRules puts the rule sets of a subscription into a table: before
// the bypass of mainland China, after the user's own rules.
func insertSubRules(rules, made []Rule) []Rule {
	at := slices.IndexFunc(rules, func(r Rule) bool { return r.Kind == KindScene && len(r.Values) > 0 && r.Values[0] == "cn" })
	if at < 0 {
		at = len(rules)
	}
	return slices.Insert(rules, at, made...)
}

// InsertSubRules is insertSubRules for other packages.
func InsertSubRules(rules, made []Rule) []Rule { return insertSubRules(rules, made) }

// tidySchemes repairs the list as fillDefaults repairs the table in use.
func (s *Settings) tidySchemes() {
	if len(s.Schemes) == 0 {
		s.SchemeID = 0
		return
	}
	seen := map[int64]bool{}
	list := s.Schemes[:0]
	for _, c := range s.Schemes {
		if c.ID < 0 || seen[c.ID] {
			continue
		}
		seen[c.ID] = true
		list = append(list, c)
	}
	s.Schemes = list
	if !seen[0] {
		s.Schemes = append([]Scheme{{ID: 0}}, s.Schemes...)
	}
	if s.schemeIndex(s.SchemeID) < 0 {
		// the scheme in use is gone from the list: the table in use is the
		// first scheme's then, and what that entry held is dropped
		s.SchemeID = 0
	}
	for i := range s.Schemes {
		c := &s.Schemes[i]
		c.Name = strings.TrimSpace(c.Name)
		if c.ID == s.SchemeID {
			c.Rules, c.Scenes, c.FinalTarget = nil, nil, ""
			continue
		}
		c.Scenes = mergeScenes(c.Scenes)
		c.Rules = placeSteps(cleanRules(splitSteam(c.Rules)), c.Scenes)
		if c.FinalTarget == TargetProxy {
			c.FinalTarget = ""
		}
	}
	if len(s.Schemes) == 1 && s.Schemes[0].Name == "" {
		s.Schemes = nil
	}
}

// RemapFrom puts the marks of where rules, schemes and DNS overrides came
// from (a subscription, by its group ID) right after an import: fix gives
// the group's ID here, 0 when it is not here (the mark then goes, and what
// carried it is the user's own from then on).
func (s *Settings) RemapFrom(fix func(int64) int64, rules, dns bool) bool {
	changed := false
	set := func(v *int64) {
		if *v == 0 {
			return
		}
		if n := fix(*v); n != *v {
			*v, changed = n, true
		}
	}
	if rules {
		for i := range s.Rules {
			set(&s.Rules[i].From)
		}
		for i := range s.Schemes {
			set(&s.Schemes[i].From)
			for j := range s.Schemes[i].Rules {
				set(&s.Schemes[i].Rules[j].From)
			}
		}
		// two schemes cannot belong to one subscription
		owned := map[int64]bool{}
		for i := range s.Schemes {
			if f := s.Schemes[i].From; f != 0 {
				if owned[f] {
					s.Schemes[i].From = 0
				}
				owned[f] = true
			}
		}
	}
	if dns {
		for i := range s.DNSOverrides {
			set(&s.DNSOverrides[i].From)
		}
	}
	return changed
}
