package glicol

import (
	"strings"
	"testing"
)

const scoredSet = `// section a 1 bars: all
// section b 3 bars: all
// chords C F
// pad follows chords
// bass follows roots
// b chords Gm7
pad: seq 60 >> sawsynth 0.1 1
  >> lpf 900.0 1.0
bass: speed 2 >> seq 36 _ >> sawsynth 0.01 0.1
kick: seq 60 60 >> bd 0.2`

func TestScoreFor(t *testing.T) {
	a := ScoreFor(scoredSet, "a", 120, 0, nil, 0)
	lines := strings.Split(a.Code, "\n")
	// the lines keep their numbers, and what no line shapes is as it was
	if n := strings.Count(scoredSet, "\n"); lines[n] != "kick: seq 60 60 >> bd 0.2" || lines[7] != "" {
		t.Errorf("lines moved:\n%s", a.Code)
	}
	// as many voices as the fullest chord of any section, from the start
	for _, want := range []string{
		"pad: ~pad__s0v0 >> add ~pad__s0v1 >> add ~pad__s0v2 >> add ~pad__s0v3 >> mul 0.577 >> lpf 900.0 1.0",
		"~pad__s0v3: speed 0.5 >> seq _ >> sawsynth 0.1 1",
		"bass: speed 0.5 >> seq 36 36 41 41 >> sawsynth 0.01 0.1",
	} {
		if !strings.Contains(a.Code, want) {
			t.Errorf("no %q in\n%s", want, a.Code)
		}
	}
	// section b: the same chains, other notes
	b := ScoreFor(scoredSet, "b", 120, 4, a, 4)
	if !strings.Contains(b.Code, "bass: speed 1.0 >> seq 31 31 >> sawsynth") || b.Fresh(a) {
		t.Errorf("section b:\n%s", b.Code)
	}
	// and a again, on beat 16: its 2-bar round begins there
	c := ScoreFor(scoredSet, "a", 120, 20, b, 20)
	if !strings.Contains(c.Code, "bass: speed 0.5 >> seq 41 41 36 36 >> sawsynth") {
		t.Errorf("turned to the clock: its seqs are 5 bars in:\n%s", c.Code)
	}
	// run again with other voices, a chain is new to Glicol
	d := ScoreFor(strings.Replace(scoredSet, "Gm7", "Gm", 1), "a", 120, 20, c, 24)
	if !d.Fresh(c) || !strings.Contains(d.Code, "~pad__s1v2:") {
		t.Errorf("other voices:\n%s", d.Code)
	}
	if m := Mistakes(scoredSet); len(m) != 0 {
		t.Errorf("mistakes: %v", m)
	}
}

// A chord is one note to vel, in whatever key.
func TestScoredSteps(t *testing.T) {
	sc := ScoreFor("// chords C\n// pad follows chords\n// pad vel 127 64\npad: seq 60 60 >> sawsynth 0.1 1", "", 120, 0, nil, 0)
	sc.Key = 2
	st := sc.Steps(120)["pad"]
	if len(st.Steps) != 6 {
		t.Fatalf("%+v", st)
	}
	for i, s := range st.Steps {
		if want := []float64{1, 64.0 / 127}[i/3]; s.Level != want || s.At != float64(i/3)/2 {
			t.Errorf("step %d: %+v", i, s)
		}
	}
	if _, ok := st.Find(0, st.Steps[0].Note, 0.001); !ok || (st.Steps[0].Note-2)%12 != 7 {
		t.Errorf("in its key: %+v", st.Steps[0])
	}
}

// What is written as a seq reads back as what it was.
func TestWriteSeqReadsBack(t *testing.T) {
	for _, src := range []string{"seq 60", "seq 60 _ 62_64 _65", "speed 0.25 >> seq 60 _ _ 61 _ 62 _", "speed 2 >> seq ~a 60"} {
		w, err := Parse("a: " + src + " >> sawsynth 0.1 1").part("a")
		if err != nil {
			t.Fatal(src, err)
		}
		again, err := Parse("a: " + writeSeq(w.part) + " >> sawsynth 0.1 1").part("a")
		if err != nil || again.part.Beats != w.part.Beats || len(again.part.Notes) != len(w.part.Notes) {
			t.Fatalf("%s became %s (%v)", src, writeSeq(w.part), err)
		}
		for i, n := range w.part.Notes {
			if m := again.part.Notes[i]; m.Pitch != n.Pitch || m.Ref != n.Ref || m.At-n.At > 1e-6 || n.At-m.At > 1e-6 {
				t.Errorf("%s became %s", src, writeSeq(w.part))
			}
		}
	}
}

// Comments are read the same under another language's mark.
func TestCommentsUnderAnotherMark(t *testing.T) {
	set := []string{"bpm 90", "lead gain +6 dB", "a b sends 0.3 to hall", "chords Am F", `set "Kars" "Release" 0.5`}
	names := map[string]bool{"a": true, "b": true}
	read := func(mark string) (out []string) {
		var lines []string
		for _, l := range set {
			lines = append(lines, mark+" "+l)
		}
		said, _ := readComments(lines, mark, names)
		for _, c := range said {
			out = append(out, string(c.Kind)+" "+c.Text+" "+strings.Join(c.m, "|"))
		}
		return out
	}
	want := strings.Join(read("//"), "\n")
	if len(strings.Split(want, "\n")) != 6 {
		t.Fatal(want)
	}
	for _, mark := range []string{"#", "--", ";;"} {
		if got := strings.Join(read(mark), "\n"); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", mark, got, want)
		}
	}
}

func TestDrummerInGlicol(t *testing.T) {
	code := `// section a 4 bars: all
// a key +2
// drummer rock, busy 0, kick ~kt
~kt: speed 1 >> seq 60 _
~snare: noiz 1 >> mul 0.1
snare: seq 60 >> sn 0.1
clap: seq 65 >> sawsynth 0.01 0.1
drums: seq 60 60 >> bd 0.1
out: ~kt >> add ~snare`
	sc := ScoreFor(code, "a", 120, 0, nil, 0)
	for _, want := range []string{
		"~snare: noiz 1 >> mul 0.1\n",                    // mixed some other way: left alone
		"drums: seq 60 60 >> bd 0.1\n",                   // no kit
		"snare: speed 0.25 >> seq _ 60 _ 60",             // Glicol's drum: no key moves it
		"clap: speed 0.25 >> seq _ 63 _ 63",              // moved back by the key that moves it
		"~kt: speed 0.25 >> seq 58 58 58 58 58 58 58 58", // a seq alone
	} {
		if !strings.Contains(sc.Code, want) {
			t.Errorf("no %q in\n%s", want, sc.Code)
		}
	}
	sc.Key = 2
	if st := sc.Steps(120)["snare"]; len(st.Steps) != 8 || st.Steps[0].Note != 60 || st.Steps[0].Level != 1 {
		t.Errorf("snare: %+v", st.Steps)
	}
	if m := Mistakes(code); len(m) != 0 {
		t.Error(m)
	}
	if m := Mistakes("// drummer rock\nlead: seq 60 >> sawsynth 0.1 0.1"); len(m) != 1 || !strings.Contains(m[0].Text, "finds no drums") {
		t.Error(m)
	}
}
