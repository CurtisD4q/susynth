package ui

import (
	"fmt"
	mint "github.com/CurtisD4q/min-kit"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// The piano roll: a live, read-only view of what every loop plays. Time runs
// left to right with "now" a quarter in from the right, the notes to come
// beyond it (forecast from the seqs); pitched notes sit on a
// grid of whole octaves laid out from what the loops have played (see
// engine.RollSpan), so it stays put as notes come and go, and drums and
// samples get lanes of their own underneath. Each loop has its own colour.

var drumOrder = map[string]int{"bd": 0, "sn": 1, "cp": 2, "rim": 3, "hh": 4, "oh": 5, "tom": 6, "tom:4": 7, "tom:8": 8, "cb": 9}

// nextStep is the next row height, in semitones, that still divides an octave.
var nextStep = map[int]int{1: 2, 2: 3, 3: 4, 4: 6, 6: 12}

var pitchNames = [12]string{"c", "cs", "d", "eb", "e", "f", "fs", "g", "gs", "a", "bb", "b"}

func pitchName(n int) string { return fmt.Sprintf("%s%d", pitchNames[((n%12)+12)%12], n/12-1) }

func drumLabel(d string) string {
	switch {
	case d == "tom:4":
		return "tom2"
	case d == "tom:8":
		return "tom3"
	case len(d) > 0 && d[0] == '@':
		d = d[1:]
	}
	// a sample's own name, past the digits most of Glicol's drums begin
	// with: "sp.808sd" is sd
	d = strings.TrimPrefix(d, "sp.")
	if rest := strings.TrimLeft(d, "0123456789"); rest != "" {
		d = rest
	}
	if len(d) > 4 {
		d = d[:4]
	}
	return d
}

// laneLabels are the lanes' labels, made different where two would read
// the same: the second gets a 2 at its end, and so on.
func laneLabels(lanes []string) []string {
	out := make([]string, len(lanes))
	seen := map[string]int{}
	for i, d := range lanes {
		l := drumLabel(d)
		seen[l]++
		if n := seen[l]; n > 1 {
			l = cutRunes(l, 3) + strconv.Itoa(n)
		}
		out[i] = l
	}
	return out
}

// rollLay is where things go on the piano roll: the pitches shown (lo to
// hi, step semitones a row, in pitchRows rows) and the drum lanes under them.
type rollLay struct {
	pitched      bool
	lo, hi, step int
	pitchRows    int
	lanes        []string
	fold         bool // every drum on one row, with no rule over it (the short layout)
}

// rollLayoutFor is rollLayout, with fold putting every drum on one row
// and leaving out the rule between the notes and the drums: the roll's
// short layout, which keeps its rows for the pitches.
func rollLayoutFor(span engine.RollSpan, notes []engine.RollNote, rows int, fold bool) rollLay {
	all := engine.RollSpan{} // a copy: the notes in view are added to it
	all.Merge(span)
	for _, n := range notes { // in view, though maybe not yet in the record
		all.Add(n)
	}
	var lay rollLay
	for d := range all.Drums {
		lay.lanes = append(lay.lanes, d)
	}
	sort.Slice(lay.lanes, func(i, j int) bool {
		oi, iok := drumOrder[lay.lanes[i]]
		oj, jok := drumOrder[lay.lanes[j]]
		if iok != jok {
			return iok
		}
		if iok {
			return oi < oj
		}
		return lay.lanes[i] < lay.lanes[j]
	})
	lay.pitched = all.Pitched
	maxLanes := rows
	if lay.pitched {
		maxLanes = max(1, rows/3)
	}
	if fold && len(lay.lanes) > 0 {
		lay.fold, maxLanes = true, 1
	}
	if len(lay.lanes) > maxLanes {
		lay.lanes = lay.lanes[:maxLanes]
	}
	lay.pitchRows = rows
	if len(lay.lanes) > 0 {
		lay.pitchRows = rows - len(lay.lanes)
	}
	lay.step = 1
	if lay.pitched {
		// whole octaves: from the C at or below the lowest note to the B
		// above the highest
		lo, hi := all.Lo, all.Hi
		lo = int(math.Floor(float64(lo)/12)) * 12
		hi = int(math.Floor(float64(hi)/12))*12 + 11
		// a row covers 1, 2, 3, 4, 6 or 12 semitones: only those divide an
		// octave, so each C starts a row and the octave marks land on edges
		for (hi-lo)/lay.step+1 > lay.pitchRows && lay.step < 12 {
			lay.step = nextStep[lay.step]
		}
		hi = lo + ((hi-lo)/lay.step+1)*lay.step - 1                     // whole buckets
		if extra := lay.pitchRows - ((hi-lo)/lay.step + 1); extra > 0 { // spread spare rows above and below
			hi += (extra / 2) * lay.step
			lo -= (extra - extra/2) * lay.step
		}
		lay.lo, lay.hi = lo, hi
	}
	return lay
}

func (a *App) paintRoll(p *mint.Paint, v engine.View) {
	th := a.th
	w, h := p.Size()
	x, y := 0, 0
	f := onPaint{p} // rows are counted from 1 here, as a frame's are
	// The layout for the room (see sizes.go):
	//
	//	full    pitches named down the left, the drums in rows of their
	//	        own, the loops and their colours on the last row
	//	narrow  only each C is named, and the last row is the colours alone
	//	short   no last row, and every drum on one row
	//	tiny    a row a loop: when it plays, not what
	//
	// Short falls to a row a loop too when it has under five rows.
	size := mint.SizeOf(w, h, rollNarrowW, rollShortH)
	labelW, legend := 5, 1
	if size == mint.SizeNarrow || size == mint.SizeTiny {
		labelW = 3
	}
	if size == mint.SizeShort || size == mint.SizeTiny {
		legend = 0
	}
	byLoop := size == mint.SizeTiny || (size == mint.SizeShort && h < 5)
	if byLoop {
		labelW = max(2, min(7, w/4))
	}
	cols, rows := w-labelW, h-legend // the legend on the last row, h
	if cols < 4 || rows < 1 || (!byLoop && rows < 3) {
		f.text(x, y+1, "too small", th.Muted, w)
		return
	}
	cpb := 4 // columns per beat
	if cols < 28 {
		cpb = 2
	}
	nowCol, future := rollNow(cols, cpb)
	past := float64(nowCol) / float64(cpb)
	rv := a.eng.Roll(past+1, future+1)
	rv.Notes = append(rv.Notes, a.forecastNotes(rv, future+1)...)

	lay := rollLayoutFor(rv.Span, rv.Notes, rows, size == mint.SizeShort)
	if (!lay.pitched && len(lay.lanes) == 0) || (byLoop && len(v.Tracks) == 0) {
		first := 2
		if rows < 5 {
			first = 1
		}
		for i, l := range []string{"nothing playing", "notes appear here as your", a.w("[[{notes}s||{parts}]] play them")} {
			if first+i <= rows {
				f.text(x, y+first+i, l, th.Muted, w)
			}
		}
		if legend > 0 {
			a.drawRollLegend(f, x, y+h, w, v, size == mint.SizeFull)
		}
		return
	}
	pitched, hi, step, lanes, pitchRows := lay.pitched, lay.hi, lay.step, lay.lanes, lay.pitchRows
	loopRow := map[int]int{} // a row a loop: the row of each loop's number
	if byLoop {
		pitched, pitchRows, lanes = false, 0, nil
		for i, t := range v.Tracks {
			if i >= rows {
				break
			}
			loopRow[t.ID] = y + 1 + i
			lanes = append(lanes, t.Name)
		}
	}

	gx := x + labelW
	// One clock and one scale place everything that moves: bar lines, beat
	// lines and notes are all put at an eighth of a cell by sc.at, so they
	// move together, in the same frame. (A bar line used to round one way and
	// a note the other, and a note on a bar flickered a cell either side.)
	nowS := float64(rv.Now)
	if a.smoothRoll {
		nowS = a.rollClock.at(time.Now(), rv.Now)
	}
	sc := rollScale{nowCol: nowCol, cpb: cpb, beat: rv.Beat + (nowS-float64(rv.Now))/rv.SamplesPerBeat, steps: a.cfg.RollSteps}
	beatOf := func(s int64) float64 { return sc.beat + (float64(s)-nowS)/rv.SamplesPerBeat }
	// What moves is put on a timeline (Mint's), which places a span to an
	// eighth of a cell and draws each cell as the one character that shows
	// its eight: a full block, or a part block with one colour to its left
	// and one to its right.
	tl := mint.NewTimeline(cols, h)
	span := func(yy, a8, b8 int, col int32) { tl.Span(yy-1, a8, b8, colourOf(col)) }
	// background: a dashed line at each beat, the same in bold at each bar,
	// and the "now" line. They are in the cell their beat falls in, by the
	// scale the notes are on, so a note on a bar begins in its line's cell. On a C row the empty cells are a thin rule along the row's
	// top edge, so each octave's C stands out from the rows around it.
	// in the theme's colours: a bar in the text's, a beat in the muted
	// words', and an octave's rule fainter still
	grey := th.Muted.fg
	barSt, beatSt, ruleSt := style{fg: tone(th.Text.fg, 0.9, th.LightPage), bg: -1, bold: true}, st(tone(grey, 0.8, th.LightPage), -1), st(tone(grey, 0.6, th.LightPage), -1)
	firstBeat := int(math.Floor(sc.beat-float64(nowCol)/float64(cpb))) - 1
	lastBeat := int(math.Ceil(sc.beat+float64(cols-nowCol)/float64(cpb))) + 1
	grid := func(yy int, top bool) {
		if top {
			for c := 0; c < cols; c++ {
				f.put(gx+c, yy, '▔', ruleSt)
			}
		}
		if rv.Playing {
			for b := firstBeat; b <= lastBeat; b++ {
				e := sc.at(float64(b))
				switch c := floorDiv(e, 8); {
				case c < 0 || c >= cols:
				case b%4 == 0:
					f.put(gx+c, yy, '┇', barSt)
				case !top:
					f.put(gx+c, yy, '┆', beatSt)
				}
			}
		}
	}

	// pitched rows: every row is named, dim, and a row holding a C is bright
	rowOf := func(p int) int { return (hi - p) / step }
	if pitched {
		for r := 0; r < pitchRows; r++ {
			yy := y + 1 + r
			// a row is named by its lowest note: every C starts a row, so
			// the names step evenly (c, eb, fs, a at three to a row) and a
			// C row's name is its C
			bottom := hi - r*step - step + 1
			label, c := pitchName(bottom), ((bottom%12)+12)%12 == 0
			ls := th.Muted
			if c {
				ls = th.Text
			}
			if lx := x + labelW - 1 - len(label); lx >= x && (c || labelW >= 5) {
				f.text(lx, yy, label, ls, len(label))
			}
			grid(yy, c)
		}
	}
	laneTop := y + 1 + pitchRows
	laneRow := map[string]int{}
	labels := laneLabels(lanes)
	switch {
	case byLoop: // the loop's number and as much of its name as fits, in its colour
		for i, t := range v.Tracks[:len(lanes)] {
			col := a.th.loopColour(t.ID)
			if t.Mute {
				col = grey
			}
			label := cutRunes(fmt.Sprintf("%d%s", t.ID, strings.TrimPrefix(t.Name, engine.OldPrefix)), labelW-1)
			f.text(x, laneTop+i, label, st(col, -1), labelW-1)
		}
	case lay.fold && len(lanes) > 0:
		labels = []string{"drum"}
	}
	for i, d := range lanes {
		if !byLoop {
			laneRow[d] = laneTop + i
			label := cutRunes(labels[i], labelW-1) // cut, not ended with an ellipsis: every column counts
			f.text(x+max(0, labelW-1-len([]rune(label))), laneTop+i, label, th.Muted, labelW-1)
		}
		grid(laneTop+i, false)
	}

	// notes: in their loop's colour once heard, and a darker tone of it
	// while still to come. Each is at least a cell wide. One that follows
	// straight on from the note before it is in a second shade (Alt), so
	// that notes played end to end show as separate notes.
	for _, n := range rv.Notes {
		a8, b8 := sc.at(beatOf(n.At)), sc.at(beatOf(n.End))
		var yy int
		if byLoop {
			r, ok := loopRow[n.Track]
			if !ok {
				continue
			}
			if yy = r; n.Drum != "" {
				b8 = a8 + 8
			}
		} else if n.Drum != "" {
			r, ok := laneRow[n.Drum]
			if lay.fold && len(lanes) > 0 {
				r, ok = laneTop, true
			}
			if !ok {
				continue
			}
			yy, b8 = r, a8+8
		} else {
			r := rowOf(int(math.Round(n.Note)))
			if r < 0 || r >= pitchRows {
				continue
			}
			yy = y + 1 + r
		}
		col := a.th.loopColour(n.Track)
		if n.Muted {
			col = grey
		}
		if n.Alt {
			col = tone(col, 0.7, th.LightPage)
		}
		if n.At > rv.Now {
			col = tone(col, 0.5, th.LightPage)
		}
		span(yy, a8, max(b8, a8+8), col)
	}

	// the spans over the grid, and the "now" line over them: what passes
	// shows behind the line
	p.Timeline(gx, 0, tl)
	for r := 0; r < pitchRows+len(lanes); r++ {
		yy := y + 1 + r
		if r >= pitchRows {
			yy = laneTop + r - pitchRows
		}
		s := th.Frame
		if c := tl.At(yy-1, nowCol*8+4); c != 0 {
			s.bg = colourBack(c)
		}
		f.put(gx+nowCol, yy, '│', s)
	}
	if legend > 0 {
		a.drawRollLegend(f, x, y+h, w, v, size == mint.SizeFull)
	}
}

// forecastNotes are the notes the seqs are to play after the last one
// made, up to future beats past now: they come from the code (see
// live.Seq.Forecast), and are drawn as notes still to come are. A chain's
// notes are drawn where its notes so far have been: a drum on its lane,
// a pitch on its row; a chain with none yet shows none coming.
func (a *App) forecastNotes(rv engine.RollView, future float64) []engine.RollNote {
	if a.seq == nil || !rv.Playing || rv.SamplesPerBeat <= 0 {
		return nil
	}
	from := a.eng.Rendered() + 1 // the notes made so far are in rv already
	to := rv.Now + int64(future*rv.SamplesPerBeat)
	fc := a.seq.Forecast(from, to)
	if len(fc) == 0 {
		return nil
	}
	last := map[string]engine.RollNote{} // each chain's latest note as played
	for _, n := range rv.Notes {
		if p, ok := last[n.Name]; !ok || n.At >= p.At {
			last[n.Name] = n
		}
	}
	out := make([]engine.RollNote, 0, len(fc))
	for _, n := range fc {
		p, ok := last[n.Chain]
		if !ok {
			continue
		}
		rn := engine.RollNote{At: n.At, Track: p.Track, Name: p.Name, Muted: p.Muted, Level: n.Level}
		switch {
		case p.Drum != "":
			rn.Drum, rn.End = p.Drum, n.At+engine.SampleRate/20
		case n.Note <= 0:
			continue // a note a ~chain names: not known until it plays
		default:
			rn.Note = n.Note
			held := n.Until - n.At
			if n.Beats > 0 {
				held = int64(n.Beats * rv.SamplesPerBeat)
			} else if d := p.End - p.At; d > 0 {
				held = min(held, d) // as long as its notes have sounded
			}
			rn.End = n.At + max(held, engine.SampleRate/50)
		}
		out = append(out, rn)
	}
	return out
}

// drawRollLegend shows each loop in its colour, so the roll can be read.
// Without names it is each loop's number in its colour.
func (a *App) drawRollLegend(f onPaint, x, y, w int, v engine.View, names bool) {
	cx := x
	for _, t := range v.Tracks {
		col := a.th.loopColour(t.ID)
		if t.Mute {
			col = a.th.Muted.fg
		}
		label := fmt.Sprintf("%d %s", t.ID, t.Name) // as Tracks names it
		if !names {
			label = strconv.Itoa(t.ID)
		}
		if cx+len([]rune(label))+2 > x+w {
			break
		}
		f.put(cx, y, '■', st(col, -1))
		cx = f.text(cx+2, y, label, st(col, -1), 0) + 2
	}
}

// rollScale places a beat on the roll, in eighths of a cell from the
// grid's left edge: the beat now is at the left edge of column nowCol.
// With steps, places are whole cells, for a terminal whose font draws part
// blocks badly.
type rollScale struct {
	nowCol, cpb int
	beat        float64 // the beat now
	steps       bool
}

func (sc rollScale) at(beat float64) int {
	e := sc.nowCol*8 + int(math.Floor((beat-sc.beat)*float64(sc.cpb)*8+1e-6))
	if sc.steps {
		e = floorDiv(e, 8) * 8
	}
	return e
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// rollNow is where the "now" line stands in a roll cols wide at cpb
// columns a beat, and how many beats to come are right of it. It is a
// quarter of the way in from the right: the notes to come are seen
// coming, and there are at least two beats of them.
func rollNow(cols, cpb int) (col int, future float64) {
	future = float64(max(2, int(math.Round(float64(cols)/4/float64(cpb)))))
	if cols < 4*cpb {
		future = 1
	}
	return cols - int(future)*cpb - 1, future
}

// rollClock is the engine's clock made steady for the eye. The engine's
// own moves a block of sound at a time, less a guess at the sound card's
// delay that is made anew each tick, so it comes in uneven steps. This one
// runs with the wall clock between readings, is drawn gently towards the
// engine's, never goes back, and jumps only when the two are far apart (a
// stop, a new sound card).
type rollClock struct {
	t  time.Time
	s  float64
	ok bool
}

func (c *rollClock) at(t time.Time, now int64) float64 {
	e := float64(now)
	if !c.ok {
		c.t, c.s, c.ok = t, e, true
		return e
	}
	s := c.s + t.Sub(c.t).Seconds()*float64(engine.SampleRate)
	switch d := e - s; {
	case math.Abs(d) > 0.08*float64(engine.SampleRate):
		s = e
	default:
		s = max(c.s, s+d*0.05)
	}
	c.t, c.s = t, s
	return s
}

// tone is colour c with its brightness scaled by k (less than 1): darker
// on a dark page, and on a light one paler, towards the page.
func tone(c int32, k float64, light bool) int32 {
	if c < 0 {
		return c
	}
	v := xtermRGB(c)
	for i := range v {
		if light {
			v[i] = int(255 - float64(255-v[i])*k)
		} else {
			v[i] = int(float64(v[i]) * k)
		}
	}
	return rgb(v)
}

// xtermRGB is the red, green and blue of a colour: an exact one's own, or
// those xterm gives one of its 256.
func xtermRGB(c int32) [3]int {
	switch {
	case c&rgbBit != 0:
		return [3]int{int(c >> 16 & 0xff), int(c >> 8 & 0xff), int(c & 0xff)}
	case c >= 232: // the grey ramp
		g := 8 + 10*int(c-232)
		return [3]int{g, g, g}
	case c >= 16: // the 6 × 6 × 6 cube
		level := func(n int32) int {
			if n == 0 {
				return 0
			}
			return 55 + 40*int(n)
		}
		c -= 16
		return [3]int{level(c / 36), level(c / 6 % 6), level(c % 6)}
	}
	// the 16 named colours, as xterm has them
	return [16][3]int{
		{0, 0, 0}, {205, 0, 0}, {0, 205, 0}, {205, 205, 0}, {0, 0, 238}, {205, 0, 205}, {0, 205, 205}, {229, 229, 229},
		{127, 127, 127}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {92, 92, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
	}[c]
}

// drawRoll is the roll in a frame, for the places that still take one (a
// window's cells).
func (a *App) drawRoll(f *frame, x, y, w, h int, v engine.View) {
	p := mint.NewPaint(w, h)
	a.paintRoll(p, v)
	a.copyPaint(f, p, x, y+1)
}

// onPaint writes on Mint's canvas with a frame's calls, rows counted
// from 1 as a frame's are: for a tool written against a frame and moved
// onto the canvas.
type onPaint struct{ p *mint.Paint }

func (o onPaint) put(x, y int, r rune, s style) { o.p.SetInk(x, y-1, r, inkOf(s)) }

// text writes str from x, cut to maxw cells (0: to the edge), and returns
// the column after it.
func (o onPaint) text(x, y int, str string, s style, maxw int) int {
	w, _ := o.p.Size()
	if maxw <= 0 || x+maxw > w {
		maxw = w - x
	}
	return x + o.p.TextInk(x, y-1, maxw, str, inkOf(s))
}
