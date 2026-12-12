package main

import (
	"os"
	"path/filepath"
	"testing"
)

// bench runs a set, samples and all, and says how it went; bad flags and
// code Glicol refuses are said too.
func TestBench(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUSYNTH_GLICOL_CACHE", dir)
	set := filepath.Join(dir, "b.glicol")
	if err := os.WriteFile(set, []byte("// bpm 120\nkick: seq 60 _ 60 _ >> sp \\808bd >> mul 0.5\nlead: saw 220 >> mul 0.1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := bench([]string{"-seconds", "2", set}); code != 0 {
		t.Fatalf("bench gave %d", code)
	}
	if code := bench([]string{"-seconds", "0.5", set}); code != 2 {
		t.Errorf("half a second is too short to measure: %d", code)
	}
	if err := os.WriteFile(set, []byte("lead: saw 220 >> nosuch 1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := bench([]string{"-seconds", "2", set}); code != 1 {
		t.Errorf("refused code: %d", code)
	}
}
