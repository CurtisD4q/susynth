package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// susynth modules adds a module from a folder, lists it, and removes it,
// and says so each time; what is not a module is not added.
func TestModulesAreAddedListedAndRemovedAtTheTerminal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "modules")
	old := modulesDir
	modulesDir = func() string { return dir }
	t.Cleanup(func() { modulesDir = old })
	run := func(args ...string) (int, string, string) {
		var out, errw strings.Builder
		code := modulesCmd(args, &out, &errw)
		return code, out.String(), errw.String()
	}
	if code, out, _ := run(); code != 0 || !strings.Contains(out, "no modules in "+dir) || !strings.Contains(out, "susynth-glicol-module") ||
		!strings.Contains(out, "sonicpi  Sonic Pi: the language of .rb sets, its synths and samples, 40 effects\n           a download of about 63 MB, 90 MB when it is added; Linux only") {
		t.Errorf("none: %d %q", code, out)
	}
	if code, out, _ := run("folder"); code != 0 || out != dir+"\n" {
		t.Errorf("folder: %d %q", code, out)
	}
	src := filepath.Join(t.TempDir(), "taps-module")
	os.Mkdir(src, 0o755)
	os.WriteFile(filepath.Join(src, "module.json"), []byte(`{"susynth":1,"name":"taps","kind":"language","version":"0.1.0","about":"Knocks.","extensions":[".taps"],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	if code, _, errw := run("add", src); code != 1 || !strings.Contains(errw, "is not added: it has no reader.wasm") {
		t.Errorf("a module with a file missing: %d %q", code, errw)
	}
	os.WriteFile(filepath.Join(src, "reader.wasm"), []byte("R"), 0o644)
	if code, _, errw := run("add", src); code != 1 || !strings.Contains(errw, "reader.wasm is not a WebAssembly file") {
		t.Fatalf("a reader that is a text file: %d %q", code, errw)
	}
	if code, _, errw := run("add", filepath.Join(src, "module.json")); code != 1 || !strings.Contains(errw, "give the folder that holds module.json") {
		t.Fatalf("add given the file: %d %q", code, errw)
	}
	os.WriteFile(filepath.Join(src, "reader.wasm"), []byte("\x00asmR"), 0o644)
	if code, out, errw := run("add", src); code != 0 || !strings.Contains(out, "added taps 0.1.0 (.taps) to "+filepath.Join(dir, "taps")) || !strings.Contains(out, "susynth reads .taps sets from now on, and plays them if the language gives their notes") {
		t.Fatalf("add: %d %q %q", code, out, errw)
	}
	if code, _, errw := run("add", src); code != 1 || !strings.Contains(errw, "modules add -replace") {
		t.Errorf("added twice: %d %q", code, errw)
	}
	if code, _, _ := run("add", "-replace", src); code != 0 {
		t.Error("replace")
	}
	if code, out, _ := run(); code != 0 || !strings.Contains(out, "taps") || !strings.Contains(out, "Knocks.") {
		t.Errorf("list: %d %q", code, out)
	}
	// a replacing that fails says that the module you have is still there
	bad := filepath.Join(t.TempDir(), "taps-module")
	os.Mkdir(bad, 0o755)
	os.WriteFile(filepath.Join(bad, "module.json"), []byte(`{"susynth":1,"name":"taps","kind":"language","version":"0.2.0","extensions":[".taps"],"files":{"reader":{"name":"reader.wasm"}}}`), 0o644)
	if code, _, errw := run("add", "-replace", bad); code != 1 || !strings.Contains(errw, "it has no reader.wasm; the taps 0.1.0 you have is as it was") {
		t.Errorf("a replacing that fails: %d %q", code, errw)
	}
	// and one killed part-way is put right, and said, at the next start
	os.Rename(filepath.Join(dir, "taps"), filepath.Join(dir, ".replaced-taps"))
	var said strings.Builder
	tidyModules(&said)
	if code, out, _ := run(); code != 0 || !strings.Contains(out, "taps             0.1.0") || !strings.Contains(said.String(), "the taps you had is back") {
		t.Errorf("after a replacing that was killed: %q, and listed %q", said.String(), out)
	}
	os.Mkdir(filepath.Join(dir, "empty"), 0o755)
	if code, out, _ := run(); code != 1 || !strings.Contains(out, "empty            not a module susynth can use: it has no module.json") {
		t.Errorf("a folder that is no module: %d %q", code, out)
	}
	if code, _, errw := run("remove", "../taps"); code != 1 || !strings.Contains(errw, "no such module") {
		t.Errorf("remove outside: %d %q", code, errw)
	}
	if code, out, _ := run("remove", "taps"); code != 0 || out != "removed taps\n" {
		t.Errorf("remove: %d %q", code, out)
	}
	// check runs a reader: what is no module, or no reader, is said and not run
	if code, _, errw := run("check", "nothing-added"); code != 1 || !strings.Contains(errw, "no module called nothing-added is added") {
		t.Errorf("check of a module that is not added: %d %q", code, errw)
	}
	if code, _, errw := run("check", "../x"); code != 1 || !strings.Contains(errw, "no module called") {
		t.Errorf("check outside: %d %q", code, errw)
	}
	cache := t.TempDir()
	oldCache := moduleCache
	moduleCache = func() string { return cache }
	t.Cleanup(func() { moduleCache = oldCache })
	if code, _, _ := run("add", src); code != 0 {
		t.Fatal("add again")
	}
	if code, _, errw := run("check", "taps"); code != 1 || !strings.Contains(errw, "the taps module's reader is not loaded") {
		t.Errorf("a reader that is no WebAssembly: %d %q", code, errw)
	}
	for _, bad := range [][]string{{"add"}, {"remove"}, {"check"}, {"fetch", "x"}, {"add", "a", "b"}} {
		if code, _, errw := run(bad...); code != 2 || !strings.Contains(errw, "usage: susynth modules") {
			t.Errorf("%v: %d %q", bad, code, errw)
		}
	}
}

// The language susynth plays is checked with the reader it has compiled
// already.
func TestTheLanguagesReaderIsCompiledOnce(t *testing.T) {
	if got := moduleCache(); got != paths.CacheDir() {
		t.Errorf("modules check keeps readers in %s, and susynth its own in %s", got, paths.CacheDir())
	}
}

// A module that is both a language and effects says so as it is added, and is
// checked as both.
func TestAModuleThatIsBothAtTheTerminal(t *testing.T) {
	dir, cache := filepath.Join(t.TempDir(), "modules"), t.TempDir()
	oldDir, oldCache := modulesDir, moduleCache
	modulesDir, moduleCache = func() string { return dir }, func() string { return cache }
	t.Cleanup(func() { modulesDir, moduleCache = oldDir, oldCache })
	t.Setenv("SUSYNTH_CACHE", cache)
	system := runtime.GOOS + "-" + runtime.GOARCH
	set, wrong := filepath.Join(t.TempDir(), "a.rounds"), filepath.Join(t.TempDir(), "b.rounds")
	os.WriteFile(set, []byte("tempo 120\nlead:\n play 60\n rest 1\n"), 0o644)
	os.WriteFile(wrong, []byte("lead:\n nothing such\n"), 0o644)
	// a build that is no release's: its language says 1 of itself, and the person is told the module's
	built := knocktest.Both(t)
	about, err := os.ReadFile(filepath.Join(built, "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(built, "module.json"), []byte(strings.Replace(string(about), `"version":"1"`, `"version":"1-dev"`, 1)), 0o644)
	for _, x := range []struct {
		args []string
		code int
		says []string
	}{
		{[]string{"add", built}, 0, []string{"added rounds 1-dev (.rounds " + system + ")", "with your rights on this computer", "sets can go through its effects", "susynth plays .rounds sets", "compiled in "}},
		{nil, 0, []string{"both", ".rounds " + system}},
		{[]string{"check", "rounds"}, 0, []string{"rounds 1-dev: 1 effect\ntest_half", "rounds 1-dev: a language of notes, files .rounds", "it knows 10 words"}},
		{[]string{"check", "rounds", set}, 0, []string{"1 part", "tempo 120", "lead"}},
		{[]string{"check", "rounds", wrong}, 1, []string{"mistake, line 2"}},
		{[]string{"remove", "rounds"}, 0, []string{"removed rounds"}},
	} {
		var out strings.Builder
		if code := modulesCmd(x.args, &out, &out); code != x.code {
			t.Errorf("%v: %d", x.args, code)
		}
		for _, s := range x.says {
			if !strings.Contains(out.String(), s) {
				t.Errorf("%v: no %q in\n%s", x.args, s, out.String())
			}
		}
	}
}
