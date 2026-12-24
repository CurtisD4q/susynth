package langtest

import (
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// TapsShown is Taps's reader with some of the abilities a language may
// have beyond reading: it has things to show (lang.Catalog), a preset
// (lang.Shelf) and effects it names (lang.FXNamer), and no site and no
// variations. Taps itself has none of them, so that the program is held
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
