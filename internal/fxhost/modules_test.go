package fxhost

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/modules"
)

// effectsModule makes a module of effects whose helper for this system
// is the tests' helper, in a folder to add from.
func effectsModule(t *testing.T, name, goos string) string {
	t.Helper()
	b, err := os.ReadFile(helperPath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	dir := filepath.Join(t.TempDir(), name)
	os.Mkdir(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "helper"), b, 0o644)
	man, _ := json.Marshal(modules.Manifest{
		Susynth: 1, Name: name, Kind: modules.KindEffects, Version: "1.0.0",
		Files: map[string]modules.File{modules.HelperRole(goos, runtime.GOARCH): {Name: "helper", SHA256: hex.EncodeToString(sum[:])}},
	})
	os.WriteFile(filepath.Join(dir, modules.ManifestFile), man, 0o644)
	return dir
}

// The effects of the modules a person has added: a module's helper is
// started when an effect is first asked for, a module with no program
// for this computer is said and passed over, and so is one whose program
// is not the one it names.
func TestTheEffectsOfAddedModules(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "modules")
	if _, err := modules.Add(dir, effectsModule(t, "tests", runtime.GOOS), false); err != nil {
		t.Fatal(err)
	}
	if _, err := modules.Add(dir, effectsModule(t, "elsewhere", "plan9"), false); err != nil {
		t.Fatal(err)
	}
	changed, err := modules.Add(dir, effectsModule(t, "changed", runtime.GOOS), false)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(changed.Dir, "helper"), []byte("#!/bin/sh\necho not the program\n"), 0o755)

	m := FromModules(func() string { return dir })
	t.Cleanup(m.Close)
	if len(m.hosts) != 0 {
		t.Fatal("a helper was started before any effect was asked for")
	}
	u := m.New("test_half", 48000, nil)
	if u == nil {
		t.Fatalf("no effect: %v", m.Notes())
	}
	defer Free(u)
	in, out := []float32{0.8, 0.4}, make([]float32, 2)
	u.Process(out, in)
	if out[0] != 0.4 || len(m.hosts) != 1 || m.DefaultMix("test_half") != 0.25 {
		t.Errorf("its sound %v, %d helpers", out, len(m.hosts))
	}
	notes := strings.Join(m.Notes(), "\n")
	if !strings.Contains(notes, "the elsewhere module has no effects program for this kind of computer") || !strings.Contains(notes, "the changed module: helper is not the file its module says it is") {
		t.Errorf("said: %s", notes)
	}
	// no modules folder: no effects, and nothing breaks
	none := FromModules(func() string { return filepath.Join(t.TempDir(), "none") })
	if none.New("test_half", 48000, nil) != nil || len(none.Names()) != 0 {
		t.Error("effects from no modules")
	}
	none.Close()
}

// One that is both a language and effects brings its effects as another does.
func TestTheEffectsOfAModuleThatIsBoth(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "modules")
	if _, err := modules.Add(dir, knocktest.Both(t), false); err != nil {
		t.Fatal(err)
	}
	m := FromModules(func() string { return dir })
	t.Cleanup(m.Close)
	u := m.New("test_half", 48000, nil)
	if u == nil {
		t.Fatalf("no effect: %v", m.Notes())
	}
	defer Free(u)
	in, out := []float32{0.8, 0.4}, make([]float32, 2)
	if u.Process(out, in); out[0] != 0.4 || out[1] != 0.2 {
		t.Errorf("its sound %v", out)
	}
}

// One that is a language with no effects says so with an empty list, whichever way its language writes one,
// and nothing is said of it.
func TestAModuleThatIsBothMayHaveNoEffects(t *testing.T) {
	for _, list := range []string{"[]", "null"} {
		helper := filepath.Join(t.TempDir(), "helper")
		if err := os.WriteFile(helper, []byte("#!/bin/sh\necho 'hello susynth-fx 1'\nwhile read -r line; do\n  [ \"$line\" = names ] && printf 'names\\t"+list+"\\n'\ndone\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		var said []string
		h, err := Open(Config{Path: helper, Name: "it", Log: func(_ bool, text string) { said = append(said, text) }})
		if err != nil {
			t.Fatalf("%s: %v", list, err)
		}
		if names := h.Names(); len(names) != 0 || len(said) != 0 {
			t.Errorf("%s: %q %q", list, names, said)
		}
		h.Close()
	}
}
