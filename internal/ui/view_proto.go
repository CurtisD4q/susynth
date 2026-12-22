package ui

import (
	"encoding/gob"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Viewer windows: `susynth-glicol view PAGE` shows one page of a running susynth-glicol
// in a terminal of its own, so it can go on another monitor. The susynth-glicol
// being played draws the page at the viewer's size and sends it over a
// local socket; the viewer paints what it is sent and sends back its size
// and the keys pressed in it. One engine, so every window shows the same
// thing, and the keys a page takes act there as they would in the main
// window.

// viewPages are the pages a viewer can show, by the name `susynth-glicol view`
// takes, in the order they are offered.
var viewPages = []viewPage{
	{"tracks", "Tracks"},
	{"roll", "Piano roll"},
	{"mixer", "Mixer"},
	{"log", "Log"},
	{"midi", "MIDI device"},
	{"chain", "Chain"},
	{"song", "Song"},
	{"samples", "Samples"},
}

type viewPage struct{ name, title string }

// codePage is the code in a window of its own (Alt+v then 0): the set as
// the editor has it, lit as it plays, scrolled on its own.
var codePage = viewPage{"code", "Code"}

// viewPageNamed is the page a name means: its own name, or its title in
// any case, with or without spaces or dashes ("piano-roll", "Piano roll").
// "plugin:NAME" is plug-in NAME's own window.
func viewPageNamed(s string) (viewPage, bool) {
	if name, ok := strings.CutPrefix(s, plugViewPrefix); ok && strings.TrimSpace(name) != "" {
		name = strings.TrimSpace(name)
		return viewPage{plugViewPrefix + name, name}, true
	}
	norm := func(s string) string {
		return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(s))
	}
	for _, p := range append([]viewPage{codePage}, viewPages...) {
		if norm(s) == p.name || norm(s) == norm(p.title) || (p.name == "roll" && norm(s) == "pianoroll") {
			return p, true
		}
	}
	return viewPage{}, false
}

func viewPageNames() string {
	ns := []string{codePage.name}
	for _, p := range viewPages {
		ns = append(ns, p.name)
	}
	return strings.Join(ns, ", ") + " or plugin:NAME"
}

// viewMsg is everything sent either way: the viewer's hello, size and
// keys; susynth-glicol's frames and goodbye. Unused fields are left empty.
type viewMsg struct {
	Kind string // "hello", "size", "key" (viewer); "frame", "rows", "bye" (susynth-glicol)

	Page string // hello
	// Parts, in a hello, says the viewer takes "rows": a frame as only the
	// rows that differ from the frame before it. One that does not say so
	// is sent every frame whole.
	Parts bool
	W, H  int // hello, size, frame

	Key viewKey // key

	Title, Info string  // frame: the pane's title and the line beside it
	Theme       string  // frame: the theme susynth-glicol is drawn in
	Cells       []vCell // frame: H rows of W cells; rows: the rows in Rows, W cells each
	Rows        []int   // rows: which rows of the frame before are replaced
	Text        string  // bye: why
}

// rowsFrom is frame m as the rows that differ from last, the frame its
// viewer has: a page that scrolls a line or moves a meter is a few rows
// of a few hundred cells, not the whole of it. ok is false when m must go
// whole (it is another size, or there is no frame before it).
func (m viewMsg) rowsFrom(last *viewMsg) (part viewMsg, ok bool) {
	if last == nil || m.Kind != "frame" || last.W != m.W || last.H != m.H || len(m.Cells) != m.W*m.H || len(last.Cells) != len(m.Cells) {
		return m, false
	}
	part = viewMsg{Kind: "rows", W: m.W, H: m.H, Title: m.Title, Info: m.Info, Theme: m.Theme, Rows: []int{}}
	for y := 0; y < m.H; y++ {
		row := m.Cells[y*m.W : (y+1)*m.W]
		if !slices.Equal(row, last.Cells[y*m.W:(y+1)*m.W]) {
			part.Rows = append(part.Rows, y)
			part.Cells = append(part.Cells, row...)
		}
	}
	return part, true
}

// onto is the frame a "rows" message makes of last, the frame before it,
// or nil if it is not of that frame (which cannot be, as each viewer is
// sent its rows in order, but a picture half another is not to be shown).
func (m viewMsg) onto(last *viewMsg) *viewMsg {
	if last == nil || last.W != m.W || last.H != m.H || len(m.Cells) != len(m.Rows)*m.W || len(last.Cells) != m.W*m.H {
		return nil
	}
	out := viewMsg{Kind: "frame", W: m.W, H: m.H, Title: m.Title, Info: m.Info, Theme: m.Theme, Cells: slices.Clone(last.Cells)}
	for i, y := range m.Rows {
		if y < 0 || y >= m.H {
			return nil
		}
		copy(out.Cells[y*m.W:(y+1)*m.W], m.Cells[i*m.W:(i+1)*m.W])
	}
	return &out
}

// viewKey is a key as it goes over the socket.
type viewKey struct {
	Kind  int
	R     rune
	Alt   bool
	Shift bool
	Ctrl  bool
}

func toViewKey(k key) viewKey {
	return viewKey{Kind: int(k.kind), R: k.r, Alt: k.alt, Shift: k.shift, Ctrl: k.ctrl}
}

func (v viewKey) key() key {
	return key{kind: keyKind(v.Kind), r: v.R, alt: v.Alt, shift: v.Shift, ctrl: v.Ctrl}
}

// vCell is one character in its colours. F holds bold (1), reverse (2)
// and dim (4).
type vCell struct {
	R      rune
	Fg, Bg int32
	F      uint8
}

func toVCell(c cell) vCell {
	v := vCell{R: c.r, Fg: c.s.fg, Bg: c.s.bg}
	if c.s.bold {
		v.F |= 1
	}
	if c.s.rev {
		v.F |= 2
	}
	if c.s.dim {
		v.F |= 4
	}
	return v
}

func (v vCell) style() style {
	return style{fg: v.Fg, bg: v.Bg, bold: v.F&1 != 0, rev: v.F&2 != 0, dim: v.F&4 != 0}
}

// viewConn is one end of a viewer's connection.
type viewConn struct {
	c   net.Conn
	mu  sync.Mutex // one message at a time
	enc *gob.Encoder
	dec *gob.Decoder
}

func newViewConn(c net.Conn) *viewConn {
	return &viewConn{c: c, enc: gob.NewEncoder(c), dec: gob.NewDecoder(c)}
}

func (v *viewConn) send(m viewMsg) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.c.SetWriteDeadline(time.Now().Add(2 * time.Second)) // a viewer that stops reading is dropped
	return v.enc.Encode(m)
}

func (v *viewConn) recv() (viewMsg, error) {
	var m viewMsg
	err := v.dec.Decode(&m)
	return m, err
}

// viewDir is the folder susynth-glicol's sockets are in: one only this user can
// open, in the runtime folder where there is one.
func viewDir() string {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		return filepath.Join(os.TempDir(), fmt.Sprintf("susynth-glicol-%d", os.Getuid()))
	}
	return filepath.Join(base, "susynth-glicol")
}

// viewSocket is the socket of the susynth-glicol with process number pid.
func viewSocket(dir string, pid int) string {
	return filepath.Join(dir, strconv.Itoa(pid)+".sock")
}

// dialView connects to a running susynth-glicol: the one with socket socket, or
// process number to, or else the newest that answers.
func dialView(dir string, to int, socket string) (*viewConn, error) {
	if socket == "" {
		// Only a folder of this user's own: somebody else's could hold a
		// socket that is not susynth-glicol.
		if err := privateDir(dir); err != nil {
			return nil, errNoSusynth
		}
	}
	if socket != "" {
		c, err := net.DialTimeout("unix", socket, time.Second)
		if err != nil {
			return nil, errNoSusynth
		}
		return newViewConn(c), nil
	}
	if to > 0 {
		c, err := net.DialTimeout("unix", viewSocket(dir, to), time.Second)
		if err != nil {
			return nil, fmt.Errorf("no susynth-glicol with process number %d is running", to)
		}
		return newViewConn(c), nil
	}
	socks, _ := filepath.Glob(filepath.Join(dir, "*.sock"))
	type sock struct {
		path string
		at   time.Time
	}
	var ss []sock
	for _, p := range socks {
		if fi, err := os.Stat(p); err == nil {
			ss = append(ss, sock{p, fi.ModTime()})
		}
	}
	sort.Slice(ss, func(i, j int) bool { return ss[i].at.After(ss[j].at) })
	for _, s := range ss {
		if c, err := net.DialTimeout("unix", s.path, time.Second); err == nil {
			return newViewConn(c), nil
		}
	}
	return nil, errNoSusynth
}

var errNoSusynth = errors.New("no susynth-glicol is running")
