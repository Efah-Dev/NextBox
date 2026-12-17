package app

import (
	"reflect"
	"slices"
	"testing"

	"nextbox/internal/store"
)

// Every setting says whether a running core depends on it: an unlisted one
// would restart the core, and drop every connection, when it is saved.
func TestSettingsAreClassified(t *testing.T) {
	typ := reflect.TypeOf(store.Settings{})
	fields := map[string]bool{}
	for i := 0; i < typ.NumField(); i++ {
		name := typ.Field(i).Name
		fields[name] = true
		ui, core := slices.Contains(uiOnlySettings, name), slices.Contains(coreSettingFields, name)
		if ui == core {
			t.Errorf("Settings.%s: list it in uiOnlySettings or in coreSettingFields (one of them)", name)
		}
	}
	for _, name := range append(slices.Clone(uiOnlySettings), coreSettingFields...) {
		if !fields[name] {
			t.Errorf("%s is not a field of store.Settings", name)
		}
	}
}

// Appearance and tray choices leave a running core alone; what the core is
// configured with does not.
func TestCoreSettings(t *testing.T) {
	base := store.DefaultSettings()
	same := func(change func(*store.Settings)) bool {
		s := base
		change(&s)
		return sameJSON(coreSettings(base), coreSettings(s))
	}
	if !same(func(s *store.Settings) { s.ThemeStyle, s.AccentColor2 = "duo", "#6ea8fe" }) {
		t.Error("a second theme colour would restart the core")
	}
	if !same(func(s *store.Settings) { s.TrayNodesFolded = true }) {
		t.Error("folding the tray's node list would restart the core")
	}
	if !same(func(s *store.Settings) { s.UpdateIgnored = "9.9.9" }) {
		t.Error("skipping a version would restart the core")
	}
	if same(func(s *store.Settings) { s.MixedPort++ }) {
		t.Error("a new port must restart the core")
	}
	if same(func(s *store.Settings) { s.TunEnabled = !s.TunEnabled }) {
		t.Error("TUN mode must restart the core")
	}
}
