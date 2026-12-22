package store

import (
	"os"
	"path/filepath"
	"testing"
)

// The page GitHub shows a file on is not the file: its address becomes the
// address the file is downloaded from.
func TestFileURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/owner/repo/blob/main/rule/ads.list":            "https://raw.githubusercontent.com/owner/repo/main/rule/ads.list",
		"https://github.com/owner/repo/blob/main/ads.srs?raw=true":         "https://raw.githubusercontent.com/owner/repo/main/ads.srs",
		"https://github.com/owner/repo/blob/main/ads.yaml#L10":             "https://raw.githubusercontent.com/owner/repo/main/ads.yaml",
		"http://www.GitHub.com/owner/repo/blob/v1.2/a%20b/ads.json":        "https://raw.githubusercontent.com/owner/repo/v1.2/a%20b/ads.json",
		"https://github.com/owner/repo/blob/0123abcd/ads.srs":              "https://raw.githubusercontent.com/owner/repo/0123abcd/ads.srs",
		"https://github.com/owner/repo/raw/main/ads.srs":                   "https://github.com/owner/repo/raw/main/ads.srs",
		"https://github.com/owner/repo/blob/main":                          "https://github.com/owner/repo/blob/main",
		"https://github.com/owner/repo":                                    "https://github.com/owner/repo",
		"https://raw.githubusercontent.com/owner/repo/main/ads.srs":        "https://raw.githubusercontent.com/owner/repo/main/ads.srs",
		"https://example.com/owner/repo/blob/main/ads.srs":                 "https://example.com/owner/repo/blob/main/ads.srs",
		"https://github.com/owner/repo/releases/download/v1/ads.srs":       "https://github.com/owner/repo/releases/download/v1/ads.srs",
		"https://cdn.jsdelivr.net/gh/owner/repo@main/blob/x/y/z/ads.srs":   "https://cdn.jsdelivr.net/gh/owner/repo@main/blob/x/y/z/ads.srs",
		"https://github.com/owner/repo/blob/main/dir/../blob/ads.srs?x=1#": "https://raw.githubusercontent.com/owner/repo/main/dir/../blob/ads.srs",
	} {
		if got := FileURL(in); got != want {
			t.Errorf("FileURL(%s)\n got %s\nwant %s", in, got, want)
		}
	}
	if got := NormalizeValue(KindURL, "  https://github.com/owner/repo/blob/main/ads.list "); got != "https://raw.githubusercontent.com/owner/repo/main/ads.list" {
		t.Errorf("a rule-set address is not normalised to its file: %s", got)
	}
	if got := NormalizeValue(KindURL, "ftp://github.com/owner/repo/blob/main/ads.list"); got != "" {
		t.Errorf("not an address to download from: %s", got)
	}
}

// Addresses of pages that are in the settings already are the addresses of
// their files once the settings are read, and stay so when saved.
func TestStoredPageAddresses(t *testing.T) {
	dir := t.TempDir()
	old := `{"routeMode":"rule","rules":[{"kind":"set","name":"ads","target":"block","values":[],
"items":[{"kind":"url","values":["https://github.com/owner/repo/blob/main/ads.list","https://example.com/ok.srs"]},{"kind":"suffix","values":["a.example"]}]}]}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	urls := func(s *Store) []string {
		for _, r := range s.Settings().Rules {
			if r.IsSet() {
				for _, it := range r.Items {
					if it.Kind == KindURL {
						return it.Values
					}
				}
			}
		}
		return nil
	}
	want := []string{"https://raw.githubusercontent.com/owner/repo/main/ads.list", "https://example.com/ok.srs"}
	s := open(t, dir)
	if got := urls(s); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("read: %v", got)
	}
	if err := s.SaveSettings(s.Settings()); err != nil {
		t.Fatal(err)
	}
	if got := urls(open(t, dir)); len(got) != 2 || got[0] != want[0] {
		t.Errorf("saved and read again: %v", got)
	}
}
