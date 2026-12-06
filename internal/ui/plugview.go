package ui

import (
	"strings"

	"github.com/susynth/susynth/internal/plugin"
)

// A plug-in's panel: its controls with sliders, favourites first, or its
// presets (s). The pane beside the code shows it, and so does a plug-in's
// own window (w on the Plug-ins page): `susynth view plugin:NAME`.

// plugViewPrefix starts the page name of a plug-in's window.
const plugViewPrefix = "plugin:"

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
			q, _ := a.askWords(st.ask.plug, st.ask.ctl)
			label := "▸ " + q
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
			a.setTyped(st.ask.plug, st.ask.ctl, string(st.typing))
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
			if c, ask := a.plugEnter(); ask && a.plugs.Status(a.ps.plug) == plugin.Ready {
				_, now := a.askWords(a.ps.plug, c)
				st.ask = &plugAsk{a.ps.plug, c}
				st.typing = []rune(now)
			}
			return
		}
		a.plugPanelKey(k)
	})
}
