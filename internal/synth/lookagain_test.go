package synth

import (
	"os"
	"path/filepath"
	"testing"
)

// A file put in the samples folder after it was read is found by its name when
// it is looked for, a bank's new file too, and what was read stays as it was.
func TestASampleIsLookedForAgain(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { LoadSamples(filepath.Join(dir, "none")) })
	put := func(rel string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, testWAV(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("old.wav")
	put("kit/a.wav")
	if _, n, err := LoadSamples(dir); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	old, _ := GlicolSample("old")
	put("My Snap-1.wav")
	put("kit/b.wav")
	put("other.wav")
	for _, name := range []string{"my_snap_1", "kit_1", "nowhere", "../old"} {
		if sm, err := GlicolSample(name); sm != nil || err != nil {
			t.Fatalf("%s is there before it is looked for (%v)", name, err)
		}
		LookAgain(name)
		sm, err := GlicolSample(name)
		if there := name == "my_snap_1" || name == "kit_1"; there != (sm != nil) || err != nil {
			t.Errorf("%s, looked for: %v, %v", name, sm != nil, err)
		}
	}
	if sm, _ := GlicolSample("other"); sm != nil {
		t.Error("the whole folder was read for one name")
	}
	if sm, _ := GlicolSample("old"); sm != old {
		t.Error("what was there was read again")
	}
}
