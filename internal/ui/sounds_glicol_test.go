package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/internal/testsamples"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// catalog is the Sounds page Glicol brings.
func catalog(t *testing.T) lang.Catalog {
	t.Helper()
	c, ok := lang.As[lang.Catalog](glicoltest.Lang())
	if !ok {
		t.Fatal("Glicol has no Sounds page")
	}
	return c
}

// Every example on the Sounds page is Glicol that plays, and makes sound.
func TestEverySoundsExamplePlays(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol for each example")
	}
	cache := t.TempDir()
	// Glicol's examples of a sample play two of the person's own
	own := t.TempDir()
	for name, of := range map[string]string{"my_kick": testsamples.Kick, "my_snare": testsamples.Snare} {
		b, err := testsamples.Set{}.FLAC(of)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(own, name+".flac"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	synth.LoadSamples(own)
	t.Cleanup(func() { synth.LoadSamples(filepath.Join(own, "none")) })
	type shown = struct{ group, name, desc, example string }
	var glicolNodes []shown
	for _, n := range catalog(t).Sounds() {
		glicolNodes = append(glicolNodes, shown{n.Group, n.Name, n.Desc, n.Example})
	}
	examples := append([]shown(nil), glicolNodes...)
	// and two samples, as the Samples group writes them
	for _, it := range testApp().sounds() {
		if it.group == "Samples" && (it.name == testsamples.Pluck || it.name == testsamples.Hat) {
			examples = append(examples, struct{ group, name, desc, example string }{it.group, it.name, it.desc, it.example})
		}
	}
	builtin := testApp().builtinPresets()
	for _, p := range builtin { // every preset that comes with the program
		examples = append(examples, struct{ group, name, desc, example string }{groupPresets, p.Name, p.Desc, p.Example})
	}
	if len(examples) != len(glicolNodes)+2+len(builtin) {
		t.Fatal("the Samples group lacks the two samples")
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
	for _, n := range catalog(t).Sounds() {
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
