//go:build windows

package service

import (
	"os"
	"path/filepath"
	"testing"
)

// folder makes a folder with the given files.
func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// The digest a service tells covers everything it was installed with: a
// library that is missing or another one makes it another service than the
// one NextBox's folder would install, not only another core.
func TestFilesHash(t *testing.T) {
	full := map[string]string{ExeName: "service", CoreName: "core", "libcronet.dll": "cronet", "wintun.dll": "wintun"}
	with := func(change func(m map[string]string)) string {
		m := map[string]string{}
		for k, v := range full {
			m[k] = v
		}
		change(m)
		return folder(t, m)
	}
	program := folder(t, full)
	installed := FilesHash(with(func(map[string]string) {}))
	if installed == "" || !SameFiles(installed, program) {
		t.Fatalf("the same files: %q and %q", installed, FilesHash(program))
	}
	for what, dir := range map[string]string{
		"without wintun.dll":     with(func(m map[string]string) { delete(m, "wintun.dll") }),
		"without libcronet.dll":  with(func(m map[string]string) { delete(m, "libcronet.dll") }),
		"another wintun.dll":     with(func(m map[string]string) { m["wintun.dll"] = "WINTUN" }),
		"another core":           with(func(m map[string]string) { m[CoreName] = "CORE" }),
		"another service":        with(func(m map[string]string) { m[ExeName] = "SERVICE" }),
		"bytes in the next file": with(func(m map[string]string) { m[CoreName], m["libcronet.dll"] = "corec", "ronet" }),
	} {
		if SameFiles(FilesHash(dir), program) {
			t.Errorf("%s: taken for the same files", what)
		}
	}
	// a file that is no part of the service does not count
	if dir := with(func(m map[string]string) { m["notes.txt"] = "x" }); !SameFiles(FilesHash(dir), program) {
		t.Error("a file of somebody else changed the digest")
	}
	// no core: no digest, and no digest is never the same
	none := with(func(m map[string]string) { delete(m, CoreName) })
	if FilesHash(none) != "" || SameFiles("", none) || SameFiles("", program) {
		t.Errorf("without a core: %q", FilesHash(none))
	}
	// a program folder without the optional libraries and a service without them agree
	slim := map[string]string{ExeName: "service", CoreName: "core"}
	if !SameFiles(FilesHash(folder(t, slim)), folder(t, slim)) {
		t.Error("two folders without the libraries differ")
	}
}
