package glicol

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// A chain's gain: `// lead gain +6 dB` makes all of the chain's sound
// louder or quieter, from -24 to +24 dB, before its fader. It is for what
// a chain's mul cannot reach: the sound of a plug-in or SFZ instrument the
// chain plays (a mul there scales the Glicol synth the instrument stands
// in for, which is not heard). On a chain of Glicol's own it is the same
// as a mul at its end. The fader stays as it was, 0 to 1.5, for hands.

// GainLimit is the most a gain line can raise or lower a chain, in dB.
const GainLimit = 24.0

var gainLine = regexp.MustCompile(`(?i)^\s*//\s*(~?[a-z][a-z0-9_]*)\s+gain\s+([-+]?[0-9]*\.?[0-9]+)\s*(db)?\s*$`)

const howGain = "a gain reads // CHAIN gain DB, from -24 to +24 (// lead gain +6 dB): the chain's sound, an instrument's too, made louder or quieter"

// Gain is what a gain line says.
type Gain struct {
	Chain string
	DB    float64
	Line  int
}

// Gains are the gain lines of the code, the last for a chain holding,
// held within GainLimit.
func Gains(code string) []Gain {
	return Parse(code).Gains()
}

// Gains are the set's gain lines, the last for a chain holding.
func (s *Set) Gains() []Gain {
	at := map[string]int{}
	var out []Gain
	for _, c := range s.Said(KindGain) {
		db, err := strconv.ParseFloat(c.m[2], 64)
		if err != nil || math.IsNaN(db) {
			continue
		}
		g := Gain{Chain: c.m[1], DB: math.Max(-GainLimit, math.Min(GainLimit, db)), Line: c.Line}
		if i, ok := at[g.Chain]; ok {
			out[i] = g
			continue
		}
		at[g.Chain] = len(out)
		out = append(out, g)
	}
	return out
}

// gainMistakes are what is wrong with the gain lines: one for a chain the
// set does not have, and one past the limit (it plays at the limit).
func (s *Set) gainMistakes() []Mistake {
	var out []Mistake
	for _, c := range s.Said(KindGain) {
		db, _ := strconv.ParseFloat(c.m[2], 64)
		switch {
		case !s.has(c.m[1]) && !strings.HasPrefix(c.m[1], "~"):
			out = append(out, Mistake{c.Line, "// " + c.Text + ": there is no chain called " + c.m[1]})
		case math.Abs(db) > GainLimit:
			out = append(out, Mistake{c.Line, "// " + c.Text + ": a gain goes from -24 to +24 dB, so this one plays at " + strconv.FormatFloat(math.Copysign(GainLimit, db), 'f', -1, 64) + " dB"})
		}
	}
	return out
}
