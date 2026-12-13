package source

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDelegatedSnapshotScope(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pods.json")
	if err := os.WriteFile(path, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".", path, "../" + filepath.Base(dir) + "/pods.json"} {
		if data, err := ReadSnapshot(dir, name); err == nil || data != "" {
			t.Fatal("accepted out-of-scope input")
		}
	}
	if err := os.Symlink("pods.json", filepath.Join(dir, "events.json")); err != nil {
		t.Skip("cannot create symlinks")
	}
	if data, err := ReadSnapshot(dir, "events.json"); err == nil || data != "" {
		t.Fatal("followed a link to a different check")
	}
}
