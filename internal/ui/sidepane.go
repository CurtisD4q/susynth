package ui

import (
	"fmt"
	"strings"
)

// The pane beside the code on the Play page shows one tool at a time:
// Tracks, the piano roll, the Mixer, the log, Sounds or Plug-ins. Alt+r
// then a number chooses one (the first four are numbered as Alt+v's
// windows), and Alt+r then + or - steps through them. Alt+c gives the
// pane the keys, for the tools that take them, and Esc gives them back.
//
// The Mixer, Sounds and Plug-ins keep their own place in the pane
// (sideps), apart from their pages: the pane is drawn and given keys with
// sideps swapped in as the page state, so the pages' own code serves both.

// sideTool is one tool the pane can show.
type sideTool struct {
	side  sidePane
	title string
	keys  bool // Alt+c gives it the keys
}

// sideTools are the tools in the order of Alt+r's numbers.
var sideTools = []sideTool{
	{sideTracks, "Tracks", true},
	{sideRoll, "Piano roll", false},
	{sideMixer, "Mixer", true},
	{sideLog, "Log", false},
	{sideSounds, "Sounds", true},
	{sidePlugins, "Plug-ins", true},
	{sideArrange, "Arrangement", true},
	{sideAutomation, "Automation", true},
	{sideDevice, "MIDI device", true},
	{sideChain, "Chain", true},
	{sideSong, "Song", true},
	{sideSample, "Samples", true},
}

// toolKey is the key after Alt+r that shows tool i: its number, and a
// letter for those after the ninth (c the chain panel, s the song's, w
// the samples' waves).
func toolKey(i int) string {
	if i < 9 {
		return fmt.Sprint(i + 1)
	}
	return map[sidePane]string{sideChain: "c", sideSong: "s", sideSample: "w"}[sideTools[i].side]
}

func toolOf(s sidePane) (int, sideTool) {
	for i, t := range sideTools {
		if t.side == s {
			return i, t
		}
	}
	return 0, sideTools[0]
}

// sideChoices is "0 code only · 1 Tracks · 2 Piano roll · …", what Alt+r
// takes.
func sideChoices() string {
	var b strings.Builder
	b.WriteString("0 code only · ")
	for i, t := range sideTools {
		if i > 0 {
			b.WriteString(" · ")
		}
		fmt.Fprintf(&b, "%s %s", toolKey(i), t.title)
	}
	return b.String()
}

// chooseSide is Alt+r: the next key says what the pane shows.
func (a *App) chooseSide() {
	if a.page != pagePlay {
		a.gotoPage(pagePlay)
	}
	a.awaiting, a.awaitBuf = "side", ""
	items := make([]keyChoice, 0, len(sideTools)+1)
	for i, t := range sideTools {
		items = append(items, keyChoice{key: toolKey(i), label: t.title, now: a.side == t.side && !a.cfg.CodeOnly})
	}
	items = append(items, keyChoice{key: "0", label: "Code only", now: a.cfg.CodeOnly})
	a.openKeyMenu("Beside the code", "its number shows it · + - next, previous · Esc cancels", items,
		"right-hand pane: "+sideChoices()+" · + - next / previous · Esc cancels")
}

// sideKey is the key after Alt+r: a tool's number, or + or - to step.
func (a *App) sideKey(k key) {
	a.awaiting, a.awaitBuf = "", ""
	a.closeKeyMenu()
	// + and - step through the tools and then the code alone
	i, _ := toolOf(a.side)
	n := len(sideTools)
	if a.cfg.CodeOnly {
		i = n
	}
	step := func(to int) {
		if to == n {
			a.setCodeOnly(true)
			return
		}
		a.showSide(sideTools[to].side)
	}
	switch {
	case k.kind == kRune && k.r == '0':
		a.setCodeOnly(true)
	case k.kind == kRune && k.r >= '1' && int(k.r-'1') < min(n, 9):
		a.showSide(sideTools[k.r-'1'].side)
	case k.kind == kRune && (k.r == 'c' || k.r == 's' || k.r == 'w'):
		a.showSide(map[rune]sidePane{'c': sideChain, 's': sideSong, 'w': sideSample}[k.r])
	case k.kind == kRune && (k.r == '+' || k.r == '='):
		step((i + 1) % (n + 1))
	case k.kind == kRune && (k.r == '-' || k.r == '_'):
		step((i + n) % (n + 1))
	case k.kind != kEsc:
		a.say("the pane is unchanged: Alt+r then "+sideChoices()+", or + -", false)
	}
}

// setCodeOnly leaves the pane off the Play page, so the code has the whole
// width, or brings it back. The choice is kept between runs.
func (a *App) setCodeOnly(on bool) {
	if a.cfg.CodeOnly == on {
		if on {
			a.say("code only · Alt+r 1-9 brings a tool back", false)
		}
		return
	}
	a.cfg.CodeOnly, a.tp.focus = on, false
	a.saveConfig()
	if on {
		a.say("code only · Alt+r 1-9 brings a tool back", false)
	}
}

// showSide puts tool s in the pane. The keys go back to the editor.
func (a *App) showSide(s sidePane) {
	a.setCodeOnly(false)
	a.side, a.tp.focus = s, false
	i, t := toolOf(s)
	if s == sideLog {
		a.logOff = 0
	}
	how := ""
	switch {
	case t.keys:
		how = " — Alt+c gives it the keys"
	case s == sideLog:
		how = " — Alt+↑↓ scrolls"
	}
	a.say(fmt.Sprintf("%s %s%s · Alt+r + - steps on", toolKey(i), t.title, how), false)
}

// withSide runs fn with the pane's own page state in place of the page's.
func (a *App) withSide(fn func()) { a.withState(&a.sideps, fn) }

// focusSide is Alt+c on a tool other than Tracks: it takes the keys.
func (a *App) focusSide() {
	_, t := toolOf(a.side)
	a.tp.focus = true
	a.say(strings.ToLower(t.title)+" has the keys · Esc gives them back to the editor", false)
}

// sideToolKey is a key while the Mixer, Sounds or Plug-ins in the pane
// have the keys.
func (a *App) sideToolKey(k key) {
	switch a.side { // these read and write the code, and keep their own place
	case sideArrange:
		a.arrangeKey(k)
		return
	case sideAutomation:
		a.autoKey(k)
		return
	case sideDevice:
		a.deviceKey(k)
		return
	case sideChain:
		a.chainKey(k)
		return
	case sideSong:
		a.songKey(k)
		return
	case sideSample:
		a.sampleKey(k)
		return
	}
	switch {
	case k.kind == kEsc:
		a.tp.focus = false
		a.say("keys back to the editor", false)
		return
	case k.kind == kCtrl:
		a.ctrlKey(k.r) // run, stop, play, record, save, quit…
		return
	}
	a.withSide(func() {
		switch a.side {
		case sideMixer:
			a.mixerKey(k)
		case sideSounds:
			a.soundsKey(k)
		case sidePlugins:
			a.sidePlugKey(k)
		}
	})
}

// sideHints is the key line while the pane has the keys.
func (a *App) sideHints() string {
	switch a.side {
	case sideArrange:
		return arrangeHints
	case sideChain:
		return a.w(chainHints)
	case sideSong:
		return songHints
	case sideSample:
		return sampleHints
	case sideAutomation:
		return autoHints
	case sideDevice:
		return vdHints
	case sideMixer:
		return "arrows  u mute  s solo  , . filter  0 unity  k g mixes  Tab master  Esc back"
	case sideSounds:
		return "↑↓ select  ⏎ preview  ←→ fold  i insert  Esc back"
	case sidePlugins:
		if a.sideps.plug != "" {
			return plugPanelHints(a.sideps.presets, "⌫ back  Esc editor")
		}
		return "↑↓ select  ⏎ controls  w window  p play  Esc back"
	}
	if a.tp.steps {
		return stepHints
	}
	return tracksHints
}

// ---- Sounds in the pane ----------------------------------------------------

func (a *App) drawSideSounds(f *frame, w, h int) {
	th := a.th
	rows := a.soundRows()
	if len(rows) == 0 {
		return
	}
	a.ps.sel = max(0, min(a.ps.sel, len(rows)-1))
	vis := h - 1
	a.ps.top = trackWindow(a.ps.top, a.ps.sel, len(rows), vis)
	for r := 0; r < vis && a.ps.top+r < len(rows); r++ {
		i, y := a.ps.top+r, 1+r
		a.listHit(0, y, w, i, func(i int) { a.ps.sel = i }, a.soundsKey)
		row := rows[i]
		sel := i == a.ps.sel && a.tp.focus
		bg := th.Base.bg
		if sel {
			bg = th.CursorRow.bg
			f.fill(0, y, w, 1, th.CursorRow)
		}
		if row.header {
			fold := "▾"
			if a.ps.closed[row.group] {
				fold = "▸"
			}
			x := f.text(0, y, fold+" "+row.group, style{fg: th.Pane.fg, bg: bg, bold: true}, w)
			if row.count > 0 {
				f.text(x+1, y, fmt.Sprint(row.count), style{fg: th.Muted.fg, bg: bg}, w-x-1)
			}
			continue
		}
		x := f.text(2, y, row.item.name, style{fg: th.Text.fg, bg: bg}, min(w-2, 18))
		f.text(max(x+1, 21), y, row.item.desc, style{fg: th.Muted.fg, bg: bg}, w-max(x+1, 21))
	}
}

// soundsKey is a key on the Sounds list: the page's, and the pane's.
func (a *App) soundsKey(k key) {
	armed := a.ps.armed
	a.ps.armed = ""
	isRune := func(r rune) bool { return k.kind == kRune && !k.alt && k.r == r }
	rows := a.soundRows()
	if len(rows) == 0 {
		return
	}
	a.ps.sel = moveSel(a.ps.sel, len(rows), k)
	row := rows[a.ps.sel]
	if row.header {
		open := !a.ps.closed[row.group]
		switch {
		case k.kind == kEnter || isRune(' '):
			a.toggleGroup(row.group, !open)
		case k.kind == kRight:
			a.toggleGroup(row.group, true)
		case k.kind == kLeft:
			a.toggleGroup(row.group, false)
		}
		return
	}
	switch {
	case k.kind == kLeft: // fold the group and land on its header
		a.toggleGroup(row.group, false)
		for i, r := range a.soundRows() {
			if r.header && r.group == row.group {
				a.ps.sel = i
			}
		}
	case k.kind == kEnter || isRune(' ') || isRune('i'):
		a.insertExample(row.item)
	case isRune('x'):
		a.deletePreset(row.item, armed)
	}
}

// ---- Plug-ins in the pane --------------------------------------------------
//
// The pane lists the plug-ins the set plays, and one's controls. The
// Plug-ins page (Alt+m) has the rest: every installed plug-in, presets,
// searching.

func (a *App) drawSidePlugins(f *frame, w, h int) {
	th := a.th
	line := func(y int, s string, st style) { f.text(0, y, s, st, w) }
	if a.plugs == nil {
		why := a.plugWhy
		if why == "" {
			why = "plug-ins have not been started"
		}
		line(2, "plug-ins cannot run here:", th.Muted)
		line(2, why, th.Muted)
		return
	}
	vis := h - 2
	list := func(n int, row func(i, y int, bg int32)) {
		a.ps.sel = max(0, min(a.ps.sel, n-1))
		a.ps.top = trackWindow(a.ps.top, a.ps.sel, n, vis)
		for r := 0; r < vis && a.ps.top+r < n; r++ {
			i, y := a.ps.top+r, 2+r
			a.listHit(0, y, w, i, func(i int) { a.ps.sel = i }, a.sidePlugKey)
			bg := th.Base.bg
			if i == a.ps.sel && a.tp.focus {
				bg = th.CursorRow.bg
				f.fill(0, y, w, 1, th.CursorRow)
			}
			row(i, y, bg)
		}
	}
	if a.ps.plug == "" {
		ps := a.plugSetRows()
		if len(ps) == 0 {
			line(1, "the set plays no plug-ins", th.Muted)
			line(2, a.w("{//} lead plays NAME plays one;"), th.Muted)
			line(3, "Alt+m › Plug-ins lists every one installed", th.Muted)
			return
		}
		line(1, "in the set", style{fg: th.Pane.fg, bg: th.Base.bg, bold: true})
		v := a.eng.Glance()
		list(len(ps), func(i, y int, bg int32) {
			p := ps[i]
			x := f.text(0, y, p.Name, style{fg: th.Text.fg, bg: bg}, w)
			by := loopsPlaying(v, p.Name)
			if p.State != "ready" || p.Crashes > 0 || p.Late > 0 {
				by = plugStatus(p) // how it is doing, when that is news
			}
			f.text(x+2, y, by, style{fg: th.Muted.fg, bg: bg}, w-x-2)
		})
		return
	}
	if a.ps.presets {
		line(1, "Presets of "+a.ps.plug, style{fg: th.Pane.fg, bg: th.Base.bg, bold: true})
		a.drawPlugPanel(f, 2, w, h-2, a.tp.focus)
		return
	}
	a.drawPlugPanel(f, 1, w, h-1, a.tp.focus)
}

// sidePlugKey is a key on the Plug-ins pane.
func (a *App) sidePlugKey(k key) {
	isRune := func(r rune) bool { return k.kind == kRune && !k.alt && k.r == r }
	if a.plugs == nil {
		return
	}
	if a.ps.plug != "" { // one plug-in's controls, or its presets
		switch {
		case k.kind == kBackspace:
			if a.ps.presets {
				a.ps.presets, a.ps.sel, a.ps.top = false, 0, 0
			} else {
				a.ps.plug, a.ps.sel, a.ps.top = "", a.ps.plugAt, 0
			}
		case isRune('w'):
			a.openPlugView(a.ps.plug)
		case k.kind == kEnter && !a.ps.presets:
			if c, ask := a.plugEnter(); ask {
				a.askControl(a.ps.plug, c)
			}
		default:
			a.plugPanelKey(k)
		}
		return
	}
	ps := a.plugSetRows()
	a.ps.sel = moveSel(a.ps.sel, len(ps), k)
	if a.ps.sel < 0 || a.ps.sel >= len(ps) {
		return
	}
	name := ps[a.ps.sel].Name
	switch {
	case k.kind == kEnter, k.kind == kRight:
		a.ps.plugAt = a.ps.sel
		a.ps.plug, a.ps.sel, a.ps.top, a.ps.find = name, 0, 0, ""
		a.wantPlug(name)
	case isRune('w'):
		a.openPlugView(name)
	case isRune('p'):
		a.auditionPlug(name)
	}
}
