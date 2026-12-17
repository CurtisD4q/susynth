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

// bench -chains plays copies of a chain, each with its own name, and
// measures them; a chain with no N in it, or a set beside it, is refused.
func TestBenchChains(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUSYNTH_GLICOL_CACHE", dir)
	if got := copies("cN: sin 220", 3); got != "c1: sin 220\nc2: sin 220\nc3: sin 220\n" {
		t.Errorf("copies: %q", got)
	}
	one, err := chainsLoad(dir, benchChains[0].code, 1, 1, 1)
	if err != nil || one <= 0 {
		t.Fatalf("one chain: load %v, %v", one, err)
	}
	// shared among engines: more chains than one engine is given
	if shared, err := chainsLoad(dir, benchChains[0].code, 60, 3, 1); err != nil || shared <= 0 {
		t.Fatalf("60 chains on 3 cores: load %v, %v", shared, err)
	}
	if _, err := chainsLoad(dir, "cN: nosuch 1", 1, 1, 1); err == nil {
		t.Error("a chain Glicol refuses was measured")
	}
	if code := bench([]string{"-chain", "c: sin 220"}); code != 2 {
		t.Errorf("a chain with no N: %d", code)
	}
	if code := bench([]string{"-chains", "set.glicol"}); code != 2 {
		t.Errorf("-chains with a set: %d", code)
	}
}
