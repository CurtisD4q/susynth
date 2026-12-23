package ui

import (
	"math"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// The mouse on the tools: each click is what the tool's keys would do.
// Clicking a row chooses it and a double click is Enter; the wheel over a
// fader moves it and elsewhere moves the list; a fader follows the
// pointer while the button is held.

// ---- lists ------------------------------------------------------------------

// listHit makes row y (w wide from x) of a list item i: a click chooses
// it, a double click is Enter, on the tool's own key function.
func (a *App) listHit(x, y, w, i int, choose func(i int), keyFn func(key)) {
	a.onHit(x, y, w, 1, func(e mouseEv) bool {
		switch e.btn {
		case mLeft, mRight:
			choose(i)
			if e.btn == mLeft && e.clicks == 2 {
				keyFn(kk(kEnter))
			}
			return true
		}
		return false
	})
}

// ---- Tracks -------------------------------------------------------------------

// trackHit makes a track's rows choose it; a double click opens its code.
func (a *App) trackHit(i, id, y, w, h int, page bool) {
	a.onHit(0, y, w, h, func(e mouseEv) bool {
		switch e.btn {
		case mLeft, mRight:
			a.tp.id, a.tp.idx = id, i
			if e.btn == mLeft && e.clicks == 2 {
				a.tracksKeyOn(kk(kEnter), page)
			}
			return true
		}
		return false
	})
}

// ---- the Mixer ----------------------------------------------------------------

// levelAt is the level a fader rows tall shows at row r of it (0 the top):
// its bottom row is off.
func levelAt(r, rows int) float64 {
	if rows < 2 || r >= rows-1 {
		return 0
	}
	frac := math.Max(0, float64(r)) / float64(rows-1)
	db := mixTopDB - frac*(mixTopDB-mixBottomDB)
	return math.Pow(10, db/20)
}

// stripHits makes a strip of the desk clickable: x is its fader's
// column, top its first row, rows its height; strip i of n (n: the
// master), track id. m and s, under the fader, mute and solo.
func (a *App) stripHits(i, n, id, x, w, h, top, rows int) {
	choose := func() { a.ps.strip, a.ps.master = i, false }
	a.onHit(x-1, 0, w, h, func(e mouseEv) bool {
		if d := e.wheel(); d != 0 {
			choose()
			a.mixerKey(runeKey(upDown(d, '+', '-')))
			return true
		}
		if e.btn != mLeft && e.btn != mRight {
			return false
		}
		choose()
		if e.btn == mRight || i >= n {
			return true
		}
		switch {
		case e.y == top+rows+1 && e.x == x-1: // m
			a.mixerKey(runeKey('u'))
		case e.y == top+rows+1 && e.x == x+1: // s
			a.mixerKey(runeKey('s'))
		}
		return true
	})
	// the fader: a click sets it there, and it follows the pointer
	a.onHit(x-1, top, 3, rows, func(e mouseEv) bool {
		if e.btn != mLeft {
			return false
		}
		choose()
		set := func(y int) {
			lv := levelAt(y-top, rows)
			if i >= n {
				a.setMaster(engine.MixerSet{"volume": lv})
				return
			}
			for _, t := range a.eng.Snapshot().Tracks {
				if t.ID == id {
					a.eng.AdjustLevel(id, lv-t.Level)
				}
			}
		}
		set(e.y)
		a.startDrag(func(_, y int, _ bool) { set(y) })
		return true
	})
}

// mixLineHit makes a line of the Mixer clickable, w wide from x: a strip
// (i < n), the master (n) or the master's control i-n-1.
func (a *App) mixLineHit(x, y, w, i, n int) {
	a.onHit(x, y, w, 1, func(e mouseEv) bool {
		d := e.wheel()
		if d == 0 && e.btn != mLeft && e.btn != mRight {
			return false
		}
		if i <= n {
			a.ps.strip, a.ps.master = i, false
			if d != 0 {
				a.mixerKey(runeKey(upDown(d, '+', '-')))
			}
			return true
		}
		a.ps.strip, a.ps.master, a.ps.sel = n, true, i-n-1
		switch {
		case d != 0:
			a.changeMixer(a.ps.sel, d, false)
		case e.btn == mLeft && e.clicks == 2:
			a.mixerKey(kk(kEnter))
		}
		return true
	})
}

// ---- the arrangement ----------------------------------------------------------

// arrCellHit makes a cell of the arrangement clickable: section col, row
// row (-1: the section's name). A double click is Enter, or g on a name;
// the wheel changes bars, tempo or key.
func (a *App) arrCellHit(x, y, w, col, row int) {
	a.onHit(x, y, w, 1, func(e mouseEv) bool {
		d := e.wheel()
		if d == 0 && e.btn != mLeft && e.btn != mRight {
			return false
		}
		if d != 0 && (row < 0 || row >= arrChains) {
			return false // the wheel over a name or a chain's cells moves nothing, and chooses nothing
		}
		a.arr.col = col
		if row >= 0 {
			a.arr.row = row
		}
		switch {
		case d != 0:
			a.arrangeKey(runeKey(upDown(d, '+', '-')))
		case e.btn == mLeft && e.clicks == 2 && row < 0:
			a.arrangeKey(runeKey('g'))
		case e.btn == mLeft && e.clicks == 2:
			a.arrangeKey(kk(kEnter))
		}
		return true
	})
}

// ---- automation ---------------------------------------------------------------

// autoCurveHit makes the curve choose the point nearest the beat clicked:
// x 0 to w-1 is beat 0 to last.
func (a *App) autoCurveHit(y, w, h int, last float64, pts []songmodel.Move) {
	a.onHit(0, y, w, h, func(e mouseEv) bool {
		if e.btn != mLeft && e.btn != mRight {
			return false
		}
		beat, best := last*float64(e.x)/float64(max(1, w)), -1
		for i, m := range pts {
			if best < 0 || math.Abs(m.Beat-beat) < math.Abs(pts[best].Beat-beat) {
				best = i
			}
		}
		if best >= 0 {
			a.auto.sel = best
		}
		return true
	})
}

// autoRowHit makes point i's row of the list choose it; a double click is
// Enter, and the wheel changes its value.
func (a *App) autoRowHit(y, w, i int) {
	a.onHit(0, y, w, 1, func(e mouseEv) bool {
		d := e.wheel()
		if d == 0 && e.btn != mLeft && e.btn != mRight {
			return false
		}
		a.auto.sel = i
		switch {
		case d > 0:
			a.autoKey(kk(kRight))
		case d < 0:
			a.autoKey(kk(kLeft))
		case e.btn == mLeft && e.clicks == 2:
			a.autoKey(kk(kEnter))
		}
		return true
	})
}

// ---- the MIDI device ----------------------------------------------------------

// vdKeyArea makes the cells of a key of the keyboard play its note.
func (a *App) vdKeyArea(x, y, w, h int, r rune) {
	a.onHit(x, y, w, h, func(e mouseEv) bool {
		if e.btn != mLeft {
			return false
		}
		a.deviceKey(runeKey(r))
		return true
	})
}

// vdPadArea makes the cells of pad i hit it; the right button chooses it.
func (a *App) vdPadArea(x, y, w, h, i int) {
	a.onHit(x, y, w, h, func(e mouseEv) bool {
		switch e.btn {
		case mLeft:
			a.deviceKey(runeKey(rune('1' + i)))
		case mRight:
			a.vd.sel = i
		default:
			return false
		}
		return true
	})
}

// vdFaderPick makes fader i's line of the list under the faders choose
// it; the wheel moves it.
func (a *App) vdFaderPick(y, w, i int) {
	a.onHit(0, y, w, 1, func(e mouseEv) bool {
		d := e.wheel()
		if d == 0 && e.btn != mLeft && e.btn != mRight {
			return false
		}
		a.vd.sel = vdPads + i
		if d != 0 {
			a.deviceKey(kk(upDown(d, kUp, kDown)))
		}
		return true
	})
}

// vdFaderColumn makes a standing fader follow the mouse: its strip is fw
// wide from x0, its column x, rows tall from top. A click on it sets it
// there (the top is 127) and it follows the pointer; the wheel moves it.
func (a *App) vdFaderColumn(i, x0, fw, x, top, rows int) {
	a.onHit(x0, top, fw, rows+2, func(e mouseEv) bool {
		d := e.wheel()
		if d == 0 && e.btn != mLeft && e.btn != mRight {
			return false
		}
		a.vd.sel = vdPads + i
		switch {
		case d != 0:
			a.deviceKey(kk(upDown(d, kUp, kDown)))
			return true
		case e.btn == mRight || e.x < x-1 || e.x > x+1 || e.y >= top+rows:
			return true // beside the fader, or on its number: chosen, not moved
		}
		set := func(y int) {
			r := max(0, min(rows-1, y-top))
			a.vdFader(i, ((rows-1-r)*127+(rows-1)/2)/(rows-1))
		}
		set(e.y)
		a.startDrag(func(_, y int, _ bool) { set(y) })
		return true
	})
}

// vdFaderHit makes fader i's row choose it: the wheel moves it, and a
// click on its bar (cells wide from x) sets it there and follows the
// pointer.
func (a *App) vdFaderHit(y, w, i, x, cells int) {
	a.onHit(0, y, w, 1, func(e mouseEv) bool {
		a.vd.sel = vdPads + i
		if d := e.wheel(); d != 0 {
			a.deviceKey(kk(upDown(d, kUp, kDown)))
			return true
		}
		if e.btn != mLeft {
			return e.btn == mRight
		}
		set := func(cx int) {
			if cx < x-1 || cx > x+cells {
				return
			}
			c := max(0, min(cells, cx-x+1)) // left of the bar is 0, its last cell 127
			a.vdFader(i, (c*127+cells/2)/cells)
		}
		set(e.x)
		a.startDrag(func(cx, _ int, _ bool) { set(cx) })
		return true
	})
}
