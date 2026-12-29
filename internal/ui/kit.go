package ui

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"time"

	txt "github.com/CurtisD4q/min-base/text"
	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/min-kit/theme"

	"github.com/CurtisD4q/susynth/internal/audio"
	"github.com/CurtisD4q/susynth/internal/engine"
)

// susynth as a Mint program.
//
// Each page is a Mint screen. Mint draws the trail along the top, the
// pages pop-up in the middle of the screen (m; there are no page icons down
// the left: App.NoRail), each pane's title and rule, and the footer: the transport as badges, then the keys. susynth
// draws inside the panes, and takes every key first (Screen.Grab), so
// typing in the editor never reaches Mint's own keys; Alt+key is its way
// to everything else. Off the editor, m is left to Mint, as
// in any other Mint program; in the editor, where m is typed, it is Alt+m.

// pageIcons are the pages' icons, in page order.
var pageIcons = [numPages]string{"▶", "≡", "●", "♪", "⚙", "?", "◈", "▮", "▤", "▦", "◆", "♫"}

// app is the Mint program: one page per item, no launch menu.
func (a *App) app() *mint.App {
	app := &mint.App{
		Title:   "◇ susynth",
		Crumb:   "◇ susynth",
		NoFlags: true,
		NoHome:  true,
		NoRail:  true, // the pages are the pop-up alone: every column is the page's
		// The banded frame: headings are bands, nothing is above the page,
		// and the bottom band says the page, the set and the transport.
		Banded:      true,
		NoThemeItem: true,
		Start:       int(a.page) + 1,
		Context:     a.context,
		Status:      a.badges,
		// With recovery on, Mint asks on quit whether to keep unsaved code
		// for later, in place of canLeave.
		Recovery: a.rec,
		// The footer shows the transport and messages, not the keys:
		// they are all on the Help page.
		HideKeys: true,
	}
	for i := range int(numPages) {
		p := page(i)
		app.Items = append(app.Items, mint.HomeItem{
			Icon:  pageIcons[i],
			Label: pageNames[i],
			Open:  func() *mint.Screen { return a.screen(p) },
		})
	}
	return app
}

// screen is page p as a Mint screen. Opening it makes it the page shown.
func (a *App) screen(p page) *mint.Screen {
	a.setPage(p)
	s := &mint.Screen{
		Boxed: true,
		Every: a.frameEvery(),
		Grab:  a.grab,
		Poll:  a.poll,
		Hints: a.hints(p),
	}
	if a.rec == nil {
		s.CanLeave = a.canLeave
	}
	switch p {
	case pagePlay:
		s.TopTitle = "code"
		s.TopInfo = func() string {
			if a.changeOn() == "now" || a.changesItself() {
				return "Alt+Enter run · ^G stop"
			}
			return "Alt+Enter run · ^G stop · a change lands on the bar"
		}
		s.TopWidth = 0.58
		if a.th.CellW > 2 { // projector themes: give the step display more room
			s.TopWidth = 0.45
		}
		s.Draw = a.clickable("code", a.paneDraw(a.drawEditorPane))
		// The tools have layouts for little room (sizes.go), so the pane
		// stays beside the code on a narrow terminal, down to 18 columns.
		s.TopMinWidth = 26
		sideDraw, sideList := a.paneDraw(a.drawSidePane), a.paneDrawIn(2, a.drawSidePane)
		side := &mint.Pane{Beside: true, Width: 1 - s.TopWidth, MinWidth: 18, Draw: a.clickable("side", func(p *mint.Paint, focused bool) {
			// the tools that draw straight onto Mint's canvas
			switch {
			case a.cfg.CodeOnly:
			case a.side == sideLog:
				clearOfLine(p, a.paintLog)
				return
			case a.side == sideTracks:
				a.paintTracks(p, a.eng.Glance(), a.sidePlace())
				return
			case a.side == sideRoll:
				clearOfLine(p, func(q *mint.Paint) { a.paintRoll(q, a.eng.Glance()) })
				return
			case a.side == sideSounds:
				sideList(p, focused) // lists: room for the mark before the chosen row
				return
			}
			sideDraw(p, focused)
		})}
		side.Info = func() string { _, info := a.sideLabel(a.eng.Glance()); return info }
		panes := []*mint.Pane{side}
		s.Panes = panes
		if a.cfg.CodeOnly {
			s.Panes = nil
		}
		s.Refresh = func(s *mint.Screen) {
			// code only (Alt+r 0, Settings): the editor alone, full width
			if s.Panes = panes; a.cfg.CodeOnly {
				s.Panes = nil
			}
			side.Title, _ = a.sideLabel(a.eng.Glance())
			s.Hints = a.hints(pagePlay) // the Tracks pane has its own keys while it has them
		}
	case pageMixer:
		a.mixerScreen(s)
	case pageMidi:
		a.midiScreen(s)
	case pagePlugins:
		a.plugScreen(s)
	case pageTracks:
		s.TopTitle = pageNames[p]
		s.TopInfo = func() string {
			n := len(a.eng.Glance().Tracks)
			if n == 0 {
				return a.w("the {parts} that are playing, a row each")
			}
			return fmt.Sprintf("%d playing · ↑↓ choose · ←→ level · u s , . k · Enter: its code", n)
		}
		s.Draw = a.clickable("page", func(p *mint.Paint, _ bool) { a.paintTracks(p, a.eng.Glance(), a.pagePlace()) })
	case pageRoll:
		s.TopTitle = pageNames[p]
		s.TopInfo = func() string { return "the past to the left, now at the line" }
		s.Draw = a.clickable("page", func(p *mint.Paint, _ bool) { a.paintRoll(p, a.eng.Glance()) })
	default:
		a.listScreen(s, p)
	}
	a.scr = s
	// In the banded frame a name is a keyword: the page's in the bottom
	// band and each pane's on its band, all in small letters. Mint names
	// the screen after its page each time it opens it, and the side pane
	// is named anew each frame, so they are set as the screen refreshes.
	refresh := s.Refresh
	s.Refresh = func(s *mint.Screen) {
		a.ms.frame++ // a new frame: only what it draws can be clicked
		if refresh != nil {
			refresh(s)
		}
		s.Title, s.TopTitle = strings.ToLower(s.Title), strings.ToLower(s.TopTitle)
		for _, p := range s.Panes {
			p.Title = strings.ToLower(p.Title)
		}
	}
	return s
}

// canLeave is asked before Mint closes a screen. Only quitting loses the
// editor: moving between pages keeps the code, so that is not asked about.
func (a *App) canLeave(c *mint.Ctx) bool {
	if !a.quit {
		return true
	}
	if a.dirty && !c.Confirm("Quit without saving?", "The code in the editor has changes that are not saved. ^S saves them.") {
		a.quit = false
		return false
	}
	if a.exports.writing() && !c.Confirm("Quit while the export is written?", "The sound that is being exported is not finished: quitting now, there will be no file of it.") {
		a.quit = false
		return false
	}
	return true
}

// setPage makes p the page shown, with its lists read afresh.
func (a *App) setPage(p page) {
	if p == a.page && a.ps.closed != nil {
		return // already shown: keep the cursor
	}
	a.page = p
	a.ps = pageState{closed: a.ps.closed}
	if p == pageMidi {
		a.vdInit()
	}
	switch p {
	case pageSets:
		a.refreshSets()
	case pageRecs:
		a.refreshRecs()
	}
}

// gotoPage shows page p. While a key is being handled Mint opens it once
// the key is done, which calls screen and so setPage.
func (a *App) gotoPage(p page) {
	if p == a.page {
		return
	}
	if a.ctx != nil {
		a.ctx.Page(int(p))
		return
	}
	a.setPage(p)
}

// grab takes every key while a susynth page is shown.
func (a *App) grab(c *mint.Ctx, mk *mint.Key) bool {
	if mk != nil && mk.Mouse != nil {
		a.ctx = c
		defer func() { a.ctx = nil }()
		if a.menu.on {
			return false // a menu is open: Mint takes a click on its rows
		}
		if a.tap != nil || a.prompt != nil || a.awaiting != "" {
			return true // a question is being answered: the keys answer it
		}
		return a.mouse(mk.Mouse)
	}
	k, ok := keyFrom(mk)
	if !ok {
		return true
	}
	if a.menuMoves(k) {
		return false // ↑↓ and Enter on an open menu are Mint's
	}
	a.dropDrag() // a key ends a drag: what it does may move what was dragged
	if a.ed != nil {
		a.ed.free = false // a key brings the view back to the cursor
	}
	// the Mixer moves its own cursor (its arrows are faders); m still opens
	// the pages
	// (and the Tracks page: its arrows choose a track and move its level)
	own := (a.page == pageMixer || a.page == pageTracks) && !(k.kind == kRune && k.r == 'm' && !k.alt)
	if a.page == pagePlugins && !k.alt && (k.kind == kLeft || k.kind == kRight) {
		own = true // → opens a plug-in's controls
	}
	if a.page == pagePlugins && a.ps.plug != "" && !a.ps.presets && !(k.kind == kRune && k.r == 'm' && !k.alt) {
		own = true // a plug-in's controls are susynth's own drawing, as the Mixer is
	}
	if a.page == pageMidi {
		if k.kind == kTab && a.prompt == nil && a.awaiting == "" {
			return false // Mint moves between the device and the settings
		}
		own = a.midiPageOwn(k) // the device's keys: its arrows move pads and faders
	}
	if a.tap != nil {
		own = true // the tap test takes every key: Space taps
	}
	if a.page == pageHelp && k.kind == kTab && a.prompt == nil && a.awaiting == "" {
		return false // Mint moves between the keys and the Layout rows
	}
	if a.page != pagePlay && !own && a.prompt == nil && a.awaiting == "" && mintMoves(k) {
		return false // Mint moves the cursor, folds groups, runs Enter and opens the pages
	}
	a.ctx = c
	defer func() { a.ctx = nil }()
	if a.scr != nil {
		a.syncSel(a.scr)
		if a.page == pageSounds && k.kind == kRune && k.r == 'i' && !k.alt {
			if it, ok := a.selectedSound(a.scr); ok {
				a.insertExample(it)
			}
			return true
		}
		if a.page == pageSounds && k.kind == kRune && k.r == 'x' && !k.alt {
			if it, ok := a.selectedSound(a.scr); ok && it.preset {
				armed := a.ps.armed
				a.ps.armed = ""
				a.deletePreset(it, armed)
				if _, still := a.selectedSound(a.scr); !still && c != nil {
					c.Page(int(pageSounds)) // the list is one shorter
				}
			}
			return true
		}
	}
	before := a.ps.sel
	a.handleKey(k)
	a.followMove(k, before)
	if a.quit {
		c.Quit()
		if a.rec != nil {
			a.quit = false // Mint asks; staying must not quit at the next key
		}
	}
	return true
}

// followMove keeps Mint's cursor on a set that [ or ] moved up or down the
// set list.
func (a *App) followMove(k key, before int) {
	if a.page == pagePerform && a.scr != nil && k.kind == kRune && !k.alt && (k.r == '[' || k.r == ']') && before >= 0 {
		a.scr.MoveCursor(a.ps.sel - before)
	}
}

// mintMoves reports whether Mint handles k on a list page: moving, folding,
// Enter, and m for the pages pop-up.
func mintMoves(k key) bool {
	if k.alt {
		return false
	}
	switch k.kind {
	case kUp, kDown, kPgUp, kPgDn, kHome, kEnd, kEnter, kLeft, kRight:
		return true
	case kRune:
		return k.r == ' ' || k.r == 'm'
	}
	return false
}

// poll runs before each frame: what Glicol said, a failed audio output, and
// the viewer windows.
func (a *App) poll(s *mint.Screen) bool {
	said, edits := a.statusAt, a.editN
	defer func() {
		// while nothing on the screen moves by itself it is drawn a few
		// times a second, not at the frame rate: about a quarter less of
		// the processor for an idle editor (the rest is the engine's and
		// the output's clocks, which go on)
		if s != nil {
			s.Every = idleEvery
			if a.moving() {
				s.Every = a.frameEvery()
			}
		}
	}()
	changed := func() bool { // something was said, or the set was changed for the person
		return !a.statusAt.Equal(said) || a.editN != edits
	}
	if a.inMint && !a.signals { // the screen is up
		a.signals = true
		a.takeSignals()
	}
	a.pollAudio()
	a.pollDrag()
	a.pollKeyMenu()
	a.pollSeq()
	a.pollViews()
	a.holdPlugs()
	a.pollSound(time.Now())
	a.pollSet(time.Now())
	a.pollTap()
	if a.eng.FadeDone() {
		a.seq.StopOld()
		a.say("the old set has faded out and stopped", false)
	}
	return a.moving() || changed()
}

// idleEvery is how often the screen is drawn while nothing on it moves by
// itself: often enough for a message to clear and a plug-in's state to
// show, seldom enough to cost little.
const idleEvery = 250 * time.Millisecond

// frameEvery is how often the screen is drawn while it moves.
func (a *App) frameEvery() time.Duration {
	hz := a.cfg.FrameHz
	if hz <= 0 {
		hz = 30
	}
	return time.Second / time.Duration(hz)
}

// quietPeak is the level under which a meter is at rest.
const quietPeak = 1e-4

// moving reports whether something on the screen moves by itself, and so
// is drawn at the frame rate: the set playing, a sound still ringing (a
// meter falling, a preview), a recording's clock, Glicol or a plug-in
// still starting, a tap test, a drag, or a knob being learnt.
func (a *App) moving() bool {
	if a.tap != nil || a.ms.drag != nil || a.learning != "" || (a.seq != nil && a.seq.Waiting()) {
		return true
	}
	v := a.eng.Glance()
	if v.Playing || v.Recording || v.Voices > 0 || v.Pending > 0 || v.Master.Peak > quietPeak {
		return true
	}
	for _, t := range v.Tracks {
		if t.Meter.Peak > quietPeak || (t.Old && t.Fade < 1) {
			return true
		}
	}
	return false
}

// context is the set being worked on, after the page's name in the
// bottom band. It is the first thing the band lets go of when narrow.
func (a *App) context() string {
	set := a.setName
	if set == "" {
		set = "untitled"
	}
	if a.dirty {
		set += " •"
	}
	return set
}

// badges are the bottom band's words. The Lead ones are the transport,
// which is always there: tempo, bar and recording, at the left after the
// set. The others are what is going on now, at the right, the ones that
// matter most first: the band drops them from the last when it is narrow.
func (a *App) badges() []mint.Badge {
	v := a.eng.Glance()
	var out []mint.Badge
	tempo := mint.Badge{Text: fmt.Sprintf("■ %.0f bpm", v.BPM), Short: fmt.Sprintf("■ %.0f", v.BPM), Kind: mint.BadgeIdle, Lead: true}
	if v.Playing {
		tempo = mint.Badge{Text: fmt.Sprintf("▶ %.0f bpm", v.BPM), Short: fmt.Sprintf("▶ %.0f", v.BPM), Kind: mint.BadgeOK, Lead: true}
	}
	beats := ""
	for b := 1; b <= v.Beats; b++ {
		if v.Playing && b == v.Beat {
			beats += "●"
		} else {
			beats += "○"
		}
	}
	out = append(out, tempo, mint.Badge{Text: fmt.Sprintf("bar %d %s", v.Cycle+1, beats), Short: fmt.Sprintf("%d %s", v.Cycle+1, beats), Kind: mint.BadgeInfo, Lead: true})
	if v.Recording {
		secs := int(v.RecTime.Seconds())
		out = append(out, mint.Badge{Text: fmt.Sprintf("● rec %02d:%02d", secs/60, secs%60), Kind: mint.BadgeError, Lead: true})
	} else {
		out = append(out, mint.Badge{Text: "rec off", Kind: mint.BadgeIdle, Lead: true})
	}
	if a.seq != nil && (!a.seq.IsReady() || a.seq.Waiting()) {
		// Glicol is still starting (compiling, on a first run): code waits for it.
		// Or the language of the set just run is, beside what plays
		out = append(out, mint.Badge{Text: a.seq.Status(), Kind: mint.BadgeWarn})
	}
	if v.Underruns > 0 {
		a.noteDropouts(v)
		kind := mint.BadgeIdle
		if time.Since(a.dropAt) < 10*time.Second {
			kind = mint.BadgeWarn // one in the last few seconds
		}
		out = append(out, mint.Badge{Text: dropBadge(v), Short: fmt.Sprintf("%d dropouts", v.Underruns), Kind: kind})
	}
	if v.Hushed {
		out = append(out, mint.Badge{Text: "stopped", Kind: mint.BadgeWarn})
	}
	if v.Pending > 0 {
		out = append(out, mint.Badge{Text: "next cycle", Kind: mint.BadgeWarn})
	}
	if label := a.pendingLabel(); label != "" {
		out = append(out, mint.Badge{Text: label, Kind: mint.BadgeWarn})
	}
	if a.seq != nil {
		// the song: the section playing, and where it goes next if not on
		if sg := a.seq.Song(); sg.Current != "" {
			text, kind := "§ "+sg.Current, mint.BadgeInfo
			switch {
			case sg.Hold && (sg.Next == "" || sg.Next == sg.Current):
				text, kind = text+" (held)", mint.BadgeWarn
			case sg.Next != "":
				text, kind = text+" → "+sg.Next, mint.BadgeWarn
			}
			out = append(out, mint.Badge{Text: text, Short: "§ " + sg.Current, Kind: kind})
		}
	}
	if a.lnk != nil {
		// Link: who else is there, and the wait for the session's bar line
		st := a.lnk.State()
		kind := mint.BadgeIdle
		if st.Peers > 0 {
			kind = mint.BadgeOK
		}
		if a.seq != nil {
			if d := a.seq.StartsIn(); d > 0 {
				out = append(out, mint.Badge{Text: fmt.Sprintf("starts on the bar in %.1f s", d.Seconds()), Kind: mint.BadgeWarn})
			}
		}
		out = append(out, mint.Badge{Text: "Link · " + txt.Count(st.Peers, "peer"), Short: fmt.Sprintf("Link %d", st.Peers), Kind: kind})
	}
	if a.seq != nil && a.seq.ChangeOn() != "bar" {
		out = append(out, mint.Badge{Text: "changes: at once", Kind: mint.BadgeIdle})
	}
	if a.page == pagePlay && a.cfg.CodeOnly {
		// the editor alone: how to bring a tool back
		out = append(out, mint.Badge{Text: "code only · Alt+r 1-9 a tool", Short: "code only", Kind: mint.BadgeIdle})
	}
	// the quietest, and the first to go: where the sound goes
	out = append(out, mint.Badge{Text: a.sinkName(), Kind: mint.BadgeIdle})
	return out
}

// hints are the keys on the footer's lower row.
func (a *App) hints(p page) string {
	// Every key line fits an 80-column terminal (76 cells after the frame):
	// past that Mint drops hints from the front, where the important ones are.
	transport := "^E run  ^G stop  ^P play  ^R rec  ^S set  Alt+c tracks  Alt+m pages  ^Q quit"
	if p == pagePlay && a.tp.focus {
		return a.sideHints()
	}
	switch p {
	case pageSets:
		return "↑↓ select  ⏎ load  a set list  n new  d delete  o state file  s ask  m pages"
	case pageRecs:
		return "↑↓ select   ⏎ path   d delete   m pages   ^Q quit"
	case pageSounds:
		return "↑↓ select   ⏎ preview   i insert   ←→ fold   m pages   ^Q quit"
	case pageTracks:
		return a.w("↑↓ choose  ←→ level  u mute  s solo  , . filter  k silence  ⏎ {part}  m pages")
	case pageRoll:
		return "^P play   ^G stop   ^R rec   m pages   ^Q quit"
	case pageSettings:
		return "↑↓ select   ←→ change   ⏎ edit   m pages   ^Q quit"
	case pageMixer:
		return "arrows  u mute  s solo  , . filter  0 unity  l learn  k g mixes  Tab master"
	case pageMidi:
		return "letters play  z x octave  r rec  1-8 pads  ↑↓ fader  Tab settings  m pages"
	case pageHelp:
		return "↑↓ PgUp PgDn scroll   Tab Layout   ⏎ show or open   m pages   ^Q quit"
	case pagePerform:
		if !a.mixes() {
			return "⏎ go live   Alt+n/p next/previous   [ ] move   d remove   m pages"
		}
		return "⏎ go live   i mix in   Alt+n/p next/previous   [ ] move   d remove   m pages"
	}
	return transport
}

// paneDraw is a Mint pane drawn by one of susynth's drawing functions. The
// function draws rows 1 to h of a frame w wide (row 0 is where its title
// was) and returns where the cursor goes, or -1.
func (a *App) paneDraw(draw func(f *frame, w, h int) (int, int)) func(*mint.Paint, bool) {
	return a.paneDrawIn(0, draw)
}

// paneDrawIn is paneDraw with the drawing in columns further right: a
// list gets two, for the ▸ before its chosen row and a space; a pane of
// words beside the line that parts two panes gets one. A pane too narrow
// to spare them is drawn from its first column.
func (a *App) paneDrawIn(in int, draw func(f *frame, w, h int) (int, int)) func(*mint.Paint, bool) {
	return func(p *mint.Paint, focused bool) {
		w, h := p.Size()
		in := in
		if w < 16+in {
			in = 0
		}
		f := newFrame(w, h+1, a.th.Base)
		inner := f
		if in > 0 {
			inner = newFrame(w-in, h+1, a.th.Base)
		}
		var cx, cy int
		a.shifted(in, -1, func() { cx, cy = draw(inner, w-in, h) }) // the frame's row 1 is the Paint's row 0
		rows := inner.unshade(a.th.CursorRow.bg)
		if in > 0 {
			f.blit(inner, in)
			for y := range rows {
				rows[y] += in
			}
			if cx >= 0 {
				cx += in
			}
		}
		f.mark(rows, cell{'▸', a.th.Title})
		for y := 1; y <= h; y++ {
			for x := 0; x < w; x++ {
				c := f.cells[y*w+x]
				p.SetInk(x, y-1, c.r, inkOf(c.s))
			}
		}
		if cx >= 0 && cy >= 1 {
			p.SetCursor(cx, cy-1)
		}
	}
}

// clearOfLine draws a tool beside the code a column clear of the line
// that parts the panes, as Tracks and the lists are. A pane with little
// room keeps every column.
func clearOfLine(p *mint.Paint, draw func(*mint.Paint)) {
	w, h := p.Size()
	if w < 30 {
		draw(p)
		return
	}
	q := mint.NewPaint(w-1, h)
	draw(q)
	for y := 0; y < h; y++ {
		for x := 0; x < w-1; x++ {
			switch r, k, role, inked := q.CellInk(x, y); {
			case inked:
				p.SetInk(x+1, y, r, k)
			case r != 0:
				p.Set(x+1, y, r, role)
			}
		}
	}
}

func inkOf(s style) mint.Ink {
	k := mint.Ink{Bold: s.bold, Dim: s.dim, Reverse: s.rev}
	k.Fg, k.Bg = colourOf(s.fg), colourOf(s.bg)
	return k
}

// drawEditorPane is the code, over a question being typed (^S, ^O, Alt+x),
// which has the pane's last rows (paintAsked): on the Play page nothing
// covers the code.
func (a *App) drawEditorPane(f *frame, w, h int) (int, int) {
	return a.drawEditor(f, 0, 0, w, h-a.askedRows(w, h))
}

// drawSidePane is the pane beside the code: the tool Alt+r chose.
func (a *App) drawSidePane(f *frame, w, h int) (int, int) {
	v := a.eng.Glance()
	switch a.side {
	case sideRoll:
		a.drawRoll(f, 0, 0, w, h, v)
	case sideLog:
		a.drawLog(f, 0, 0, w, h)
	case sideMixer:
		a.withSide(func() { a.drawMixer(f, w, h) })
	case sideSounds:
		a.withSide(func() { a.drawSideSounds(f, w, h) })
	case sidePlugins:
		a.withSide(func() { a.drawSidePlugins(f, w, h) })
	case sideArrange:
		a.drawArrange(f, w, h)
	case sideAutomation:
		a.drawAutomation(f, w, h)
	case sideDevice:
		a.drawDevice(f, w, h)
	case sideChain:
		a.drawChain(f, w, h, v)
	case sideSong:
		a.drawSong(f, w, h)
	case sideSample:
		a.drawSamples(f, w, h)
	default:
		a.drawTracks(f, 0, 0, w, h, v, a.sidePlace())
	}
	return -1, -1
}

// usePalette gives Mint's parts (the trail, the titles, the footer) the
// theme's colours, unless the person has chosen a Mint theme.
func (a *App) usePalette() {
	// MINT_PALETTE is the name from before the rename to min.
	if os.Getenv("MIN_PALETTE") != "" || os.Getenv("MINT_PALETTE") != "" {
		return
	}
	if _, preset := theme.RGB(a.th.Name); preset && a.th.Name != "default-dark" {
		// One of the shared themes, chosen in Settings: Mint's own parts
		// (the bands, the footer, pop-ups) take it too.
		mint.SetPalette(theme.Load(a.th.Name))
		return
	}
	// One of susynth's own (default-dark, large, contrast): Mint's
	// parts are made from its colours, bands and pop-ups and all, so a
	// menu looks like the screen it is over.
	mint.SetPalette(theme.FromColours(paletteColours(a.th)))
}

// paletteColours are a theme's colours by the roles Mint's palettes have.
// A theme that paints its own background (contrast) gives it as "page",
// so pop-ups are on it too.
func paletteColours(th *Theme) map[string][3]int {
	ink := func(s style) int32 { // the colour a style writes in, for a role
		if (s.fg == 0 || s.fg == 16) && s.bg > 0 { // black on a colour: the colour is the point
			return s.bg
		}
		return s.fg
	}
	c := map[string][3]int{
		"accent": rgbOf(th.Pane.fg), "bright": rgbOf(th.StepOn.fg), "text": rgbOf(th.Text.fg),
		"muted": rgbOf(th.Muted.fg), "on": rgbOf(th.GutterOK.fg), "amber": rgbOf(ink(th.Pending)),
		"selbg": rgbOf(th.CursorRow.bg), "err": rgbOf(th.GutterErr.fg),
	}
	c["bg"] = [3]int{20, 22, 26} // what the themes made from default-dark are for
	if spec, ok := theme.RGB("default-dark"); ok {
		c["bg"] = spec["bg"]
	}
	if th.Base.bg >= 0 {
		c["bg"] = rgbOf(th.Base.bg)
		c["page"] = c["bg"]
	}
	return c
}

// rgbOf is xterm colour n (or an rgb one) as red, green and blue; the
// terminal's own colour (-1) as a light grey.
func rgbOf(n int32) [3]int {
	var r, g, b int
	switch {
	case n >= rgbBit:
		r, g, b = int(n>>16)&255, int(n>>8)&255, int(n)&255
	case n < 0:
		r, g, b = 220, 220, 220
	case n < 16:
		base := [16][3]int{{0, 0, 0}, {205, 49, 49}, {13, 188, 121}, {229, 229, 16}, {36, 114, 200}, {188, 63, 188}, {17, 168, 205}, {229, 229, 229},
			{102, 102, 102}, {241, 76, 76}, {35, 209, 139}, {245, 245, 67}, {59, 142, 234}, {214, 112, 214}, {41, 184, 219}, {255, 255, 255}}
		r, g, b = base[n][0], base[n][1], base[n][2]
	case n < 232:
		v := [6]int{0, 95, 135, 175, 215, 255}
		i := int(n) - 16
		r, g, b = v[i/36], v[(i/6)%6], v[i%6]
	default:
		r = 8 + (int(n)-232)*10
		g, b = r, r
	}
	return [3]int{r, g, b}
}

// copyToSystem puts text on the system clipboard with OSC 52, which many
// terminals support (kitty, WezTerm, iTerm2, Alacritty, foot, Windows
// Terminal…). Terminals without it ignore the sequence.
func copyToSystem(text string) {
	if len(text) > 100000 || !mint.Interactive() {
		return
	}
	os.Stdout.WriteString("\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07")
}

var _ = strings.TrimSpace

// dropBadge is the bottom band's count of dropouts, and the last one's
// cause.
func dropBadge(v engine.View) string {
	text := fmt.Sprintf("dropouts %d", v.Underruns)
	w := dropWord[v.DropCause]
	if v.DropCause == engine.DropBusy && v.DropLoad <= 1 {
		w = "a slow moment" // it can be played
	}
	if w != "" {
		text += ": " + w
	}
	return text
}

// dropWord is a dropout's cause in the bottom band.
var dropWord = map[engine.DropCause]string{
	engine.DropBusy:       "too much to play",
	engine.DropWaitedNoRT: "no real-time priority",
	engine.DropWaited:     "held up by the system",
	engine.DropOutput:     "output buffer",
	engine.DropEffect:     "an effect hung",
}

// noteDropouts explains a dropout's cause, with its fix, the first time
// that cause is seen and then at most once a minute.
func (a *App) noteDropouts(v engine.View) {
	if v.Underruns <= a.dropSeen {
		a.dropSeen = min(a.dropSeen, v.Underruns) // the count was reset
		return
	}
	a.dropSeen, a.dropAt = v.Underruns, time.Now()
	a.deviceDropped(v.DropCause)
	if v.DropCause == a.dropSaid && time.Since(a.dropSaidAt) < time.Minute {
		return
	}
	a.dropSaid, a.dropSaidAt = v.DropCause, time.Now()
	a.say("sound dropped out: "+a.dropWhy(v.DropCause, v.DropLoad), true)
}

// dropWhy says what a dropout's cause means, and what to do about it,
// short enough to show whole on an 80-column status line. load is the share
// of real time the rendering took as it happened.
func (a *App) dropWhy(c engine.DropCause, load float64) string {
	low := audio.LowLatency(a.sink)
	switch c {
	case engine.DropBusy:
		if load <= 1 { // it can be played, but for a moment that took too long
			return "a moment took too long to make — lighten the set"
		}
		return fmt.Sprintf("too much to play (%.0f%% of real time) — lighten the set", 100*load)
	case engine.DropWaitedNoRT:
		return "other programs ran first — Settings › Real-time priority"
	case engine.DropWaited:
		if low {
			return "the system held susynth up — a larger Low-latency buffer helps"
		}
		return "the system held susynth up"
	case engine.DropOutput:
		if low {
			return fmt.Sprintf("buffer too small (%d ms) — Settings › Low-latency buffer", audio.LowLatencyBuffer().Milliseconds())
		}
		return "the sound server ran dry with sound ready"
	case engine.DropEffect:
		return "an effect did not answer in time — the log has more"
	}
	return "cause unknown"
}
