package roll

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/music"
	"github.com/susynth/susynth-glicol/internal/plan"
)

const loose = `idea: waiting for a train
style: %s
tempo: 142   (guess: "x")
key: %s   (guess: "x")
section intro 4 bars   (guess: not given)
  parts: keys
section verse 8 bars   (guess: not given)
  parts: keys bass kick hat
section hook 8 bars   (guess: not given)
  parts: keys bass kick hat lead
part keys
part bass
part kick
part hat
part lead
`

// Whatever the style and the number: no more than half is chance's, what is
// rolled is in the plan and marked, the plan is no more wrong than it was,
// and the same number is the same roll.
func TestEveryRollIsAPlan(t *testing.T) {
	keys := []string{"G minor", "Eb major", "A phrygian", "D dorian", "F# minor", "C minor pentatonic", "B harmonic minor"}
	for style := range tastes {
		counts := make([]int, 13)
		progressions := map[string]bool{}
		for song := 1; song <= 150; song++ {
			text := fmt.Sprintf(loose, cmp.Or(style, "polka"), keys[song%len(keys)])
			_, before := plan.Read(text)
			r, err := Plan(text, song)
			if err != nil {
				t.Fatal(err)
			}
			again, _ := Plan(text, song)
			if again.Plan != r.Plan {
				t.Fatalf("%s %d rolls two ways", style, song)
			}
			counts[len(r.Touched)-1]++ // but for the key
			if !slices.Contains(r.Touched, home) {
				t.Errorf("%s %d: the key was not rolled", style, song)
			}
			if len(r.Touched)-1 > r.Of/2 {
				t.Errorf("%s %d: %d of %d", style, song, len(r.Touched), r.Of)
			}
			p, after := plan.Read(r.Plan)
			wrong := errorsOf(before)
			for _, e := range errorsOf(after) {
				if !slices.Contains(wrong, e) {
					t.Fatalf("%s %d: %s in\n%s", style, song, e, r.Plan)
				}
			}
			if p.Song != song || p.Rolls != len(p.Rolled) || (len(r.Touched) > 0) != (p.Rolls > 0) {
				t.Fatalf("%s %d: %d marked, %d said, in\n%s", style, song, len(p.Rolled), p.Rolls, r.Plan)
			}
			for _, a := range r.Touched {
				if a != home && tastes[style].odds[a] == 0 {
					t.Errorf("%s has no %s, and it was rolled", style, a)
				}
			}
			if slices.Contains(r.Touched, chords) {
				for _, l := range r.Lines {
					if strings.Contains(l, "chords:") {
						progressions[l] = true
					}
				}
			}
			if _, err := Plan(r.Plan, song+1); err == nil {
				t.Fatal("rolled twice")
			}
			for _, l := range p.Rolled { // taken out, it is missed
				_, ps := plan.Read(strings.Replace(r.Plan, l.Said+mark, "", 1))
				if !plan.Failed(ps) {
					t.Errorf("%q was taken out and nothing is said", l.Said)
				}
				break
			}
		}
		if counts[0] == 0 || counts[0] > 40 || counts[1]+counts[2]+counts[3] < 75 {
			t.Errorf("%s: how many are chance's: %v", style, counts)
		}
		if n := len(progressions); n < 10 && style != "techno" {
			t.Errorf("%s: %d progressions in 150 songs", style, n)
		}
	}
}

// What was asked for stays: a plan with every line said has none changed.
func TestWhatIsSaidIsNotRolled(t *testing.T) {
	said := strings.ReplaceAll(fmt.Sprintf(loose, "rock", "E minor"), "   (guess: not given)", "")
	said = strings.Replace(said, "section verse 8 bars\n", "section verse 8 bars\n  chords: Em C\n  level: -2 dB\n  out: keys for the last beat\n  enter: hat bar 3\n", 1)
	for song := 1; song <= 200; song++ {
		r, err := Plan(said, song)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Split(strings.TrimSpace(said), "\n") {
			if !strings.Contains(l, "(guess") && !strings.Contains(r.Plan, l+"\n") {
				t.Fatalf("song %d changed %q:\n%s", song, l, r.Plan)
			}
		}
		for _, a := range r.Touched {
			if slices.Contains([]string{order, length, pause, ending}, a) {
				t.Errorf("song %d: the structure was asked for, and its %s was rolled", song, a)
			}
		}
	}
}

func TestChordsAreSpelledAndInKey(t *testing.T) {
	for words, want := range map[string]string{"G minor": "Eb", "F minor": "Db", "E minor": "C", "D dorian": "F", "Bb major": "Eb", "F# minor": "D", "C harmonic minor": "Ab"} {
		k, ok := keyOf(words)
		if !ok {
			t.Fatal(words)
		}
		var all []string
		for d := range 7 {
			for thick := 3; thick <= 5; thick++ {
				c := k.chord(d, thick)
				ch, err := music.ParseChord(c, 3)
				if err != nil {
					t.Fatal(err)
				}
				for _, n := range ch.Notes {
					if !slices.Contains(k.notes, n%12) {
						t.Errorf("%s has a note outside %s", c, words)
					}
				}
				all = append(all, c)
			}
		}
		if !slices.Contains(all, want) {
			t.Errorf("%s: no %s in %v", words, want, all)
		}
	}
	for name, want := range map[string]string{"Drill": "drill", "UK drill": "drill", "lo-fi": "lofi", "hip-hop": "hiphop", "sad pop": "pop", "polka": ""} {
		if _, got := tasteOf(name); got != want {
			t.Errorf("%s is %q, want %q", name, got, want)
		}
	}
}

// The key and the tempo move only where they were guessed, the chords guessed
// go with the key, and the tempo stays where its style is.
func TestKeyAndTempo(t *testing.T) {
	const guessedChords = "  chords: Gm*2 [Eb Bb/D] F#dim   (guess: \"dark\")\n"
	text := strings.ReplaceAll(fmt.Sprintf(loose, "drill", "G minor"), `"x"`, `"drill"`)
	text = strings.Replace(text, "section hook 8 bars   (guess: not given)\n", "section hook 8 bars   (guess: not given)\n"+guessedChords, 1)
	keys, tempos := map[string]int{}, map[float64]int{}
	for song := 1; song <= 300; song++ {
		r, err := Plan(text, song)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := plan.Read(r.Plan)
		keys[p.Key]++
		tempos[p.BPM]++
		if p.BPM < 138 || p.BPM > 146 {
			t.Errorf("song %d: drill at %g", song, p.BPM)
		}
		if p.Key == "A minor" && !slices.Contains(r.Touched, chords) && !slices.Contains(r.Touched, turn) && !slices.Contains(r.Touched, pace) &&
			!strings.Contains(r.Plan, "chords: Am*2 [F C/E] G#dim ") {
			t.Errorf("song %d: its chords did not go with it:\n%s", song, r.Plan)
		}
	}
	for k, n := range keys { // 25 each, if chance were even
		if n < 9 || n > 45 {
			t.Errorf("%s came %d times of 300", k, n)
		}
	}
	if len(keys) != 12 || len(tempos) < 8 {
		t.Errorf("keys %v, tempos %v", keys, tempos)
	}
	for _, fixed := range []string{
		strings.NewReplacer(`G minor   (guess: "drill")`, "G minor", `142   (guess: "drill")`, "142").Replace(text),
		text + "motif a: G4 _ D5 _   (guess: \"dark\")\n",
		strings.Replace(text, guessedChords, "  chords: Gm Eb\n", 1),
	} {
		for song := 1; song <= 50; song++ {
			if r, err := Plan(fixed, song); err != nil || slices.Contains(r.Touched, home) {
				t.Fatalf("song %d: %v, the key moved in\n%s", song, err, fixed)
			} else if strings.Contains(fixed, "142\n") && slices.Contains(r.Touched, speed) {
				t.Fatalf("song %d: a tempo asked for moved", song)
			}
		}
	}
	slow := strings.Replace(text, `142   (guess: "drill")`, `120   (guess: "slow")`, 1)
	for song := 1; song <= 80; song++ {
		r, _ := Plan(slow, song)
		if p, _ := plan.Read(r.Plan); p.BPM < 114 || p.BPM > 126 {
			t.Errorf("song %d: slow is %g", song, p.BPM)
		}
	}
}
