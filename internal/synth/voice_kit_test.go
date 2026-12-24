package synth

import (
	"testing"

	"github.com/CurtisD4q/susynth/kit/voice"
)

// The choir the kit tells a language of is the one that is sung here.
func TestTheChoirIsTheKits(t *testing.T) {
	cents := voice.ChoirCents()
	if len(cents) != len(choirLayers) {
		t.Fatalf("%d singers here, %d in the kit", len(choirLayers), len(cents))
	}
	for i, l := range choirLayers {
		if l.cents != cents[i] {
			t.Errorf("singer %d is %g cents out here, %g in the kit", i, l.cents, cents[i])
		}
	}
}
