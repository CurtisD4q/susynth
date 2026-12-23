package ui

import (
	"fmt"
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/plugin"
	"github.com/susynth/susynth-glicol/internal/songmodel"
	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// On a plug-in's controls: b bypasses an effect (its through line gains
// off, in the set or the sound file, whichever has the line), a flips
// between two versions of its controls to hear which is better, and a
// control the code moves later shows by how much and when.

// ---- bypass -------------------------------------------------------------

// throughOff is a through line with off put on its end, or taken away.
func throughOff(line string, off bool) string {
	line = strings.TrimRight(line, " \t")
	if f := strings.Fields(line); len(f) > 0 && f[len(f)-1] == "off" {
		line = strings.TrimRight(strings.TrimSuffix(line, "off"), " \t")
	}
	if off {
		line += " off"
	}
	return line
}

// bypassed says whether effect plug is on a through line, and whether
// every such line has it off: in the code as Glicol is given it.
func (a *App) bypassed(plug string) (found, off bool) {
	off = true
	for _, u := range a.merged().plugs {
		if u.Effect && !u.Builtin && strings.EqualFold(u.Name, plug) {
			found = true
			off = off && u.Off
		}
	}
	return found, found && off
}

// toggleBypass turns effect plug off where it is on, or on again.
func (a *App) toggleBypass(plug string) {
	found, off := a.bypassed(plug)
	if !found {
		a.say(plug+" is on no through line: b bypasses an effect a chain goes through", false)
		return
	}
	want := !off
	is := func(line string) bool {
		us := glicol.Plugs(glicol.CommentMark + " " + line)
		return len(us) > 0 && us[0].Effect && strings.EqualFold(us[0].Name, plug)
	}
	inSet := false
	r := a.rewriting()
	for _, u := range glicol.Plugs(a.ed.Text()) {
		if u.Effect && !u.Builtin && strings.EqualFold(u.Name, plug) {
			r.SetLine(u.Line, throughOff(a.ed.Line(u.Line-1), want))
			inSet = true
		}
	}
	if inSet {
		a.rewrite("", r)
	} else if !a.editSound(func(text string) (string, error) { // its line is the sound file's
		lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
		for i, l := range lines {
			if is(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), glicol.CommentMark))) {
				lines[i] = throughOff(l, want)
			}
		}
		return strings.Join(lines, "\n") + "\n", nil
	}) {
		return
	}
	if a.playing() {
		a.give(a.ed.Text(), 0, false)
	}
	where := "the set"
	if !inSet {
		where = "the sound file"
	}
	if want {
		a.say(plug+" is bypassed: its through line in "+where+" says off · b brings it back", false)
	} else {
		a.say(plug+" is back on", false)
	}
}

// ---- A/B ----------------------------------------------------------------

// abState is a plug-in's other version: its controls' values by name,
// while the one heard is in the plug-in.
type abState struct {
	other map[string]float64
	onB   bool
}

// flipAB swaps plug's controls for its other version. The first flip
// keeps the controls as they are as A and starts B the same, to shape.
func (a *App) flipAB(plug string, m *plugModel) {
	if a.plugs.Status(plug) != plugin.Ready {
		a.say(plug+" is not ready yet", false)
		return
	}
	now := map[string]float64{}
	for _, p := range m.params {
		now[p.Name] = a.controlValue(plug, p)
	}
	if a.ab == nil {
		a.ab = map[string]*abState{}
	}
	st := a.ab[strings.ToLower(plug)]
	if st == nil {
		a.ab[strings.ToLower(plug)] = &abState{other: now, onB: true}
		a.say(plug+": this is A, kept · you are on B, the same until you shape it · a flips between them", false)
		return
	}
	changed := 0
	for _, p := range m.params {
		v, ok := st.other[p.Name]
		if !ok || v == now[p.Name] {
			continue
		}
		changed++
		a.setPlug(plug, p.Name, v)
		if a.unkept == nil { // heard, so it is a turn to keep like any other
			a.unkept = map[string]float64{}
		}
		a.unkept[unkeptKey(plug, p.Name)] = v
	}
	st.other, st.onB = now, !st.onB
	a.plugTouched, a.dirty = true, true
	differ := countOf(changed, "control") + " differ"
	if changed == 1 {
		differ = "1 control differs"
	}
	a.say(fmt.Sprintf("%s: now on %s (%s) · a flips back", plug, abName(st.onB), differ), false)
}

func abName(onB bool) string {
	if onB {
		return "B"
	}
	return "A"
}

// ---- moves in shorthand -------------------------------------------------

// moveMark is what the code does to plug's control later, in a few
// characters: its next change from where it is now and the beat, and how
// many more there are: "+0.3@16 +2". "" when the code moves it nowhere.
func (a *App) moveMark(plug string, c plugin.Param, now float64) string {
	moves := a.merged().moves
	var first *songmodel.Move
	n := 0
	for i, mv := range moves {
		if mv.Kind == "set" && strings.EqualFold(mv.Name, plug) && strings.EqualFold(mv.Control, c.Name) {
			if first == nil || mv.Beat < first.Beat {
				first = &moves[i]
			}
			n++
		}
	}
	if first == nil {
		return ""
	}
	out := fmt.Sprintf("%+.2g@%s", first.Value-now, num(first.Beat))
	if n > 1 {
		out += fmt.Sprintf(" +%d", n-1)
	}
	return out
}

// movesCache is the moves and plug-in lines of the code as Glicol is
// given it (the sound file's lines with it), read again only when the
// code or the sound file changes.
type movesCache struct {
	text  string
	sound *soundfile.File
	moves []songmodel.Move
	plugs []songmodel.PlugUse
	lfos  []songmodel.LFO
}

func (a *App) merged() *movesCache {
	text := a.ed.Text()
	if a.moves == nil || a.moves.text != text || a.moves.sound != a.sound {
		set := glicol.Parse(a.withSound(text))
		a.moves = &movesCache{text: text, sound: a.sound, moves: set.Moves, plugs: set.Plugs, lfos: set.LFOs}
	}
	return a.moves
}
