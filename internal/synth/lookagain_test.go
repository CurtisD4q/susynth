package synth

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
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

// The folder is looked at as a set is run: a file that was put in it, or in one of its folders, is there, one that was
// replaced is the new one, though it is as long as the old, and one that was taken out is gone. What
// did not change is as it was, with its sound in memory; and where nothing did, no file is read.
func TestTheFolderAsASetIsRun(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { LoadSamples(filepath.Join(dir, "none")) })
	hour := time.Now().Add(-time.Hour)
	put := func(rel string, last byte) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		b := testWAV()
		b[len(b)-1] = last
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// settled has it be an hour since anything came to the folders
	settled := func() {
		os.Chtimes(filepath.Join(dir, "kit"), hour, hour)
		os.Chtimes(dir, hour, hour)
	}
	put("old.wav", 1)
	put("kit/a.wav", 1)
	settled()
	if _, n, err := LoadSamples(dir); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	old := lookupSample("old", 0) // read
	was := reg.banks["old"]
	if LookAtFolder(); reg.banks["old"] != was {
		t.Error("nothing has changed, and the folder is read again")
	}

	put("new.wav", 1)
	put("kit/b.wav", 1)
	LookAtFolder()
	if findSample("new", 0) == nil || len(reg.banks["kit"].Samples) != 2 {
		t.Errorf("what was put there is not: %v", SampleNames())
	}
	if s := findSample("old", 0); s != old || s.Data == nil {
		t.Error("what has not changed is read anew")
	}
	put("sooner.wav", 1) // in the same moment
	if LookAtFolder(); findSample("sooner", 0) == nil {
		t.Error("a file that came just after the folder was read is not found")
	}

	settled()
	LookAtFolder()
	put("old.wav", 64) // written over: its folder knows nothing of it
	settled()
	LookAtFolder()
	if s := lookupSample("old", 0); s == nil || s == old || s.Data[len(s.Data)-1] == old.Data[len(old.Data)-1] {
		t.Error("a file that was replaced is the old one yet")
	}
	os.Remove(filepath.Join(dir, "new.wav"))
	os.RemoveAll(filepath.Join(dir, "kit"))
	if LookAtFolder(); findSample("new", 0) != nil || findSample("kit", 0) != nil {
		t.Errorf("what was taken out is there yet: %v", SampleNames())
	}
}

// Two thousand samples in a hundred folders are looked at 200 times in a moment, where nothing changed.
func TestLookingAtTheFolderIsCheap(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() { LoadSamples(filepath.Join(dir, "none")) })
	hour := time.Now().Add(-time.Hour)
	for i := range 100 {
		bank := filepath.Join(dir, fmt.Sprintf("bank%d", i))
		os.Mkdir(bank, 0o755)
		for j := range 20 {
			os.WriteFile(filepath.Join(bank, fmt.Sprintf("%d.wav", j)), testWAV(), 0o644)
		}
		os.Chtimes(bank, hour, hour)
	}
	os.Chtimes(dir, hour, hour)
	if _, n, err := LoadSamples(dir); n != 2000 || err != nil {
		t.Fatal(n, err)
	}
	was, began := reg.banks["bank7"], time.Now()
	for range 200 {
		LookAtFolder()
	}
	took := time.Since(began)
	t.Logf("200 looks take %v", took)
	if reg.banks["bank7"] != was || took > 5*time.Second { // a slow computer with others at work has the time too
		t.Errorf("200 looks take %v, or read the folder", took)
	}
}
