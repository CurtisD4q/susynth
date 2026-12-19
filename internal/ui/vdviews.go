package ui

import (
	"fmt"
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
)

// The MIDI devices: a window for each kind.
//
// Alt+K lists them: a keyboard, pads, faders, or all three together as
// one small device. Each is the same device shown its own way, with room
// for it: the keys as a piano, the pads as a grid, the faders standing
// up. Whichever is shown, every key of the device still works (the
// letters play, 1-8 hit the pads, ↑↓ move the fader chosen), so a window
// is what is looked at, not what can be played.

// vdView is which of the MIDI devices is shown.
type vdView int

const (
	vdAll vdView = iota // the three together, small
	vdKeyboard
	vdPadGrid
	vdFaderBank
)

// vdViews are the devices in the order Alt+K lists them.
var vdViews = []struct {
	view  vdView
	title string
	does  string
}{
	{vdKeyboard, "Keyboard", "the letters as a piano"},
	{vdPadGrid, "Pads", "eight pads: sections, holds, mutes"},
	{vdFaderBank, "Faders", "eight faders: levels, filters, numbers in the code"},
	{vdAll, "All together", "keys, pads and faders in one small device"},
}

// vdTitle is the name of the device shown.
func (a *App) vdTitle() string {
	for _, d := range vdViews {
		if d.view == a.vd.view {
			return d.title
		}
	}
	return "MIDI device"
}

// vdHeading is what heads the device's window: the small device is the
// MIDI device, the others are named.
func (a *App) vdHeading() string {
	if a.vd.view == vdAll {
		return "MIDI device"
	}
	return a.vdTitle()
}

// chooseDevice is Alt+K: the next key, a number, is the MIDI device to
// show beside the code. Alt+K again shows the one last shown.
func (a *App) chooseDevice() {
	a.awaiting, a.awaitBuf = "device", ""
	items := make([]keyChoice, 0, len(vdViews))
	plain := "MIDI device:"
	shown := a.side == sideDevice && !a.cfg.CodeOnly && a.page == pagePlay
	for i, d := range vdViews {
		items = append(items, keyChoice{key: fmt.Sprint(i + 1), label: d.title + " · " + d.does, now: shown && a.vd.view == d.view})
		plain += fmt.Sprintf(" %d %s ·", i+1, d.title)
	}
	a.openKeyMenu("MIDI devices", "its number shows it · K the last one · Esc cancels", items, plain+" Esc cancels")
}

// deviceMenuKey is the key after Alt+K.
func (a *App) deviceMenuKey(k key) {
	a.awaiting, a.awaitBuf = "", ""
	a.closeKeyMenu()
	switch {
	case k.kind == kRune && k.r >= '1' && int(k.r-'1') < len(vdViews):
		a.vdInit()
		a.vd.view = vdViews[k.r-'1'].view
		// the cursor goes to what the window shows: a pad on the pads, a
		// fader on the faders
		switch v := &a.vd; {
		case v.view == vdPadGrid && v.sel >= vdPads:
			v.sel -= vdPads
		case v.view == vdFaderBank && v.sel < vdPads:
			v.sel += vdPads
		}
		a.showDevice()
	case k.kind == kRune && (k.r == 'K' || k.r == 'k'):
		a.showDevice()
	case k.kind != kEsc:
		a.say("no MIDI device shown: Alt+K then 1 Keyboard · 2 Pads · 3 Faders · 4 All together", false)
	}
}

// vdHeader draws what every device window starts with: its settings.
func (a *App) vdHeader(f *frame, w int) {
	th, v := a.th, &a.vd
	head := style{fg: th.Pane.fg, bg: th.Base.bg, bold: true}
	// the first row is under the pane's title bar, which says the same
	f.text(0, 0, strings.ToUpper(a.vdHeading())+" · "+a.deviceLine(), head, w)
	length := fmt.Sprintf("%g", vdLengths[v.length])
	f.text(0, 1, fmt.Sprintf("octave %d · velocity %d · held %s beats", v.octave, v.velocity, length), th.Muted, w)
}

// vdRange is the line under a keyboard: the notes its letters reach.
func (a *App) vdRange() string {
	v := &a.vd
	from, to := 12*(v.octave+1), 12*(v.octave+1)+len(vdKeys)-1
	line := fmt.Sprintf(" %s to %s", noteName(max(from, 0)), noteName(min(to, 127)))
	if v.last != "" {
		line += " · last " + v.last
	}
	return line
}

// vdWhite and vdBlack are the letters of the piano's keys: the black key
// after white key i is vdBlack[i], where there is one.
var (
	vdWhite = []rune("asdfghjkl;")
	vdBlack = map[int]rune{0: 'w', 1: 'e', 3: 't', 4: 'y', 5: 'u', 7: 'o', 8: 'p'}
)

// drawKeyboard is the keyboard's window: the letters as a piano.
func (a *App) drawKeyboard(f *frame, w, h int) {
	th, v := a.th, &a.vd
	a.vdHeader(f, w)
	kw := min(6, (w-2)/len(vdWhite)) // a white key's width, its left edge included
	if kw < 3 || h < 10 {
		a.drawKeyRows(f, w, h, 3)
		if 5 < h {
			f.text(0, 5, a.vdRange(), th.Muted, w)
		}
		return
	}
	const top, blackH, keyH = 3, 3, 5
	edge := style{fg: th.Muted.fg, bg: th.Base.bg}
	lit := style{fg: th.Pane.fg, bg: th.Base.bg, bold: true, rev: true}
	n := len(vdWhite)
	// the white keys: an edge down the left of each, the letter at the foot
	for i, r := range vdWhite {
		x := 1 + i*kw
		on := r == v.lastKey
		for y := top; y < top+keyH; y++ {
			f.put(x, y, '│', edge)
			if on && y >= top+blackH {
				f.fill(x+1, y, kw-1, 1, lit)
			}
		}
		st := style{fg: th.Text.fg, bg: th.Base.bg, bold: true}
		if on {
			st = lit
		}
		f.put(x+kw/2, top+keyH-1, r, st)
		a.vdKeyArea(x+1, top, kw-1, keyH, r)
	}
	for y := top; y < top+keyH; y++ {
		f.put(1+n*kw, y, '│', edge)
	}
	f.text(1, top+keyH, "└"+strings.Repeat(strings.Repeat("─", kw-1)+"┴", n-1)+strings.Repeat("─", kw-1)+"┘", edge, w-1)
	// the black keys, over the edge between two white ones
	bw := max(1, kw-2)
	for i, r := range vdBlack {
		x := 1 + (i+1)*kw - bw/2
		st := style{fg: th.Text.fg, bg: th.Base.bg, bold: true, rev: true} // a block, its letter cut out of it
		if r == v.lastKey {
			st = lit
		}
		f.fill(x, top, bw, blackH, st)
		f.put(x+bw/2, top+blackH-1, r, st)
		a.vdKeyArea(x, top, bw, blackH, r)
	}
	y := top + keyH + 1
	for _, line := range []string{
		a.vdRange(),
		"",
		" z x  octave down, up",
		" c v  softer, louder",
		" b n  shorter, longer notes",
		map[bool]string{false: " m    what the keys play", true: " Tab  the settings: what the keys play"}[a.page == pageMidi],
		" r    record a take · Space stops",
		" , .  the take before, after",
	} {
		if y < h {
			f.text(0, y, line, th.Muted, w)
		}
		y++
	}
}

// drawKeyRows is the keyboard as two rows of letters, y and y+1: black
// keys above, white below. It is the keyboard of the small device, and of
// a keyboard window too narrow for a piano.
func (a *App) drawKeyRows(f *frame, w, h, y0 int) {
	th, v := a.th, &a.vd
	black := []rune("  w e   t y u   o p")
	white := []rune("a s d f g h j k l ;")
	for i, row := range [][]rune{black, white} {
		y := y0 + i
		if y >= h {
			break
		}
		for x, r := range row {
			if r == ' ' || 1+2*x >= w {
				continue
			}
			st := style{fg: th.Text.fg, bg: th.Base.bg}
			if i == 0 {
				st.fg = th.Muted.fg
			}
			if r == v.lastKey { // one cell lit: reversed, which the pages do not take for the cursor's row
				st = style{fg: th.Pane.fg, bg: th.Base.bg, bold: true, rev: true}
			}
			f.text(1+2*x, y, "["+string(r)+"]", st, 3)
			a.vdKeyArea(1+2*x, y, 2, 1, r)
		}
	}
}

// vdDoes is what pad or fader sel (pads first) does, or "—".
func (a *App) vdDoes(set *glicol.Set, sel int) string {
	if m, ok := vdMapOf(set, sel); ok {
		return m.Text()
	}
	if sel >= vdPads {
		if t := a.vdLearnt(sel - vdPads); t != "" {
			return t + " (learnt)"
		}
	}
	return "—"
}

// drawPadGrid is the pads' window: two rows of four, each saying what it
// does.
func (a *App) drawPadGrid(f *frame, w, h int) {
	th, v := a.th, &a.vd
	a.vdHeader(f, w)
	set := glicol.Parse(a.ed.Text())
	const cols, top, ph = 4, 3, 4
	pw := (w - 1) / cols
	if pw < 8 || h < top+2*ph+1 {
		a.drawPadRows(f, w, h, set, top)
		return
	}
	for i := 0; i < vdPads; i++ {
		x, y := 1+(i%cols)*pw, top+(i/cols)*ph
		does := a.vdDoes(set, i)
		box := style{fg: th.Muted.fg, bg: th.Base.bg}
		num := style{fg: th.Text.fg, bg: th.Base.bg, bold: true}
		if i == v.sel && a.tp.focus {
			box = style{fg: th.Pane.fg, bg: th.Base.bg, bold: true}
			num = style{fg: th.Pane.fg, bg: th.Base.bg, bold: true, rev: true}
		}
		in := pw - 3 // inside the box, a column left between pads
		f.text(x, y, "┌"+strings.Repeat("─", in)+"┐", box, pw)
		for r := 1; r < ph-1; r++ {
			f.put(x, y+r, '│', box)
			f.put(x+in+1, y+r, '│', box)
		}
		f.text(x, y+ph-1, "└"+strings.Repeat("─", in)+"┘", box, pw)
		f.text(x+1, y+1, fmt.Sprintf(" %d ", i+1), num, in)
		ds := style{fg: th.Muted.fg, bg: th.Base.bg}
		if does != "—" {
			ds.fg = th.Text.fg
		}
		f.text(x+1, y+2, " "+does, ds, in)
		a.vdPadArea(x, y, pw-1, ph, i)
	}
	y := top + 2*ph + 1
	for _, line := range []string{
		" 1-8    hit a pad",
		" ←→     choose one",
		" Enter  say what it does:",
		"        next section · section NAME",
		"        hold · toggles CHAIN",
	} {
		if y < h {
			f.text(0, y, line, th.Muted, w)
		}
		y++
	}
}

// drawPadRows is the pads as a list from row y0: the small device's, and
// a pad window's too small for a grid.
func (a *App) drawPadRows(f *frame, w, h int, set *glicol.Set, y0 int) {
	th, v := a.th, &a.vd
	for i := 0; i < vdPads; i++ {
		y := y0 + i
		if y >= h {
			return
		}
		st := style{fg: th.Text.fg, bg: th.Base.bg}
		if i == v.sel && a.tp.focus {
			st = th.CursorRow
			f.fill(0, y, w, 1, st)
		}
		x := f.text(1, y, fmt.Sprintf("%d", i+1), st, w-1)
		a.vdPadArea(0, y, w, 1, i)
		does := a.vdDoes(set, i)
		ds := style{fg: th.Muted.fg, bg: st.bg}
		if does != "—" {
			ds.fg = st.fg
		}
		f.text(x+2, y, does, ds, w-x-2)
	}
}

// drawFaderBank is the faders' window: eight standing up, and under them
// what each moves.
func (a *App) drawFaderBank(f *frame, w, h int) {
	th, v := a.th, &a.vd
	a.vdHeader(f, w)
	set := glicol.Parse(a.ed.Text())
	const top = 3
	fw := (w - 1) / vdFaders
	rows := min(12, h-top-vdFaders-4) // the faders' height: the list under them comes first
	if fw < 4 || rows < 4 {
		a.drawFaderRows(f, w, h, set, top)
		return
	}
	for i := 0; i < vdFaders; i++ {
		x := 1 + i*fw + fw/2 - 1 // the fader's column
		val := v.faders[i]
		knob := (rows - 1) - (val*(rows-1)+63)/127 // its row from the top
		on := vdPads+i == v.sel && a.tp.focus
		for r := 0; r < rows; r++ {
			switch {
			case r == knob:
				f.put(x, top+r, '●', style{fg: th.Pane.fg, bg: th.Base.bg, bold: true})
			case r > knob:
				f.put(x, top+r, '┃', style{fg: th.Pane.fg, bg: th.Base.bg, bold: true})
			default:
				f.put(x, top+r, '│', style{fg: th.Muted.fg, bg: th.Base.bg})
			}
		}
		f.text(x-1, top+rows, fmt.Sprintf("%3d", val), style{fg: th.Pane.fg, bg: th.Base.bg}, 3)
		num := style{fg: th.Text.fg, bg: th.Base.bg, bold: true}
		if on {
			num = style{fg: th.Pane.fg, bg: th.Base.bg, bold: true, rev: true}
		}
		f.text(x-1, top+rows+1, fmt.Sprintf(" %d ", i+1), num, 3)
		a.vdFaderColumn(i, 1+i*fw, fw, x, top, rows)
	}
	y := top + rows + 3
	for i := 0; i < vdFaders && y < h; i++ {
		does := a.vdDoes(set, vdPads+i)
		st := style{fg: th.Muted.fg, bg: th.Base.bg}
		if does != "—" {
			st.fg = th.Text.fg
		}
		if vdPads+i == v.sel && a.tp.focus {
			st = th.CursorRow
			f.fill(0, y, w, 1, st)
		}
		f.text(1, y, fmt.Sprintf("%d  %s", i+1, does), st, w-1)
		a.vdFaderPick(y, w, i)
		y++
	}
	if y+1 < h {
		f.text(0, y+1, " ←→ choose · ↑↓ move · Enter what it moves", th.Muted, w)
	}
}

// drawFaderRows is the faders lying down from row y0: the small device's,
// and a fader window's too small for them to stand.
func (a *App) drawFaderRows(f *frame, w, h int, set *glicol.Set, y0 int) {
	th, v := a.th, &a.vd
	const cells = 10
	for i := 0; i < vdFaders; i++ {
		y := y0 + i
		if y >= h {
			return
		}
		st := style{fg: th.Text.fg, bg: th.Base.bg}
		if vdPads+i == v.sel && a.tp.focus {
			st = th.CursorRow
			f.fill(0, y, w, 1, st)
		}
		x := f.text(1, y, fmt.Sprintf("%d", i+1), st, w-1)
		a.vdFaderHit(y, w, i, x+1, cells)
		bar := v.faders[i]
		full := (bar*cells + 63) / 127
		// a slider: the filled part bold in the pane's colour, the rest a muted line
		x = f.text(x+1, y, strings.Repeat("━", full), style{fg: th.Pane.fg, bg: st.bg, bold: true}, w-x-1)
		x = f.text(x, y, strings.Repeat("─", cells-full), style{fg: th.Muted.fg, bg: st.bg}, w-x)
		x = f.text(x, y, fmt.Sprintf(" %3d", bar), style{fg: th.Pane.fg, bg: st.bg}, w-x)
		does := a.vdDoes(set, vdPads+i)
		ds := style{fg: th.Muted.fg, bg: st.bg}
		if does != "—" {
			ds.fg = st.fg
		}
		f.text(x+2, y, does, ds, w-x-2)
	}
}

// drawDeviceAll is the three together: the small device.
func (a *App) drawDeviceAll(f *frame, w, h int) {
	th := a.th
	head := style{fg: th.Pane.fg, bg: th.Base.bg, bold: true}
	a.vdHeader(f, w)
	set := glicol.Parse(a.ed.Text())
	a.drawKeyRows(f, w, h, 3)
	if 5 < h {
		f.text(0, 5, a.vdRange(), th.Muted, w)
	}
	if 7 < h {
		f.text(0, 7, "PADS", head, w)
	}
	a.drawPadRows(f, w, h, set, 8)
	if 17 < h {
		f.text(0, 17, "FADERS", head, w)
	}
	a.drawFaderRows(f, w, h, set, 18)
}
