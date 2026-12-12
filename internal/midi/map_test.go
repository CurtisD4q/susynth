package midi

import (
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// A note on a sampled instrument (use_synth :sfz) goes out as its note:
// its word names a sample, which has no MIDI meaning.
func TestNoteOfSampledInstrument(t *testing.T) {
	if n, ch, ok := NoteOf("@sfz1:3", synth.Params{Wave: "sfz", Note: 61.2}, 2); !ok || n != 61 || ch != 1 {
		t.Errorf("an SFZ note: %d on %d, %v", n, ch, ok)
	}
	if _, _, ok := NoteOf("@sfz1:3", synth.Params{}, 2); ok {
		t.Error("a sample on its own has no note")
	}
}
