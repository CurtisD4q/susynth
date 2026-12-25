package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A render of a set that does not play leaves the file that was there: it
// may be the last good render of the song.
func TestARenderThatDoesNotPlayLeavesTheOldFile(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "song.wav")
	os.WriteFile(out, []byte("the last good render"), 0o644)
	set := filepath.Join(dir, "song.glicol")
	os.WriteFile(set, []byte("// bpm 120\nlead: seq 60 _ 67 _ >> nosuchnode 3 >> mul 0.2\n"), 0o644)
	if code := render([]string{"-seconds", "1", "-o", out, set}); code != 1 {
		t.Errorf("render of a set with a mistake ends with %d", code)
	}
	if b, err := os.ReadFile(out); string(b) != "the last good render" {
		t.Errorf("the file that was there is %d bytes now (%v)", len(b), err)
	}
	if es, _ := os.ReadDir(dir); len(es) != 2 {
		t.Errorf("something was left beside it: %v", es)
	}
}
