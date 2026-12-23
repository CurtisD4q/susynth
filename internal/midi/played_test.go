package midi

import (
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
)

func TestFromPlayed(t *testing.T) {
	beat := int64(engine.SampleRate / 2) // 120 bpm
	played := []engine.Played{
		// a chord, then the next chord: the first ends where the second starts
		{Chain: "pad", At: 0, Note: 57, Voice: "sawsynth", Length: 4},
		{Chain: "pad", At: 0, Note: 60, Voice: "sawsynth", Length: 4},
		{Chain: "kick", At: 0, Voice: "bd", Drum: "bd"},
		{Chain: "pad", At: 2 * beat, Note: 62, Voice: "sawsynth", Length: 4},
		// a short synth note sounds for its length
		{Chain: "lead", At: beat, Note: 72.2, Voice: "squsynth", Length: 0.25},
		{Chain: "perc", At: beat, Voice: "sp:808cp", Drum: "808cp"},
		{Chain: "perc", At: beat, Voice: "sp:pad", Drum: "pad"},
	}
	notes, names, skipped := FromPlayed(played, 120, []string{"lead", "pad", "kick", "perc"})
	if skipped != 1 {
		t.Errorf("skipped %d, want 1 (the choir)", skipped)
	}
	if names[1] != "lead" || names[2] != "pad" || names[3] != "kick" || names[4] != "perc" {
		t.Errorf("tracks follow the code: %v", names)
	}
	type nd struct {
		track, ch, note int
		start, dur      float64
	}
	var got []nd
	for _, n := range notes {
		got = append(got, nd{n.Track, n.Channel, n.Note, n.Start, n.Dur})
	}
	want := []nd{
		{2, 1, 57, 0, 2}, {2, 1, 60, 0, 2}, {3, DrumChannel, 36, 0, 0.25},
		{2, 1, 62, 2, 4}, {1, 0, 72, 1, 0.5}, {4, DrumChannel, 39, 1, 0.25},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("note %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestDrumNote(t *testing.T) {
	for name, want := range map[string]int{
		"bd": 36, "808bd": 36, "kick1": 36, "clubkick": 36, "808sd": 38, "snare2": 38, "808clap": 39,
		"808ch": 42, "closedhh": 42, "808oh": 46, "openhh": 46, "hh": 42, "808lt": 45, "808ht": 50,
		"crash": 49, "ride": 51, "rm": 37, "cb": 56,
	} {
		if got, ok := drumNote(name); !ok || got != want {
			t.Errorf("%s: got %d %v, want %d", name, got, ok, want)
		}
	}
	for _, name := range []string{"pad", "guitar", "moog", "sax", "talk1"} {
		if n, ok := drumNote(name); ok {
			t.Errorf("%s is no drum, got %d", name, n)
		}
	}
}

// A note's level is its MIDI velocity; one with none is 100, as all were.
func TestANotesLevelIsItsVelocity(t *testing.T) {
	notes, _, _ := FromPlayed([]engine.Played{
		{Chain: "lead", At: 0, Note: 60, Voice: "sawsynth"},
		{Chain: "lead", At: 100, Note: 62, Voice: "sawsynth", Level: 0.5},
		{Chain: "lead", At: 200, Note: 64, Voice: "sawsynth", Level: 1},
		{Chain: "lead", At: 300, Note: 65, Voice: "sawsynth", Level: 0.001},
		{Chain: "lead", At: 400, Note: 67, Voice: "sawsynth", Level: 9},
		{Chain: "kick", At: 0, Voice: "bd", Drum: "bd", Level: 0.25},
		{Chain: "kick", At: 500, Voice: "bd", Drum: "bd"},
	}, 120, []string{"lead", "kick"})
	var got []int
	for _, n := range notes {
		got = append(got, n.Vel)
	}
	want := []int{100, 64, 127, 1, 127, 32, 100}
	if len(got) != len(want) {
		t.Fatalf("velocities %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("velocities %v, want %v", got, want)
		}
	}
}
