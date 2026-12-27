package ui

import (
	"fmt"
	"math"
	"strings"

	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Tracks: the loops that are playing, each with its level and its steps.
//
// It is drawn straight onto Mint's canvas, in the layout the room calls
// for (mint.SizeOf):
//
//	full    two rows a loop: its number and name, a meter, its level,
//	        M S and what plays it; then its sixteen steps
//	narrow  the same two rows with less on the first: the name, a meter
//	        of three and M S; the steps a cell each
//	short   a row a loop, its steps on the same row where there is room
//	tiny    a row a loop: the name, a meter of three, M S
//
// Nothing is shaded: the chosen loop has ▸ before it, the loop the
// editor's cursor is in a dim one, and the step being played is bright
// (or ◆ where it is silent).

// meterLevels are where a meter turns amber and red: -12 dB and -3 dB.
var meterLevels = mint.Levels{Warn: dbFrac(-12), Bad: dbFrac(-3)}

// dbFrac is where db sits on the meters' scale, 0 (silence) to 1 (+4 dB).
func dbFrac(db float64) float64 {
	return math.Max(0, math.Min(1, (db-mixBottomDB)/(mixTopDB-mixBottomDB)))
}

// meterFrac is how far along its meter a level reaches.
func meterFrac(m engine.Meter) float64 {
	db := engine.DB(m.Peak, -99)
	if db <= mixBottomDB {
		return 0
	}
	return dbFrac(db)
}

func (a *App) paintTracks(p *mint.Paint, v engine.View, pl *place) {
	th := a.th
	w, h := p.Size()
	if len(v.Tracks) == 0 {
		lines := []string{"nothing playing", a.w("write a {part} and press ^E")}
		if line := a.example(lang.ExamplePart, ""); line != "" {
			lines = append([]string{"nothing playing", a.w("write a {part}, such as")}, partWords(line, max(1, w-1))...)
			lines = append(lines, "and press ^E")
		}
		if a.notPlayed != nil {
			lines = append(lines[:1], partWords(a.notPlayed.Error(), max(1, w-1))...)
		} else if a.seq != nil && a.seq.Waiting() {
			lines = []string{"nothing playing", a.seq.Status(), a.w("your code runs when {Lang} is ready")}
		}
		row := 1
		if h < len(lines)+1 {
			row = 0
		}
		for i, l := range lines {
			p.Text(min(1, max(0, w-len([]rune(l)))), row+i, l, mint.RoleMuted) // clear of the line, as the rows are
		}
		return
	}
	names := map[string]bool{}
	if a.ed != nil {
		for _, n := range a.lastRead().HeardParts() {
			names[n] = true
		}
		for _, b := range a.lastRead().Buses {
			names[b.Name] = true // a bus is in the code too
		}
	}
	stepsOn := pl.keys && a.tp.steps && h >= stepRows+2 && w >= 24
	if stepsOn {
		h -= stepRows // the chosen track's steps, at the foot
	}
	size := p.Fit(tracksNarrowW, tracksShortH)
	slim := size.Narrow()
	two := !size.Short() // the steps have a row of their own
	anySolo := false
	for _, t := range v.Tracks {
		anySolo = anySolo || t.Solo
	}
	block := 1
	if two {
		block = 2
	}
	maxT := max(1, h/block)
	if !two && len(v.Tracks) > maxT && maxT > 1 {
		maxT-- // the last row says how many more there are
		p.Text(1, h-1, fmt.Sprintf("+%d more", len(v.Tracks)-maxT), mint.RoleMuted)
	}
	// a step is as wide as the room allows, up to two cells (the theme's
	// width when that is more), and a page or a window spreads them
	cw, most := 1, max(2, th.CellW)
	if pl.spread {
		most = 6
	}
	for two && !slim && cw < most && 16*(cw+1)+4 <= w {
		cw++
	}
	gaps := 16*cw+4 <= w // a space after each beat, where there is room
	playCell := -1
	if v.Playing {
		playCell = int(v.Phase * engine.StepCells)
	}
	sel := -1
	if pl.keys {
		sel = a.chosen(v)
	}
	onCursor := a.heardAtCursor(a.lastRead)
	pl.top = trackWindow(pl.top, sel, len(v.Tracks), maxT)
	for i, t := range v.Tracks {
		row := i - pl.top
		if row < 0 {
			continue
		}
		if row >= maxT {
			break
		}
		y := row * block
		a.trackHit(i, t.ID, y, w, block, pl == &a.tp.page)
		quiet := t.Mute || (anySolo && !t.Solo)
		col := style{fg: a.th.loopColour(t.ID), bg: -1, bold: true} // the loop's colour, as on the piano roll
		if quiet {
			col = th.Muted
		}
		switch {
		case i == sel:
			p.SetInk(0, y, '▸', inkOf(th.Title))
		case t.Name == onCursor:
			p.SetInk(0, y, '▸', inkOf(th.Muted))
		}
		nameW := 9
		if slim { // the mark, the name, a meter of three and M S
			nameW = max(3, min(9, w-9))
		}
		name := []rune(fmt.Sprintf("%d %s", t.ID, strings.TrimPrefix(t.Name, engine.OldPrefix)))
		if len(name) > nameW {
			name = name[:nameW]
		}
		p.TextInk(1, y, nameW, string(name), inkOf(col))
		x := 2 + nameW
		mw := 6
		if slim || (!two && w < 60) {
			mw = 3
		}
		p.Meter(x, y, mw, meterFrac(t.Meter), meterLevels)
		x += mw + 1
		if !slim && (two || w >= 60) {
			p.TextInk(x, y, 4, fmt.Sprintf("%3d%%", int(t.Level*100+0.5)), inkOf(th.Text))
			x += 5
		}
		if x+2 <= w {
			ms, ss := th.StepOff, th.StepOff
			if t.Mute {
				ms = th.MuteTag
			}
			if t.Solo {
				ss = th.SoloTag
			}
			p.SetInk(x, y, 'M', inkOf(ms))
			p.SetInk(x+1, y, 'S', inkOf(ss))
			x += 3
		}
		steps := func(x, y int) int {
			for c := 0; c < engine.StepCells; c++ {
				s, ch := th.StepOff, '·'
				if t.Steps[c].On {
					s, ch = style{fg: col.fg, bg: -1, bold: true}, rune(t.Steps[c].Label)
					if ch <= ' ' {
						ch = '•' // a sound with no letter of its own
					}
				}
				if c == playCell { // the sound now is the brightest thing on the row
					if t.Steps[c].On && !quiet {
						s = style{fg: th.Text.fg, bg: -1, bold: true}
					} else if !t.Steps[c].On {
						s, ch = th.Title, '◆'
					}
				}
				p.SetInk(x, y, ch, inkOf(s))
				x += cw
				if c%4 == 3 && gaps {
					x++
				}
			}
			return x
		}
		if !two && !slim && w >= 46 {
			// short: the steps on the loop's own row, between two lines
			p.Set(x-1, y, '│', mint.RoleMuted)
			x = steps(x, y)
			p.Set(x, y, '│', mint.RoleMuted)
			x++
		}
		// what is worth saying about the loop, then what plays it: whole
		// or not at all where every column counts, cut at the edge elsewhere
		tag := func(s string, st style) {
			n := len([]rune(s))
			if x >= w || (slim && x+n > w) {
				return
			}
			p.TextInk(x, y, w-x, s, inkOf(st))
			x += n + 1
		}
		switch {
		case t.Old && t.Fade < 0.999:
			tag(fmt.Sprintf("old set %d%%", int(t.Fade*100+0.5)), th.Pending)
		case t.Old:
			tag("old set", th.Pending)
		case t.Loop && !names[t.Name]:
			tag("not in code", th.Pending)
		}
		if t.LPF > 0 {
			tag("lp "+hzLabel(t.LPF), th.SoloTag)
		}
		if !slim {
			if t.Plugin != "" {
				tag(a.sourceTag(t)) // a plug-in plays this loop: its name, and how it is
			} else if src := soundName(t.Src); src != "" {
				tag(src, th.Muted)
			}
		}
		if two {
			steps(1, y+1)
		}
	}
	if stepsOn && sel >= 0 {
		a.paintSteps(p, h, w, v, v.Tracks[sel], pl == &a.tp.page)
	}
}

// drawTracks is Tracks in a frame, for the places that still take one (a
// window's cells).
func (a *App) drawTracks(f *frame, x, y, w, h int, v engine.View, pl *place) {
	p := mint.NewPaint(w, h)
	a.shifted(x, y+1, func() { a.paintTracks(p, v, pl) })
	a.copyPaint(f, p, x, y+1)
}
