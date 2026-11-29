package store

import (
	"slices"
	"testing"

	"nextbox/internal/geo"
)

func TestMigrateTestURL(t *testing.T) {
	cases := map[string]string{
		geo.GoogleTestURL:                        geo.DefaultTestURL, // the old default moves
		"":                                       geo.DefaultTestURL,
		"https://cp.cloudflare.com/generate_204": "https://cp.cloudflare.com/generate_204", // chosen: stays
		"http://example.com/ok":                  "http://example.com/ok",
	}
	for from, want := range cases {
		s := Settings{TestURL: from}
		s.Normalize()
		if s.TestURL != want || s.TestURLScheme != TestURLScheme {
			t.Errorf("%q: got %q (scheme %d), want %q", from, s.TestURL, s.TestURLScheme, want)
		}
	}
	// once migrated, Google chosen again sticks
	s := Settings{TestURL: geo.GoogleTestURL, TestURLScheme: TestURLScheme}
	s.Normalize()
	if s.TestURL != geo.GoogleTestURL {
		t.Errorf("a chosen Google test URL was changed to %q", s.TestURL)
	}
	if d := DefaultSettings(); d.TestURL != geo.DefaultTestURL || d.TestURLScheme != TestURLScheme {
		t.Errorf("defaults: %q %d", d.TestURL, d.TestURLScheme)
	}
}

// The tray menu parts added later are shown also in a list chosen before.
func TestMigrateTray(t *testing.T) {
	s := Settings{TrayItems: []string{"mode"}}
	s.Normalize()
	if !slices.Equal(s.TrayItems, []string{"mode", "speed", "traffic", "restart"}) || s.TrayScheme != TrayScheme {
		t.Fatalf("got %v (scheme %d)", s.TrayItems, s.TrayScheme)
	}
	// hidden again afterwards: stays hidden
	s.TrayItems = []string{"mode"}
	s.Normalize()
	if !slices.Equal(s.TrayItems, []string{"mode"}) {
		t.Fatalf("a part hidden after the migration came back: %v", s.TrayItems)
	}
	// nil means all parts
	n := Settings{}
	n.Normalize()
	if n.TrayItems != nil {
		t.Fatalf("all parts should stay nil, got %v", n.TrayItems)
	}
}
