package glicolvm

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// The cache is only a saving of time: Glicol starts where what it kept is
// cut short, and where nothing can be kept.
func TestGlicolStartsWithoutItsCache(t *testing.T) {
	start := func(what, dir string) {
		t.Helper()
		vm, err := New(t.Context(), Options{SampleRate: 48000, BPM: 120, Seed: 42, CacheDir: dir})
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		vm.Close()
	}
	dir := t.TempDir()
	start("an empty cache", dir)
	kept := 0
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			kept++
			os.Truncate(p, 100)
		}
		return nil
	})
	if kept == 0 {
		t.Fatal("nothing was kept, so nothing was tried")
	}
	start("a cache cut short", dir)

	if os.Getuid() == 0 {
		t.Skip("the superuser can write anywhere")
	}
	shut := t.TempDir()
	start("to find the folder's name", shut)
	filepath.WalkDir(shut, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			os.Remove(p)
		}
		return nil
	})
	filepath.WalkDir(shut, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != shut {
			os.Chmod(p, 0o555)
			t.Cleanup(func() { os.Chmod(p, 0o755) })
		}
		return nil
	})
	start("a cache nothing can be written to", shut)
}
