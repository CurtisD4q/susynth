package ui

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/live"
	"github.com/susynth/susynth-glicol/internal/midi"
)

// How the MIDI device looks.
//
// It is drawn as the hardware it stands for: a keyboard of ivory and
// ebony keys with no gaps, pads as tiles, faders with a track and a cap.
// Over that, a little of the machine room: a key or a pad that is played
// lights in the theme's accent and fades, values read as on a display,
// thin broken rules part the sections, and a lamp for each controller
// flickers when it sends. Every colour but the keys' own is the theme's.
//
// One drawing serves every size. The same piano, tiles and faders are
// laid out small beside the code, large on the MIDI page and each in a
// window of its own; where there is not room for one, its plain rows are
// drawn instead.

// vdClock is the time the device's lights go by.
var vdClock = time.Now

// vdSeen is what has come in by MIDI lately, for the lights: kept as it
// arrives (on MIDI's own goroutine) and read when the device is drawn.
type vdSeen struct {
	mu    sync.Mutex
	notes [128]vdLit
	pads  [vdPads]time.Time
	ports map[string]time.Time
}

// vdLit is a note that was played: when, how hard, and for how long it
// is shown (a terminal is not told when a key comes up).
type vdLit struct {
	at  time.Time
	vel int
	dur time.Duration
}

// saw takes note of a message for the lights.
func (s *vdSeen) saw(port string, m midi.Message, hold time.Duration) {
	if len(m.Values) != 2 {
		return
	}
	now := vdClock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ports == nil {
		s.ports = map[string]time.Time{}
	}
	s.ports[port] = now
	if m.Kind != "note_on" || m.Values[1] == 0 || m.Values[0] < 0 || m.Values[0] > 127 {
		return
	}
	if i := m.Values[0] - vdPadNote; m.Channel == live.DrumChannel && i >= 0 && i < vdPads {
		s.pads[i] = now
		return
	}
	s.notes[m.Values[0]] = vdLit{now, m.Values[1], hold}
}

// level is how brightly note is lit now, from 0 to 1: as hard as it was
// played, fading over its length.
func (s *vdSeen) level(note int, now time.Time) float64 {
	s.mu.Lock()
	l := s.notes[note]
	s.mu.Unlock()
	if l.at.IsZero() || l.dur <= 0 {
		return 0
	}
	left := 1 - float64(now.Sub(l.at))/float64(l.dur)
	if left <= 0 {
		return 0
	}
	return (0.35 + 0.65*float64(l.vel)/127) * (0.4 + 0.6*left)
}

// padLit is whether pad i was hit a moment ago.
func (s *vdSeen) padLit(i int, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.pads[i].IsZero() && now.Sub(s.pads[i]) < 300*time.Millisecond
}

// sending is whether port sent something a moment ago.
func (s *vdSeen) sending(port string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.ports[port]
	return ok && now.Sub(t) < 300*time.Millisecond
}

// ---- colours ------------------------------------------------------------

// mixc is colour a with t of colour b in it.
func mixc(a, b int32, t float64) int32 {
	x, y := rgbOf(a), rgbOf(b)
	var c [3]int
	for i := range c {
		c[i] = int(float64(x[i]) + (float64(y[i])-float64(x[i]))*t + 0.5)
	}
	return rgb(c)
}

// vdPal are the device's colours: the keys' own, and the theme's.
type vdPal struct {
	accent, second int32 // what is played by hand, and what the chain plays itself
	ivory, ebony   int32
	seam           int32 // the line between two white keys
	tile, tileFg   int32 // a pad
	text, muted    int32
	warn           int32
	bg             int32 // the cells' own background: the terminal's
	page           int32 // the page's colour, to mix others with
}

func (a *App) vdPal() vdPal {
	th := a.th
	p := vdPal{accent: th.Pane.fg, second: th.String.fg, text: th.Text.fg, muted: th.Muted.fg, warn: th.GutterErr.fg, bg: th.Base.bg,
		page: th.Select.fg, tileFg: th.Text.fg}
	if th.Base.bg >= 0 {
		p.page = th.Base.bg
	}
	// a pad is a shade off the page (not the cursor row's colour, which
	// the screen takes for the cursor's row wherever it is)
	p.tile = mixc(p.page, th.Text.fg, 0.16)
	p.ivory = mixc(rgb([3]int{238, 232, 216}), th.Text.fg, 0.12)
	p.ebony = mixc(rgb([3]int{22, 22, 28}), th.Pane.fg, 0.08)
	p.seam = mixc(p.ivory, p.ebony, 0.45)
	return p
}

// ---- what a pad or fader does -------------------------------------------

// vdBound is what a pad or fader does, and where that is said.
type vdBound struct {
	does  string // "—" for nothing
	src   string // set, snd (the sound file), all (learnt for every song), or ""
	tag   string // where the control is on another controller, from the sound file
	clash string // why another line for it does nothing
	m     glicol.MidiMap
	ok    bool
}

// vdBoundOf is what pad or fader sel (pads first) does.
func (a *App) vdBoundOf(hw *heardWiring, sel int) vdBound {
	cc, number, kind := sel >= vdPads, vdPadNote+sel, "note"
	if cc {
		number, kind = vdFaderCC+sel-vdPads, "cc"
	}
	b := vdBound{does: "—"}
	if m, ok := vdMapOf(hw.set, sel); ok {
		b.m, b.ok, b.does, b.src = m, true, m.Text(), "set"
		if hw.first > 0 && m.Line >= hw.first {
			b.src = "snd"
			if tag := a.sound.Tag(cc, number, m.Channel); !strings.HasSuffix(tag, "MIDI device") {
				b.tag = tag
			}
		}
	} else if cc {
		if t := a.vdLearnt(sel - vdPads); t != "" {
			b.does, b.src = t+" (learnt)", "all"
		}
	}
	for _, h := range hw.hidden {
		if strings.HasPrefix(h.Text, "midi "+kind+" "+strconv.Itoa(number)+" ") {
			line, _, _ := strings.Cut(h.Text, " is not used: ")
			b.clash = "the sound file's line " + strconv.Itoa(h.Line) + " (" + line + ") does nothing"
		}
	}
	if b.ok && cc && b.clash == "" {
		if t := a.vdLearnt(sel - vdPads); t != "" {
			b.clash = "learnt for every song (" + t + "): the song's line wins"
		}
	}
	return b
}

// vdDoes is what pad or fader sel does, or "—".
func (a *App) vdDoes(sel int) string { return a.vdBoundOf(a.heard(), sel).does }

// real is the number a fader at value (0-127) puts in the code, for a
// fader that sets one: "" for any other.
func (b vdBound) real(value int) string {
	if !b.ok || b.m.Do != "sets" {
		return ""
	}
	return strconv.FormatFloat(b.m.From+(b.m.To-b.m.From)*float64(value)/127, 'g', 4, 64)
}

// wrap2 is s on two lines of at most w cells, the second cut with an …
// if it must be.
func wrap2(s string, w int) (string, string) {
	r := []rune(s)
	if w <= 0 {
		return "", ""
	}
	if len(r) <= w {
		return s, ""
	}
	cut := w
	for i := w; i > w/3; i-- {
		if r[i] == ' ' {
			cut = i
			break
		}
	}
	one, two := strings.TrimSpace(string(r[:cut])), []rune(strings.TrimSpace(string(r[cut:])))
	if len(two) > w {
		two = append(two[:w-1], '…')
	}
	return one, string(two)
}

// ---- the header ---------------------------------------------------------

// vdRule draws a thin broken rule across row y, with a word on it.
func (a *App) vdRule(f *frame, y, w int, word string) {
	if y >= f.h {
		return
	}
	p := a.vdPal()
	f.text(0, y, strings.Repeat("┄", w), style{fg: mixc(p.muted, p.accent, 0.25), bg: p.bg, dim: true}, w)
	if word != "" {
		f.text(1, y, " "+word+" ", style{fg: p.accent, bg: p.bg, bold: true}, w-1)
	}
}

// vdGauge draws LABEL value and a strip of n cells with on of them lit
// (at alone lights only cell on-1), and returns where it ended.
func (a *App) vdGauge(f *frame, x, y, w int, label, value string, n, on int, at bool) int {
	p := a.vdPal()
	x = f.text(x, y, label+" ", style{fg: p.muted, bg: p.bg}, w-x)
	x = f.text(x, y, value+" ", style{fg: p.accent, bg: p.bg, bold: true}, w-x)
	for i := 0; i < n && x < w; i++ {
		lit := i < on
		if at {
			lit = i == on-1
		}
		st := style{fg: mixc(p.muted, p.page, 0.5), bg: p.bg, dim: true}
		if lit {
			st = style{fg: p.accent, bg: p.bg, bold: true}
		}
		f.put(x, y, '▮', st)
		x++
	}
	return x
}

// vdHeader draws what every device window starts with, on three rows:
// what the keys play (and the take being recorded), its settings as
// gauges, and a lamp for each controller.
func (a *App) vdHeader(f *frame, w int) {
	th, v, p := a.th, &a.vd, a.vdPal()
	head := style{fg: th.Pane.fg, bg: th.Base.bg, bold: true}
	now := vdClock()
	// the first row is under the pane's title bar, which says the same
	line := strings.ToUpper(a.vdHeading()) + " · " + a.deviceLine()
	if v.rec { // the badge pulses
		head.fg = p.warn
		head.bold = now.UnixMilli()/400%2 == 0
	}
	f.text(0, 0, line, head, w)
	if bpm := a.eng.BPM(); bpm > 0 {
		a.holdNs.Store(int64(max(250*time.Millisecond, time.Duration(vdLengths[v.length]*60/bpm*float64(time.Second)))))
	}
	// the settings
	length := strconv.FormatFloat(vdLengths[v.length], 'g', -1, 64)
	if w >= 58 {
		x := a.vdGauge(f, 0, 1, w, "OCT", strconv.Itoa(v.octave), 10, v.octave+2, true)
		x = a.vdGauge(f, x+2, 1, w, "VEL", fmt.Sprintf("%3d", v.velocity), 10, (v.velocity*10+63)/127, false)
		a.vdGauge(f, x+2, 1, w, "LEN", length, len(vdLengths), v.length+1, false)
	} else {
		x := f.text(0, 1, "oct ", th.Muted, w)
		x = f.text(x, 1, strconv.Itoa(v.octave), head2(p), w-x)
		x = f.text(x, 1, " · vel ", th.Muted, w-x)
		x = f.text(x, 1, strconv.Itoa(v.velocity), head2(p), w-x)
		x = f.text(x, 1, " · len ", th.Muted, w-x)
		f.text(x, 1, length, head2(p), w-x)
	}
	// the lamps, on a rule; a take being recorded runs along it
	a.vdRule(f, 2, w, "")
	if v.rec {
		done := (a.heardBeat() - v.recFrom) / float64(4*glicol.MaxTakeBars)
		f.text(0, 2, strings.Repeat("━", max(0, min(w, int(done*float64(w)+0.5)))), style{fg: p.warn, bg: p.bg, bold: true}, w)
	}
	x := 1
	lamp := func(port, name string) {
		if x >= w-4 {
			return
		}
		st, r := style{fg: p.muted, bg: p.bg}, '○'
		if a.seen.sending(port, now) {
			st, r = style{fg: p.accent, bg: p.bg, bold: true}, '◉'
		}
		f.put(x, 2, ' ', st)
		f.put(x+1, 2, r, st)
		x = f.text(x+2, 2, " "+name+" ", style{fg: p.muted, bg: p.bg}, w-x-2)
	}
	lamp(midi.DevicePort, "keys")
	if a.midiPorts != nil {
		for _, port := range a.midiPorts() {
			lamp(port, port)
		}
	}
}

func head2(p vdPal) style { return style{fg: p.accent, bg: p.bg, bold: true} }

// vdRange is the line under a keyboard: the notes its letters reach.
func (a *App) vdRange() string {
	v := &a.vd
	from, to := 12*(v.octave+1), 12*(v.octave+1)+len(vdKeys)-1
	line := fmt.Sprintf(" %s to %s", noteName(max(from, 0)), noteName(min(to, 127)))
	if v.last != "" {
		line += " · last " + v.last
	}
	return line
}

// ---- the keyboard -------------------------------------------------------

// vdWhite and vdBlack are the letters of the piano's keys: the black key
// after white key i is vdBlack[i], where there is one.
var (
	vdWhite = []rune("asdfghjkl;")
	vdBlack = map[int]rune{0: 'w', 1: 'e', 3: 't', 4: 'y', 5: 'u', 7: 'o', 8: 'p'}
)

// whiteSemis are the white keys of an octave, in semitones from its C.
var whiteSemis = [7]int{0, 2, 4, 5, 7, 9, 11}

// chainNotes are the notes the chains the keys play are sounding now, of
// themselves: the keyboard shows them dimly, to play along to.
func (a *App) chainNotes(set *glicol.Set) map[int]bool {
	if len(set.MidiPlays) == 0 || !a.playing() {
		return nil
	}
	rv := a.eng.Roll(0.5, 0.5)
	out := map[int]bool{}
	for _, n := range rv.Notes {
		if n.At > rv.Now || n.End <= rv.Now || n.Drum != "" {
			continue
		}
		for _, p := range set.MidiPlays {
			if n.Name == p.Chain {
				out[int(n.Note+0.5)] = true
			}
		}
	}
	return out
}

// drawPiano draws a piano of rows rows at x0, y0, in at most w cells,
// with a row under it that names each C: white keys side by side with a
// seam between, black keys over the seams, the letters that play them on
// the keys. It starts on the C the letter a plays and goes on past the
// letters as far as there is room, to three octaves. It reports false,
// having drawn nothing, when there is no room for a piano.
func (a *App) drawPiano(f *frame, x0, y0, w, rows int, set *glicol.Set) bool {
	v, p := &a.vd, a.vdPal()
	kw, n := 0, 0
	// two octaves and more where a key can be three cells wide; else the
	// letters' ten keys and what fits beside them, at the widest key
	for _, least := range []int{15, len(vdWhite)} {
		for _, k := range []int{4, 3} {
			if kw == 0 && w/k >= least {
				kw, n = k, min(w/k, 22)
			}
		}
	}
	if kw == 0 && w/2 >= len(vdWhite) {
		kw, n = 2, min(w/2, 22)
	}
	if kw == 0 || rows < 2 || y0+rows >= f.h {
		return false
	}
	bw, blackH := 2, max(1, rows*3/5)
	if kw == 2 {
		bw = 1
	}
	now, own := vdClock(), a.chainNotes(set)
	base := 12 * (v.octave + 1)
	shade := func(key int32, note int) int32 {
		if note > 127 {
			return mixc(key, p.muted, 0.6) // past the last MIDI note: there, and not to be played
		}
		if l := a.seen.level(note, now); l > 0 {
			return mixc(key, p.accent, 0.25+0.75*l)
		}
		if own[note] {
			return mixc(key, p.second, 0.45)
		}
		return key
	}
	// the white keys
	for i := 0; i < n; i++ {
		note := base + 12*(i/7) + whiteSemis[i%7]
		x, bg := x0+i*kw, shade(p.ivory, note)
		f.fill(x, y0, kw, rows, style{fg: p.ebony, bg: bg})
		if i > 0 {
			for y := y0; y < y0+rows; y++ {
				f.put(x, y, '▏', style{fg: p.seam, bg: bg})
			}
		}
		if i < len(vdWhite) && note <= 127 {
			r := vdWhite[i]
			st := style{fg: p.ebony, bg: bg, bold: true}
			if r == v.lastKey {
				st.fg = mixc(p.accent, p.ebony, 0.35)
			}
			f.put(x+kw/2, y0+rows-1, r, st)
			a.vdKeyArea(x, y0, kw, rows, r)
		}
	}
	// the black keys, over the seams
	for i := 0; i < n-1; i++ {
		if s := i % 7; s == 2 || s == 6 {
			continue // no black key between E and F, or B and C
		}
		note := base + 12*(i/7) + whiteSemis[i%7] + 1
		x, bg := x0+(i+1)*kw-bw/2, shade(p.ebony, note)
		if kw == 2 {
			x = x0 + i*kw + 1
		}
		f.fill(x, y0, bw, blackH, style{fg: p.ivory, bg: bg})
		if r, ok := vdBlack[i]; ok && i < len(vdWhite) && note <= 127 {
			st := style{fg: p.ivory, bg: bg, bold: true}
			if r == v.lastKey {
				st.fg = p.accent
			}
			f.put(x, y0+blackH-1, r, st)
			a.vdKeyArea(x, y0, bw, blackH, r)
		}
	}
	// the foot: a lit strip, and each C by its name
	y := y0 + rows
	f.text(x0, y, strings.Repeat("▀", n*kw), style{fg: mixc(p.ebony, p.accent, 0.3), bg: p.bg}, w)
	for i := 0; i < n; i += 7 {
		if c := base + 12*(i/7); c <= 127 {
			f.text(x0+i*kw, y, noteName(c), style{fg: p.muted, bg: p.bg}, w-i*kw)
		}
	}
	return true
}

// drawKeyRows is the keyboard as two rows of letters, y0 and y0+1: black
// keys above, white below. It is the keyboard where a piano has no room.
func (a *App) drawKeyRows(f *frame, w, h, y0 int) {
	th, v := a.th, &a.vd
	black := []rune("  w e   t y u   o p")
	white := []rune("a s d f g h j k l ;")
	for i, row := range [][]rune{black, white} {
		y := y0 + i
		if y >= h {
			break
		}
		for x, r := range row {
			if r == ' ' || 1+2*x >= w {
				continue
			}
			st := style{fg: th.Text.fg, bg: th.Base.bg}
			if i == 0 {
				st.fg = th.Muted.fg
			}
			if r == v.lastKey { // one cell lit: reversed, which the pages do not take for the cursor's row
				st = style{fg: th.Pane.fg, bg: th.Base.bg, bold: true, rev: true}
			}
			f.text(1+2*x, y, "["+string(r)+"]", st, 3)
			a.vdKeyArea(1+2*x, y, 2, 1, r)
		}
	}
}

// vdKeys draws the keyboard from row y0 in rows rows where it can be a
// piano, and as rows of letters where it cannot; it returns the row after.
func (a *App) vdKeysAt(f *frame, w, h, y0, rows int, set *glicol.Set) int {
	if a.drawPiano(f, 1, y0, w-2, rows, set) {
		return y0 + rows + 1
	}
	a.drawKeyRows(f, w, h, y0)
	if y0+2 < h {
		f.text(0, y0+2, a.vdRange(), a.th.Muted, w)
	}
	return y0 + 3
}

// ---- the pads -----------------------------------------------------------

// padState is what a pad's line is doing now: "on" or "off" for a pad
// that mutes a chain, "now" for the section that is playing, or "".
func (a *App) padState(b vdBound, view engine.View) string {
	switch {
	case !b.ok:
	case b.m.Do == "toggles":
		for _, t := range view.Tracks {
			if t.Name == b.m.Chain {
				if t.Mute {
					return "off"
				}
				return "on"
			}
		}
	case b.m.Do == "section" && a.seq != nil && a.seq.Song().Current == b.m.Section:
		return "now"
	}
	return ""
}

// srcMark is the few letters that say where a line is (set, snd, all),
// with a ! before them when another line for the control does nothing.
func srcMark(b vdBound) string {
	if b.clash != "" {
		return "!" + b.src
	}
	return b.src
}

// vdMark draws, at the right of row y, where b's line is said (in the
// warning colour when another line for the control does nothing), and
// returns the column it starts on: w when there is no mark.
func (a *App) vdMark(f *frame, y, w int, b vdBound, bg int32) int {
	mark := srcMark(b)
	if mark == "" || w < 24 {
		return w
	}
	p := a.vdPal()
	ms := style{fg: p.muted, bg: bg, dim: true}
	if b.clash != "" {
		ms = style{fg: p.warn, bg: bg, bold: true}
	}
	x := w - len(mark) - 1
	f.text(x, y, mark, ms, len(mark))
	return x
}

// drawPadTiles draws the pads from row y0 as two rows of four tiles, each
// ph rows high with a row between (2*ph+1 rows in all), and reports false
// when there is no room for them.
func (a *App) drawPadTiles(f *frame, w, h, y0, ph int, hw *heardWiring) bool {
	const cols = 4
	pw := (w - 1) / cols
	if pw < 9 || ph < 2 || y0+2*ph+1 > h {
		return false
	}
	v, p := &a.vd, a.vdPal()
	now, view := vdClock(), a.eng.Snapshot()
	for i := 0; i < vdPads; i++ {
		x, y, in := 1+(i%cols)*pw, y0+(i/cols)*(ph+1), pw-1 // a row left between the two rows of tiles
		b := a.vdBoundOf(hw, i)
		state := a.padState(b, view)
		bg, fg := p.tile, p.tileFg
		chosen := i == v.sel && a.tp.focus
		switch {
		case a.seen.padLit(i, now):
			bg, fg = p.accent, p.tile
		case state == "now":
			bg = mixc(p.tile, p.accent, 0.4)
		case chosen:
			bg = mixc(p.tile, p.accent, 0.22)
		}
		st := style{fg: fg, bg: bg}
		f.fill(x, y, in, ph, st)
		// its number, lit when chosen; where its line is, at the right
		num := style{fg: fg, bg: bg, bold: true}
		if chosen {
			num = style{fg: bg, bg: p.accent, bold: true}
			for r := 0; r < ph; r++ {
				f.put(x, y+r, '▌', style{fg: p.accent, bg: bg})
			}
		}
		f.text(x+1, y, strconv.Itoa(i+1)+" ", num, in-1)
		if mark := srcMark(b); mark != "" && in >= 10 {
			ms := style{fg: mixc(fg, bg, 0.45), bg: bg}
			if b.clash != "" {
				ms = style{fg: p.warn, bg: bg, bold: true}
			}
			f.text(x+in-len(mark)-1, y, mark, ms, len(mark))
		}
		// what it is doing now, beside its number
		if state != "" {
			word, ss := "● on", style{fg: p.accent, bg: bg, bold: true}
			switch state {
			case "off":
				word, ss = "○ off", style{fg: mixc(fg, bg, 0.4), bg: bg}
			case "now":
				word, ss = "▶", style{fg: fg, bg: bg, bold: true}
			}
			if in < 15 { // the lamp alone
				word = string([]rune(word)[:1])
			}
			f.text(x+4, y, word, ss, in-5)
		}
		// what it does, on the rows under: two where the tile has them
		ds := style{fg: fg, bg: bg}
		if !b.ok {
			ds.fg = mixc(fg, bg, 0.5)
		}
		one, two := wrap2(b.does, in-1)
		if ph == 2 && two != "" {
			r := []rune(b.does)
			one, two = string(r[:in-2])+"…", ""
		}
		f.text(x+1, y+1, one, ds, in-1)
		if ph > 2 {
			f.text(x+1, y+2, two, ds, in-1)
		}
		a.vdPadArea(x, y, in, ph, i)
	}
	return true
}

// drawPadRows is the pads as a list from row y0, where tiles have no room.
func (a *App) drawPadRows(f *frame, w, h int, hw *heardWiring, y0 int) {
	th, v := a.th, &a.vd
	for i := 0; i < vdPads; i++ {
		y := y0 + i
		if y >= h {
			return
		}
		st := style{fg: th.Text.fg, bg: th.Base.bg}
		if i == v.sel && a.tp.focus {
			st = th.CursorRow
			f.fill(0, y, w, 1, st)
		}
		x := f.text(1, y, fmt.Sprintf("%d", i+1), st, w-1)
		a.vdPadArea(0, y, w, 1, i)
		b := a.vdBoundOf(hw, i)
		ds := style{fg: th.Muted.fg, bg: st.bg}
		if b.ok {
			ds.fg = st.fg
		}
		f.text(x+2, y, b.does, ds, a.vdMark(f, y, w, b, st.bg)-x-3)
	}
}

// ---- the faders ---------------------------------------------------------

// vdShown is where fader i is drawn (0-127): where it is, but for a move
// that came from a controller, which it glides to.
func (a *App) vdShown(i int) int {
	v := &a.vd
	target := float64(v.faders[i])
	if d := target - v.shown[i]; d > 2 || d < -2 {
		v.shown[i] += d * 0.5
	} else {
		v.shown[i] = target
	}
	return int(v.shown[i] + 0.5)
}

// drawFadersUp draws the eight faders standing from row y0, rows rows
// high: a track with marks, a cap that carries the value, and under each
// its number and what it moves. It reports the row after them, or 0 when
// there is no room for them to stand.
func (a *App) drawFadersUp(f *frame, w, h, y0, rows int, hw *heardWiring) int {
	fw := (w - 1) / vdFaders
	if fw < 4 || rows < 4 || y0+rows+3 > h {
		return 0
	}
	v, p := &a.vd, a.vdPal()
	for i := 0; i < vdFaders; i++ {
		x := 1 + i*fw + fw/2 // the track's column
		val := a.vdShown(i)
		cap := (rows - 1) - (val*(rows-1)+63)/127 // the cap's row from the top
		on := vdPads+i == v.sel && a.tp.focus
		b := a.vdBoundOf(hw, vdPads+i)
		lit := p.accent
		if !b.ok && b.src == "" {
			lit = mixc(p.accent, p.muted, 0.6) // a fader that moves nothing yet
		}
		for r := 0; r < rows; r++ {
			switch {
			case r == cap:
				f.text(x-1, y0+r, fmt.Sprintf("%3d", v.faders[i]), style{fg: p.tile, bg: lit, bold: true}, 3)
			case r > cap:
				f.put(x, y0+r, '┃', style{fg: lit, bg: p.bg, bold: true})
			case r%3 == 0:
				f.put(x, y0+r, '┼', style{fg: p.muted, bg: p.bg, dim: true})
			default:
				f.put(x, y0+r, '│', style{fg: p.muted, bg: p.bg, dim: true})
			}
		}
		num := style{fg: p.text, bg: p.bg, bold: true}
		if on {
			num = style{fg: p.tile, bg: p.accent, bold: true}
		}
		f.text(x-1, y0+rows, " "+strconv.Itoa(i+1)+" ", num, 3)
		ds := style{fg: p.muted, bg: p.bg}
		if b.clash != "" {
			ds.fg = p.warn
		}
		one, two := wrap2(strings.TrimSuffix(b.does, " (learnt)"), fw-1)
		switch {
		case !b.ok && b.src == "":
			one, two = "·", ""
		case fw < 7: // no room to say it here: the list under the faders does
			one, two = "", ""
			if b.clash != "" {
				one = "!"
			}
		}
		f.text(1+i*fw+(fw-1-len([]rune(one)))/2, y0+rows+1, one, ds, fw-1)
		f.text(1+i*fw+(fw-1-len([]rune(two)))/2, y0+rows+2, two, ds, fw-1)
		a.vdFaderColumn(i, 1+i*fw, fw, x, y0, rows)
	}
	return y0 + rows + 3
}

// drawFaderRows is the faders lying down from row y0: a track, its cap,
// the value, what it moves and where that is said.
func (a *App) drawFaderRows(f *frame, w, h int, hw *heardWiring, y0 int) {
	th, v, p := a.th, &a.vd, a.vdPal()
	const cells = 12
	for i := 0; i < vdFaders; i++ {
		y := y0 + i
		if y >= h {
			return
		}
		st := style{fg: th.Text.fg, bg: th.Base.bg}
		if vdPads+i == v.sel && a.tp.focus {
			st = th.CursorRow
			f.fill(0, y, w, 1, st)
		}
		x := f.text(1, y, fmt.Sprintf("%d", i+1), st, w-1)
		a.vdFaderHit(y, w, i, x+1, cells)
		at := (a.vdShown(i)*(cells-1) + 63) / 127 // the cap's cell
		x++
		for c := 0; c < cells && x+c < w; c++ {
			switch {
			case c == at:
				f.put(x+c, y, '█', style{fg: p.accent, bg: st.bg, bold: true})
			case c < at:
				f.put(x+c, y, '━', style{fg: p.accent, bg: st.bg, bold: true})
			default:
				f.put(x+c, y, '─', style{fg: p.muted, bg: st.bg, dim: true})
			}
		}
		x = f.text(x+cells, y, fmt.Sprintf(" %3d", v.faders[i]), style{fg: p.accent, bg: st.bg, bold: true}, w-x-cells)
		b := a.vdBoundOf(hw, vdPads+i)
		ds := style{fg: th.Muted.fg, bg: st.bg}
		if b.ok || b.src != "" {
			ds.fg = st.fg
		}
		does := b.does
		if r := b.real(v.faders[i]); r != "" {
			does += " · " + r
		}
		if b.tag != "" {
			does += " · " + b.tag
		}
		f.text(x+2, y, does, ds, a.vdMark(f, y, w, b, st.bg)-x-3)
	}
}

// ---- takes, and the keys ------------------------------------------------

// drawTakes draws, on row y, the takes of the chain the keys play: each
// by its number, the one in use lit, and what the log says of that one.
func (a *App) drawTakes(f *frame, y, w int, set *glicol.Set) {
	if y >= f.h || y < 0 {
		return
	}
	p := a.vdPal()
	x := f.text(1, y, "takes ", style{fg: p.muted, bg: p.bg}, w-1)
	if len(set.MidiPlays) == 0 {
		f.text(x, y, "m says which chain the keys play", style{fg: p.muted, bg: p.bg, dim: true}, w-x)
		return
	}
	chain := set.MidiPlays[0].Chain
	takes, now := set.PlayedTakes(chain)
	if len(takes) == 0 {
		f.text(x, y, chain+" has none yet · r records one", style{fg: p.muted, bg: p.bg, dim: true}, w-x)
		return
	}
	for _, t := range takes {
		st := style{fg: p.muted, bg: p.bg}
		if t.N == now {
			st = style{fg: p.tile, bg: p.accent, bold: true}
		}
		x = f.text(x, y, " "+strconv.Itoa(t.N)+" ", st, w-x)
	}
	if a.sound != nil {
		for _, t := range a.sound.Takes {
			if t.Chain == chain && t.N == now {
				f.text(x+1, y, fmt.Sprintf("%d notes · %d bars · %s · %s", t.Notes, t.Bars, t.Device, t.When), style{fg: p.muted, bg: p.bg}, w-x-1)
			}
		}
	}
}

// vdHelp are the device's keys, in full: ? shows them.
var vdHelp = []string{
	"a s d f g h j k l ;   the white keys · w e t y u o p the black",
	"z x   octave down, up",
	"c v   softer, louder",
	"b n   shorter, longer notes",
	"m     which chain the keys play",
	"r     record a take · Space stops",
	", .   the take before, after",
	"1-8   hit a pad",
	"←→    choose a pad or fader · ↑↓ move a fader",
	"Enter say what the pad or fader does",
	"q     the least delay · / time a key",
	"?     these keys, and back",
}

// vdKeysLine is the keys on one row, the last.
const vdKeysLine = " ? keys · m plays · r rec · , . takes · Enter does"

// drawHelp draws the keys in full from row y0, in place of the device.
func (a *App) drawHelp(f *frame, w, h, y0 int) {
	a.vdRule(f, y0, w, "KEYS")
	for i, l := range vdHelp {
		if y0+1+i >= h {
			return
		}
		f.text(1, y0+1+i, l, a.th.Muted, w-1)
	}
}

// vdFoot draws the last rows of a device: the takes, and the keys on one
// row, where there is room under row y.
func (a *App) vdFoot(f *frame, w, h, y int, set *glicol.Set) {
	if a.vd.shared { // the three side by side have one foot between them
		return
	}
	if y+1 < h-1 {
		a.drawTakes(f, y+1, w, set)
	}
	if y < h-1 {
		f.text(0, h-1, vdKeysLine, style{fg: a.th.Muted.fg, bg: a.th.Base.bg, dim: true}, w)
	}
}

// ---- the windows --------------------------------------------------------

// vdTop is the row a device's own drawing starts on, under its header.
const vdTop = 3

// drawKeyboard is the keyboard's window.
func (a *App) drawKeyboard(f *frame, w, h int) {
	a.vdHeader(f, w)
	hw := a.heard()
	if a.vd.help {
		a.drawHelp(f, w, h, vdTop)
		return
	}
	y := a.vdKeysAt(f, w, h, vdTop, max(3, min(7, h-10)), hw.set)
	if y < h {
		f.text(0, y, a.vdRange(), a.th.Muted, w)
	}
	a.vdFoot(f, w, h, y+1, hw.set)
}

// drawPadGrid is the pads' window.
func (a *App) drawPadGrid(f *frame, w, h int) {
	a.vdHeader(f, w)
	hw := a.heard()
	if a.vd.help {
		a.drawHelp(f, w, h, vdTop)
		return
	}
	y := vdTop
	switch {
	case a.drawPadTiles(f, w, h-2, y, 4, hw):
		y += 9
	case a.drawPadTiles(f, w, h-2, y, 3, hw):
		y += 7
	case a.drawPadTiles(f, w, h-1, y, 2, hw):
		y += 5
	default:
		a.drawPadRows(f, w, h, hw, y)
		y += vdPads
	}
	if b := a.vdBoundOf(hw, a.vd.sel); a.vd.sel < vdPads && b.clash != "" && y+1 < h-1 {
		f.text(1, y+1, "! "+b.clash, style{fg: a.vdPal().warn, bg: a.th.Base.bg}, w-1)
		y++
	}
	a.vdFoot(f, w, h, y, hw.set)
}

// drawFaderBank is the faders' window.
func (a *App) drawFaderBank(f *frame, w, h int) {
	a.vdHeader(f, w)
	hw := a.heard()
	if a.vd.help {
		a.drawHelp(f, w, h, vdTop)
		return
	}
	y := a.drawFadersUp(f, w, h, vdTop, min(12, h-vdTop-vdFaders-6), hw)
	if y == 0 {
		a.drawFaderRows(f, w, h, hw, vdTop)
		a.vdFoot(f, w, h, vdTop+vdFaders, hw.set)
		return
	}
	// under them, each in full: what it moves, the number it sets, where its line is
	th, v := a.th, &a.vd
	y++
	for i := 0; i < vdFaders && y < h-1; i++ {
		b := a.vdBoundOf(hw, vdPads+i)
		st := style{fg: th.Muted.fg, bg: th.Base.bg}
		if b.ok || b.src != "" {
			st.fg = th.Text.fg
		}
		if vdPads+i == v.sel && a.tp.focus {
			st = th.CursorRow
			f.fill(0, y, w, 1, st)
		}
		does := b.does
		if r := b.real(v.faders[i]); r != "" {
			does += " · " + r
		}
		if b.tag != "" {
			does += " · " + b.tag
		}
		f.text(1, y, fmt.Sprintf("%d  %s", i+1, does), st, a.vdMark(f, y, w, b, st.bg)-2)
		a.vdFaderPick(y, w, i)
		y++
	}
	if y < h-1 && !v.shared {
		f.text(0, h-1, " ←→ choose · ↑↓ move · Enter what it moves · ? keys", style{fg: th.Muted.fg, bg: th.Base.bg, dim: true}, w)
	}
}

// drawDeviceAll is the three together: the small device.
func (a *App) drawDeviceAll(f *frame, w, h int) {
	a.vdHeader(f, w)
	hw := a.heard()
	if a.vd.help {
		a.drawHelp(f, w, h, vdTop)
		return
	}
	rows, ph := 4, 3
	if h < 29 {
		rows, ph = 3, 2
	}
	y := a.vdKeysAt(f, w, h, vdTop, rows, hw.set)
	a.vdRule(f, y, w, "PADS")
	y++
	if a.drawPadTiles(f, w, h, y, ph, hw) {
		y += 2*ph + 1
	} else {
		a.drawPadRows(f, w, h, hw, y)
		y += vdPads
	}
	a.vdRule(f, y, w, "FADERS")
	a.drawFaderRows(f, w, h, hw, y+1)
	a.vdFoot(f, w, h, y+1+vdFaders, hw.set)
}
