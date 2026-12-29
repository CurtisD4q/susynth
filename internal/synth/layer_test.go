package synth

import (
	"strings"
	"testing"

	cm "github.com/CurtisD4q/min-contracts/media"
)

// A sound comes in pieces, and is laid out for the first piece's format. A
// piece of another format is refused: laid out as the first, its samples
// would be put on the wrong sides, or at the wrong speed.
func TestASoundThatChangesItsFormatIsRefused(t *testing.T) {
	stereo := cm.Format{Rate: 48000, Channels: 2}
	for what, other := range map[string]cm.Format{
		"fewer channels": {Rate: 48000, Channels: 1},
		"more channels":  {Rate: 48000, Channels: 6},
		"another rate":   {Rate: 44100, Channels: 2},
	} {
		y := layer{rate: PlayRate}
		if err := y.add(stereo, []float32{0.1, -0.1, 0.2, 0.3}); err != nil {
			t.Fatalf("%s: the first piece: %v", what, err)
		}
		if err := y.add(other, make([]float32, 12)); err == nil || !strings.Contains(err.Error(), "unsupported sound") {
			t.Errorf("%s: the piece is taken: %v", what, err)
		}
	}
	// and one that stays as it is, is taken, with both of its sides
	y := layer{rate: 48000}
	for range 3 {
		if err := y.add(stereo, []float32{0.1, -0.1, 0.2, 0.3}); err != nil {
			t.Fatal(err)
		}
	}
	s, err := y.sample(stereo)
	if err != nil || len(s.Data) != 6 || len(s.Right) != 6 || s.Data[2] != 0.1 || s.Right[3] != 0.3 {
		t.Errorf("three pieces alike: %+v %v", s, err)
	}
}
