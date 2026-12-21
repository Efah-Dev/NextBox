package app

import (
	"strings"

	"nextbox/internal/config"
	"nextbox/internal/store"
)

// TidyValues is what TidyRuleValues answers.
type TidyValues struct {
	Values []string `json:"values"` // the values as they will be saved, in order, without repeats
	Bad    []int    `json:"bad"`    // the lines (from 1) nothing could be made of
	// Changed counts the lines that were rewritten (an address cut down to
	// its domain name, a wildcard removed).
	Changed int `json:"changed"`
}

// TidyRuleValues turns the lines of a rule's value box into the values that
// are saved (store.NormalizeValue): for domains, a pasted address gives its
// domain name. The editor shows the result when the box is left.
func (a *App) TidyRuleValues(kind string, lines []string) TidyValues {
	out := TidyValues{Values: []string{}, Bad: []int{}}
	seen := map[string]bool{}
	for i, line := range lines {
		raw := strings.TrimSpace(line)
		if raw == "" {
			continue
		}
		v := store.NormalizeValue(kind, raw)
		if v == "" {
			out.Bad = append(out.Bad, i+1)
			continue
		}
		if v != raw {
			out.Changed++
		}
		if !seen[v] {
			seen[v] = true
			out.Values = append(out.Values, v)
		}
	}
	return out
}

// CheckDNSServer tells why addr cannot be the server of a DNS override
// ("" when it can), before it is saved.
func (a *App) CheckDNSServer(addr string) string {
	if strings.TrimSpace(addr) == "" {
		return ""
	}
	if err := config.CheckDNSServer(addr); err != nil {
		return err.Error()
	}
	return ""
}
