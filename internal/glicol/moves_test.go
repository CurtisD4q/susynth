package glicol

import "testing"

func TestMoves(t *testing.T) {
	code := `// 5 live moves
// move 1 level drums 0.75
// move 2.5 filter bass 1200 over 1
// move 4 mute keys on
// move 4 mixer volume 0.8 over 2
// move 6 set "Surge XT" "Filter Cutoff" 0.4 over 1
// move 7 mute keys maybe
// move 8 level drums loud
lead: seq 60 // move 1 level x 1`
	want := []Move{
		{Beat: 1, Kind: "level", Name: "drums", Value: 0.75, Line: 2},
		{Beat: 2.5, Kind: "filter", Name: "bass", Value: 1200, Over: 1, Line: 3},
		{Beat: 4, Kind: "mute", Name: "keys", Value: 1, Line: 4},
		{Beat: 4, Kind: "mixer", Name: "volume", Value: 0.8, Over: 2, Line: 5},
		{Beat: 6, Kind: "set", Name: "Surge XT", Control: "Filter Cutoff", Value: 0.4, Over: 1, Line: 6},
	}
	got := Moves(code)
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if MovesText("a\n// move 1 level drums 1\nb") != "// move 1 level drums 1\n" {
		t.Error("MovesText")
	}
}
