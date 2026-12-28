package ui

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/songstate"
)

// twoApps are two susynths on the same folders, as two terminals have.
func twoApps(t *testing.T) (a, b *App) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("SUSYNTH_CONFIG", filepath.Join(dir, "config"))
	t.Setenv("SUSYNTH_DATA", filepath.Join(dir, "data"))
	a, b = testApp(), testApp()
	for _, x := range []*App{a, b} {
		x.live, x.setlist, x.plugOver = -1, nil, nil
	}
	return a, b
}

// A mix one saved with the song is not lost when the other saves it, and
// the other is told.
func TestTwoOnOneSetKeepEachOthersMix(t *testing.T) {
	a, b := twoApps(t)
	p := filepath.Join(t.TempDir(), "s.glicol")
	os.WriteFile(p, []byte("pad: sin 55\n"), 0o644)
	a.loadSet(p)
	b.loadSet(p)
	a.setSnapshots(map[string]engine.MixSnapshot{"chorus": {}})
	a.startMix = map[string]engine.TrackMix{"pad": {Level: 0.5}}
	a.saveSet(p)
	b.saveSet(p)
	if !strings.Contains(b.status, "another susynth saved the mix and kept mixes: left as it has it") {
		t.Errorf("b says %q", b.status)
	}
	st, err := songstate.Read(songstate.Path(p))
	if err != nil || st.Mix.Tracks["pad"].Level != 0.5 || len(st.Snapshots) != 1 {
		t.Errorf("the state: %+v %v", st, err)
	}
	b.startMix = map[string]engine.TrackMix{"pad": {Level: 0.8}}
	b.saveSet(p)
	if !strings.Contains(b.status, "another susynth's mix is kept in s.before.state") {
		t.Errorf("b says %q", b.status)
	}
	if st, err := songstate.Read(filepath.Join(filepath.Dir(p), "s.before.state")); err != nil || st.Mix.Tracks["pad"].Level != 0.5 {
		t.Errorf("a's state: %+v %v", st, err)
	}
	// a state taken from elsewhere is one's own change
	c := testApp()
	c.loadSet(p)
	c.takeStateFile(filepath.Join(filepath.Dir(p), "s.before.state"))
	c.saveSet(p)
	if st, _ := songstate.Read(songstate.Path(p)); st.Mix.Tracks["pad"].Level != 0.5 || strings.Contains(c.status, "another") {
		t.Errorf("a state taken up and saved: %+v, %q", st.Mix, c.status)
	}
}

// Each change of the set list and of a plug-in's layout goes on what the
// other has saved.
func TestTwoChangeTheListsBothKeep(t *testing.T) {
	a, b := twoApps(t)
	a.addToSetlist("one")
	b.addToSetlist("two")
	a.addToSetlist("three")
	a.live = 2
	is := func(want ...string) {
		t.Helper()
		file, _ := os.ReadFile(paths.SetlistFile())
		if got := strings.Fields(string(file)); !slices.Equal(got, want) {
			t.Errorf("the set list is %v, not %v", got, want)
		}
	}
	is("one", "two", "three")
	b.removeFromSetlist(0) // b's list is one, two
	is("two", "three")
	if at := a.moveInSetlist(2, -1); at != 0 || a.live != 0 { // a's was one, two, three
		t.Errorf("moved to %d, live %d", at, a.live)
	}
	is("three", "two")
	a.removeFromSetlist(5)
	if a.moveInSetlist(9, 1); len(a.setlist) != 2 {
		t.Errorf("%v", a.setlist)
	}

	a.plugOverrides()
	b.plugOverrides()
	a.setPlugOverride("Dexed", plugOverride{Kind: "synth"})
	b.setPlugOverride("Surge", plugOverride{Kind: "synth"})
	c := testApp()
	c.plugOver = nil
	if got := c.plugOverrides(); got["Dexed"].Kind != "synth" || got["Surge"].Kind != "synth" {
		t.Errorf("the layouts: %+v", got)
	}
}

// OSC in is on in the settings, and another susynth has the port: it is
// off here, and stays on in the settings.
func TestAPortAnotherHasStaysOnInTheSettings(t *testing.T) {
	a, _ := twoApps(t)
	other, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer other.Close()
	set := config.Default()
	set.OSCIn, set.OSCInPort = true, other.LocalAddr().(*net.UDPAddr).Port
	if _, err := set.Save(); err != nil {
		t.Fatal(err)
	}
	a.cfg, _ = config.Load()
	a.applyOutputs()
	if a.cfg.OSCIn || !strings.Contains(a.status, "OSC in") {
		t.Fatalf("on: %v, says %q", a.cfg.OSCIn, a.status)
	}
	a.applyOutputs() // another setting was changed
	a.saveConfig()
	if got, _ := config.Load(); !got.OSCIn {
		t.Error("it was switched off for good")
	}
	// switched off by hand once it is free, it is off
	other.Close()
	a.cfg.OSCIn = true
	a.applyOutputs()
	if !a.cfg.OSCIn {
		t.Fatalf("the port is free: %q", a.status)
	}
	a.cfg.OSCIn = false
	a.applyOutputs()
	a.saveConfig()
	if got, _ := config.Load(); got.OSCIn {
		t.Error("switched off, it is still on in the settings")
	}
}

// Settings says why OSC in is off for as long as another has its port.
func TestSettingsSaysWhyOSCInIsOff(t *testing.T) {
	_, a := twoApps(t)
	other, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer other.Close()
	port := other.LocalAddr().(*net.UDPAddr).Port
	t.Cleanup(func() {
		if a.oscIn != nil {
			a.oscIn.Close()
		}
	})
	is := func(when, want string) {
		t.Helper()
		a.oscInLook = time.Time{}
		if got := a.settingValue(setOSCIn); got != want {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	is("off", "off")
	a.cfg.OSCInPort, a.cfg.OSCIn = port, true
	a.applyOutputs()
	a.say("something else", false) // the message row says other things by now
	taken := fmt.Sprintf("off: port %d in use", port)
	is("taken", taken)
	if got := a.settingHint(setOSCIn); !strings.HasPrefix(got, fmt.Sprintf("port %d is in use by another program", port)) {
		t.Errorf("the line below: %q", got)
	}
	a.applyOutputs() // a change of another output
	is("still taken", taken)
	a.changeSetting(setOSCIn, 1, false)
	is("tried again", taken)
	other.Close()
	is("the other has ended", fmt.Sprintf("off: port %d free", port))
	a.changeSetting(setOSCIn, 1, false)
	is("turned on", fmt.Sprintf("on, port %d", port))
	a.changeSetting(setOSCIn, 1, false)
	is("turned off", "off")
	if got := a.settingHint(setOSCIn); !strings.HasPrefix(got, "take OSC messages") {
		t.Errorf("the line below, turned off: %q", got)
	}
	a.cfg.OSCInPort, a.cfg.OSCIn = 70000, true
	a.applyOutputs()
	is("a port that is none", "off: port 70000 is not a port number")
}

// A device that is unplugged when susynth starts, and a host that is not
// found, stay chosen in the settings for the next start.
func TestWhatIsNotThereStaysInTheSettings(t *testing.T) {
	a, _ := twoApps(t)
	dir := t.TempDir()
	out, in := filepath.Join(dir, "midi-out"), filepath.Join(dir, "midi-in")
	set := config.Default()
	set.MidiDev, set.MidiIn = out, in
	set.OSC, set.OSCAddr = true, "127.0.0.1:no-such-port"
	set.Save()
	a.cfg, _ = config.Load()
	a.applyOutputs()
	if a.cfg.OSC || a.cfg.MidiDev != "" || a.cfg.MidiIn != "" || strings.Count(a.status, "your setting stays") != 3 {
		t.Fatalf("on: %+v, says %q", a.cfg, a.status)
	}
	for _, row := range []int{setMidiDev, setMidiIn} {
		if got := a.settingValue(row); got != "off: not there" {
			t.Errorf("the row says %q", got)
		}
	}
	a.applyOutputs() // another setting was changed
	a.saveConfig()
	if got, _ := config.Load(); !got.OSC || got.MidiDev != out || got.MidiIn != in {
		t.Errorf("forgotten: %v %q %q", got.OSC, got.MidiDev, got.MidiIn)
	}
	// taken off by hand, they are off
	a.changeSetting(setOSC, -1, false)
	a.finishPrompt("mididev", "")
	a.finishPrompt("midiin", "")
	if got, _ := config.Load(); got.OSC || got.MidiDev != "" || got.MidiIn != "" {
		t.Errorf("taken off, they are on in the settings: %v %q %q", got.OSC, got.MidiDev, got.MidiIn)
	}
}
