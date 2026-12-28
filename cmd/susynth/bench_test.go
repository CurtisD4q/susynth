package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// bench runs a set, samples and all, and says how it went; bad flags and
// code Glicol refuses are said too.
func TestBench(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUSYNTH_CACHE", dir)
	set := filepath.Join(dir, "b.glicol")
	if err := os.WriteFile(set, []byte("// bpm 120\nkick: seq 60 _ 60 _ >> sp \\test_kick >> mul 0.5\nlead: saw 220 >> mul 0.1"), 0o644); err != nil {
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
	t.Setenv("SUSYNTH_CACHE", dir)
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

// render -raw and warm run the engine of the sets' language, as bench
// does: raw writes what the engine alone gives, and warm leaves the
// engine compiled in the cache.
func TestRawAndWarmRunTheLanguagesEngine(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUSYNTH_CACHE", dir)
	if code := warm(nil); code != 0 {
		t.Fatalf("warm gave %d", code)
	}
	if kept, _ := filepath.Glob(filepath.Join(dir, "*")); len(kept) == 0 {
		t.Error("warm kept nothing")
	}
	out := filepath.Join(dir, "raw.wav")
	if code := renderRaw("b.glicol", "// bpm 90\no: sin 440 >> mul 0.5", out, 1); code != 0 {
		t.Fatalf("render -raw gave %d", code)
	}
	b, err := os.ReadFile(out)
	if err != nil || len(b) < 48000 || !slices.ContainsFunc(b[1000:], func(x byte) bool { return x != 0 }) {
		t.Errorf("render -raw wrote %d bytes, or silence: %v", len(b), err)
	}
	refused := filepath.Join(dir, "refused.wav")
	if code := renderRaw("b.glicol", "o: sin 440 >> nosuch 1", refused, 1); code != 1 {
		t.Errorf("refused code: %d", code)
	}
	if _, err := os.Stat(refused); err == nil {
		t.Error("code that was refused left a file")
	}
}
