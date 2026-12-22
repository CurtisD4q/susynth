package midi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestControllerTags(t *testing.T) {
	t.Setenv("SUSYNTH_GLICOL_DATA", t.TempDir())
	reloadControllers()
	defer reloadControllers()
	cs, probs := Controllers()
	if len(probs) > 0 || len(cs) < 7 {
		t.Fatalf("controllers %d, problems %v", len(cs), probs)
	}
	for _, c := range []struct {
		port  string
		cc    bool
		n, ch int
		want  string
	}{
		{DevicePort, true, DeviceFaderCC + 1, 0, "fader 2, MIDI device"},
		{DevicePort, false, DevicePadNote, 10, "pad 1, MIDI device"},
		{"nanoKONTROL2:nanoKONTROL2 MIDI 1 24:0", true, 16, 1, "knob 1, Korg nanoKONTROL2"},
		{"nanoKONTROL2 MIDI 1", true, 41, 1, "play, Korg nanoKONTROL2"},
		{"Minilab3:Minilab3 Minilab3 MIDI 28:0", true, 93, 1, "encoder 5, Arturia MiniLab 3"},
		{"Minilab3 MIDI", false, 45, 10, "pad B2, Arturia MiniLab 3"},
		{"Launchkey Mini MK3 MIDI 1", true, 21, 1, "knob 1, Novation Launchkey Mini MK3"},
		{"Launchkey Mini MK3 MIDI 1", false, 36, 10, "pad 1, Novation Launchkey Mini MK3"},
		{"Launchkey Mini MK3 MIDI 1", false, 36, 1, "Novation Launchkey Mini MK3"}, // a key, not a pad
		{"Launch Control XL 3 MIDI", true, 5, 16, "fader 1, Novation Launch Control XL 3"},
		{"Launch Control XL:Launch Control XL MIDI 1", true, 84, 9, "fader 8, Novation Launch Control XL"},
		{"MPK mini 3 MIDI 1", true, 70, 1, "knob 1, Akai MPK mini MK3"},
		{"X-TOUCH MINI MIDI 1", false, 3, 11, "encoder push 4, Behringer X-TOUCH MINI"},
		{"Some Synth MIDI 1", true, 21, 1, "Some Synth MIDI 1"},
	} {
		if got := Tag(c.port, c.cc, c.n, c.ch); got != c.want {
			t.Errorf("Tag(%q, %v, %d, %d) = %q, want %q", c.port, c.cc, c.n, c.ch, got, c.want)
		}
	}
}

// TestControllerFile: a file in the library names a controller, in place
// of the table's, and one it cannot read is said with its line.
func TestControllerFile(t *testing.T) {
	data := t.TempDir()
	t.Setenv("SUSYNTH_GLICOL_DATA", data)
	reloadControllers()
	defer reloadControllers()
	dir := ControllersDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "mine.txt"), []byte("controller My nano\nport nanokontrol2  # as I set it up\ncc 16-23 dial 1-8\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "bad.txt"), []byte("controller X\ncc 1-4 knob 1-3\n"), 0o644)
	if got := Tag("nanoKONTROL2 MIDI 1", true, 17, 1); got != "dial 2, My nano" {
		t.Errorf("a library file's controller: %q", got)
	}
	_, probs := Controllers()
	if len(probs) != 1 || !strings.Contains(probs[0].Error(), "bad.txt line 2") {
		t.Errorf("problems %v", probs)
	}
}

// reloadControllers has Controllers read the library's files again.
func reloadControllers() {
	ctlMu.Lock()
	ctlLoaded = nil
	ctlMu.Unlock()
}
