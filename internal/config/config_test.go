package config

import (
	"os"
	"path/filepath"
	"testing"
)

// The screen redraws 60 times a second unless set otherwise; a saved rate
// it offers is kept, and one it doesn't goes back to 60.
func TestFrameRateDefault(t *testing.T) {
	if hz := Default().FrameHz; hz != 60 {
		t.Errorf("default frame rate %d, want 60", hz)
	}
	dir := t.TempDir()
	t.Setenv("SUSYNTH_SONICPI_CONFIG", dir)
	for saved, want := range map[string]int{`{}`: 60, `{"frame_hz": 30}`: 30, `{"frame_hz": 45}`: 60} {
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(saved), 0o644); err != nil {
			t.Fatal(err)
		}
		if c, _ := Load(); c.FrameHz != want {
			t.Errorf("saved %s: %d Hz, want %d", saved, c.FrameHz, want)
		}
	}
}
