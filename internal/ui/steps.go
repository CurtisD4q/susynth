package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// Tracks is where a chain's notes are edited: Enter (or Tab) on a track
// goes into its steps, a cell for each word of its seq, shown at the foot
// of Tracks with the step that is playing lit. Space puts a note on a step
// or takes it off, ↑↓ move it by a semitone, and its level, length and
// slide are a key each. Every change rewrites the chain's seq, or its vel,
// len or slide line, as one edit that ^Z takes back; typing the notes does
// the same, and the steps show it. What a step cannot say (a word of
// several notes, a pattern's or a drummer's notes) is shown, locked.

// stepRows is the room the steps take at the foot of Tracks.
const stepRows = 5

const stepHints = "←→ step  ␣ on/off  ↑↓ note  + - level  , . length  g slide  c v copy  Esc"

// stepW is a step's width: a note's name and a mark.
const stepW = 4

func chainOf(t engine.TrackView) string { return strings.TrimPrefix(t.Name, engine.OldPrefix) }

// paintSteps draws the chosen track's steps on rows y to y+stepRows-1.
func (a *App) paintSteps(p *mint.Paint, y, w int, v engine.View, t engine.TrackView, page bool) {
	th := a.th
	name := chainOf(t)
	g := a.grid(a.song(), name)
	col := style{fg: th.loopColour(t.ID), bg: -1, bold: true}
	p.TextInk(0, y, w, strings.Repeat("─", w), inkOf(th.Muted))
	n := len(g.Cells)
	a.tp.step = max(0, min(a.tp.step, n-1))
	head := fmt.Sprintf(" STEPS  %s ", name)
	x := p.TextInk(0, y, w, head, inkOf(col))
	if n > 0 {
		bars := "1 bar"
		if g.Speed > 0 && g.Speed != 1 {
			bars = strconv.FormatFloat(1/g.Speed, 'g', 3, 64) + " bars"
		}
		p.TextInk(x, y, w-x, fmt.Sprintf(" step %d of %d · %s ", a.tp.step+1, n, bars), inkOf(th.Muted))
	}
	if n == 0 {
		p.TextInk(1, y+1, w-1, "no steps to change here: "+g.Why, inkOf(th.Muted))
		p.TextInk(1, y+3, w-1, a.w("e: its {part} in the code · Esc: the tracks"), inkOf(th.Muted))
		return
	}
	// the step that is playing, as the seq goes round
	playing := -1
	if v.Playing && g.Speed > 0 {
		_, frac := math.Modf((float64(v.Cycle) + v.Phase) * g.Speed)
		playing = int(frac * float64(n))
	}
	quiet := t.Mute
	fit := max(1, (w-1)/stepW)
	first := a.tp.step / fit * fit
	for i := first; i < n && i < first+fit; i++ {
		c := g.Cells[i]
		cx := 1 + (i-first)*stepW
		text, st := "·", th.StepOff
		switch {
		case c.Locked:
			text, st = "≡", th.Muted
		case c.Note > 0 && g.Drum:
			text, st = "●", col
		case c.Note > 0:
			text, st = noteName(c.Note), col
		}
		if c.Slides && c.Note > 0 {
			text += "~"
		}
		if quiet && c.Note > 0 {
			st = th.Muted
		}
		if i == playing {
			if c.Note > 0 || c.Locked {
				st = style{fg: th.Text.fg, bg: -1, bold: true}
			} else {
				text, st = "◆", th.Title
			}
		}
		if i == a.tp.step {
			st = style{fg: st.fg, bg: -1, bold: true, rev: true}
			text = fmt.Sprintf("%-*s", stepW-1, text)
		}
		p.TextInk(cx, y+1, stepW, text, inkOf(st))
		if i%4 == 0 { // a tick under each fourth step
			p.TextInk(cx, y+2, stepW, strconv.Itoa(i+1), inkOf(th.Muted))
		}
		a.stepHit(cx, y+1, i, page)
	}
	if first+fit < n {
		p.TextInk(w-1, y+1, 1, "›", inkOf(th.Muted))
	}
	// the step under the cursor, in words
	c := g.Cells[a.tp.step]
	var said string
	switch {
	case g.Why != "":
		said = "locked: " + g.Why
	case c.Locked:
		said = c.Text + " is several notes in one step: change it in the code (e)"
	case c.Note == 0:
		said = "a rest · Space puts a note here"
	default:
		said = noteName(c.Note) + " (" + strconv.Itoa(c.Note) + ")"
		if g.Drum {
			said = "a hit"
		}
		if c.Level > 0 {
			said += fmt.Sprintf(" · level %d", int(math.Round(c.Level*songmodel.MaxVel)))
		}
		if c.Beats > 0 {
			said += " · length " + num(c.Beats)
		}
		if c.Slides {
			said += " · slides"
		}
	}
	p.TextInk(1, y+3, w-1, said, inkOf(th.Text))
	p.TextInk(1, y+4, w-1, "␣ on/off · ↑↓ note · + - level · , . length · g slide · c v copy paste · { } steps", inkOf(th.Muted))
}

// stepHit makes a step clickable: a click goes to it, a click on the one
// the cursor is on puts its note on or off, and the wheel moves its note.
func (a *App) stepHit(x, y, i int, page bool) {
	a.onHit(x, y, stepW, 1, func(e mouseEv) bool {
		d := e.wheel()
		if d == 0 && e.btn != mLeft && e.btn != mRight {
			return false
		}
		was := a.tp.step
		a.tp.step = i
		switch {
		case d != 0:
			a.tracksKeyOn(kk(upDown(d, kUp, kDown)), page)
		case e.btn == mLeft && (was == i || e.clicks == 2):
			a.tracksKeyOn(runeKey(' '), page)
		}
		return true
	})
}

// putStep writes text on step i (from 0) of a chain: a note, or _ for a
// rest. When a note is put in or taken out, the levels, lengths and slides
// of the others stay with their notes. false: the step is not one to change.
func (a *App) putStep(g songmodel.Grid, i int, text, said string) bool {
	r := a.rewriting()
	if !r.SetCell(g, i, text) {
		return false
	}
	if was := g.Cells[i].Note == 0; (text == "_") != was {
		if s, ok := a.stepper(); ok {
			before, count := s.GridNotesBefore(g, i)
			r.NoteMoved(g.Part, before, count, was)
		}
	}
	a.arranged(r, nil, fmt.Sprintf("%s step %d: %s", g.Part, i+1, said))
	return true
}

// stepKey is a key while a track's steps have the keys.
func (a *App) stepKey(k key, t engine.TrackView, page bool) {
	name := chainOf(t)
	isRune := func(rs string) bool { return k.kind == kRune && !k.alt && strings.ContainsRune(rs, k.r) }
	if k.kind == kEsc || k.kind == kTab {
		a.tp.steps = false
		a.say("tracks: ↑↓ choose · Enter its steps · Esc back to the editor", false)
		return
	}
	if isRune("e") {
		a.tp.steps = false
		a.tracksCode(t, page)
		return
	}
	set := a.song()
	g := a.grid(set, name)
	n := len(g.Cells)
	if n == 0 {
		a.say(name+": "+g.Why, false)
		return
	}
	a.tp.step = max(0, min(a.tp.step, n-1))
	i := a.tp.step
	c := g.Cells[i]
	switch { // moving about needs nothing of the step
	case k.kind == kLeft:
		a.tp.step = max(0, i-1)
		return
	case k.kind == kRight:
		a.tp.step = min(n-1, i+1)
		return
	case k.kind == kHome:
		a.tp.step = 0
		return
	case k.kind == kEnd:
		a.tp.step = n - 1
		return
	case isRune("c"):
		a.tp.clip = g.Words()
		a.say(fmt.Sprintf("%s: its %d steps are copied · v on another track pastes them", name, n), false)
		return
	}
	if g.Why != "" {
		a.say(name+" is locked: "+g.Why, true)
		return
	}
	write := func(text, said string) { a.putStep(g, i, text, said) }
	whole := func(words []string, said string) {
		r := a.rewriting()
		if r.SetCells(g, words) {
			a.arranged(r, nil, name+": "+said)
		}
	}
	// its level and length are by which of the chain's notes it is
	about := func(typed, said string) {
		if c.Note == 0 {
			a.say("a rest has no "+said+": Space puts a note here", false)
			return
		}
		a.noteChain, a.noteIndex = name, c.Index
		a.writeNote(typed)
	}
	velWord := "-"
	if c.Level > 0 {
		velWord = strconv.Itoa(int(math.Round(c.Level * songmodel.MaxVel)))
	}
	switch {
	case c.Locked && (isRune(" x+-=_,.g") || k.kind == kUp || k.kind == kDown):
		a.say(c.Text+" is several notes in one step: change it in the code (e)", true)
	case isRune(" "):
		if c.Note > 0 {
			write("_", "a rest")
			return
		}
		note := 60
		for j := i - 1; j >= 0 && !g.Drum; j-- { // the note before it, to start from
			if g.Cells[j].Note > 0 {
				note = g.Cells[j].Note
				break
			}
		}
		write(strconv.Itoa(note), noteName(note))
	case isRune("x"):
		write("_", "a rest")
	case k.kind == kUp || k.kind == kDown:
		if c.Note == 0 {
			a.say("a rest: Space puts a note here", false)
			return
		}
		d := 1
		if k.kind == kDown {
			d = -1
		}
		if k.shift {
			d *= 12
		}
		note := max(1, min(127, c.Note+d))
		write(strconv.Itoa(note), noteName(note))
	case isRune("+=") || isRune("-_"):
		vel := 100.0
		if c.Level > 0 {
			vel = math.Round(c.Level * songmodel.MaxVel)
		}
		vel = math.Max(1, math.Min(songmodel.MaxVel, vel+map[bool]float64{true: 8, false: -8}[isRune("+=")]))
		about(strconv.Itoa(int(vel)), "level")
	case isRune(",."):
		beats := c.Beats
		if beats == 0 {
			beats = 0.25
		}
		beats = math.Max(songmodel.MinLen, math.Min(8, beats*map[bool]float64{true: 2, false: 0.5}[k.r == '.']))
		about(velWord+" "+num(beats), "length")
	case isRune("g"):
		if c.Note == 0 {
			a.say("a rest does not slide: Space puts a note here", false)
			return
		}
		writer, has := a.noteWriter()
		if !has {
			a.cannot("slide a note")
			return
		}
		r := a.rewriting()
		line, col := g.CellAt(i)
		edits, said, ok := writer.SlideNotes(r.Before().Text(), line, col, col)
		if ok && r.Edit(edits) != nil {
			said, ok = a.language().Describe().Name+" gave a change that does not fit the set", false
		}
		if !ok {
			a.say(said, true)
			return
		}
		a.arranged(r, nil, said)
	case isRune("v"):
		if len(a.tp.clip) == 0 {
			a.say("nothing is copied: c on a track's steps copies them", false)
			return
		}
		whole(a.tp.clip, fmt.Sprintf("%d steps pasted", len(a.tp.clip)))
	case isRune("}"):
		if n*2 > 128 {
			a.say("128 steps at most", true)
			return
		}
		whole(a.gridDoubled(g), fmt.Sprintf("%d steps, each note where it was", n*2))
		a.tp.step = i * 2
	case isRune("{"):
		words, ok := a.gridHalved(g)
		if !ok {
			a.say("to halve the steps every second one must be a rest", true)
			return
		}
		whole(words, fmt.Sprintf("%d steps", n/2))
		a.tp.step = i / 2
	case k.kind == kEnter:
		a.say(stepHints, false)
	}
}

// tracksCode puts the editor's cursor on a track's chain.
func (a *App) tracksCode(t engine.TrackView, page bool) {
	name := chainOf(t)
	if a.gotoLoop(t.Name) {
		a.tp.focus = false
		if page {
			a.gotoPage(pagePlay)
		}
		a.say(":"+name+" in the code", false)
	} else {
		a.say(":"+name+" is not in the code", true)
	}
}
