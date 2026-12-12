package ui

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
)

func TestNumberAt(t *testing.T) {
	for _, c := range []struct {
		line string
		col  int
		want string
	}{
		{"  play 60, amp: 0.8", 8, "60"},
		{"  play 60, amp: 0.8", 9, "60"}, // just after it
		{"  play 60, amp: 0.8", 17, "0.8"},
		{"  sleep 0.25", 12, "0.25"},
		{"  play :e3", 9, ""},
		{"  sample :drum_tom2", 18, ""},
		{"  pan: -0.5", 8, "-0.5"},
		{"  x = a - 5", 11, "5"},
		{"  3.times do", 2, "3"},
		{"  play 60", 3, ""},
	} {
		s, e, ok := numberAt([]rune(c.line), c.col)
		got := ""
		if ok {
			got = c.line[s:e]
		}
		if got != c.want {
			t.Errorf("%q at %d: %q, want %q", c.line, c.col, got, c.want)
		}
	}
	for _, c := range []struct {
		in  string
		dir int
		big bool
		out string
	}{
		{"60", 1, false, "61"}, {"60", -1, true, "50"}, {"0.8", 1, false, "0.9"},
		{"0.25", -1, false, "0.24"}, {"0.1", -1, false, "0.0"}, {"-0.5", 1, true, "0.5"}, {"0", -1, false, "-1"},
	} {
		if got, _ := nudged(c.in, c.dir, c.big); got != c.out {
			t.Errorf("nudged(%s, %d, %v) = %s, want %s", c.in, c.dir, c.big, got, c.out)
		}
	}
}

func TestNudgeChangesTheNumberAndUndoes(t *testing.T) {
	a := testApp()
	a.ed.SetText("// bpm 120\nbass: saw 55\n  >> mul 60\n")
	a.ed.row, a.ed.col = 2, 11 // "  >> mul 60" with the cursor after 60
	a.handleKey(key{kind: kUp, ctrl: true})
	a.handleKey(key{kind: kUp, ctrl: true})
	a.handleKey(key{kind: kDown, ctrl: true, shift: true})
	if got := a.ed.Line(2); got != "  >> mul 52" {
		t.Fatalf("line %q", got)
	}
	if !strings.Contains(a.status, "62 → 52") {
		t.Fatalf("status %q", a.status)
	}
	a.ed.Undo()
	if got := a.ed.Line(2); got != "  >> mul 60" {
		t.Fatalf("one undo should take every nudge back: %q", got)
	}
	// Esc then ↑ does the same where Ctrl+↑ is taken
	a.handleKey(key{kind: kUp, alt: true})
	if got := a.ed.Line(2); got != "  >> mul 61" || a.ed.row != 2 {
		t.Fatalf("Esc ↑: line %q row %d", got, a.ed.row)
	}
	// off a number, Ctrl+↑ says how it works and the cursor stays
	a.ed.row, a.ed.col = 1, 3
	a.handleKey(key{kind: kUp, ctrl: true})
	if a.ed.row != 1 || !strings.Contains(a.status, "put the cursor on a number") {
		t.Fatalf("row %d status %q", a.ed.row, a.status)
	}
}

func TestLitRowsFollowEdits(t *testing.T) {
	a := testApp()
	a.ed = newEditor("// bpm 120\nbass: seq 36 _ 43 _ >> sawsynth 0.01 0.2\n  >> mul 0.3\n")
	a.lineSnap = a.ed.Lines()
	a.eng.SetChains(&oneNote{ChainNote: engine.ChainNote{Chain: "bass", Frame: 100, Note: 43, Voice: "sawsynth", Line: 2, From: 15, To: 17, Run: 7, Text: "43"}})
	a.eng.Play()
	a.runStarted(7)
	// two lines added above the chain after it ran
	a.ed.row, a.ed.col = 0, 0
	a.ed.InsertText("// a\n// b\n")
	a.edited()
	a.eng.Render(engine.SampleRate / 50)
	lit := a.litRows()
	if len(lit[3]) != 1 || len(lit) != 1 {
		t.Fatalf("lit rows %v, want row 3 (line 2 moved down two)", lit)
	}
	line := []rune(a.ed.Line(3))
	// the step that played, where the line still says it
	if s, e := litCols(line, engine.LitLine{From: 15, To: 17, Text: "43"}); string(line[s:e]) != "43" {
		t.Errorf("lit %q, want the step 43", string(line[s:e]))
	}
	// a step the line no longer says there: the chain's name
	if s, e := litCols(line, engine.LitLine{From: 15, To: 17, Text: "45"}); string(line[s:e]) != "bass" {
		t.Errorf("lit %q, want the chain's name", string(line[s:e]))
	}
	for in, want := range map[string]string{
		"  ~lfo: sin 0.2 // slow": "~lfo",
		"  >> lpf 300.0 1.0 // a": ">> lpf 300.0 1.0",
	} {
		s, e := litSpan([]rune(in))
		if got := string([]rune(in)[s:e]); got != want {
			t.Errorf("litSpan(%q) = %q, want %q", in, got, want)
		}
	}
}

// oneNote is a chain that plays one note, in its first block, as Glicol's
// seq would.
type oneNote struct {
	engine.ChainNote
	played bool
}

func (f *oneNote) Chains(at int64, n int) ([]string, [][]float32) {
	return []string{f.Chain}, [][]float32{make([]float32, 2*n)}
}

func (f *oneNote) Notes() []engine.ChainNote {
	if f.played {
		return nil
	}
	f.played = true
	return []engine.ChainNote{f.ChainNote}
}
