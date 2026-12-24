package ui

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
)

// The piano roll shows the notes Glicol's seqs play: each chain in its
// colour, pitched notes on the grid and drums in lanes below.
func TestTheRollShowsWhatGlicolPlays(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	e := engine.New()
	code := "// bpm 120\nlead: seq 60 64 67 72 >> sawsynth 0.01 0.2 >> mul 0.2\nkick: seq 60 _ 60 _ >> bd 0.2\n"
	if _, err := live.Render(e, t.TempDir(), code, 3, func([]float32) error { return nil }); err != nil {
		t.Fatal(err)
	}
	a := testApp()
	a.eng = e
	a.gotoPage(pageRoll)
	txt := strings.Join(a.drawRows(80), "\n")
	if strings.Contains(txt, "nothing playing") || !strings.Contains(txt, "lead") || !strings.Contains(txt, "kick") {
		t.Fatalf("the roll:\n%s", txt)
	}
	v := e.Roll(8, 1)
	var pitches []float64
	drums := 0
	for _, n := range v.Notes {
		if n.Drum == "bd" {
			drums++
		} else if n.Name == "lead" {
			pitches = append(pitches, n.Note)
		}
	}
	if drums == 0 || len(pitches) < 4 {
		t.Fatalf("on the roll: %d kicks, lead %v", drums, pitches)
	}
	for i, p := range pitches[:4] {
		if want := []float64{60, 64, 67, 72}[i]; p != want {
			t.Errorf("lead note %d is %v, want %v", i, p, want)
		}
	}
	t.Log("\n" + txt)
}
