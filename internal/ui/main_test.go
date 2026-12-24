package ui

import (
	"os"
	"testing"
)

// The tests keep their settings in a folder of their own: a test that
// has MIDI learn tie a knob, or changes a setting, saves the settings, and
// must not write over those of whoever runs the tests. (A test that sets
// SUSYNTH_CONFIG itself has its own folder still.)
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "susynth-ui-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("SUSYNTH_CONFIG", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
