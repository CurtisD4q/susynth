package modengine_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/builtinglicol"
	"github.com/CurtisD4q/susynth/internal/glicol"
	"github.com/CurtisD4q/susynth/internal/glicolmodule"
	"github.com/CurtisD4q/susynth/internal/glicolrun"
	"github.com/CurtisD4q/susynth/internal/modengine"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// module is Glicol written as a module in a folder of its own. Its
// reader is not run here, and is a few bytes.
func module(t *testing.T) modules.Module {
	t.Helper()
	m, err := glicolmodule.Write(filepath.Join(t.TempDir(), "glicol"), "0.0.1", []byte("\x00asm: a reader, not run"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRole(t *testing.T) {
	for _, c := range [][3]string{{"", "1", "engine"}, {"1", "1", "engine"}, {"0.13.5", "0.13.4", "engine-0-13-5"}, {"2.0-RC_1", "1", "engine-2-0-rc-1"}} {
		if got := modengine.Role(c[0], c[1]); got != c[2] {
			t.Errorf("version %q, own %q: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// A module's engine file is loaded as it lies, held to the sha256 its
// module gives: the bytes are the engine the program carries.
func TestAnEngineIsLoadedFromItsModule(t *testing.T) {
	m := module(t)
	if !modengine.Has(m) {
		t.Fatal("the Glicol module names no engine")
	}
	for _, v := range glicol.Versions {
		got, err := modengine.Load(m, modengine.Role(v, glicol.DefaultVersion))
		want, _ := glicolmodule.Engine(v)
		if err != nil || len(got) < 1<<20 || string(got) != string(want) {
			t.Errorf("Glicol %s: %d bytes, %v; the engine carried has %d", v, len(got), err, len(want))
		}
	}
	found, err := modengine.Find(filepath.Dir(m.Dir), "glicol")
	if err != nil || found.Dir != m.Dir {
		t.Errorf("found %q: %v", found.Dir, err)
	}
	if _, err := modengine.Find(filepath.Dir(m.Dir), "taps"); err == nil || !strings.Contains(err.Error(), "no taps module has been added") {
		t.Errorf("a module that is not there: %v", err)
	}
}

// What is not the file its module says is not loaded, and says why: a
// file changed after the module was written, one with no sha256, one the
// module does not name, a link, and the engine of what is no language.
func TestAnEngineThatIsNotItsModulesIsNotLoaded(t *testing.T) {
	rewrite := func(m modules.Module, change func(*modules.Manifest)) {
		man := m.Manifest
		man.Files = map[string]modules.File{}
		for k, v := range m.Files {
			man.Files[k] = v
		}
		change(&man)
		b, _ := json.Marshal(man)
		if err := os.WriteFile(filepath.Join(m.Dir, modules.ManifestFile), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	refused := func(what string, m modules.Module, role, why string) {
		t.Helper()
		if b, err := modengine.Load(m, role); err == nil || b != nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %d bytes, %v; want %q", what, len(b), err, why)
		}
	}

	m := module(t)
	engine := filepath.Join(m.Dir, m.Files["engine"].Name)
	b, _ := os.ReadFile(engine)
	b[len(b)/2] ^= 1 // one bit of it
	os.WriteFile(engine, b, 0o644)
	refused("a changed file", m, "engine", "sha256 differs")
	// and it is not started
	e := glicolrun.EngineFrom(glicol.Lang, func(v string) ([]byte, error) { return modengine.Load(m, modengine.Role(v, glicol.DefaultVersion)) })
	if p, err := e.Start(lang.Options{SampleRate: 44100}); err == nil || p != nil || !strings.Contains(err.Error(), "sha256 differs") {
		t.Errorf("an engine whose file was changed was started: %v", err)
	}

	m = module(t)
	rewrite(m, func(man *modules.Manifest) { man.Files["engine"] = modules.File{Name: man.Files["engine"].Name} })
	refused("no sha256", m, "engine", "an engine is not run unchecked")

	m = module(t)
	refused("a file not named", m, "engine-9", `it names no "engine-9" file`)

	m = module(t)
	os.Remove(engine)
	other := filepath.Join(t.TempDir(), "elsewhere.wasm")
	os.WriteFile(other, b, 0o644)
	if os.Symlink(other, filepath.Join(m.Dir, m.Files["engine"].Name)) == nil {
		os.Remove(filepath.Join(m.Dir, m.Files["engine"].Name))
		os.Symlink(other, filepath.Join(m.Dir, m.Files["engine"].Name))
		if _, err := modengine.Load(m, "engine"); err == nil {
			t.Error("an engine that is a link to a file elsewhere was loaded")
		}
	}

	if _, err := modengine.Load(modules.Module{Dir: filepath.Join(t.TempDir(), "none")}, "engine"); err == nil {
		t.Error("the engine of no module was loaded")
	}
}

// An engine from a module's file plays as the one compiled in: the same
// parts, and every sample the same.
func TestAnEngineFromAModulePlaysAsTheOneCompiledIn(t *testing.T) {
	m := module(t)
	cache := filepath.Join(os.TempDir(), "susynth-test-cache")
	from := glicolrun.EngineFrom(glicol.Lang, func(v string) ([]byte, error) { return modengine.Load(m, modengine.Role(v, glicol.DefaultVersion)) })
	for _, v := range glicol.Versions {
		code := "lead: seq 60 62 _ 67 >> sawsynth 0.01 0.1 >> mul 0.2\nnoise: noiz 7 >> lpf 800.0 1.0 >> mul 0.1\nkick: seq 60 _ 60 _ >> bd 0.1\n"
		play := func(e lang.Engine) []float32 {
			p, err := e.Start(lang.Options{Version: v, SampleRate: 44100, CacheDir: cache})
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			if err := p.Update(code); err != nil {
				t.Fatal(err)
			}
			var out []float32
			for range 100 {
				b, err := p.Render(441)
				if err != nil {
					t.Fatal(err)
				}
				if len(b.Parts) != 3 {
					t.Fatalf("parts %v", b.Parts)
				}
				for _, s := range b.Sound {
					out = append(out, s...)
				}
			}
			return out
		}
		a, b := play(builtinglicol.Engine), play(from)
		loud := false
		for i := range a {
			if a[i] != b[i] {
				t.Fatalf("Glicol %s: sample %d is %v compiled in and %v from the module", v, i, a[i], b[i])
			}
			loud = loud || a[i] > 0.01
		}
		if !loud || len(a) != len(b) {
			t.Errorf("Glicol %s: %d samples and %d, loud %v", v, len(a), len(b), loud)
		}
	}
	// an engine that is not the Glicol it is asked to be is not started
	wrong := glicolrun.EngineFrom(glicol.Lang, func(string) ([]byte, error) { return modengine.Load(m, "engine") })
	if p, err := wrong.Start(lang.Options{Version: "0.13.5", SampleRate: 44100, CacheDir: cache}); err == nil || p != nil {
		t.Error("the engine of one Glicol was started as another")
	}
}
