package store

import (
	"os"
	"path/filepath"
	"testing"
)

// A new installation starts with the two-colour theme; one that already has
// settings keeps what it had, also when its file never named the style.
func TestThemeStyleOfNewAndOldInstallations(t *testing.T) {
	fresh, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := fresh.Settings().ThemeStyle; got != "duo" {
		t.Errorf("new installation: style %q, want duo", got)
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"theme":"dark","accentColor":"#1370F3"}`), 0o644)
	old, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := old.Settings().ThemeStyle; got != "" {
		t.Errorf("existing installation: style %q, want one colour", got)
	}
}
