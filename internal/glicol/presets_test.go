package glicol

import (
	"regexp"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// goodPresetName is a name a preset can have: the program's own rule
// (its presets store), held here too so that every preset is under it.
var goodPresetName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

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
		p := songmodel.ReadPreset(CommentMark, s.Name, s.Example, false)
		if kind, _, _ := strings.Cut(p.Name, "-"); !goodPresetName.MatchString(p.Name) || p.About == "" || p.About != s.Desc || kind == p.Name || s.Group != "Presets" {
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
	if d := Lang.Describe(); presetExt != d.Extensions[0] || CommentMark != d.CommentMark {
		t.Errorf("Glicol's presets end in %s and its comments start with %s, and its description says %s and %s", presetExt, CommentMark, d.Extensions[0], d.CommentMark)
	}
}
