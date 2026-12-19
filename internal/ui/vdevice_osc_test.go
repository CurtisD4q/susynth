package ui

import (
	"strings"
	"testing"
)

// A script drives the MIDI device by OSC: its faders, its keys while a
// take is recorded, the take's end, and which take plays; what is no
// message of the device's is said, and what is Glicol's is let by.
func TestAScriptDrivesTheDeviceByOSC(t *testing.T) {
	a := testApp()
	a.uiDo, a.laterMsgs = make(chan func(), 16), make(chan laterMsg, 16)
	a.ed = newEditor("// bpm 120\n// midi notes play lead\nlead: seq 60 _ 62 _ >> sawsynth 0.01 0.2 >> mul 0.3\n")
	a.lineSnap = a.ed.Lines()
	osc := func(addr string, args ...string) bool {
		took := a.deviceOSC(addr, args)
		a.pollDo()
		return took
	}
	if osc("/glicol/amp", "0.5") || osc("/dirt/play") {
		t.Fatal("a message that is not the device's was taken")
	}
	if !osc("/midi/fader", "2", "80") || !osc("/midi/cc", "20", "5") || !osc("/midi/cc", "74", "9") || !osc("/midi/pad", "3") {
		t.Fatal("a fader, a control or a pad was not taken")
	}
	if a.vd.faders[1] != 80 || a.vd.faders[0] != 5 {
		t.Errorf("the faders: %v", a.vd.faders)
	}
	// a take: notes by OSC, placed by the beat heard as each came
	beat := 4.0
	a.vdBeat = func() float64 { return beat }
	a.vd.rec, a.vd.recFrom = true, 4
	for _, n := range [][2]string{{"64", "90"}, {"67", ""}} {
		if n[1] == "" {
			osc("/midi/note", n[0])
		} else {
			osc("/midi/note", n[0], n[1])
		}
		beat += 2
	}
	if len(a.vd.recNotes) != 2 || a.vd.recNotes[1].Beat != 2 || a.vd.recNotes[1].Velocity != 100 || a.vd.last != "G4" {
		t.Fatalf("recorded: %+v, last %q", a.vd.recNotes, a.vd.last)
	}
	osc("/midi/record", "stop")
	if a.vd.rec || !strings.Contains(a.ed.Text(), "// lead take 1: seq 64 _ _ _ _ _ _ _ 67 _ _ _ _ _ _ _\n") || !strings.Contains(a.ed.Text(), "// lead vel 90 100\n") {
		t.Fatalf("the take:\n%s", a.ed.Text())
	}
	osc("/midi/record", "stop") // nothing is being recorded: nothing happens
	osc("/midi/take", "previous")
	if !strings.Contains(a.ed.Text(), "\nlead: seq 60 _ 62 _ >> sawsynth") {
		t.Errorf("the take before:\n%s", a.ed.Text())
	}
	osc("/midi/take", "1")
	if !strings.Contains(a.ed.Text(), "\nlead: seq 64 _ _ _") {
		t.Errorf("take 1:\n%s", a.ed.Text())
	}
	osc("/midi/take", "next")
	if !strings.Contains(a.ed.Text(), "\nlead: seq 60 _ 62 _ >> sawsynth") {
		t.Errorf("round to the first:\n%s", a.ed.Text())
	}
	osc("/midi/take", "7")
	if !said(a, "lead has no take 7") {
		t.Errorf("a take that is not there: %q", lastSaid(a))
	}
	// what cannot be: taken as the device's, said, and nothing done
	before, faders := a.ed.Text(), a.vd.faders
	for len(a.laterMsgs) > 0 {
		<-a.laterMsgs
	}
	bad := [][]string{{"/midi/note", "200"}, {"/midi/note", "60", "0"}, {"/midi/note"}, {"/midi/cc", "20"}, {"/midi/pad", "9"}, {"/midi/fader", "0", "5"}, {"/midi/fader", "1", "x"}, {"/midi/record", "now"}, {"/midi/take"}, {"/midi/take", "soon"}, {"/midi/dance", "1"}}
	for _, m := range bad {
		if !osc(m[0], m[1:]...) {
			t.Errorf("%v was not taken as the device's", m)
		}
	}
	if len(a.laterMsgs) != len(bad) || a.ed.Text() != before || a.vd.faders != faders {
		t.Errorf("%d of %d were said; the faders %v", len(a.laterMsgs), len(bad), a.vd.faders)
	}
	if m := <-a.laterMsgs; !m.isErr || !strings.Contains(m.text, "OSC /midi/note 200: a note is 0 to 127") {
		t.Errorf("said: %+v", m)
	}
}
