package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/modtest"
)

// A susynth whose language is to be a module's, and that has none: what
// would do something with a set says what to add and does nothing, and
// what needs no language runs. With the module added there is a language,
// and with a file of it spoiled the person is told that and how to mend it.
func TestASusynthWithNoLanguage(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command(os.Args[0], args...)
		cmd.Env = append(os.Environ(), "SUSYNTH_IS_PROGRAM=1", chosen.Env+"=module", "HOME="+dir,
			"SUSYNTH_DATA="+filepath.Join(dir, "data"), "SUSYNTH_CACHE="+filepath.Join(dir, "cache"))
		out, _ := cmd.CombinedOutput()
		return string(out), cmd.ProcessState.ExitCode()
	}
	const first = "../../examples/first.glicol"
	out := filepath.Join(dir, "out.wav")
	for _, args := range [][]string{{}, {first}, {"check", first}, {"check", "-json", first}, {"render", "-o", out, first}, {"midi", first},
		{"events", first}, {"soak", first}, {"bench", first}, {"warm"}, {"chords", first}, {"start"}, {"a-command-added-later"}} {
		said, code := run(args...)
		if code != 1 || !strings.Contains(said, "susynth has no language yet") || !strings.Contains(said, "susynth modules add susynth-glicol-module") {
			t.Errorf("susynth %s: %d\n%s", strings.Join(args, " "), code, said)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a render with no language left a file")
	}
	for _, args := range [][]string{{"modules"}, {"modules", "folder"}, {"version"}, {"help"}, {"guide"}, {"devices"}, {"samples"}, {"render", "-h"}} {
		if said, code := run(args...); code != 0 || strings.Contains(said, "no language yet") {
			t.Errorf("susynth %s: %d\n%s", strings.Join(args, " "), code, said)
		}
	}

	src, err := modtest.Glicol.Source()
	if err != nil {
		t.Fatal(err)
	}
	if said, code := run("modules", "add", src); code != 0 || !strings.Contains(said, "plays .glicol sets with it from now on") || strings.Contains(said, "reads .glicol files itself") {
		t.Errorf("adding the language: %d\n%s", code, said)
	}
	if testing.Short() {
		return // the module's files are compiled the first time
	}
	if said, code := run("check", first); code != 0 || !strings.Contains(said, "ok") {
		t.Errorf("with the language added: %d\n%s", code, said)
	}
	reader := filepath.Join(dir, "data", "modules", chosen.Name, "reader.wasm")
	if err := os.WriteFile(reader, []byte("\x00asm, spoiled"), 0o644); err != nil {
		t.Fatal(err)
	}
	if said, code := run("check", first); code != 1 || !strings.Contains(said, "susynth cannot use the glicol module you added") || !strings.Contains(said, "modules add -replace") {
		t.Errorf("with the language spoiled: %d\n%s", code, said)
	}
}
