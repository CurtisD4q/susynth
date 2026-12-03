package ui

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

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
	rgbBit | 20<<16 | 120<<8 | 50, rgbBit | 40<<16 | 90<<8 | 170, rgbBit | 170<<16 | 90<<8 | 0, rgbBit | 140<<16 | 50<<8 | 160,
	rgbBit | 0<<16 | 115<<8 | 125, rgbBit | 125<<16 | 95<<8 | 0, rgbBit | 185<<16 | 30<<8 | 40, rgbBit | 80<<16 | 70<<8 | 180,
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
			l = l[:min(len(l), 3)] + strconv.Itoa(n)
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
}

// rollLayout lays the roll out from what the loops have played (span), so
// it stays put as notes come and go from view, and from the notes in view,
// which it always has room for. The pitches shown are whole octaves, C to
// B, so a melody that moves about within them moves nothing else.
func rollLayout(span engine.RollSpan, notes []engine.RollNote, rows int) rollLay {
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
	if len(lay.lanes) > maxLanes {
		lay.lanes = lay.lanes[:maxLanes]
	}
	lay.pitchRows = rows
	if len(lay.lanes) > 0 {
		lay.pitchRows = rows - len(lay.lanes)
		if lay.pitched {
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
	const labelW = 5
	cols, rows := w-labelW, h-2
	if cols < 8 || rows < 3 {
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

	lay := rollLayout(rv.Span, rv.Notes, rows)
	if !lay.pitched && len(lay.lanes) == 0 {
		f.text(x, y+2, "nothing playing", th.Muted, w)
		f.text(x, y+3, "notes appear here as your", th.Muted, w)
		f.text(x, y+4, "loops play them", th.Muted, w)
		a.drawRollLegend(f, x, y+h-1, w, v)
		return
	}
	pitched, hi, step, lanes, pitchRows := lay.pitched, lay.hi, lay.step, lay.lanes, lay.pitchRows

	gx := x + labelW
	colOf := func(s int64) int {
		return nowCol + int(math.Floor(float64(s-rv.Now)/rv.SamplesPerBeat*float64(cpb)))
	}
	beatAtCol := func(c int) float64 { return rv.Beat + float64(c-nowCol)/float64(cpb) }

	// background: a grey bar line, a dashed beat line, and the "now" line.
	// On a C row the empty cells are a thin rule along the row's top edge,
	// so each octave's C stands out from the rows around it.
	barSt, beatSt, ruleSt := st(245, -1), st(240, -1), st(238, -1)
	grid := func(yy int, top bool) {
		for c := 0; c < cols; c++ {
			b := beatAtCol(c)
			prev := beatAtCol(c - 1)
			switch {
			case c == nowCol:
				f.put(gx+c, yy, '│', th.Frame)
			case rv.Playing && math.Floor(b/4) != math.Floor(prev/4):
				f.put(gx+c, yy, '▌', barSt)
			case top:
				f.put(gx+c, yy, '▔', ruleSt)
			case rv.Playing && math.Floor(b) != math.Floor(prev):
				f.put(gx+c, yy, '┆', beatSt)
			}
		}
	}

	// pitched rows: every row is named, dim, and a row holding a C is bright
	rowOf := func(p int) int { return (hi - p) / step }
	if pitched {
		for r := 0; r < pitchRows; r++ {
			yy := y + 1 + r
			top := hi - r*step
			label, c := pitchName(top), false
			for p := top; p > top-step; p-- {
				if ((p%12)+12)%12 == 0 {
					label, c = pitchName(p), true
				}
			}
			ls := th.Muted
			if c {
				ls = th.Text
			}
			f.text(x+labelW-1-len(label), yy, label, ls, len(label))
			grid(yy, c)
		}
	}
	laneTop := y + 1 + pitchRows
	if pitched && len(lanes) > 0 {
		f.hline(x, laneTop, w, '─', th.Rule)
		laneTop++
	}
	laneRow := map[string]int{}
	labels := laneLabels(lanes)
	for i, d := range lanes {
		laneRow[d] = laneTop + i
		f.text(x+max(0, labelW-1-len(labels[i])), laneTop+i, labels[i], th.Muted, labelW-1)
		grid(laneTop+i, false)
	}

	// notes: solid once heard, shaded while still to come
	for _, n := range rv.Notes {
		c0, c1 := colOf(n.At), colOf(n.End)
		if c1 <= c0 {
			c1 = c0 + 1
		}
		var yy int
		if n.Drum != "" {
			r, ok := laneRow[n.Drum]
			if !ok {
				continue
			}
			yy, c1 = r, c0+1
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
		for c := max(c0, 0); c < min(c1, cols); c++ {
			ch := '█'
			switch {
			case n.Drum != "":
				ch = '■'
			case n.At > rv.Now:
				ch = '▒'
			case c == c0:
				ch = '▐'
			}
			f.put(gx+c, yy, ch, st(col, -1))
		}
	}
	a.drawRollLegend(f, x, y+h-1, w, v)
}

// drawRollLegend shows each loop in its colour, so the roll can be read.
func (a *App) drawRollLegend(f *frame, x, y, w int, v engine.View) {
	cx := x
	for _, t := range v.Tracks {
		col := a.th.loopColour(t.ID)
		if t.Mute {
			col = 240
		}
		label := ":" + t.Name
		if cx+len(label)+2 > x+w {
			break
		}
		f.put(cx, y, '■', st(col, -1))
		cx = f.text(cx+2, y, label, st(col, -1), 0) + 2
	}
}
