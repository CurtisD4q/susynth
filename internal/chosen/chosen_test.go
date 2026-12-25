package chosen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// The Glicol module the tests are pinned to runs each set whose sound is
// kept, along the whole road from the set as written to the code its
// engines are given. What the road gives is the module's to test; here it
// is that each question has an answer, which is the set's own.
func TestTheModuleMakesEachSetReady(t *testing.T) {
	src, err := modtest.Glicol.Source()
	if err != nil {
		t.Fatal(err)
	}
	Start = 10 * time.Minute
	defer func() { Start = 0 }()
	run, err := FromFolder(src, filepath.Join(os.TempDir(), "susynth-test-cache"))
	if err != nil {
		t.Fatal(err)
	}
	if d := run.Reader().Describe(); d.Name != Name || run.VersionOf("") != d.Version {
		t.Errorf("it is %q, and plays version %q of %q", d.Name, run.VersionOf(""), d.Version)
	}
	if _, ok := lang.As[lang.DrumNamer](run.Reader()); !ok {
		t.Error("it names no drums")
	}
	var files []string
	for _, glob := range []string{"../live/testdata/sound/*.glicol", "../live/testdata/compat/ok/*.glicol", "../../examples/*.glicol"} {
		more, _ := filepath.Glob(glob)
		files = append(files, more...)
	}
	if len(files) < 71 {
		t.Fatalf("%d sets: the library was not found", len(files))
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		code, _, _, _ := run.Expand(string(b), nil)
		p, played, _ := run.Prepare(runner.Asked{Set: string(b), Code: code, BPM: 110, NextBar: 4, Buses: 4},
			func(string) error { return nil },
			func(text string, warn bool) {
				if text == "the set could not be made ready, so it plays as it is written" {
					t.Errorf("%s: %s", filepath.Base(f), text)
				}
			})
		if played == "" || p.Code() == "" || p.Begun(8).At() != 8 {
			t.Errorf("%s: played %q, made ready %q, begun at beat %v", filepath.Base(f), played, p.Code(), p.Begun(8).At())
		}
		if parts, _ := run.Split(played, 3, nil); len(parts) != 3 {
			t.Errorf("%s: among three engines it is %d parts", filepath.Base(f), len(parts))
		}
	}
}

// A folder that is no Glicol module is not taken for one.
func TestAFolderThatIsNoModule(t *testing.T) {
	if _, err := FromFolder(t.TempDir(), ""); err == nil {
		t.Error("an empty folder was taken for the module")
	}
	if _, err := FromModule(t.TempDir(), ""); err == nil {
		t.Error("a modules folder with nothing in it gave the module")
	}
}

// The language is the module that was checked: with a file of it changed,
// there is none, whichever file it is.
func TestAChangedModuleIsNoLanguage(t *testing.T) {
	src, err := modtest.Glicol.Source()
	if err != nil {
		t.Fatal(err)
	}
	m, err := modules.Read(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, changed := range []string{"reader", "expander", "engine"} {
		dir := filepath.Join(t.TempDir(), Name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		names := []string{modules.ManifestFile}
		for _, f := range m.Files {
			names = append(names, f.Name)
		}
		for _, n := range names {
			b, err := os.ReadFile(filepath.Join(src, n))
			if err != nil {
				t.Fatal(err)
			}
			if n == m.Files[changed].Name {
				b[len(b)-1]++
			}
			if err := os.WriteFile(filepath.Join(dir, n), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for road, open := range map[string]func() error{
			"added":       func() error { _, err := FromModule(filepath.Dir(dir), ""); return err },
			"in a folder": func() error { _, err := FromFolder(dir, ""); return err },
		} {
			if err := open(); err == nil || !strings.Contains(err.Error(), "sha256 differs") {
				t.Errorf("%s, its %s changed: %v", road, changed, err)
			}
		}
	}
}
