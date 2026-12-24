package modules_test

import (
	"slices"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modules"
)

// susynth knows the Sonic Pi module to bring the effects that were once
// compiled in, so that a set that asks for one that is not here is told
// which module to add. (internal/fxtest holds the list to what the module
// itself has.)
func TestTheKnownEffects(t *testing.T) {
	k, ok := modules.BringsEffect("reverb")
	if !ok || k.Name != "sonicpi" || k.Kind != modules.KindEffects || k.Source == "" || len(k.Effects) != 40 || !slices.IsSorted(k.Effects) {
		t.Fatalf("reverb: %+v", k)
	}
	if g, ok := modules.BringsSample("808bd"); !ok || g.Name != "glicol" || len(g.Samples) != 54 || !slices.IsSorted(g.Samples) {
		t.Errorf("808bd: %+v", g)
	}
	if _, ok := modules.BringsSample("reverb"); ok {
		t.Error("an effect is said to be a sample")
	}
	for _, not := range []string{"record", "sound_out", "sfizz", ""} {
		if _, ok := modules.BringsEffect(not); ok {
			t.Errorf("%q is said to be an effect a module brings", not)
		}
	}
}
