package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/midi"
)

// MIDI learn: a knob or fader on a controller is tied to something on
// screen by pointing at the thing, pressing l, and moving the knob. What
// was learnt is kept in the settings, so it holds from one day to the next.
//
// What a knob can move is named by a target:
//
//	master                 the master volume
//	track:<loop>           a loop's fader on the Mixer
//	plugin:<name>\x1f<control>   a plug-in's control
//
// MIDI arrives on its own goroutine; the messages are queued and acted on
// between frames, so they never meet the pages half-drawn.

// midiGot takes a message from a device: a control change is queued for
// what has been learnt.
func (a *App) midiGot(port string, m midi.Message) {
	if m.Kind == "" {
		return
	}
	hold := time.Duration(a.holdNs.Load()) // how long a played key stays lit: its length, at the tempo
	if hold <= 0 {
		hold = 500 * time.Millisecond
	}
	a.seen.saw(port, m, hold)
	if seq := a.seq; seq != nil {
		seq.MidiIn(m.Kind, m.Channel, m.Values)
	}
	if m.Kind == "control_change" && len(m.Values) == 2 {
		a.ccPorts.Store(m.Channel<<8|m.Values[0], port)
		select {
		case a.midiCC <- m:
		default: // the pages are not keeping up: drop it, the next move says the same
		}
	}
}

// pollMidi acts on the control changes that came in since the last frame.
func (a *App) pollMidi() {
	for {
		select {
		case m := <-a.midiCC:
			a.midiControl(m.Channel, m.Values[0], m.Values[1])
		default:
			return
		}
	}
}

func (a *App) midiControl(channel, control, value int) {
	// a controller's fader on the device's own numbers moves the fader shown
	if i := control - vdFaderCC; channel == vdKeyChannel && i >= 0 && i < vdFaders && a.vd.started {
		a.vd.faders[i] = value
	}
	if a.learning != "" {
		a.bind(channel, control, a.learning)
		a.learning = ""
		return
	}
	// the song's own line for this control wins over what is learnt for
	// every song: a knob moves one thing
	if a.seq != nil && a.seq.MidiBinds(true, control, channel) {
		return
	}
	if a.songMoves(channel, control, value) { // the song's line, with the set not running
		return
	}
	for _, b := range a.cfg.MidiMap {
		if b.Channel == channel && b.Control == control {
			a.moveTarget(b.Target, float64(value)/127)
		}
	}
}

// ccFrom says where a control last came from, as a line's tag has it
// ("fader 2, MIDI device"), "" if it has not moved since the start.
func (a *App) ccFrom(channel, control int) string {
	if port, ok := a.ccPorts.Load(channel<<8 | control); ok {
		return midi.Tag(port.(string), true, control, channel)
	}
	return ""
}

// bind ties a control to a target. A control moves one thing, and a thing
// is moved by one control: earlier ties of either are dropped.
func (a *App) bind(channel, control int, target string) {
	if a.bindSong(channel, control, target) { // the song's own wiring, in its sound file
		return
	}
	kept := a.cfg.MidiMap[:0:0]
	for _, b := range a.cfg.MidiMap {
		if b.Target != target && !(b.Channel == channel && b.Control == control) {
			kept = append(kept, b)
		}
	}
	a.cfg.MidiMap = append(kept, config.MidiBinding{Channel: channel, Control: control, Target: target})
	a.saveConfig()
	from := ""
	if tag := a.ccFrom(channel, control); tag != "" {
		from = " (" + tag + ")"
	}
	a.say(fmt.Sprintf("control %d on channel %d%s now moves %s, in every song (a set that is saved keeps its knobs with the song)", control, channel, from, targetName(target)), false)
}

// learn waits for the next control that moves, to tie it to target; asked
// again for the same thing, it stops waiting.
func (a *App) learn(target string) {
	if a.learning == target {
		a.learning = ""
		a.say("not learning", false)
		return
	}
	a.learning = target
	a.say("move a fader of the MIDI device (Alt+K), or a knob on a controller, to tie it to "+targetName(target)+" · l again cancels", false)
}

// forget drops what was learnt for a target.
func (a *App) forget(target string) {
	if a.forgetSong(target) {
		a.wired("the knob for " + targetName(target) + " is forgotten in this song")
		return
	}
	kept := a.cfg.MidiMap[:0:0]
	for _, b := range a.cfg.MidiMap {
		if b.Target != target {
			kept = append(kept, b)
		}
	}
	if len(kept) == len(a.cfg.MidiMap) {
		a.say("no knob is tied to "+targetName(target), false)
		return
	}
	a.cfg.MidiMap = kept
	a.saveConfig()
	a.say("the knob for "+targetName(target)+" is forgotten", false)
}

// learnt is the control tied to a target, as a short mark ("cc21").
func (a *App) learnt(target string) string {
	for _, m := range a.heardMaps() { // the song's own line first: it wins
		if lineTarget(m) == target {
			return fmt.Sprintf("cc%d", m.Number)
		}
	}
	for _, b := range a.cfg.MidiMap {
		if b.Target == target {
			return fmt.Sprintf("cc%d", b.Control)
		}
	}
	return ""
}

func targetName(target string) string {
	switch kind, rest, _ := strings.Cut(target, ":"); kind {
	case "master":
		return "the master volume"
	case "track":
		return rest + "'s fader"
	case "plugin":
		name, control, _ := strings.Cut(rest, "\x1f")
		return name + "'s " + control
	}
	return target
}

// moveTarget puts a learnt thing where its knob is: v runs from 0 to 1.
// A loop's fader reaches 1.25 at the top, with unity at four fifths of the
// way, as a desk's does.
func (a *App) moveTarget(target string, v float64) {
	switch kind, rest, _ := strings.Cut(target, ":"); kind {
	case "master":
		a.setMaster(engine.MixerSet{"volume": round2(v)}) // the master tops out at unity
	case "track":
		for _, t := range a.eng.Snapshot().Tracks {
			if t.Name == rest {
				a.eng.AdjustLevel(t.ID, v*1.25-t.Level)
			}
		}
	case "plugin":
		name, control, _ := strings.Cut(rest, "\x1f")
		if a.plugs == nil {
			return
		}
		for _, p := range a.plugs.Params(name) {
			if p.Name == control {
				a.setPlug(name, control, p.Min+v*(p.Max-p.Min))
				dirty := a.dirty
				a.touchPlug(name)
				a.dirty = dirty
			}
		}
	}
}

func round2(v float64) float64 { return float64(int(v*100+0.5)) / 100 }

// setMaster changes the master's controls by hand, and notes the move so
// Alt+w can write it as code.
func (a *App) setMaster(set engine.MixerSet) {
	a.eng.SetMixer(set)
	for _, k := range []string{"volume", "drive", "hpf", "lpf"} {
		if v, ok := set[k]; ok {
			a.eng.NoteMove("master", "mixer", k, num(v))
		}
	}
}

// setPlug changes a plug-in's control by hand, and notes the move.
func (a *App) setPlug(name, control string, v float64) {
	a.plugs.Set(name, control, v, 0)
	a.eng.NoteMove("plugin:"+name, "set", control, num(v))
}
