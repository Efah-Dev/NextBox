package app

import (
	"os"
	"path/filepath"

	"nextbox/internal/config"
)

// RuleSetStatus is what the settings page says about the rule-sets: how many
// the current settings need, how many of those are there, and when the
// newest of them was written (unix seconds, 0 when none is on disk).
type RuleSetStatus struct {
	Needed    int   `json:"needed"`
	Present   int   `json:"present"`
	UpdatedAt int64 `json:"updatedAt"`
}

// RuleSetStatus looks at the rule-sets the current settings use.
func (a *App) RuleSetStatus() RuleSetStatus {
	names := config.RequiredRuleSets(a.store.Settings())
	dir := a.ruleSetDir()
	st := RuleSetStatus{Needed: len(names)}
	st.Present = len(names) - len(config.MissingRuleSets(dir, names))
	for _, n := range names {
		if fi, err := os.Stat(filepath.Join(dir, n+".srs")); err == nil {
			if t := fi.ModTime().Unix(); t > st.UpdatedAt {
				st.UpdatedAt = t
			}
		}
	}
	return st
}
