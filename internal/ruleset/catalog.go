package ruleset

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
)

// The catalogue of site categories and IP regions: the names that exist in
// the rule-set branches of SagerNet/sing-geosite and SagerNet/sing-geoip
// ("geosite-<name>.srs", "geoip-<name>.srs"), which is where a rule's
// 网站分类 and IP 归属地 are downloaded from. A name that is not among them
// has no file and matches nothing; with the catalogue the apps offer the
// names to pick from and say so when one does not exist. The table is
// shared/rule-sets.json (cmd/genrulesets refreshes its two lists); the
// programs hand it over with LoadCatalog.

// Catalog is shared/rule-sets.json.
type Catalog struct {
	Version string   `json:"version"` // the day the lists were taken
	Geosite []string `json:"geosite"` // every site category, sorted
	GeoIP   []string `json:"geoip"`   // every IP region, sorted
	// Bundled are the rule-sets inside the program (tags, with their prefix).
	Bundled []string `json:"bundled"`
	// Common are the site categories people pick, in the order to offer them.
	Common []string `json:"common"`
	// Hints say in a few words what a site category is (Simplified Chinese,
	// or a name that needs no translation); most categories have none.
	Hints map[string]string `json:"hints"`
}

var (
	catalogMu sync.RWMutex
	catalog   []byte
	sites     map[string]bool
	regions   map[string]bool
)

// LoadCatalog reads the catalogue (the content of shared/rule-sets.json).
func LoadCatalog(data []byte) error {
	var c Catalog
	if err := json.Unmarshal(data, &c); err != nil {
		return err
	}
	// (a list that is empty is no list: every name of its kind is let through)
	var s, r map[string]bool
	for _, n := range c.Geosite {
		if s == nil {
			s = make(map[string]bool, len(c.Geosite))
		}
		s[n] = true
	}
	for _, n := range c.GeoIP {
		if r == nil {
			r = make(map[string]bool, len(c.GeoIP))
		}
		r[n] = true
	}
	catalogMu.Lock()
	catalog, sites, regions = data, s, r
	catalogMu.Unlock()
	return nil
}

// CatalogJSON is the catalogue as it was loaded (nil when none was).
func CatalogJSON() []byte {
	catalogMu.RLock()
	defer catalogMu.RUnlock()
	return catalog
}

// Known reports whether a rule-set tag ("geosite-netflix", "geoip-jp") names
// something that exists. Without a catalogue everything does; so does any
// tag that is not of these two kinds.
func Known(tag string) bool {
	catalogMu.RLock()
	defer catalogMu.RUnlock()
	if name, ok := strings.CutPrefix(tag, "geosite-"); ok && sites != nil {
		return sites[name]
	}
	if name, ok := strings.CutPrefix(tag, "geoip-"); ok && regions != nil {
		return regions[name]
	}
	return true
}

// CheckCatalog reports what does not fit together in a catalogue: a bundled
// rule-set, a common category or a hint for a name that is in neither list.
func CheckCatalog(c Catalog) error {
	sites, regions := map[string]bool{}, map[string]bool{}
	for _, n := range c.Geosite {
		sites[n] = true
	}
	for _, n := range c.GeoIP {
		regions[n] = true
	}
	var wrong []string
	for _, tag := range c.Bundled {
		site, isSite := strings.CutPrefix(tag, "geosite-")
		region, isRegion := strings.CutPrefix(tag, "geoip-")
		if !(isSite && sites[site]) && !(isRegion && regions[region]) {
			wrong = append(wrong, "bundled "+tag)
		}
	}
	for _, n := range c.Common {
		if !sites[n] {
			wrong = append(wrong, "common "+n)
		}
	}
	for n := range c.Hints {
		if !sites[n] {
			wrong = append(wrong, "hint "+n)
		}
	}
	if len(wrong) > 0 {
		sort.Strings(wrong)
		return errors.New("not in the lists of the catalogue: " + strings.Join(wrong, ", "))
	}
	return nil
}
