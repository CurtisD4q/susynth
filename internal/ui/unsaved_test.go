package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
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
// when there is one, and shows whole on an 80-column message row, however
// long the path to the recordings is.
func TestARecordingThatStoppedNamesWhatItKept(t *testing.T) {
	a := testApp()
	a.recFile = filepath.Join(t.TempDir(), "set-20261225-123425.wav")
	full := &os.PathError{Op: "write", Path: a.recFile, Err: syscall.ENOSPC}
	whole := func(s string) bool {
		return len([]rune(s)) <= 78 && strings.Contains(s, "no space left on device") && !strings.Contains(s, filepath.Dir(a.recFile))
	}
	if s := recordingStopped(a.recFile, full); !whole(s) || !strings.Contains(s, "nothing was recorded") {
		t.Errorf("with no file: %q", s)
	}
	if err := os.WriteFile(a.recFile, []byte("RIFF"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := recordingStopped(a.recFile, full); !whole(s) || !strings.Contains(s, filepath.Base(a.recFile)) {
		t.Errorf("with a file: %q", s)
	}
}

// Why a file was not written is said without its path, and with whatever
// else the error says.
func TestWhyAFileWasNotWrittenLeavesItsPathOut(t *testing.T) {
	denied := &os.PathError{Op: "open", Path: "/a/long/way/down/set.glicol", Err: errors.New("permission denied")}
	for want, err := range map[string]error{
		"permission denied":               denied,
		"line 3 of it: permission denied": fmt.Errorf("line 3 of it: %w", denied),
		"no space left on device":         &os.LinkError{Op: "rename", Old: "/a/b.tmp", New: "/a/b", Err: errors.New("no space left on device")},
		"the output is closed":            errors.New("the output is closed"),
	} {
		if got := withoutPath(err); got != want {
			t.Errorf("%v is said as %q, not %q", err, got, want)
		}
	}
}

// A set that cannot be saved or opened says why, whole on the message row,
// though its path is long.
func TestASaveThatFailsSaysWhy(t *testing.T) {
	a := testApp()
	dir := filepath.Join(t.TempDir(), strings.Repeat("a-long-name/", 8))
	if err := os.MkdirAll(filepath.Join(dir, "song.glicol", "in it"), 0o700); err != nil {
		t.Fatal(err)
	}
	short := func(starts string) {
		t.Helper()
		if !a.statusErr || !strings.HasPrefix(a.status, starts) || strings.Contains(a.status, "a-long-name") || len([]rune(a.status)) > 78 {
			t.Errorf("it said %q (as an error: %v), not %q and why", a.status, a.statusErr, starts)
		}
	}
	// a folder with something in it is where the file would go
	a.saveSet(filepath.Join(dir, "song.glicol"))
	short("save failed: ")
	a.status, a.statusErr = "", false
	a.loadSet(filepath.Join(dir, "gone.glicol"))
	short("load failed: gone.glicol: ")
}
