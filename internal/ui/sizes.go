package ui

import mint "github.com/CurtisD4q/min-kit"

// Tracks, the piano roll, the Mixer and the log each have four layouts
// (Mint's: full, narrow, short and tiny, see mint.SizeOf), chosen by the
// room they are given and nothing else, so a tool looks the same beside
// the code, on its own page and in a window of its own. Each tool has its
// own idea of narrow and short: the columns and rows its full layout
// needs.

// The columns and rows under which each tool leaves its full layout.
const (
	tracksNarrowW, tracksShortH = 30, 9
	rollNarrowW, rollShortH     = 36, 9
	logNarrowW, logShortH       = 36, 6

	// The Mixer's are mixerLayout's: the full desk, the slim desk it
	// narrows to, and the least a row a strip needs before it is a line.
	mixerFullW, mixerFullH = 100, 17
	mixerSlimW, mixerSlimH = 24, 12
	mixerPanelW            = 40 // under this the slim desk has no room for the master's controls
	mixerRowsW             = 50
)

// place is somewhere a tool is drawn: the pane beside the code, the
// tool's own page, or a window. What differs between them is here, and
// is handed to the tool when it is drawn, so a tool never asks which page
// the main window is on or whether a window is open, and each place
// scrolls on its own. (The Mixer's and the plug-ins' places are a
// pageState each, swapped in by withState.)
type place struct {
	keys   bool // the place has the tool's keys, so its chosen row is marked
	spread bool // the tool has the width to itself, and may spread to fill it
	top    int  // the first row shown when they do not all fit
}

// withState runs fn with ps in place of the page's own state: the pane
// beside the code and each window keep their own cursor, scroll and
// layout, and the pages' drawing and keys serve them all.
func (a *App) withState(ps *pageState, fn func()) {
	a.ps, *ps = *ps, a.ps
	defer func() { a.ps, *ps = *ps, a.ps }()
	fn()
}

// cutRunes is s cut to at most n letters, never inside one.
func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:max(0, n)])
	}
	return s
}

// emptyNote writes the lines said when a tool has nothing to show, from
// the third row where there is room and the first where there is not.
func (a *App) emptyNote(f *frame, x, y, w, h int, lines ...string) {
	row := 2
	if h < len(lines)+2 {
		row = 1
	}
	for _, l := range lines {
		if row > h {
			return
		}
		f.text(x, y+row, l, a.th.Muted, w)
		row++
	}
}

// copyPaint copies a drawing made on Mint's canvas into a frame, its
// top left at x, y: a cell with its own ink keeps its colours, and one in
// a role takes the theme's style for it. It is how a tool that draws on
// Mint's canvas reaches a window, which is sent a frame's cells.
func (a *App) copyPaint(f *frame, p *mint.Paint, x, y int) {
	th := a.th
	w, h := p.Size()
	for yy := 0; yy < h; yy++ {
		for xx := 0; xx < w; xx++ {
			r, k, role, inked := p.CellInk(xx, yy)
			if r == 0 || (r == ' ' && !inked) {
				continue
			}
			s := th.Text
			switch {
			case inked:
				s = style{fg: colourBack(k.Fg), bg: colourBack(k.Bg), bold: k.Bold, dim: k.Dim, rev: k.Reverse}
			case role == mint.RoleMuted:
				s = th.Muted
			case role == mint.RoleError:
				s = style{fg: th.ErrRow.fg, bg: th.Base.bg, bold: true}
			case role == mint.RoleWarn:
				s = th.Pending
			case role == mint.RoleAdded:
				s = th.GutterOK
			case role == mint.RoleAccent:
				s = th.Pane
			}
			f.put(x+xx, y+yy, r, s)
		}
	}
}

// colourBack is one of Mint's colours as a style's: an xterm number, an
// exact colour, or -1 for none.
func colourBack(c mint.Colour) int32 {
	switch {
	case c == 0:
		return -1
	case c&rgbBit != 0:
		return rgbBit | int32(c&0xffffff)
	}
	return int32(c) - 1
}
