package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// folder is a settings folder of the test's own, and write puts text in its
// config.json.
func folder(t *testing.T) (dir string, write func(string)) {
	t.Helper()
	dir = t.TempDir()
	t.Setenv("SUSYNTH_CONFIG", dir)
	return dir, func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func holds(t *testing.T, dir, name, want string) {
	t.Helper()
	if b, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(b) != want {
		t.Errorf("%s: %q %v, want %q", name, b, err, want)
	}
}

// A settings file nobody can read is somebody's settings all the same: it
// is kept before it is written over, and never over one kept before.
func TestAFileThatCannotBeReadIsKept(t *testing.T) {
	for name, text := range map[string]string{
		"a comma too many": "{\n  \"theme\": \"nord\",\n  \"bpm\": 90,\n}",
		"cut short":        `{"theme": "no`,
		"empty":            "",
		"not settings":     `["nord"]`,
	} {
		t.Run(name, func(t *testing.T) {
			dir, write := folder(t)
			write(text)
			c, first := Load()
			if first || c.Fault() == nil || !c.Fault().All() || c.Theme != Default().Theme {
				t.Fatalf("first %v, fault %v, theme %s", first, c.Fault(), c.Theme)
			}
			if name == "a comma too many" && !strings.Contains(c.Fault().Error(), "line 4") {
				t.Errorf("the line is not said: %v", c.Fault())
			}
			c.Theme = "large"
			if kept, err := c.Save(); err != nil || kept != "config.json.1" {
				t.Fatalf("kept %q, %v", kept, err)
			}
			holds(t, dir, "config.json.1", text)
			if got, _ := Load(); got.Theme != "large" || got.Fault() != nil {
				t.Errorf("saved: %s, %v", got.Theme, got.Fault())
			}
			// the same again is not kept twice, and another is beside it
			write(text)
			if kept, err := c.Save(); err != nil || kept != "config.json.1" {
				t.Errorf("the same again: kept %q, %v", kept, err)
			}
			write(text + "x")
			if kept, err := c.Save(); err != nil || kept != "config.json.2" {
				t.Errorf("another: kept %q, %v", kept, err)
			}
			holds(t, dir, "config.json.1", text)
			holds(t, dir, "config.json.2", text+"x")
		})
	}
}

// One setting with a value it cannot have takes no other with it.
func TestOneWrongValueLeavesTheOthers(t *testing.T) {
	dir, write := folder(t)
	const text = "{\"theme\": \"nord\",\n\"frame_hz\": \"sixty\",\n\"midi_device\": \"/dev/midi1\", \"osc_in_port\": 1.5}"
	write(text)
	c, _ := Load()
	if f := c.Fault(); f == nil || f.All() || f.Line != 2 || strings.Join(f.Settings, " ") != "frame_hz osc_in_port" {
		t.Fatalf("fault: %+v", f)
	}
	if c.Theme != "nord" || c.MidiDev != "/dev/midi1" || c.FrameHz != 60 || c.OSCInPort != 8000 {
		t.Errorf("read: %+v", c)
	}
	if _, err := c.Save(); err != nil {
		t.Fatal(err)
	}
	holds(t, dir, "config.json.1", text)
	if got, _ := Load(); got.Theme != "nord" || got.MidiDev != "/dev/midi1" || got.Fault() != nil {
		t.Errorf("saved: %+v", got)
	}
}

// Edited while susynth is open: what is right in it is taken, and where it
// has a mistake the settings are as they are here.
func TestEditedWhileOpen(t *testing.T) {
	dir, write := folder(t)
	first := Default()
	first.Theme, first.FrameHz, first.MouseOff = "nord", 30, true
	if _, err := first.Save(); err != nil {
		t.Fatal(err)
	}
	c, _ := Load()
	c.BPM = 99
	write(`{"theme": "large", "frame_hz": "x"}`)
	if kept, err := c.Save(); err != nil || kept != "config.json.1" {
		t.Fatalf("kept %q, %v", kept, err)
	}
	if got, _ := Load(); got.Theme != "large" || got.FrameHz != 30 || got.BPM != 99 || got.MouseOff {
		t.Errorf("one wrong value: %+v", got)
	}
	c, _ = Load()
	write(`{"theme": "large"`)
	if kept, err := c.Save(); err != nil || kept != "config.json.2" {
		t.Fatalf("kept %q, %v", kept, err)
	}
	if got, _ := Load(); got.Theme != "large" || got.FrameHz != 30 || got.BPM != 99 {
		t.Errorf("cut short: %+v", got)
	}
	holds(t, dir, "config.json.2", `{"theme": "large"`)
}

// Some Windows editors begin a file with a byte order mark: no mistake.
func TestAByteOrderMarkIsNoMistake(t *testing.T) {
	_, write := folder(t)
	write("\xef\xbb\xbf{\"theme\": \"nord\"}")
	if c, first := Load(); first || c.Fault() != nil || c.Theme != "nord" {
		t.Errorf("first %v, fault %v, theme %s", first, c.Fault(), c.Theme)
	}
}

// What cannot be kept is not written over.
func TestWhatCannotBeKeptIsLeft(t *testing.T) {
	dir, _ := folder(t)
	if err := os.Mkdir(filepath.Join(dir, "config.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	c, first := Load()
	if first || c.Fault() == nil {
		t.Fatalf("first %v, fault %v", first, c.Fault())
	}
	if kept, err := c.Save(); err == nil || kept != "" {
		t.Errorf("kept %q, %v", kept, err)
	}
}

// A number out of range and a word that is no choice are mistakes too.
func TestAValueItCannotHaveIsAMistake(t *testing.T) {
	for text, name := range map[string]string{
		"{\"theme\": \"nord\",\n\"bpm\": 4000}":           "bpm",
		"{\"theme\": \"nord\",\n\"frame_hz\": 45}":        "frame_hz",
		"{\"theme\": \"nord\",\n\"change_on\": \"beat\"}": "change_on",
	} {
		dir, write := folder(t)
		write(text)
		c, _ := Load()
		if f := c.Fault(); f == nil || f.Line != 2 || strings.Join(f.Settings, " ") != name {
			t.Errorf("%s: fault %+v", name, f)
		}
		if d := Default(); c.Theme != "nord" || c.BPM != d.BPM || c.FrameHz != d.FrameHz || c.ChangeOn != d.ChangeOn {
			t.Errorf("%s: read %+v", name, c)
		}
		if kept, err := c.Save(); err != nil || kept != "config.json.1" {
			t.Errorf("%s: kept %q, %v", name, kept, err)
		}
		holds(t, dir, "config.json.1", text)
	}
	_, write := folder(t)
	for _, bpm := range []string{"90", "10", "999"} { // the engine plays them all
		write(`{"bpm": ` + bpm + `, "frame_hz": 30, "change_on": "now"}`)
		if c, _ := Load(); c.Fault() != nil || c.ChangeOn != "now" || c.BPM < 10 {
			t.Errorf("nothing wrong at %s: %v", bpm, c.Fault())
		}
	}
}

// The line that is said is the setting's own, wherever else its name stands.
func TestTheLineIsTheSettingsOwn(t *testing.T) {
	_, write := folder(t)
	write("{\n\"last_set\": \"bpm\",\n\"midi_map\": [{\"bpm\": 1}],\n\"bpm\": 4000}")
	if c, _ := Load(); c.Fault() == nil || c.Fault().Line != 4 {
		t.Errorf("fault: %+v", c.Fault())
	}
}
