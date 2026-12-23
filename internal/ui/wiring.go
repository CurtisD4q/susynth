package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CurtisD4q/min-base/safefile"
	"github.com/susynth/susynth-glicol/internal/config"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/midi"
	"github.com/susynth/susynth-glicol/internal/songmodel"
	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// The song's wiring to a controller is written to its sound file
// (song.sound), beside its music and not in it: what MIDI learn ties, what
// a pad or fader of the MIDI device does, which chain the keys play, and
// a log of the takes played. Each line says where its control came from
// (# fader 2, MIDI device).
//
// Two things send a line elsewhere. A set that is not saved has no file
// to be beside: the device then writes into the set, and MIDI learn into
// the settings, as both did before. And the set's own // midi line for a
// control wins over the sound file's, so where the set has one, that line
// is the one rewritten.

// takeClock is the time a take is logged at.
var takeClock = time.Now

// wired says the song's wiring changed in its sound file: the set that
// plays is given it again, to be heard on the next bar.
func (a *App) wired(said string) {
	if a.lastRunText != "" && a.playing() {
		a.give(a.lastRunText, 0, false)
		said += " · " + a.heardWhen()
	}
	a.say(said+" · kept in "+filepath.Base(soundfile.Path(a.setFile)), false)
}

// noteSound rewrites the sound file as editSound does, and says nothing
// of a set with no file to be beside: for what is logged in passing.
func (a *App) noteSound(fn func(text string) string) {
	if a.setFile == "" {
		return
	}
	path := soundfile.Path(a.setFile)
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return
	}
	text := fn(string(old))
	if text == string(old) {
		return
	}
	if safefile.WriteString(path, text, 0o644) == nil {
		a.loadSound(true)
	}
}

// logTake logs a take just written into the set, as the one in use.
func (a *App) logTake(chain string, n, notes, bars int) {
	by := a.vd.recBy
	if by == "" {
		by = "MIDI device"
	}
	a.noteSound(func(text string) string {
		return soundfile.PutTake(text, soundfile.Take{Chain: chain, N: n, Notes: notes, Bars: bars, Device: by,
			When: takeClock().Format("2006-01-02 15:04"), InUse: true})
	})
}

// keepTakesLogged takes out of the sound file's log the takes the set, as
// it is saved, does not have (a take taken back with ^Z, or recorded and
// never saved), and marks in use the take each chain plays. The log is
// written as a take is played, before the set is saved; this is where the
// two are made to agree.
func (a *App) keepTakesLogged() {
	if a.sound == nil || len(a.sound.Takes) == 0 {
		return
	}
	set := glicol.Parse(a.ed.Text())
	kept := map[string]map[int]bool{}
	has := func(chain string, n int) bool {
		if kept[chain] == nil {
			kept[chain] = map[int]bool{}
			takes, _ := set.PlayedTakes(chain)
			for _, t := range takes {
				kept[chain][t.N] = true
			}
		}
		return kept[chain][n]
	}
	a.noteSound(func(text string) string {
		out, _ := soundfile.KeepTakes(text, has)
		chains := map[string]bool{}
		for _, t := range a.sound.Takes {
			chains[t.Chain] = true
		}
		for chain := range chains {
			_, now := set.PlayedTakes(chain)
			out = soundfile.UseTake(out, chain, now)
		}
		return out
	})
}

// markTake marks take n of chain as the one in use in the log.
func (a *App) markTake(chain string, n int) {
	a.noteSound(func(text string) string { return soundfile.UseTake(text, chain, n) })
}

// ---- MIDI learn, as lines -----------------------------------------------

// targetLine is what a MIDI learn target is in a midi line: master,
// level CHAIN, or plugin "PLUG-IN" "CONTROL".
func targetLine(target string) string { return config.TargetLine(target) }

// lineTarget is the MIDI learn target a midi line's map moves, "" for one
// that is not something MIDI learn ties.
func lineTarget(m songmodel.MidiMap) string {
	switch {
	case m.Bad != "" || !m.CC:
		return ""
	case m.Do == "master":
		return "master"
	case m.Do == "level":
		return "track:" + m.Part
	case m.Do == "plugin":
		return "plugin:" + m.Plug + "\x1f" + m.Control
	}
	return ""
}

// heardWiring is what heardMaps read, and from what.
type heardWiring struct {
	text   string
	sound  *soundfile.File
	set    *glicol.Set // the set and its sound file's lines, as heard
	maps   []songmodel.MidiMap
	hidden []soundfile.Problem // the sound file's midi lines that do nothing, and why
	first  int                 // the first line of set that is the sound file's (0: none)
}

// heardMaps are the MIDI maps of the song as it is heard: the set's and
// its sound file's. They are read again only when either has changed.
func (a *App) heardMaps() []songmodel.MidiMap { return a.heard().maps }

// heard is the song's wiring as it is heard, read again only when the
// set or its sound file has changed.
func (a *App) heard() *heardWiring {
	text := a.ed.Text()
	if hw := &a.mapsOf; hw.sound != a.sound || hw.text != text || hw.set == nil {
		hw.text, hw.sound = text, a.sound
		hw.set = a.heardSet()
		hw.maps = append([]songmodel.MidiMap{}, hw.set.MidiMaps...)
		hw.hidden = a.sound.Hidden(text, a.language().Describe().CommentMark)
		hw.first = 0
		if a.sound != nil && len(a.sound.Lines) > 0 {
			hw.first = strings.Count(strings.TrimRight(text, "\n"), "\n") + 2
		}
	}
	return &a.mapsOf
}

// songMoves does what the song's lines have a control do while the set is
// not running, for the things MIDI learn ties (the master, a chain's
// fader, a plug-in's control): they are there to move with no music
// playing. It reports whether the song has a line for the control.
func (a *App) songMoves(channel, control, value int) bool {
	had := false
	for _, m := range a.heardMaps() {
		if m.Bad == "" && m.CC && m.Number == control && (m.Channel == 0 || m.Channel == channel) {
			had = true
			if t := lineTarget(m); t != "" {
				a.moveTarget(t, float64(value)/127)
			}
		}
	}
	return had
}

// bindSong ties a control to a target in the song's sound file. It
// reports false when the song cannot have it (no file to be beside), and
// the tie is then kept in the settings, for every song.
func (a *App) bindSong(channel, control int, target string) bool {
	what := targetLine(target)
	if a.setFile == "" || what == "" {
		return false
	}
	for _, m := range glicol.Parse(a.ed.Text()).MidiMaps {
		if m.CC && m.Number == control && (m.Channel == 0 || m.Channel == channel) {
			a.say(fmt.Sprintf("control %d is the set's already (line %d: %s), and the set's line wins: change it there, or learn another knob", control, m.Line, m.Text()), true)
			return true
		}
	}
	tag := a.ccFrom(channel, control)
	// what the control did in this song before: a knob moves one thing, so that goes
	before := ""
	for _, m := range a.heardMaps() {
		if m.Bad == "" && m.CC && m.Number == control && (m.Channel == 0 || m.Channel == channel) && lineTarget(m) != target {
			before = m.Text()
		}
	}
	if !a.editSound(func(text string) (string, error) {
		text = soundfile.DropMidiDoing(text, what)
		return soundfile.PutMidi(text, true, control, channel, what, tag), nil
	}) {
		return true
	}
	from := ""
	if tag != "" {
		from = " (" + tag + ")"
	}
	said := fmt.Sprintf("control %d on channel %d%s now moves %s in this song", control, channel, from, targetName(target))
	if before != "" {
		said += " (in place of " + before + ")"
	}
	a.wired(said)
	return true
}

// forgetSong drops the song's line for a target, and reports whether it
// had one.
func (a *App) forgetSong(target string) bool {
	what := targetLine(target)
	if a.setFile == "" || what == "" || a.sound == nil {
		return false
	}
	had := false
	for _, l := range a.sound.Lines {
		had = had || strings.HasPrefix(l, "midi ") && strings.HasSuffix(l, " "+what)
	}
	if !had || !a.editSound(func(text string) (string, error) { return soundfile.DropMidiDoing(text, what), nil }) {
		return false
	}
	return true
}

// keepLearnt (Keep global, on the MIDI page) copies what this
// song's lines tie to the settings, where it holds for every song that
// has no line of its own for the control.
func (a *App) keepLearnt() {
	n := 0
	for _, m := range a.heardMaps() {
		t := lineTarget(m)
		if t == "" {
			continue
		}
		ch := m.Channel
		if ch == 0 {
			ch = midi.DeviceChannel
		}
		kept := a.cfg.MidiMap[:0:0]
		for _, b := range a.cfg.MidiMap {
			if b.Target != t && !(b.Channel == ch && b.Control == m.Number) {
				kept = append(kept, b)
			}
		}
		a.cfg.MidiMap = append(kept, config.MidiBinding{Channel: ch, Control: m.Number, Target: t})
		n++
	}
	if n == 0 {
		a.say("this song ties no knob to the master, a fader or a plug-in's control: l on the Mixer or a plug-in's controls learns one", false)
		return
	}
	a.saveConfig()
	a.say(countOf(n, "knob")+" of this song kept for every song: a song with its own line for a control still wins", false)
}
