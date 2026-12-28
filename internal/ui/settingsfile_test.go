package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// A mistake in config.json is said when susynth starts, with its line, and
// the file is kept as it is before anything is saved over it. Template sets
// that were deleted stay deleted, though the file that says so is lost.
func TestAMistakeInTheSettingsIsSaid(t *testing.T) {
	stateApp(t)
	file := filepath.Join(paths.ConfigDir(), "config.json")
	const text = "{\n\"theme\": \"nord\",\n}"
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(text)
	a := testApp()
	a.laterMsgs = make(chan laterMsg, 8)
	a.cfg, _ = config.Load()
	a.settingsRead()
	if !a.statusErr || !strings.Contains(a.status, "line 3") || !strings.Contains(a.status, "config.json.1") {
		t.Errorf("said: %q", a.status)
	}
	a.addTemplates()
	if sets, _ := filepath.Glob(filepath.Join(paths.SetsDir(), "template-*")); len(sets) != 0 {
		t.Errorf("the templates came back: %v", sets)
	}
	a.saveConfig()
	if b, err := os.ReadFile(file + ".1"); err != nil || string(b) != text {
		t.Errorf("kept: %q %v", b, err)
	}
	if len(a.laterMsgs) != 0 {
		t.Error("said twice")
	}

	// and one made while susynth is open is said after the setting's own message
	write("{,")
	a.saveConfig()
	a.say("set", false)
	a.pollLater()
	if !a.statusErr || !strings.Contains(a.status, "config.json.2") {
		t.Errorf("said: %q", a.status)
	}
	if got, _ := config.Load(); got.Fault() != nil {
		t.Errorf("saved: %v", got.Fault())
	}
}
