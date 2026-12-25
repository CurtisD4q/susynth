package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/config"
)

// Alt+t keeps the theme at once, and says so when it cannot: it used to
// say the theme had changed and lose it when susynth quit.
func TestAltTSaysWhenTheThemeIsNotSaved(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUSYNTH_CONFIG", dir)
	a := testApp()
	a.handleKey(key{kind: kRune, r: 't', alt: true})
	if cfg, _ := config.Load(); a.statusErr || cfg.Theme != a.th.Name {
		t.Fatalf("theme %q, kept %q: %q", a.th.Name, cfg.Theme, a.status)
	}

	// a file where the settings folder would be: nothing can be saved in it
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUSYNTH_CONFIG", filepath.Join(file, "config"))
	was := a.th.Name
	a.handleKey(key{kind: kRune, r: 't', alt: true})
	if a.th.Name == was {
		t.Error("the theme did not change")
	}
	if !a.statusErr || !strings.Contains(a.status, a.th.Name) || !strings.Contains(a.status, "could not be saved") {
		t.Errorf("it said %q (as an error: %v)", a.status, a.statusErr)
	}
}

// What is said of a recording that stopped by itself names the file only
// when there is one.
func TestARecordingThatStoppedNamesWhatItKept(t *testing.T) {
	a := testApp()
	a.recFile = filepath.Join(t.TempDir(), "set.wav")
	full := errors.New("no space left on device")
	if s := a.recordingStopped(full); strings.Contains(s, a.recFile) || !strings.Contains(s, "nothing was recorded") {
		t.Errorf("with no file: %q", s)
	}
	if err := os.WriteFile(a.recFile, []byte("RIFF"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := a.recordingStopped(full); !strings.Contains(s, a.recFile) {
		t.Errorf("with a file: %q", s)
	}
}
