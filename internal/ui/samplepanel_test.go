package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Alt+E lists the set's samples; its keys write the lines that fit one to
// the tempo, move its hits to the beat, slice it and record another.
func TestSamplePanelWritesTheSet(t *testing.T) {
	a := testApp()
	a.ed = newEditor("// a loop\n// bpm 120\n// record \\take 4 beats from chop\nloop: seq 60 >> sp \\test_string\nchop: seq 60 61 62 63 >> sp \\test_kick\n")
	a.lineSnap = a.ed.Lines()
	a.handleKey(key{kind: kRune, r: 'E', alt: true})
	if a.side != sideSample || !a.tp.focus {
		t.Fatalf("side %v focus %v", a.side, a.tp.focus)
	}
	shown := strings.Join(a.drawText(120, 32), "\n")
	for _, w := range []string{"◼ \\test_string", "beats at 120 bpm", "IN THE SET", "\\test_kick", "\\take", "recorded 4 beats", "as it is"} {
		if !strings.Contains(shown, w) {
			t.Errorf("no %q in\n%s", w, shown)
		}
	}
	has := func(want string) {
		t.Helper()
		if !strings.Contains(a.ed.Text(), want) {
			t.Errorf("no %q in\n%s\nsaid %q", want, a.ed.Text(), lastSaid(a))
		}
	}
	press(a, rk('f'))
	if !strings.Contains(a.ed.Text(), "// fit \\test_string ") || !strings.Contains(a.ed.Text(), " beats\n") {
		t.Fatalf("f: %s", a.ed.Text())
	}
	was := a.ed.Text()
	press(a, rk('+'), rk('g'), rk('g'), rk('t'))
	if !strings.Contains(a.ed.Text(), "beats tones to 8ths\n") || a.ed.Text() == was {
		t.Errorf("+ g g t:\n%s", a.ed.Text())
	}
	press(a, rk('x'))
	if strings.Contains(a.ed.Text(), "fit") {
		t.Error("x leaves the fit line")
	}
	// the recording: its hits to the beat, with no beats to say
	press(a, kk(kDown), kk(kDown), rk('f'))
	has("// fit \\take to 16ths\n")
	// a new recording
	press(a, rk('r'))
	a.prompt = nil
	a.finishPrompt("chainpanel", "riff 8 from loop")
	has("// record \\riff 8 beats from loop\n")
	// its slices for a chain
	a.smp.row, a.smp.name = 0, ""
	a.cp.window = true // no menu: the first chain offered
	press(a, rk('s'))
	a.cp.window = false
	if !strings.Contains(a.ed.Text(), " plays slices of \\test_string\n") {
		t.Errorf("s:\n%s\nsaid %q", a.ed.Text(), lastSaid(a))
	}
}

// The tools menu runs the program's own commands, and writes the set for
// glicol.org beside the recordings.
func TestTools(t *testing.T) {
	a := testApp()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	a.ed = newEditor("// bpm 100\n// lead plays voice ah\nlead: seq 60 64 >> sawsynth 0.01 0.1\n")
	a.setName = "tune"
	a.writeWeb()
	b, err := os.ReadFile(filepath.Join(home, "data", "susynth", "recordings", "tune.web.glicol"))
	if err != nil || !strings.Contains(string(b), "##setBPM(100)#") {
		t.Errorf("%v\n%s\nsaid %q", err, b, lastSaid(a))
	}
	a.balanceSet()
	if !strings.Contains(lastSaid(a), "save the set first") {
		t.Errorf("an unsaved set is balanced: %q", lastSaid(a))
	}
	was := selfCommand
	defer func() { selfCommand = was }()
	selfCommand = func() (string, error) { return "", errors.New("gone") }
	a.runTool("splitting", []string{"stems", "x.wav"}, func(string) string { return "" })
	if !strings.Contains(lastSaid(a), "cannot find itself") {
		t.Errorf("%q", lastSaid(a))
	}
	sh := filepath.Join(home, "tool")
	if err := os.WriteFile(sh, []byte("#!/bin/sh\necho \"ran $*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	selfCommand = func() (string, error) { return sh, nil }
	a.laterMsgs = make(chan laterMsg, 4)
	a.runTool("balancing", []string{"balance", "-w", "f"}, func(out string) string { return "done: " + out })
	m := <-a.laterMsgs
	if m.text != "done: ran balance -w f" || m.isErr {
		t.Errorf("%+v", m)
	}
}
