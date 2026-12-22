package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/susynth/susynth-glicol/internal/music"
	"github.com/susynth/susynth-glicol/internal/score"
)

// whole is a plan with nothing wrong in it, for tests to change.
const whole = `tempo: 92
key: F minor
section verse 8 bars
  parts: bass lead kick
  chords: Fm9 Dbmaj7 [Abadd9 Eb] Eb
section chorus 8 bars like verse
  level: +2 dB
  bass rhythm: R R R R
  lead notes: motif hook
part bass
  sound: sine, deep
  range: C1 to C2
  rhythm: R _ _ 5
  length: 80%
part lead
  sound: bell, glassy, attack 5 ms
  range: C4 to C6
  rhythm: x _ x _
  notes: tones   (guess: "sings along")
part kick
  sound: 808 kick
  rhythm: X _ x _
motif hook: C5 _ Eb5 F5 | - _ Eb5 _
`

func TestAWholePlan(t *testing.T) {
	p, problems := Read(whole)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	if p.BPM != 92 || p.Key != "F minor" || p.Bars() != 16 || p.Seconds() < 41 || p.Seconds() > 42 {
		t.Errorf("%v %v %v %v", p.BPM, p.Key, p.Bars(), p.Seconds())
	}
	if len(p.Guesses) != 1 || p.Guesses[0].Why != "sings along" || p.Guesses[0].Said != "notes: tones" {
		t.Errorf("guesses %+v", p.Guesses)
	}
	verse, chorus := p.section("verse"), p.section("chorus")
	if !slices.Equal(chorus.Chords, verse.Chords) || verse.Level != nil || *chorus.Level != 2 {
		t.Errorf("like: %+v", chorus)
	}
	a, _ := p.For(verse, "lead")
	b, _ := p.For(chorus, "lead")
	if a.Notes != "tones" || b.Notes != "motif hook" || b.Rhythm != nil {
		t.Errorf("the chorus's lead: %+v", b)
	}
	// a number wins over the word that would set the same
	if s := a.Sound; s.Set["attack"] != 5 || s.Set["decay"] != 1200 || s.Source != "synth" || s.Name != "bell" {
		t.Errorf("%+v", s)
	}
}

// What a plan does not say is not in it: no line is ever filled in.
func TestNothingIsMadeUp(t *testing.T) {
	p, _ := Read(whole)
	if p.Swing != 0 || p.Loudness != 0 || p.Drummer != "" || p.Avoid != nil || p.Title != "" {
		t.Errorf("made up: %+v", p)
	}
	for _, o := range p.Parts {
		if _, ok := o.Sound.Set["echo"]; ok || o.Slide != 0 || o.Level != 0 {
			t.Errorf("made up for %s: %+v", o.Name, o)
		}
	}
	for _, lack := range []struct{ take, want string }{
		{"tempo: 92\n", "does not say its tempo"},
		{"key: F minor\n", "does not say its key"},
		{"  sound: sine, deep\n", "part bass does not say what it sounds like"},
		{"  range: C1 to C2\n", "part bass does not say how high it plays"},
		{"  rhythm: R _ _ 5\n", "part bass does not say when it plays"},
		{"  length: 80%\n", "part bass does not say how long its notes last"},
		{"  notes: tones   (guess: \"sings along\")\n", "part lead does not say which notes it plays"},
		{"  rhythm: X _ x _\n", "part kick does not say when it plays"},
		{"  chords: Fm9 Dbmaj7 [Abadd9 Eb] Eb\n", "section verse has none"},
		{"  parts: bass lead kick\n", "does not say which parts play"},
	} {
		text := strings.Replace(whole, lack.take, "", 1)
		if text == whole {
			t.Fatalf("%q is not in the plan", lack.take)
		}
		if _, problems := Read(text); !has(problems, "error", lack.want) {
			t.Errorf("without %q: %v", lack.take, problems)
		}
	}
}

func has(problems []Problem, kind, what string) bool {
	return slices.ContainsFunc(problems, func(p Problem) bool { return p.Kind == kind && strings.Contains(p.String(), what) })
}

func TestMistakesAreNamed(t *testing.T) {
	for _, c := range []struct{ from, to, kind, want string }{
		{"tempo: 92", "tempo: fast", "error", "not \"fast\""},
		{"tempo: 92", "tempo: 92\ntempo: 93", "error", "said already, on line 1"},
		{"key: F minor", "key: sad", "error", "is not a key"},
		{"Dbmaj7", "Hb", "error", "\"Hb\" is not a chord"},
		{"[Abadd9 Eb]", "[Abadd9 Eb", "error", "never closed"},
		{"sine, deep", "sine, deap", "error", "did you mean deep?"},
		{"sine, deep", "sine, saw", "error", "names two"},
		{"sine, deep", "deep", "error", "not what makes it"},
		{"sine, deep", "sine, dark, bright", "error", "dark and bright both set the high cut"},
		{"attack 5 ms", "attack 5", "error", "does not say its unit"},
		{"attack 5 ms", "attack 5 Hz", "error", "attack is in ms, not hz"},
		{"attack 5 ms", "attack 90 s", "error", "goes from"},
		{"sine, deep", "sine, low cut 900 Hz, high cut 300 Hz", "error", "nothing would be left"},
		{"sine, deep", "sine, nostalgic", "error", "nostalgic is a mood, not a sound"},
		{"range: C1 to C2", "range: F1 to C2", "error", "has no Db between F1 and C2"},
		{"range: C1 to C2", "range: C2 to C1", "error", "lowest"},
		{"rhythm: R _ _ 5", "rhythm: R _ x 5", "error", "mixes x with notes of the chord"},
		{"rhythm: R _ _ 5", "rhythm: R _ _ 7", "error", "asks for the 7 of"},
		{"rhythm: R _ _ 5", "rhythm: - R", "error", "nothing for a - to hold"},
		{"rhythm: R _ _ 5", "rhythm: _ _", "error", "every step is a rest"},
		{"rhythm: X _ x _", "rhythm: R _ x _", "error", "no notes to choose"},
		{"notes: motif hook", "notes: motif hok", "error", "no motif called hok"},
		{"motif hook: C5", "motif hook: C7", "error", "outside part lead's range"},
		{"motif hook: C5", "motif hook: E5", "note", "is not in F minor"},
		{"parts: bass lead kick", "parts: bass lead kick bas", "error", "no such part. Fix: did you mean bass?"},
		{"like verse", "like vers", "error", "no section vers"},
		{"level: +2 dB", "level: loud", "error", "goes from -24 dB"},
		{"level: +2 dB", "out: kick", "error", "who stops, and for how long"},
		{"level: +2 dB", "enter: kick bar 9", "error", "which bar"},
		{"level: +2 dB", "enter: pad bar 2", "error", "pad is not one of its parts"},
		{"level: +2 dB", "range: C1 to C2", "error", "does not say whose"},
		{"level: +2 dB", "drummer: dril", "error", "did you mean drill?"},
		{"tempo: 92", "tempo: 92\navoid: kick", "error", "part kick is a kick, which the plan avoids"},
		{"tempo: 92", "tempo: 92\navoid: more than 2 parts", "error", "has 3 parts"},
		{"tempo: 92", "tempo: 92\navoid: sine", "error", "part bass sounds sine"},
		{"tempo: 92", "tempo: 92\navoid: notes above C5", "error", "goes up to C6"},
		{"tempo: 92", "tempo: 92\navoid: boredom", "error", "cannot be checked"},
		{"tempo: 92", "tempo: 92\norder: verse bridge", "error", "bridge, which is not a section"},
		{"tempo: 92", "tempo: 92\norder: verse", "note", "chorus is never played"},
		{"part kick", "part boom", "error", "does not say what its job is"},
		{"(guess: \"sings along\")", "(guess)", "error", "what it was guessed from"},
		{"length: 80%", "length: long", "error", "is not a length"},
		{"length: 80%", "length:", "error", "says nothing"},
		{"length: 80%", "lenght: 80%", "error", "did you mean length?"},
	} {
		text := strings.Replace(whole, c.from, c.to, 1)
		if text == whole {
			t.Fatalf("%q is not in the plan", c.from)
		}
		p, problems := Read(text)
		if !has(problems, c.kind, c.want) {
			t.Errorf("%s: want %s %q, got %v", c.to, c.kind, c.want, problems)
		}
		if Failed(problems) != (c.kind == "error") {
			t.Errorf("%s: failed %v: %v", c.to, Failed(problems), problems)
		}
		_ = p.Seconds()
	}
}

// Every word means settings that are read, moods and styles name things that
// are there, and no name means two things of one kind.
func TestTheDictionary(t *testing.T) {
	seen := map[string]bool{}
	for _, w := range dictionary {
		if seen[w.Kind+w.Name] || w.Means == "" || w.Like == "" {
			t.Errorf("%+v is there twice, or half said", w)
		}
		seen[w.Kind+w.Name] = true
		switch w.Kind {
		case "sound":
			if _, p := readSound(w.Name); p != nil {
				t.Errorf("%s: %v", w.Name, p)
			}
		case "word":
			s, p := readSound("saw, " + w.Name)
			if p != nil || len(s.Set) != len(splitItems(w.Means)) {
				t.Errorf("%s: %v %v", w.Name, s.Set, p)
			}
		case "mood", "style":
			f := strings.Fields(strings.ReplaceAll(w.Means, ",", ""))
			lo, ok1 := number(f[1])
			hi, ok2 := number(f[3])
			if f[0] != "tempo" || !ok1 || !ok2 || lo >= hi {
				t.Errorf("%s has no tempo: %s", w.Name, w.Means)
			}
			if _, parts, ok := strings.Cut(w.Means, "parts "); ok {
				for _, n := range strings.Fields(parts) {
					if _, ok := Jobs[n]; !ok {
						t.Errorf("style %s has %s, which is no job", w.Name, n)
					}
				}
			}
		default:
			t.Errorf("%+v", w)
		}
	}
	for _, s := range score.Styles() {
		if w, ok := find("style", s); !ok || !strings.Contains(w.Like, "drummer "+s) {
			t.Errorf("the drummer's %s has no style", s)
		}
	}
}

// The instructions name every line and setting there is, and their own
// examples are read.
func TestTheInstructions(t *testing.T) {
	for _, k := range slices.Concat(songKeys, sectionKeys, partKeys) {
		if !strings.Contains(Format, k+":") {
			t.Errorf("format.txt does not say %s:", k)
		}
	}
	if len(music.ScaleNames()) == 0 {
		t.Error("no scales")
	}
}

func TestTheExamplePlans(t *testing.T) {
	files, _ := filepath.Glob("../../examples/plans/*.plan")
	if len(files) < 2 {
		t.Fatal("no example plans")
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, problems := Read(string(b)); len(problems) > 0 {
			t.Errorf("%s: %v", f, problems)
		}
	}
}

// The most a plan can hold is still read in a moment.
func TestTheLongestPlanIsQuick(t *testing.T) {
	var b strings.Builder
	b.WriteString("tempo: 100\nkey: C major\navoid: " + strings.Repeat("hat, ", 31) + "saw\n")
	parts := ""
	for i := range maxParts {
		parts += fmt.Sprintf(" bass%d", i)
	}
	for i := range maxSections {
		fmt.Fprintf(&b, "section s%d 8 bars\nparts:%s\nchords: C F G C\n", i, parts)
	}
	for i := range maxParts {
		fmt.Fprintf(&b, "part bass%d\nsound: sine, warm\nrange: C1 to C3\nlength: 80%%\nrhythm: %s\n", i, strings.Repeat("R ", maxCells))
	}
	for b.Len() < maxText-2000 {
		b.WriteString("motif m" + fmt.Sprint(b.Len()) + ": " + strings.Repeat("C4 D4 | ", 200) + "E4\n")
	}
	at := time.Now()
	Read(b.String())
	if d := time.Since(at); d > 30*time.Second { // half a second here; many times that under the race detector
		t.Errorf("it took %v", d)
	}
	t.Log(time.Since(at))
}

// A plan can be from anywhere: whatever it is, it is read or refused.
func FuzzRead(f *testing.F) {
	f.Add(whole)
	f.Add("section a 1 bars like a\nparts: a a\nout: a for the last beat\npart a\nsound: plugin \"\nrhythm: |\nmotif a: - | _")
	f.Add("tempo: 1/0\nswing: 58% of 16ths\ntime: 7/8\nsection b 2 bars\nchords: [C/E F]*2 G*9999\nenter: a bar 2")
	f.Fuzz(func(t *testing.T, text string) {
		p, problems := Read(text)
		_, _ = p.Seconds(), Failed(problems)
		for _, pr := range problems {
			if pr.What == "" || pr.Line < 0 || pr.Line > strings.Count(text, "\n")+1 {
				t.Errorf("%+v", pr)
			}
		}
	})
}
