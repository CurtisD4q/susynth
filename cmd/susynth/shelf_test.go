package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/modules"
)

// slowStart is what a command says where compiling its engine takes long:
// it depends on the machine.
var slowStart = regexp.MustCompile(`(?m)^(starting|still compiling) .*\n`)

// With two languages added, a set is in the one that has its file's
// ending: check reads a set of each, in its own words. What plays a set
// says that it plays none of the other's, and Glicol's are as they were.
func TestASetIsInTheLanguageOfItsEnding(t *testing.T) {
	if testing.Short() {
		t.Skip("the modules' files are compiled the first time")
	}
	dir := t.TempDir()
	run := func(args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command(os.Args[0], args...)
		cmd.Env = append(os.Environ(), "SUSYNTH_IS_PROGRAM=1", chosen.Env+"=module", "HOME="+dir,
			"SUSYNTH_DATA="+filepath.Join(dir, "data"), "SUSYNTH_CACHE="+filepath.Join(dir, "cache"))
		out, _ := cmd.CombinedOutput()
		return slowStart.ReplaceAllString(string(out), ""), cmd.ProcessState.ExitCode()
	}
	glicol, err := modtest.Glicol.Source()
	if err != nil {
		t.Fatal(err)
	}
	const first = "../../examples/first.glicol"
	doors, wrong := filepath.Join(dir, "doors.knock"), filepath.Join(dir, "wrong.knock")
	os.WriteFile(doors, []byte(knocktest.Set), 0o644)
	os.WriteFile(wrong, []byte(knocktest.Set+"side: x y\n"), 0o644)
	is := func(want int, says string, args ...string) string {
		t.Helper()
		said, code := run(args...)
		if code != want || !strings.Contains(said, says) {
			t.Errorf("susynth %s: %d, want %d and %q\n%s", strings.Join(args, " "), code, want, says, said)
		}
		return said
	}
	if _, err := modules.Add(filepath.Join(dir, "data", "modules"), glicol, false); err != nil {
		t.Fatal(err)
	}
	alone, guide := is(0, "ok: ", "check", first), is(0, "susynth guide", "guide")
	// no language has the ending: it is read as Glicol, and that is said
	if said := is(1, "Glicol expected", "check", doors); strings.Count(said, "no language here has .knock sets: it is read as Glicol") != 1 {
		t.Errorf("of a set in no language's file it says\n%s", said)
	}
	ruby := filepath.Join(dir, "song.rb")
	os.WriteFile(ruby, []byte("live_loop :a do\n  play 60\n  sleep 1\nend\n"), 0o644)
	const plays = "is a Sonic Pi set, and the sonicpi module, which plays .rb sets, is not added. To add it"
	for _, c := range []string{"check", "render", "midi", "events"} {
		said := is(1, plays, c, ruby) // and which set it is, once
		if strings.Count(said, "song.rb") != 1 || strings.Contains(said, "Glicol expected") || !strings.Contains(said, "susynth modules add sonicpi") {
			t.Errorf("%s says\n%s", c, said)
		}
	}
	is(0, "not added: sonicpi, for the language of .rb sets", "modules")
	is(2, "there is no language called knock: there is glicol", "guide", "-lang", "knock")

	if _, err := modules.Add(filepath.Join(dir, "data", "modules"), knocktest.Module(t), false); err != nil {
		t.Fatal(err)
	}
	if got := is(0, "ok: ", "check", first); got != alone {
		t.Errorf("a Glicol set is checked otherwise with another language there:\n%s\nand was\n%s", got, alone)
	}
	is(0, "ok: 2 door(s) read in knock, which this susynth does not play", "check", doors)
	is(1, wrong+":4: y is not a step: x knocks and . rests", "check", wrong)
	both := is(1, "2 of 3 sets are right (67%), 1 of them read and not played", "check", doors, first, wrong)
	if !strings.Contains(both, first+": ok, ") || !strings.Contains(both, doors+": ok, 2 door(s) read") {
		t.Errorf("a set of each:\n%s", both)
	}
	// a folder's sets are of every language, by name
	folder := filepath.Join(dir, "sets")
	os.MkdirAll(folder, 0o755)
	os.WriteFile(filepath.Join(folder, "b.knock"), []byte(knocktest.Set), 0o644)
	os.WriteFile(filepath.Join(folder, "a.txt"), []byte("no set\n"), 0o644)
	os.Mkdir(filepath.Join(folder, "d.knock"), 0o755) // folders called as sets are none
	os.Symlink(dir, filepath.Join(folder, "e.glicol"))
	for _, name := range []string{"a.glicol", "c.glicol"} {
		os.WriteFile(filepath.Join(folder, name), []byte("a: sin 440 >> mul 0.1\n"), 0o644)
	}
	all := is(0, "3 of 3 sets are right (100%), 1 of them read and not played", "check", folder)
	if a, b, c := strings.Index(all, "a.glicol: ok"), strings.Index(all, "b.knock: ok"), strings.Index(all, "c.glicol: ok"); a < 0 || b < a || c < b || strings.Contains(all, "a.txt") {
		t.Errorf("a folder of both: %s", all)
	}
	said, _ := run("check", "-json", first, doors, wrong)
	var got []checkedSet
	if err := json.Unmarshal([]byte(said), &got); err != nil || len(got) != 3 || !got[0].OK || !got[1].OK || strings.Join(got[1].Chains, " ") != "front back" ||
		got[2].OK || len(got[2].Problems) != 1 || got[2].Problems[0] != (checkProblem{4, "error", "y is not a step: x knocks and . rests"}) {
		t.Errorf("as JSON: %v\n%s", err, said)
	}
	out := filepath.Join(dir, "out.wav")
	is(1, "is a set in knock, which this susynth can read and does not play", "render", "-o", out, doors)
	is(1, "which this susynth can read and does not play", "export", "-o", filepath.Join(dir, "out.mid"), doors)
	if _, err := os.Stat(out); err == nil {
		t.Error("a set that is not played left a file")
	}

	// the commands that are given no set
	if got := is(0, "", "guide"); got != guide {
		t.Error("the guide is another with a second language there")
	}
	if got := is(0, "", "guide", "-lang", "glicol"); got != guide {
		t.Error("the guide in Glicol by name is another")
	}
	is(0, "song.knock", "guide", "-lang=knock")
	is(1, "knock has no way to write chords or a scale as a part", "chords", "-lang", "knock", "Am")
	is(2, "there is no language called tidal: there is glicol, knock", "chords", "-lang", "tidal", "Am")
	is(2, "-lang needs a language's name", "guide", "-lang")
}
