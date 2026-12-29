package ui

import (
	"fmt"
	"github.com/CurtisD4q/min-base/clean"
	mint "github.com/CurtisD4q/min-kit"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// gutterDigitsMax is the most digits a line number is shown with.
const gutterDigitsMax = 4

// gutterDigits is how many digits the line numbers of a file of n lines
// take: two for a short file, growing to four as the file does.
func gutterDigits(n int) int {
	d := 2
	for lim := 100; n >= lim && d < gutterDigitsMax; lim *= 10 {
		d++
	}
	return d
}

// lineNumber is line n as the gutter shows it: set to the right in d
// cells. A file past 9999 lines shows each number's last four digits.
func lineNumber(n, d int) string {
	s := fmt.Sprintf("%*d", d, n)
	return s[len(s)-d:]
}

func (a *App) sinkName() string {
	au := "no audio"
	if a.sink != nil {
		au = "audio: " + a.sink.Name()
	}
	return au
}

// ---- editor pane ---------------------------------------------------------------

func (a *App) drawEditor(f *frame, x, y, w, h int) (int, int) {
	th := a.th

	maxErr := h / 4
	if maxErr < 1 {
		maxErr = 1
	}
	if maxErr > 8 {
		maxErr = 8
	}
	errRows := refusalRows(a.errs, w-2, maxErr, h/2)
	errN := len(errRows)
	textH := h - errN // rows 1 to h: the frame's row 0 is not shown
	if textH < 1 {
		textH = 1
	}
	// The mark, the numbers, a space: wide enough for the last line's number.
	digits := gutterDigits(len(a.ed.lines))
	gutterW := digits + 2
	textW := w - gutterW - 1
	a.ed.scroll(textW, textH)
	a.codeHits(x, y, gutterW, textW, textH)

	bad := map[int]bool{}
	for _, e := range a.errs {
		bad[e.Line] = true
	}
	block, bok := a.lastRead().PartAt(a.ed.row + 1)
	bf, bl := block.First, block.Last
	lit := a.litRows()
	for i := 0; i < textH; i++ {
		row := a.ed.top + i
		if row >= len(a.ed.lines) {
			break
		}
		yy := y + 1 + i
		base := th.Text
		num := th.Gutter.over(base)
		if row == a.ed.row {
			// the line the cursor is on: its number says so, in the accent
			// colour. Nothing is shaded.
			num = style{fg: th.Title.fg, bg: -1, bold: true}
		}
		switch {
		case bad[row]:
			f.put(x, yy, '▌', th.GutterErr)
		case a.marks[row]:
			f.put(x, yy, '▌', th.GutterOK)
		case bok && row+1 >= bf && row+1 <= bl:
			// the statement ^E will run, including blank lines inside it
			f.put(x, yy, '┊', th.Keyword.over(base))
			num = th.Keyword.over(base)
		}
		f.text(x+1, yy, lineNumber(row+1, digits), num, digits)
		a.drawCode(f, x+gutterW, yy, a.ed.lines[row], a.ed.left, textW, base)
		for _, l := range lit[row] {
			// a sound this line made is starting now: the step that played it
			s, e := litCols(a.ed.lines[row], l)
			for c := max(s, a.ed.left); c < e && c-a.ed.left < textW; c++ {
				f.tint(x+gutterW+c-a.ed.left, yy, litStyle(th))
			}
			f.text(x+1, yy, lineNumber(row+1, digits), litStyle(th), digits)
		}
		// selection: the selected characters, plus one cell for a selected line break
		for c := a.ed.left; c <= len(a.ed.lines[row]) && c-a.ed.left < textW; c++ {
			if a.ed.Selected(row, c) {
				f.tint(x+gutterW+c-a.ed.left, yy, th.Select)
			}
		}
	}
	// error rows: red, never a dialog
	for i, row := range errRows {
		yy := y + h - errN + 1 + i
		es := style{fg: th.ErrRow.fg, bg: -1, bold: true}
		if th.ErrRow.bg >= 0 { // a theme that shaded the row: its colour is the words' now
			es.fg = th.ErrRow.bg
		}
		f.text(x+1, yy, row, es, w-2)
	}
	if a.ed.row < a.ed.top || a.ed.row >= a.ed.top+textH {
		return -1, -1 // the wheel took the view away from the cursor
	}
	return x + gutterW + a.ed.col - a.ed.left, y + 1 + a.ed.row - a.ed.top
}

// over fills in the background of s from base when s has none.
func (s style) over(base style) style {
	if s.bg < 0 {
		s.bg = base.bg
	}
	return s
}

func isIdent(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// drawCode paints one line of Glicol with light colouring: a chain's name
// and its colon, nodes, >>, ~references, \samples, numbers, the _ rests
// of a seq, `code` and // comments.
func (a *App) drawCode(f *frame, x, y int, line []rune, left, w int, base style) {
	th := a.th
	put := func(i int, r rune, s style) {
		if i >= left && i-left < w {
			f.put(x+i-left, y, r, s.over(base))
		}
	}
	// where the chain's name ends, when the line begins one ("bass:")
	head := -1
	if m := chainHead.FindStringSubmatchIndex(string(line)); m != nil {
		head = len([]rune(string(line)[:m[3]]))
	}
	i := 0
	for i < len(line) {
		r := line[i]
		switch {
		case r == '/' && i+1 < len(line) && line[i+1] == '/':
			for ; i < len(line); i++ {
				put(i, line[i], th.Comment)
			}
		case r == '`':
			put(i, r, th.String)
			for i++; i < len(line); i++ {
				put(i, line[i], th.String)
				if line[i] == '`' {
					i++
					break
				}
			}
		case r == '>' && i+1 < len(line) && line[i+1] == '>':
			put(i, r, th.Keyword)
			put(i+1, '>', th.Keyword)
			i += 2
		case i < head:
			for ; i < head; i++ {
				put(i, line[i], th.Label)
			}
			for ; i < len(line) && line[i] != ':'; i++ {
				put(i, line[i], th.Text)
			}
			if i < len(line) {
				put(i, ':', th.Label)
				i++
			}
		case r == '~' && i+1 < len(line) && unicode.IsLetter(line[i+1]):
			put(i, r, th.Symbol)
			for i++; i < len(line) && isIdent(line[i]); i++ {
				put(i, line[i], th.Symbol)
			}
		case r == '\\' && i+1 < len(line) && isIdent(line[i+1]):
			put(i, r, th.String)
			for i++; i < len(line) && (isIdent(line[i]) || line[i] == '-'); i++ {
				put(i, line[i], th.String)
			}
		case r == '_' && (i == 0 || !unicode.IsLetter(line[i-1])) && (i+1 >= len(line) || !unicode.IsLetter(line[i+1])):
			put(i, r, th.Comment) // a rest in a seq
			i++
		case (unicode.IsDigit(r) || r == '-' && i+1 < len(line) && unicode.IsDigit(line[i+1])) && (i == 0 || !unicode.IsLetter(line[i-1])):
			put(i, r, th.Number)
			for i++; i < len(line) && (unicode.IsDigit(line[i]) || line[i] == '.'); i++ {
				put(i, line[i], th.Number)
			}
		case unicode.IsLetter(r):
			j := i
			for j < len(line) && isIdent(line[j]) {
				j++
			}
			s := th.Text
			if a.isWord(string(line[i:j])) {
				s = th.Call
			}
			for ; i < j; i++ {
				put(i, line[i], s)
			}
		default:
			put(i, r, th.Text)
			i++
		}
	}
}

// chainHead is a line that begins a chain: its name (group 1) and colon.
var chainHead = regexp.MustCompile(`^\s*(~?[a-z][a-z0-9_]*)\s*:`)

// ---- toast / prompt row ------------------------------------------------------------

// drawLog is the session log in the right-hand pane: errors, puts and cues,
// with the time they happened. It does not expire and it is not a dialog.
func (a *App) drawLog(f *frame, x, y, w, h int) {
	p := mint.NewPaint(w, h)
	a.shifted(x, y+1, func() { a.paintLog(p) })
	a.copyPaint(f, p, x, y+1)
}

// paintLog draws the session log with Mint's Journal: the time, a mark
// for the kind and the words, in the layout the room calls for.
func (a *App) paintLog(p *mint.Paint) {
	if len(a.log) == 0 {
		_, h := p.Size()
		row := 2
		if h < 4 {
			row = 0
		}
		p.Text(0, row, "nothing yet", mint.RoleMuted)
		p.Text(0, row+1, "errors and messages stay here", mint.RoleMuted)
		return
	}
	w, h := p.Size()
	// Where Mint gives each line of the log one row, a line too long for it is
	// given as several. In its other layouts it does that itself, or has no
	// room for it.
	whole := p.Fit(logNarrowW, logShortH) == mint.SizeFull
	timeW := len("15:04:05")
	if w < 60 {
		timeW = len("04:05")
	}
	if !whole {
		entries := make([]mint.JournalEntry, len(a.log))
		for i, l := range a.log {
			entries[i] = l.entry(l.Text)
		}
		a.logRows = 0
		a.logOff = min(a.logOff, a.logMost())
		p.Journal(entries, mint.JournalOpts{Back: a.logOff, NarrowW: logNarrowW, ShortH: logShortH})
		return
	}
	room := w - timeW - 3
	a.logRows = 0
	for i := range a.log {
		a.logRows += len(a.log[i].in(room))
	}
	a.logOff = min(a.logOff, a.logMost())
	// the rows that can be seen, from the last up
	var entries []mint.JournalEntry
	var goesOn []bool // whether each goes on with the one above
	under := a.logOff // rows that are below the pane
	for i := len(a.log) - 1; i >= 0 && len(entries) < h; i-- {
		rows := a.log[i].in(room)
		for j := len(rows) - 1; j >= 0 && len(entries) < h; j-- {
			if under > 0 {
				under--
				continue
			}
			entries, goesOn = append(entries, a.log[i].entry(rows[j])), append(goesOn, j > 0)
		}
	}
	slices.Reverse(entries)
	slices.Reverse(goesOn)
	p.Journal(entries, mint.JournalOpts{NarrowW: logNarrowW, ShortH: logShortH})
	// a line that goes on has no time and no mark of its own
	for y, on := range goesOn {
		if on {
			p.Text(0, y, strings.Repeat(" ", timeW+2), mint.RoleText)
		}
	}
}

// entry is a row of a message as Mint draws it.
func (l *logLine) entry(row string) mint.JournalEntry {
	kind := mint.JournalPlain
	switch l.Kind {
	case "err":
		kind = mint.JournalError
	case "info":
		kind = mint.JournalInfo
	}
	return mint.JournalEntry{At: l.At, Kind: kind, Text: row}
}

// in is a message in rows of so many columns. They are kept with it, for each
// width a pane or a window has, so that each message is broken once and what
// is said after it breaks none again.
func (l *logLine) in(room int) []string {
	if rows, ok := l.rows[room]; ok {
		return rows
	}
	rows := []string{l.Text}
	if len(l.Text) > room && wide(l.Text) > room {
		rows = wrapWhole(clean.Line(l.Text), room, 2)
	}
	if l.rows == nil || len(l.rows) > 4 { // no more widths than are open at once
		l.rows = map[int][]string{}
	}
	l.rows[room] = rows
	return rows
}

// soundName shows what a track last played in readable form.
func soundName(word string) string {
	switch {
	case word == "":
		return ""
	case strings.HasPrefix(word, "@sp."):
		return strings.TrimPrefix(word, "@sp.")
	case strings.HasPrefix(word, "@"):
		return "sample"
	}
	if n, err := strconv.Atoi(word); err == nil && n >= 0 && n < 128 {
		return fmt.Sprintf("note %s%d", [12]string{"c", "cs", "d", "eb", "e", "f", "fs", "g", "gs", "a", "bb", "b"}[n%12], n/12-1)
	}
	return word
}

// sideLabel is the side box's title and the words beside it.
func (a *App) sideLabel(v engine.View) (string, string) {
	return a.sideLabelFor(a.side, v)
}

// sideLabelFor is the title and line beside it for side pane side.
func (a *App) sideLabelFor(side sidePane, v engine.View) (string, string) {
	switch side {
	case sideRoll:
		return "Piano roll", "Alt+r chooses another"
	case sideLog:
		return "Log", "Alt+↑↓ scroll · Alt+l tracks"
	case sideArrange, sideAutomation, sideDevice, sideChain, sideSong, sideSample:
		_, t := toolOf(side)
		title := t.title
		if side == sideDevice {
			title = a.vdHeading() // the device shown: Keyboard, Pads, Faders
		}
		line := map[sidePane]func() string{sideArrange: a.arrangeLine, sideAutomation: a.autoTitle, sideDevice: a.deviceLine, sideChain: a.chainLine, sideSong: a.songLine, sideSample: a.sampleLine}[side]()
		if a.tp.focus {
			return title, line + " · Esc back"
		}
		return title, line + " · Alt+c gives it the keys"
	case sideMixer, sideSounds:
		_, t := toolOf(side)
		if a.tp.focus && side == sideMixer {
			info := "" // the strip the keys are on
			a.withSide(func() { info = a.mixerHint() })
			return t.title, info + " · Esc back"
		}
		if a.tp.focus {
			return t.title, "has the keys · Esc back"
		}
		return t.title, "Alt+c gives it the keys · Alt+r another"
	}
	if n := len(v.Tracks); n > 0 {
		if a.tp.focus {
			return "Tracks", fmt.Sprintf("%d playing · ↑↓ choose · Esc back", n)
		}
		return "Tracks", fmt.Sprintf("%d playing · Alt+c chooses one", n)
	}
	return "Tracks", "Alt+c chooses one"
}

// trackWindow is the first track to show so that sel (-1: none) is in view
// with rows tracks shown out of n.
func trackWindow(top, sel, n, rows int) int {
	if sel >= 0 {
		if sel < top {
			top = sel
		}
		if sel >= top+rows {
			top = sel - rows + 1
		}
	}
	return max(0, min(top, n-rows))
}

// trackMeter is a one-row level meter w cells wide: the peak, coloured
// green, amber near the top and red at full scale.
func trackMeter(a *App, f *frame, x, y, w int, m engine.Meter) {
	lit := 0.0
	if db := engine.DB(m.Peak, -99); db > mixBottomDB {
		lit = (db - mixBottomDB) / (mixTopDB - mixBottomDB) * float64(w)
	}
	for i := 0; i < w; i++ {
		db := mixBottomDB + (float64(i)+0.5)/float64(w)*(mixTopDB-mixBottomDB)
		if float64(i) < lit {
			f.put(x+i, y, '▮', a.meterStyle(db))
		} else {
			f.put(x+i, y, '▯', a.th.LevelOff)
		}
	}
}

// litStyle is how code whose sound has just started is drawn: bold, in
// the theme's colour for it, with no background.
func litStyle(th *Theme) style {
	if th.Lit.bg >= 0 {
		return style{fg: th.Lit.bg, bg: -1, bold: true}
	}
	return style{fg: th.Lit.fg, bg: -1, bold: true}
}

// refusalRows are the rows the pane gives to what was refused: the newest
// of errs, most of them at the most, each on a row of its own as "✗ …".
// One too long for w cells goes on over further rows, indented, so that
// the whole of it can be read (what to add, and from where): the newest
// first to be kept, while they fit in room rows. Where every one fits its
// row, the rows are what they always were.
func refusalRows(errs []codeErr, w, most, room int) []string {
	if w < 8 {
		w = 8
	}
	var rows []string
	for i := len(errs) - 1; i >= 0 && len(errs)-i <= most; i-- {
		one := wrapWhole("✗ "+errs[i].String(), w, 2)
		if len(rows) > 0 && len(rows)+len(one) > room {
			break
		}
		if len(one) > room && room > 0 { // one alone that is longer than the room: its start
			one = one[:room]
		}
		rows = append(one, rows...)
	}
	return rows
}

// wrapWhole breaks s at spaces into rows of w cells, each row after the
// first set in by indent, and leaves nothing out: a word longer than a
// row is broken where the row ends.
func wrapWhole(s string, w, indent int) []string {
	var rows []string
	cur, cols := []rune{}, 0 // the row being filled, and its columns
	room := func() int {
		if len(rows) == 0 {
			return w
		}
		return w - indent
	}
	flush := func() {
		if len(rows) > 0 {
			cur = append([]rune(strings.Repeat(" ", indent)), cur...)
		}
		rows = append(rows, string(cur))
		cur, cols = cur[:0:0], 0
	}
	for _, word := range strings.Fields(s) {
		r := []rune(word)
		if len(cur) > 0 && cols+1+wide(word) > room() {
			flush()
		}
		for wide(string(r)) > room() { // longer than a row: broken at its end
			if len(cur) > 0 {
				flush()
			}
			n, took := 0, 0 // the letters that fit: some are two columns wide
			for n < len(r) && (n == 0 || took+wide(string(r[n])) <= room()) {
				took += wide(string(r[n]))
				n++
			}
			cur = append(cur, r[:n]...)
			r = r[n:]
			flush()
		}
		if len(cur) > 0 {
			cur = append(cur, ' ')
			cols++
		}
		cur = append(cur, r...)
		cols += wide(string(r))
	}
	if len(cur) > 0 {
		flush()
	}
	return rows
}
