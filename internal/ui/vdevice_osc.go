package ui

import (
	"fmt"
	"strings"

	"github.com/susynth/susynth-glicol/internal/live"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// Everything the MIDI device does by a key, a script or another program on
// this computer can ask for by OSC (with OSC in on, in Settings):
//
//	/midi/note 64            a key, as hard as 100; /midi/note 64 127 harder
//	/midi/cc 20 96           a control, as a controller's: what // midi cc lines and MIDI learn say
//	/midi/pad 3              a pad of the device, 1 to 8
//	/midi/fader 2 80         a fader of the device, 1 to 8, to 0-127
//	/midi/record start       a take begins; stop ends it and writes it
//	/midi/take next          the chain plays the next take; previous, or a number
//	/mixer/snapshot chorus   the mix goes to one kept by name
//
// A message comes in on the listener's own thread. What is to sound is
// taken in at once, as a controller's is (midiGot); what changes the
// device or the code waits for the pages, between frames (uiDo).

// do has fn done by the pages, between frames.
func (a *App) do(fn func()) {
	select {
	case a.uiDo <- fn:
	default: // the pages are not keeping up: it is let go
	}
}

// pollDo does what was asked of the pages since the last frame.
func (a *App) pollDo() {
	for {
		select {
		case fn := <-a.uiDo:
			fn()
		default:
			return
		}
	}
}

// deviceOSC takes an OSC message for the MIDI device, and reports whether
// it was one.
func (a *App) deviceOSC(addr string, args []string) bool {
	if addr == "/mixer/snapshot" { // a mix kept by name (snapshots.go)
		if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
			a.later("OSC /mixer/snapshot takes the name of a mix that is kept", true)
			return true
		}
		name := strings.TrimSpace(args[0])
		a.do(func() { a.goMix(name) })
		return true
	}
	what, ok := strings.CutPrefix(addr, "/midi/")
	if !ok {
		return false
	}
	bad := func(how string) bool {
		a.later("OSC "+addr+" "+strings.Join(args, " ")+": "+how, true)
		return true
	}
	nums := make([]int, len(args))
	for i, s := range args {
		f, err := songmodel.Number(strings.TrimSpace(s))
		if err != nil {
			nums[i] = -1
			continue
		}
		nums[i] = int(f + 0.5)
	}
	in := func(i, lo, hi int) bool { return i < len(nums) && nums[i] >= lo && nums[i] <= hi }
	switch what {
	case "note":
		vel := 100
		if len(args) == 2 {
			vel = nums[1]
		}
		if len(args) < 1 || len(args) > 2 || !in(0, 0, 127) || vel < 1 || vel > 127 {
			return bad("a note is 0 to 127, and how hard 1 to 127: /midi/note 64 100")
		}
		note, beat := nums[0], a.heardBeat()
		a.vdSend("note_on", vdKeyChannel, note, vel)
		a.do(func() {
			a.vdInit()
			a.vd.last, a.vd.lastKey = noteName(note), 0
			a.vd.recBy = "a script (OSC)"
			a.recNoteAt(beat, note, vel)
		})
	case "cc":
		if len(args) != 2 || !in(0, 0, 127) || !in(1, 0, 127) {
			return bad("a control and its value are 0 to 127: /midi/cc 20 96")
		}
		a.vdSend("control_change", vdKeyChannel, nums[0], nums[1])
		if i := nums[0] - vdFaderCC; i >= 0 && i < vdFaders { // one of the device's own: it shows it
			v := nums[1]
			a.do(func() { a.vdInit(); a.vd.faders[i] = v })
		}
	case "pad":
		if len(args) != 1 || !in(0, 1, vdPads) {
			return bad(fmt.Sprintf("the pads are 1 to %d: /midi/pad 3", vdPads))
		}
		a.vdSend("note_on", live.DrumChannel, vdPadNote+nums[0]-1, 127)
	case "fader":
		if len(args) != 2 || !in(0, 1, vdFaders) || !in(1, 0, 127) {
			return bad(fmt.Sprintf("the faders are 1 to %d, at 0 to 127: /midi/fader 2 80", vdFaders))
		}
		i, v := nums[0]-1, nums[1]
		a.vdSend("control_change", vdKeyChannel, vdFaderCC+i, v)
		a.do(func() { a.vdInit(); a.vd.faders[i] = v })
	case "record":
		if len(args) != 1 || (args[0] != "start" && args[0] != "stop") {
			return bad("/midi/record start, or stop")
		}
		start := args[0] == "start"
		a.do(func() {
			a.vdInit()
			switch {
			case start && !a.vd.rec:
				a.recStart()
			case !start && a.vd.rec:
				a.recStop()
			}
		})
	case "take":
		if len(args) != 1 {
			return bad("/midi/take next, previous, or a take's number")
		}
		switch w := args[0]; {
		case w == "next":
			a.do(func() { a.stepTake(1) })
		case w == "previous":
			a.do(func() { a.stepTake(-1) })
		case in(0, 0, 9999):
			n := nums[0]
			a.do(func() { a.useTake(n) })
		default:
			return bad("/midi/take next, previous, or a take's number")
		}
	default:
		return bad("the MIDI device takes /midi/note, cc, pad, fader, record and take")
	}
	return true
}
