package glicol

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/lang/langtest"
)

// Glicol passes what every language is held to, on the sets the program
// carries: the examples and the templates.
func TestGlicolIsALanguage(t *testing.T) {
	var sets []string
	for _, glob := range []string{"../../examples/*.glicol", "../templates/sets/*.glicol"} {
		files, _ := filepath.Glob(glob)
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			sets = append(sets, string(b))
		}
	}
	if len(sets) < 5 {
		t.Fatalf("only %d sets found to read", len(sets))
	}
	langtest.Check(t, Lang, sets...)
}

// What Lang reads is what the rest of the package reads, said in the
// interface's words; and a chain written back plays the notes it was given.
func TestGlicolAsALanguage(t *testing.T) {
	code := "// bpm 100\n// glicol: 9.9.9\nlead: speed 2.0 >> seq 60 _ 63 67 >> sawsynth 0.01 0.2 >> lpf 800 1 >> mul 0.2\n\n// a word\n~mod: sin 2\nkick: seq 60 _ >> sp \\808bd\n  >> mul 0.5\n"
	r := Lang.Read(code)
	want := lang.Reading{
		Parts:    []lang.Part{{Name: "lead", First: 3, Last: 3, Heard: true}, {Name: "~mod", First: 6, Last: 6}, {Name: "kick", First: 7, Last: 8, Heard: true}},
		Comments: []lang.Comment{{Line: 1, Text: "bpm 100"}, {Line: 2, Text: "glicol: 9.9.9"}, {Line: 5, Text: "a word"}},
		Samples:  []string{"808bd"},
	}
	if len(r.Mistakes) != 1 || r.Mistakes[0].Line != 2 {
		t.Fatalf("mistakes %+v", r.Mistakes)
	}
	r.Mistakes = nil
	if !equalReading(r, want) {
		t.Fatalf("read\n%+v\nwant\n%+v", r, want)
	}
	notes, err := Lang.PartNotes(code, "lead")
	if err != nil || notes.Beats != 2 || len(notes.Notes) != 3 || notes.Notes[2].Pitch != 67 {
		t.Fatalf("lead's notes %+v, %v", notes, err)
	}
	notes.Notes[0].Pitch = 48
	edits, err := Lang.WritePart(code, "lead", notes)
	if err != nil {
		t.Fatal(err)
	}
	now, err := lang.Apply(code, edits)
	if err != nil {
		t.Fatal(err)
	}
	if got := Parse(now).Lines[2]; got != "lead: speed 2.0 >> seq 48 _ 63 67 >> sawsynth 0.01 0.2 >> lpf 800 1 >> mul 0.2" {
		t.Fatalf("lead is written %q", got)
	}
	if _, err := Lang.WritePart(code, "kick", notes); err == nil {
		t.Fatalf("a chain over two lines was rewritten")
	}
	if _, err := Lang.PartNotes(code, "~mod"); err == nil {
		t.Fatalf("a chain that is no seq has notes")
	}
}

func equalReading(a, b lang.Reading) bool {
	if len(a.Parts) != len(b.Parts) || len(a.Comments) != len(b.Comments) || len(a.Samples) != len(b.Samples) || a.Tempo != b.Tempo || a.Input != b.Input {
		return false
	}
	for i := range a.Parts {
		if a.Parts[i] != b.Parts[i] {
			return false
		}
	}
	for i := range a.Comments {
		if a.Comments[i] != b.Comments[i] {
			return false
		}
	}
	for i := range a.Samples {
		if a.Samples[i] != b.Samples[i] {
			return false
		}
	}
	return true
}

// Glicol checks a set beyond reading it, and says so through the
// interface: the same mistakes, hints and aimless lines its own calls give.
func TestGlicolIsAChecker(t *testing.T) {
	c, ok := Lang.(lang.Checker)
	if !ok {
		t.Fatal("glicol.Lang is not a lang.Checker")
	}
	code := "// ghost sends 0.3 to hall\n// midi note 36 next section\n// lead plays Kars\n// pad plays Kars\nlead: seq 60 >> sawsynth 0.01 0.1\npad: seq 62 >> sawsynth 0.01 0.1\n"
	through := map[string][]lang.Mistake{"mistakes": c.Mistakes(code), "hints": c.Hints(code), "aimless": c.Aimless(code)}
	for name, want := range map[string][]Mistake{"mistakes": Mistakes(code), "hints": Hints(code), "aimless": MidiAimless(code)} {
		got := through[name]
		if len(got) != len(want) {
			t.Fatalf("%s: %d through the interface, %d from Glicol", name, len(got), len(want))
		}
		for i := range want {
			if got[i].Line != want[i].Line || got[i].Text != want[i].Text {
				t.Errorf("%s %d: %+v, want %+v", name, i, got[i], want[i])
			}
		}
	}
	if len(c.Mistakes(code)) == 0 || len(c.Aimless(code)) == 0 {
		t.Errorf("the set's mistakes (%d) and aimless lines (%d) should not be none", len(c.Mistakes(code)), len(c.Aimless(code)))
	}
}
