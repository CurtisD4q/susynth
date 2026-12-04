package ui

import (
	"github.com/CurtisD4q/pmin-base/clean"
)

// style is one cell's look. fg/bg are 256-colour indexes, -1 = terminal default.
type style struct {
	fg, bg int32 // an xterm colour 0-255, an exact one from rgb, or -1 for none
	bold   bool
	rev    bool
	dim    bool
}

type cell struct {
	r rune
	s style
}

// frame is an off-screen grid; only changed rows are sent to the terminal.
type frame struct {
	w, h  int
	cells []cell
}

func newFrame(w, h int, base style) *frame {
	f := &frame{w: w, h: h, cells: make([]cell, w*h)}
	for i := range f.cells {
		f.cells[i] = cell{' ', base}
	}
	return f
}

func (f *frame) put(x, y int, r rune, s style) {
	if x < 0 || y < 0 || x >= f.w || y >= f.h {
		return
	}
	if r < 0x20 || (r >= 0x7f && r < 0xa0) { // a control character would reach the terminal raw
		r = '·'
	}
	f.cells[y*f.w+x] = cell{r, s}
}

// text draws str at (x,y) clipped to maxw columns (0 = to the edge). It
// returns the x after the last drawn rune. A clipped string ends in "…".
// Names, messages and log lines can come from files or from Ruby, so the
// text is cleaned first: escape sequences and control characters cannot
// reach the terminal, and characters that reorder text are shown.
func (f *frame) text(x, y int, str string, s style, maxw int) int {
	str = clean.Line(str)
	if maxw <= 0 || x+maxw > f.w {
		maxw = f.w - x
	}
	rs := []rune(str)
	if len(rs) > maxw {
		if maxw <= 0 {
			return x
		}
		rs = append(rs[:maxw-1], '…')
	}
	for i, r := range rs {
		f.put(x+i, y, r, s)
	}
	return x + len(rs)
}

func (f *frame) fill(x, y, w, h int, s style) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			f.put(xx, yy, ' ', s)
		}
	}
}

func (f *frame) hline(x, y, w int, r rune, s style) {
	for i := 0; i < w; i++ {
		f.put(x+i, y, r, s)
	}
}

// tint recolours one cell (selection highlight), keeping its character.
func (f *frame) tint(x, y int, s style) {
	if x < 0 || y < 0 || x >= f.w || y >= f.h {
		return
	}
	f.cells[y*f.w+x].s = s
}

// shade gives the cells of a row that have no background of their own the
// background bg, as a highlight bar under what is drawn there.
func (f *frame) shade(x, y, w int, bg int32) {
	if y < 0 || y >= f.h {
		return
	}
	for xx := max(0, x); xx < min(f.w, x+w); xx++ {
		if c := &f.cells[y*f.w+xx]; c.s.bg < 0 && !c.s.rev {
			c.s.bg = bg
		}
	}
}

// at is the cell at x, y, if it is on the frame.
func (f *frame) at(x, y int) (cell, bool) {
	if x < 0 || y < 0 || x >= f.w || y >= f.h {
		return cell{}, false
	}
	return f.cells[y*f.w+x], true
}
