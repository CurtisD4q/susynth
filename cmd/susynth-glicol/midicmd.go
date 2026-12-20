package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/susynth/susynth-glicol/internal/config"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/live"
	"github.com/susynth/susynth-glicol/internal/midi"
	"github.com/susynth/susynth-glicol/internal/paths"
	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// learntName says what MIDI learn tied a control to, as its target has it
// (master, track:NAME, plugin:NAME\x1fCONTROL).
func learntName(target string) string {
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

// learntHidden says which of the controls learnt for every song (MIDI
// learn, kept in the settings) code has a line of its own for: the song's
// line wins, and the learnt one does nothing while this song plays.
func learntHidden(code string) []string {
	cfg, _ := config.Load()
	var out []string
	for _, b := range cfg.MidiMap {
		for _, m := range glicol.MidiMaps(code) {
			if m.Bad == "" && m.CC && m.Number == b.Control && (m.Channel == 0 || m.Channel == b.Channel) {
				out = append(out, fmt.Sprintf("midi: cc %d is learnt for every song (%s), but this song has it %s: the song wins here", b.Control, learntName(b.Target), m.Text()))
				break
			}
		}
	}
	return out
}

// midiBinding is one thing a MIDI control or note does, for midi -json.
type midiBinding struct {
	Kind    string `json:"kind"` // cc or note
	Number  int    `json:"number"`
	Channel int    `json:"channel"` // 0: any
	Does    string `json:"does"`
	From    string `json:"from"`              // set, sound (the set's sound file) or global (MIDI learn)
	Line    int    `json:"line,omitempty"`    // in the set or the sound file
	Tag     string `json:"tag,omitempty"`     // where the control is on its controller
	Hidden  string `json:"hidden,omitempty"`  // why it does nothing here: something else has the control
	Problem string `json:"problem,omitempty"` // what is wrong with the line: check refuses the set for it
	Aimless string `json:"aimless,omitempty"` // what it is aimed at that the set, or its plug-in, does not have: check warns of it
}

type midiKeys struct {
	Chain string `json:"chain"`
	From  string `json:"from"`
	Line  int    `json:"line"`
}

type midiControl struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Number  int    `json:"number"`
	Channel int    `json:"channel"`
}

type midiReport struct {
	Set string `json:"set,omitempty"`
	// Inputs are the controllers heard now, and Outputs the devices notes
	// can be sent to.
	Inputs      []string `json:"inputs"`
	InputsError string   `json:"inputs_error,omitempty"`
	Outputs     []string `json:"outputs"`
	// Device is the built-in MIDI device: what its pads and faders send.
	Device []midiControl `json:"device"`
	// Controllers are those whose controls tags name, and ControllerErrors
	// the files in the library's controllers folder that were not read.
	Controllers      []string      `json:"controllers"`
	ControllerErrors []string      `json:"controller_errors,omitempty"`
	KeysPlay         []midiKeys    `json:"keys_play"`
	Bindings         []midiBinding `json:"bindings"`
}

// midiJSON prints what MIDI does, for a script: the controllers, the
// built-in device's numbers, and (given a set) every binding the song and
// the settings have, with where each is said and which are hidden.
func midiJSON(sets []string) int {
	if len(sets) > 1 {
		fmt.Fprintln(os.Stderr, "susynth-glicol: midi -json takes one set, or none")
		return 2
	}
	rep := midiReport{Inputs: []string{}, Outputs: []string{}, KeysPlay: []midiKeys{}, Bindings: []midiBinding{}}
	if all, err := midi.OpenAll(func(string, midi.Message) {}); err != nil {
		rep.InputsError = err.Error()
	} else {
		rep.Inputs = append(rep.Inputs, all.Ports()...)
		all.Close()
	}
	rep.Outputs = append(rep.Outputs, midi.Devices()...)
	for i := range midi.DevicePads {
		rep.Device = append(rep.Device, midiControl{midi.ControlName(midi.DevicePort, false, midi.DevicePadNote+i, 0), "note", midi.DevicePadNote + i, live.DrumChannel})
	}
	for i := range midi.DeviceFaders {
		rep.Device = append(rep.Device, midiControl{midi.ControlName(midi.DevicePort, true, midi.DeviceFaderCC+i, 0), "cc", midi.DeviceFaderCC + i, midi.DeviceChannel})
	}
	cs, probs := midi.Controllers()
	for _, c := range cs {
		rep.Controllers = append(rep.Controllers, c.Name)
	}
	for _, e := range probs {
		rep.ControllerErrors = append(rep.ControllerErrors, e.Error())
	}
	code := ""
	var sound *soundfile.File
	if len(sets) == 1 {
		var ok bool
		if code, ok = readSet(sets[0]); !ok {
			return 1
		}
		rep.Set = sets[0]
		var err error
		if sound, err = soundfile.For(paths.Expand(sets[0])); err != nil {
			fmt.Fprintln(os.Stderr, "susynth-glicol: the set's sound file was not read:", err)
			return 1
		}
	}
	kindOf := func(cc bool) string {
		if cc {
			return "cc"
		}
		return "note"
	}
	merged := sound.Merge(code, glicol.CommentMark)
	set := glicol.Parse(merged)
	from := func(line int) (string, int) {
		if w := sound.Where(code, glicol.CommentMark, line); w > 0 {
			return "sound", w
		}
		return "set", line
	}
	for _, p := range set.MidiPlays {
		f, line := from(p.Line)
		rep.KeysPlay = append(rep.KeysPlay, midiKeys{p.Chain, f, line})
	}
	// what check says of each line, by the line it is on as Glicol has it
	said := func(ms []glicol.Mistake) map[int]string {
		out := map[int]string{}
		for _, m := range ms {
			if text, is := strings.CutPrefix(m.Text, "midi: "); is && out[m.Line] == "" {
				out[m.Line] = text
			}
		}
		return out
	}
	var controls lfoChecker // asks the plug-ins, when a line names one's control
	defer controls.close()
	wrong := said(glicol.Mistakes(merged))
	aimless := said(append(glicol.MidiAimless(merged), controls.notes(merged)...))
	for _, m := range set.MidiMaps {
		f, line := from(m.Line)
		b := midiBinding{Kind: kindOf(m.CC), Number: m.Number, Channel: m.Channel, Does: m.Text(), From: f, Line: line, Problem: wrong[m.Line], Aimless: aimless[m.Line]}
		if f == "sound" {
			b.Tag = sound.Tag(m.CC, m.Number, m.Channel)
		}
		rep.Bindings = append(rep.Bindings, b)
	}
	if sound != nil {
		for _, h := range sound.Hidden(code, glicol.CommentMark) {
			text, why, _ := strings.Cut(h.Text, " is not used: ")
			b := midiBinding{From: "sound", Line: h.Line, Hidden: why, Does: text}
			if m := glicol.MidiMaps(glicol.CommentMark + " " + text); len(m) == 1 {
				b.Kind, b.Number, b.Channel, b.Does = kindOf(m[0].CC), m[0].Number, m[0].Channel, m[0].Text()
				b.Tag = sound.Tag(m[0].CC, m[0].Number, m[0].Channel)
			}
			rep.Bindings = append(rep.Bindings, b)
		}
	}
	cfg, _ := config.Load()
	for _, l := range cfg.MidiMap {
		b := midiBinding{Kind: "cc", Number: l.Control, Channel: l.Channel, Does: learntName(l.Target), From: "global"}
		for _, m := range set.MidiMaps {
			if m.Bad == "" && m.CC && m.Number == l.Control && (m.Channel == 0 || m.Channel == l.Channel) {
				b.Hidden = "this song has a line for it, and the song wins"
				break
			}
		}
		rep.Bindings = append(rep.Bindings, b)
	}
	out, _ := json.MarshalIndent(rep, "", "  ")
	fmt.Println(string(out))
	return 0
}
