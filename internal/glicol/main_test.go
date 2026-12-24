package glicol

import (
	"os"
	"slices"
	"testing"

	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/songmodel"
	"github.com/CurtisD4q/susynth/internal/synth"
)

// Glicol's reader tells an effect from a plug-in by its name, and learns
// the names from the program. These tests read sets as a susynth with the
// Sonic Pi module added reads them: its effects, and the program's own
// routing.
func TestMain(m *testing.M) {
	k, _ := modules.BringsEffect("reverb")
	names := append(slices.Clone(k.Effects), synth.Routing{}.Names()...)
	slices.Sort(names)
	songmodel.EffectNames = func() []string { return names }
	os.Exit(m.Run())
}
