package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/chosen"
)

// Saving a set replaces it whole and leaves no temporary file behind, and a
// save that fails leaves the old set as it was.
func TestSaveSetReplacesSafely(t *testing.T) {
	data := t.TempDir()
	t.Setenv("SUSYNTH_DATA", data)
	t.Setenv("SUSYNTH_CONFIG", t.TempDir())
	a := testApp()
	a.saveSet("groove")
	p, err := setPath("groove", chosen.Ending)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != a.ed.Text() || a.dirty {
		t.Fatalf("saved %q dirty=%v status %q", b, a.dirty, a.status)
	}
	a.ed = newEditor("play 72\n")
	a.dirty = true
	a.saveSet("groove")
	if b, _ := os.ReadFile(p); string(b) != "play 72\n" {
		t.Fatalf("second save wrote %q", b)
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temporary file left: %s", e.Name())
		}
	}
	// A folder where the set should be: the save fails, says so, and the
	// work stays unsaved.
	q, _ := setPath("blocked", chosen.Ending)
	if err := os.MkdirAll(q, 0o755); err != nil {
		t.Fatal(err)
	}
	a.dirty = true
	a.saveSet("blocked")
	if !a.dirty || !a.statusErr || !strings.Contains(a.status, "save failed") {
		t.Fatalf("failed save: dirty=%v status %q", a.dirty, a.status)
	}
}
