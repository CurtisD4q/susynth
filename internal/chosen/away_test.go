package chosen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/modengine"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/modules"
)

// A module taken away while susynth runs goes on reading sets: its reader
// is held in memory. A file of it that was not needed until then (what runs
// a set's JavaScript, the other engine) is not there, which is said with
// what brings it back; and with the module added again it is used.
func TestAModuleTakenAwayWhileSusynthRuns(t *testing.T) {
	src, err := modtest.Glicol.Source()
	if err != nil {
		t.Fatal(err)
	}
	Start = 10 * time.Minute
	defer func() { Start = 0 }()
	dir := t.TempDir()
	m, err := modules.Add(dir, src, false)
	if err != nil {
		t.Fatal(err)
	}
	run, err := FromModule(dir, filepath.Join(os.TempDir(), "susynth-test-cache"))
	if err != nil {
		t.Fatal(err)
	}
	if err := modules.Remove(dir, Name); err != nil {
		t.Fatal(err)
	}

	if got := run.Reader().Read("a: sin 440\nb: saw 110\n"); len(got.Parts) != 2 {
		t.Errorf("a set never seen before is read as %+v", got)
	}
	const js = "a: sin ##220+220#\n"
	const away = "the glicol module has been taken away since susynth started (susynth modules add FOLDER brings it back)"
	code, said, _, _ := run.Expand(js, nil)
	if code != js || len(said) != 1 || !said[0].Warn || !strings.Contains(said[0].Text, away) {
		t.Errorf("a set with JavaScript is made %q, and it says %+v", code, said)
	}
	if _, err := modengine.Load(m, "engine-0-13-5"); err == nil || err.Error() != away {
		t.Errorf("an engine not used before: %v", err)
	}

	if _, err := modules.Add(dir, src, false); err != nil {
		t.Fatal(err)
	}
	if code, said, _, _ := run.Expand(js, nil); code != "a: sin 440\n" {
		t.Errorf("added again, a set with JavaScript is made %q, and it says %+v", code, said)
	}
}
