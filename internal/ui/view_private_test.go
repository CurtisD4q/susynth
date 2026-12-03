package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// The socket folder must be this user's own and closed to others: a
// viewer's keys reach the editor.
func TestSocketFolderMustBePrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "s")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := privateDir(dir); err != nil {
		t.Fatalf("a private folder: %v", err)
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if privateDir(dir) == nil {
		t.Error("a folder anyone can write to was accepted")
	}
	if _, err := dialView(dir, 0, ""); err != errNoSusynth {
		t.Errorf("dialled into an open folder: %v", err)
	}
	link := filepath.Join(t.TempDir(), "l")
	if err := os.Symlink(dir, link); err == nil && privateDir(link) == nil {
		t.Error("a link was accepted")
	}
	if privateDir(filepath.Join(dir, "none")) == nil {
		t.Error("a missing folder was accepted")
	}
}
