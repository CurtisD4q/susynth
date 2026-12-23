package ui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/score"
)

// The song panel is what the set says of the whole song, in the pane
// beside the code (Alt+N) or a window of its own: its tempo, its time
// signature, its chords everywhere and in each section, and its drummer.
// Like the chain panel it keeps nothing: each row is a line of the set,
// and changing a row rewrites that line as one edit.

type songPane struct{ row int }

type spKind int

const (
	spHead spKind = iota
	spTempo
	spTime
	spChords  // where: the section, "" everywhere
	spStyle   // the drummer everywhere
	spBusy    //
	spFill    //
	spDrummer // the drummer in a section, as its line says
)

type spRow struct {
	kind  spKind
	where string
	label string
}

const songHints = "↑↓ row  ←→ change  ⏎ choose or type  x take out  Esc back"

var (
	songTimes = []string{"4/4", "3/4", "6/8", "2/4", "5/4", "7/8", "12/8"}
	songFills = []int{0, 2, 4, 8, 16}
)

// showSong (Alt+N) puts the song panel in the pane and gives it the keys.
func (a *App) showSong() {
	if a.page != pagePlay {
		a.gotoPage(pagePlay)
	}
	a.setCodeOnly(false)
	a.side, a.tp.focus = sideSong, true
	a.say("the song panel has the keys: tempo, time, chords and the drummer · Esc gives them back", false)
}

func songRows(l glicol.SongLook) []spRow {
	rows := []spRow{{kind: spTempo, label: "Tempo"}, {kind: spTime, label: "Time"}, {kind: spHead, label: "CHORDS"}, {kind: spChords, label: "everywhere"}}
	for _, s := range l.Sections {
		rows = append(rows, spRow{kind: spChords, where: s, label: "in " + s})
	}
	rows = append(rows, spRow{kind: spHead, label: "DRUMMER"}, spRow{kind: spStyle, label: "Style"})
	if l.Drummer[""] != nil {
		rows = append(rows, spRow{kind: spBusy, label: "Busy"}, spRow{kind: spFill, label: "Fill every"})
	}
	for _, s := range l.Sections {
		rows = append(rows, spRow{kind: spDrummer, where: s, label: "in " + s})
	}
	return rows
}

// songLine is what the pane's title bar says beside "Song".
func (a *App) songLine() string {
	set := glicol.Parse(a.ed.Text())
	l := set.SongLook()
	line := fmt.Sprintf("%s bpm · %d/%d", num(a.baseTempo(&set.Set)), l.Num, l.Den)
	if n := len(l.Sections); n > 0 {
		line += fmt.Sprintf(" · %d sections", n)
	}
	return line
}

func drummerSaid(r *score.Rule) string {
	said := r.How + ", busy " + num(r.Busy)
	if r.Fill > 0 {
		said += fmt.Sprintf(", fill every %d", r.Fill)
	}
	return said
}

func (a *App) drawSong(f *frame, w, h int) {
	th := a.th
	set := glicol.Parse(a.ed.Text())
	l := set.SongLook()
	rows := songRows(l)
	p := &a.sp
	p.row = max(0, min(p.row, len(rows)-1))
	for rows[p.row].kind == spHead {
		p.row++
	}
	accent := style{fg: th.Pane.fg, bg: th.Base.bg, bold: true}
	name := a.setName
	if name == "" {
		name = "untitled"
	}
	x := f.text(0, 1, "♪ ", accent, w)
	x += f.text(x, 1, name, accent, w-x)
	if bars := set.Song.Bars(); bars > 0 {
		f.text(x, 1, fmt.Sprintf("  %d bars · %s", bars, clockText(set.Song.Seconds(a.baseTempo(&set.Set)))), th.Muted, max(0, w-x))
	}
	const lab = 15
	sw := max(6, min(16, w-lab-12))
	value := func(r spRow) (text string, at, n float64, dim bool) {
		switch r.kind {
		case spTempo:
			bpm := a.baseTempo(&set.Set)
			return num(bpm) + " bpm", bpm - 40, 200, l.TempoLine == 0
		case spTime:
			return fmt.Sprintf("%d/%d", l.Num, l.Den), -1, 0, l.TimeLine == 0
		case spChords:
			if c := l.Chords[r.where]; c != nil {
				return glicol.ChordsOf(c), -1, 0, false
			}
			if r.where != "" && l.Chords[""] != nil {
				return "as everywhere", -1, 0, true
			}
			return "none", -1, 0, true
		case spStyle:
			if d := l.Drummer[""]; d != nil {
				return d.How, -1, 0, false
			}
			return "no drummer", -1, 0, true
		case spBusy:
			return num(l.Drummer[""].Busy), l.Drummer[""].Busy, 1, false
		case spFill:
			if n := l.Drummer[""].Fill; n > 0 {
				return fmt.Sprintf("%d bars", n), -1, 0, false
			}
			return "no fills", -1, 0, true
		case spDrummer:
			if d := l.Drummer[r.where]; d != nil {
				return drummerSaid(d), -1, 0, false
			}
			if l.Drummer[""] != nil {
				return "as everywhere", -1, 0, true
			}
			return "none", -1, 0, true
		}
		return "", -1, 0, false
	}
	y, top := 3, 0
	if room := h - y - 1; room > 0 && p.row >= room {
		top = p.row - room + 1
	}
	for i := top; i < len(rows) && y < h-1; i, y = i+1, y+1 {
		r := rows[i]
		if r.kind == spHead {
			f.text(0, y, r.label, style{fg: th.Muted.fg, bg: th.Base.bg, bold: true}, w)
			f.text(len(r.label)+1, y, strings.Repeat("─", max(0, w-len(r.label)-1)), th.Muted, w)
			continue
		}
		sel := i == p.row
		ls := style{fg: th.Text.fg, bg: th.Base.bg}
		if sel && a.tp.focus {
			ls = style{fg: th.Pane.fg, bg: th.Base.bg, bold: true, rev: true}
			f.fill(1, y, lab-1, 1, ls)
		} else if sel {
			ls.fg = th.Pane.fg
		}
		f.text(2, y, r.label, ls, lab-3)
		text, at, n, dim := value(r)
		vs := style{fg: th.Text.fg, bg: th.Base.bg}
		if dim {
			vs = th.Muted
		}
		vx := lab + 1
		if at >= 0 && n > 0 {
			ss := style{fg: accent.fg, bg: th.Base.bg}
			if dim {
				ss = th.Muted
			}
			f.text(vx, y, slider(at, 0, n, sw), ss, sw)
			vx += sw + 1
		}
		f.text(vx, y, text, vs, w-vx)
		a.spRowHit(0, y, w, i)
	}
	if h > 4 {
		f.text(0, h-1, songHint(rows[p.row]), th.Muted, w)
	}
}

func songHint(r spRow) string {
	switch r.kind {
	case spTempo:
		return "←→ 1 bpm · Shift 10 · ⏎ type it"
	case spTime:
		return "←→ 4/4, 3/4, 6/8… · ⏎ type it · x back to 4/4"
	case spChords:
		return "⏎ type them, one a bar: Gm Eb Cm D · x none"
	case spStyle:
		return "←→ the drummer's style, or none · ⏎ choose"
	case spBusy:
		return "←→ how much the drummer plays"
	case spFill:
		return "←→ a fill every 2, 4, 8 or 16 bars, or none"
	case spDrummer:
		return "⏎ type: trap, busy 0.8, fill every 4 · ←→ style · x as everywhere"
	}
	return ""
}

// songNow is what the set says of its song as it stands now (see look).
func (a *App) songNow() glicol.SongLook { return glicol.Parse(a.ed.Text()).SongLook() }

// spPut writes a line about the whole song and says so.
func (a *App) spPut(have int, text, said string) {
	r := a.rewriting()
	r.PutTop(have, text)
	a.arranged(r, nil, said)
}

func (a *App) spSetTempo(bpm float64) {
	l := a.songNow()
	bpm = math.Max(20, math.Min(400, bpm))
	a.spPut(l.TempoLine, "bpm "+num(bpm), num(bpm)+" bpm")
}

func (a *App) spSetTime(sig string) {
	l := a.songNow()
	num, den, _ := strings.Cut(strings.TrimSpace(sig), "/")
	n, err1 := strconv.Atoi(num)
	d, err2 := strconv.Atoi(den)
	if err1 != nil || err2 != nil || score.GoodTime(n, d) != nil {
		a.say("a time signature is like 3/4 or 6/8", true)
		return
	}
	text := fmt.Sprintf("time %d/%d", n, d)
	if n == 4 && d == 4 {
		text = ""
	}
	a.spPut(l.TimeLine, text, fmt.Sprintf("%d/%d", n, d))
}

func (a *App) spSetChords(where, chords string) {
	l := a.songNow()
	chords = strings.TrimSpace(chords)
	text, said := "", "no chords"
	if chords != "" {
		text, said = glicol.ChordsText(where, chords), "chords "+chords
	}
	if where != "" {
		said = where + ": " + said
	}
	a.spPut(ruleLine(l.Chords[where]), text, said)
}

// spSetDrummer writes the drummer's line for where: style "" takes it out.
// The drums the line names by other names stay.
func (a *App) spSetDrummer(where, style string, busy float64, fill int) {
	a.spPutDrummer(where, style, busy, fill, a.songNow().Drummer[where])
}

// spPutDrummer is spSetDrummer with the drums that named names.
func (a *App) spPutDrummer(where, style string, busy float64, fill int, named *score.Rule) {
	was := a.songNow().Drummer[where]
	text, said := "", "no drummer"
	if style != "" {
		text = glicol.DrummerText(where, style, busy, fill, named)
		said = strings.TrimPrefix(text, where+" ")
	}
	if where != "" {
		said = where + ": " + said
	}
	a.spPut(ruleLine(was), text, said)
}

// spTyped reads a drummer typed for a section: trap, busy 0.8, fill every 4.
func (a *App) spTyped(where, typed string) {
	typed = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(typed), "drummer "))
	r, ok := score.ReadLine(score.Line{Text: "drummer " + typed})
	if !ok || r.Err != "" || r.Kind != score.KindDrummer {
		a.say(score.HowDrummer(), true)
		return
	}
	named := &r
	if len(r.Drums) == 0 {
		named = a.songNow().Drummer[where]
	}
	a.spPutDrummer(where, r.How, r.Busy, r.Fill, named)
}

func (a *App) spChange(set *glicol.Set, l glicol.SongLook, r spRow, d int, big bool) {
	every := l.Drummer[""]
	switch r.kind {
	case spTempo:
		by := float64(d)
		if big {
			by *= 10
		}
		a.spSetTempo(math.Round(a.baseTempo(&set.Set)) + by)
	case spTime:
		a.spSetTime(cycle(songTimes, fmt.Sprintf("%d/%d", l.Num, l.Den), d))
	case spStyle, spDrummer:
		now, busy, fill := "", 0.5, 0
		if dr := l.Drummer[r.where]; dr != nil {
			now, busy, fill = dr.How, dr.Busy, dr.Fill
		} else if every != nil {
			busy, fill = every.Busy, every.Fill
		}
		a.spSetDrummer(r.where, cycle(append([]string{""}, score.Styles()...), now, d), busy, fill)
	case spBusy:
		a.spSetDrummer("", every.How, stepped(every.Busy, 0.1*float64(d), 0, 1), every.Fill)
	case spFill:
		a.spSetDrummer("", every.How, every.Busy, cycle(songFills, every.Fill, d))
	default:
		a.say(songHint(r), false)
	}
}

func (a *App) spEnter(set *glicol.Set, l glicol.SongLook, r spRow) {
	switch r.kind {
	case spTempo:
		a.cpAsk("the tempo, in bpm: ", num(a.baseTempo(&set.Set)), func(s string) {
			if v, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && v > 0 && !math.IsInf(v, 0) {
				a.spSetTempo(v)
			} else {
				a.say("a tempo is a number, like 120", true)
			}
		})
	case spTime:
		a.cpAsk("the time signature: ", fmt.Sprintf("%d/%d", l.Num, l.Den), func(s string) { a.spSetTime(s) })
	case spChords:
		label := "the chords, one a bar: "
		if r.where != "" {
			label = "the chords in " + r.where + ", one a bar: "
		}
		a.cpAsk(label, glicol.ChordsOf(l.Chords[r.where]), func(s string) {
			if c, ok := score.ReadLine(score.Line{Text: "chords " + s}); !ok || c.Err != "" {
				a.say(score.HowChords, true)
				return
			}
			a.spSetChords(r.where, s)
		})
	case spStyle:
		now, busy, fill := "", 0.5, 0
		if d := l.Drummer[""]; d != nil {
			now, busy, fill = d.How, d.Busy, d.Fill
		}
		a.cpPick("The drummer's style", "↑↓ and Enter · Esc cancels", append([]string{""}, score.Styles()...), now, func(c string) string {
			if c == "" {
				return "no drummer"
			}
			return c
		}, func(c string) {
			a.spSetDrummer("", strings.TrimSpace(c), busy, fill)
		})
	case spDrummer:
		now := ""
		if d := l.Drummer[r.where]; d != nil {
			now = drummerSaid(d)
		}
		a.cpAsk("the drummer in "+r.where+": ", now, func(s string) { a.spTyped(r.where, s) })
	default:
		a.spChange(set, l, r, 1, false)
	}
}

func (a *App) spClear(r spRow) {
	switch r.kind {
	case spTime:
		a.spSetTime("4/4")
	case spChords:
		a.spSetChords(r.where, "")
	case spStyle, spBusy, spFill:
		a.spSetDrummer("", "", 0, 0)
	case spDrummer:
		a.spSetDrummer(r.where, "", 0, 0)
	}
}

// songKey is a key while the song panel has the keys.
func (a *App) songKey(k key) {
	switch {
	case k.kind == kEsc:
		a.tp.focus = false
		a.say("keys back to the editor", false)
		return
	case k.kind == kCtrl:
		a.ctrlKey(k.r)
		return
	}
	set := glicol.Parse(a.ed.Text())
	l := set.SongLook()
	rows := songRows(l)
	p := &a.sp
	p.row = max(0, min(p.row, len(rows)-1))
	move := func(d int) {
		for i := p.row + d; i >= 0 && i < len(rows); i += d {
			if rows[i].kind != spHead {
				p.row = i
				return
			}
		}
	}
	r := rows[p.row]
	switch {
	case k.kind == kUp:
		move(-1)
	case k.kind == kDown:
		move(1)
	case k.kind == kLeft:
		a.spChange(set, l, r, -1, k.shift)
	case k.kind == kRight:
		a.spChange(set, l, r, 1, k.shift)
	case k.kind == kEnter:
		a.spEnter(set, l, r)
	case k.kind == kRune && !k.alt && k.r == 'x':
		a.spClear(r)
	}
	// a row may have gone with its line: stay on a row
	if rows = songRows(glicol.Parse(a.ed.Text()).SongLook()); p.row >= len(rows) || rows[min(p.row, len(rows)-1)].kind == spHead {
		p.row = slices.IndexFunc(rows, func(r spRow) bool { return r.kind == spStyle })
	}
}

func (a *App) spRowHit(x, y, w, row int) {
	a.onHit(x, y, w, 1, func(e mouseEv) bool {
		d := e.wheel()
		if d == 0 && e.btn != mLeft && e.btn != mRight {
			return false
		}
		a.sp.row = row
		switch {
		case d != 0:
			a.songKey(kk(upDown(d, kRight, kLeft)))
		case e.btn == mLeft && e.clicks == 2:
			a.songKey(kk(kEnter))
		}
		return true
	})
}
