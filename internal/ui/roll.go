package ui

import (
	"fmt"
	mint "github.com/CurtisD4q/min-kit"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/susynth/susynth/internal/engine"
)

// The piano roll: a live, read-only view of what every loop plays. Time runs
// left to right with "now" near the right edge; pitched notes sit on a
// grid of whole octaves laid out from what the loops have played (see
// engine.RollSpan), so it stays put as notes come and go, and drums and
// samples get lanes of their own underneath. Each loop has its own colour.

var rollColors = []int32{114, 110, 214, 176, 116, 222, 203, 147}

// rollColorsLight are the same eight, deep enough to read on a light page.
var rollColorsLight = []int32{
	rgb([3]int{20, 120, 50}), rgb([3]int{40, 90, 170}), rgb([3]int{170, 90, 0}), rgb([3]int{140, 50, 160}),
	rgb([3]int{0, 115, 125}), rgb([3]int{125, 95, 0}), rgb([3]int{185, 30, 40}), rgb([3]int{80, 70, 180}),
}

// loopColour is a loop's own colour, on the piano roll and in Tracks.
func (t *Theme) loopColour(track int) int32 {
	if track <= 0 {
		return t.Muted.fg
	}
	list := rollColors
	if t.LightPage {
		list = rollColorsLight
	}
	return list[(track-1)%len(list)]
}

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
	// a sample's own name, without what most of them begin with: Sonic
	// Pi's samples are "sp.drum_snare_hard", and "drum_" says nothing here
	d = strings.TrimPrefix(d, "sp.")
	for _, p := range []string{"drum_", "elec_", "perc_", "loop_"} {
		if rest, ok := strings.CutPrefix(d, p); ok && rest != "" {
			d = rest
			break
		}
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

// rollLayout lays the roll out from what the loops have played (span), so
// it stays put as notes come and go from view, and from the notes in view,
// which it always has room for. The pitches shown are whole octaves, C to
// B, so a melody that moves about within them moves nothing else.
func rollLayout(span engine.RollSpan, notes []engine.RollNote, rows int) rollLay {
	return rollLayoutFor(span, notes, rows, false)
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
		if lay.pitched && !fold {
			lay.pitchRows-- // a rule between notes and drums
		}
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

func (a *App) drawRoll(f *frame, x, y, w, h int, v engine.View) {
	th := a.th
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
	future := 1.0
	nowCol := cols - int(future)*cpb - 1
	past := float64(nowCol) / float64(cpb)
	rv := a.eng.Roll(past+1, future+1)

	lay := rollLayoutFor(rv.Span, rv.Notes, rows, size == mint.SizeShort)
	if (!lay.pitched && len(lay.lanes) == 0) || (byLoop && len(v.Tracks) == 0) {
		a.emptyNote(f, x, y, w, rows, "nothing playing", "notes appear here as your", "loops play them")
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
	// What moves is painted into rows of eighths, a colour for each, and
	// each cell is then the one character that shows its eight: a full
	// block, or a part block with one colour to its left and one to its
	// right. A row of the frame that the roll paints has its eighths here.
	paint := map[int][]int32{}
	span := func(yy, a8, b8 int, col int32) {
		row := paint[yy]
		if row == nil {
			row = make([]int32, cols*8)
			for i := range row {
				row[i] = -1
			}
			paint[yy] = row
		}
		for i := max(a8, 0); i < min(b8, len(row)); i++ {
			row[i] = col
		}
	}
	// background: a dashed line at each beat, the same in bold at each bar,
	// and the "now" line. They are in the cell their beat falls in, by the
	// scale the notes are on, so a note on a bar begins in its line's cell. On a C row the empty cells are a thin rule along the row's
	// top edge, so each octave's C stands out from the rows around it.
	barSt, beatSt, ruleSt := style{fg: 250, bg: -1, bold: true}, st(240, -1), st(238, -1)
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
	if pitched && len(lanes) > 0 && !lay.fold {
		f.hline(x, laneTop, w, '─', th.Rule)
		laneTop++
	}
	laneRow := map[string]int{}
	labels := laneLabels(lanes)
	switch {
	case byLoop: // the loop's number and as much of its name as fits, in its colour
		for i, t := range v.Tracks[:len(lanes)] {
			col := a.th.loopColour(t.ID)
			if t.Mute {
				col = 240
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
			col = 240
		}
		if n.Alt {
			col = tone(col, 0.7, th.LightPage)
		}
		if n.At > rv.Now {
			col = tone(col, 0.5, th.LightPage)
		}
		span(yy, a8, max(b8, a8+8), col)
	}

	// each painted row's cells, and the "now" line over them
	for yy, row := range paint {
		for c := 0; c < cols; c++ {
			e := row[c*8 : c*8+8]
			k := 1
			for k < 8 && e[k] == e[0] {
				k++
			}
			l, r := e[0], e[7]
			if k < 8 && slices.Index(e[k:], l) >= 0 {
				// more than two parts (hits closer than a cell): as near as
				// one character gets is a half each
				if l, r, k = e[1], e[5], 4; l == r {
					k = 8
				}
			}
			switch {
			case c == nowCol: // what passes shows behind the line
			case k == 8 && l < 0:
			case k == 8:
				f.put(gx+c, yy, '█', st(l, -1))
			case l < 0: // the right of the cell: the left part block, reversed
				f.put(gx+c, yy, eighths[k], style{fg: r, bg: -1, rev: true})
			default:
				f.put(gx+c, yy, eighths[k], style{fg: l, bg: r})
			}
		}
	}
	for r := 0; r < pitchRows+len(lanes); r++ {
		yy := y + 1 + r
		if r >= pitchRows {
			yy = laneTop + r - pitchRows
		}
		s := th.Frame
		if row := paint[yy]; row != nil {
			s.bg = row[nowCol*8+4]
		}
		f.put(gx+nowCol, yy, '│', s)
	}
	if legend > 0 {
		a.drawRollLegend(f, x, y+h, w, v, size == mint.SizeFull)
	}
}

// drawRollLegend shows each loop in its colour, so the roll can be read.
// Without names it is each loop's number in its colour.
func (a *App) drawRollLegend(f *frame, x, y, w int, v engine.View, names bool) {
	cx := x
	for _, t := range v.Tracks {
		col := a.th.loopColour(t.ID)
		if t.Mute {
			col = 240
		}
		label := ":" + t.Name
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

// eighths are the blocks that fill a cell from its left edge, by eighths.
var eighths = [...]rune{' ', '▏', '▎', '▍', '▌', '▋', '▊', '▉', '█'}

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
