package songmodel

import (
	"math"
	"regexp"
	"strconv"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/score"
)

// Words is how a mistake is said in a set's language, as its writer wrote
// it: the mark its comments start with, and what it calls a part (Glicol:
// // and chain). A lang.Description has both.
type Words struct{ Mark, Part string }

// A part's gain: `lead gain +6 dB` makes all of the part's sound louder
// or quieter, from -24 to +24 dB, before its fader. It is for what the
// part's own code cannot reach: the sound of a plug-in or an instrument
// the part plays. The fader stays as it was, for hands.

// GainLimit is the most a gain line can raise or lower a part, in dB.
const GainLimit = 24.0

// A part's name here is as sets write one today: lower-case letters,
// digits and _, a ~ before it or not.
var gainLine = regexp.MustCompile(`(?i)^(~?[a-z][a-z0-9_]*)\s+gain\s+([-+]?[0-9]*\.?[0-9]+)\s*(db)?$`)

// Gain is what a gain line says.
type Gain struct {
	Part string
	DB   float64
	Line int
}

// IsGain reports whether a comment is a gain line.
func IsGain(text string) bool { return gainLine.MatchString(text) }

// Gains are the gain lines among the comments, the last for a part
// holding, each held within GainLimit.
func Gains(lines []score.Line) []Gain {
	at := map[string]int{}
	var out []Gain
	for _, l := range lines {
		f := gainLine.FindStringSubmatch(l.Text)
		if f == nil {
			continue
		}
		db, err := strconv.ParseFloat(f[2], 64)
		if err != nil || math.IsNaN(db) {
			continue
		}
		g := Gain{Part: f[1], DB: math.Max(-GainLimit, math.Min(GainLimit, db)), Line: l.No}
		if i, ok := at[g.Part]; ok {
			out[i] = g
			continue
		}
		at[g.Part] = len(out)
		out = append(out, g)
	}
	return out
}

// GainMistakes are what is wrong with the gain lines: one for a part the
// set does not have (has says which it has), and one past the limit,
// which plays at the limit.
func GainMistakes(lines []score.Line, w Words, has func(part string) bool) []lang.Mistake {
	var out []lang.Mistake
	for _, l := range lines {
		f := gainLine.FindStringSubmatch(l.Text)
		if f == nil {
			continue
		}
		db, _ := strconv.ParseFloat(f[2], 64)
		switch {
		case !has(f[1]):
			out = append(out, lang.Mistake{Line: l.No, Text: w.Mark + " " + l.Text + ": there is no " + w.Part + " called " + f[1]})
		case math.Abs(db) > GainLimit:
			out = append(out, lang.Mistake{Line: l.No, Text: w.Mark + " " + l.Text + ": a gain goes from -24 to +24 dB, so this one plays at " + strconv.FormatFloat(math.Copysign(GainLimit, db), 'f', -1, 64) + " dB"})
		}
	}
	return out
}

// levelLine is where a part's fader stands, said plainly: bass level 0.8.
var levelLine = regexp.MustCompile(`^(~?[a-z][a-z0-9_]*)\s+level\s+([0-9]*\.?[0-9]+)$`)

// IsLevel reports whether a comment is a level line.
func IsLevel(text string) bool { return levelLine.MatchString(text) }

// ReadLevel reads a level line: the part, and where its fader stands. It
// is not ok for a comment that is no level line.
func ReadLevel(l score.Line) (part string, value float64, ok bool) {
	f := levelLine.FindStringSubmatch(l.Text)
	if f == nil {
		return "", 0, false
	}
	value, _ = strconv.ParseFloat(f[2], 64)
	return f[1], value, true
}
