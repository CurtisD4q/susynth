package live

import (
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/kit/fx"
)

// madeFX counts the effects of a source as they are made.
type madeFX struct {
	fx.Source
	made map[string]int
}

func (m madeFX) New(name string, sr float64, o map[string]float64) fx.Unit {
	m.made[name]++
	return m.Source.New(name, sr, o)
}

// A chain taken out of a set as it plays and put back has the effect it
// had, and so has one whose effect's line is commented out and put back:
// none is made again, nor is that of the chain that stays.
func TestAChainPutBackIsNotGivenANewEffect(t *testing.T) {
	made := map[string]int{}
	old := engine.UseEffects(nil)
	engine.UseEffects(madeFX{old, made})
	t.Cleanup(func() { engine.UseEffects(old) })
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	s.SetChangeOn("now")
	const pad = "// pad through reverb room 0.8\npad: saw 110 >> mul 0.1\n"
	const bells = "// bells through echo phase 0.5 decay 8\nbells: seq 72 _ 79 _ >> sawsynth 0.01 0.1\n"
	for _, step := range []struct{ what, code string }{
		{"both", pad + bells},
		{"the chain taken out", pad},
		{"the chain put back", pad + bells},
		{"its effect's line commented out", pad + strings.Replace(bells, "// bells", "// // bells", 1)},
		{"the line put back", pad + bells},
		{"every chain with an effect taken out", "low: saw 55 >> mul 0.1\n"},
		{"both put back", pad + bells},
	} {
		s.Run(step.code, 0)
		play(s, 0.3)
		if made["echo"] != 1 || made["reverb"] != 1 {
			t.Fatalf("%s: %d echoes and %d reverbs have been made", step.what, made["echo"], made["reverb"])
		}
	}
	for _, n := range s.Notes() {
		if n.Kind == "err" {
			t.Errorf("%+v", n)
		}
	}
}
