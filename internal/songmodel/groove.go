package songmodel

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/score"
)

// A set says how its notes are played, beyond what its language can say,
// in comments:
//
//	swing 58                   every part: the off-beat eighths come late
//	swing 62 16                the off-beat sixteenths
//	hat swing 66               one part (50: straight, though the set swings)
//	humanise 8                 each note up to 8 ms early or late
//	humanise 8 level 20        and up to 20% quieter
//	keys humanise 12           one part
//	lead vel 127 80 100 60     how hard each note of the part is played, 1 to 127
//	lead len 0.5 0.25 1        how long each is held, in beats
//
// Swing is the share of each pair of eighths (or sixteenths) its first has:
// 50 is straight, 67 a triplet's shuffle, 75 a dotted note. A humanised
// note is off by the same little each time round, as a played part
// repeats, not by chance each time. vel and len name the part's notes in
// order, rests left out, and go round again when there are more notes
// than numbers; a - leaves a note as it is.
//
// This file reads the lines. How the timing reaches what plays is each
// language's own: Glicol is given it in its seqs (glicol.Grooved).
var (
	swingLine    = regexp.MustCompile(`^(?:(~?[a-z][a-z0-9_]*)\s+)?swing\s+([0-9]+(?:\.[0-9]+)?)%?(?:\s+(8|16)(?:ths?)?)?$`)
	humaniseLine = regexp.MustCompile(`^(?:(~?[a-z][a-z0-9_]*)\s+)?humani[sz]e\s+([0-9]+(?:\.[0-9]+)?)(?:\s*ms)?(?:\s+level\s+([0-9]+(?:\.[0-9]+)?)%?)?$`)
	velLine      = regexp.MustCompile(`^(~?[a-z][a-z0-9_]*)\s+vel\s+((?:[0-9]+|-)(?:\s+(?:[0-9]+|-))*)$`)
	lenLine      = regexp.MustCompile(`^(~?[a-z][a-z0-9_]*)\s+len\s+((?:[0-9]*\.?[0-9]+|-)(?:\s+(?:[0-9]*\.?[0-9]+|-))*)$`)
)

// What a set may ask for.
const (
	MinSwing, MaxSwing = 50, 75 // percent
	MaxHumanise        = 50     // milliseconds
	MaxHumaniseLevel   = 50     // percent
	MaxVel             = 127
	MinLen, MaxLen     = 1.0 / 64, 64 // beats
)

// SwingFields are a swing line's part ("": every part), its percent and
// the note swung (8, 16 or "").
func SwingFields(text string) []string { return swingLine.FindStringSubmatch(text) }

// HumaniseFields are a humanise line's part ("": every part), its
// milliseconds and its level.
func HumaniseFields(text string) []string { return humaniseLine.FindStringSubmatch(text) }

// VelFields are a vel line's part and its numbers.
func VelFields(text string) []string { return velLine.FindStringSubmatch(text) }

// LenFields are a len line's part and its numbers.
func LenFields(text string) []string { return lenLine.FindStringSubmatch(text) }

// Groove is how a part's notes are moved from where they are written.
type Groove struct {
	Swing      float64 // percent, 50 for straight
	Unit       int     // the note swung: 8 or 16
	Human      float64 // milliseconds a note may be early or late
	HumanLevel float64 // percent a note may be quieter
}

// Straight reports whether the groove moves nothing in time.
func (g Groove) Straight() bool { return g.Swing <= MinSwing && g.Human == 0 }

var errNotNumber = errors.New("not a number a set may hold")

// Number reads a number written in a set, or typed for one: a finite one.
// strconv.ParseFloat also reads NaN, Inf and Infinity, in any case, and
// one NaN reaching the engine silenced the whole mix while check said the
// set was fine; every number a person or a set gives is read with this.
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

// ReadSwing reads a swing line: the part it is for ("": every part), the
// percent and the note swung. It is not ok for one that asks for a swing
// no set can have, nor for a comment that is no swing line.
func ReadSwing(text string) (part string, swing float64, unit int, ok bool) {
	f := swingLine.FindStringSubmatch(text)
	if f == nil {
		return "", 0, 0, false
	}
	swing, _ = strconv.ParseFloat(f[2], 64)
	unit = 8
	if f[3] == "16" {
		unit = 16
	}
	return f[1], swing, unit, swing >= MinSwing && swing <= MaxSwing
}

// ReadHumanise reads a humanise line: the part it is for ("": every
// part), the milliseconds a note may be off and the percent it may be
// quieter. It is not ok for one past what a set may ask.
func ReadHumanise(text string) (part string, ms, level float64, ok bool) {
	f := humaniseLine.FindStringSubmatch(text)
	if f == nil {
		return "", 0, 0, false
	}
	ms, _ = strconv.ParseFloat(f[2], 64)
	if f[3] != "" {
		level, _ = strconv.ParseFloat(f[3], 64)
	}
	return f[1], ms, level, ms <= MaxHumanise && level <= MaxHumaniseLevel
}

// ReadPattern reads numbers from lo to hi, one for each note in turn; a -
// is 0, a note left as it is.
func ReadPattern(text string, lo, hi float64) ([]float64, bool) {
	var out []float64
	for _, w := range strings.Fields(text) {
		if w == "-" {
			out = append(out, 0)
			continue
		}
		v, err := Number(w)
		if err != nil || v < lo || v > hi {
			return nil, false
		}
		out = append(out, v)
	}
	return out, len(out) > 0
}

// ReadVel reads a vel line: the part, and how hard each of its notes is
// played, above 0 and up to 1 (0: as it is). Not ok for a level no note
// can have.
func ReadVel(text string) (part string, levels []float64, ok bool) {
	f := velLine.FindStringSubmatch(text)
	if f == nil {
		return "", nil, false
	}
	levels, ok = ReadPattern(f[2], 1, MaxVel)
	for i := range levels {
		levels[i] /= MaxVel
	}
	return f[1], levels, ok
}

// ReadLen reads a len line: the part, and how long each of its notes is
// held, in beats (0: as it is). Not ok for a length no note can have.
func ReadLen(text string) (part string, beats []float64, ok bool) {
	f := lenLine.FindStringSubmatch(text)
	if f == nil {
		return "", nil, false
	}
	beats, ok = ReadPattern(f[2], MinLen, MaxLen)
	return f[1], beats, ok
}

// Grooves is what a set's comments say of how its notes are played.
type Grooves struct {
	// By is the groove said for each part by its name, and under "" the
	// one said for every part. One said for a part has -1 for what its
	// lines do not say: the set's holds there (Of).
	By map[string]Groove
	// Vels and Lens are how hard each note of a part is played (above 0,
	// up to 1) and how long it is held (beats), in turn, by the part's
	// name. A 0 leaves a note as it is.
	Vels, Lens map[string][]float64
}

// ReadGrooves reads the swing, humanise, vel and len lines among the
// comments. A line that asks for what cannot be is passed over; of two
// that say the same thing of the same part, the later holds.
func ReadGrooves(lines []score.Line) Grooves {
	g := Grooves{By: map[string]Groove{}, Vels: map[string][]float64{}, Lens: map[string][]float64{}}
	set := func(part string, change func(*Groove)) {
		x, ok := g.By[part]
		if !ok {
			x = Groove{Swing: MinSwing, Unit: 8}
			if part != "" {
				x.Swing, x.Unit, x.Human, x.HumanLevel = -1, 0, -1, -1 // not said for the part: the set's
			}
		}
		change(&x)
		g.By[part] = x
	}
	// each kind in turn, as they have always been read
	for _, l := range lines {
		if part, v, unit, ok := ReadSwing(l.Text); ok {
			set(part, func(x *Groove) { x.Swing, x.Unit = v, unit })
		}
	}
	for _, l := range lines {
		if part, ms, level, ok := ReadHumanise(l.Text); ok {
			set(part, func(x *Groove) { x.Human, x.HumanLevel = ms, level })
		}
	}
	for _, l := range lines {
		if part, v, ok := ReadVel(l.Text); ok {
			g.Vels[part] = v
		}
	}
	for _, l := range lines {
		if part, v, ok := ReadLen(l.Text); ok {
			g.Lens[part] = v
		}
	}
	return g
}

// Of is how the notes of the part called name are moved: what the set
// says for every part, but for what it says of this one.
func (g Grooves) Of(part string) Groove {
	out, ok := g.By[""]
	if !ok {
		out = Groove{Swing: MinSwing, Unit: 8}
	}
	if c, ok := g.By[part]; ok && part != "" {
		if c.Swing >= 0 {
			out.Swing, out.Unit = c.Swing, c.Unit
		}
		if c.Human >= 0 {
			out.Human, out.HumanLevel = c.Human, c.HumanLevel
		}
	}
	return out
}

// SwingMistakes are what is wrong with the swing and humanise lines, the
// swing lines first: one that asks for what no set can have, and one for
// a part the set does not have (has says which it has).
func SwingMistakes(lines []score.Line, w Words, has func(part string) bool) []lang.Mistake {
	var out []lang.Mistake
	known := func(l score.Line, part, what string) {
		if part != "" && !has(part) {
			out = append(out, lang.Mistake{Line: l.No, Text: what + ": the code has no " + w.Part + " called " + part})
		}
	}
	for _, l := range lines {
		if !swingLine.MatchString(l.Text) {
			continue
		}
		if part, _, _, ok := ReadSwing(l.Text); !ok {
			out = append(out, lang.Mistake{Line: l.No, Text: fmt.Sprintf("%s %s: swing is from %d (straight) to %d", w.Mark, l.Text, MinSwing, MaxSwing)})
		} else {
			known(l, part, "swing")
		}
	}
	for _, l := range lines {
		if !humaniseLine.MatchString(l.Text) {
			continue
		}
		if part, _, _, ok := ReadHumanise(l.Text); !ok {
			out = append(out, lang.Mistake{Line: l.No, Text: fmt.Sprintf("%s %s: a note may be up to %d ms off, and up to %d%% quieter", w.Mark, l.Text, MaxHumanise, MaxHumaniseLevel)})
		} else {
			known(l, part, "humanise")
		}
	}
	return out
}

// VelMistake is what is wrong with a vel line that asks for a level no
// note can have, or "" for one that does not; LenMistake the same of a len
// line. Whether the part has notes for them is its language's to say.
func VelMistake(l score.Line, w Words) string {
	if f := velLine.FindStringSubmatch(l.Text); f != nil {
		if _, ok := ReadPattern(f[2], 1, MaxVel); !ok {
			return fmt.Sprintf("%s %s: a level is from 1 to %d", w.Mark, l.Text, MaxVel)
		}
	}
	return ""
}

func LenMistake(l score.Line, w Words) string {
	if f := lenLine.FindStringSubmatch(l.Text); f != nil {
		if _, ok := ReadPattern(f[2], MinLen, MaxLen); !ok {
			return fmt.Sprintf("%s %s: a length is from 1/64 of a beat to %d beats", w.Mark, l.Text, MaxLen)
		}
	}
	return ""
}
