package ui

import (
	"testing"

	"github.com/CurtisD4q/susynth/internal/chosen"
)

// Enter on the Sounds page plays the example: Glicol makes it, and a
// second time is kept.
func TestPreviewMakesTheExample(t *testing.T) {
	if testing.Short() {
		t.Skip("starts Glicol")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	code := "beat: seq 60 _ 60 _ >> sp \\test_kick >> mul 0.8"
	l, r, err := makePreview(tongue{chosen.Name, chosen.Runner()}, code)
	if err != nil {
		t.Fatal(err)
	}
	if len(l) == 0 || len(l) != len(r) {
		t.Fatalf("preview is %d and %d samples", len(l), len(r))
	}
	var peak float32
	for _, x := range l {
		peak = max(peak, x, -x)
	}
	if peak < 0.01 {
		t.Fatalf("preview is silent (peak %v)", peak)
	}
	if l[len(l)-1] != 0 {
		t.Error("the preview does not fade out")
	}
	l2, _, _ := makePreview(tongue{chosen.Name, chosen.Runner()}, code)
	if &l2[0] != &l[0] {
		t.Error("a second preview is made again")
	}
	if _, _, err := makePreview(tongue{chosen.Name, chosen.Runner()}, "x: nonsense 1"); err == nil {
		t.Error("code Glicol refuses still makes a preview")
	}
}
