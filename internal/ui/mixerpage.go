package ui

import (
	"fmt"
	"math"
	"strings"

	mint "github.com/CurtisD4q/min-kit"
	"github.com/susynth/susynth/internal/engine"
	"github.com/susynth/susynth/internal/plugin"
)

// The Mixer page is a mixing desk: a channel strip for every loop that is
// playing (its fader, its level meter, mute, solo, filter, the effects it
// plays through and what is making its sound), then the master strip and
// Sonic Pi's master mixer: drive into the limiter, the volume fader after
// it, high- and low-pass filters, mono and channel swap. The master's
// controls are set_drive!, set_volume! and set_mixer_control! in code;
// whichever changed last wins. A strip's are track_level, track_mute and
// track_filter, and moves made here are kept for Alt+w like those made
// with the Alt keys on the Play page.
//
// The strips stand side by side. A fader is drawn as every slider is (the
// plug-ins' controls too): a line up to a knob ●, then dots, so it reads as
// something to move; the meter beside it is solid blocks in green, amber
// and red, so "where I set it" and "what is playing" cannot be mistaken
// for each other.
// As the screen narrows or shortens the desk stays upright and slims
// (mixerLayout): the strips draw closer, the lines above and below the
// faders that say what a strip plays go to the line under the desk, and
// the master's controls are shown when Tab asks for them. Only where no
// upright fader fits is each strip a row: with its fader on its side where
// the desk is short, and as a line of a few words (drawMixerTiny) where it
// is narrow too. mixLay.size names the four as the other tools' are named.

const (
	mixVolume = iota
	mixDrive
	mixHPF
	mixLPF
	mixMono
	mixSwap
	mixLimiter
	mixReset
	numMixer
)

var mixerRows = [numMixer]settingRow{
	mixVolume:  {"Volume", "the fader after the limiter, 0–100%: changes how loud, not how it sounds (set_volume!)"},
	mixDrive:   {"Drive", "pushes the mix into the limiter: 0 is a quarter, 50% is unity, 100% is four times (set_drive!)"},
	mixHPF:     {"High-pass", "cuts the bass of the whole mix below this MIDI note; off = no filter (hpf:)"},
	mixLPF:     {"Low-pass", "cuts the treble of the whole mix above this MIDI note; off = no filter (lpf:)"},
	mixMono:    {"Mono", "mix left and right into the same signal (force_mono:)"},
	mixSwap:    {"Swap channels", "left becomes right and right becomes left (invert_stereo:)"},
	mixLimiter: {"Limiter", "on keeps the mix from clipping; off hard-clips (limiter_bypass:)"},
	mixReset:   {"Reset", "Enter returns every control to Sonic Pi's start-up setting (reset_mixer!)"},
}

func (a *App) mixerValue(i int) string {
	m := a.eng.Mixer()
	switch i {
	case mixVolume:
		return fmt.Sprintf("%.0f%%", m.Amp*100)
	case mixDrive:
		return fmt.Sprintf("%.0f%%", engine.PreAmpToDrive(m.PreAmp)*100)
	case mixHPF:
		if m.HPF <= 0 {
			return "off"
		}
		return fmt.Sprintf("note %.0f", m.HPF)
	case mixLPF:
		if m.LPF >= 135 {
			return "off"
		}
		return fmt.Sprintf("note %.0f", m.LPF)
	case mixMono:
		return onOff(m.ForceMono)
	case mixSwap:
		return onOff(m.InvertStereo)
	case mixLimiter:
		return onOff(!m.LimiterBypass)
	case mixReset:
		return "Enter"
	}
	return ""
}

// changeMixer steps control i by d (±1); enter is Enter.
func (a *App) changeMixer(i, d int, enter bool) {
	m := a.eng.Mixer()
	set := engine.MixerSet{}
	switch i {
	case mixVolume:
		set["amp"] = math.Round((m.Amp+0.05*float64(d))*20) / 20
	case mixDrive:
		set["drive"] = math.Round((engine.PreAmpToDrive(m.PreAmp)+0.05*float64(d))*20) / 20
	case mixHPF:
		switch {
		case m.HPF <= 0 && d > 0:
			set["hpf"] = 30
		case m.HPF <= 30 && d < 0:
			set["hpf_bypass"] = 1
		default:
			set["hpf"] = m.HPF + 5*float64(d)
		}
	case mixLPF:
		switch {
		case m.LPF >= 135 && d < 0:
			set["lpf"] = 120
		case m.LPF >= 120 && d > 0:
			set["lpf_bypass"] = 1
		default:
			set["lpf"] = m.LPF + 5*float64(d)
		}
	case mixMono:
		set["force_mono"] = b2f(!m.ForceMono)
	case mixSwap:
		set["invert_stereo"] = b2f(!m.InvertStereo)
	case mixLimiter:
		set["limiter_bypass"] = b2f(!m.LimiterBypass)
	case mixReset:
		if !enter {
			return
		}
		set["reset"] = 1
		a.say("mixer reset", false)
	}
	a.setMaster(set)
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// The faders and meters share one scale, in decibels: the top row is +4 dB
// (a fader at its 150%), the bottom row is silence.
const (
	mixTopDB    = 4.0
	mixBottomDB = -44.0
)

// mixLay is how the desk is laid out at a size.
type mixLay struct {
	upright bool // the strips stand side by side, their faders upright
	slim    bool // upright, drawn close to fit a narrow or short screen
	stripW  int  // columns a strip takes
	masterW int  // and the master's, its rule included
	panelW  int  // the master's controls, beside the strips
	scaleW  int  // the decibel scale at the left
	fader   int  // a strip's fader, columns from its left; the meter is after it
	meter   int
	top     int  // the faders' first row
	rows    int  // and their height
	tiny    bool // not upright: a line a strip and nothing else
}

// size names the layout as the other tools' are named (see sizes.go).
func (l mixLay) size() mint.Size {
	switch {
	case l.tiny:
		return mint.SizeTiny
	case !l.upright:
		return mint.SizeShort
	case l.slim:
		return mint.SizeNarrow
	}
	return mint.SizeFull
}

// mixerLayout is the desk's layout in w columns and h rows.
func mixerLayout(w, h int) mixLay {
	switch {
	case w >= mixerFullW && h >= mixerFullH:
		return mixLay{upright: true, stripW: 10, masterW: 12, panelW: 30, scaleW: 5, fader: 2, meter: 5, top: 5, rows: h - 10}
	case w >= mixerSlimW && h >= mixerSlimH:
		// narrow: the desk stays upright and slims. Under 40 columns the
		// master's controls have no room beside it: Tab still reaches
		// them, and the line under the desk says which and its value.
		panel := min(28, w-15)
		if w < mixerPanelW {
			panel = 0
		}
		return mixLay{upright: true, slim: true, stripW: 6, masterW: 11, panelW: panel, scaleW: 4, fader: 1, meter: 3, top: 3, rows: h - 6}
	case w >= mixerRowsW:
		return mixLay{} // short: a row a strip, its fader on its side
	}
	return mixLay{tiny: true} // narrow and short, or too narrow for a desk
}

// dbRow is the row (0 at the top) of a level in decibels on a scale rows
// tall, as a fraction: the meters draw part-filled rows with it.
func dbRow(db float64, rows int) float64 {
	if rows < 2 {
		return 0
	}
	f := (mixTopDB - db) / (mixTopDB - mixBottomDB)
	return math.Max(0, math.Min(1, f)) * float64(rows-1)
}

func levelDB(level float64) float64 { return engine.DB(level, -99) }

func dbText(level float64) string {
	if level <= 0.0005 {
		return "off"
	}
	db := levelDB(level)
	if math.Abs(db) < 0.05 {
		return "0.0 dB"
	}
	return fmt.Sprintf("%+.1f dB", db)
}

func hzText(hz float64) string {
	switch {
	case hz <= 0:
		return "open"
	case hz >= 1000:
		return fmt.Sprintf("%.1fk", hz/1000)
	}
	return fmt.Sprintf("%.0f", hz)
}

// meterStyle is a meter's colour at a level: green, amber near the top,
// red at full scale.
func (a *App) meterStyle(db float64) style {
	switch {
	case db >= -3:
		return a.th.MuteTag
	case db >= -12:
		return a.th.SoloTag
	}
	return a.th.GutterOK
}

// sourceTag is what makes a strip's sound, and for a plug-in how it is.
func (a *App) sourceTag(t engine.TrackView) (string, style) {
	if t.Plugin == "" {
		if src := soundName(t.Src); src != "" {
			return src, a.th.Muted
		}
		return "—", a.th.Muted
	}
	switch t.PluginStatus {
	case plugin.Ready:
		return "◆ " + t.Plugin, a.th.GutterOK
	case plugin.Pending:
		return "◌ " + t.Plugin, a.th.Pending
	}
	return "! " + t.Plugin, a.th.GutterErr // a built-in synth is standing in
}

// plugNote says in words how a strip's plug-in is, for the line under the
// desk.
func plugNote(t engine.TrackView) string {
	switch {
	case t.Plugin == "":
		return ""
	case t.PluginStatus == plugin.Ready:
		return " · plays the plug-in " + t.Plugin
	case t.PluginStatus == plugin.Pending:
		return " · the plug-in " + t.Plugin + " is loading or restarting: its notes are skipped until it is ready"
	}
	return " · the plug-in " + t.Plugin + " would not load: :prophet plays in its place (see the Plug-ins page)"
}

// mixerKey is a key on the Mixer page.
func (a *App) mixerKey(k key) {
	v := a.eng.Snapshot()
	n := len(v.Tracks)
	a.ps.strip = max(0, min(n, a.ps.strip))
	isRune := func(r rune) bool { return k.kind == kRune && !k.alt && k.r == r }
	if isRune('\t') || (k.kind == kTab && !k.shift) {
		a.ps.master = !a.ps.master
		if a.ps.master {
			a.ps.strip = n
		}
		return
	}
	// narrow screens: one list, the strips and then the master's controls
	if !a.ps.wide {
		total := n + int(numMixer)
		pos := a.ps.strip
		if a.ps.master || a.ps.strip >= n {
			pos = n + a.ps.sel
		}
		switch k.kind {
		case kUp:
			pos = max(0, pos-1)
		case kDown:
			pos = min(total-1, pos+1)
		case kHome:
			pos = 0
		case kEnd:
			pos = total - 1
		}
		if pos < n {
			a.ps.strip, a.ps.master = pos, false
		} else {
			a.ps.strip, a.ps.master, a.ps.sel = n, true, pos-n
		}
	}
	if a.ps.master {
		switch k.kind {
		case kUp:
			if a.ps.wide {
				a.ps.sel = max(0, a.ps.sel-1)
			}
		case kDown:
			if a.ps.wide {
				a.ps.sel = min(int(numMixer)-1, a.ps.sel+1)
			}
		case kLeft:
			a.changeMixer(a.ps.sel, -1, false)
		case kRight:
			a.changeMixer(a.ps.sel, 1, false)
		case kEnter:
			a.changeMixer(a.ps.sel, 1, true)
		}
		return
	}
	if a.ps.wide {
		switch k.kind {
		case kLeft:
			a.ps.strip = max(0, a.ps.strip-1)
			return
		case kRight:
			a.ps.strip = min(n, a.ps.strip+1)
			return
		case kHome:
			a.ps.strip = 0
			return
		case kEnd:
			a.ps.strip = n
			return
		}
	}
	up := k.kind == kUp && a.ps.wide || k.kind == kRight && !a.ps.wide || isRune('=') || isRune('+')
	down := k.kind == kDown && a.ps.wide || k.kind == kLeft && !a.ps.wide || isRune('-')
	if a.ps.strip >= n { // the master strip: its fader is the volume
		switch {
		case up:
			a.changeMixer(mixVolume, 1, false)
		case down:
			a.changeMixer(mixVolume, -1, false)
		case isRune('0'):
			a.setMaster(engine.MixerSet{"amp": 1})
		case isRune('l'):
			a.learn("master")
		case isRune('L'):
			a.forget("master")
		case isRune('u'), isRune('s'), isRune(','), isRune('.'):
			a.say("the master has no mute, solo or filter of that kind: Tab reaches its own controls", false)
		}
		return
	}
	t := v.Tracks[a.ps.strip]
	switch {
	case up:
		a.eng.AdjustLevel(t.ID, 0.05)
	case down:
		a.eng.AdjustLevel(t.ID, -0.05)
	case isRune('0'):
		a.eng.AdjustLevel(t.ID, 1-t.Level)
	case isRune('l'):
		a.learn("track:" + t.Name)
	case isRune('L'):
		a.forget("track:" + t.Name)
	case isRune('u'):
		a.eng.ToggleMute(t.ID)
	case isRune('s'):
		if t.Solo {
			a.eng.SetSolo(0)
		} else {
			a.eng.SetSolo(t.ID)
		}
	case isRune(','):
		a.eng.AdjustFilter(t.ID, -1)
	case isRune('.'):
		a.eng.AdjustFilter(t.ID, 1)
	case isRune('<'):
		a.eng.AdjustFilter(t.ID, -4)
	case isRune('>'):
		a.eng.AdjustFilter(t.ID, 4)
	}
}

// drawFader draws an upright fader as every slider is drawn: the knob ●
// where the level is, the line ┃ below it and dots above. The bottom row
// is "off".
func (a *App) drawFader(f *frame, x, y, rows int, level float64, selected bool) {
	at := rows - 1
	if level > 0.0005 {
		at = int(math.Round(dbRow(levelDB(level), rows)))
		at = min(at, rows-2) // the bottom row is kept for "off"
	}
	ts := a.th.Title
	if !selected {
		ts = a.th.Text
	}
	for r := 0; r < rows; r++ {
		switch {
		case r == at:
			f.put(x, y+r, sliderKnob, ts)
		case r > at:
			f.put(x, y+r, sliderUp, ts)
		default:
			f.put(x, y+r, sliderSpace, a.th.StepOff)
		}
	}
}

// drawMeter draws a level meter rows tall: the peak in colour, the average
// beside it, a tick where the peak was held, all in solid blocks.
func (a *App) drawMeter(f *frame, x, y, rows int, m engine.Meter) {
	parts := []rune(" ▁▂▃▄▅▆▇█")
	col := func(cx int, level float64, st func(db float64) style) {
		top := float64(rows) // nothing lit
		if level > 0 {
			if db := engine.DB(level, -99); db > mixBottomDB {
				top = dbRow(db, rows)
			}
		}
		for r := 0; r < rows; r++ {
			// the decibels this row stands for, for its colour
			db := mixTopDB - float64(r)/float64(rows-1)*(mixTopDB-mixBottomDB)
			fill := float64(r+1) - top // how much of this row is lit, 0 to 1
			switch {
			case fill >= 1:
				f.put(cx, y+r, '█', st(db))
			case fill > 0.06:
				f.put(cx, y+r, parts[int(math.Round(fill*8))], st(db))
			default:
				f.put(cx, y+r, '·', a.th.StepOff)
			}
		}
	}
	col(x, m.Peak, a.meterStyle)
	col(x+1, m.RMS, func(float64) style { return a.th.LevelOn })
	if m.Hold > 0 && m.Hold > m.Peak*1.05 {
		if db := engine.DB(m.Hold, -99); db > mixBottomDB {
			f.put(x, y+int(math.Round(dbRow(db, rows))), '▔', a.meterStyle(db))
		}
	}
}

// drawMixer draws the desk into rows 1 to h.
func (a *App) drawMixer(f *frame, w, h int) (int, int) {
	v := a.eng.Snapshot()
	n := len(v.Tracks)
	lay := mixerLayout(w, h)
	a.ps.wide, a.ps.slim = lay.upright, lay.slim
	a.ps.strip = max(0, min(n, a.ps.strip))
	if lay.tiny {
		a.drawMixerTiny(f, w, h, v)
		return -1, -1
	}
	if !lay.upright {
		a.drawMixerRows(f, w, h, v)
		return -1, -1
	}
	th := a.th
	rows, top := lay.rows, lay.top
	scaleW, masterW := lay.scaleW, lay.masterW
	// slim, the master's controls are beside the desk only while they
	// have the keys (Tab),
	panelW := lay.panelW
	if lay.slim && panelW > 0 && !a.ps.master && w-scaleW-masterW-panelW < max(1, n)*lay.stripW {
		panelW = 0 // unless every strip fits beside them
	}
	mark := top - 1 // the row over the faders: the cursor, and "clip"
	a.drawHint(f, 0, h, w, 2, a.mixerHint())
	// the decibel scale
	for _, db := range []float64{0, -6, -12, -24, -36} {
		y := top + int(math.Round(dbRow(db, rows)))
		f.text(0, y, fmt.Sprintf("%*.0f", scaleW-1, db), th.Muted, scaleW)
	}
	f.text(scaleW-4, top+rows-1, "off", th.Muted, scaleW)
	// which strips fit; the window follows the selected one. Slim, the
	// strips take what room there is, up to their full width.
	room := w - scaleW - masterW - panelW
	if !lay.slim {
		room -= 2
	}
	stripW := lay.stripW
	if lay.slim && n > 0 {
		stripW = max(stripW, min(9, room/n))
	}
	fit := max(0, room/stripW)
	if !lay.slim {
		fit = max(1, fit)
	}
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
		head := th.Pane
		if sel {
			head = th.CursorRow
			f.fill(x, 1, stripW-1, 1, head)
		}
		name := strings.TrimPrefix(t.Name, engine.OldPrefix)
		if stripW >= 8 {
			name = fmt.Sprintf("%d %s", t.ID, name)
		} // closer than that the name has the room: the number is on the line under the desk
		f.text(x, 1, name, head, stripW-1)
		if !lay.slim {
			src, ss := a.sourceTag(t)
			f.text(x, 2, src, ss, stripW-1)
			fx := "no fx"
			if len(t.FX) > 0 {
				fx = strings.Join(t.FX, "›")
			}
			f.text(x, 3, fx, th.Muted, stripW-1)
		}
		if t.Meter.Clip {
			if lay.slim {
				f.text(x+lay.meter, mark, "!!", th.MuteTag, 2) // over the meter, as a desk's clip light
			} else {
				f.text(x+4, mark, "clip", th.MuteTag, 5)
			}
		}
		if sel {
			f.put(x+lay.fader, mark, '▾', th.Title)
		}
		a.drawFader(f, x+lay.fader, top, rows, t.Level, sel)
		a.drawMeter(f, x+lay.meter, top, rows, t.Meter)
		mute, solo := th.StepOff, th.StepOff
		if t.Mute {
			mute = th.MuteTag
		}
		if t.Solo {
			solo = th.SoloTag
		}
		// lit and in capitals when on, so it shows without colour too
		ml, sl := "mute", "solo"
		if t.Mute {
			ml = "MUTE"
		}
		if t.Solo {
			sl = "SOLO"
		}
		if lay.slim {
			f.text(x, top+rows, strings.TrimSuffix(dbText(t.Level), " dB"), th.Text, stripW-1)
			f.text(x, top+rows+1, ml[:1], mute, 1)
			f.text(x+2, top+rows+1, sl[:1], solo, 1)
			if t.LPF > 0 && stripW >= 8 {
				f.text(x+4, top+rows+1, "lp", th.Modifier, 2)
			}
		} else {
			f.text(x, top+rows, dbText(t.Level), th.Text, stripW-1)
			f.text(x, top+rows+1, ml, mute, 4)
			f.text(x+5, top+rows+1, sl, solo, 4)
			fs := th.Muted
			if t.LPF > 0 {
				fs = th.Modifier
			}
			f.text(x, top+rows+2, "lp "+hzText(t.LPF), fs, stripW-1)
		}
		x += stripW
	}
	if n == 0 && room > 0 {
		f.text(scaleW, top+rows/2, "no loops are playing: ^P on the Play page starts the set", th.Muted, room)
		x = scaleW + fit*stripW
	}
	if left := a.ps.top; left > 0 && fit > 0 {
		if lay.slim {
			f.text(0, mark, fmt.Sprintf("‹%d", left), th.Muted, scaleW)
		} else {
			f.text(scaleW, mark, fmt.Sprintf("‹ %d more", left), th.Muted, stripW)
		}
	}
	if right := n - a.ps.top - fit; right > 0 && fit > 0 {
		if lay.slim {
			more := fmt.Sprintf("%d›", right)
			f.text(max(scaleW, scaleW+room-len([]rune(more))-1), mark, more, th.Muted, len([]rune(more)))
		} else {
			f.text(x-stripW, mark, fmt.Sprintf("%d more ›", right), th.Muted, stripW)
		}
	}
	// the master strip
	mx := w - panelW - masterW
	if lay.slim {
		mx += 2 // its rule is in its own columns
	}
	for y := 1; y <= h-2; y++ {
		f.put(mx-2, y, '│', th.Rule)
	}
	mw := masterW - 2 // the columns it writes in
	if lay.slim {
		mw = masterW - 3
	}
	sel := a.ps.strip >= n && !a.ps.master
	head := th.Pane
	if sel {
		head = th.CursorRow
		f.fill(mx, 1, mw, 1, head)
	}
	f.text(mx, 1, "MASTER", head, mw)
	m := a.eng.Mixer()
	limit, ls := "limit —", th.Muted
	switch {
	case m.LimiterBypass:
		limit, ls = "limiter off", th.Pending
	case v.LimiterGain < 0.999:
		limit, ls = fmt.Sprintf("limit %.1f", engine.DB(v.LimiterGain, -60)), th.SoloTag
	}
	if !lay.slim {
		f.text(mx, 2, "the output", th.Muted, mw)
		f.text(mx, 3, limit, ls, mw)
	}
	if v.Master.Clip {
		if lay.slim {
			f.text(mx+lay.meter, mark, "!!", th.MuteTag, 2)
		} else {
			f.text(mx+4, mark, "clip", th.MuteTag, 5)
		}
	}
	if sel {
		f.put(mx+lay.fader, mark, '▾', th.Title)
	}
	a.drawFader(f, mx+lay.fader, top, rows, m.Amp, sel)
	a.drawMeter(f, mx+lay.meter, top, rows, v.Master)
	if lay.slim {
		f.text(mx, top+rows, dbText(m.Amp), th.Text, mw)
		// what the limiter is doing, in the words that fit: "lim -8.0"
		short := strings.NewReplacer("limiter", "lim", "limit", "lim").Replace(limit)
		f.text(mx, top+rows+1, short, ls, mw)
	} else {
		f.text(mx, top+rows, dbText(m.Amp), th.Text, mw)
		if pk := engine.DB(v.Master.Hold, -60); pk > -59.5 {
			f.text(mx, top+rows+1, strings.Replace(fmt.Sprintf("peak %.0f", pk), "-0", "0", 1), th.Muted, mw)
		}
		f.text(mx, top+rows+2, txtVoices(v.Voices), th.Muted, mw)
	}
	if panelW == 0 {
		return -1, -1
	}
	// the master's controls
	px := w - panelW + 1
	for y := 1; y <= h-2; y++ {
		f.put(px-2, y, '│', th.Rule)
	}
	f.text(px, 1, "Master controls", th.Pane, panelW-2)
	first := 3
	if lay.slim {
		first = 2
	}
	for i := range mixerRows {
		y := first + i
		rs := th.Text
		if a.ps.master && i == a.ps.sel {
			rs = th.CursorRow
			f.fill(px, y, panelW-2, 1, rs)
			f.put(px-1, y, '▸', th.Title)
		}
		f.text(px, y, mixerRows[i].label, rs, 16)
		val := a.mixerValue(i)
		f.text(px+panelW-3-len([]rune(val)), y, val, rs, 0)
	}
	if y := first + 1 + int(numMixer); y <= h-3 {
		f.text(px, y, "Tab: these ⇄ the strips", th.Muted, panelW-2)
	}
	return -1, -1
}

func txtVoices(n int) string {
	if n == 1 {
		return "1 voice"
	}
	return fmt.Sprintf("%d voices", n)
}

// drawMixerRows is the desk on a narrow screen: a row for each strip, then
// the master and its controls.
func (a *App) drawMixerRows(f *frame, w, h int, v engine.View) {
	th := a.th
	n := len(v.Tracks)
	const nameW, faderW, meterW = 12, 12, 10
	bar := func(x, y int, m engine.Meter) {
		lit := 0.0
		if db := engine.DB(m.Peak, -99); db > mixBottomDB {
			lit = (db - mixBottomDB) / (mixTopDB - mixBottomDB) * meterW
		}
		for i := 0; i < meterW; i++ {
			db := mixBottomDB + (float64(i)+0.5)/meterW*(mixTopDB-mixBottomDB)
			if float64(i) < lit {
				f.put(x+i, y, '█', a.meterStyle(db))
			} else {
				f.put(x+i, y, '·', th.StepOff)
			}
		}
		if m.Clip {
			f.text(x+meterW+1, y, "clip", th.MuteTag, 4)
		}
	}
	// A fader on its side, drawn as every slider is: the line ━ up to the
	// knob ●, then dots. The left end is "off".
	fader := func(x, y int, level float64, sel bool) {
		at := 0
		if level > 0.0005 {
			at = max(1, faderW-1-int(math.Round(dbRow(levelDB(level), faderW))))
		}
		ts := th.Text
		if sel {
			ts = th.Title
		}
		for i, r := range []rune(sliderAt(at, faderW)) {
			st := ts
			if r == sliderSpace {
				st = th.StepOff
			}
			f.put(x+i, y, r, st)
		}
	}
	// the line under the desk gives way as the rows run out
	switch {
	case h >= 8:
		a.drawHint(f, 0, h, w, 2, a.mixerHint())
		h -= 3
	case h >= 5:
		a.drawHint(f, 0, h, w, 1, a.mixerHint())
		h--
	}
	// everything is one list; keep the selected row on screen
	total := n + 2 + int(numMixer)
	pos := a.ps.strip
	if a.ps.master || a.ps.strip >= n {
		pos = n + 2 + a.ps.sel
	}
	if pos < a.ps.top {
		a.ps.top = pos
	}
	if pos >= a.ps.top+h {
		a.ps.top = pos - h + 1
	}
	if n+2 <= h && pos < n+2 {
		a.ps.top = 0
	}
	a.ps.top = max(0, min(a.ps.top, max(0, total-h)))
	for line := a.ps.top; line < total && line-a.ps.top < h; line++ {
		y := 1 + line - a.ps.top
		switch {
		case line < n:
			t := v.Tracks[line]
			sel := line == a.ps.strip && !a.ps.master
			rs := th.Text
			if sel {
				rs = th.CursorRow
				f.fill(0, y, w, 1, rs)
				f.put(0, y, '▸', rs)
			}
			f.text(1, y, fmt.Sprintf("%d %s", t.ID, strings.TrimPrefix(t.Name, engine.OldPrefix)), rs, nameW)
			fader(nameW+2, y, t.Level, sel)
			f.text(nameW+faderW+3, y, dbText(t.Level), rs, 8)
			bar(nameW+faderW+12, y, t.Meter)
			x := nameW + faderW + meterW + 18
			if t.Mute {
				f.text(x, y, "mute", th.MuteTag, 4)
			}
			if t.Solo {
				f.text(x, y, "solo", th.SoloTag, 4)
			}
			if t.LPF > 0 {
				f.text(x+5, y, "lp "+hzText(t.LPF), th.Modifier, 8)
			}
			src, ss := a.sourceTag(t)
			if len(t.FX) > 0 {
				src += " › " + strings.Join(t.FX, "›")
			}
			if sel {
				ss.bg = rs.bg
			}
			f.text(x+14, y, src, ss, w-x-15)
		case line == n:
			if n == 0 {
				f.text(1, y, "no loops are playing: ^P on the Play page starts the set", th.Muted, w-2)
			}
		case line == n+1:
			f.text(1, y, "MASTER", th.Pane, nameW)
			m := a.eng.Mixer()
			fader(nameW+2, y, m.Amp, false)
			f.text(nameW+faderW+3, y, dbText(m.Amp), th.Text, 8)
			bar(nameW+faderW+12, y, v.Master)
			x := nameW + faderW + meterW + 18
			switch {
			case m.LimiterBypass:
				f.text(x, y, "limiter off", th.Pending, w-x-1)
			case v.LimiterGain < 0.999:
				f.text(x, y, fmt.Sprintf("limiting %.1f dB", engine.DB(v.LimiterGain, -60)), th.SoloTag, w-x-1)
			}
		default:
			i := line - n - 2
			rs := th.Text
			if (a.ps.master || a.ps.strip >= n) && i == a.ps.sel {
				rs = th.CursorRow
				f.fill(0, y, w, 1, rs)
				f.put(0, y, '▸', rs)
			}
			f.text(3, y, mixerRows[i].label, rs, 16)
			f.text(nameW+faderW+3, y, a.mixerValue(i), rs, 12)
		}
	}
}

// drawMixerTiny is the desk with no room for one: a line a strip (its
// number and name, a meter of three, its level in decibels and M S), and
// the master on the last line. The keys are the rows layout's: ↑↓ choose,
// ←→ level. Past the last strip ↑↓ go through the master's controls,
// which the master's line then shows one at a time.
func (a *App) drawMixerTiny(f *frame, w, h int, v engine.View) {
	th := a.th
	n := len(v.Tracks)
	const meterW = 3
	meter := func(x, y int, m engine.Meter) {
		lit := 0.0
		if db := engine.DB(m.Peak, -99); db > mixBottomDB {
			lit = (db - mixBottomDB) / (mixTopDB - mixBottomDB) * meterW
		}
		for i := 0; i < meterW; i++ {
			db := mixBottomDB + (float64(i)+0.5)/meterW*(mixTopDB-mixBottomDB)
			switch {
			case m.Clip:
				f.put(x+i, y, '█', th.MuteTag)
			case float64(i) < lit:
				f.put(x+i, y, '█', a.meterStyle(db))
			default:
				f.put(x+i, y, '·', th.StepOff)
			}
		}
	}
	short := func(level float64) string { // "-3", "0", "+2", "off"
		if level <= 0.0005 {
			return "off"
		}
		return strings.Replace(fmt.Sprintf("%+.0f", levelDB(level)), "+0", "0", 1)
	}
	nameW := max(3, min(14, w-12))
	onMaster := a.ps.master || a.ps.strip >= n
	rows := h - 1 // the strips; the master has the last line
	if h < 2 {
		rows = h
	}
	if !onMaster {
		a.ps.top = trackWindow(a.ps.top, a.ps.strip, n, rows)
	}
	a.ps.top = max(0, min(a.ps.top, max(0, n-rows)))
	for r := 0; r < rows && a.ps.top+r < n; r++ {
		i, y := a.ps.top+r, 1+r
		t := v.Tracks[i]
		rs := th.Text
		if i == a.ps.strip && !onMaster {
			rs = th.CursorRow
			f.fill(0, y, w, 1, rs)
			f.put(0, y, '▸', rs)
		}
		f.text(1, y, fmt.Sprintf("%d %s", t.ID, strings.TrimPrefix(t.Name, engine.OldPrefix)), rs, nameW)
		meter(nameW+2, y, t.Meter)
		f.text(nameW+meterW+3, y, short(t.Level), rs, 3)
		if t.Mute {
			f.put(w-2, y, 'M', th.MuteTag)
		}
		if t.Solo {
			f.put(w-1, y, 'S', th.SoloTag)
		}
	}
	if n == 0 && rows >= 1 && h >= 2 {
		f.text(1, 1, "no loops playing", th.Muted, w-1)
	}
	if h < 2 && n > 0 && !onMaster {
		return
	}
	y := h
	m := a.eng.Mixer()
	if onMaster {
		// one of the master's controls, with its value
		i := min(a.ps.sel, int(numMixer)-1)
		f.fill(0, y, w, 1, th.CursorRow)
		f.put(0, y, '▸', th.CursorRow)
		val := a.mixerValue(i)
		f.text(1, y, mixerRows[i].label, th.CursorRow, max(1, w-2-len([]rune(val))))
		f.text(w-len([]rune(val)), y, val, th.CursorRow, 0)
		return
	}
	f.text(1, y, "MASTER", th.Pane, nameW)
	meter(nameW+2, y, v.Master)
	f.text(nameW+meterW+3, y, short(m.Amp), th.Text, 3)
}

// drawHint writes a line of help wrapped over up to lines rows, the last
// of them row y.
func (a *App) drawHint(f *frame, x, y, w, lines int, text string) {
	var out []string
	words := strings.Fields(text)
	cur := ""
	for _, wd := range words {
		if cur != "" && len([]rune(cur))+1+len([]rune(wd)) > w-x-1 {
			out = append(out, cur)
			cur = ""
		}
		if cur != "" {
			cur += " "
		}
		cur += wd
	}
	if cur != "" {
		out = append(out, cur)
	}
	if len(out) > lines {
		out = out[:lines]
		out[lines-1] += " …"
	}
	for i, l := range out {
		f.text(x, y-len(out)+1+i, l, a.th.Muted, w-x) // its last line on row y
	}
}

// mixerHint is the line under the desk: what is selected and its keys.
func (a *App) mixerHint() string {
	v := a.eng.Snapshot()
	n := len(v.Tracks)
	if a.ps.master || (a.ps.strip >= n && !a.ps.wide) {
		i := min(a.ps.sel, int(numMixer)-1)
		if a.ps.slim { // the controls may have no room beside the desk: say which, and its value
			return mixerRows[i].label + " " + a.mixerValue(i) + " · " + mixerRows[i].hint
		}
		return mixerRows[i].hint
	}
	if a.ps.strip >= n {
		return "the output after the master mixer · the fader is Volume · peaks in colour, the average beside them · Tab reaches the master's controls"
	}
	t := v.Tracks[a.ps.strip]
	if a.ps.slim {
		// what the slim desk has no rows for: what plays, through what
		src, _ := a.sourceTag(t)
		fx := "no fx"
		if len(t.FX) > 0 {
			fx = strings.Join(t.FX, "›")
		}
		clip := ""
		if t.Meter.Clip {
			clip = " · clipped"
		}
		return fmt.Sprintf("%d :%s at %.0f%% · %s · %s · lp %s%s · u mute · s solo · , . filter · 0 unity · Tab master",
			t.ID, t.Name, t.Level*100, src, fx, hzText(t.LPF), clip)
	}
	return fmt.Sprintf(":%s at %.0f%%%s · u mute · s solo · , . close and open its filter · 0 back to 100%% · Alt+w on Play writes the moves as code",
		t.Name, t.Level*100, plugNote(t))
}

func (a *App) mixerScreen(s *mint.Screen) {
	s.TopTitle = pageNames[pageMixer]
	s.TopInfo = func() string {
		return "a strip for each loop, then the master · track_level track_mute track_filter · set_volume! set_mixer_control!"
	}
	s.Draw = a.paneDraw(a.drawMixer)
}
