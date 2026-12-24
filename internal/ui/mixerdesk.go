package ui

import (
	"fmt"
	"math"
	"strings"

	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/susynth/internal/engine"
)

// The desk: the Mixer with its faders upright.
//
//	    1 drums ▸2 keys  3 pad          │ MASTER  │ Volume        100%
//	     · ··     · ··     · ··         │  · ··   │ Drive          50%
//	  0  ● ██     ● ··     · ··         │  ● ██   │ …
//	-12  ┃ ██     ┃ ██     ● ··         │  ┃ ██   │
//	off  ┃ ██     ┃ ██     ┃ ██         │  ┃ ██   │
//	    0.0      0.0      -3.7          │ 0.0 dB  │
//	    m s      m s      m s lp        │ lim -2.0│
//
// A strip is its name in its loop's colour, a fader and a meter (Mint's
// FaderUp and MeterUp), its level in decibels, and m s, in capitals and
// colour when on. The strip the keys are on has ▸ before its name and
// its fader in the accent colour: nothing is shaded. On the full desk
// (100 columns and 17 rows) a strip also says what plays it and through
// what, over its fader, and its filter under it. The master follows a
// line, and its controls a second line: beside the desk when there is
// room for every strip too, and otherwise while they have the keys (Tab).
// What the desk has no room to say of the chosen strip is on its band.
func (a *App) paintDesk(p *mint.Paint, lay mixLay, v engine.View) {
	th := a.th
	w, h := p.Size()
	n := len(v.Tracks)
	full := !lay.slim
	scaleW, masterW := lay.scaleW, lay.masterW
	top, under := 1, 2 // rows over the faders (the names) and under them
	if full {
		top, under = 3, 3
	}
	rows := h - top - under
	if rows < 2 {
		return
	}
	text := func(x, y, width int, s string, st style) { p.TextInk(x, y, width, s, inkOf(st)) }
	fader := func(level float64) float64 {
		if level <= 0.0005 {
			return 0
		}
		return 1 - dbRow(levelDB(level), rows)/float64(rows-1)
	}
	rule := func(x int) {
		for y := 0; y < h; y++ {
			p.SetInk(x, y, '│', inkOf(th.Rule))
		}
	}
	// the master's controls are beside the desk when every strip fits too,
	// and otherwise only while they have the keys
	panelW := lay.panelW
	if panelW > 0 && !a.ps.master && w-scaleW-masterW-panelW < max(1, n)*lay.stripW {
		panelW = 0
	}
	// the decibel scale
	for _, db := range []float64{0, -6, -12, -24, -36} {
		y := top + int(math.Round(dbRow(db, rows)))
		text(0, y, scaleW, fmt.Sprintf("%*.0f", scaleW-1, db), th.Muted)
	}
	text(scaleW-4, top+rows-1, scaleW, "off", th.Muted)
	// which strips fit; the window follows the chosen one, and the strips
	// take what room there is, up to their full width
	room := w - scaleW - masterW - panelW
	stripW := lay.stripW
	if n > 0 {
		stripW = max(stripW, min(10, room/n))
	}
	fit := max(0, room/stripW)
	if a.ps.strip < n && fit > 0 {
		if a.ps.strip < a.ps.top {
			a.ps.top = a.ps.strip
		}
		if a.ps.strip >= a.ps.top+fit {
			a.ps.top = a.ps.strip - fit + 1
		}
	}
	a.ps.top = max(0, min(a.ps.top, max(0, n-fit)))
	x := scaleW
	for i := a.ps.top; i < n && i < a.ps.top+fit; i++ {
		t := v.Tracks[i]
		sel := i == a.ps.strip && !a.ps.master
		head := style{fg: th.loopColour(t.ID), bg: -1, bold: sel}
		name := strings.TrimPrefix(t.Name, engine.OldPrefix)
		if stripW >= 8 {
			name = fmt.Sprintf("%d %s", t.ID, name)
		} // closer than that the name has the room: its number is on the band
		if sel {
			p.SetInk(x-1, 0, '▸', inkOf(th.Title))
		}
		text(x, 0, stripW-1, name, head)
		if full {
			src, ss := a.sourceTag(t)
			text(x, 1, stripW-1, src, ss)
			fx := "no fx"
			if len(t.FX) > 0 {
				fx = strings.Join(t.FX, "›")
			}
			text(x, 2, stripW-1, fx, th.Muted)
		}
		a.stripHits(i, n, t.ID, x+1, stripW, h, top, rows)
		p.FaderUp(x+1, top, rows, fader(t.Level), sel)
		p.MeterUp(x+3, top, 2, rows, meterFrac(t.Meter), meterLevels)
		db := strings.TrimSuffix(dbText(t.Level), " dB")
		ds := th.Text
		if t.Meter.Clip {
			db, ds = db+" !", th.MuteTag // it clipped
		}
		text(x, top+rows, stripW-1, db, ds)
		// lit and in capitals when on, so it shows without colour too
		ml, ms := "m", th.StepOff
		if t.Mute {
			ml, ms = "M", th.MuteTag
		}
		sl, ss := "s", th.StepOff
		if t.Solo {
			sl, ss = "S", th.SoloTag
		}
		text(x, top+rows+1, 1, ml, ms)
		text(x+2, top+rows+1, 1, sl, ss)
		switch {
		case full:
			fs := th.Muted
			if t.LPF > 0 {
				fs = th.Modifier
			}
			text(x, top+rows+2, stripW-1, "lp "+hzText(t.LPF), fs)
		case t.LPF > 0 && stripW >= 8:
			text(x+4, top+rows+1, 2, "lp", th.Modifier)
		}
		x += stripW
	}
	if n == 0 && room > 0 {
		text(scaleW, top+rows/2, room, a.w("no {parts} are playing: ^P on the Play page starts the set"), th.Muted)
	}
	if left := a.ps.top; left > 0 && fit > 0 {
		text(0, 0, scaleW, fmt.Sprintf("‹%d", left), th.Muted)
	}
	// the master strip, after a line
	mx := w - panelW - masterW + 2
	rule(mx - 2)
	if right := n - a.ps.top - fit; right > 0 && fit > 0 {
		more := fmt.Sprintf("%d›", right)
		text(mx-2-len([]rune(more)), 0, len([]rune(more)), more, th.Muted)
	}
	mw := masterW - 3 // the columns it writes in
	sel := a.ps.strip >= n && !a.ps.master
	if sel {
		p.SetInk(mx-1, 0, '▸', inkOf(th.Title))
	}
	text(mx, 0, mw, "MASTER", style{fg: th.Pane.fg, bg: -1, bold: true})
	m := a.eng.Mixer()
	limit, ls := "lim —", th.Muted
	switch {
	case m.LimiterBypass:
		limit, ls = "lim off", th.Pending
	case v.LimiterGain < 0.999:
		limit, ls = fmt.Sprintf("lim %.1f", engine.DB(v.LimiterGain, -60)), th.SoloTag
	}
	if full {
		text(mx, 1, mw, "the output", th.Muted)
		text(mx, 2, mw, txtVoices(v.Voices), th.Muted)
	}
	a.stripHits(n, n, 0, mx+1, masterW, h, top, rows)
	p.FaderUp(mx+1, top, rows, fader(m.Amp), sel)
	p.MeterUp(mx+3, top, 2, rows, meterFrac(v.Master), meterLevels)
	db, ds := dbText(m.Amp), th.Text
	if v.Master.Clip {
		db, ds = strings.TrimSuffix(db, " dB")+" !", th.MuteTag
	}
	text(mx, top+rows, mw, db, ds)
	text(mx, top+rows+1, mw, limit, ls)
	if pk := engine.DB(v.Master.Hold, -60); full && pk > -59.5 {
		text(mx, top+rows+2, mw, strings.Replace(fmt.Sprintf("peak %.0f", pk), "-0", "0", 1), th.Muted)
	}
	if panelW == 0 {
		return
	}
	// the master's controls, after a second line
	px := w - panelW + 1
	rule(px - 2)
	for i := range mixerRows {
		if i >= h {
			break
		}
		rs := th.Text
		if a.ps.master && i == a.ps.sel {
			rs = style{fg: th.Text.fg, bg: -1, bold: true}
			p.SetInk(px-1, i, '▸', inkOf(th.Title))
		}
		text(px, i, 16, mixerRows[i].label, rs)
		a.mixLineHit(px-1, i, w-px+1, n+1+i, n)
		val := a.mixerValue(i)
		vs := th.Muted
		if a.ps.master && i == a.ps.sel {
			vs = rs
		}
		text(w-len([]rune(val)), i, len([]rune(val)), val, vs)
	}
	if y := int(numMixer) + 1; y < h {
		text(px, y, panelW-2, "Tab: these ⇄ the strips", th.Muted)
	}
}
