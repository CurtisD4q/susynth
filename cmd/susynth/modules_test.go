package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/chosen"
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
	if code, out, _ := run(); code != 0 || !strings.Contains(out, "no modules in "+dir) || !strings.Contains(out, "sonicpi  40 effects") || !strings.Contains(out, "susynth-glicol-module") {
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
	if code, out, errw := run("add", src); code != 0 || !strings.Contains(out, "added taps 0.1.0 (.taps) to "+filepath.Join(dir, "taps")) || !strings.Contains(out, "does not play a set in a module's language yet") {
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
// already. What adding or removing a module throws away is another folder's,
// so it never takes that reader, or anything else that is kept, with it.
func TestTheLanguagesReaderIsCompiledOnce(t *testing.T) {
	t.Setenv(chosen.Env, "")
	if got := cacheOf(chosen.Name); got != paths.CacheDir() {
		t.Errorf("the language's reader is kept in %s, and susynth's own is in %s", got, paths.CacheDir())
	}
	if got := cacheOf("taps"); got != moduleCache() || got == paths.CacheDir() {
		t.Errorf("another module's reader is kept in %s", got)
	}
	t.Setenv(chosen.Env, "module:/elsewhere") // the one added is not the one played
	if got := cacheOf(chosen.Name); got != moduleCache() {
		t.Errorf("a module that is not the one played: %s", got)
	}
}
