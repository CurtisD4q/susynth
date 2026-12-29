package ui

import (
	"time"

	mint "github.com/CurtisD4q/min-kit"
)

// The mouse. Each part of the screen that susynth draws itself (the
// code, the tool beside it, the Tracks, Mixer and piano roll pages) says,
// as it draws, which of its cells do what when clicked: hits, in screen
// rows and columns. A click, the wheel or the right button goes to the
// hit under the pointer; what no hit takes goes on to Mint, which moves
// the focus between panes, resizes them, opens the page rail and works
// the lists of the other pages.
//
// Everything the mouse does has a key: a click chooses what the arrows
// would, a double click is Enter, the wheel is ↑↓ (or a fader, or a
// number in the code with Alt), and the right button opens a menu of the
// keys of what is under it. Alt+O gives the mouse back to the terminal,
// for its own select and copy, and takes it again (Settings: Mouse).

// mbtn is a mouse button, or a turn of the wheel.
type mbtn int

const (
	mLeft mbtn = iota
	mMiddle
	mRight
	mWheelUp
	mWheelDown
	mOther
)

// mouseEv is one press of a button or turn of the wheel.
type mouseEv struct {
	btn              mbtn
	alt, ctrl, shift bool
	row, col         int // on the screen, from 1
	x, y             int // in the cells of what the hit was drawn in
	clicks           int // 1, or 2 and 3 for a double and a triple click
}

// wheel is +1 for the wheel turned up, -1 down, 0 for a button.
func (e mouseEv) wheel() int {
	switch e.btn {
	case mWheelUp:
		return 1
	case mWheelDown:
		return -1
	}
	return 0
}

// mouseOf reads a report as the terminal sent it (SGR): the button in the
// low bits and 64 for the wheel, with 4 for Shift, 8 for Alt and 16 for
// Ctrl. Mint's own Click and Wheel are for the button alone.
func mouseOf(m *mint.Mouse) mouseEv {
	n := m.Btn
	e := mouseEv{row: m.Row, col: m.Col, shift: n&4 != 0, alt: n&8 != 0, ctrl: n&16 != 0, clicks: 1}
	switch n &^ (4 | 8 | 16) {
	case 0:
		e.btn = mLeft
	case 1:
		e.btn = mMiddle
	case 2:
		e.btn = mRight
	case 64:
		e.btn = mWheelUp
	case 65:
		e.btn = mWheelDown
	default:
		e.btn = mOther
	}
	return e
}

// spot is a block of cells that does something when clicked.
type spot struct {
	row, col, w, h int // on the screen
	row0, col0     int // where cell 0, 0 of its drawing is, for mouseEv.x and y
	do             func(e mouseEv) bool
}

func (h spot) has(row, col int) bool {
	return row >= h.row && row < h.row+h.h && col >= h.col && col < h.col+h.w
}

// hitArea is one part of the screen and its hits, as last drawn.
type hitArea struct {
	name  string
	page  page
	frame int  // the frame it was drawn in
	all   spot // the whole of it
	hits  []spot
}

// areaNames are the parts of the screen susynth draws, in the
// order a click is looked for in them.
var areaNames = []string{"code", "side", "page"}

// mouseState is what the mouse is doing.
type mouseState struct {
	areas   map[string]*hitArea
	frame   int      // counts frames (Refresh): an area not drawn in the last is not on the screen
	drawing *hitArea // the area being drawn, which hits go into
	org     struct {
		row, col int
		ok       bool
	}
	off struct{ x, y int } // the drawing's cells from the Paint's: frames, lists

	last struct { // the last left press, for double and triple clicks
		row, col, n int
		at          time.Time
	}
	drag     func(x, y int, down bool) // a drag being followed (Poll)
	dragAt   spot                      // the hit it started on: where its drawing is
	dragPage page                      // and the page it was on
	at       spot                      // the hit a report is being given to

	choose func(title string, items []string) (string, bool) // a menu (tests set it)
}

// clickable is a Mint Draw that records the hits of what it draws as area
// name.
func (a *App) clickable(name string, draw func(*mint.Paint, bool)) func(*mint.Paint, bool) {
	return func(p *mint.Paint, focused bool) {
		ms := &a.ms
		if ms.areas == nil {
			ms.areas = map[string]*hitArea{}
		}
		ar := ms.areas[name]
		if ar == nil {
			ar = &hitArea{name: name}
			ms.areas[name] = ar
		}
		ar.page, ar.frame, ar.hits = a.page, ms.frame, ar.hits[:0]
		row, col, ok := p.Origin()
		w, h := p.Size()
		ar.all = spot{row: row, col: col, w: w, h: h, row0: row, col0: col}
		if !ok {
			ar.all.w = 0 // not on the screen: nothing in it can be clicked
		}
		ms.drawing, ms.org.row, ms.org.col, ms.org.ok = ar, row, col, ok
		ms.off.x, ms.off.y = 0, 0
		defer func() { ms.drawing, ms.org.ok = nil, false }()
		draw(p, focused)
		if name == "code" {
			a.paintAsked(p)
		}
	}
}

// shifted draws with the drawing's cells dx, dy from those it is drawn
// into (a frame's row 1 is the Paint's row 0; a list sits two columns in).
func (a *App) shifted(dx, dy int, draw func()) {
	ms := &a.ms
	ms.off.x += dx
	ms.off.y += dy
	defer func() { ms.off.x -= dx; ms.off.y -= dy }()
	draw()
}

// onHit says that cells x, y to x+w-1, y+h-1 of what is being drawn do
// what do says when clicked. Hits made later are on top.
func (a *App) onHit(x, y, w, h int, do func(e mouseEv) bool) {
	ms := &a.ms
	if ms.drawing == nil || !ms.org.ok || w <= 0 || h <= 0 {
		return
	}
	r0, c0 := ms.org.row+ms.off.y, ms.org.col+ms.off.x
	if ms.drawing.name == "side" {
		if side := a.side; side == sideMixer || side == sideSounds || side == sidePlugins {
			// these keep their own place in the pane (sideps): their hits
			// work on it, as their keys do
			plain := do
			do = func(e mouseEv) (used bool) {
				a.withSide(func() { used = plain(e) })
				return used
			}
		}
	}
	ms.drawing.hits = append(ms.drawing.hits, spot{row: r0 + y, col: c0 + x, w: w, h: h, row0: r0, col0: c0, do: do})
}

// mouse takes a mouse report on a page susynth draws. It reports
// whether the report was used; one that was not goes on to Mint.
func (a *App) mouse(m *mint.Mouse) bool {
	e := mouseOf(m)
	if e.btn == mOther || e.btn == mMiddle {
		return false
	}
	ms := &a.ms
	if e.btn == mLeft {
		l := &ms.last
		if e.row == l.row && e.col >= l.col-1 && e.col <= l.col+1 && time.Since(l.at) <= 450*time.Millisecond {
			l.n = min(3, l.n+1)
		} else {
			l.n = 1
		}
		l.row, l.col, l.at = e.row, e.col, time.Now()
		e.clicks = l.n
		ms.drag = nil
	}
	for _, name := range areaNames {
		ar := ms.areas[name]
		if ar == nil || ar.page != a.page || ar.frame != ms.frame || !ar.all.has(e.row, e.col) {
			continue
		}
		a.areaFocus(name, e)
		used := false
		for i := len(ar.hits) - 1; i >= 0 && !used; i-- {
			if h := ar.hits[i]; h.has(e.row, e.col) {
				e.x, e.y = e.col-h.col0, e.row-h.row0
				ms.at = h
				used = h.do(e)
			}
		}
		if !used {
			a.areaWheel(name, e)
		}
		if e.btn == mRight {
			a.rightMenu(name)
		}
		return true
	}
	return false
}

// startDrag follows the pointer while the left button stays down: fn is
// given the pointer in the cells of the hit's drawing, then down false
// when the button goes up.
func (a *App) startDrag(fn func(x, y int, down bool)) {
	a.ms.drag, a.ms.dragAt, a.ms.dragPage = fn, a.ms.at, a.page
}

// dropDrag stops following a drag: a key was pressed, or the page it
// began on is no longer the one shown. What it had done stays.
func (a *App) dropDrag() { a.ms.drag = nil }

// pollDrag moves a drag on to where the pointer is now.
func (a *App) pollDrag() {
	ms := &a.ms
	if ms.drag == nil {
		return
	}
	if a.page != ms.dragPage || a.prompt != nil || a.tap != nil || a.awaiting != "" {
		a.dropDrag() // what was dragged is not what is shown
		return
	}
	row, col, down, known := mint.Pointer()
	if !known {
		return
	}
	fn := ms.drag
	if !down {
		ms.drag = nil
	}
	fn(col-ms.dragAt.col0, row-ms.dragAt.row0, down)
}

// areaFocus gives the keys to what was clicked: the code, or the tool
// beside it when it takes keys. The wheel moves no focus.
func (a *App) areaFocus(name string, e mouseEv) {
	if e.wheel() != 0 {
		return
	}
	switch name {
	case "code":
		if a.tp.focus {
			a.tp.focus = false
		}
	case "side":
		if _, t := toolOf(a.side); t.keys && !a.tp.focus {
			if a.side == sideTracks {
				if v := a.eng.Snapshot(); len(v.Tracks) > 0 {
					a.chosen(v)
					a.tp.focus = true
				}
				return
			}
			a.tp.focus = true
		}
	}
}

// areaWheel is the wheel over a part of the screen that no hit took: it
// moves the list there as ↑↓ do.
func (a *App) areaWheel(name string, e mouseEv) {
	d := e.wheel()
	if d == 0 {
		return
	}
	k := kk(upDown(d, kUp, kDown))
	switch name {
	case "code":
		a.scrollCode(-3 * d)
	case "side":
		switch a.side {
		case sideLog:
			a.scrollLog(key{kind: k.kind, alt: true}, 3)
		case sideSounds, sidePlugins, sideTracks, sideAutomation:
			a.withFocus(func() { a.handleKey(k) })
		}
	case "page":
		if a.page == pageTracks || a.page == pagePlugins {
			a.handleKey(k)
		}
	}
}

// withFocus runs fn with the keys on the tool beside the code, and gives
// them back if they were the editor's.
func (a *App) withFocus(fn func()) {
	was := a.tp.focus
	a.tp.focus = true
	fn()
	if !was && a.page == pagePlay {
		a.tp.focus = was
	}
}

// ---- the right button -------------------------------------------------------

// menuItem is one line of a right-click menu: what a key does.
type menuItem struct {
	label string
	k     key
}

// rightMenu opens the menu for what was right-clicked: the keys of the
// code, the tool or the page, by name. Choosing one presses its key.
func (a *App) rightMenu(name string) {
	var items []menuItem
	title := ""
	switch name {
	case "code":
		title, items = "Code", a.codeMenu()
	case "side":
		_, t := toolOf(a.side)
		title, items = t.title, a.toolMenu(a.side)
	case "page":
		title, items = pageNames[a.page], a.pageMenu()
	}
	if len(items) == 0 {
		return
	}
	labels := make([]string, len(items))
	for i, it := range items {
		labels[i] = it.label
	}
	choose := a.ms.choose
	if choose == nil {
		if a.ctx == nil {
			return
		}
		choose = func(t string, l []string) (string, bool) {
			return a.ctx.Choose(t, l, "the keys of what is under the pointer · Esc closes")
		}
	}
	got, ok := choose(title, labels)
	if !ok {
		return
	}
	for _, it := range items {
		if it.label == got {
			if name == "side" {
				a.withFocus(func() { a.handleKey(it.k) })
			} else {
				a.handleKey(it.k)
			}
			return
		}
	}
}

// upDown is the + or - key (or what plus and minus are given as) for a
// turn of the wheel: up is more.
func upDown[T any](d int, plus, minus T) T {
	if d > 0 {
		return plus
	}
	return minus
}

func runeKey(r rune) key            { return key{kind: kRune, r: r} }
func altOf(r rune) key              { return key{kind: kRune, r: r, alt: true} }
func ctrlOf(r rune) key             { return key{kind: kCtrl, r: r} }
func kk(kind keyKind) key           { return key{kind: kind} }
func item(l string, k key) menuItem { return menuItem{l, k} }

// codeMenu is the editor's menu: what is done to the code, the cursor's
// chain and the number under it.
func (a *App) codeMenu() []menuItem {
	items := []menuItem{
		item("Run the code  Alt+Enter", key{kind: kEnter, alt: true}),
		item("Run this block  ^E", ctrlOf('e')),
		item("Stop  ^G", ctrlOf('g')),
	}
	if a.numberUnderCursor() {
		items = append(items,
			item("Nudge the number up  Alt+↑", key{kind: kUp, alt: true}),
			item("Nudge the number down  Alt+↓", key{kind: kDown, alt: true}))
	}
	if _, _, ok := a.ed.Selection(); ok {
		items = append(items, item("Cut  ^X", ctrlOf('x')), item("Copy  ^C", ctrlOf('c')))
	}
	if a.clipboard != "" {
		items = append(items, item("Paste  ^V", ctrlOf('v')))
	}
	items = append(items, item("Select all  ^A", ctrlOf('a')), item("Undo  ^Z", ctrlOf('z')))
	if a.loopOnCursor() != "" {
		if _, ok := a.partMover(); ok {
			items = append(items, item(a.w("This {part} alone  Alt+e"), altOf('e')))
		}
		items = append(items,
			item(a.w("Solo this {part}  Alt+S"), altOf('S')),
			item("Its level up  Alt+=", altOf('=')),
			item("Its level down  Alt+-", altOf('-')),
			item("Its note's level and length  Alt+d", altOf('d')),
			item("Save it as a preset  Alt+Z", altOf('Z')))
	}
	return append(items, item("Give the mouse back to the terminal  Alt+O", altOf('O')))
}

// toolMenu is the menu of a tool beside the code: its keys.
func (a *App) toolMenu(s sidePane) []menuItem {
	back := item("Keys back to the editor  Esc", kk(kEsc))
	switch s {
	case sideTracks:
		if len(a.eng.Snapshot().Tracks) == 0 {
			return nil // nothing playing: nothing to mute or solo
		}
		return append(a.tracksMenu(), back)
	case sideMixer:
		return append(mixerMenu(), back)
	case sideSounds:
		return []menuItem{item("Preview  ⏎", kk(kEnter)), item("Insert into the code  i", runeKey('i')), item("Fold  ←", kk(kLeft)), item("Open  →", kk(kRight)), back}
	case sidePlugins:
		return []menuItem{item("Its controls  ⏎", kk(kEnter)), item("In a window  w", runeKey('w')), item("Play it  p", runeKey('p')), back}
	case sideSample:
		return []menuItem{
			item("Hear it  ⏎", kk(kEnter)), item("Fit it to the tempo  f", runeKey('f')), item("A beat longer  +", runeKey('+')), item("A beat shorter  -", runeKey('-')),
			item("Its hits to the beat  g", runeKey('g')), item("As a melody  t", runeKey('t')), item(a.w("Slice it for a {part}  s"), runeKey('s')),
			item("Record a new one  r", runeKey('r')), item("Not fitted  x", runeKey('x')), back}
	case sideSong:
		return []menuItem{
			item("Choose or type  ⏎", kk(kEnter)), item("More  →", kk(kRight)), item("Less  ←", kk(kLeft)),
			item("Take out  x", runeKey('x')), back}
	case sideChain:
		return []menuItem{
			item("Choose or type  ⏎", kk(kEnter)), item("More  →", kk(kRight)), item("Less  ←", kk(kLeft)),
			item("Bypass the effect  ␣", runeKey(' ')), item("Effect earlier  <", runeKey('<')), item("Effect later  >", runeKey('>')),
			item("Take out  x", runeKey('x')), item(a.w("Next {part}  ]"), runeKey(']')), item(a.w("{Part} before  ["), runeKey('[')),
			item("Mute  u", runeKey('u')), item("Solo  s", runeKey('s')), back}
	case sideArrange:
		return []menuItem{
			item("In or out of the section  ␣", runeKey(' ')), item("More  +", runeKey('+')), item("Less  -", runeKey('-')),
			item("Type it  ⏎", kk(kEnter)), item("New section  n", runeKey('n')), item("Delete the section  x", runeKey('x')),
			item("Earlier  <", runeKey('<')), item("Later  >", runeKey('>')), item("Rename  r", runeKey('r')),
			item("Go there  g", runeKey('g')), item("Loop it  l", runeKey('l')), back}
	case sideAutomation:
		return []menuItem{
			item("Value up  →", kk(kRight)), item("Value down  ←", kk(kLeft)), item("Later  ]", runeKey(']')), item("Earlier  [", runeKey('[')),
			item("Glide  o", runeKey('o')), item("Type it  ⏎", kk(kEnter)), item("New point  n", runeKey('n')), item("Delete the point  x", runeKey('x')),
			item("Next control  Tab", kk(kTab)), item("Add a control  a", runeKey('a')), back}
	case sideDevice:
		return []menuItem{
			item("Record  r", runeKey('r')), item("Stop recording  ␣", runeKey(' ')), item("Take before  ,", runeKey(',')), item("Take after  .", runeKey('.')),
			item("Octave down  z", runeKey('z')), item("Octave up  x", runeKey('x')), item("Softer  c", runeKey('c')), item("Louder  v", runeKey('v')),
			item("Shorter notes  b", runeKey('b')), item("Longer notes  n", runeKey('n')), item("What the keys play  m", runeKey('m')),
			item("What this pad or fader does  ⏎", kk(kEnter)), item("Quicker  q", runeKey('q')), item("How late  /", runeKey('/')), back}
	}
	return nil
}

func (a *App) tracksMenu() []menuItem {
	if a.tp.steps {
		return []menuItem{
			item("Note on or off  ␣", runeKey(' ')), item("Up a semitone  ↑", kk(kUp)), item("Down a semitone  ↓", kk(kDown)),
			item("Louder  +", runeKey('+')), item("Quieter  -", runeKey('-')), item("Longer  .", runeKey('.')), item("Shorter  ,", runeKey(',')),
			item("Slide into it  g", runeKey('g')), item("Copy the steps  c", runeKey('c')), item("Paste steps  v", runeKey('v')),
			item("Twice the steps  }", runeKey('}')), item("Half the steps  {", runeKey('{')), item("Back to the tracks  Esc", kk(kEsc))}
	}
	return []menuItem{
		item("Its steps  ⏎", kk(kEnter)), item("Its code  e", runeKey('e')), item("Its panel  p", runeKey('p')), item("Mute  u", runeKey('u')), item("Solo  s", runeKey('s')),
		item("Level up  →", kk(kRight)), item("Level down  ←", kk(kLeft)),
		item("Filter closer  ,", runeKey(',')), item("Filter open  .", runeKey('.')), item("Stop it  k", runeKey('k'))}
}

func mixerMenu() []menuItem {
	return []menuItem{
		item("Mute  u", runeKey('u')), item("Solo  s", runeKey('s')), item("Level up  +", runeKey('+')), item("Level down  -", runeKey('-')),
		item("Unity  0", runeKey('0')), item("Filter closer  ,", runeKey(',')), item("Filter open  .", runeKey('.')),
		item("Learn a MIDI knob  l", runeKey('l')), item("Forget the knob  L", runeKey('L')),
		item("Keep this mix  k", runeKey('k')), item("Go to a kept mix  g", runeKey('g')), item("The master's controls  Tab", kk(kTab))}
}

// pageMenu is the menu of a page susynth draws itself.
func (a *App) pageMenu() []menuItem {
	switch a.page {
	case pageTracks:
		if len(a.eng.Snapshot().Tracks) == 0 {
			return nil
		}
		return a.tracksMenu()
	case pageMixer:
		return mixerMenu()
	case pageRoll:
		return []menuItem{item("Play  ^P", ctrlOf('p')), item("Stop  ^G", ctrlOf('g')), item("Record  ^R", ctrlOf('r'))}
	}
	return nil
}

// ---- the mouse on or off ----------------------------------------------------

// setMouse takes the mouse (on), or gives it back to the terminal so its
// own select and copy work, and keeps the choice.
func (a *App) setMouse(on bool, say bool) {
	mint.SetMouse(on)
	a.dropDrag()
	if a.cfg.MouseOff != !on {
		a.cfg.MouseOff = !on
		a.saveConfig()
	}
	if !say {
		return
	}
	if on {
		a.say("the mouse: click, drag to select, the wheel scrolls, right-click for a menu · Alt+O gives it back to the terminal", false)
	} else {
		a.say("the mouse is the terminal's: select and copy as it does · Alt+O takes it again", false)
	}
}
