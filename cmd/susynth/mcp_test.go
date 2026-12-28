package main

import (
	"context"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/fxtest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/mcp"
	"github.com/CurtisD4q/susynth/internal/testsamples"
)

// TestMain has the test's own binary be the program, for what runs it.
func TestMain(m *testing.M) {
	if os.Getenv("SUSYNTH_IS_PROGRAM") == "1" {
		chosen.Start = 10 * time.Minute // a module's reader is compiled first: slow under the race detector
		main()
		return
	}
	os.Exit(fxtest.Run(m)) // with the Sonic Pi module's effects, as a susynth with it added has
}

// An agent makes a song with the tools alone, and cannot leave its folder.
func TestAnAgentsTools(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUSYNTH_IS_PROGRAM", "1")
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", home)
	// the program run here has the modules a set is written with, as a
	// person who has added them has
	if err := fxtest.Install(filepath.Join(home, "susynth", "modules")); err != nil {
		t.Fatal(err)
	}
	// and a sample of their own
	kick, err := testsamples.Set{}.FLAC(testsamples.Kick)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, "susynth", "samples"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "susynth", "samples", testsamples.Kick+".flac"), kick, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "songs")
	d, err := openSongs(dir, self)
	if err != nil {
		t.Fatal(err)
	}
	defer d.root.Close()
	tools := map[string]mcp.Tool{}
	for _, x := range d.tools() {
		tools[x.Name] = x
	}
	do := func(name string, fails bool, want string, a map[string]any) string {
		t.Helper()
		got, failed := tools[name].Run(context.Background(), a)
		if failed != fails || !strings.Contains(got, want) {
			t.Errorf("%s %v: failed %v, want %q in\n%s", name, a, failed, want, got)
		}
		return got
	}
	type a = map[string]any
	const text = "idea: rain\nstyle: lofi\ntempo: 76\nkey: D minor\nsection rain 2 bars\n  parts: kick\npart kick\n  sound: sample test_kick\n  rhythm: x _ _ _ x _ _ _\n"
	do("guide", false, "FOR AN AGENT", a{})
	do("guide", false, "THE RULES", a{"topic": "plan"})
	do("guide", false, "FIVE STEPS", a{"topic": "mixing"})
	do("words", false, "glassy", a{"word": "glassy"})
	do("find_sound", false, "sample test_kick", a{"want": "deep short kick"})
	do("songs", false, "nothing yet", a{})
	do("write", false, "wrote rain.plan", a{"file": "rain.plan", "text": text})
	do("write", true, "there already", a{"file": "rain.plan", "text": text})
	do("write", false, "rain.1.plan", a{"file": "rain.plan", "text": text, "over": true})
	do("edit", true, "0 times", a{"file": "rain.plan", "old": "hail", "new": "x"})
	do("edit", false, "line 2", a{"file": "rain.plan", "old": "lofi", "new": "house"})
	do("read", false, "style: house", a{"file": "rain.plan"})
	do("plan", false, "ready: 1 section", a{"plan": "rain.plan"})
	do("start", false, "118-128", a{"idea": "-h a deep house song, dark"})
	do("part", true, "nothing is written", a{"plan": "rain.plan", "part": "kick", "lines": "rhythm: x _ q"})
	do("part", false, "every part is written", a{"plan": "rain.plan", "part": "kick", "lines": "rhythm: x _ x _ (guess: \"house\")"})
	do("part", true, "", a{"plan": "rain.plan", "part": "-over", "lines": ""})
	do("read", false, "rhythm: x _ x _ (guess", a{"file": "rain.plan"})
	do("status", false, "every part is in the set", a{"plan": "rain.plan"})
	do("compose", true, "there already", a{"plan": "rain.plan"})
	do("hear", false, "kick", a{"song": "rain.glicol"})
	do("check", false, "ok", a{"song": "rain.glicol"})
	do("render", false, "wrote rain.wav", a{"song": "rain.glicol", "loudness": -16.0})
	do("render", true, "there already", a{"song": "rain.glicol"})
	do("songs", false, "rain.wav", a{})

	out := filepath.Join(home, "out.glicol")
	if err := os.WriteFile(out, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(dir, "link.glicol")); err != nil {
		t.Skip("no links here:", err)
	}
	do("write", false, "wrote", a{"file": "link.plan", "text": text})
	for _, name := range []string{"../out.glicol", out, "link.glicol", "no/x.glicol", "x.sh", "", "x\n.glicol"} {
		do("write", true, "", a{"file": name, "text": "x", "over": true})
		do("read", true, "", a{"file": name})
		do("check", true, "", a{"song": name})
	}
	do("compose", true, "cannot be opened", a{"plan": "link.plan"})
	do("part", true, "cannot be opened", a{"plan": "link.plan", "part": "kick", "lines": ""})
	do("compose", true, "cannot be opened", a{"plan": "link.plan", "over": true})
	do("render", true, "is not a name", a{"song": "rain.glicol", "out": "../rain.wav"})
	if b, _ := os.ReadFile(out); string(b) != "mine" {
		t.Error("it wrote outside its folder")
	}
}
