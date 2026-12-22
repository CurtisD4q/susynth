package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAskYesNo(t *testing.T) {
	for in, want := range map[string][2]bool{
		"y\n": {true, true}, "Yes\n": {true, true}, "n\n": {false, true}, "what\ny\n": {true, true},
		"": {}, "\n\n\ny\n": {}, "sure\n": {},
	} {
		yes, answered := askYesNo(strings.NewReader(in), io.Discard, "? ")
		if [2]bool{yes, answered} != want {
			t.Errorf("%q: yes %v, answered %v", in, yes, answered)
		}
	}
}

func TestStemsInstaller(t *testing.T) {
	has := func(names ...string) func(string) string {
		return func(n string) string {
			for _, h := range names {
				if h == n {
					return "/bin/" + n
				}
			}
			return ""
		}
	}
	if c := stemsInstaller(has("uv", "pipx")); c[0] != "/bin/uv" || c[len(c)-1] != "git+"+stemsPage {
		t.Error(c)
	}
	if c := stemsInstaller(has("pipx")); c[0] != "/bin/pipx" {
		t.Error(c)
	}
	if c := stemsInstaller(has()); c != nil {
		t.Error(c)
	}
}

// The separator is given the song and the samples folder.
func TestStemsGoInTheSamplesFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("PATH", "")
	if stemsCmd([]string{"song.wav"}) != 1 {
		t.Error("it is not installed, and that is no failure")
	}
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, stemsTool), []byte("#!/bin/sh\necho \"$@\" > \""+home+"/ran\"\necho \"$2/song_drums.wav\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if stemsCmd([]string{"--only", "drums", "song.wav"}) != 0 {
		t.Error("failed")
	}
	ran, _ := os.ReadFile(filepath.Join(home, "ran"))
	if want := "-o " + filepath.Join(home, "data", "susynth-glicol", "samples") + " --only drums song.wav\n"; string(ran) != want {
		t.Errorf("ran with %q, want %q", ran, want)
	}
}
