package config

// What the settings ask for by name and is not there: rule-sets that cannot
// be used, said in words for the user, and names of site categories and IP
// regions that do not exist.

import (
	"fmt"
	"net/url"
	"path"
	"strings"

	"nextbox/internal/i18n"
	"nextbox/internal/ruleset"
	"nextbox/internal/store"
)

// MissingRuleSet is a rule-set the settings ask for that cannot be used, in
// words for the user.
type MissingRuleSet struct {
	// Name is what the user knows it by: the name of the rule set or rule
	// that uses it, else the category ("netflix") or, for one from an
	// address, the file the address names.
	Name   string `json:"name"`
	Tag    string `json:"tag"`    // "geosite-netflix", "url-1a2b3c4d5e6f"
	Reason string `json:"reason"` // why, in a few words
}

// NameRuleSets says for each rule-set tag of missing who uses it and why it
// is not there. why gives the reason known from trying to download it, by
// tag (it may be nil); without one the reason is read from what is known: a
// category that does not exist (ruleset.Known), or a file that was not
// downloaded.
func NameRuleSets(s store.Settings, missing []string, why map[string]string) []MissingRuleSet {
	out := []MissingRuleSet{}
	if len(missing) == 0 {
		return out
	}
	urls := URLRuleSets(s)
	named := map[string]string{} // tag → the name of the first rule that uses it
	for _, e := range Entries(s) {
		if e.Source == "ads" {
			for _, tag := range e.sets {
				named[tag] = i18n.T("屏蔽广告")
			}
		}
		if e.Source != "rule" || e.Index < 0 || e.Index >= len(s.Rules) {
			continue
		}
		if name := strings.TrimSpace(s.Rules[e.Index].Name); name != "" {
			for _, tag := range e.sets {
				if _, ok := named[tag]; !ok {
					named[tag] = name
				}
			}
		}
	}
	for _, tag := range missing {
		m := MissingRuleSet{Name: named[tag], Tag: tag, Reason: why[tag]}
		isURL := IsURLRuleSet(tag)
		if m.Name == "" {
			switch {
			case isURL:
				m.Name = path.Base(strings.TrimRight(urls[tag], "/"))
				if u, err := url.Parse(urls[tag]); err == nil && u.Path != "" {
					m.Name = path.Base(u.Path)
				}
			default:
				m.Name = strings.TrimPrefix(strings.TrimPrefix(tag, "geosite-"), "geoip-")
			}
		}
		if m.Reason == "" {
			switch {
			case !ruleset.Known(tag) && strings.HasPrefix(tag, "geoip-"):
				m.Reason = i18n.T("没有这个 IP 归属地")
			case !ruleset.Known(tag):
				m.Reason = i18n.T("没有这个网站分类")
			case isURL:
				m.Reason = i18n.T("还没有下载到可用的规则文件")
			default:
				m.Reason = i18n.T("还没有下载到")
			}
		}
		out = append(out, m)
	}
	return out
}

// CheckRuleNames refuses settings whose rules name a site category or an IP
// region that does not exist (a typing mistake matches nothing, and nothing
// says so). Names that were in the settings before (old) are let through:
// data saved before there was a catalogue must still be saved again.
func CheckRuleNames(old, next store.Settings) error {
	had := map[string]bool{}
	each := func(s store.Settings, visit func(kind, value string) error) error {
		for _, r := range s.Rules {
			if r.IsSet() {
				for _, it := range r.Items {
					for _, v := range it.Values {
						if err := visit(it.Kind, v); err != nil {
							return err
						}
					}
				}
				continue
			}
			for _, v := range r.Values {
				if err := visit(r.Kind, v); err != nil {
					return err
				}
			}
		}
		return nil
	}
	each(old, func(kind, value string) error {
		had[kind+":"+store.NormalizeValue(kind, value)] = true
		return nil
	})
	return each(next, func(kind, value string) error {
		if kind != "geosite" && kind != "geoip" {
			return nil
		}
		value = store.NormalizeValue(kind, value)
		if value == "" || had[kind+":"+value] || ruleset.Known(kind+"-"+value) {
			return nil
		}
		if kind == "geoip" {
			return fmt.Errorf(i18n.T("没有「%s」这个 IP 归属地"), value)
		}
		return fmt.Errorf(i18n.T("没有「%s」这个网站分类"), value)
	})
}
