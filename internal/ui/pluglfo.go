package ui

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/plugin"
	"github.com/susynth/susynth-glicol/internal/songmodel"
	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// A control can be made to move by itself from where it is shown: o on a
// control gives it an lfo line (// lfo "Plug" "Control" sine 4 beats depth
// 0.2), o again goes through the shapes and then takes the line away, ,
// and . halve and double its cycle, and < and > change how far it swings.
// The line is written where the control's sound is kept: in the set when
// the set has the line already, else in the sound file, and in the set
// when it has no file to have a sound file beside.

// lfoOf is the lfo line on plug's control, and whether the set itself has
// it (else the sound file does).
func (a *App) lfoOf(plug, control string) (l songmodel.LFO, inSet, ok bool) {
	same := func(x songmodel.LFO) bool {
		return strings.EqualFold(x.Plug, plug) && strings.EqualFold(x.Control, control)
	}
	for _, x := range glicol.LFOs(a.ed.Text()) {
		if same(x) {
			return x, true, true
		}
	}
	for _, x := range a.merged().lfos {
		if same(x) {
			return x, false, true
		}
	}
	return l, false, false
}

// lfoMark is a control's lfo in a few characters: "~sine 4b 0.2".
func (a *App) lfoMark(plug, control string) string {
	for _, x := range a.merged().lfos {
		if strings.EqualFold(x.Plug, plug) && strings.EqualFold(x.Control, control) {
			return fmt.Sprintf("~%s %sb %s", x.Shape, num(x.Beats), num(x.Depth))
		}
	}
	return ""
}

// lfoKey is o , . < or > on plug's control c: what is the key for.
func (a *App) lfoKey(plug string, c plugin.Param, r rune) {
	l, inSet, had := a.lfoOf(plug, c.Name)
	remove := false
	switch {
	case !had && r != 'o':
		a.say(c.Name+" does not move by itself yet: o gives it an lfo", false)
		return
	case !had:
		l = songmodel.LFO{Plug: plug, Control: c.Name, Shape: songmodel.LFOShapes[0], Beats: 4, Depth: 0.2}
		inSet = a.setFile == "" // no file: no sound file to write beside it
	case r == 'o':
		i := slices.Index(songmodel.LFOShapes, l.Shape) + 1
		if remove = i >= len(songmodel.LFOShapes); !remove {
			l.Shape = songmodel.LFOShapes[i]
		}
	case r == ',':
		l.Beats = math.Max(0.25, l.Beats/2)
	case r == '.':
		l.Beats = math.Min(256, l.Beats*2)
	case r == '<':
		l.Depth = math.Max(0.05, math.Round((l.Depth-0.05)*100)/100)
	case r == '>':
		l.Depth = math.Min(1, math.Round((l.Depth+0.05)*100)/100)
	}
	line := glicol.LFOLine(l)
	switch {
	case inSet && had:
		rw := a.rewriting()
		if remove {
			rw.Delete(l.Line)
		} else {
			rw.SetLine(l.Line, line)
		}
		a.rewrite("pluglfo", rw)
	case inSet:
		rw := a.rewriting()
		rw.Append(false, line)
		a.rewrite("", rw)
	default:
		bare := ""
		if !remove {
			bare = strings.TrimSpace(strings.TrimPrefix(line, glicol.CommentMark))
		}
		if !a.editSound(func(text string) (string, error) { return soundfile.PutLFO(text, plug, c.Name, bare), nil }) {
			return
		}
	}
	a.moves = nil // read the lines again
	if a.playing() {
		a.give(a.ed.Text(), 0, false)
	}
	where := "the sound file"
	if inSet {
		where = "the set"
	}
	if remove {
		a.say(fmt.Sprintf("%s: %s no longer moves by itself (its lfo line is gone from %s)", plug, c.Name, where), false)
		return
	}
	a.say(fmt.Sprintf("%s: %s moves by itself: %s, a cycle every %s beats, over %s of its range · in %s · o shape, , . cycle, < > depth",
		plug, c.Name, l.Shape, num(l.Beats), num(l.Depth), where), false)
}
