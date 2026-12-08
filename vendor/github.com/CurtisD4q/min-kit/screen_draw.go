package mint

import (
	"fmt"
	"github.com/CurtisD4q/min-kit/term"
	"strings"
	"time"
)

func (ss *screenSession) status() []Badge {
	var b []Badge
	if ss.screen.Status != nil {
		b = callStatus(ss.screen.Status)
	} else {
		b = callStatus(ss.screen.appStatus)
	}
	// Tasks running in the background are in every screen's footer.
	if tb := taskBadges(); len(tb) > 0 {
		b = append(append([]Badge(nil), b...), tb...)
	}
	return b
}

func (ss *screenSession) finish(cv *canvas) {
	ss.lastDraw = time.Now()
	if ss.screen.frameBuf != nil {
		ss.screen.frameBuf.WriteString(cv.b.String())
		return
	}
	if ss.screen.live() {
		tail := term.Esc + "?25l" + term.Esc + "H"
		if ss.screen.cursor != "" && !ss.screen.railOn {
			tail = ss.screen.cursor + term.Esc + "?25h"
		} else if accessible() && accCursor.row > 0 {
			tail = frameTail()
		}
		h, w := term.TermSize()
		term.ShowDiff(cv.b.String(), h, w, tail)
		return
	}
	cv.paint()
}

// usePane points widget and marked at the pane being drawn.
func (ss *screenSession) usePane(u *uiState) { ss.st = u }

// refresh runs the screen's Refresh. A panic in it shows as the banner.
func (ss *screenSession) refresh() {
	if ss.screen.Refresh == nil {
		return
	}
	defer func() {
		if p := recover(); p != nil {
			ss.screen.Banner = "Error: " + Truncate(CleanLine(fmt.Sprint(p)), 70)
		}
	}()
	ss.screen.Refresh(ss.screen)
}

// followCursor records the row under the cursor on a screen without panes
// before it is drawn, so Selected and SelectedTableRow answer there as
// they do on a split screen (paintSplit records it for those). When that
// changes the selection, Refresh runs again, so what it builds from the
// cursor is drawn in the same frame.
func (ss *screenSession) followCursor(w int) {
	s := ss.screen
	if len(s.Panes) > 0 || s.Draw != nil {
		return
	}
	cw := w
	if rw := s.railWidth(w); rw > 0 {
		cw = w - rw + 1
	}
	record := func() bool {
		before, beforeRow := s.focusSig(), s.selSig()
		st := s.uiAt(0)
		ss.st = st
		st.items = filterRows(st.flatten(s.Sections, cw, s.plainSpacing()), st.filter)
		ss.clamp()
		s.noteSelection(st)
		s.noteFocusSelection()
		return s.focusSig() != before || s.selSig() != beforeRow
	}
	if record() {
		ss.refresh()
		record() // Refresh may have rebuilt the rows
	}
}

func (ss *screenSession) draw(h, w int) {
	ss.refresh()
	ss.followCursor(w)
	ss.screen.cursor = ""
	cv := begin(h, w)
	if w < minTermW || h < minTermH {
		cv.frame(h, w)
		cv.put(1, 2, C.Amber+Truncate("Terminal too small", max(1, w-2))+term.Reset)
		cv.put(2, 2, C.Muted+Truncate(fmt.Sprintf("need %dx%d, have %dx%d", minTermW, minTermH, w, h), max(1, w-2))+term.Reset)
		ss.finish(cv)
		return
	}
	cv.frame(h, w)
	title := ss.screen.Title
	if title == "" {
		title = "Screen"
	}
	if ss.screen.Icon != "" {
		title = ss.screen.Icon + " " + title
	}
	// The frame (see pageTop): the trail on the top row, its rule, a blank
	// row, then the page. A banner goes after that blank row, with a blank
	// row after it too.
	contentTop := pageTop
	if banded {
		// The banded frame: the page starts on the first row, and the
		// chosen row is marked, not shaded.
		contentTop = 1
		bandSel = C.SelBg
		C.SelBg = ""
		defer func() { C.SelBg = bandSel }()
	} else {
		paintRule(cv, titleRow+1, w)
	}
	bannerTop := contentTop
	if ss.screen.Banner != "" {
		// A long banner wraps onto up to three lines, the last cut with an
		// ellipsis, and the content moves down to make room.
		lines := wrapLines(CleanLine(ss.screen.Banner), max(8, w-4))
		if len(lines) > 3 {
			lines = lines[:3]
			lines[2] = Truncate(lines[2]+" …", max(8, w-4))
		}
		for i, l := range lines {
			cv.put(bannerTop+i, 2, C.Amber+Truncate(l, max(8, w-4))+term.Reset)
		}
		contentTop = bannerTop + len(lines) + 1
	}
	// The page ends with a blank row over the footer's rule. A footer with
	// a row of keys (a boxed or live screen) is a row taller.
	contentBottom := pageBottom(h, ss.footRows())
	if banded {
		contentBottom = h - 2 // the band on h-1, messages on h
	}
	if noFooter {
		contentBottom = h // App.NoFooter: the page has the last row
	}
	avail := contentBottom - contentTop + 1
	// A screen of one pane has no pane heading of its own: in the banded
	// frame its first row is its band.
	headRow := 0
	if banded && len(ss.screen.Panes) == 0 && avail > 1 {
		headRow = contentTop
		contentTop++
		avail--
	}
	if avail < 1 {
		ss.screen.paintTrail(cv, w, title, "")
		ss.finish(cv)
		return
	}
	// The page rail takes the left of the screen; the screen's own rows
	// are drawn beside it, in cc, as if they had the screen to themselves.
	rw := ss.screen.railWidth(w)
	ss.screen.railW = rw
	cc, cw := cv, w
	if rw > 0 {
		cw = w - rw + 1
		cc = cv.view(rw, cw)
		ss.screen.paintRail(cv, contentTop, contentBottom, rw)
	}
	// The open rail is drawn last, over the left of the page.
	overlay := func() {
		// The floating pane is over the page's own panes, under the
		// pop-ups.
		if ss.screen.float != nil {
			ss.screen.paintFloat(cv, contentTop, contentBottom, max(2, rw+1), w-1, ss.usePane, ss.hooks())
			ss.st = ss.screen.uiAt(ss.screen.focus)
		}
		if rw > 0 && ss.screen.railOn {
			ss.screen.paintRailOpen(cv, contentTop, contentBottom, ss.screen.railOpenWidth(w))
		}
		if ss.screen.noRail && ss.screen.railOn && len(ss.screen.rail) > 0 {
			ss.screen.paintPagesPopup(cv, contentTop, contentBottom, w)
		}
	}
	addRailHints := func(hints string) string {
		if rw == 0 && !(ss.screen.noRail && len(ss.screen.rail) > 0) {
			return hints
		}
		if ss.screen.railOn {
			return railHints
		}
		if ss.screen.Grab != nil {
			return hints // the screen names its own keys
		}
		if !ss.screen.ownsKey("m") && !strings.Contains(hints, "m pages") {
			hints = addHint(hints, "m pages")
		}
		return hints
	}
	// The dock (the run command and its preview) is always the bottom
	// pane, however short the terminal. When rows are short the panes
	// above give way first: the blank line under the dock's rule goes,
	// then the panes shrink to a single row, and only then is the dock
	// itself shortened (it scrolls to the row in use).
	dockH, dockRule, dockGap := 0, 0, 0
	if len(ss.screen.Dock) > 0 {
		dockH = ss.screen.dockHeight(cw)
	}
	if dockH > 0 {
		dockRule, dockGap = 1, 1
		if banded {
			// no line across the page: a blank row parts the dock from
			// the rows above it
			dockRule = 0
		} else if avail-dockH-dockRule-dockGap < paneMinRows {
			dockGap = 0
		}
		if room := avail - dockRule - dockGap - 1; dockH > room {
			dockH = room
		}
		if dockH < 1 {
			dockH, dockRule, dockGap = 0, 0, 0
		}
	}
	paneAvail := avail - dockH - dockRule - dockGap
	ss.screen.viewTop, ss.screen.viewAvail, ss.screen.viewWidth = contentTop, paneAvail, cw
	if len(ss.screen.Panes) > 0 {
		ss.screen.paintSplit(cc, region{contentTop, paneAvail, cw}, ss.usePane, ss.hooks())
		if dockH > 0 {
			if dockRule > 0 {
				paintRule(cc, contentTop+paneAvail, cw)
			}
			ss.screen.paintDock(cc, region{contentTop + paneAvail + dockRule + dockGap, dockH, cw}, ss.usePane, ss.hooks())
		}
		ss.st = ss.screen.uiAt(ss.screen.focus)
		it, _ := ss.current()
		preview := ""
		if !ss.screen.boxed() {
			preview = enterPreview(it)
		}
		ss.screen.paintTrail(cv, w, title, preview)
		hints := withSplitHints(footerHints(ss.st.editing != nil, ss.screen.Hints, it), !ss.screen.inSplitGroup(ss.screen.focus))
		if ss.screen.Grab != nil {
			hints = ss.screen.Hints
		} else if ss.screen.boxed() {
			hints = strings.Replace(hints, "Tab/S-Tab pane", fmt.Sprintf("Tab/1-%d pane", min(9, ss.screen.paneCount())), 1)
			// The footer has a row of its own for keys: name the filter and
			// the key list, unless the screen uses those keys itself.
			if ss.ownKey("/") == nil && !strings.Contains(hints, "/ filter") {
				hints = addHint(hints, "/ filter")
			}
			if ss.ownKey("?") == nil && !strings.Contains(hints, "? keys") {
				hints = addHint(hints, "? keys")
			}
		}
		hints = addRailHints(hints)
		if ss.st.filtering {
			hints = filterHints
		}
		badges := ss.status()
		if ss.screen.boxed() {
			ss.footer2(cv, h, w, hints, badges, ss.filterLine())
		} else {
			ss.footerLine(cv, h, w, hints, badges, ss.filterLine())
		}
		ss.st.footSig = footerSig(badges)
		overlay()
		ss.finish(cv)
		return
	}
	ss.screen.bands = nil
	// The one pane's band is drawn after the pane, as a pane's title is
	// in a split, so its info can say what was just drawn.
	head := func() {
		if headRow > 0 {
			name := ss.screen.TopTitle
			if name == "" {
				name = ss.screen.Title
			}
			paintBand(cc, headRow, 2, cw-1, boxLabel{title: name, info: ss.screen.paneInfo(0)}, true)
		}
	}
	if f := ss.screen.Draw; f != nil {
		// The screen draws its content itself.
		ss.screen.paintCustom(cc.view(2, max(1, cw-2)), f, contentTop, paneAvail, max(1, cw-2), true)
		head()
		ss.screen.paintTrail(cv, w, title, "")
		hints := addRailHints(ss.screen.Hints)
		badges := ss.status()
		ss.footer2(cv, h, w, hints, badges, "")
		ss.st = ss.screen.uiAt(0)
		ss.st.footSig = footerSig(badges)
		overlay()
		ss.finish(cv)
		return
	}
	ss.st = ss.screen.uiAt(0)
	ss.st.page = paneAvail
	items := filterRows(ss.st.flatten(ss.screen.Sections, cw, ss.screen.plainSpacing()), ss.st.filter)
	ss.st.items = items
	sel := selectable(items)
	ss.clamp()
	selItem := 0
	if ss.st.row >= 1 && ss.st.row <= len(sel) {
		selItem = sel[ss.st.row-1]
	}
	if selItem != 0 {
		if selItem-ss.st.scroll > paneAvail-1 {
			ss.st.scroll = selItem - paneAvail + 1
		}
		if selItem-ss.st.scroll < 1 {
			ss.st.scroll = selItem - 1
		}
	}
	if ss.st.scroll < 0 {
		ss.st.scroll = 0
	}
	if maxScroll := max(0, len(items)-paneAvail); ss.st.scroll > maxScroll {
		ss.st.scroll = maxScroll
	}
	// One pane is drawn as the panes of a split screen are.
	paintRows(cc, ss.st, items, region{contentTop, paneAvail, cw}, ss.screen.focus == 0, ss.hooks())
	head()
	if dockH > 0 {
		if dockRule > 0 {
			paintRule(cc, contentTop+paneAvail, cw)
		}
		ss.screen.paintDock(cc, region{contentTop + paneAvail + dockRule + dockGap, dockH, cw}, ss.usePane, ss.hooks())
	}
	ss.st = ss.screen.uiAt(ss.screen.focus)
	it, _ := ss.current()
	ss.screen.paintTrail(cv, w, title, enterPreview(it))
	hints := addRailHints(footerHints(ss.st.editing != nil, ss.screen.Hints, it))
	if ss.screen.Grab != nil {
		hints = ss.screen.Hints
	}
	if ss.st.filtering {
		hints = filterHints
	}
	badges := ss.status()
	if ss.screen.live() {
		// A screen that moves on its own has the two-row footer: what is
		// happening above, the keys below.
		ss.footer2(cv, h, w, hints, badges, ss.filterLine())
	} else {
		ss.footerLine(cv, h, w, hints, badges, ss.filterLine())
	}
	ss.st.footSig = footerSig(badges)
	overlay()
	ss.finish(cv)
}

// footRows is how many rows the screen's footer takes: two, messages
// over keys, on a boxed screen or one that moves on its own, unless the
// keys are hidden; otherwise one.
func (ss *screenSession) footRows() int {
	s := ss.screen
	if hideKeys {
		return 1
	}
	if (len(s.Panes) > 0 && s.boxed()) || (len(s.Panes) == 0 && s.live()) {
		return 2
	}
	return 1
}

// footer2 is the two-row footer (or one row with the keys hidden).
func (ss *screenSession) footer2(cv *canvas, h, w int, hints string, status []Badge, line string) {
	if noFooter {
		return
	}
	if banded {
		ss.bandFoot(cv, h, w, hints, status, line)
		return
	}
	cv.footer2(h, w, hints, status, line)
}

// footerLine is the one-row footer.
func (ss *screenSession) footerLine(cv *canvas, h, w int, hints string, status []Badge, line string) {
	if noFooter {
		return
	}
	if banded {
		ss.bandFoot(cv, h, w, hints, status, line)
		return
	}
	cv.footerLine(h, w, hints, status, line)
}
