package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/susynth/susynth-glicol/internal/midi"
	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// A saved set's wiring is written to its sound file, each line with where
// its control came from: what a pad or fader does, which chain the keys
// play, what MIDI learn ties, and a log of the takes. The set keeps only
// its music; a line the set has itself is still the one changed.
func TestTheSongsWiringGoesInItsSoundFile(t *testing.T) {
	a, _ := plugApp(t)
	takeClock = func() time.Time { return time.Date(2026, 12, 20, 14, 2, 0, 0, time.UTC) }
	defer func() { takeClock = time.Now }()
	a.midiCC = make(chan midi.Message, 16)
	set := "// bpm 120\n// midi cc 27 level drums\nlead: seq 60 _ 62 _ >> sawsynth 0.01 0.2 >> mul 0.3\ndrums: seq 60 >> bd 0.1\n"
	a.ed.SetText(set)
	a.saveSet("wired")
	a.loadSet("wired")
	sound := func() string {
		t.Helper()
		b, err := os.ReadFile(soundfile.Path(a.setFile))
		if err != nil {
			t.Fatalf("no sound file: %v (said %q)", err, lastSaid(a))
		}
		return string(b)
	}
	has := func(what, line string) {
		t.Helper()
		if !strings.Contains(sound(), line+"\n") {
			t.Fatalf("%s: no line %q in the sound file:\n%s\n(said %q)", what, line, sound(), lastSaid(a))
		}
	}
	a.gotoPage(pagePlay)
	a.handleKey(key{kind: kRune, r: 'K', alt: true})
	a.handleKey(rk('4')) // all together: the small device

	// m: the keys play lead
	a.deviceTyped("vdplay", "lead")
	has("the keys", "midi notes play lead")
	// pad 1, and fader 1
	a.vd.sel = 0
	a.deviceTyped("vdmap", "toggles drums")
	has("a pad", "midi note 36 toggles drums  # pad 1, MIDI device")
	a.vd.sel = vdPads
	a.deviceTyped("vdmap", "level lead")
	has("a fader", "midi cc 20 level lead  # fader 1, MIDI device")
	a.deviceTyped("vdmap", "filter lead")
	has("a fader, again", "midi cc 20 filter lead  # fader 1, MIDI device")
	if strings.Contains(sound(), "level lead") || a.ed.Text() != set {
		t.Fatalf("a fader does one thing, and the set is not written to:\n%s\n%s", sound(), a.ed.Text())
	}
	if m, ok := vdMapOf(a.heardSet(), vdPads); !ok || m.Text() != "filter lead" || !strings.Contains(a.deviceLine(), "keys play lead") {
		t.Errorf("the device should read back what it wrote: %+v %q", m, a.deviceLine())
	}
	// what cannot be: said, and not written
	a.deviceTyped("vdmap", "level ghost")
	if !said(a, "no chain called ghost") || strings.Contains(sound(), "ghost") {
		t.Errorf("a chain that is not there: %q\n%s", lastSaid(a), sound())
	}
	// fader 8 is the set's own: its line in the set is the one changed
	a.vd.sel = vdPads + 7
	a.deviceTyped("vdmap", "filter drums")
	if !strings.Contains(a.ed.Text(), "// midi cc 27 filter drums\n") || strings.Contains(sound(), "cc 27") {
		t.Errorf("the set's own line should be rewritten:\n%s\n%s", a.ed.Text(), sound())
	}
	a.vd.sel = vdPads
	a.deviceTyped("vdmap", "nothing")
	if strings.Contains(sound(), "cc 20") {
		t.Errorf("nothing takes the line out:\n%s", sound())
	}

	// MIDI learn: the master, from fader 2 of the device
	a.learn("master")
	a.midiGot(midi.DevicePort, midi.Message{Kind: "control_change", Channel: 1, Values: []int{21, 64}})
	a.pollMidi()
	has("learn", "midi cc 21 channel 1 master  # fader 2, MIDI device")
	if len(a.cfg.MidiMap) != 0 || a.learnt("master") != "cc21" || !said(a, "in this song") {
		t.Errorf("learnt for the song, not for every song: %+v %q %q", a.cfg.MidiMap, a.learnt("master"), lastSaid(a))
	}
	a.midiGot(midi.DevicePort, midi.Message{Kind: "control_change", Channel: 1, Values: []int{21, 64}})
	a.pollMidi()
	if amp := a.eng.Mixer().Amp; amp != 0.5 {
		t.Errorf("the song's knob moves the master with nothing playing: %v", amp)
	}
	// learnt again from another knob: one knob for one thing
	a.learn("master")
	a.midiGot("Launchkey Mini", midi.Message{Kind: "control_change", Channel: 2, Values: []int{74, 1}})
	a.pollMidi()
	has("learn again", "midi cc 74 channel 2 master  # Launchkey Mini")
	if strings.Contains(sound(), "cc 21") {
		t.Errorf("the knob before should be let go:\n%s", sound())
	}
	// a control the set has a line for is the set's
	a.learn("track:lead")
	a.midiGot(midi.DevicePort, midi.Message{Kind: "control_change", Channel: 1, Values: []int{27, 1}})
	a.pollMidi()
	if !said(a, "is the set's already") || strings.Contains(sound(), "cc 27") {
		t.Errorf("the set's control: %q", lastSaid(a))
	}
	// kept for every song, and forgotten in this one
	a.keepLearnt()
	if len(a.cfg.MidiMap) != 1 || !said(a, "kept for every song") {
		t.Errorf("kept: %+v %q", a.cfg.MidiMap, lastSaid(a))
	}
	a.forget("master")
	if strings.Contains(sound(), "master") || !said(a, "forgotten in this song") || len(a.cfg.MidiMap) != 1 {
		t.Errorf("forgotten in the song alone:\n%s\n%q", sound(), lastSaid(a))
	}

	// a take: its notes in the set, its log in the sound file
	beat := 8.0
	a.vdBeat = func() float64 { return beat }
	a.vd.rec, a.vd.recFrom, a.vd.recBy = true, 8, "MIDI device"
	a.recNote(64, 90)
	a.recNote(67, 90)
	beat = 11.9
	hit(a, ' ')
	has("a take", "take lead 1 · 2 notes over 1 bar · MIDI device · 2026-12-20 14:02 · in use")
	if !strings.Contains(a.ed.Text(), "lead: seq 64") || !strings.Contains(a.ed.Text(), "~leadv2: seq 67") {
		t.Errorf("the take's notes are the set's:\n%s", a.ed.Text())
	}
	a.stepTake(-1) // back to the notes it had before
	if strings.Contains(sound(), "in use") {
		t.Errorf("no logged take is in use now:\n%s", sound())
	}
	a.stepTake(1)
	has("the take again", "take lead 1 · 2 notes over 1 bar · MIDI device · 2026-12-20 14:02 · in use")
	if probs, _ := a.sound.Check(); len(probs) != 0 || len(a.sound.Takes) != 1 {
		t.Errorf("the file written should read back clean: %v %+v", probs, a.sound.Takes)
	}
	// a second take, taken back with ^Z: saving takes it out of the log
	beat = 16
	a.vd.rec, a.vd.recFrom = true, 16
	a.recNote(60, 90)
	beat = 19.9
	hit(a, ' ')
	has("a second take", "take lead 2 · 1 note over 1 bar · MIDI device · 2026-12-20 14:02 · in use")
	a.ed.Undo()
	a.saveSet("wired")
	if got := sound(); strings.Contains(got, "take lead 2") || !strings.Contains(got, "take lead 1 · 2 notes over 1 bar · MIDI device · 2026-12-20 14:02 · in use\n") {
		t.Errorf("saved without take 2, the log should lose it and keep take 1:\n%s", got)
	}
	// a fader with a job in the song: learning it for another says what it did
	a.vd.sel = vdPads + 2
	a.deviceTyped("vdmap", "filter drums")
	a.learn("track:lead")
	a.midiGot(midi.DevicePort, midi.Message{Kind: "control_change", Channel: 1, Values: []int{22, 64}})
	a.pollMidi()
	if !said(a, "lead's fader in this song (in place of filter drums)") || strings.Contains(sound(), "filter drums") {
		t.Errorf("learning over a job: %q\n%s", lastSaid(a), sound())
	}
}

// A set that is not saved has no sound file: the device writes into the
// set, and MIDI learn into the settings, as before.
func TestAnUnsavedSetKeepsItsWiringAsBefore(t *testing.T) {
	a := testApp()
	a.midiCC = make(chan midi.Message, 16)
	a.ed = newEditor("lead: seq 60 >> sawsynth 0.01 0.1\n")
	a.lineSnap = a.ed.Lines()
	a.handleKey(key{kind: kRune, r: 'K', alt: true})
	a.handleKey(rk('4'))
	a.deviceTyped("vdplay", "lead")
	a.vd.sel = vdPads
	a.deviceTyped("vdmap", "level lead")
	if !strings.Contains(a.ed.Text(), "// midi notes play lead\n") || !strings.Contains(a.ed.Text(), "// midi cc 20 level lead\n") {
		t.Errorf("the set:\n%s", a.ed.Text())
	}
	a.learn("master")
	a.midiGot(midi.DevicePort, midi.Message{Kind: "control_change", Channel: 1, Values: []int{21, 64}})
	a.pollMidi()
	if len(a.cfg.MidiMap) != 1 || !said(a, "in every song") {
		t.Errorf("learnt: %+v %q", a.cfg.MidiMap, lastSaid(a))
	}
}
