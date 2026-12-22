package ui

import (
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// The susynth-glicol side of viewer windows: a socket for viewers to join, and
// each frame (from poll, on the drawing goroutine) every viewer's page drawn
// at its size and the keys pressed in it acted on.

type viewServer struct {
	ln   net.Listener
	path string

	mu      sync.Mutex
	viewers []*viewer

	keys  chan viewKeyFrom // keys from viewers, for poll to act on
	joins atomic.Int64     // windows that have joined, ever
}

type viewKeyFrom struct {
	v *viewer
	k key
}

// viewer is one window showing a page.
type viewer struct {
	page viewPage
	conn *viewConn

	mu   sync.Mutex
	w, h int

	// The window is a place of its own: where its Tracks are scrolled to,
	// and its Mixer's cursor and layout. Used on the drawing goroutine.
	at place
	ps pageState

	plug *plugViewState // a plug-in's window: its own place in the controls

	// a code window: the line at its top, and the line it is on
	codeTop, codeRow int

	last   viewMsg // the frame last sent, to send only a changed one
	closed atomic.Bool

	out atomic.Pointer[viewMsg] // the newest frame to send
	// parts is set for a viewer that takes a frame as the rows that
	// differ from the one before
	parts bool
	wake  chan struct{}
}

// startViews opens the socket viewers join. Without one (no folder for it,
// say) susynth-glicol plays as ever, and Alt+v says why there are no viewers.
func (a *App) startViews() error {
	dir := viewDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := privateDir(dir); err != nil {
		return err
	}
	path := viewSocket(dir, os.Getpid())
	os.Remove(path) // left by a susynth-glicol that crashed with this process number
	ln, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		os.Remove(path)
		return err
	}
	s := &viewServer{ln: ln, path: path, keys: make(chan viewKeyFrom, 64)}
	a.views = s
	go s.accept()
	return nil
}

func (s *viewServer) accept() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return // closed
		}
		go s.join(newViewConn(c))
	}
}

// join reads a viewer's hello, then its sizes and keys until it goes.
func (s *viewServer) join(conn *viewConn) {
	m, err := conn.recv()
	if err != nil || m.Kind != "hello" {
		conn.c.Close()
		return
	}
	p, ok := viewPageNamed(m.Page)
	if !ok {
		conn.send(viewMsg{Kind: "bye", Text: "susynth-glicol has no page " + m.Page + " to show (it has " + viewPageNames() + ")"})
		conn.c.Close()
		return
	}
	s.joins.Add(1)
	w, h := viewSize(m.W, m.H)
	v := &viewer{page: p, conn: conn, w: w, h: h, parts: m.Parts, wake: make(chan struct{}, 1)}
	if name, ok := strings.CutPrefix(p.name, plugViewPrefix); ok {
		v.plug = &plugViewState{ps: pageState{plug: name}}
	}
	s.mu.Lock()
	s.viewers = append(s.viewers, v)
	s.mu.Unlock()
	go v.write()
	defer v.close()
	for {
		m, err := conn.recv()
		if err != nil {
			return
		}
		switch m.Kind {
		case "size":
			v.mu.Lock()
			v.w, v.h = viewSize(m.W, m.H)
			v.mu.Unlock()
		case "key":
			select {
			case s.keys <- viewKeyFrom{v, m.Key.key()}:
			default: // poll is behind: a key too many is dropped, not queued forever
			}
		}
	}
}

// viewMaxW and viewMaxH are the largest window a viewer is drawn at. A
// viewer that says it is bigger (a damaged or hostile one) is drawn at
// this size, so it cannot make the instrument draw, or run out of memory
// on, a frame of millions of cells while it plays.
const viewMaxW, viewMaxH = 1000, 500

// viewSize is a viewer's own size, held to what a window can be.
func viewSize(w, h int) (int, int) {
	return min(max(w, 0), viewMaxW), min(max(h, 0), viewMaxH)
}

// write sends the newest frame whenever there is one: a slow viewer gets
// fewer frames, never old ones, and never holds up the drawing.
func (v *viewer) write() {
	var last *viewMsg // the frame the viewer has
	for range v.wake {
		if m := v.out.Swap(nil); m != nil {
			out := *m
			if v.parts {
				out, _ = m.rowsFrom(last) // only the rows that differ from it
			}
			if v.conn.send(out) != nil {
				v.close()
				return
			}
			if m.Kind == "frame" {
				last = m
			}
		}
	}
}

func (v *viewer) send(m viewMsg) {
	v.out.Store(&m)
	select {
	case v.wake <- struct{}{}:
	default:
	}
}

func (v *viewer) close() {
	if v.closed.CompareAndSwap(false, true) {
		v.conn.c.Close()
		close(v.wake)
	}
}

// stop closes the socket and every viewer, which then wait for susynth-glicol to
// come back.
func (s *viewServer) stop() {
	s.ln.Close()
	os.Remove(s.path)
	s.mu.Lock()
	vs := s.viewers
	s.viewers = nil
	s.mu.Unlock()
	for _, v := range vs {
		v.close()
	}
}

// pollViews runs each frame on the drawing goroutine: it acts on the keys
// viewers sent, and sends each viewer its page if it has changed.
func (a *App) pollViews() {
	s := a.views
	if s == nil {
		return
	}
	a.checkViewWatch(time.Now())
	for {
		select {
		case kv := <-s.keys:
			if !kv.v.closed.Load() {
				a.viewKeyPressed(kv.v, kv.k)
			}
			continue
		default:
		}
		break
	}
	s.mu.Lock()
	s.viewers = slices.DeleteFunc(s.viewers, func(v *viewer) bool { return v.closed.Load() })
	vs := slices.Clone(s.viewers)
	s.mu.Unlock()
	for _, v := range vs {
		v.mu.Lock()
		w, h := v.w, v.h
		v.mu.Unlock()
		if w < 10 || h < 3 {
			continue
		}
		m := a.drawView(v, w, h)
		if m.W == v.last.W && m.H == v.last.H && m.Info == v.last.Info && slices.Equal(m.Cells, v.last.Cells) {
			continue
		}
		v.last = m
		v.send(m)
	}
}

// drawView is a viewer's page drawn at w × h, with its title and keys.
func (a *App) drawView(v *viewer, w, h int) viewMsg {
	f := newFrame(w, h+1, a.th.Base) // row 0 is where a pane's title goes
	snap := a.eng.Snapshot()
	m := viewMsg{Kind: "frame", W: w, H: h, Title: v.page.title, Theme: a.th.Name}
	switch v.page.name {
	case "tracks":
		v.at.keys, v.at.spread = true, true // a window has the keys and the width
		a.drawTracks(f, 0, 0, w, h, snap, &v.at)
		if n := len(snap.Tracks); n > 0 {
			m.Info = fmt.Sprintf("%d playing", n)
		}
	case "roll":
		a.drawRoll(f, 0, 0, w, h, snap)
	case "mixer":
		// the Mixer page in the main window keeps its own cursor and layout
		a.withState(&v.ps, func() {
			a.drawMixer(f, w, h)
			m.Info = a.mixerHint() // the strip the keys are on
		})
	case "log":
		a.drawLog(f, 0, 0, w, h)
	case "midi":
		// the keyboard, the pads and the faders, with the keys
		a.withDeviceKeys(func() { a.drawDeviceFull(f, w, h) })
		m.Info = a.deviceLine()
	case "chain":
		a.withDeviceKeys(func() { a.drawChain(f, w, h, snap) })
		m.Info = a.chainLine()
	case "song":
		a.withDeviceKeys(func() { a.drawSong(f, w, h) })
		m.Info = a.songLine()
	case "samples":
		a.withDeviceKeys(func() { a.drawSamples(f, w, h) })
		m.Info = a.sampleLine()
	case "code":
		a.drawCodeView(f, v, w, h)
		m.Info = fmt.Sprintf("line %d of %d · ↑↓ PgUp PgDn scroll", v.codeRow+1, len(a.ed.lines))
	default:
		if v.plug != nil {
			if a.plugs == nil {
				f.text(0, 2, "plug-ins cannot run in this susynth-glicol", a.th.Muted, w)
				break
			}
			// a column in, so ▸ and a space come before the chosen control
			inner := newFrame(w-1, h+1, a.th.Base)
			a.drawPlugView(inner, v.plug, w-1, h, &m)
			rows := inner.unshade(a.th.CursorRow.bg)
			f.blit(inner, 1)
			for y := range rows {
				rows[y]++
			}
			f.mark(rows, cell{'▸', a.th.Title})
		}
	}
	f.mark(f.unshade(a.th.CursorRow.bg), cell{'▸', a.th.Title})
	m.Cells = make([]vCell, 0, w*h)
	for _, c := range f.cells[w:] {
		m.Cells = append(m.Cells, toVCell(c))
	}
	return m
}

// viewKeyPressed is a key pressed in a viewer: the page's own keys, and
// play, stop and record. Quitting, saving and the editor's keys stay in
// the main window.
func (a *App) viewKeyPressed(v *viewer, k key) {
	if k.kind == kCtrl {
		switch k.r {
		case 'p', 'g', 'r':
			a.ctrlKey(k.r)
		}
		return
	}
	if v.plug != nil && a.plugs != nil && k.kind != kPaste {
		a.plugViewKey(v.plug, k)
		return
	}
	if k.kind == kPaste || (k.kind == kEsc && (v.page.name != "tracks" || !a.tp.steps)) {
		return
	}
	switch v.page.name {
	case "tracks":
		if !tracksViewKey(k) || (k.kind == kEsc && !a.tp.steps) {
			return
		}
		focus := a.tp.focus
		a.tracksKey(k)
		a.tp.focus = focus // the keys stay where they were in the main window
	case "mixer":
		a.withState(&v.ps, func() { a.mixerKey(k) })
	case "midi":
		if k.kind == kEnter || (k.kind == kRune && k.r == 'm' && !k.alt) {
			// these ask a question, which the main window asks and answers
			a.say("what a pad or fader does, and the chain the keys play, are set in the main window (Alt+m, MIDI)", false)
			return
		}
		focus := a.tp.focus
		a.deviceKey(k)
		a.tp.focus = focus // the keys stay where they were in the main window
	case "chain", "song", "samples":
		// its keys work here; what is asked for is asked in the main window
		focus, side := a.tp.focus, a.side
		a.tp.focus, a.side, a.cp.window = true, sideChain, true
		switch v.page.name {
		case "song":
			a.side = sideSong
			a.songKey(k)
		case "samples":
			a.side = sideSample
			a.sampleKey(k)
		default:
			a.chainKey(k)
		}
		a.cp.window = false
		a.tp.focus, a.side = focus, side
	case "log":
		v.mu.Lock()
		h := v.h
		v.mu.Unlock()
		a.scrollLog(k, h-1)
	case "code":
		v.mu.Lock()
		h := v.h
		v.mu.Unlock()
		v.codeRow = codeViewMove(v.codeRow, k, h-1, len(a.ed.lines))
	}
}

// drawCodeView draws the code as the editor has it, at the code window's
// own place: lit as it plays, with its errors, and no cursor or selection
// of the main window's.
func (a *App) drawCodeView(f *frame, v *viewer, w, h int) {
	main := a.ed
	view := *main
	view.row = min(v.codeRow, max(0, len(main.lines)-1))
	view.col, view.top, view.left, view.selecting = 0, v.codeTop, 0, false
	a.ed = &view
	defer func() { a.ed = main }()
	a.drawEditor(f, 0, 0, w, h)
	v.codeTop, v.codeRow = view.top, view.row
}

// codeViewMove is where a key takes a code window's line.
func codeViewMove(row int, k key, page, n int) int {
	switch k.kind {
	case kUp:
		row--
	case kDown:
		row++
	case kPgUp:
		row -= max(1, page)
	case kPgDn:
		row += max(1, page)
	case kHome:
		row = 0
	case kEnd:
		row = n - 1
	}
	return max(0, min(row, n-1))
}

// tracksViewKey reports whether k is one of the Tracks pane's keys.
func tracksViewKey(k key) bool {
	switch k.kind {
	case kUp, kDown, kLeft, kRight, kHome, kEnd, kEnter, kTab, kEsc:
		return !k.alt
	case kRune:
		return !k.alt && strings.ContainsRune("usk0,.<>=+-_lL gcvx{}", k.r)
	}
	return false
}

// privateDir reports whether dir is a real folder of this user's that
// nobody else can write to. A viewer's keys reach the editor, so a socket
// folder somebody else made (in /tmp, where there is no runtime folder)
// must not be used: they could put their own socket in it.
func privateDir(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return fmt.Errorf("%s belongs to somebody else, so viewers are off", dir)
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%s can be written to by others, so viewers are off", dir)
	}
	return nil
}
