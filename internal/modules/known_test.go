package modules_test

import (
	"slices"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/synth"
)

// The effects susynth knows the Sonic Pi module to bring are the effects
// compiled in today, which are the ones that module was made from: when a
// set asks for one that is not here, the module named is the right one.
func TestTheKnownEffectsAreTheEffectsThereAre(t *testing.T) {
	for _, name := range (synth.Effects{}).Names() {
		if k, ok := modules.BringsEffect(name); !ok || k.Name != "sonicpi" || k.Kind != modules.KindEffects || k.Source == "" {
			t.Errorf("%s: no known module brings it (%+v)", name, k)
		}
	}
	k, _ := modules.BringsEffect("reverb")
	if len(k.Effects) != len((synth.Effects{}).Names()) || !slices.IsSorted(k.Effects) {
		t.Errorf("%d effects known, %d compiled in", len(k.Effects), len((synth.Effects{}).Names()))
	}
	for _, not := range []string{"record", "sound_out", "sfizz", ""} {
		if _, ok := modules.BringsEffect(not); ok {
			t.Errorf("%q is said to be an effect a module brings", not)
		}
	}
}
