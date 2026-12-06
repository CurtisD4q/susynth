package ui

import (
	"fmt"
	"strings"

	"github.com/susynth/susynth/internal/plugin"
)

// A plug-in's panel: its controls with sliders, favourites first, or its
// presets (s). The pane beside the code shows it, and so does a plug-in's
// own window (w on the Plug-ins page): `susynth view plugin:NAME`.

// plugViewPrefix starts the page name of a plug-in's window.
const plugViewPrefix = "plugin:"

// drawPlugPanel draws plug-in a.ps.plug's controls, or its presets, in
// rows y0 to y0+h-1 of f, w wide. focus shows the cursor.
func (a *App) drawPlugPanel(f *frame, y0, w, h int, focus bool) {
	th := a.th
	name := a.ps.plug
	line := func(y int, s string, st style) { f.text(0, y0+y, s, st, w) }
	a.wantPlug(name)
	switch st := a.plugs.Status(name); {
	case st == plugin.Pending:
		line(1, "loading…", th.Muted)
		return
	case st == plugin.Failed:
		line(1, "would not load: "+fmt.Sprint(a.plugs.Err(name)), th.Muted)
		return
	}
	list := func(n int, row func(i, y int, bg int32)) {
		a.ps.sel = max(0, min(a.ps.sel, n-1))
		a.ps.top = trackWindow(a.ps.top, a.ps.sel, n, h)
		for r := 0; r < h && a.ps.top+r < n; r++ {
			i, y := a.ps.top+r, y0+r
			bg := th.Base.bg
			if i == a.ps.sel && focus {
				bg = th.CursorRow.bg
				f.fill(0, y, w, 1, th.CursorRow)
			}
			row(i, y, bg)
		}
	}
	if a.ps.presets {
		ps, ok := a.plugPresets()
		switch {
		case !ok:
			line(0, "listing its presets…", th.Muted)
		case len(ps) == 0:
			line(0, "it lists no presets: shape its sound on the controls (s)", th.Muted)
		}
		list(len(ps), func(i, y int, bg int32) {
			f.text(0, y, ps[i].Name, style{fg: th.Text.fg, bg: bg}, w)
		})
		return
	}
	cs := a.plugControls()
	if len(cs) == 0 {
		line(0, "it has no controls", th.Muted)
		return
	}
	sw := max(6, min(24, w/3)) // the slider
	const vw = 8               // the value
	nw := max(4, w-sw-vw-2)    // the name
	list(len(cs), func(i, y int, bg int32) {
		c := cs[i]
		v, set := a.controlValue(name, c)
		label := c.Name
		ls := style{fg: th.Text.fg, bg: bg}
		if a.isFav(name, c.Name) {
			label = "★ " + label
			ls.bold = true
		}
		f.text(0, y, label, ls, nw)
		ss := style{fg: th.Muted.fg, bg: bg}
		if set {
			ss = style{fg: th.Pane.fg, bg: bg} // the set has changed this one
		}
		f.text(nw+1, y, slider(v, c.Min, c.Max, sw), ss, sw)
		val := num(v)
		if cc := a.learnt("plugin:" + name + "\x1f" + c.Name); cc != "" {
			val = cc
		}
		vs := []rune(val)
		if len(vs) > vw {
			vs = vs[:vw]
		}
		f.text(w-len(vs), y, string(vs), style{fg: ss.fg, bg: bg, bold: set}, vw)
	})
}

// plugPanelKey is a key on a plug-in's panel, other than Enter (which
// asks for a value where the panel is) and going back. It reports
// whether it took the key.
func (a *App) plugPanelKey(k key) bool {
	isRune := func(r rune) bool { return k.kind == kRune && !k.alt && k.r == r }
	name := a.ps.plug
	if isRune('s') {
		a.ps.presets, a.ps.sel, a.ps.top = !a.ps.presets, 0, 0
		return true
	}
	if a.ps.presets {
		ps, _ := a.plugPresets()
		switch {
		case k.kind == kUp, k.kind == kDown, k.kind == kPgUp, k.kind == kPgDn, k.kind == kHome, k.kind == kEnd:
			a.ps.sel = moveSel(a.ps.sel, len(ps), k)
		case isRune('p'):
			if p, ok := a.selectedPreset(); ok {
				a.plugs.Preset(name, p.Name)
				a.plugTouched, a.dirty = true, true
				a.auditionPlug(name)
			}
		case isRune('i'), k.kind == kEnter:
			a.insertPreset()
		default:
			return false
		}
		return true
	}
	cs := a.plugControls()
	switch {
	case k.kind == kUp, k.kind == kDown, k.kind == kPgUp, k.kind == kPgDn, k.kind == kHome, k.kind == kEnd:
		a.ps.sel = moveSel(a.ps.sel, len(cs), k)
		return true
	case isRune('p'):
		a.auditionPlug(name)
		return true
	}
	if a.ps.sel >= 0 && a.ps.sel < len(cs) {
		return a.controlKey(name, cs[a.ps.sel], k)
	}
	return false
}

// plugPanelHints is the key line of a plug-in's panel.
func plugPanelHints(presets bool, back string) string {
	if presets {
		return "↑↓ select  p play  ⏎ insert  s controls  " + back
	}
	return "←→ change  ⏎ type  f fav  i insert  s presets  " + back
}

// openPlugView opens plug-in name's panel in a window of its own.
func (a *App) openPlugView(name string) {
	a.openView(viewPage{plugViewPrefix + name, name})
}

// ---- in a window -------------------------------------------------------------

// plugViewState is a plug-in window's own place, and what is being typed
// in it.
type plugViewState struct {
	ps     pageState
	typing []rune // a value being typed for the control under the cursor
	ask    *plugAsk
}

func (a *App) withPlugView(st *plugViewState, fn func()) {
	a.ps, st.ps = st.ps, a.ps
	defer func() { a.ps, st.ps = st.ps, a.ps }()
	fn()
}

// drawPlugView is a plug-in's window: what plays it and how loud, then
// its panel, and the value being typed on the last row.
func (a *App) drawPlugView(f *frame, st *plugViewState, w, h int, m *viewMsg) {
	th := a.th
	a.withPlugView(st, func() {
		name := a.ps.plug
		v := a.eng.Snapshot()
		x, played := 0, false
		for _, t := range v.Tracks {
			if strings.EqualFold(t.Plugin, name) && x < w-12 {
				x = f.text(x, 1, ":"+t.Name, th.Text, w-x) + 1
				trackMeter(a, f, x, 1, min(10, w-x), t.Meter)
				x += 12
				played = true
			}
		}
		if !played {
			f.text(0, 1, "no loop plays it now", th.Muted, w)
		}
		rows := h - 2
		if st.typing != nil {
			rows--
		}
		a.drawPlugPanel(f, 3, w, rows, true)
		m.Info = map[bool]string{true: "presets", false: "controls"}[a.ps.presets]
		m.Hints = plugPanelHints(a.ps.presets, "q close")
		if st.typing != nil && st.ask != nil {
			y := h
			f.fill(0, y, w, 1, th.CursorRow)
			label := fmt.Sprintf("▸ %s (%s to %s): ", st.ask.ctl.Name, num(st.ask.ctl.Min), num(st.ask.ctl.Max))
			x := f.text(0, y, label, style{fg: th.Pane.fg, bg: th.CursorRow.bg, bold: true}, w)
			f.text(x, y, string(st.typing)+"▏", style{fg: th.Toast.fg, bg: th.CursorRow.bg, bold: true}, w-x)
			m.Hints = "type a number, or 50%  ⏎ set it  Esc cancel"
		}
	})
}

// plugViewKey is a key pressed in a plug-in's window.
func (a *App) plugViewKey(st *plugViewState, k key) {
	if st.typing != nil {
		switch {
		case k.kind == kEsc:
			st.typing, st.ask = nil, nil
		case k.kind == kBackspace:
			if n := len(st.typing); n > 0 {
				st.typing = st.typing[:n-1]
			}
		case k.kind == kEnter:
			if v, ok := parseControl(string(st.typing), st.ask.ctl); ok {
				a.setControl(st.ask.plug, st.ask.ctl, v)
			} else {
				a.say(fmt.Sprintf("%q is not a number", string(st.typing)), true)
			}
			st.typing, st.ask = nil, nil
		case k.kind == kRune && !k.alt && !k.ctrl:
			st.typing = append(st.typing, k.r)
		}
		return
	}
	if k.kind == kEsc {
		return
	}
	a.withPlugView(st, func() {
		if k.kind == kEnter && !a.ps.presets {
			cs := a.plugControls()
			if a.ps.sel >= 0 && a.ps.sel < len(cs) && a.plugs.Status(a.ps.plug) == plugin.Ready {
				v, _ := a.controlValue(a.ps.plug, cs[a.ps.sel])
				st.ask = &plugAsk{a.ps.plug, cs[a.ps.sel]}
				st.typing = []rune(num(v))
			}
			return
		}
		a.plugPanelKey(k)
	})
}
