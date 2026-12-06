package plugin

import (
	"math"
	"strconv"
	"strings"
)

// What a plug-in says about its controls beyond their names and ranges,
// so each can be shown as what it is: a slider, a list of options, an
// on/off switch. Plug-ins differ in how much they say, so a control's
// shape is worked out from its flags where it has them and, where it has
// not, from the words the plug-in gives its values.

// ParamFlags are a control's kinds, as the plug-in declares them.
type ParamFlags uint8

const (
	FlagStepped  ParamFlags = 1 << iota // it moves in whole steps
	FlagPeriodic                        // it wraps round: a phase, an angle
	FlagHidden                          // the plug-in asks that it is not shown
	FlagReadOnly                        // it shows something; it cannot be set
	FlagBypass                          // it turns the plug-in off
)

// ShapeKind is how a control is shown and moved.
type ShapeKind string

const (
	Continuous ShapeKind = ""        // a slider
	Toggle     ShapeKind = "toggle"  // on or off
	Options    ShapeKind = "options" // one of a few named values
	Steps      ShapeKind = "steps"   // a slider that moves a whole step at a time
)

// Option is one value a control can take, and the plug-in's word for it.
type Option struct {
	Value float64
	Label string
}

// Shape is a control's kind and, for a toggle or options, its values.
type Shape struct {
	Kind    ShapeKind
	Options []Option
	N       int // Steps: how many steps the range is cut into
}

// Nearest is the option closest to v.
func (s Shape) Nearest(v float64) int {
	best := 0
	for i, o := range s.Options {
		if math.Abs(o.Value-v) < math.Abs(s.Options[best].Value-v) {
			best = i
		}
	}
	return best
}

// Page is a set of up to eight controls a plug-in has chosen to go
// together (CLAP's remote controls).
type Page struct {
	Section, Name string
	Params        []uint32
}

// Desc is what a loaded plug-in says of itself.
type Desc struct {
	Features []string         // what it is: "synthesizer", "reverb", "Fx", "EQ"…
	Shapes   map[uint32]Shape // the controls that are not plain sliders
	Pages    []Page
}

// Texter is an Instance that can say a control's value in words ("2.1
// kHz", "Saw").
type Texter interface {
	ValueText(id uint32, v float64) (string, bool)
}

// Valuer is an Instance that can read a value from words ("440 Hz").
type Valuer interface {
	TextValue(id uint32, s string) (float64, bool)
}

// ValueFromText is the value of control p that the plug-in shows as s:
// the plug-in's own reading of it, or, when it gives none, the value
// whose words start with the same number.
func ValueFromText(in Instance, p Param, s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if vr, ok := in.(Valuer); ok {
		if v, ok := vr.TextValue(p.ID, s); ok && v >= p.Min && v <= p.Max {
			return v, true
		}
	}
	tx, ok := in.(Texter)
	want, err := strconv.ParseFloat(leadingNumber(s), 64)
	if !ok || err != nil {
		return 0, false
	}
	at := func(v float64) (float64, bool) {
		t, ok := tx.ValueText(p.ID, v)
		f, err := strconv.ParseFloat(leadingNumber(t), 64)
		return f, ok && err == nil
	}
	lo, hi := p.Min, p.Max
	flo, ok1 := at(lo)
	fhi, ok2 := at(hi)
	if !ok1 || !ok2 || flo == fhi {
		return 0, false
	}
	up := fhi > flo
	if (up && (want < flo || want > fhi)) || (!up && (want > flo || want < fhi)) {
		return 0, false
	}
	for i := 0; i < 48; i++ { // halve the range until the words say the number
		mid := (lo + hi) / 2
		f, ok := at(mid)
		if !ok {
			return 0, false
		}
		if (f < want) == up {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2, true
}

// Pager is an Instance that offers pages of controls.
type Pager interface {
	Pages() []Page
}

// Describe reads what in says of itself. It asks for many values' words,
// so it is for the helper's main thread, not the audio.
func Describe(in Instance) Desc {
	d := Desc{Features: in.Info().Features, Shapes: map[uint32]Shape{}}
	tx, _ := in.(Texter)
	for _, p := range in.Params() {
		var text func(float64) (string, bool)
		if tx != nil {
			text = func(v float64) (string, bool) { return tx.ValueText(p.ID, v) }
		}
		if s := ShapeOf(p, text); s.Kind != Continuous {
			d.Shapes[p.ID] = s
		}
	}
	if pg, ok := in.(Pager); ok {
		d.Pages = pg.Pages()
	}
	return d
}

// ShapeOf works out a control's shape. text gives the plug-in's words for
// a value; nil when it has none.
func ShapeOf(p Param, text func(float64) (string, bool)) Shape {
	span := p.Max - p.Min
	if span <= 0 {
		return Shape{}
	}
	say := func(v float64) (string, bool) {
		if text == nil {
			return "", false
		}
		s, ok := text(v)
		s = strings.TrimSpace(s)
		return s, ok && s != ""
	}
	if p.Flags&FlagStepped != 0 || p.Steps > 0 {
		n := p.Steps
		if n <= 0 {
			n = int(math.Round(span))
		}
		if n < 1 {
			return Shape{}
		}
		if n == 1 && p.Steps == 0 {
			// Some plug-ins send a list of options as 0 to 1 and call it
			// stepped: the words say how many values there are.
			if s := plateaus(p, say); s.Kind != Continuous {
				return s
			}
		}
		if n > 128 {
			return Shape{Kind: Steps, N: n}
		}
		opts := make([]Option, 0, n+1)
		named, numbers := true, true
		for i := 0; i <= n; i++ {
			v := p.Min + span*float64(i)/float64(n)
			l, ok := say(v)
			if !ok {
				named = false
				l = strconv.FormatFloat(v, 'g', 5, 64)
			}
			if !numeric(l) {
				numbers = false
			}
			opts = append(opts, Option{v, l})
		}
		switch {
		case n == 1 && (!named || onOff(opts[0].Label, opts[1].Label)):
			if !named {
				opts[0].Label, opts[1].Label = "off", "on"
			}
			return Shape{Kind: Toggle, Options: opts}
		case n > 1 && (!named || (numbers && n > 8)):
			return Shape{Kind: Steps, N: n}
		}
		return Shape{Kind: Options, Options: opts}
	}
	return plateaus(p, say)
}

// plateaus is the shape of a control not declared stepped, from its
// words. Plug-ins made with some kits send every control as 0 to 1 and
// declare none stepped: a control whose words stay the same over a run of
// values, then change, is a list of options.
func plateaus(p Param, say func(float64) (string, bool)) Shape {
	span := p.Max - p.Min
	const coarse = 16
	seen := map[string]bool{}
	numbers, whole := true, true
	for i := 0; i <= coarse; i++ {
		l, ok := say(p.Min + span*float64(i)/coarse)
		if !ok {
			return Shape{}
		}
		seen[l] = true
		if !numeric(l) {
			numbers, whole = false, false
		} else if f, err := strconv.ParseFloat(leadingNumber(l), 64); err != nil || f != math.Trunc(f) {
			whole = false
		}
	}
	if len(seen) < 2 || (len(seen) > coarse && !whole) {
		return Shape{} // a different word at every point, and not whole numbers: a slider
	}
	// Few words: find each word's run of values, and take its middle.
	const fine = 512
	type run struct {
		from, to int
		label    string
	}
	var runs []run
	start, last := 0, ""
	for i := 0; i <= fine; i++ {
		l, ok := say(p.Min + span*float64(i)/fine)
		if !ok {
			return Shape{}
		}
		if i == 0 {
			last = l
		}
		if l != last {
			runs = append(runs, run{start, i - 1, last})
			start, last = i, l
		}
		if !numeric(l) {
			numbers = false
		}
	}
	runs = append(runs, run{start, fine, last})
	if len(runs) < 2 || len(runs) > 129 {
		return Shape{}
	}
	var opts []Option
	for k, r := range runs {
		if r.to == r.from && k != 0 && k != len(runs)-1 {
			return Shape{} // a word for a single point in the middle: not plateaus
		}
		// its value: where a list of this many would put it, if that is in
		// its run; else the run's middle
		at := float64(k) / float64(len(runs)-1)
		if at*fine < float64(r.from) || at*fine > float64(r.to) {
			at = float64(r.from+r.to) / 2 / fine
		}
		opts = append(opts, Option{p.Min + span*at, r.label})
	}
	if numbers {
		for _, o := range opts {
			if f, err := strconv.ParseFloat(leadingNumber(o.Label), 64); err != nil || f != math.Trunc(f) {
				return Shape{} // 0.1, 0.2…: a slider shown coarsely
			}
		}
		if len(opts) > 8 { // whole numbers, many: a slider that moves a step at a time
			return Shape{Kind: Steps, N: len(opts) - 1}
		}
	}
	if len(opts) < 2 || len(opts) > 64 {
		return Shape{}
	}
	if len(opts) == 2 && onOff(opts[0].Label, opts[1].Label) {
		return Shape{Kind: Toggle, Options: opts}
	}
	return Shape{Kind: Options, Options: opts}
}

// numeric reports whether a value's words start with a number ("12",
// "-3.5 dB", "+7 st").
func numeric(s string) bool { return leadingNumber(s) != "" }

func leadingNumber(s string) string {
	s = strings.TrimSpace(s)
	i := 0
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		i++
	}
	digits := false
	for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
		if s[i] != '.' {
			digits = true
		}
		i++
	}
	if !digits {
		return ""
	}
	return s[:i]
}

func onOff(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for _, p := range [][2]string{{"off", "on"}, {"no", "yes"}, {"false", "true"}, {"disabled", "enabled"}, {"0", "1"}} {
		if a == p[0] && b == p[1] {
			return true
		}
	}
	return false
}
