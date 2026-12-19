package mint

import (
	"strings"

	"github.com/CurtisD4q/min-kit/term"
)

// A floating pane.
//
// A screen can have one pane floating over it: a box with a title, holding
// rows like any other pane (or a Draw of its own), that stays open while
// the person works on the screen underneath. Nothing is dimmed and nothing
// waits for it, which is what makes it a pane and not a dialog.
//
// Tab reaches it like any pane; with the focus on it, its rows take the
// keys, Esc closes it, Alt+arrows move it and Alt+Shift+arrows resize it.
// With the mouse, its top edge drags it and its bottom edge resizes it.
//
// OpenFloat keeps to one: opening another replaces the one that is open.
// StackFloat opens one over it instead; the newest is on top and has the
// keys, and closing it gives them back to the one beneath.
//
// A drawer is a floating pane held to the right edge, the height of the
// page: for the details of the row a person is on, say. It cannot be moved
// and only its width changes. Esc closes it like any float.

// floatState is the floating pane and where it is.
type floatState struct {
	pane      *Pane
	top, left int // of its top-left corner, in screen cells; 0 until first drawn
	h, w      int // its size, with the border
	wantW     int
	wantH     int
	placed    bool
	onClose   func()
	drawer    bool        // held to the right edge, the page's height
	under     *floatState // the float this one was opened over, if any
}

const (
	floatMinW = 24
	floatMinH = 5
)

// OpenFloat opens p as a pane floating over the screen, about width cells
// by height rows with its border (0 for either picks a size from the
// screen's). It takes the focus. A float already open is closed first.
func (s *Screen) OpenFloat(p *Pane, width, height int) {
	if s == nil || p == nil {
		return
	}
	for s.float != nil {
		s.CloseFloat()
	}
	s.float = &floatState{pane: p, wantW: width, wantH: height}
	s.focus = s.floatIndex()
}

// StackFloat opens p floating over the screen and over any float already
// open, which stays where it is underneath, without the keys, until p is
// closed. At most floatStackMax are kept: past that the oldest is closed.
func (s *Screen) StackFloat(p *Pane, width, height int) {
	if s == nil || p == nil {
		return
	}
	f := &floatState{pane: p, wantW: width, wantH: height, under: s.float}
	n, last := 1, f
	for at := f.under; at != nil; at = at.under {
		n++
		if n > floatStackMax {
			last.under = nil
			if at.onClose != nil {
				protect(at.onClose)
			}
			break
		}
		last = at
	}
	s.float = f
	s.focus = s.floatIndex()
}

const floatStackMax = 4

// OpenDrawer opens p as a drawer: over the right edge of the page, its
// whole height, about width cells wide (0 picks two fifths of the page).
// It takes the focus, and replaces any float that is open.
func (s *Screen) OpenDrawer(p *Pane, width int) {
	if s == nil || p == nil {
		return
	}
	for s.float != nil {
		s.CloseFloat()
	}
	s.float = &floatState{pane: p, wantW: width, drawer: true}
	s.focus = s.floatIndex()
}

// CloseFloat closes the floating pane, if one is open.
func (s *Screen) CloseFloat() {
	if s == nil || s.float == nil {
		return
	}
	wasOn := s.focus == s.floatIndex()
	f := s.float
	s.float = f.under // the one it was opened over, if any, is on top again
	if s.float != nil {
		if wasOn {
			s.focus = s.floatIndex()
		}
	} else if wasOn || s.focus >= s.focusCount() {
		s.focus = 0
	}
	if f.onClose != nil {
		protect(f.onClose)
	}
}

// Floating reports the pane floating over the screen, or nil.
func (s *Screen) Floating() *Pane {
	if s == nil || s.float == nil {
		return nil
	}
	return s.float.pane
}

// Float opens p floating over the screen the key came from (see
// Screen.OpenFloat).
func (c *Ctx) Float(p *Pane, width, height int) {
	c.nav.op, c.nav.float, c.nav.fw, c.nav.fh, c.nav.fkind = "float", p, width, height, ""
}

// FloatOver opens p floating over the screen and over any float already
// open (see Screen.StackFloat).
func (c *Ctx) FloatOver(p *Pane, width, height int) {
	c.nav.op, c.nav.float, c.nav.fw, c.nav.fh, c.nav.fkind = "float", p, width, height, "stack"
}

// Drawer opens p as a drawer over the right edge of the screen the key
// came from (see Screen.OpenDrawer).
func (c *Ctx) Drawer(p *Pane, width int) {
	c.nav.op, c.nav.float, c.nav.fw, c.nav.fh, c.nav.fkind = "float", p, width, 0, "drawer"
}

// dockIndex is the focus number of the docked bar, or -1.
func (s *Screen) dockIndex() int {
	if len(s.Dock) == 0 {
		return -1
	}
	return s.paneCount()
}

// floatIndex is the focus number of the floating pane, or -1. It comes
// after the panes and the dock.
func (s *Screen) floatIndex() int {
	if s.float == nil {
		return -1
	}
	n := s.paneCount()
	if len(s.Dock) > 0 {
		n++
	}
	return n
}

func (s *Screen) floatUI() *uiState { return paneUI(s.float.pane) }

// paneUI is a floating pane's own state, made on first use.
func paneUI(p *Pane) *uiState {
	if p.ui == nil {
		p.ui = &uiState{row: 1, lastGood: map[string]any{}, collapsed: map[string]bool{}}
	}
	if p.ui.collapsed == nil {
		p.ui.collapsed = map[string]bool{}
	}
	if p.ui.lastGood == nil {
		p.ui.lastGood = map[string]any{}
	}
	return p.ui
}

// place fits the float inside the content area: rows top..bottom, columns
// left..right. The first time, it goes to the right, a little down.
func (f *floatState) place(top, bottom, left, right int) {
	areaH, areaW := bottom-top+1, right-left+1
	if f.drawer {
		if !f.placed {
			f.w = f.wantW
			if f.w <= 0 {
				f.w = max(floatMinW, areaW*2/5)
			}
			f.placed = true
		}
		f.w = clampInt(f.w, min(floatMinW, areaW), areaW)
		f.h, f.top, f.left = areaH, top, right-f.w+1
		return
	}
	if !f.placed {
		f.w, f.h = f.wantW, f.wantH
		if f.w <= 0 {
			f.w = max(floatMinW, areaW*2/5)
		}
		if f.h <= 0 {
			f.h = max(floatMinH, areaH/2)
		}
	}
	f.w = clampInt(f.w, min(floatMinW, areaW), areaW)
	f.h = clampInt(f.h, min(floatMinH, areaH), areaH)
	if !f.placed {
		f.left = right - f.w - 1
		f.top = top + 1
		if u := f.under; u != nil && u.placed {
			// Over another: down and to the left of it, so both titles show.
			f.left, f.top = u.left-4, u.top+2
		}
		f.placed = true
	}
	f.left = clampInt(f.left, left, right-f.w+1)
	f.top = clampInt(f.top, top, bottom-f.h+1)
}

// has reports whether screen cell row, col is on the float.
func (f *floatState) has(row, col int) bool {
	return f != nil && f.placed && row >= f.top && row < f.top+f.h && col >= f.left && col < f.left+f.w
}

// paintFloat draws the floating pane over what is already in cv, within
// rows top..bottom and columns left..right.
func (s *Screen) paintFloat(cv *canvas, top, bottom, left, right int, use func(*uiState), hooks rowHooks) {
	if s.float == nil || bottom-top < 2 || right-left < 8 {
		return
	}
	// The ones underneath first, oldest first, so each lies over the last.
	var stack []*floatState
	for f := s.float; f != nil; f = f.under {
		stack = append(stack, f)
	}
	for i := len(stack) - 1; i >= 0; i-- {
		s.paintOneFloat(cv, stack[i], i == 0, top, bottom, left, right, use, hooks)
	}
}

// paintOneFloat draws one float of the stack; onTop is the one with the
// keys.
func (s *Screen) paintOneFloat(cv *canvas, f *floatState, onTop bool, top, bottom, left, right int, use func(*uiState), hooks rowHooks) {
	f.place(top, bottom, left, right)
	p := f.pane
	if p.Refresh != nil {
		protect(func() { p.Refresh(p) })
	}
	focused := onTop && s.focus == s.floatIndex()
	edge := boxStyle(focused)
	l, r, t, b := f.left, f.left+f.w-1, f.top, f.top+f.h-1
	innerW, innerH := f.w-4, f.h-2
	if banded {
		// In the banded frame a float is a small page, as a dialog is: a
		// band for its title, a thin line down each side, its keys in a
		// band across the bottom, and no shadow.
		edge = bandRule()
	}
	blank := term.Reset + strings.Repeat(" ", max(0, f.w-2))
	for row := t + 1; row < b; row++ {
		cv.put(row, l, edge+look.Side+blank+edge+look.Side+term.Reset)
	}
	label := boxLabel{title: CleanLine(p.Title)}
	if p.Info != nil {
		protect(func() { label.info = CleanLine(p.Info()) })
	}
	keys := ""
	switch {
	case focused && f.drawer:
		keys = "Esc close   Alt+←→ width"
	case focused:
		keys = "Esc close   Alt+arrows move"
	}
	if banded {
		paintBand(cv, t, l, r, label, focused)
		paintKeysBand(cv, b, l, r, keys)
	} else {
		paintBoxEdge(cv, t, l, r, label, focused, true)
		paintFloatBottom(cv, b, l, r, keys, focused)
		if !f.drawer {
			paintShadow(cv, bottom, right, t, b, l, r)
		}
	}
	if innerW < 1 || innerH < 1 {
		return
	}
	in := cv.view(l+1, f.w-2)
	if p.Draw != nil {
		s.paintCustom(in.view(2, innerW), p.Draw, t+1, innerH, innerW, focused)
		return
	}
	st := paneUI(p)
	if onTop {
		use(st)
	}
	st.x0 = cv.absCol(l+1) - 1
	st.page = innerH
	preparePane(st, p.Sections, f.w-2, s.SectionSpacing, innerH)
	paintRows(in, st, st.items, region{t + 1, innerH, f.w - 2}, focused, hooks)
}

// paintFloatBottom is the float's bottom border, in the pane's own edge
// colour, with its keys set in at the right while it has the focus.
func paintFloatBottom(cv *canvas, row, left, right int, keys string, focused bool) {
	inner := right - left - 1
	if inner < 0 {
		return
	}
	edge := boxStyle(focused)
	keys = keysText(keys)
	label := ""
	if room := inner - 4; room >= 6 && keys != "" {
		label = " " + Truncate(keys, room) + " "
	}
	fill := inner
	if label != "" {
		fill = inner - 1 - VLen(label)
	}
	var b strings.Builder
	b.WriteString(edge + look.BottomLeft + strings.Repeat(look.Edge, max(0, fill)) + term.Reset)
	if label != "" {
		b.WriteString(C.Muted + label + term.Reset + edge + look.Edge + term.Reset)
	}
	b.WriteString(edge + look.BottomRight + term.Reset)
	cv.put(row, left, b.String())
}

// floatKey gives the focused float the keys that are its own: Esc closes
// it, Alt+arrows move it, Alt+Shift+arrows resize it. It reports whether
// it took the key.
func (ss *screenSession) floatKey(k *term.Key) bool {
	s := ss.screen
	f := s.float
	if f == nil || k == nil || k.Mouse != nil || s.focus != s.floatIndex() || ss.st.editing != nil || ss.st.filtering {
		return false
	}
	if k.Name == "esc" && k.Special {
		s.CloseFloat()
		ss.st = s.uiAt(s.focus)
		return true
	}
	if !k.Alt || !k.Special {
		return false
	}
	dr, dc := 0, 0
	switch k.Name {
	case "up":
		dr = -1
	case "down":
		dr = 1
	case "left":
		dc = -2
	case "right":
		dc = 2
	default:
		return false
	}
	if f.drawer {
		// Held to the edge: left and right make it wider and narrower.
		f.w = max(floatMinW, f.w-dc)
		return true
	}
	if k.Shift {
		f.h, f.w = max(floatMinH, f.h+dr), max(floatMinW, f.w+dc)
	} else {
		f.top, f.left = f.top+dr, f.left+dc
	}
	return true
}
