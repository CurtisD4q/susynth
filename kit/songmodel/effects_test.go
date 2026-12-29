package songmodel

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// plain is a language that says nothing of effects.
type plain struct{}

func (plain) Describe() lang.Description { return lang.Description{CommentMark: "#", PartWord: "row"} }
func (plain) Read(code string) lang.Reading {
	r := lang.Reading{Parts: []lang.Part{{Name: "lead", First: 1, Last: 1, Heard: true}}}
	for i, l := range strings.Split(code, "\n") {
		if c, ok := strings.CutPrefix(l, "# "); ok {
			r.Comments = append(r.Comments, lang.Comment{Line: i + 1, Text: c})
		}
	}
	return r
}

// some is one that takes some of them only.
type some struct{ plain }

func (some) FXNames() []string { return []string{"echo"} }

// A language that does not say which effects its sets can name has all there are.
func TestTheEffectsOfALanguageThatSaysNone(t *testing.T) {
	was := EffectNames
	defer func() { EffectNames = was }()
	EffectNames = func() []string { return []string{"echo", "reverb"} }
	const code = "x\n# bus space reverb room 0.9\n# lead through echo"
	for want, l := range map[string]lang.Reader{"": plain{}, "reverb": some{}} {
		s := For(l, code)
		if len(s.Buses) != 1 || s.Buses[0].FX != "reverb" || s.Buses[0].Bad != want || len(s.Plugs) != 1 || !s.Plugs[0].Builtin {
			t.Errorf("%T: the buses are %+v and the effects %+v", l, s.Buses, s.Plugs)
		}
	}
	EffectNames = nil
	if s := For(plain{}, code); s.Buses[0].Bad != "reverb" {
		t.Errorf("with none known: %+v", s.Buses)
	}
}
