package langtest

import (
	"strconv"
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// TapsShown is Taps's reader with some of the abilities a language may
// have beyond reading: it has things to show (lang.Catalog), a preset
// (lang.Shelf), effects it names (lang.FXNamer), its parts as steps
// (lang.Stepper) and a line or two of its own for where the program
// explains itself (lang.Exampler), and no site, no variations and no
// takes. Taps itself has none of them, so that the program is held
// to both: a language that has an ability, and one that has not.
var TapsShown lang.Reader = tapsShown{}

type tapsShown struct{ taps }

func (tapsShown) Sounds() []lang.Entry {
	return []lang.Entry{
		{Name: "x", Group: "step", Desc: "strike a drum", Example: "kick!: x _ x _"},
		{Name: "_", Group: "step", Desc: "a rest", Example: "lead: 60 _ _ _"},
	}
}

func (tapsShown) SampleExample(name string) string { return name + "!: x _ x _" }
func (tapsShown) AliasExample(name string) string  { return "" }
func (tapsShown) InstrumentExample(name string, drums bool) string {
	if drums {
		return name + "!: x _ x _"
	}
	return name + ": 60 _ 64 67"
}
func (tapsShown) BuiltinExample(name string) string { return "# " + name + "\n" + name + ": 60" }
func (tapsShown) FirstSet() string                  { return "# a first set\ntempo 96\nlead: 60 _ 64 67\n" }

func (tapsShown) Presets() []lang.Entry {
	return []lang.Entry{{Name: "four", Group: "drums", Desc: "four to the bar", Example: "four!: x x x x"}}
}

func (tapsShown) FXNames() []string { return strings.Fields("echo reverb") }

// Grid is a part's line as steps: a note's number, x or _ each.
func (tapsShown) Grid(code, part string) lang.Grid {
	g := lang.Grid{Part: part, Speed: 1}
	l, line, err := tapsPart(code, part)
	if err != nil {
		g.Why = err.Error()
		return g
	}
	g.Drum = l.drum != ""
	text := strings.Split(code, "\n")[line-1]
	at, notes := strings.Index(text, ":")+1, 0
	for _, w := range l.steps {
		from := at + strings.Index(text[at:], w)
		at = from + len(w)
		c := lang.GridCell{Text: w, Index: -1, Line: line, From: len([]rune(text[:from])), To: len([]rune(text[:at]))}
		if w != "_" {
			c.Note, c.Index = 60, notes
			if n, err := strconv.Atoi(w); err == nil {
				c.Note = n
			}
			notes++
		}
		g.Cells = append(g.Cells, c)
	}
	return g
}

func (tapsShown) GridDoubled(g lang.Grid) []string {
	var out []string
	for _, c := range g.Cells {
		out = append(out, c.Text, "_")
	}
	return out
}

func (tapsShown) GridHalved(g lang.Grid) ([]string, bool) {
	var out []string
	for i, c := range g.Cells {
		if i%2 == 1 && c.Text != "_" {
			return nil, false
		}
		if i%2 == 0 {
			out = append(out, c.Text)
		}
	}
	return out, len(g.Cells)%2 == 0 && len(out) > 0
}

func (tapsShown) GridNotesBefore(g lang.Grid, i int) (before, all int) {
	for k, c := range g.Cells {
		if c.Index >= 0 {
			all++
			if k < i {
				before++
			}
		}
	}
	return before, all
}

// Example is a line of taps for a part and for a sample, and nothing for
// the rest.
func (tapsShown) Example(kind, name string) string {
	switch kind {
	case lang.ExamplePart:
		return "lead: 60 _ 64 67"
	case lang.ExampleSample:
		return name + "!: x _ x _"
	}
	return ""
}

// Help is Taps's part of the help page: a heading and two lines.
func (tapsShown) Help() []lang.Entry {
	return []lang.Entry{
		{Group: "THE LANGUAGE  (taps)"},
		{Name: "lead: 60 _ 64 67", Desc: "a line: a name, a colon, then a step for each part of the bar"},
		{Desc: "A name that ends in ! is a drum, and x strikes it."},
	}
}
