package mint

import (
	"fmt"
	"time"
)

// A journal: a program's own log, in a pane.
//
// Paint.Journal draws the end of a program's own log (what it ran, what went
// wrong, what its user's code printed) into a pane, each line with its
// time, a mark for its kind and its words. It has the four layouts of
// size.go, so the same log reads well beside another pane, on a page and
// in a small window:
//
//	full    18:03:40 ! line 22: undefined method…     (mm:ss under 60 columns)
//	narrow  no time, and a long message wraps onto the rows it needs
//	short   as full, and a message said again and again is one row, ×N
//	tiny    the newest message alone, wrapped, under a count of the
//	        errors above it when there are any
//
// (ViewLog is a different thing: a full-screen viewer for the output of
// a command.)

// JournalKind is what a line of a log is.
type JournalKind int

const (
	JournalPlain JournalKind = iota // something the program or its user's code said
	JournalInfo                     // something the program did
	JournalEvent                    // something that happened, of passing interest
	JournalWarn                     // something to notice
	JournalError                    // something wrong
)

// JournalEntry is one line of a log.
type JournalEntry struct {
	At   time.Time
	Kind JournalKind
	Text string
}

// JournalOpts says how a log is drawn.
type JournalOpts struct {
	// Back is how many entries above the newest the last row shows: 0
	// follows the log as it grows.
	Back int
	// NarrowW and ShortH are the columns and rows under which the log
	// leaves its full layout (0: 36 columns, 6 rows).
	NarrowW, ShortH int
}

// logMark is the mark for a kind, and the role it and its words are in.
func logMark(k JournalKind) (rune, Role) {
	switch k {
	case JournalError:
		return '!', RoleError
	case JournalWarn:
		return '~', RoleWarn
	case JournalEvent:
		return '›', RoleMuted
	case JournalInfo:
		return '·', RoleText
	}
	return ' ', RoleText
}

// logRow is one row of a log as drawn.
type logRow struct {
	at   string      // the time, on a message's first row where it is shown
	kind JournalKind // the entry's kind
	note bool        // a row the log adds ("2 errors above")
	head bool        // the first row of its entry: it has the mark
	text string
}

// logRows are the rows that show the end of entries in w by h cells,
// oldest first.
func logRows(entries []JournalEntry, w, h int, o JournalOpts) []logRow {
	minW, minH := o.NarrowW, o.ShortH
	if minW <= 0 {
		minW = 36
	}
	if minH <= 0 {
		minH = 6
	}
	if n := len(entries) - max(0, o.Back); n < len(entries) {
		entries = entries[:max(0, n)]
	}
	size := SizeOf(w, h, minW, minH)
	stamp := "15:04:05"
	if w < 60 {
		stamp = "04:05"
	}
	textW := w - 2 // after the mark
	if !size.Narrow() {
		textW -= len(stamp) + 1
	}
	textW = max(4, textW)
	var out [][]logRow // newest first, each entry's rows in order
	used := 0
	for i := len(entries) - 1; i >= 0 && used < h; i-- {
		e := entries[i]
		n := 1
		if size.Short() {
			for i > 0 && entries[i-1].Text == e.Text && entries[i-1].Kind == e.Kind {
				i--
				n++
			}
		}
		text := CleanLine(e.Text)
		if n > 1 {
			text += fmt.Sprintf(" ×%d", n)
		}
		var rows []logRow
		if size.Narrow() {
			for j, l := range wrapLines(text, textW) {
				rows = append(rows, logRow{kind: e.Kind, head: j == 0, text: l})
			}
		}
		if len(rows) == 0 {
			rows = []logRow{{kind: e.Kind, head: true, text: text}}
		}
		if !size.Narrow() {
			rows[0].at = e.At.Format(stamp)
		}
		if size == SizeTiny {
			// the newest alone; say what is above it when that is errors
			errs := 0
			for _, o := range entries[:i] {
				if o.Kind == JournalError {
					errs++
				}
			}
			if errs > 0 && h > 1 {
				if len(rows) > h-1 {
					rows = rows[:h-1]
				}
				note := fmt.Sprintf("%d errors above", errs)
				if errs == 1 {
					note = "1 error above"
				}
				rows = append([]logRow{{note: true, text: note}}, rows...)
			}
			out = append(out, rows)
			break
		}
		out = append(out, rows)
		used += len(rows)
	}
	var flat []logRow
	for i := len(out) - 1; i >= 0; i-- {
		flat = append(flat, out[i]...)
	}
	if len(flat) > h {
		flat = flat[len(flat)-h:]
	}
	return flat
}

// Journal draws the end of entries over the whole grid, in the layout its
// size calls for. With no entries it draws nothing: say what the log is
// for with the pane's own words.
func (p *Paint) Journal(entries []JournalEntry, o JournalOpts) {
	for y, r := range logRows(entries, p.w, p.h, o) {
		if r.note {
			p.Text(0, y, r.text, RoleMuted)
			continue
		}
		x := 0
		if r.at != "" {
			x = p.Text(0, y, r.at, RoleMuted) + 1
		}
		mark, role := logMark(r.kind)
		if r.head {
			p.Set(x, y, mark, role)
		}
		p.TextIn(x+2, y, p.w-x-2, r.text, role)
	}
}
