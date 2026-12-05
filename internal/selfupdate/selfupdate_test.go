package selfupdate

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func writeZip(t *testing.T, path string, files map[string]string) {
	f, _ := os.Create(path)
	w := zip.NewWriter(f)
	for name, body := range files {
		fw, _ := w.Create(name)
		fw.Write([]byte(body))
	}
	w.Close()
	f.Close()
}

func read(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return "<missing>"
	}
	return string(b)
}

// The new files replace the old ones, config is left alone; when the new
// version does not start, the old files come back.
func TestApply(t *testing.T) {
	for _, starts := range []bool{true, false} {
		dir := t.TempDir()
		os.MkdirAll(filepath.Join(dir, "core"), 0o755)
		os.MkdirAll(filepath.Join(dir, "config"), 0o755)
		os.WriteFile(filepath.Join(dir, "NextBox.exe"), []byte("old"), 0o644)
		os.WriteFile(filepath.Join(dir, "core", "sing-box.exe"), []byte("old core"), 0o644)
		os.WriteFile(filepath.Join(dir, "config", "data.json"), []byte("mine"), 0o644)
		os.MkdirAll(Dir(dir), 0o755)
		zipPath := filepath.Join(Dir(dir), "u.zip")
		writeZip(t, zipPath, map[string]string{
			"NextBox-v9.9.9-windows-amd64/NextBox.exe":       "new",
			"NextBox-v9.9.9-windows-amd64/core/sing-box.exe": "new core",
			"NextBox-v9.9.9-windows-amd64/README.md":         "readme",
			"NextBox-v9.9.9-windows-amd64/config/data.json":  "theirs",
		})
		var started []string
		launch := func(exe string, args ...string) (func(), error) {
			started = append(started, args[0])
			if starts && args[0] != "--update-failed" {
				os.WriteFile(StartedMarker(dir), nil, 0o644)
			}
			return func() {}, nil
		}
		err := Apply(zipPath, dir, "1.0.0", func() {}, launch)
		if starts {
			if err != nil || read(t, filepath.Join(dir, "NextBox.exe")) != "new" || read(t, filepath.Join(dir, "core", "sing-box.exe")) != "new core" || read(t, filepath.Join(dir, "README.md")) != "readme" {
				t.Errorf("not replaced: %v", err)
			}
		} else {
			if err == nil || read(t, filepath.Join(dir, "NextBox.exe")) != "old" || read(t, filepath.Join(dir, "core", "sing-box.exe")) != "old core" {
				t.Errorf("not rolled back: %v / %s", err, read(t, filepath.Join(dir, "NextBox.exe")))
			}
			if len(started) != 2 || started[1] != "--update-failed" {
				t.Errorf("launches %v", started)
			}
		}
		if read(t, filepath.Join(dir, "config", "data.json")) != "mine" {
			t.Error("config was touched")
		}
		Cleanup(dir)
		if _, err := os.Stat(Dir(dir)); err == nil {
			t.Error("update folder left behind")
		}
	}
}
