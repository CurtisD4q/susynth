package ui

import (
	"github.com/susynth/susynth-glicol/internal/presets"
	"github.com/susynth/susynth-glicol/internal/songmodel"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/live"
)

// Every example on the Sounds page is Glicol that plays, and makes sound.
func TestEverySoundsExamplePlays(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol for each example")
	}
	cache := t.TempDir()
	type shown = struct{ group, name, desc, example string }
	var glicolNodes []shown
	for _, n := range glicol.Lang.(songmodel.Catalog).Sounds() {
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
	for _, p := range presets.Builtin() { // every preset that comes with the program
		examples = append(examples, struct{ group, name, desc, example string }{groupPresets, p.Name, p.About, p.Text()})
	}
	if aliases == 0 || len(examples) != len(glicolNodes)+2+aliases+len(presets.Builtin()) {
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
	for _, n := range glicol.Lang.(songmodel.Catalog).Sounds() {
		if n.Group == "Built-in effects" {
			on[n.Name] = true
		}
	}
	for _, fx := range glicol.FXNames() {
		if !on[fx] {
			t.Errorf("%s is not on the Sounds page", fx)
		}
	}
}
