package mint

// A timeline: things that last, drawn to an eighth of a cell.
//
// A Timeline is rows of spans, each from one moment to another and in a
// colour of its own: notes on a piano roll, jobs on a schedule, requests
// on a trace. A span starts and ends on an eighth of a cell, so spans that
// follow one another closely stay apart and something that moves does so
// smoothly, an eighth at a time, not a cell at a time.
//
// Put the spans on it, then draw it into a Paint. Only the cells a span
// touches are drawn: what the pane drew there before (a grid, a rule)
// shows through the rest.

// Timeline is a drawing of spans in h rows of w cells.
type Timeline struct {
	w, h int
	e    [][]Colour // a row's eighths, made when the row first has a span
}

// NewTimeline is an empty timeline of w by h cells.
func NewTimeline(w, h int) *Timeline {
	w, h = max(0, w), max(0, h)
	return &Timeline{w: w, h: h, e: make([][]Colour, h)}
}

// Span puts a span on row, from eighth from up to but not including
// eighth to, counted from the row's left edge (eight to a cell), in
// colour c. One that begins or ends off the row is cut there; a later
// span covers an earlier one where they meet.
func (t *Timeline) Span(row, from, to int, c Colour) {
	if row < 0 || row >= t.h || c == 0 {
		return
	}
	if t.e[row] == nil {
		t.e[row] = make([]Colour, t.w*8)
	}
	for i := max(from, 0); i < min(to, t.w*8); i++ {
		t.e[row][i] = c
	}
}

// At is the colour at an eighth of a row, or 0 where there is no span.
func (t *Timeline) At(row, eighth int) Colour {
	if row < 0 || row >= t.h || t.e[row] == nil || eighth < 0 || eighth >= t.w*8 {
		return 0
	}
	return t.e[row][eighth]
}

// Timeline draws t with its top left cell at x0, y0. A cell is the one
// character that shows its eight eighths: a full block, or a part block
// with one colour to its left and another to its right.
func (p *Paint) Timeline(x0, y0 int, t *Timeline) {
	if t == nil {
		return
	}
	for y, row := range t.e {
		if row == nil {
			continue
		}
		for c := 0; c < t.w; c++ {
			e := row[c*8 : c*8+8]
			k := 1
			for k < 8 && e[k] == e[0] {
				k++
			}
			l, r := e[0], e[7]
			if k < 8 {
				for _, v := range e[k:] {
					if v == l {
						// more than two parts (spans closer than a cell): as
						// near as one character gets is a half each
						if l, r, k = e[1], e[5], 4; l == r {
							k = 8
						}
						break
					}
				}
			}
			switch {
			case k == 8 && l == 0:
			case k == 8:
				p.SetInk(x0+c, y0+y, '█', Ink{Fg: l})
			case look.Name == "ascii":
				p.SetInk(x0+c, y0+y, '#', Ink{Fg: max(l, r)})
			case l == 0: // the right of the cell: the left part block, reversed
				p.SetInk(x0+c, y0+y, meterAcross[k], Ink{Fg: r, Reverse: true})
			default:
				p.SetInk(x0+c, y0+y, meterAcross[k], Ink{Fg: l, Bg: r})
			}
		}
	}
}
