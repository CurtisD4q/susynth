package ui

import (
	"fmt"
	"strconv"
	"strings"

	txt "github.com/CurtisD4q/min-base/text"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// The arrangement is the song as a grid in the pane beside the code: a
// column for each section, with its bars, tempo, key and level, and a row for
// each chain, marked where it plays. Every change is written into the
// set's section lines (glicol/arrange.go), so the grid is the code read
// another way, and the code is still the song.

// arrangePane is the cursor in the arrangement.
type arrangePane struct {
	col, row int // the section; 0 bars, 1 tempo, 2 key, 3 level, then the chains
	left     int // the first section shown
}

const (
	arrBars = iota
	arrTempo
	arrKey
	arrLevel
	arrChains // the first chain's row
)

const arrangeHints = "arrows move  ␣ in/out  + - change  ⏎ type  n new  x delete  < > order  r name  g go  l loop  Esc back"

// showArrange (Alt+A) puts the arrangement in the pane and gives it the keys.
func (a *App) showArrange() {
	if a.page != pagePlay {
		a.gotoPage(pagePlay)
	}
	a.setCodeOnly(false)
	a.side, a.tp.focus = sideArrange, true
	set := glicol.Parse(a.ed.Text())
	if len(set.Song.Sections) == 0 {
		a.say("the arrangement: this set has no sections yet · n makes the first, of every chain · Esc gives the keys back", false)
		return
	}
	a.say("the arrangement has the keys: Space puts a chain in or out of a section · Esc gives them back", false)
}

// baseTempo is the tempo of a section with none of its own.
func (a *App) baseTempo(set *glicol.Set) float64 {
	if set.Tempo > 0 {
		return set.Tempo
	}
	return a.eng.BPM()
}

func clockText(seconds float64) string {
	s := int(seconds + 0.5)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// arrangeLine is what the pane's title bar says beside "Arrangement": the
// song's sections, bars and length.
func (a *App) arrangeLine() string {
	set := glicol.Parse(a.ed.Text())
	secs := set.Song.Sections
	if len(secs) == 0 {
		return "no sections yet · n makes the first"
	}
	line := fmt.Sprintf("%s · %d bars · %s", txt.Count(len(secs), "section"), set.Song.Bars(), clockText(set.Song.Seconds(a.baseTempo(set))))
	if set.Song.Repeat {
		line += " · goes round"
	}
	return line
}

func (a *App) drawArrange(f *frame, w, h int) {
	th := a.th
	set := glicol.Parse(a.ed.Text())
	secs := set.Song.Sections
	head := style{fg: th.Pane.fg, bg: th.Base.bg, bold: true}
	// the first row is under the pane's title bar, which says the same
	f.text(0, 0, "ARRANGEMENT · "+a.arrangeLine(), head, w)
	if len(secs) == 0 {
		f.text(0, 2, "This set has no sections: every chain plays all along.", th.Muted, w)
		f.text(0, 3, "Alt+A, then n, makes the first section.", th.Muted, w)
		return
	}
	base := a.baseTempo(set)
	p := &a.arr
	rows := arrChains + len(set.Heard)
	p.col = max(0, min(p.col, len(secs)-1))
	p.row = max(0, min(p.row, rows-1))
	label := 6
	for _, c := range set.Heard {
		label = max(label, len([]rune(c))+1)
	}
	label = min(label, max(6, w/3))
	// the sections that fit, with the cursor's among them
	widths := make([]int, len(secs))
	for i, s := range secs {
		widths[i] = max(len([]rune(s.Name)), 5) + 2
	}
	fits := func(from int) int {
		x, n := label, 0
		for i := from; i < len(secs) && x+widths[i] <= w; i++ {
			x += widths[i]
			n++
		}
		return max(n, 1)
	}
	p.left = max(0, min(p.left, p.col))
	for p.col >= p.left+fits(p.left) {
		p.left++
	}
	playing := ""
	if a.seq != nil {
		playing = a.seq.Song().Current
	}
	cell := func(x, y, cw int, text string, st style, sel bool) {
		if sel && a.tp.focus { // one cell lit: reversed, which the pages do not take for the cursor's row
			st = style{fg: th.Pane.fg, bg: th.Base.bg, bold: true, rev: true}
			f.fill(x, y, cw, 1, st)
		}
		pad := max(cw-1-len([]rune(text)), 0)
		f.text(x+pad, y, text, st, cw-pad)
	}
	labels := []string{"bars", "tempo", "key", "level"}
	for r := 0; r < rows && 2+r < h; r++ {
		var name string
		if r < arrChains {
			name = labels[r]
		} else {
			name = set.Heard[r-arrChains]
		}
		st := th.Muted
		if r >= arrChains {
			st = th.Text
		}
		f.text(0, 2+r, name, style{fg: st.fg, bg: th.Base.bg}, label-1)
	}
	x := label
	for i := p.left; i < p.left+fits(p.left) && i < len(secs); i++ {
		s, cw := secs[i], widths[i]
		st := style{fg: th.Text.fg, bg: th.Base.bg, bold: true}
		name := s.Name
		if s.Name == playing {
			st.fg = th.Pane.fg
			if len([]rune(name)) < cw-1 {
				name = "▶" + name
			}
		}
		if 1 < h {
			cell(x, 1, cw, name, st, false)
			a.arrCellHit(x, 1, cw, i, -1)
		}
		for r := 0; r < rows && 2+r < h; r++ {
			var text string
			st := style{fg: th.Text.fg, bg: th.Base.bg}
			switch r {
			case arrBars:
				text = strconv.Itoa(s.Bars)
			case arrTempo:
				text = strconv.FormatFloat(base, 'f', -1, 64)
				st.fg = th.Muted.fg // the set's
				if s.Tempo > 0 {
					text, st.fg = strconv.FormatFloat(s.Tempo, 'f', -1, 64), th.Text.fg
				}
			case arrKey:
				text, st.fg = "·", th.Muted.fg
				if s.Key != 0 {
					text, st.fg = fmt.Sprintf("%+d", s.Key), th.Text.fg
				}
			case arrLevel:
				text, st.fg = "·", th.Muted.fg
				if s.Level != 0 {
					text, st.fg = fmt.Sprintf("%+g", s.Level), th.Text.fg
				}
			default:
				text, st.fg = "·", th.Muted.fg
				if s.Plays(set.Heard[r-arrChains]) {
					text, st.fg = "■", th.Pane.fg
				}
			}
			cell(x, 2+r, cw, text, st, i == p.col && r == p.row)
			a.arrCellHit(x, 2+r, cw, i, r)
		}
		x += cw
	}
	if p.left+fits(p.left) < len(secs) && h > 1 {
		f.text(w-1, 1, "›", th.Muted, 1)
	}
}

// arranged writes a change to the arrangement and, while the set plays,
// runs it.
func (a *App) arranged(r *glicol.Rewrite, err error, said string) bool {
	if err != nil {
		a.say(err.Error(), true)
		return false
	}
	if !r.Changed() {
		return false
	}
	a.rewrite("", r)
	if a.seq != nil && a.seq.Running() {
		a.eval(false)
		said += " · " + a.heardWhen()
	}
	a.say(said, false)
	return true
}

// arrangeKey is a key while the arrangement has the keys.
func (a *App) arrangeKey(k key) {
	armed := a.ps.armed
	a.ps.armed = ""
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
	secs := set.Song.Sections
	isRune := func(rs string) bool { return k.kind == kRune && !k.alt && strings.ContainsRune(rs, k.r) }
	p := &a.arr
	if len(secs) == 0 {
		if isRune("n") {
			r, name, err := set.AddSection(0)
			a.arranged(r, err, "section "+name+": every chain, 8 bars")
		}
		return
	}
	p.col = max(0, min(p.col, len(secs)-1))
	rows := arrChains + len(set.Heard)
	p.row = max(0, min(p.row, rows-1))
	sec := secs[p.col]
	step := func(d int) {
		switch p.row {
		case arrBars:
			r, err := set.SetSectionBars(p.col, sec.Bars+d)
			a.arranged(r, err, fmt.Sprintf("%s: %d bars", sec.Name, sec.Bars+d))
		case arrTempo:
			bpm := sec.Tempo
			if bpm == 0 {
				bpm = a.baseTempo(set)
			}
			bpm = float64(int(bpm+0.5) + d)
			r, err := set.SetSectionTempo(p.col, bpm)
			a.arranged(r, err, fmt.Sprintf("%s: %v bpm", sec.Name, bpm))
		case arrKey:
			r, err := set.SetSectionKey(p.col, sec.Key+d)
			a.arranged(r, err, fmt.Sprintf("%s: its notes %+d semitones", sec.Name, sec.Key+d))
		case arrLevel:
			r, err := set.SetSectionLevel(p.col, sec.Level+float64(d))
			a.arranged(r, err, fmt.Sprintf("%s: %+g dB", sec.Name, sec.Level+float64(d)))
		}
	}
	switch {
	case k.kind == kLeft:
		p.col = max(p.col-1, 0)
	case k.kind == kRight:
		p.col = min(p.col+1, len(secs)-1)
	case k.kind == kUp:
		p.row = max(p.row-1, 0)
	case k.kind == kDown:
		p.row = min(p.row+1, rows-1)
	case k.kind == kHome:
		p.col = 0
	case k.kind == kEnd:
		p.col = len(secs) - 1
	case (k.kind == kEnter || isRune(" ")) && p.row >= arrChains:
		chain := set.Heard[p.row-arrChains]
		r, err := set.ToggleInSection(p.col, chain)
		how := " plays in "
		if sec.Plays(chain) {
			how = " is silent in "
		}
		a.arranged(r, err, chain+how+sec.Name)
	case k.kind == kEnter || isRune(" "):
		a.arrSection = sec.Name
		switch p.row {
		case arrBars:
			a.startPrompt("arrbars", sec.Name+", bars: ", strconv.Itoa(sec.Bars))
		case arrTempo:
			was := ""
			if sec.Tempo > 0 {
				was = strconv.FormatFloat(sec.Tempo, 'f', -1, 64)
			}
			a.startPrompt("arrtempo", sec.Name+", tempo in bpm (nothing: the set's): ", was)
		case arrKey:
			a.startPrompt("arrkey", sec.Name+", semitones up or down (0: as written): ", fmt.Sprintf("%+d", sec.Key))
		case arrLevel:
			a.startPrompt("arrlevel", sec.Name+", dB up or down (0: as it is): ", fmt.Sprintf("%+g", sec.Level))
		}
	case isRune("+="):
		step(1)
	case isRune("-_"):
		step(-1)
	case isRune("0") && p.row == arrTempo:
		r, err := set.SetSectionTempo(p.col, 0)
		a.arranged(r, err, sec.Name+": the set's tempo")
	case isRune("0") && p.row == arrLevel:
		r, err := set.SetSectionLevel(p.col, 0)
		a.arranged(r, err, sec.Name+": its level as it is")
	case isRune("0") && p.row == arrKey:
		r, err := set.SetSectionKey(p.col, 0)
		a.arranged(r, err, sec.Name+": as written")
	case isRune("n"):
		r, name, err := set.AddSection(p.col)
		if a.arranged(r, err, "section "+name+", after "+sec.Name+" and like it") {
			p.col++
		}
	case isRune("x"):
		if len(secs) == 1 || a.sure(armed, "section:"+sec.Name, "Take the section "+sec.Name+" out of the song?", "x again takes the section "+sec.Name+" out (^Z brings it back)") {
			r, err := set.DeleteSection(p.col)
			a.arranged(r, err, "section "+sec.Name+" is out of the song")
		}
	case isRune("<,"):
		r, err := set.MoveSection(p.col, -1)
		if a.arranged(r, err, sec.Name+" plays earlier") {
			p.col--
		}
	case isRune(">."):
		r, err := set.MoveSection(p.col, 1)
		if a.arranged(r, err, sec.Name+" plays later") {
			p.col++
		}
	case isRune("r"):
		a.arrSection = sec.Name
		a.startPrompt("arrname", "call the section "+sec.Name+": ", sec.Name)
	case isRune("l"):
		r, err := set.SetSongRepeat(!set.Song.Repeat)
		said := "the song goes round again after its last section"
		if set.Song.Repeat {
			said = "the song stops after its last section"
		}
		a.arranged(r, err, said)
	case isRune("gG"):
		if a.seq == nil || !a.seq.Running() {
			a.say("nothing is playing: Alt+Enter runs the set", false)
			return
		}
		a.gotoSection(sec.Name, k.r == 'G')
	}
}

// arrangeTyped takes what was typed for a section's bars, tempo, key or name.
func (a *App) arrangeTyped(kind, typed string) {
	set := glicol.Parse(a.ed.Text())
	i := set.Song.Index(a.arrSection)
	if i < 0 {
		a.say("the song has no section called "+a.arrSection+" now", true)
		return
	}
	typed = strings.TrimSpace(typed)
	name := a.arrSection
	switch kind {
	case "arrbars":
		n, err := strconv.Atoi(typed)
		if err != nil {
			a.say("a section's bars are a whole number: 8", true)
			return
		}
		r, err := set.SetSectionBars(i, n)
		a.arranged(r, err, fmt.Sprintf("%s: %d bars", name, n))
	case "arrtempo":
		bpm := 0.0
		if typed != "" {
			v, err := songmodel.Number(typed)
			if err != nil {
				a.say("a tempo is a number of beats a minute: 132", true)
				return
			}
			bpm = v
		}
		r, err := set.SetSectionTempo(i, bpm)
		said := fmt.Sprintf("%s: %v bpm", name, bpm)
		if bpm == 0 {
			said = name + ": the set's tempo"
		}
		a.arranged(r, err, said)
	case "arrlevel":
		v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.ToLower(strings.TrimPrefix(typed, "+")), "db")), 64)
		if err != nil {
			a.say("a section's level is a number of dB: -6, +2, 0", true)
			return
		}
		r, err := set.SetSectionLevel(i, v)
		a.arranged(r, err, fmt.Sprintf("%s: %+g dB", name, v))
	case "arrkey":
		n, err := strconv.Atoi(strings.TrimPrefix(typed, "+"))
		if err != nil {
			a.say("a key is a whole number of semitones: +3, -2, 0", true)
			return
		}
		r, err := set.SetSectionKey(i, n)
		a.arranged(r, err, fmt.Sprintf("%s: its notes %+d semitones", name, n))
	case "arrname":
		r, err := set.RenameSection(i, typed)
		a.arranged(r, err, "section "+name+" is now "+typed)
	}
}
