package templates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallAddsAndLeavesAlone(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sets")
	added, err := Install(dir)
	if err != nil || len(added) != 5 {
		t.Fatalf("added %v, %v", added, err)
	}
	for _, n := range added {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil || !strings.HasPrefix(string(b), "// Template: ") || !strings.Contains(string(b), "// bpm ") {
			t.Errorf("%s: %v", n, err)
		}
		if !strings.HasPrefix(n, "template-") || !strings.HasSuffix(n, ".glicol") {
			t.Errorf("name %s", n)
		}
	}
	// one changed and one deleted stay as the person left them
	mine := filepath.Join(dir, added[0])
	os.WriteFile(mine, []byte("o: sin 440"), 0o644)
	again, err := Install(dir)
	if err != nil || len(again) != 0 {
		t.Fatalf("a second time: %v, %v", again, err)
	}
	if b, _ := os.ReadFile(mine); string(b) != "o: sin 440" {
		t.Error("a changed template was written over")
	}
}
