package ui

import (
	"github.com/CurtisD4q/susynth/internal/fxtest"
	"github.com/CurtisD4q/susynth/internal/glicoltest"
	"os"
	"testing"
)

// The tests keep their settings in a folder of their own: a test that
// has MIDI learn tie a knob, or changes a setting, saves the settings, and
// must not write over those of whoever runs the tests. (A test that sets
// SUSYNTH_CONFIG itself has its own folder still.)
func TestMain(m *testing.M) {
	if os.Getenv(withoutGlicol) != "" { // TestTheEditorWithoutGlicol's own
		os.Exit(m.Run())
	}
	glicoltest.Use() // before a folder is made: it starts the program again
	dir, err := os.MkdirTemp("", "susynth-ui-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("SUSYNTH_CONFIG", dir)
	code := fxtest.Run(m) // with the Sonic Pi module's effects, as a susynth with it added has
	os.RemoveAll(dir)
	os.Exit(code)
}
