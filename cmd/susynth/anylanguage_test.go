package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/internal/modtest"
	"github.com/CurtisD4q/susynth/internal/modules"
)

// The kit's example language, run in its module's helper: the commands take
// its sets by their files' ending, with the Glicol module there or not. A
// render of one is heard, has every note in its place and is the same each
// time, its stems among it; and what cannot be done is said.
func TestTheCommandsTakeASetOfAnyLanguage(t *testing.T) {
	if testing.Short() {
		t.Skip("the module is built, and its helper run")
	}
	glicol, err := modtest.Glicol.Source()
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	in := func(name string) string { return filepath.Join(dir, name) }
	run := func(args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command(os.Args[0], args...)
		cmd.Env = append(os.Environ(), "SUSYNTH_IS_PROGRAM=1", chosen.Env+"=module", "HOME="+dir,
			"SUSYNTH_DATA="+in("data"), "SUSYNTH_CACHE="+in("cache"))
		out, _ := cmd.CombinedOutput()
		return slowStart.ReplaceAllString(string(out), ""), cmd.ProcessState.ExitCode()
	}
	is := func(want int, says string, args ...string) string {
		t.Helper()
		said, code := run(args...)
		if code != want || !strings.Contains(said, says) {
			t.Errorf("susynth %s: %d, want %d and %q\n%s", strings.Join(args, " "), code, want, says, said)
		}
		return said
	}
	set := func(name, text string) string {
		if err := os.WriteFile(in(name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return in(name)
	}
	add := func(folder string) {
		t.Helper()
		if _, err := modules.Add(filepath.Join(in("data"), "modules"), folder, false); err != nil {
			t.Fatal(err)
		}
	}
	const text = "tempo 96\n\nlead:\n  play 60 for 0.5 level 0.8\n  rest 1\n  pick 64 67 71 for 0.3\n  rest 1\n\nlow:\n  play 40 for 1\n  rest 2\n"
	song, wrong, silent := set("song.rounds", text), set("wrong.rounds", "lead:\n  nothing such\n"), set("silent.rounds", "lead:\n  rest 1\n")
	add(knocktest.Both(t))

	// with no other language there
	const first = "../../examples/first.glicol"
	is(0, "ok: 2 round(s) heard", "check", song)
	is(0, "ok: 2 round(s) heard", "check", "-listen", song)
	is(1, wrong+":2: ", "check", wrong)
	is(1, "it is silent for 4 seconds", "check", "-listen", silent)
	hangs := set("hangs.rounds", text+"# hangs\n")
	is(0, "ok: 2 round(s) heard", "check", hangs)
	is(1, "takes it, but it does not play on: rounds itself failed: the language did not answer, 0.0 seconds into the set", "check", "-listen", hangs)
	is(1, `"ok": false`, "check", "-listen", "-json", hangs)
	is(1, "1 of 2 sets play", "check", song, first)
	is(1, "susynth plays sets in rounds. For a .glicol set, and for this command", "render", first)
	is(0, "ok: 2 round(s) heard", "check", set("loud.ROUNDS", text)) // a disk from elsewhere
	if said := is(1, "odd.zz: no language here has .zz sets: there is .rounds", "check", set("odd.zz", text)); strings.Count(said, "odd.zz") != 1 {
		t.Errorf("it is named twice: %s", said)
	}
	is(1, "susynth needs an interactive terminal", in("odd.zz")) // the editor says it
	is(1, "odd.zz: no language here has .zz sets: there is .rounds", "render", "-o", in("x.wav"), in("odd.zz"))
	// in a folder, what is not checked is said; and not that all is well with it
	os.Mkdir(in("sets"), 0o755)
	set("sets/a.rounds", text)
	set("sets/b.ROUNDS", text)
	set("sets/c.RB", "play 60\n")
	set("sets/notes.txt", "not a set\n")
	if said := is(0, "2 of 2 sets play", "check", in("sets")); !strings.Contains(said, "c.RB: note: not checked: it is a Sonic Pi set, and the sonicpi module, which plays .rb sets, is not added") || strings.Contains(said, "notes.txt") {
		t.Errorf("a folder: %s", said)
	}
	is(1, "needs an interactive terminal", song) // the editor

	// a render, and its stems
	type written struct {
		LUFS *float64 `json:"lufs"`
		BPM  float64  `json:"bpm"`
	}
	var said written
	got := is(0, "{", "render", "-json", "-seconds", "10", "-o", in("a.wav"), song)
	if err := json.Unmarshal([]byte(got), &said); err != nil || said.LUFS == nil || *said.LUFS < -50 || said.BPM != 96 {
		t.Errorf("a render: %v\n%s", err, got)
	}
	is(0, "wrote "+in("b.low.wav"), "render", "-stems", "-seconds", "10", "-o", in("b.wav"), song)
	is(0, "(mastered: ", "render", "-master", "-14", "-seconds", "10", "-o", in("c.wav"), song)
	read := func(name string) []byte { b, _ := os.ReadFile(in(name)); return b }
	if a, b := read("a.wav"), read("b.wav"); len(a) < 100000 || !bytes.Equal(a, b) {
		t.Errorf("two renders of a set are not the same: %d and %d bytes", len(a), len(b))
	}
	if bytes.Equal(read("b.wav"), read("b.low.wav")) || len(read("b.lead.wav")) != len(read("b.wav")) {
		t.Error("the stems are not the parts of the mix")
	}

	// 16 bars of it: a note of lead each beat, and one of low each second beat
	is(0, "wrote song.mid: 2 part(s), 96 notes", "export", "-o", in("song.mid"), song)
	is(0, "wrote song.score: 2 part(s), 96 notes", "export", "-o", in("song.score"), song)
	is(0, "(24 notes, 10s, 96 bpm)", "midi", "-seconds", "9.9", "-o", in("m.mid"), song)
	is(0, "note low 40.00", "events", "-seconds", "2", song)

	// what cannot be done
	is(1, "there is no sound of rounds's own to write as it is", "render", "-raw", "-o", in("raw.wav"), song)
	is(1, "there is no sound of rounds's own to time", "bench", song)
	if len(read("raw.wav")) > 0 {
		t.Error("-raw left a file")
	}

	// and with Glicol there: each set in its own language
	add(glicol)
	is(0, "2 of 2 sets play", "check", song, first)
	is(0, "wrote ", "render", "-seconds", "10", "-o", in("d.wav"), song)
	if !bytes.Equal(read("a.wav"), read("d.wav")) {
		t.Error("the set renders otherwise with Glicol there")
	}
	is(1, "rounds has no way to vary a part", "vary", song)
	is(1, "-then runs a set in the language that is playing", "events", "-then", song, first)
}
