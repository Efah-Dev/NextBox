package app

import (
	"os"
	"path/filepath"

	"nextbox/internal/config"
)

// RuleSetStatus is what the settings page says about the rule-sets: how many
// the current settings need, how many of those are there, when the newest of
// them was written (unix seconds, 0 when none is on disk), and which are
// missing, by the name the user knows each by and with the reason.
type RuleSetStatus struct {
	Needed    int                     `json:"needed"`
	Present   int                     `json:"present"`
	UpdatedAt int64                   `json:"updatedAt"`
	Missing   []config.MissingRuleSet `json:"missing"`
}

// RuleSetStatus looks at the rule-sets the current settings use.
func (a *App) RuleSetStatus() RuleSetStatus {
	s := a.store.Settings()
	names := config.RequiredRuleSets(s)
	dir := a.ruleSetDir()
	missing := config.MissingRuleSets(dir, names)
	st := RuleSetStatus{Needed: len(names), Present: len(names) - len(missing), Missing: a.missingRuleSets(s, missing)}
	for _, n := range names {
		if fi, err := os.Stat(filepath.Join(dir, n+".srs")); err == nil && config.HasRuleSet(dir, n) {
			if t := fi.ModTime().Unix(); t > st.UpdatedAt {
				st.UpdatedAt = t
			}
		}
	}
	return st
}
