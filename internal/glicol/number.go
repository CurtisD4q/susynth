package glicol

import (
	"errors"
	"math"
	"strconv"
)

// errNotNumber is what Number says of a word that reads as a number to Go
// but is none a set may hold.
var errNotNumber = errors.New("not a number a set may hold")

// Number reads a number written in a set, or typed for one: a finite one.
// strconv.ParseFloat also reads NaN, Inf and Infinity, in any case, and
// one NaN reaching the engine (// move 0 level bass NaN) silenced the
// whole mix while check said the set was fine; every number a person or
// a set gives is read with this instead.
func Number(w string) (float64, error) {
	v, err := strconv.ParseFloat(w, 64)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errNotNumber
	}
	return v, nil
}
