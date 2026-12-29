package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/knocktest"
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
		if code != 1 || !strings.Contains(said, "susynth has no language yet") || !strings.Contains(said, "susynth modules add susynth-glicol-module") ||
			!strings.Contains(said, "Sonic Pi: the language of .rb sets") || !strings.Contains(said, "susynth modules add sonicpi") {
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

	// a Sonic Pi module from before it had its language is there: the line to add one
	// is one that is not refused
	old := filepath.Join(dir, "data", "modules", "sonicpi")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if said, code := run("check", first); code != 1 || !strings.Contains(said, "susynth modules add -replace sonicpi") || !strings.Contains(said, "susynth modules add susynth-glicol-module") {
		t.Errorf("with effects alone: %d\n%s", code, said)
	}
	os.RemoveAll(old)

	// with another language than Glicol the editor opens, for a set of either's:
	// here it gets as far as to find that there is no terminal
	if said, code := run("modules", "add", knocktest.Both(t)); code != 0 {
		t.Fatalf("adding another language: %d\n%s", code, said)
	}
	for _, args := range [][]string{{}, {"song.rounds"}, {first}} {
		if said, code := run(args...); code != 1 || !strings.Contains(said, "susynth needs an interactive terminal") {
			t.Errorf("susynth %s: %d\n%s", strings.Join(args, " "), code, said)
		}
	}
	if said, code := run("start"); code != 1 || !strings.Contains(said, "susynth plays sets in rounds. For a .glicol set, and for this command, it needs the glicol module too") {
		t.Errorf("a command that writes a set: %d\n%s", code, said)
	}
	if said, code := run("modules", "remove", "rounds"); code != 0 {
		t.Fatalf("removing it: %d\n%s", code, said)
	}

	// the ending is said, and which module had it
	song := filepath.Join(dir, "song.rounds")
	os.WriteFile(song, []byte("lead:\n  play 60\n"), 0o644)
	for _, args := range [][]string{{song}, {"check", song}, {"render", "-o", out, song}} {
		if said, code := run(args...); code != 1 || !strings.Contains(said, "song.rounds: no language here has .rounds sets: the rounds module had them, and was taken away") || !strings.Contains(said, "susynth has no language yet") {
			t.Errorf("susynth %s: %d\n%s", strings.Join(args, " "), code, said)
		}
	}
	other := filepath.Join(dir, "song.other")
	os.WriteFile(other, nil, 0o644)
	if said, _ := run("check", other); !strings.Contains(said, "song.other: no language here has .other sets. They need the module of their language") {
		t.Errorf("an ending of nobody's:\n%s", said)
	}

	src, err := modtest.Glicol.Source()
	if err != nil {
		t.Fatal(err)
	}
	if said, code := run("modules", "add", src); code != 0 || !strings.Contains(said, "plays .glicol sets with it from now on") || strings.Contains(said, "reads .glicol files itself") {
		t.Errorf("adding the language: %d\n%s", code, said)
	}
	if testing.Short() {
		return
	}
	// adding it has compiled it: the first set waits for nothing
	kept := func() []string {
		in, _ := filepath.Glob(filepath.Join(dir, "cache", "compiled", "*", "*", "*"))
		return in
	}
	compiled := kept()
	if len(compiled) < 2 { // the reader and the engine
		t.Errorf("adding the language compiled %q", compiled)
	}
	if said, code := run("check", first); code != 0 || !strings.Contains(said, "ok") {
		t.Errorf("with the language added: %d\n%s", code, said)
	}
	if now := kept(); !slices.Equal(now, compiled) {
		t.Errorf("the first set compiled something: %q, and before it %q", now, compiled)
	}
	// putting it in place of itself compiles it, too, and a cache that
	// cannot be written does not stop it from being added
	os.RemoveAll(filepath.Join(dir, "cache"))
	if said, code := run("modules", "add", "-replace", src); code != 0 || !strings.Contains(said, "compiled in") || !slices.Equal(kept(), compiled) {
		t.Errorf("put in its own place: %d, compiled %q\n%s", code, kept(), said)
	}
	os.RemoveAll(filepath.Join(dir, "cache"))
	if err := os.WriteFile(filepath.Join(dir, "cache"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if said, code := run("modules", "add", "-replace", src); code != 0 || !strings.Contains(said, "will be compiled at the first start") {
		t.Errorf("with no room for what is compiled: %d\n%s", code, said)
	}
	os.Remove(filepath.Join(dir, "cache"))
	// a second language is compiled as it is added, too: its reader, for it
	// has no engine
	if said, code := run("modules", "add", src); code == 0 {
		t.Errorf("added twice\n%s", said)
	}
	second, none := knocktest.Module(t), len(kept())
	if said, code := run("modules", "add", second); code != 0 || !strings.Contains(said, "compiled in") || len(kept()) != none+1 {
		t.Errorf("a second language: %d, %d files compiled\n%s", code, len(kept())-none, said)
	}
	doors := filepath.Join(dir, "doors.knock")
	os.WriteFile(doors, []byte(knocktest.Set), 0o644)
	compiled = kept()
	if said, code := run("check", doors); code != 0 || !slices.Equal(kept(), compiled) {
		t.Errorf("its first set: %d, compiled %q and before it %q\n%s", code, kept(), compiled, said)
	}
	if said, code := run("modules", "remove", "knock"); code != 0 {
		t.Errorf("removing it: %d\n%s", code, said)
	}
	reader := filepath.Join(dir, "data", "modules", chosen.Name, "reader.wasm")
	if err := os.WriteFile(reader, []byte("\x00asm, spoiled"), 0o644); err != nil {
		t.Fatal(err)
	}
	if said, code := run("check", first); code != 1 || !strings.Contains(said, "susynth cannot use the glicol module you added") || !strings.Contains(said, "modules add -replace") {
		t.Errorf("with the language spoiled: %d\n%s", code, said)
	}
}
