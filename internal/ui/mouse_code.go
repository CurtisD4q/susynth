package ui

// The mouse in the code: a click puts the cursor there, a double click
// selects a word and a triple click the line, and the left button held
// down selects as it moves. A click on a line's number selects the line.
// The wheel scrolls; Alt and the wheel over a number turn it up or down,
// as Alt+↑↓ do, and run it while the set plays: a knob of code.

// codeHits makes the code's text clickable: rows y+1 to y+h, the gutter
// gw wide from x, then the text w wide.
func (a *App) codeHits(x, y, gw, w, h int) {
	ed := a.ed
	// where a cell is in the text, kept inside it; gutter says it is on a
	// line's number
	at := func(cx, cy int) (row, col int, gutter bool) {
		row = ed.top + cy - (y + 1)
		row = max(0, min(row, len(ed.lines)-1))
		col = ed.left + cx - (x + gw)
		return row, max(0, min(col, len(ed.lines[row]))), cx < x+gw
	}
	a.onHit(x, y+1, gw+w, h, func(e mouseEv) bool {
		row, col, gutter := at(e.x, e.y)
		if d := e.wheel(); d != 0 {
			if !e.alt {
				a.scrollCode(-3 * d)
				return true
			}
			ed.free = false
			ed.Unmark()
			ed.MoveTo(row, col)
			if !a.numberUnderCursor() {
				a.say("Alt and the wheel turn a number in the code: point at one", false)
				return true
			}
			a.nudge(d, e.shift || e.ctrl)
			return true
		}
		ed.free = false
		switch e.btn {
		case mRight:
			// the menu acts where it was opened, unless on the selection
			if !ed.Selected(row, col) {
				ed.Unmark()
				ed.MoveTo(row, col)
			}
			return true
		case mLeft:
		default:
			return false
		}
		if e.shift {
			ed.Mark()
		} else {
			ed.Unmark()
		}
		ed.MoveTo(row, col)
		first := row // where a drag of lines starts
		switch {
		case gutter || e.clicks == 3:
			ed.SelectLines(row)
		case e.clicks == 2:
			ed.SelectWord()
		}
		lines := gutter || e.clicks == 3
		word := e.clicks == 2
		start := pos{row, col}
		if ed.selecting {
			start = ed.anchor
		}
		a.startDrag(func(dx, dy int, down bool) {
			// past the top or the bottom the code scrolls toward it
			if dy < y+1 {
				ed.top = max(0, ed.top-1)
			} else if dy > y+h {
				ed.top = min(max(0, len(ed.lines)-h), ed.top+1)
			}
			r, c, _ := at(dx, dy)
			switch {
			case lines:
				ed.MoveTo(r, 0)
				ed.SelectLines(first)
			case word:
				if r == start.row && c >= start.col && c <= ed.col {
					return // still in the word
				}
				ed.anchor, ed.selecting = start, true
				ed.MoveTo(r, c)
			case r != start.row || c != start.col:
				ed.anchor, ed.selecting = start, true
				ed.MoveTo(r, c)
			}
			ed.free = false
		})
		return true
	})
}

// scrollCode moves the view of the code n lines down (up when n < 0),
// leaving the cursor where it is.
func (a *App) scrollCode(n int) {
	ed := a.ed
	ed.free = true
	ed.top = max(0, min(ed.top+n, len(ed.lines)-1))
}
