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
)

// The susynth side of viewer windows: a socket for viewers to join, and
// each frame (from poll, on the drawing goroutine) every viewer's page drawn
// at its size and the keys pressed in it acted on.

type viewServer struct {
	ln   net.Listener
	path string

	mu      sync.Mutex
	viewers []*viewer

	keys chan viewKeyFrom // keys from viewers, for poll to act on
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

	wide bool // the Mixer's layout at this viewer's size (see drawView)

	plug *plugViewState // a plug-in's window: its own place in the controls

	last   viewMsg // the frame last sent, to send only a changed one
	closed atomic.Bool

	out  atomic.Pointer[viewMsg] // the newest frame to send
	wake chan struct{}
}

// startViews opens the socket viewers join. Without one (no folder for it,
// say) susynth plays as ever, and Alt+v says why there are no viewers.
func (a *App) startViews() error {
	dir := viewDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := privateDir(dir); err != nil {
		return err
	}
	path := viewSocket(dir, os.Getpid())
	os.Remove(path) // left by a susynth that crashed with this process number
	ln, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	os.Chmod(path, 0o600)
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
		conn.send(viewMsg{Kind: "bye", Text: "susynth has no page " + m.Page + " to show (it has " + viewPageNames() + ")"})
		conn.c.Close()
		return
	}
	v := &viewer{page: p, conn: conn, w: m.W, h: m.H, wake: make(chan struct{}, 1)}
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
			v.w, v.h = m.W, m.H
			v.mu.Unlock()
		case "key":
			select {
			case s.keys <- viewKeyFrom{v, m.Key.key()}:
			default: // poll is behind: a key too many is dropped, not queued forever
			}
		}
	}
}

// write sends the newest frame whenever there is one: a slow viewer gets
// fewer frames, never old ones, and never holds up the drawing.
func (v *viewer) write() {
	for range v.wake {
		if m := v.out.Swap(nil); m != nil {
			if v.conn.send(*m) != nil {
				v.close()
				return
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

// stop closes the socket and every viewer, which then wait for susynth to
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

// viewing reports whether a viewer window shows page name.
func (a *App) viewing(name string) bool {
	if a.views == nil {
		return false
	}
	a.views.mu.Lock()
	defer a.views.mu.Unlock()
	for _, v := range a.views.viewers {
		if v.page.name == name && !v.closed.Load() {
			return true
		}
	}
	return false
}

// drawView is a viewer's page drawn at w × h, with its title and keys.
func (a *App) drawView(v *viewer, w, h int) viewMsg {
	f := newFrame(w, h+1, a.th.Base) // row 0 is where a pane's title goes
	snap := a.eng.Snapshot()
	m := viewMsg{Kind: "frame", W: w, H: h, Title: v.page.title, Theme: a.th.Name}
	switch v.page.name {
	case "tracks":
		a.drawTracks(f, 0, 0, w, h, snap)
		if n := len(snap.Tracks); n > 0 {
			m.Info = fmt.Sprintf("%d playing", n)
		}
		m.Hints = "↑↓ choose  ←→ level  u mute  s solo  , . filter  k stop  ⏎ code  q close"
	case "roll":
		a.drawRoll(f, 0, 0, w, h, snap)
		m.Hints = "^P play  ^G stop  ^R rec  q close"
	case "mixer":
		wide := a.ps.wide // the Mixer page in the main window keeps its own
		a.drawMixer(f, w, h)
		v.wide, a.ps.wide = a.ps.wide, wide
		m.Info = "a strip for each loop, then the master"
		m.Hints = "arrows move  u mute  s solo  , . filter  0 unity  Tab master  q close"
	case "log":
		a.drawLog(f, 0, 0, w, h)
		m.Hints = "↑↓ PgUp PgDn scroll  End newest  q close"
	default:
		if v.plug != nil {
			if a.plugs == nil {
				f.text(0, 2, "plug-ins cannot run in this susynth", a.th.Muted, w)
				break
			}
			a.drawPlugView(f, v.plug, w, h, &m)
		}
	}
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
	if k.kind == kEsc || k.kind == kPaste {
		return
	}
	switch v.page.name {
	case "tracks":
		if !tracksViewKey(k) {
			return
		}
		focus := a.tp.focus
		a.tracksKey(k)
		if k.kind != kEnter {
			a.tp.focus = focus // the keys stay where they were in the main window
		}
	case "mixer":
		wide := a.ps.wide
		a.ps.wide = v.wide
		a.mixerKey(k)
		a.ps.wide = wide
	case "log":
		v.mu.Lock()
		h := v.h
		v.mu.Unlock()
		a.scrollLog(k, h-1)
	}
}

// tracksViewKey reports whether k is one of the Tracks pane's keys.
func tracksViewKey(k key) bool {
	switch k.kind {
	case kUp, kDown, kLeft, kRight, kHome, kEnd, kEnter:
		return !k.alt
	case kRune:
		return !k.alt && strings.ContainsRune("usk0,.<>=+-_lL", k.r)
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
