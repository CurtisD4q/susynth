package ui

import (
	"github.com/CurtisD4q/min-base/clean"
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

// tint recolours one cell (selection highlight), keeping its character.
func (f *frame) tint(x, y int, s style) {
	if x < 0 || y < 0 || x >= f.w || y >= f.h {
		return
	}
	f.cells[y*f.w+x].s = s
}

// unshade takes the shading off each row shaded with bg and makes its
// words bold. It returns those rows, each with its first shaded column.
// The lists drawn in a frame shade the row the keys are on; nothing in
// susynth-sonicpi is shaded now but the headings, so mark puts ▸ before each.
func (f *frame) unshade(bg int32) map[int]int {
	rows := map[int]int{}
	if bg < 0 {
		return rows
	}
	for y := 0; y < f.h; y++ {
		for x := 0; x < f.w; x++ {
			c := &f.cells[y*f.w+x]
			if c.s.bg != bg || c.s.rev {
				continue
			}
			if _, ok := rows[y]; !ok {
				rows[y] = x
			}
			c.s.bg, c.s.bold = -1, true
		}
	}
	return rows
}

// mark puts m before each of rows (from unshade): two columns left of
// where the row's shading began when that cell is empty, so a space
// parts it from the words; else where the shading began. A row with no
// empty cell there is drawn in m's colour instead.
func (f *frame) mark(rows map[int]int, m cell) {
	for y, first := range rows {
		put := false
		for _, x := range []int{max(0, first-2), first} {
			if c := &f.cells[y*f.w+x]; c.r == ' ' {
				*c, put = m, true
				break
			}
		}
		for x := first; !put && x < f.w; x++ {
			f.cells[y*f.w+x].s.fg = m.s.fg
		}
	}
}

// blit copies src onto f with its left edge at column x.
func (f *frame) blit(src *frame, x int) {
	for y := 0; y < min(f.h, src.h); y++ {
		for sx := 0; sx < src.w && x+sx < f.w; sx++ {
			f.cells[y*f.w+x+sx] = src.cells[y*src.w+sx]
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
