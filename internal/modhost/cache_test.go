package modhost

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// A module's reader is loaded where what was kept of it is cut short.
func TestAReaderIsLoadedWithoutItsCache(t *testing.T) {
	m, dir := module(t, "taps", ".taps"), t.TempDir()
	r, err := Open(context.Background(), m, Options{CacheDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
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
	if r, err = Open(context.Background(), m, Options{CacheDir: dir}); err != nil {
		t.Fatalf("with a cache cut short: %v", err)
	}
	r.Close()
}
