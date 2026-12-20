package ui

import (
	"math"
	"time"

	"github.com/susynth/susynth-glicol/internal/plughost"
)

// What a plug-in's face shows of the sound as it plays: the level going
// into an effect and the level coming out of any plug-in, how far a
// compressor, gate or limiter is turning the sound down, and the keys an
// instrument holds, lit on a keyboard strip. The levels are measured here,
// on the sound itself: a plug-in's own meters cannot be read.

// meterBottom is the level, in dB, at the foot of a meter; meterGR the
// most gain reduction its bar shows.
const (
	meterBottom = -48.0
	meterGR     = 24.0
)

// meterFall is how fast a meter falls back, in dB a second.
const meterFall = 36.0

// liveMeters is a plug-in's meters as last drawn, so they fall back and
// do not flicker.
type liveMeters struct {
	plug        string
	in, out, gr float64 // dB, dB, dB of reduction
	at          time.Time
}

// reduces says whether a kind of plug-in turns the sound down as it
// plays: a gain-reduction bar is drawn for it.
func reduces(kind string) bool {
	switch kind {
	case "dynamics", "gate", "expander", "limiter":
		return true
	}
	return false
}

// peakDB is a peak as decibels, meterBottom at the least.
func peakDB(v float64) float64 {
	if v <= 0 {
		return meterBottom
	}
	return math.Max(meterBottom, 20*math.Log10(v))
}

// metersW is how many cells a plug-in's meters take, their gap included:
// out for an instrument, in and out for an effect, and gr for one that
// turns the sound down.
func metersW(l plughost.Live, kind string) int {
	switch {
	case !l.Effect:
		return 4 // "out "
	case reduces(kind):
		return 10 // "in out gr "
	}
	return 7 // "in out "
}

// meters reads a plug-in's levels and lets them fall back from where
// they were last drawn. makeup is the gain, in dB, the plug-in adds after
// turning the sound down.
func (a *App) meters(name string, l plughost.Live, makeup float64, now time.Time) liveMeters {
	in, out := peakDB(l.In), peakDB(l.Out)
	if l.Age > 300*time.Millisecond { // no sound has been through it lately
		in, out = meterBottom, meterBottom
	}
	gr := 0.0
	if in > meterBottom+6 { // quieter out than in, the makeup taken off
		gr = math.Max(0, math.Min(meterGR, in-(out-makeup)))
	}
	m := liveMeters{plug: name, in: in, out: out, gr: gr, at: now}
	if was := a.ps.meters; was.plug == name && !was.at.IsZero() {
		fall := meterFall * now.Sub(was.at).Seconds()
		if fall >= 0 {
			m.in = math.Max(m.in, was.in-fall)
			m.out = math.Max(m.out, was.out-fall)
			m.gr = math.Max(m.gr, was.gr-fall)
		}
	}
	a.ps.meters = m
	return m
}

var blockUp = []rune(" ▁▂▃▄▅▆▇█")

// meterBar draws a bar two cells wide and four tall at (x, y), frac of
// the way up from its foot; hanging, it comes down from its top instead,
// in half cells.
func meterBar(f *frame, x, y int, frac float64, hanging bool, on, off style) {
	frac = math.Max(0, math.Min(1, frac))
	for r := 0; r < 4; r++ { // r from where the bar starts: its foot, or its top
		fill := math.Max(0, math.Min(1, frac*4-float64(r)))
		row, ch, s := y+3-r, blockUp[int(math.Round(fill*8))], on
		if hanging {
			row, ch = y+r, ' '
			switch {
			case fill >= 0.75:
				ch = '█'
			case fill >= 0.25:
				ch = '▀'
			}
		}
		if ch == ' ' && r == 0 { // an empty bar still shows where it is
			ch, s = '·', off
		}
		f.put(x, row, ch, s)
		f.put(x+1, row, ch, s)
	}
}

// drawMeters draws a plug-in's meters at (x, y), four rows and their
// names under them, and reports how many cells they took.
func (a *App) drawMeters(f *frame, x, y int, name string, c faceCtx, l plughost.Live) int {
	th := a.th
	bg := th.Base.bg
	on := style{fg: th.Pane.fg, bg: bg}
	off := style{fg: th.Muted.fg, bg: bg}
	makeup := 0.0
	if i := c.role(nil, "makeup", "make-up", "make up"); i >= 0 && reduces(c.m.kind) {
		makeup = c.db(i, 0, 24)
	}
	m := a.meters(name, l, makeup, time.Now())
	level := func(x int, db float64, label string) {
		s := on
		if db >= 0 { // full scale: it clips
			s = style{fg: th.MuteTag.fg, bg: bg, bold: true}
		}
		meterBar(f, x, y, (db-meterBottom)/-meterBottom, false, s, off)
		f.text(x, y+4, label, off, 3)
	}
	if !l.Effect {
		level(x, m.out, "out")
		return metersW(l, c.m.kind)
	}
	level(x, m.in, "in")
	level(x+3, m.out, "out")
	if reduces(c.m.kind) {
		meterBar(f, x+7, y, m.gr/meterGR, true, style{fg: th.Toast.fg, bg: bg}, off)
		f.text(x+7, y+4, "gr", off, 2)
	}
	return metersW(l, c.m.kind)
}

// drawKeys draws a keyboard strip w cells wide at (x, y), a cell a key,
// with the keys held lit. It shows the octaves around middle C that fit,
// and a held key off either end lights the end.
func (a *App) drawKeys(f *frame, x, y, w int, held []int) {
	th := a.th
	bg := th.Base.bg
	n := min(w, 88)
	if n < 12 {
		return
	}
	lo := 21 // a piano's lowest key
	if n < 88 {
		lo = max(0, (60-n/2)/12*12)
	}
	down := map[int]bool{}
	for _, k := range held {
		down[max(lo, min(lo+n-1, k))] = true
	}
	for i := 0; i < n; i++ {
		k := lo + i
		black := false
		switch k % 12 {
		case 1, 3, 6, 8, 10:
			black = true
		}
		ch, s := '▇', style{fg: th.Text.fg, bg: bg}
		if black {
			ch, s = '▃', style{fg: th.Muted.fg, bg: bg}
		}
		if down[k] {
			ch, s = '█', style{fg: th.Toast.fg, bg: bg, bold: true}
		}
		f.put(x+i, y, ch, s)
	}
}
