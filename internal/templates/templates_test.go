package templates

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
)

func TestInstallAddsAndLeavesAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sets")
	sets := []lang.Entry{{Name: "template-a.taps", Example: "# a\nlead: 60\n"}, {Name: "template-b.taps", Example: "# b\nkick!: x\n"}}
	added, err := Install(dir, sets)
	if err != nil || len(added) != 2 {
		t.Fatalf("added %v, %v", added, err)
	}
	for i, n := range added {
		if b, err := os.ReadFile(filepath.Join(dir, n)); err != nil || string(b) != sets[i].Example {
			t.Errorf("%s: %q, %v", n, b, err)
		}
	}
	// one changed and one deleted stay as the person left them
	mine := filepath.Join(dir, added[0])
	os.WriteFile(mine, []byte("o: sin 440"), 0o644)
	again, err := Install(dir, sets)
	if err != nil || len(again) != 0 {
		t.Fatalf("a second time: %v, %v", again, err)
	}
	if b, _ := os.ReadFile(mine); string(b) != "o: sin 440" {
		t.Error("a changed template was written over")
	}
}

// A set whose name would leave the sets folder, or is no file's name, is
// not written, and nothing is put outside the folder.
func TestInstallWritesOnlyPlainFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sets")
	for _, name := range []string{"../out.taps", "a/b.taps", "", ".hidden", "with space.taps", "..", "x\x00.taps"} {
		if added, err := Install(dir, []lang.Entry{{Name: name, Example: "x"}}); err == nil || len(added) != 0 {
			t.Errorf("%q was added: %v", name, added)
		}
	}
	if ents, _ := os.ReadDir(root); len(ents) != 1 {
		t.Errorf("the folder above has %d things in it", len(ents))
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Errorf("the sets folder has %d files", len(ents))
	}
	if _, err := Install(dir, []lang.Entry{{Name: "big.taps", Example: string(make([]byte, MaxSize+1))}}); err == nil {
		t.Error("a set larger than a set is was added")
	}
}
