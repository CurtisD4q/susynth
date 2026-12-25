package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modtest"
)

// Every kind of line the set's readers know says where it is changed
// without typing, or why it is typed: a new kind cannot be added without
// deciding.
func TestEveryKindOfLineHasAControl(t *testing.T) {
	kind := regexp.MustCompile(`(?m)^\s*Kind[A-Za-z]+\s+Kind\s*=\s*"([^"]+)"`)
	seen := map[string]bool{}
	glicol, err := modtest.Glicol.Source() // its own kind of line is in the module
	if err != nil {
		t.Fatal(err)
	}
	for file, least := range map[string]int{"../../kit/songmodel/model.go": 8, filepath.Join(glicol, "glicol", "comments.go"): 1, "../../kit/score/rules.go": 8} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := kind.FindAllStringSubmatch(string(src), -1)
		if len(found) < least {
			t.Fatalf("%s: only %d kinds found", file, len(found))
		}
		for _, m := range found {
			seen[m[1]] = true
			if strings.TrimSpace(lineControls[m[1]]) == "" {
				t.Errorf("a %q line (%s) has no control in lineControls: name the panel or key that writes it, or say \"typed: why\"", m[1], file)
			}
		}
	}
	for k := range lineControls {
		if !seen[k] {
			t.Errorf("lineControls has %q, which is no kind of line", k)
		}
	}
}

// What the panels do is done by a message too: each writes the line the
// panel's key writes, and what cannot be done is said.
func TestPanelMessages(t *testing.T) {
	a := testApp()
	a.ed = newEditor("// a song\n// bpm 96\n// section verse 4 bars: all\n// bus hall reverb room 0.8\n// bass through distortion distort 0.4\nbass: seq 36 _ 39 43 >> sawsynth 0.01 0.3\nkick: seq 60 _ >> bd 0.1\nloop: seq 60 >> sp \\guitar\n")
	a.lineSnap = a.ed.Lines()
	a.uiDo = make(chan func(), 64)
	send := func(addr string, args ...string) string {
		t.Helper()
		a.status = ""
		if !a.panelOSC(addr, args) {
			t.Fatalf("%s is not taken", addr)
		}
		a.pollDo()
		return a.status
	}
	for _, m := range []struct {
		addr string
		args []string
		want string
	}{
		{"/chain/bass/gain", []string{"4"}, "// bass gain +4 dB\n"},
		{"/chain/bass/plays", []string{"sfz", "piano"}, "// bass plays sfz piano\n"},
		{"/chain/bass/through", []string{"reverb", "mix", "0.2"}, "// bass through reverb mix 0.2\n"},
		{"/chain/bass/bypass", []string{"distortion"}, "// bass through distortion distort 0.4 off\n"},
		{"/chain/bass/send", []string{"hall", "0.3"}, "// bass sends 0.3 to hall\n"},
		{"/chain/bass/duck", []string{"kick", "0.6"}, "// bass ducks under kick 0.6\n"},
		{"/chain/bass/slide", []string{"0.1"}, "// bass slide 0.1\n"},
		{"/chain/bass/strum", []string{"20"}, "// bass strum 20ms\n"},
		{"/chain/bass/step", []string{"2", "38"}, "bass: seq 36 38 39 43 >>"},
		{"/chain/bass/step", []string{"1", "0"}, "bass: seq _ 38 39 43 >>"},
		{"/song/bpm", []string{"122"}, "// bpm 122\n"},
		{"/song/time", []string{"3/4"}, "// time 3/4\n"},
		{"/song/chords", []string{"Gm", "Eb"}, "// chords Gm Eb\n"},
		{"/song/chords/verse", []string{"Cm", "D"}, "// verse chords Cm D\n"},
		{"/chain/bass/follows", []string{"roots"}, "// bass follows roots\n"},
		{"/chain/bass/arp", []string{"up", "16ths"}, "// bass arp up 16ths\n"},
		{"/song/drummer", []string{"trap,", "busy", "0.7"}, "// drummer trap, busy 0.7\n"},
		{"/sample/guitar/fit", []string{"8", "beats", "to", "16ths"}, "// fit \\guitar 8 beats to 16ths\n"},
		{"/sample/guitar/slices", []string{"kick"}, "// kick plays slices of \\guitar\n"},
	} {
		said := send(m.addr, m.args...)
		if !strings.Contains(a.ed.Text(), m.want) {
			t.Errorf("%s %v: no %q in\n%s\nsaid %q", m.addr, m.args, m.want, a.ed.Text(), said)
		}
	}
	was := a.ed.Text()
	send("/chain/bass/gain", "0")
	if strings.Contains(a.ed.Text(), "gain") {
		t.Error("gain 0 leaves the line")
	}
	if !a.ed.Undo() || a.ed.Text() != was {
		t.Error("one ^Z does not take a message's change back")
	}
	for addr, want := range map[string]string{
		"/chain/nobody/gain": "no chain called nobody", "/chain/bass/gain": "from -24 to 24", "/chain/bass/wobble": "a chain takes",
		"/song/chords/bridge": "no section called bridge", "/sample/moog/fit": "no sample called moog", "/chain/bass/send": "a bus and a level",
	} {
		before := a.ed.Text()
		if said := send(addr, "99", "x"); !strings.Contains(said, want) || a.ed.Text() != before {
			t.Errorf("%s: said %q, want %q", addr, said, want)
		}
	}
	if a.panelOSC("/glicol/amp", []string{"0.2"}) || a.panelOSC("/midi/note", []string{"60"}) {
		t.Error("a message for Glicol or the MIDI device is taken")
	}
}
