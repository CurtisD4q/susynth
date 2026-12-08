package ui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/susynth/susynth/internal/engine"
	"github.com/susynth/susynth/internal/rubyvm"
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
	if a.vm != nil && !a.vm.IsReady() {
		return a.vm.Status() + " · " + au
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
	errN := len(a.errs)
	if errN > maxErr {
		errN = maxErr
	}
	textH := h - errN // rows 1 to h: the frame's row 0 is not shown
	if textH < 1 {
		textH = 1
	}
	// The mark, the numbers, a space: wide enough for the last line's number.
	digits := gutterDigits(len(a.ed.lines))
	gutterW := digits + 2
	textW := w - gutterW - 1
	a.ed.scroll(textW, textH)

	bad := map[int]bool{}
	for _, e := range a.errs {
		bad[e.Line] = true
	}
	bf, bl, bok := rubyvm.BlockRange(a.ed.Text(), a.ed.row+1)
	lit := a.litRows()
	for i := 0; i < textH; i++ {
		row := a.ed.top + i
		if row >= len(a.ed.lines) {
			break
		}
		yy := y + 1 + i
		base := th.Text
		if row == a.ed.row {
			f.fill(x, yy, w, 1, th.CursorRow)
			base = th.CursorRow
		}
		num := th.Gutter.over(base)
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
		if _, on := lit[row]; on {
			// the sound this line made is starting now
			s, e := litSpan(a.ed.lines[row])
			for c := max(s, a.ed.left); c < e && c-a.ed.left < textW; c++ {
				f.tint(x+gutterW+c-a.ed.left, yy, style{fg: th.Lit.fg, bg: th.Lit.bg, bold: true})
			}
			f.text(x+1, yy, lineNumber(row+1, digits), th.Lit, digits)
		}
		// selection: the selected characters, plus one cell for a selected line break
		for c := a.ed.left; c <= len(a.ed.lines[row]) && c-a.ed.left < textW; c++ {
			if a.ed.Selected(row, c) {
				f.tint(x+gutterW+c-a.ed.left, yy, th.Select)
			}
		}
	}
	// error rows: red, never a dialog
	for i := 0; i < errN; i++ {
		e := a.errs[len(a.errs)-errN+i]
		yy := y + h - errN + 1 + i
		f.fill(x, yy, w, 1, th.ErrRow)
		f.text(x+1, yy, "✗ "+e.String(), style{fg: th.ErrRow.fg, bg: th.ErrRow.bg, bold: true}, w-2)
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

var rubyKeywords = map[string]bool{
	"do": true, "end": true, "if": true, "elsif": true, "else": true, "unless": true, "while": true,
	"until": true, "case": true, "when": true, "then": true, "def": true, "return": true, "and": true,
	"or": true, "not": true, "nil": true, "true": true, "false": true, "begin": true, "rescue": true,
	"ensure": true, "break": true, "next": true, "yield": true, "self": true, "in": true, "loop": true,
	"live_loop": true, "in_thread": true, "define": true, "with_fx": true, "sync": true, "cue": true,
	"stop": true, "density": true, "at": true,
}

var soundWords = map[string]bool{
	"play": true, "sample": true, "sleep": true, "synth": true, "play_chord": true, "play_pattern": true,
	"play_pattern_timed": true, "use_synth": true, "with_synth": true, "use_bpm": true, "with_bpm": true,
	"wait": true, "puts": true,
}

func isIdent(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// drawCode paints one line of Ruby with light syntax colouring: keywords,
// sound calls, :symbols, "strings", numbers and # comments.
func (a *App) drawCode(f *frame, x, y int, line []rune, left, w int, base style) {
	th := a.th
	put := func(i int, r rune, s style) {
		if i >= left && i-left < w {
			f.put(x+i-left, y, r, s.over(base))
		}
	}
	i := 0
	for i < len(line) {
		r := line[i]
		switch {
		case r == '#':
			for ; i < len(line); i++ {
				put(i, line[i], th.Comment)
			}
		case r == '"' || r == '\'':
			q := r
			put(i, r, th.String)
			for i++; i < len(line); i++ {
				put(i, line[i], th.String)
				if line[i] == '\\' && i+1 < len(line) {
					i++
					put(i, line[i], th.String)
					continue
				}
				if line[i] == q {
					i++
					break
				}
			}
		case r == ':' && i+1 < len(line) && (unicode.IsLetter(line[i+1]) || line[i+1] == '_') && (i == 0 || !isIdent(line[i-1]) && line[i-1] != ':'):
			put(i, r, th.Symbol)
			for i++; i < len(line) && (isIdent(line[i]) || line[i] == '?'); i++ {
				put(i, line[i], th.Symbol)
			}
		case unicode.IsDigit(r) && (i == 0 || !isIdent(line[i-1])):
			for ; i < len(line) && (unicode.IsDigit(line[i]) || line[i] == '.'); i++ {
				put(i, line[i], th.Number)
			}
		case isIdent(r):
			j := i
			for j < len(line) && (isIdent(line[j]) || line[j] == '?' || line[j] == '!') {
				j++
			}
			word := string(line[i:j])
			s := th.Text
			label := j < len(line) && line[j] == ':' && (j+1 >= len(line) || line[j+1] != ':')
			switch {
			case label:
				s = th.Label
			case rubyKeywords[word]:
				s = th.Keyword
			case soundWords[word]:
				s = th.Call
			}
			for ; i < j; i++ {
				put(i, line[i], s)
			}
			if label {
				put(i, ':', th.Label)
				i++
			}
		default:
			put(i, r, th.Text)
			i++
		}
	}
}

// ---- track panes + step display --------------------------------------------------

func (a *App) drawTracks(f *frame, x, y, w, h int, v engine.View) {
	th := a.th
	names := map[string]bool{}
	if a.ed != nil {
		names = rubyvm.LiveLoopNames(a.ed.Text())
	}
	if len(v.Tracks) == 0 {
		if a.seq != nil && a.seq.Waiting() {
			a.emptyNote(f, x, y, w, h, "nothing playing", a.vm.Status(), "your code runs when Ruby is ready")
		} else {
			a.emptyNote(f, x, y, w, h, "nothing playing", "put the cursor in a live_loop", "and press ^E")
		}
		return
	}
	// The layout for the room (see sizes.go): full and narrow have a row
	// of steps under each name; short and tiny are a row a track.
	size := sizeFor(w, h, tracksNarrowW, tracksShortH)
	slim := size == sizeNarrow || size == sizeTiny
	steps := size == sizeFull || size == sizeNarrow
	anySolo := false
	for _, t := range v.Tracks {
		anySolo = anySolo || t.Solo
	}
	cw := th.CellW
	for cw > 1 && 16*cw+3 > w {
		cw--
	}
	if slim {
		cw = 1
	}
	if a.page == pageTracks && !a.tp.focus && !slim {
		// the Tracks page has the width: the steps spread to fill it
		for cw < 6 && 16*(cw+1)+3 <= w {
			cw++
		}
	}
	block := 3
	if th.CellW > 2 {
		block = 4
	}
	if !steps {
		block = 1
	}
	maxT := h / block
	if maxT < 1 {
		maxT = 1
	}
	if !steps && len(v.Tracks) > maxT && maxT > 1 {
		maxT-- // the last row says how many more there are
		f.text(x+1, y+h, fmt.Sprintf("+%d more", len(v.Tracks)-maxT), th.Muted, w-1)
	}
	playCell := -1
	if v.Playing {
		playCell = int(v.Phase * engine.StepCells)
	}
	// the chosen track (Alt+c) stays in view; the loop the editor's cursor
	// is in gets a faint marker, so the code and the pane stay linked
	sel := -1
	if a.tp.focus || a.page == pageTracks || a.viewing("tracks") { // the Tracks page and a Tracks window always have the keys
		sel = a.chosen(v)
	}
	onCursor := a.loopOnCursor()
	a.tp.top = trackWindow(a.tp.top, sel, len(v.Tracks), maxT)
	for i, t := range v.Tracks {
		if i < a.tp.top {
			continue
		}
		row := i - a.tp.top
		if row >= maxT {
			break
		}
		yy := y + 1 + row*block
		quiet := t.Mute || (anySolo && !t.Solo)
		col := st(a.th.loopColour(t.ID), -1) // the loop's colour, as on the piano roll
		if quiet {
			col = th.Muted
		}

		switch {
		case i == sel:
			f.put(x, yy, '▸', th.Title)
		case t.Name == onCursor:
			f.put(x, yy, '▸', th.Muted)
		}
		f.text(x+1, yy, fmt.Sprintf("%d", t.ID), th.Muted, 0)
		nameW := 11
		if slim { // the number, the name, a meter of three and M S
			nameW = max(3, min(11, w-11))
		}
		shown := strings.TrimPrefix(t.Name, engine.OldPrefix)
		f.text(x+3, yy, ":"+shown, col, nameW)
		lx := x + 3 + nameW + 1
		// level meter: what the loop sends to the mix, after its fader
		mw := max(3, min(8, w-(lx-x)-12))
		if slim {
			mw = 3
		}
		trackMeter(a, f, lx, yy, mw, t.Meter)
		cx := lx + mw + 1
		// Everything after the meter stops at the pane's edge.
		tag := func(s string, st style) {
			if slim && cx+len([]rune(s)) > x+w {
				return // whole or not at all, where every column counts
			}
			if cx < x+w {
				cx = f.text(cx, yy, s, st, x+w-cx) + 1
			}
		}
		if !slim {
			tag(fmt.Sprintf("%3d%%", int(t.Level*100+0.5)), th.Muted)
		}
		if cx+3 <= x+w {
			ms, ss := th.StepOff, th.StepOff
			if t.Mute {
				ms = th.MuteTag
			}
			if t.Solo {
				ss = th.SoloTag
			}
			f.put(cx, yy, 'M', ms)
			f.put(cx+2, yy, 'S', ss)
			cx += 4
		}
		switch {
		case t.Old && t.Fade < 0.999:
			tag(fmt.Sprintf("old set %d%%", int(t.Fade*100+0.5)), th.Pending)
		case t.Old:
			tag("old set", th.Pending)
		case t.Loop && !names[t.Name]:
			tag("not in code", th.Pending)
		}
		if t.LPF > 0 {
			tag("lpf "+hzLabel(t.LPF), th.SoloTag)
		}
		if slim {
			// no room to say what plays it
		} else if t.Plugin != "" {
			// a plug-in plays this loop: its name, and how it is
			tag(a.sourceTag(t))
		} else if src := soundName(t.Src); cx < x+w && src != "" {
			f.text(cx, yy, src, th.Muted, x+w-cx)
		}

		// step grid; the playhead cell is highlighted
		sx := x + 1
		gaps := 16*cw+4 <= w // a space after each beat, where there is room
		for c := 0; c < engine.StepCells && steps; c++ {
			s := th.StepOff
			ch := '·'
			if t.Steps[c].On {
				s = style{fg: col.fg, bg: th.StepOn.bg, bold: th.StepOn.bold}
				ch = rune(t.Steps[c].Label)
			}
			if quiet {
				s = style{fg: th.Muted.fg, bg: s.bg}
				if !t.Steps[c].On {
					s = th.StepOff
				}
			}
			if c == playCell {
				s = th.Playhead
				if t.Steps[c].On && !quiet {
					// the sound now: the brightest thing on the row
					s = style{fg: col.fg, bg: -1, rev: true, bold: true}
				}
			}
			if c == playCell && !t.Steps[c].On {
				ch = '◆'
			}
			f.put(sx, yy+1, ch, s)
			sx += cw
			if c%4 == 3 && gaps {
				sx++
			}
		}
		if i == sel {
			f.shade(x, yy, w, th.CursorRow.bg)
		}
	}
}

// ---- toast / prompt row ------------------------------------------------------------

// drawLog is the session log in the right-hand pane: errors, puts and cues,
// with the time they happened. It does not expire and it is not a dialog.
func (a *App) drawLog(f *frame, x, y, w, h int) {
	th := a.th
	if len(a.log) == 0 {
		a.emptyNote(f, x, y, w, h, "nothing yet", "errors, puts and cue stay here")
		return
	}
	if h < 1 {
		return
	}
	if a.logOff > len(a.log)-1 {
		a.logOff = len(a.log) - 1
	}
	rows := logRows(a.log[:len(a.log)-a.logOff], w, h)
	for i, r := range rows {
		yy := y + 1 + i
		s := th.Text
		switch r.kind {
		case "err":
			s = style{fg: th.ErrRow.fg, bg: th.Base.bg, bold: true}
		case "cue", "note":
			s = th.Muted
		}
		tx := x
		if r.at != "" {
			f.text(x, yy, r.at, th.Muted, 8)
			tx = x + 9
		}
		f.text(tx, yy, r.text, s, w-(tx-x))
	}
}

// logRow is one row of the log as drawn.
type logRow struct {
	at   string // the time, on a message's first row in the wide layouts
	kind string // the entry's kind, or "note" for a row the log adds
	text string
}

// logRows are the rows that show the end of log in w by h cells, oldest
// first. The layout is the room's (see sizes.go):
//
//	full    the time and the message, a row each
//	narrow  no time, and a long message wraps onto the rows it needs
//	short   as full, and a message said again and again is one row, ×N
//	tiny    the newest message alone, wrapped, over a count of the errors
//	        above it when there are any
func logRows(log []logLine, w, h int) []logRow {
	size := sizeFor(w, h, logNarrowW, logShortH)
	wrap := size == sizeNarrow || size == sizeTiny
	fold := size == sizeShort || size == sizeTiny
	var out [][]logRow // newest first, each entry's rows in order
	used := 0
	for i := len(log) - 1; i >= 0 && used < h; i-- {
		e := log[i]
		n := 1
		if fold {
			for i > 0 && log[i-1].Text == e.Text && log[i-1].Kind == e.Kind {
				i--
				n++
			}
		}
		text := e.Text
		if n > 1 {
			text += fmt.Sprintf(" ×%d", n)
		}
		var rows []logRow
		if wrap {
			for _, l := range wrapWords(text, max(4, w), max(1, h)) {
				rows = append(rows, logRow{kind: e.Kind, text: l})
			}
		} else {
			rows = []logRow{{at: e.At.Format("15:04:05"), kind: e.Kind, text: text}}
		}
		if len(rows) == 0 {
			rows = []logRow{{kind: e.Kind}}
		}
		if size == sizeTiny {
			// the newest alone; say what is above it when that is errors
			errs := 0
			for _, o := range log[:i] {
				if o.Kind == "err" {
					errs++
				}
			}
			if errs > 0 && h > 1 {
				note := fmt.Sprintf("%d errors above", errs)
				if errs == 1 {
					note = "1 error above"
				}
				if len(rows) > h-1 {
					rows = rows[:h-1]
				}
				rows = append([]logRow{{kind: "note", text: note}}, rows...)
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
	case sideMixer, sideSounds, sidePlugins:
		_, t := toolOf(side)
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
