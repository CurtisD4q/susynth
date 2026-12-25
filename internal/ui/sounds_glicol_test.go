package ui

import (
	"github.com/CurtisD4q/susynth/kit/lang"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"github.com/CurtisD4q/susynth/internal/live"
)

// glicolCatalog is what Glicol shows a person who has written nothing yet.
func glicolCatalog(t *testing.T) lang.Catalog {
	t.Helper()
	c, ok := lang.As[lang.Catalog](glicoltest.Lang())
	if !ok || len(c.Sounds()) == 0 {
		t.Fatal("Glicol shows no sounds")
	}
	return c
}

// Every example on the Sounds page is Glicol that plays, and makes sound.
func TestEverySoundsExamplePlays(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol for each example")
	}
	cache := t.TempDir()
	type shown = struct{ group, name, desc, example string }
	var glicolNodes []shown
	for _, n := range glicolCatalog(t).Sounds() {
		glicolNodes = append(glicolNodes, shown{n.Group, n.Name, n.Desc, n.Example})
	}
	examples := append([]shown(nil), glicolNodes...)
	// and two of Sonic Pi's samples, as the Samples group writes them, and
	// every alias
	aliases := 0
	for _, it := range testApp().sounds() {
		if it.group == "Samples" && (it.name == "guitar" || it.name == "808ch") ||
			it.group == "Aliases" {
			examples = append(examples, struct{ group, name, desc, example string }{it.group, it.name, it.desc, it.example})
			if it.group == "Aliases" {
				aliases++
			}
		}
	}
	builtin := testApp().builtinPresets()
	for _, p := range builtin { // every preset that comes with the program
		examples = append(examples, struct{ group, name, desc, example string }{groupPresets, p.Name, p.Desc, p.Example})
	}
	if aliases == 0 || len(examples) != len(glicolNodes)+2+aliases+len(builtin) {
		t.Fatal("the Samples group lacks guitar or 808ch, or there are no aliases")
	}
	for _, n := range examples {
		var peak float32
		notes, err := live.Render(engine.New(), cache, n.example, 2, func(b []float32) error {
			for _, x := range b {
				peak = max(peak, x, -x)
			}
			return nil
		})
		if err != nil {
			t.Errorf("%s: %v", n.name, err)
			continue
		}
		for _, note := range notes {
			if note.Kind == "err" || note.Warn {
				t.Errorf("%s: %s\n%s", n.name, note.Text, n.example)
			}
		}
		if peak < 0.01 {
			t.Errorf("%s makes no sound (peak %v):\n%s", n.name, peak, n.example)
		}
	}
}

// Every built-in effect a comment can name is on the Sounds page.
func TestEveryEffectIsOnTheSoundsPage(t *testing.T) {
	on := map[string]bool{}
	for _, n := range glicolCatalog(t).Sounds() {
		if n.Group == "Built-in effects" {
			on[n.Name] = true
		}
	}
	namer, ok := lang.As[lang.FXNamer](glicoltest.Lang())
	if !ok || len(namer.FXNames()) == 0 {
		t.Fatal("Glicol names no effects")
	}
	for _, fx := range namer.FXNames() {
		if !on[fx] {
			t.Errorf("%s is not on the Sounds page", fx)
		}
	}
}
