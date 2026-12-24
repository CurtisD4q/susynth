package glicol

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/presets"
)

// Each preset that comes with Glicol says what it is, is Glicol with no
// mistake in it, is heard, and names its chains after itself so that two
// presets go into one set.
func TestTheBuiltinPresetsAreGoodGlicol(t *testing.T) {
	all := asLang{}.Presets()
	if len(all) < 15 {
		t.Fatalf("%d presets", len(all))
	}
	names := map[string]string{}
	for _, s := range all {
		p := shelf.Read(s.Name, s.Example, false)
		if kind, _, _ := strings.Cut(p.Name, "-"); !presets.GoodName(p.Name) || p.About == "" || p.About != s.Desc || kind == p.Name || s.Group != "Presets" {
			t.Errorf("%s: name, about or kind: %+v", p.Name, s)
		}
		set := Parse(p.Code)
		if len(set.Heard) == 0 {
			t.Errorf("%s: nothing is heard", p.Name)
		}
		if ms := Mistakes(p.Code); len(ms) != 0 {
			t.Errorf("%s: %+v", p.Name, ms)
		}
		if strings.Contains(p.Code, "//") {
			t.Errorf("%s: a comment in its code: its first line says what it is", p.Name)
		}
		for _, c := range set.Chains {
			if other, had := names[c.Name]; had {
				t.Errorf("%s and %s both have a chain called %s", p.Name, other, c.Name)
			}
			names[c.Name] = p.Name
		}
	}
	if shelf != presets.Of(Lang.Describe()) {
		t.Errorf("Glicol's shelf is not the one its description makes: %+v", presets.Of(Lang.Describe()))
	}
}
