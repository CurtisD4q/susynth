package engine

import (
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/fx"
)

// effects is where the engine's effects come from. This is the one place
// the engine learns that: it asks effects for an effect by name and names
// none itself. The program has its own routing (it records what passes,
// and stays) and no effect that changes sound: those come from the
// modules a person has added (AddEffects).
var effects = fx.Join(synth.Routing{})

// UseEffects has the engine take its effects from s from now on (nil: it
// has none), and gives the source it took them from. It is for when the
// program starts, before any sound: effects that are running stay as they
// are.
func UseEffects(s fx.Source) fx.Source {
	old := effects
	if s == nil {
		s = fx.None{}
	}
	effects = s
	return old
}

// AddEffects has the engine take effects from s as well, after those it
// has: an effect is the first source's that has one of its name.
func AddEffects(s fx.Source) { effects = fx.Join(effects, s) }

// EffectNames are the effects the engine can make, sorted.
func EffectNames() []string { return effects.Names() }
