package ui

import (
	mint "github.com/CurtisD4q/min-kit"

	"github.com/CurtisD4q/min-base/clean"
)

// A question on the Play page (^S, Alt+q, Alt+X) is asked at the foot of
// the code, with what is typed after it. The pane may be narrow and the
// question long, so it goes over as many rows as its words need, and what
// is typed is always seen: after the question where there is room, on a
// row of its own where there is not, and by its end where even a row is
// too short, since that is where the typing is.

// answerRoom is the least room after a question for what is typed.
const answerRoom = 12

// asked is a question laid out for a pane.
type asked struct {
	rows   []string // the question, a row each
	answer string   // what of the answer is shown
	x, y   int      // where it begins: the column, and the row of all
	end    int      // the column after it, where the cursor is
	height int      // how many rows it all takes
}

// wide is how many columns s takes.
func wide(s string) int { return mint.VLen(s) }

// layAsked lays a question and what is typed out in w columns and at most
// most rows. Where there is no height for all of the question, its first
// words are asked; what is typed is never what gives way.
func layAsked(label, answer string, w, most int) asked {
	label, answer = clean.Line(label), clean.Line(answer)
	const from = 1               // the pane's first column is left clear
	room := max(w, 8) - from - 1 // and one is for the cursor
	rows := partWords("▸ "+label, room)
	most = max(most, 1)
	last := len(rows) - 1
	x := from + wide(rows[last])
	if wide(rows[last])+max(wide(answer), min(answerRoom, room/2)) > room {
		rows, x, last = append(rows, ""), from, last+1
	}
	if len(rows) > most {
		last = most - 1
		rows = rows[:most]
		rows[last] = cutTo(rows[last], room-min(max(wide(answer), answerRoom), room*2/3))
		x = from + wide(rows[last])
	}
	q := asked{rows: rows, height: len(rows), x: x, y: last, answer: tailOf(answer, room+from-x)}
	q.end = q.x + wide(q.answer)
	return q
}

// partWords is s over rows of at most w columns, parted at its spaces; a
// word longer than a row is parted where the row ends. The space s ends
// with is kept: the answer comes after it.
func partWords(s string, w int) []string {
	var rows []string
	row, n, space := []rune{}, 0, -1 // space: where in row it can be parted
	for _, r := range s {
		k := wide(string(r))
		if n+k > w {
			if r == ' ' { // a row's end does for it
				rows, row, n, space = append(rows, string(row)), row[:0:0], 0, -1
				continue
			}
			rest := []rune{}
			if space >= 0 {
				rest = append(rest, row[space+1:]...)
				row = row[:space]
			}
			rows = append(rows, string(row))
			row, n, space = rest, wide(string(rest)), -1
		}
		if r == ' ' {
			space = len(row)
		}
		row = append(row, r)
		n += k
	}
	return append(rows, string(row))
}

// cutTo is the start of s, with … after it, in at most w columns.
func cutTo(s string, w int) string {
	n, out := 0, []rune{}
	for _, r := range s {
		if n += wide(string(r)); n > w-2 {
			break
		}
		out = append(out, r)
	}
	return string(out) + "… "
}

// tailOf is s, or … and its end where it is more than w columns.
func tailOf(s string, w int) string {
	if wide(s) <= w {
		return s
	}
	rs, n := []rune(s), 1
	i := len(rs)
	for i > 0 {
		k := wide(string(rs[i-1]))
		if n+k > w {
			break
		}
		n, i = n+k, i-1
	}
	return "…" + string(rs[i:])
}

// askedIn is the question being asked, laid out for the code pane.
func (a *App) askedIn(w, h int) asked {
	return layAsked(a.prompt.label, string(a.prompt.buf), w, h/2)
}

// askedRows is how many of the code pane's h rows a question takes: none
// with nothing asked, or where the code is drawn for a window of its own.
func (a *App) askedRows(w, h int) int {
	if a.prompt == nil || a.ms.drawing == nil || a.ms.drawing.name != "code" {
		return 0
	}
	return a.askedIn(w, h).height
}

// paintAsked draws the question over the foot of the code pane, whose
// drawing has left the rows free (drawEditorPane).
func (a *App) paintAsked(p *mint.Paint) {
	if a.prompt == nil {
		return
	}
	w, h := p.Size()
	q := a.askedIn(w, h)
	f := newFrame(w, q.height, a.th.Base)
	for y, row := range q.rows {
		f.text(1, y, row, style{fg: a.th.Pane.fg, bg: -1, bold: true}, 0)
	}
	f.text(q.x, q.y, q.answer, style{fg: a.th.Toast.fg, bg: -1, bold: true}, 0)
	for y := range q.height {
		for x := range w {
			c := f.cells[y*w+x]
			p.SetInk(x, h-q.height+y, c.r, inkOf(c.s))
		}
	}
	p.SetCursor(min(q.end, w-1), h-q.height+q.y)
}
