package glicol

import "github.com/susynth/susynth-glicol/internal/songmodel"

// Number reads a number written in a set, or typed for one: a finite one.
// strconv.ParseFloat also reads NaN, Inf and Infinity, in any case, and
// one NaN reaching the engine (// move 0 level bass NaN) silenced the
// whole mix while check said the set was fine; every number a person or
// a set gives is read with this instead. internal/songmodel has it, for
// every language.
func Number(w string) (float64, error) { return songmodel.Number(w) }
