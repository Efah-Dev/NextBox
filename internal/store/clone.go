package store

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"nextbox/internal/i18n"
)

// Clone is a copy of the settings that shares nothing with s: its rules,
// scenes, schemes (each with its table) and every other list are its own.
//
// The store hands out and takes in such copies only. A plain copy of the
// struct shares the lists' arrays: Settings.UseScheme on a copy somebody
// never saved then emptied the table of a scheme inside the store, and the
// next save of anything wrote that down.
func (s Settings) Clone() Settings {
	c := s
	c.RecentColors = slices.Clone(s.RecentColors)
	c.Rules = copyRules(s.Rules)
	c.Scenes = copyScenes(s.Scenes)
	c.Schemes = slices.Clone(s.Schemes)
	for i := range c.Schemes {
		c.Schemes[i].Rules = copyRules(c.Schemes[i].Rules)
		c.Schemes[i].Scenes = copyScenes(c.Schemes[i].Scenes)
	}
	c.DNSOverrides = slices.Clone(s.DNSOverrides)
	for i := range c.DNSOverrides {
		c.DNSOverrides[i].Domains = slices.Clone(c.DNSOverrides[i].Domains)
		c.DNSOverrides[i].IPs = slices.Clone(c.DNSOverrides[i].IPs)
	}
	c.Hotkeys = maps.Clone(s.Hotkeys)
	c.TrayItems = slices.Clone(s.TrayItems)
	c.TrayHiddenGroups = slices.Clone(s.TrayHiddenGroups)
	return c
}

// copyRules is cloneRules that keeps a list that is nil nil (the two are
// written differently to the settings file).
func copyRules(in []Rule) []Rule {
	if in == nil {
		return nil
	}
	return cloneRules(in)
}

func copyScenes(in []Scene) []Scene {
	out := slices.Clone(in)
	for i := range out {
		out[i].Only = slices.Clone(out[i].Only)
	}
	return out
}

// Snapshot is the node list and the settings as they were at one moment
// (Store.Snapshot), to put back when something made of several steps, such
// as taking a backup in, fails after the first.
type Snapshot struct {
	data     []byte
	settings Settings
}

// Snapshot takes one.
func (s *Store) Snapshot() (*Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.locked {
		return nil, errors.New(i18n.T("配置已锁定"))
	}
	b, err := json.Marshal(&s.data)
	if err != nil {
		return nil, err
	}
	return &Snapshot{data: b, settings: s.settings.Clone()}, nil
}

// Restore puts a snapshot back, in memory and on disk. Memory is what the
// snapshot holds afterwards whatever it returns: an error says that a file
// could not be written, and the next save writes it.
func (s *Store) Restore(snap *Snapshot) error {
	var d data
	if err := json.Unmarshal(snap.data, &d); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locked {
		return errors.New(i18n.T("配置已锁定"))
	}
	s.data = d
	s.settings = snap.settings.Clone()
	// The snapshot is what a later save that fails goes back to, also when
	// it cannot be written now: left at what is on the disk (the list the
	// snapshot was taken to undo), such a save would bring that list back.
	s.good = snap.data
	err := s.writeDataLocked()
	if serr := s.saveSettingsLocked(); err == nil {
		err = serr
	}
	return err
}
