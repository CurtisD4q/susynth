package music

import (
	"fmt"
	"strings"
	"testing"
)

func TestChords(t *testing.T) {
	for name, want := range map[string]string{
		"C":      "[48 52 55]",
		"Cm":     "[48 51 55]",
		"c":      "[48 52 55]",
		"Cmaj7":  "[48 52 55 59]",
		"CM7":    "[48 52 55 59]",
		"Cm7":    "[48 51 55 58]",
		"C7":     "[48 52 55 58]",
		"F#m7b5": "[54 57 60 64]",
		"Bb":     "[58 62 65]",
		"bb":     "[58 62 65]",
		"Bbm":    "[58 61 65]",
		"Bdim":   "[59 62 65]",
		"Eaug":   "[52 56 60]",
		"Asus4":  "[57 62 64]",
		"G5":     "[55 62]",
		"D9":     "[50 54 57 60 64]",
		"C/E":    "[40 48 52 55]",
		"Am/C":   "[48 57 60 64]",
		"C/C":    "[36 48 52 55]",
		"CMAJ7":  "[48 52 55 59]",
		"Cmin7":  "[48 51 55 58]",
		"Cb":     "[47 51 54]",
		"E♭m":    "[51 54 58]",
	} {
		c, err := ParseChord(name, ChordOctave)
		if err != nil || fmt.Sprint(c.Notes) != want {
			t.Errorf("%s: %v %v, want %s", name, c.Notes, err, want)
		}
	}
	for _, name := range []string{"", "H", "Cx", "C/", "C/x", "C/Em", "7", "Cm77"} {
		if c, err := ParseChord(name, ChordOctave); err == nil {
			t.Errorf("%q is a chord: %v", name, c.Notes)
		}
	}
	if _, err := ParseChord("C13", 8); err == nil {
		t.Error("a chord above the highest MIDI note")
	}
}

func TestWhatALineNames(t *testing.T) {
	w, err := Parse(" Am F  C G ")
	if err != nil || len(w.Chords) != 4 || w.Scale != nil || fmt.Sprint(w.Chords[1].Notes) != "[53 57 60]" {
		t.Fatalf("%+v %v", w, err)
	}
	w, err = Parse("Cm7 @2")
	if err != nil || fmt.Sprint(w.Chords[0].Notes) != "[36 39 43 46]" {
		t.Fatalf("%+v %v", w, err)
	}
	for text, want := range map[string]string{
		"D dorian":            "D dorian: D E F G A B C [62 64 65 67 69 71 72 74]",
		"c major":             "C major: C D E F G A B [60 62 64 65 67 69 71 72]",
		"Bb Major":            "Bb major: Bb C D Eb F G A [70 72 74 75 77 79 81 82]",
		"F# minor pentatonic": "F# minor pentatonic: F# A B C# E [66 69 71 73 76 78]",
		"A blues@3":           "A blues: A C D D# E G [57 60 62 63 64 67 69]",
		"F major":             "F major: F G A Bb C D E [65 67 69 70 72 74 76 77]",
	} {
		w, err := Parse(text)
		if err != nil || w.Scale == nil {
			t.Errorf("%s: %v", text, err)
			continue
		}
		if got := fmt.Sprintf("%s: %s %v", w.Scale.Name, strings.Join(w.Scale.Letters, " "), w.Scale.Notes); got != want {
			t.Errorf("%s:\n got %s\nwant %s", text, got, want)
		}
	}
	for text, why := range map[string]string{
		"":           "name a chord",
		"Cm7 @x":     "after @ comes an octave",
		"D dorain":   "no scale is called \"dorain\"",
		"X dorian":   "is not a note's name to begin a scale on",
		"Cm dorian":  "is not a note's name to begin a scale on",
		"Am Fx":      "no kind of chord is written \"x\"",
		"C major @9": "after @ comes an octave",
	} {
		if _, err := Parse(text); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v, want %q", text, err, why)
		}
	}
	if len(ScaleNames()) < 15 || Name(61, false) != "C#" || Name(61, true) != "Db" || Name(-1, false) != "B" {
		t.Error("names")
	}
}

// Whatever is typed at the question, it is read without a panic, and what
// is read is notes a MIDI note can be.
func FuzzWhatIsTyped(f *testing.F) {
	for _, seed := range []string{"Cm7", "Am F C G", "D dorian", "F# blues @2", "", "/", "C/", "♭", "c♯m/♭", "@", "C @-1", "B#13 @8", "H x @"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		w, err := Parse(text)
		if err != nil {
			return
		}
		notes := []int{}
		if w.Scale != nil {
			notes = append(notes, w.Scale.Notes...)
		}
		for _, c := range w.Chords {
			notes = append(notes, c.Notes...)
		}
		if len(notes) == 0 {
			t.Fatalf("%q names nothing, and no error", text)
		}
		for _, n := range notes {
			if n < 0 || n > 127 {
				t.Fatalf("%q has the note %d", text, n)
			}
		}
	})
}
