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
		for _, c := range s.Chains {
			_ = s.Uses(c.Name)
			_ = s.ChainComments(c.Name)
			_, _, _ = Alone(code, "", c.Name)
			_, _, _ = Alone(code, "x: sin 1\n"+code, c.Name)
		}
		n := len(s.Lines)
		line, col = 1+abs(line)%(n+1), abs(col)%200
		_ = s.InSeq(min(line, n), col)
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
