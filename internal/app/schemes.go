package app

// Routing schemes (分流方案, 3.1): see store/schemes.go. The interface edits
// the table in use through SaveSettings as before; the list of schemes is
// only changed here.

import (
	"errors"
	"fmt"
	"slices"

	"nextbox/internal/i18n"
	"nextbox/internal/store"
)

// groupNames are the names of the groups by ID (a subscription's scheme is
// called as the subscription is).
func (a *App) groupNames() map[int64]string {
	names := map[int64]string{}
	for _, g := range a.store.Groups() {
		names[g.ID] = g.Name
	}
	return names
}

// SchemesInfo is the list of schemes and what the page offers with it.
type SchemesInfo struct {
	List []store.SchemeInfo `json:"list"`
	// Mixed: how many subscriptions have rules in a table that is not their
	// own scheme (put there before 3.1); SplitSchemes moves them out.
	Mixed int `json:"mixed"`
}

// Schemes lists the routing schemes.
func (a *App) Schemes() SchemesInfo {
	s := a.store.Settings()
	return SchemesInfo{List: s.SchemeList(a.groupNames()), Mixed: len(s.MixedSubRules())}
}

// changeSchemes saves what fn did to the settings; a running core follows
// when the table in use changed (saveSettings sees to that).
func (a *App) changeSchemes(fn func(s *store.Settings) error) error {
	s := a.store.Settings()
	if err := fn(&s); err != nil {
		return err
	}
	return a.saveSettings(s)
}

// UseScheme makes a scheme the one in use; a running core follows at once.
func (a *App) UseScheme(id int64) error {
	return a.changeSchemes(func(s *store.Settings) error {
		if !s.UseScheme(id) {
			return errors.New(i18n.T("方案不存在"))
		}
		a.log(i18n.T("分流方案: ") + s.SchemeName(id, a.groupNames()))
		return nil
	})
}

// AddScheme makes a scheme (a copy of copyOf, or an empty one with copyOf
// below 0), uses it and returns its ID.
func (a *App) AddScheme(name string, copyOf int64) (int64, error) {
	id := int64(-1)
	err := a.changeSchemes(func(s *store.Settings) error {
		if copyOf >= 0 && !s.HasScheme(copyOf) {
			return errors.New(i18n.T("方案不存在"))
		}
		if id = s.AddScheme(name, copyOf); id < 0 {
			return fmt.Errorf(i18n.T("最多 %d 个方案"), store.MaxSchemes)
		}
		s.UseScheme(id)
		return nil
	})
	return id, err
}

// RenameScheme names a scheme of the user's (one of a subscription is
// called as the subscription is).
func (a *App) RenameScheme(id int64, name string) error {
	return a.changeSchemes(func(s *store.Settings) error {
		if !s.RenameScheme(id, name) {
			return errors.New(i18n.T("这个方案不能改名"))
		}
		return nil
	})
}

// DeleteScheme removes a scheme of the user's; the first one stays.
func (a *App) DeleteScheme(id int64) error {
	return a.changeSchemes(func(s *store.Settings) error {
		if !s.DeleteScheme(id) {
			return errors.New(i18n.T("这个方案不能删除"))
		}
		return nil
	})
}

// SplitSchemes moves the rules of subscriptions that an earlier version put
// into one table into a scheme for each subscription, and says what it did.
func (a *App) SplitSchemes() (string, error) {
	made := 0
	err := a.changeSchemes(func(s *store.Settings) error {
		made = s.SplitSubRules(a.groupNames())
		return nil
	})
	if err != nil {
		return "", err
	}
	if made == 0 {
		return i18n.T("没有需要拆分的订阅规则"), nil
	}
	msg := fmt.Sprintf(i18n.T("已拆出 %d 个方案，当前方案里不再有订阅的规则"), made)
	a.log(msg)
	return msg, nil
}

// dropSubScheme takes the rules and the scheme of a subscription that is
// gone out of the routing; it says so when the scheme stayed as the user's.
func (a *App) dropSubScheme(g store.Group) string {
	kept := ""
	a.changeSchemes(func(s *store.Settings) error {
		name := s.SchemeName(s.SubScheme(g.ID), map[int64]string{g.ID: g.Name})
		if s.DropSubScheme(g.ID, g.Name) {
			kept = fmt.Sprintf(i18n.T("方案「%s」里有你自己加的规则，已保留"), name)
		}
		s.DNSOverrides = slices.DeleteFunc(s.DNSOverrides, func(o store.DNSOverride) bool { return o.From == g.ID })
		return nil
	})
	return kept
}
