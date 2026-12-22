package glicol

import (
	"strings"
	"testing"
)

func TestGrid(t *testing.T) {
	code := "// bass vel 100 - 64\n// bass slide 0.1 notes 2\nbass: speed 0.5 >> seq 36 _ 39 _60_62 43 >> sawsynth 0.01 0.3 // low\nkick: seq 60 _ >> bd 0.1\nfx: sin 440\n// pad follows roots\n// chords Gm\npad: seq 60 >> sawsynth 0.1 1"
	set := Parse(code)
	g := set.Grid("bass")
	if g.Why != "" || len(g.Cells) != 5 || g.Speed != 0.5 || g.Drum || !g.Cells[3].Locked || g.Cells[1].Index != -1 ||
		g.Cells[4].Index != 4 || g.Cells[2].Note != 39 || !g.Cells[2].Slides || g.Cells[0].Level == 0 || g.Cells[2].Level != 0 || g.Cells[0].Slides {
		t.Fatalf("%+v", g)
	}
	r := set.Rewrite()
	if !r.SetCell(g, 1, "38") || !r.SetCell(g, 0, "_") || r.SetCell(g, 3, "50") {
		t.Fatal("cells")
	}
	if got := strings.Split(r.Text(), "\n")[2]; got != "bass: speed 0.5 >> seq _ 38 39 _60_62 43 >> sawsynth 0.01 0.3 // low" {
		t.Error(got)
	}
	k := set.Grid("kick")
	if !k.Drum || k.Why != "" {
		t.Errorf("%+v", k)
	}
	r = set.Rewrite()
	r.SetCells(k, k.Doubled())
	again := Parse(r.Text())
	if got := strings.Split(r.Text(), "\n")[3]; got != "kick: seq 60 _ _ _ >> bd 0.1" {
		t.Error(got)
	}
	if h, ok := again.Grid("kick").Halved(); !ok || strings.Join(h, " ") != "60 _" {
		t.Error(h, ok)
	}
	if _, ok := g.Halved(); ok {
		t.Error("five steps halved")
	}
	if w := set.Grid("fx").Why; !strings.Contains(w, "no seq") {
		t.Error(w)
	}
	if w := set.Grid("pad").Why; !strings.Contains(w, "line 6") {
		t.Error(w)
	}
}

// A note put in or taken out keeps each note's level, length and slide
// with its note.
func TestNoteMoved(t *testing.T) {
	code := "// bass vel 100 - 64\n// bass len 0.5 - -\n// bass slide 0.1 notes 2 3\n// kick vel 100 64\nbass: seq 36 39 _ 43 >> sawsynth 0.01 0.3\nkick: seq 60 60 60 >> bd 0.1"
	r := Parse(code).Rewrite()
	r.NoteMoved("bass", 2, 3, true) // a note on the rest: the third of four
	got := r.Text()
	for _, w := range []string{"// bass vel 100 - - 64\n", "// bass len 0.5 - - -\n", "// bass slide 0.1 notes 2 4\n", "// kick vel 100 64\n"} {
		if !strings.Contains(got, w) {
			t.Errorf("added: no %q in\n%s", w, got)
		}
	}
	r = Parse(code).Rewrite()
	r.NoteMoved("bass", 0, 3, false) // the first note goes
	r.NoteMoved("kick", 0, 3, false) // a pattern that goes round is left
	got = r.Text()
	for _, w := range []string{"// bass vel - 64\n", "// bass slide 0.1 notes 1 2\n", "// kick vel 100 64\n"} {
		if !strings.Contains(got, w) {
			t.Errorf("taken out: no %q in\n%s", w, got)
		}
	}
	if strings.Contains(got, "bass len") {
		t.Errorf("a len line that says nothing stays:\n%s", got)
	}
}
