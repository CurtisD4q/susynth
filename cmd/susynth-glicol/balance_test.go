package main

import (
	"strings"
	"testing"
)

func TestRoleOf(t *testing.T) {
	for name, want := range map[string]float64{"kick": -17, "keys2": -31, "bass_verse": -21, "deep_bass": -21, "pad_3": -34} {
		if got, ok := roleOf(name); !ok || got != want {
			t.Errorf("%s: %v %v, want %v", name, got, ok, want)
		}
	}
	if _, ok := roleOf("odd"); ok {
		t.Error("odd has no job")
	}
}

func TestWithLevels(t *testing.T) {
	got := withLevels("// bpm 120\n// kick level 0.3\n// hat level 0.9\nkick: sin 60\nhat: sin 900", []string{"// kick level 0.8"})
	want := "// bpm 120\n// hat level 0.9\n// kick level 0.8\nkick: sin 60\nhat: sin 900"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if !strings.Contains(guideText, "susynth-glicol balance") {
		t.Error("the guide does not name balance")
	}
}

func TestWithLevelsReplacesMoveLines(t *testing.T) {
	got := withLevels("// bpm 120\nkick: sin 60\n// move 0 level kick 0.3\n", []string{"// kick level 0.8"})
	if strings.Contains(got, "move 0 level kick") || !strings.Contains(got, "// kick level 0.8") {
		t.Errorf("got\n%s", got)
	}
}
