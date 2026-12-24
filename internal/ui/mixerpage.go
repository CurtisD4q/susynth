package ui

import (
	"fmt"
	"math"
	"strings"

	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/loudness"
	"github.com/CurtisD4q/susynth/internal/plugin"
)

// The Mixer page is a mixing desk: a channel strip for every loop that is
// playing (its fader, its level meter, mute, solo, filter, the effects it
// plays through and what is making its sound), then the master strip and
// the master mixer: drive into the limiter, the volume fader after it,
// high- and low-pass filters in Hz, mono and channel swap. Code moves the
// master with "// move BEAT mixer CONTROL VALUE" and a strip with "// move
// BEAT level|filter|mute CHAIN VALUE"; whichever changed last wins. Moves
// made here are kept for Alt+w like those made with the Alt keys on the
// Play page.
//
// The strips stand side by side with their faders upright (the desk:
// mixerdesk.go) wherever one fits, the full desk in 100 columns and 17
// rows and a slimmer one down to 24 columns and 9 rows. Smaller than
// that each strip is a row: with its fader on its side where the desk is
// short, and as a line of a few words (drawMixerTiny) where it is narrow
// too. mixLay.size names the four as the other tools' are named. What
// there is no room to say of the chosen strip is on the Mixer's band
// (mixerHint): nothing is written under the desk.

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
	mixVolume:  {"Volume", "the fader after the limiter, 0–100%: changes how loud, not how it sounds ({//} move 0 mixer volume 0.8)"},
	mixDrive:   {"Drive", "pushes the mix into the limiter: 0 is a quarter, 50% is unity, 100% is four times (mixer drive)"},
	mixHPF:     {"High-pass", "cuts the bass of the whole mix below this many Hz, as Glicol's hpf; off = no filter (mixer hpf, 0 is off)"},
	mixLPF:     {"Low-pass", "cuts the treble of the whole mix above this many Hz, as Glicol's lpf; off = no filter (mixer lpf, 0 is off)"},
	mixMono:    {"Mono", "mix left and right into the same signal (mixer mono 1)"},
	mixSwap:    {"Swap channels", "left becomes right and right becomes left (mixer swap 1)"},
	mixLimiter: {"Limiter", "on keeps the mix from clipping; off hard-clips (mixer limiter 0)"},
	mixReset:   {"Reset", "Enter returns every control to its start-up setting"},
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
		return hzText(m.HPF) + " Hz"
	case mixLPF:
		if m.LPF <= 0 {
			return "off"
		}
		return hzText(m.LPF) + " Hz"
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
		set["volume"] = math.Round((m.Amp+0.05*float64(d))*20) / 20
	case mixDrive:
		set["drive"] = math.Round((engine.PreAmpToDrive(m.PreAmp)+0.05*float64(d))*20) / 20
	case mixHPF:
		switch {
		case m.HPF <= 0 && d > 0:
			set["hpf"] = filterLow
		case m.HPF <= filterLow*1.01 && d < 0:
			set["hpf"] = 0
		default:
			set["hpf"] = filterStep(m.HPF, d)
		}
	case mixLPF:
		switch {
		case m.LPF <= 0 && d < 0:
			set["lpf"] = filterHigh
		case m.LPF >= filterHigh*0.99 && d > 0:
			set["lpf"] = 0
		default:
			set["lpf"] = filterStep(m.LPF, d)
		}
	case mixMono:
		set["mono"] = b2f(!m.ForceMono)
	case mixSwap:
		set["swap"] = b2f(!m.InvertStereo)
	case mixLimiter:
		set["limiter"] = b2f(m.LimiterBypass)
	case mixReset:
		if !enter {
			return
		}
		set["reset"] = 1
		a.say("mixer reset", false)
	}
	a.setMaster(set)
}

// The master's filters step a third of an octave at a time, from
// filterLow to filterHigh, in round numbers of Hz.
const (
	filterLow  = 30.0
	filterHigh = 16000.0
)

func filterStep(hz float64, d int) float64 {
	v := hz * math.Pow(2, float64(d)/3)
	v = math.Max(filterLow, math.Min(filterHigh, v))
	if v >= 1000 {
		return math.Round(v/100) * 100
	}
	if v >= 100 {
		return math.Round(v/10) * 10
	}
	return math.Round(v)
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
	return " · the plug-in " + t.Plugin + " would not load: Glicol's own sound plays in its place (see the Plug-ins page)"
}

// mixerKey is a key on the Mixer page.
func (a *App) mixerKey(k key) {
	v := a.eng.Snapshot()
	n := len(v.Tracks)
	a.ps.strip = max(0, min(n, a.ps.strip))
	isRune := func(r rune) bool { return k.kind == kRune && !k.alt && k.r == r }
	switch {
	case isRune('k'):
		a.askKeepMix()
		return
	case isRune('g'):
		a.askGoMix()
		return
	case isRune('K'):
		a.keepMixInSound()
		return
	}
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
			a.setMaster(engine.MixerSet{"volume": 1})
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
	// the desk, drawn on Mint's canvas
	p := mint.NewPaint(w, h)
	a.shifted(0, 1, func() { a.paintDesk(p, lay, v) })
	a.copyPaint(f, p, 0, 1)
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
		if line != n { // a strip, the master, or one of its controls
			a.mixLineHit(0, y, w, max(line-1, min(line, n)), n)
		}
		switch {
		case line < n:
			t := v.Tracks[line]
			sel := line == a.ps.strip && !a.ps.master
			rs := th.Text
			if sel {
				rs = style{fg: th.Text.fg, bg: -1, bold: true} // marked, not shaded
				f.put(0, y, '▸', th.Title)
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
			f.text(x+14, y, src, ss, w-x-15)
		case line == n:
			if n == 0 {
				f.text(1, y, a.w("no {parts} are playing: ^P on the Play page starts the set"), th.Muted, w-2)
			}
		case line == n+1:
			f.text(1, y, "MASTER", th.Pane, nameW)
			m := a.eng.Mixer()
			fader(nameW+2, y, m.Amp, false)
			f.text(nameW+faderW+3, y, dbText(m.Amp), th.Text, 8)
			bar(nameW+faderW+12, y, v.Master)
			x := nameW + faderW + meterW + 18
			if v.Loudness > loudness.Silence { // the last three seconds, as a master is measured
				lufs := fmt.Sprintf("%.1f LUFS", v.Loudness)
				f.text(x, y, lufs, th.Muted, w-x-1)
				x += len([]rune(lufs)) + 2
			}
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
				rs = style{fg: th.Text.fg, bg: -1, bold: true} // marked, not shaded
				f.put(0, y, '▸', th.Title)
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
		a.mixLineHit(0, y, w, i, n)
		t := v.Tracks[i]
		rs := th.Text
		if i == a.ps.strip && !onMaster {
			rs = style{fg: th.Text.fg, bg: -1, bold: true} // marked, not shaded
			f.put(0, y, '▸', th.Title)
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
		f.text(1, 1, a.w("no {parts} playing"), th.Muted, w-1)
	}
	if h < 2 && n > 0 && !onMaster {
		return
	}
	y := h
	m := a.eng.Mixer()
	if onMaster {
		// one of the master's controls, with its value
		i := min(a.ps.sel, int(numMixer)-1)
		a.mixLineHit(0, y, w, n+1+i, n)
		f.put(0, y, '▸', th.Title)
		val := a.mixerValue(i)
		f.text(1, y, mixerRows[i].label, style{fg: th.Text.fg, bg: -1, bold: true}, max(1, w-2-len([]rune(val))))
		f.text(w-len([]rune(val)), y, val, th.Text, 0)
		return
	}
	a.mixLineHit(0, y, w, n, n)
	f.text(1, y, "MASTER", th.Pane, nameW)
	meter(nameW+2, y, v.Master)
	f.text(nameW+meterW+3, y, short(m.Amp), th.Text, 3)
}

// mixerHint is what the Mixer's band says: the strip or the master's
// control the keys are on, in words the desk has no room for, then the
// keys that move about it.
func (a *App) mixerHint() string {
	v := a.eng.Snapshot()
	n := len(v.Tracks)
	if a.ps.master || (a.ps.strip >= n && !a.ps.wide) {
		i := min(a.ps.sel, int(numMixer)-1)
		return mixerRows[i].label + " " + a.mixerValue(i) + " · " + a.w(mixerRows[i].hint)
	}
	keys := "←→ choose · ↑↓ level · Tab master"
	if !a.ps.wide {
		keys = "↑↓ choose · ←→ level"
	}
	if a.ps.strip >= n {
		return "master · the output after the master mixer · " + keys
	}
	t := v.Tracks[a.ps.strip]
	src, _ := a.sourceTag(t)
	if t.Plugin != "" && !strings.HasPrefix(src, "◆") {
		src += strings.TrimPrefix(plugNote(t), " · the plug-in "+t.Plugin) // loading, or a stand-in plays
	}
	fx := "no fx"
	if len(t.FX) > 0 {
		fx = strings.Join(t.FX, "›")
	}
	clip := ""
	if t.Meter.Clip {
		clip = " · clipped"
	}
	return fmt.Sprintf("%d %s %.0f%% · %s · %s · lp %s%s · %s", t.ID, t.Name, t.Level*100, src, fx, hzText(t.LPF), clip, keys)
}

func (a *App) mixerScreen(s *mint.Screen) {
	s.TopTitle = pageNames[pageMixer]
	s.TopInfo = a.mixerHint // the strip the keys are on, then the keys
	s.Draw = a.clickable("page", a.paneDraw(a.drawMixer))
}
