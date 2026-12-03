package mint

import (
	"github.com/CurtisD4q/pmin-kit/term"
)

// Dragging and the right button.
//
// The left button held and moved does three things, by where it went
// down: on a pane's title line it resizes the panes either side, on a
// scroll bar it scrolls, and on a row it carries that row to wherever the
// button is let go, for a screen with Drop set. The right button opens a
// menu for the row under it: the same things the keys do, for someone who
// has not learned them.
//
// Motion arrives as idle ticks (see pointer.go), so a drag is followed
// from where the pointer is each time a screen comes round.

// Drop is a row carried with the mouse from one place to another.
type Drop struct {
	// From is the row that was picked up.
	From Selection
	// To is the row it was let go on, when OnRow is true; otherwise only
	// To.Pane is set: the pane it was let go in.
	To    Selection
	OnRow bool
}

const (
	pressNone = iota
	pressDivider
	pressScroll
	pressRow
	pressFloatMove
	pressFloatSize
)

// pressState is what the left button went down on, while it is held.
type pressState struct {
	kind     int
	pane     int // the pane whose title line, scroll bar or row it is
	lastRow  int
	lastCol  int
	dragging bool // a row has left the row it was picked up on
	from     Selection
}

// pointerNow is where the pointer is and whether the left button is held.
func pointerNow() (row, col int, down, known bool) {
	ptr.mu.Lock()
	defer ptr.mu.Unlock()
	return ptr.row, ptr.col, ptr.down, ptr.known
}

// notePress records what a left click landed on, before the click is
// handled as a click. The focus is already on the pane under the pointer.
func (ss *screenSession) notePress(m *term.Mouse) {
	s := ss.screen
	ss.press = pressState{lastRow: m.Row, lastCol: m.Col}
	if f := s.float; f.has(m.Row, m.Col) {
		// Its top edge carries it and its bottom edge resizes it; inside,
		// its own scroll bar and rows are as any pane's.
		switch m.Row {
		case f.top:
			ss.press.kind = pressFloatMove
			return
		case f.top + f.h - 1:
			ss.press.kind = pressFloatSize
			return
		}
	} else {
		for _, b := range s.bands {
			if b.index > 0 && b.divRow == m.Row && !b.hidden {
				ss.press.kind, ss.press.pane = pressDivider, b.index
				return
			}
		}
	}
	st := ss.st
	if st == nil {
		return
	}
	col := m.Col - st.x0
	if sb := st.sb; sb != nil && col == sb.col && m.Row >= sb.top && m.Row <= sb.top+sb.rows-1 {
		ss.press.kind, ss.press.pane = pressScroll, s.focus
		return
	}
	if e, ok := st.hit[m.Row]; ok && !e.header && s.Drop != nil && s.focus < s.paneCount() {
		ss.press.kind, ss.press.pane = pressRow, s.focus
	}
}

// dragTick follows a held button from an idle tick. It reports whether the
// screen must be drawn again.
func (ss *screenSession) dragTick() bool {
	if ss.press.kind == pressNone {
		return false
	}
	row, col, down, known := pointerNow()
	if !known {
		ss.press = pressState{}
		return false
	}
	if !down {
		p := ss.press
		ss.press = pressState{}
		if p.kind == pressRow && p.dragging {
			ss.drop(p, row, col)
			return true
		}
		return false
	}
	if f := ss.screen.float; f != nil && (ss.press.kind == pressFloatMove || ss.press.kind == pressFloatSize) {
		dr, dc := row-ss.press.lastRow, col-ss.press.lastCol
		if dr == 0 && dc == 0 {
			return false
		}
		ss.press.lastRow, ss.press.lastCol = row, col
		if ss.press.kind == pressFloatMove {
			f.top, f.left = f.top+dr, f.left+dc
		} else {
			f.h, f.w = max(floatMinH, f.h+dr), max(floatMinW, f.w+dc)
		}
		return true
	}
	if row == ss.press.lastRow {
		return false
	}
	delta := row - ss.press.lastRow
	ss.press.lastRow = row
	switch ss.press.kind {
	case pressDivider:
		ss.dragDivider(ss.press.pane, delta)
	case pressScroll:
		if st := ss.screen.uiAt(ss.press.pane); st != nil {
			scrollBarTo(st, row)
		}
	case pressRow:
		if !ss.press.dragging {
			// The click put the cursor on the row: that is what is carried.
			ss.screen.focus = ss.press.pane
			ss.screen.noteFocusSelection()
			ss.press.from, _ = ss.screen.Selected()
			ss.press.dragging = true
		}
	}
	return true
}

// dragDivider moves the title line of pane by delta rows: down gives the
// rows to the pane above, up takes them from it.
func (ss *screenSession) dragDivider(pane, delta int) {
	s := ss.screen
	above := -1
	for _, b := range s.bands {
		if b.index == s.leaderOf(pane) {
			break
		}
		if b.rows > 0 && !b.hidden && !b.collapsed {
			above = b.index
		}
	}
	if above < 0 {
		return
	}
	dir := 1
	if delta < 0 {
		dir, delta = -1, -delta
	}
	was := s.focus
	s.focus = above
	for i := 0; i < delta; i++ {
		s.nudgeFocus(dir)
	}
	s.focus = was
}

// scrollBarTo scrolls st so its scroll bar's thumb is at screen row row,
// keeping the cursor on a row that is still in view.
func scrollBarTo(st *uiState, row int) {
	sb := st.sb
	if sb == nil {
		return
	}
	row = clampInt(row, sb.top, sb.top+sb.rows-1)
	frac := float64(row-sb.top) / float64(max(1, sb.rows-1))
	st.scroll = clampInt(floorf(frac*float64(sb.maxoff)+0.5), 0, sb.maxoff)
	sel := selectable(st.items)
	firstVis, lastVis := st.scroll+1, st.scroll+sb.rows
	if st.row >= 1 && st.row <= len(sel) {
		if cur := sel[st.row-1]; cur < firstVis || cur > lastVis {
			for si, ii := range sel {
				if ii >= firstVis && ii <= lastVis {
					st.row = si + 1
					break
				}
			}
		}
	}
}

// paneUnder is the pane at screen row, col.
func (s *Screen) paneUnder(row, col int) (int, bool) {
	if len(s.Panes) == 0 {
		st := s.uiAt(0)
		_, onRow := st.hit[row]
		return 0, onRow || (row >= s.viewTop && row < s.viewTop+max(1, s.viewAvail))
	}
	return s.bandIndexAt(row, col)
}

// drop lets go of the row p carried, at row, col.
func (ss *screenSession) drop(p pressState, row, col int) {
	s := ss.screen
	if s.Drop == nil {
		return
	}
	pane, ok := s.paneUnder(row, col)
	if !ok || pane >= s.paneCount() {
		return
	}
	d := Drop{From: p.from, To: Selection{Pane: pane, Index: -1}}
	st := s.uiAt(pane)
	if e, hit := st.hit[row]; hit && !e.header {
		for si, ii := range selectable(st.items) {
			if ii == e.idx {
				st.row = si + 1
				s.focus = pane
				s.noteFocusSelection()
				if to, have := s.Selected(); have && to.Pane == pane {
					d.To, d.OnRow = to, true
				}
				break
			}
		}
	}
	if d.OnRow && d.To.Pane == d.From.Pane && d.To.Label == d.From.Label && d.To.ID == d.From.ID && d.To.Index == d.From.Index {
		return // let go where it was picked up
	}
	ss.st = s.uiAt(s.focus)
	protect(func() { s.Drop(ss.ctx, d) })
}

// rowMenu is the right button's menu for the row under the pointer: what
// Enter, y, the screen's own keys, z and ? do, by name.
func (ss *screenSession) rowMenu(m *term.Mouse) {
	s := ss.screen
	st := ss.st
	title := "This screen"
	onRow := false
	if e, ok := st.hit[m.Row]; ok && !e.header {
		if si := ss.selIndexOf(e.idx); si >= 1 {
			st.row = si
			onRow = true
			s.noteFocusSelection()
			if sel, have := s.Selected(); have && sel.Label != "" {
				title = sel.Label
			}
		}
	}
	var items []Choice
	if onRow {
		items = append(items, Choice{Label: "Open or change   (Enter)", Value: "\r"}, Choice{Label: "Copy the row   (y)", Value: "y"})
	}
	for i, k := range s.Keys {
		if k.Do == nil || reservedKeys[k.Key] {
			continue
		}
		does := k.Label
		if does == "" {
			does = hintFor(s.Hints, k.Key)
		}
		if does == "" {
			continue
		}
		items = append(items, Choice{Label: does + "   (" + k.Key + ")", Value: "key:" + string(rune('0'+i/10)) + string(rune('0'+i%10))})
	}
	switch {
	case s.zoomOf != nil:
		items = append(items, Choice{Label: "Every pane   (z)", Value: "z"})
	case s.canZoom():
		items = append(items, Choice{Label: "This pane alone   (z)", Value: "z"})
	}
	items = append(items, Choice{Label: "Every key   (?)", Value: "?"})
	// Redraw first, so the menu is over the row it is for.
	if s.redraw != nil {
		h, w := term.TermSize()
		s.redraw(h, w)
	}
	term.LogNote("menu  opening for %q with %d items", title, len(items))
	pick, ok := ChooseItem(Truncate(title, 40), items, "")
	term.LogNote("menu  closed: chosen=%v %q", ok, pick.Label)
	if !ok {
		return
	}
	switch v := pick.Value; {
	case v == "\r":
		ss.change(0)
	case v == "y":
		ss.copyRow()
	case v == "z":
		ss.ctx.Zoom()
	case v == "?":
		ss.showKeys()
	case len(v) == 6 && v[:4] == "key:":
		if i := int(v[4]-'0')*10 + int(v[5]-'0'); i >= 0 && i < len(s.Keys) && s.Keys[i].Do != nil {
			protect(func() { s.Keys[i].Do(ss.ctx) })
		}
	}
}
