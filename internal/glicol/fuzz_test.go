package glicol

import (
	"strings"
	"testing"
)

// Whatever text is given for a set, reading it, and everything that is
// worked out from the reading, ends without a panic: the editor reads the
// code at every key.
func FuzzReadingAnyText(f *testing.F) {
	for _, seed := range []string{
		band, threeLines, twoChains,
		"// bpm 12o\n// Section a 4 bars: x\n// bus b reverb room\n// x sends 1 to\n// move 1 set \"a\" \"b\" c\n",
		"a: seq 60_ _~a~ 6_0 >> sp \\k\r\n~a: choose\r\n  >> \n: :\n~: x\n",
		"// swing 62 16\n// humanise 9 level 30\n// a swing 75\n// a vel 1 - 127\n// a len 0.5 - 64\na: speed 2 >> seq 60 _61 ~b_ 6_0_62 >> sawsynth 0.01 0.1\n~b: choose 60 0\n",
		"// section a 2 bars: x y\n// a tempo 90\n// a key -3\n// section b 1 bar: all\n// b key +30\n// c tempo 1\n// song repeat\nx: seq 60 2 >> sawsynth 0.1 0.1\ny: seq 60 >> bd 0.1\n// move 2 level x 0.5 over 1\n// move 0 mute y on\n// move 1 set \"a b\" \"c\" 1\n",
		"// swing 50.5 8\n// ~n humanise 50\n// x vel\n// a len 0 .\na: ~n >> bd 0.1\nb: ~n >> sn 0.1\n~n: seq 60 60 60 60 60 60 60\n",
		"a: sin 440; b: sin 2\n`\na: x\n", "é: seq ☃ 60\n// é sends 0.5 to é\n", "", "\n\n", "//", "a:", "a: seq", "a: seq ",
	} {
		f.Add(seed, 0, 0)
	}
	f.Fuzz(func(t *testing.T, code string, line, col int) {
		if len(code) > 4000 {
			return // every chain is run alone below: a long text is only slow
		}
		s := Parse(code)
		_ = SeqSteps(code)
		_, _ = Split(code, 3, nil)
		_ = MixOut(code, code)
		_ = SeqStepsAt(code, 0)
		_ = SeqStepsAt(code, 999)
		_, _ = Lift(code, "a")
		for _, k := range []int{-24, 1, 24} {
			if keyed, _ := Keyed(code, k); strings.Count(keyed, "\n") != strings.Count(strings.ReplaceAll(code, "\r", ""), "\n") && keyed != code {
				t.Fatalf("a key changed the number of lines of %q", code)
			}
		}
		_ = s.Song.Seconds(120)
		for i := range s.Song.Sections {
			for _, c := range s.Heard {
				if r, err := s.ToggleInSection(i, c); err == nil {
					_ = r.Text()
				}
			}
			for _, try := range []func() (*Rewrite, error){
				func() (*Rewrite, error) { return s.SetSectionBars(i, 3) },
				func() (*Rewrite, error) { return s.SetSectionTempo(i, 99) },
				func() (*Rewrite, error) { return s.SetSectionTempo(i, 0) },
				func() (*Rewrite, error) { return s.SetSectionKey(i, 2) },
				func() (*Rewrite, error) { return s.SetSectionKey(i, 0) },
				func() (*Rewrite, error) { return s.DeleteSection(i) },
				func() (*Rewrite, error) { return s.MoveSection(i, 1) },
				func() (*Rewrite, error) { return s.RenameSection(i, "zz") },
				func() (*Rewrite, error) { r, _, err := s.AddSection(i); return r, err },
			} {
				if r, err := try(); err == nil {
					_ = Parse(r.Text()).Song
				}
			}
		}
		if r, _, err := s.AddSection(0); err == nil {
			_ = r.Text()
		}
		for _, what := range []string{"level a", "next section", "sets ~a 0 1", ""} {
			if r, err := s.SetMidi(true, 20, what); err == nil {
				_ = r.Text()
			}
		}
		for _, m := range s.MidiMaps {
			_ = m.Text()
		}
		for _, c := range s.Heard {
			if r, err := s.SetMidiPlay(c, len(c)%2 == 0); err == nil {
				_ = r.Text()
			}
		}
		for _, c := range s.Heard {
			takes, _ := s.PlayedTakes(c)
			for _, tk := range takes {
				if r, err := s.UseTake(c, tk.N); err == nil {
					_ = r.Text()
				}
			}
			seq, vel, _ := TakeSeq([]HandNote{{Beat: float64(line), Note: col % 128, Velocity: col}, {Beat: -1, Note: 60, Velocity: 300}}, TakeBars(float64(col), 4), 4)
			if r, _, err := s.AddTake(c, seq, vel, float64(col%3)); err == nil {
				// a chord's notes past the first are chains of their own (~av2)
				extra := func(set *Set) (n int) {
					for _, x := range set.Chains {
						if !strings.HasPrefix(x.Name, "~"+strings.TrimPrefix(c, "~")+"v") {
							n++
						}
					}
					return n
				}
				if again := Parse(r.Text()); extra(again) != extra(s) {
					t.Fatalf("a take changed the chains of %q:\n%s", code, r.Text())
				}
			}
		}
		for _, target := range s.Targets() {
			on := s.MovesOn(target)
			_, _ = ValueAt(on, 3)
			if m, err := ReadTarget(target); err != nil || m.Target() != target {
				t.Fatalf("the control %q is not read as it is written: %q %v", target, m.Target(), err)
			}
		}
		for _, m := range s.Moves {
			if again := Parse(moveText(m)).Moves; len(again) != 1 || moveText(again[0]) != moveText(m) {
				t.Fatalf("the move %+v is written %q, which is read %+v", m, moveText(m), again)
			}
			if r, err := s.SetMove(m); err == nil {
				_ = r.Text()
			}
			if r, err := s.AddMove(m); err == nil {
				_ = r.Text()
			}
			if r, err := s.DeleteMove(m.Line); err == nil {
				_ = r.Text()
			}
		}
		_ = FitIn(code, code)
		g := Grooved(code, 120)
		if strings.Count(g, "\n") != strings.Count(code, "\n") {
			t.Fatalf("the groove changed the number of lines of %q:\n%q", code, g)
		}
		if again := Grooved(g, 120); again != g {
			t.Fatalf("the groove was put on twice: %q\nonce:  %q\ntwice: %q", code, g, again)
		}
		for _, c := range s.Chains {
			_ = s.Uses(c.Name)
			_ = s.ChainComments(c.Name)
			_ = s.GrooveOf(c.Name)
			_ = s.NoteCount(c.Name)
			_, _, _ = Alone(code, "", c.Name)
			_, _, _ = Alone(code, "x: sin 1\n"+code, c.Name)
		}
		n := len(s.Lines)
		line, col = 1+abs(line)%(n+1), abs(col)%200
		_ = s.InSeq(min(line, n), col)
		_, _, _, _ = s.NoteAt(min(line, n), col)
		if r, _, err := s.Transpose(1, n, 1); err == nil {
			if strings.Count(r.Text(), "\n") != strings.Count(strings.ReplaceAll(code, "\r", ""), "\n") {
				t.Fatalf("transposing changed the number of lines of %q", code)
			}
		}
		r := s.Rewrite()
		r.TypeNotes(min(line, n), col, []int{60, 64})
		r.SetSpan(line, col, col+1, "x")
		r.Above(line, "// above")
		r.AboveChain("a", "// a")
		r.Append(true, "z: sin 1")
		_ = r.Where(line)
		_ = r.Text()
	})
}

func abs(n int) int {
	if n < 0 {
		if n == -n { // the least int
			return 0
		}
		return -n
	}
	return n
}

// What Glicol says against a line is put into plain words whatever the
// line and the place in it.
func FuzzExplain(f *testing.F) {
	f.Add("expected [node], and not [number]", "a: sawsinth 0.1 >> mul", 3)
	f.Add("expected []", "", 0)
	f.Add("sendpass: no", "é ☃", 99)
	f.Fuzz(func(t *testing.T, msg, line string, col int) {
		_ = Explain(msg, line, col)
		_ = Advise(msg)
		_, _, _ = FXOpts(line)
	})
}
