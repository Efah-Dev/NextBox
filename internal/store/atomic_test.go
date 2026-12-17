package store

import (
	"os"
	"path/filepath"
	"testing"
)

// A failed write must leave the file that was there, and no temporary file.
func TestWriteFileAtomicKeepsOldOnFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profiles.json")
	if err := writeFileAtomic(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	// a directory in the temporary file's place makes the write fail
	if err := os.Mkdir(path+".tmp", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(path, []byte("new")); err == nil {
		t.Fatal("want an error")
	}
	os.Remove(path + ".tmp")
	if b, _ := os.ReadFile(path); string(b) != "old" {
		t.Fatalf("file = %q, want the old content", b)
	}
	if err := writeFileAtomic(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Fatalf("file = %q, want the new content", b)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("the temporary file was left behind")
	}
}
