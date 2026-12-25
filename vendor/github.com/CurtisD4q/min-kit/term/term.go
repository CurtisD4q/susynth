package term

import (
	"errors"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"
)

const Esc = "\x1b["

// Reset clears all colours and attributes.
const Reset = Esc + "0m"

func MoveTo(r, c int) string {
	return Esc + strconv.Itoa(r) + ";" + strconv.Itoa(c) + "H"
}

func Out(s string) { _, _ = os.Stdout.WriteString(s) }

// ── raw mode ─────────────────────────────────────────────────────────────────

var (
	savedTermios *syscall.Termios
	screenActive bool
	sigCh        chan os.Signal
)

func tcget(fd int) (*syscall.Termios, error) {
	var t syscall.Termios
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), ioctlGetTermios, uintptr(unsafe.Pointer(&t))); e != 0 {
		return nil, e
	}
	return &t, nil
}

func tcset(fd int, t *syscall.Termios) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), ioctlSetTermios, uintptr(unsafe.Pointer(t))); e != 0 {
		return e
	}
	return nil
}

// ScreenEnter switches to the alternate screen in raw mode with the cursor
// hidden, SGR mouse reporting, and bracketed paste enabled according to the
// probed terminal capability runtime.
func ScreenEnter() {
	if screenActive {
		return
	}
	rt.profile = loadOrProbeTermProfile(false)
	rt.initSignals()
	if hooks.Enter != nil {
		hooks.Enter()
	}
	if t, err := tcget(0); err == nil {
		saved := *t
		savedTermios = &saved
		raw := *t
		makeRaw(&raw)
		raw.Cc[syscall.VMIN] = 0
		raw.Cc[syscall.VTIME] = 1
		_ = tcset(0, &raw)
	}
	Out(rt.enterSeq())
	screenActive = true

	// If we are killed, put the terminal back first.
	sigCh = make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT)
	go func(ch chan os.Signal) {
		if s, ok := <-ch; ok {
			ScreenLeave()
			signal.Reset(s)
			_ = syscall.Kill(os.Getpid(), s.(syscall.Signal))
		}
	}(sigCh)
}

// ScreenLeave restores the terminal exactly as ScreenEnter found it.
func ScreenLeave() {
	if !screenActive {
		return
	}
	Out(rt.leaveSeq())
	lastFrame.Lock()
	lastFrame.s = ""
	lastFrame.Unlock()
	if savedTermios != nil {
		_ = tcset(0, savedTermios)
	}
	if sigCh != nil {
		signal.Stop(sigCh)
		close(sigCh)
		sigCh = nil
	}
	screenActive = false
}

// SizeFunc reports the terminal's rows and columns. Tests replace it so a
// frame can be drawn at a fixed size without a real terminal.
var SizeFunc = func() (int, int) {
	var ws struct{ Row, Col, X, Y uint16 }
	for _, fd := range []int{0, 1} {
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&ws))); e == 0 && ws.Row > 0 && ws.Col > 0 {
			return int(ws.Row), int(ws.Col)
		}
	}
	return 24, 80
}

// Bleed is how many columns at each side of what is laid out fall off the
// terminal's edges. A screen keeps a blank column at each side; with Bleed
// 1 those two columns are outside the terminal, so what is drawn runs
// from the terminal's first column to its last. TermSize then reports the
// width laid out (the terminal's and the columns outside it), a mouse
// report's column is counted on that width too, and what draws takes
// Bleed from each column it writes (and writes nothing outside).
var Bleed int

// TermSize returns the terminal's rows and columns (24x80 if unknown),
// with the columns Bleed puts outside it.
func TermSize() (int, int) {
	h, w := SizeFunc()
	return h, w + 2*Bleed
}

// ── input ────────────────────────────────────────────────────────────────────

// Mouse is a decoded SGR mouse press.
type Mouse struct {
	Btn, Col, Row      int
	WheelUp, WheelDown bool
	Click              bool
}

// Key is one input event.
//
// Special keys have a Name and Special set: "up", "down", "left", "right",
// "home", "end", "pgup", "pgdn", "insert", "delete", "f1"…"f12", "btab"
// (shift-Tab), "esc", or "M-x" for Alt+x. Everything else is a literal
// character typed (one UTF-8 character), a bracketed paste (Paste != ""),
// or a control byte such as "\r", "\t", "\x7f" or "\x03". Mouse is set for
// mouse events instead.
type Key struct {
	Name    string
	Special bool
	paste   string
	Mouse   *Mouse
	// Shift, Alt and Ctrl are held with an arrow, Home, End, PgUp, PgDn,
	// Insert, Delete or a function key, when the terminal reports them
	// ("ESC [ 1 ; 2 A" is Shift+Up). The Name is the key's own ("up"), so a
	// screen that ignores them sees the key as it always did.
	Shift, Alt, Ctrl bool
}

// Pasted is the text of a bracketed paste, or "" for any other key.
func (k *Key) Pasted() string {
	if k == nil {
		return ""
	}
	return k.paste
}

// withMods sets k's modifiers from an xterm modifier parameter (1 + shift
// + 2*alt + 4*ctrl).
func withMods(k *Key, mod string) *Key {
	m, err := strconv.Atoi(mod)
	if k == nil || err != nil || m < 2 {
		return k
	}
	bits := m - 1
	k.Shift, k.Alt, k.Ctrl = bits&1 != 0, bits&2 != 0, bits&4 != 0
	return k
}

// IsText reports whether the key is a printable character that belongs in
// a text field.
func (k *Key) IsText() bool {
	return k != nil && !k.Special && k.Mouse == nil && len(k.Name) > 0 && k.Name[0] >= 32 && k.Name != "\x7f"
}

var (
	inBuf        [4096]byte
	inPos, inLen int
	// unread holds bytes looked at and put back, read again before inBuf's.
	unread []byte
	// readInput reads raw terminal input; tests replace it.
	ReadInput = func(b []byte) (int, error) {
		if !inputWithin(inputWait) {
			return 0, nil
		}
		return syscall.Read(0, b)
	}
	// inputWait is how long ReadInput waits for something to read.
	inputWait = sequenceWait
)

// sequenceWait is how long the rest of a key is waited for once its first
// byte has come: long enough for a slow line, for a key cut off is another
// key (ESC and "[A" for up).
const sequenceWait = 100 * time.Millisecond

// errHangup is raised when the terminal disappears.
var ErrHangup = errors.New("mint: terminal closed")

// readByte returns the next byte of a key that has begun, or false when
// none comes within sequenceWait.
func readByte() (byte, bool) { return readByteIn(sequenceWait) }

// readByteIn returns the next input byte, or false when none comes within
// wait.
func readByteIn(wait time.Duration) (byte, bool) {
	if len(unread) > 0 {
		b := unread[0]
		unread = unread[1:]
		return b, true
	}
	if inPos < inLen {
		b := inBuf[inPos]
		inPos++
		return b, true
	}
	inputWait = wait
	n, err := ReadInput(inBuf[:])
	if n > 0 {
		logBytes(inBuf[:n])
	}
	if err != nil && !errors.Is(err, syscall.EINTR) && !errors.Is(err, syscall.EAGAIN) {
		panic(ErrHangup)
	}
	if n <= 0 {
		inPos, inLen = 0, 0
		return 0, false
	}
	inPos, inLen = 1, n
	return inBuf[0], true
}

func readUTF8(first byte) string {
	need := 0
	switch {
	case first >= 0xC2 && first <= 0xDF:
		need = 1
	case first >= 0xE0 && first <= 0xEF:
		need = 2
	case first >= 0xF0 && first <= 0xF4:
		need = 3
	default:
		return string([]byte{first})
	}
	s := []byte{first}
	for i := 0; i < need; i++ {
		b, ok := readByte()
		if !ok {
			break
		}
		s = append(s, b)
	}
	return string(s)
}

func NamedKey(n string) *Key { return &Key{Name: n, Special: true} }
func TextKey(s string) *Key  { return &Key{Name: s} }
func PasteKey(s string) *Key { return &Key{Name: s, paste: s} }

// tildeKeys maps the number in "ESC [ n ~" to a key.
var tildeKeys = map[string]string{
	"1": "home", "7": "home", "4": "end", "8": "end", "2": "insert", "3": "delete",
	"5": "pgup", "6": "pgdn",
	"11": "f1", "12": "f2", "13": "f3", "14": "f4", "15": "f5", "17": "f6",
	"18": "f7", "19": "f8", "20": "f9", "21": "f10", "23": "f11", "24": "f12",
}

// finalKeys maps the final byte of "ESC [ … X" or "ESC O X" to a key.
var finalKeys = map[byte]string{
	'A': "up", 'B': "down", 'C': "right", 'D': "left", 'H': "home", 'F': "end",
	'P': "f1", 'Q': "f2", 'R': "f3", 'S': "f4", 'Z': "btab",
}

func readBracketedPaste() *Key {
	var buf []byte
	const endMarker = "\x1b[201~"
	for len(buf) < 65536 {
		b, ok := readByte()
		if !ok {
			break
		}
		buf = append(buf, b)
		if len(buf) >= len(endMarker) && string(buf[len(buf)-len(endMarker):]) == endMarker {
			buf = buf[:len(buf)-len(endMarker)]
			break
		}
	}
	return PasteKey(string(buf))
}

func decodeKittyCSIu(params string) *Key {
	codeStr, modStr, _ := strings.Cut(params, ";")
	code, err := strconv.Atoi(codeStr)
	if err != nil || code <= 0 {
		return nil
	}
	mod := 1
	if modStr != "" {
		if m, err := strconv.Atoi(modStr); err == nil && m > 0 {
			mod = m
		}
	}
	switch code {
	case 27:
		return NamedKey("esc")
	case '[':
		// Ctrl+[ is Esc. Some terminals send Esc this way: vterm sends
		// ESC [ 91 ; 7 u (Ctrl+Alt+[) when Esc is pressed twice.
		if (mod-1)&4 != 0 {
			return NamedKey("esc")
		}
	case 13:
		return TextKey("\r")
	case 9:
		if (mod-1)&1 != 0 {
			return NamedKey("btab")
		}
		return TextKey("\t")
	case 127, 8:
		return TextKey("\x7f")
	}
	if (mod-1)&4 != 0 && code >= 'a' && code <= 'z' {
		return TextKey(string(rune(code - 'a' + 1)))
	}
	if (mod-1)&2 != 0 && code >= 32 && code < 127 {
		return NamedKey("M-" + string(rune(code)))
	}
	if code >= 32 && utf8.ValidRune(rune(code)) {
		return TextKey(string(rune(code)))
	}
	return nil
}

// readCSI reads the rest of an "ESC [" sequence: parameter bytes, then one
// final byte. Unknown or cut-off sequences return nil, so they are ignored
// instead of being mistaken for Esc.
func readCSI() *Key {
	var params []byte
	for {
		b, ok := readByte()
		if !ok {
			if len(params) == 0 {
				return NamedKey("esc")
			}
			return nil
		}
		if b >= 0x40 && b <= 0x7e { // final byte
			if len(params) > 0 && params[0] == '<' && (b == 'M' || b == 'm') {
				return MouseKey(string(params[1:]), b == 'M')
			}
			if b == 'I' && len(params) == 0 {
				setFocused(true)
				return nil
			}
			if b == 'O' && len(params) == 0 {
				setFocused(false)
				return nil
			}
			if b == 'u' {
				return decodeKittyCSIu(string(params))
			}
			num, mod, _ := strings.Cut(string(params), ";")
			if b == '~' {
				if num == "200" {
					return readBracketedPaste()
				}
				if n, ok := tildeKeys[num]; ok {
					return withMods(NamedKey(n), mod)
				}
				return nil
			}
			if n, ok := finalKeys[b]; ok {
				return withMods(NamedKey(n), mod)
			}
			return nil
		}
		params = append(params, b)
		if len(params) > 32 {
			return nil
		}
	}
}

// Swallowed is what readEvent returns for a report that changed nothing a
// screen draws (the pointer moved within one row). ReadKey reads on.
var Swallowed = &Key{}

// MouseKey decodes an SGR mouse report. Presses become keys. Motion and
// releases only move the pointer (through the Pointer hooks): they return nil, an
// idle tick, when the row or the button changed, and swallowed otherwise.
func MouseKey(params string, press bool) *Key {
	parts := strings.Split(params, ";")
	if len(parts) != 3 {
		return nil
	}
	n, e1 := strconv.Atoi(parts[0])
	col, e2 := strconv.Atoi(parts[1])
	row, e3 := strconv.Atoi(parts[2])
	if e1 != nil || e2 != nil || e3 != nil || n < 0 || col < 1 || row < 1 {
		return nil
	}
	if InputLogging() {
		LogNote("mouse report n=%d col=%d row=%d press=%v", n, col, row, press)
	}
	col += Bleed // as the screen is laid out
	switch {
	case !press:
		if n&3 == 0 && n&64 == 0 && hooks.PointerRelease != nil && hooks.PointerRelease(row, col) {
			return nil
		}
		return Swallowed
	case n&32 != 0 && n&64 == 0:
		// Motion: button 3 means none is held; 0 is a drag with the left.
		if hooks.PointerMove != nil && hooks.PointerMove(row, col, n&3 == 0) {
			return nil
		}
		return Swallowed
	}
	// The left button, with Shift, Alt or Ctrl held or not: a drag that
	// starts with one of them held is followed too.
	if n&^(4|8|16) == 0 && hooks.PointerPress != nil {
		hooks.PointerPress(row, col)
	}
	return &Key{Mouse: &Mouse{Btn: n, Col: col, Row: row,
		WheelUp: n == 64, WheelDown: n == 65, Click: n == 0}}
}

// IdleWait is how long ReadKey waits for a key before it returns nil, so
// the screen can update. A screen with Every sets it while it is shown.
var IdleWait = 100 * time.Millisecond

// ReadKey waits up to IdleWait for one key or mouse event. It returns
// nil when nothing arrived, for mouse releases and motion (which move the
// pointer, through the Pointer hooks), and for keys Mint does not know; callers treat
// nil as an idle tick.
func ReadKey() *Key {
	if hooks.Idle != nil {
		hooks.Idle()
	}
	start := time.Now()
	for {
		k := readEvent()
		logKey(k)
		if k != Swallowed {
			if k != nil && (k.Mouse == nil || k.Mouse.Click) {
				// A key or a click means the terminal has focus, even if
				// the focus-in report was lost.
				setFocused(true)
			}
			return k
		}
		if time.Since(start) >= IdleWait {
			return nil
		}
	}
}

// lateVersion reports whether "ESC P" began the terminal's own answer to
// ScreenEnter's question about its version ("ESC P > | name ESC \\") and not
// Alt+P, and reads the answer away. A slow terminal answers after the probe
// has stopped waiting, and the name's letters must not count as keys.
func lateVersion() bool {
	var seen []byte
	for _, want := range []byte(">|") {
		b, ok := readByte()
		if ok {
			seen = append(seen, b)
		}
		if !ok || b != want {
			unread = append(seen, unread...)
			return false
		}
	}
	for n, last := 0, byte(0); n < 1024; n++ {
		b, ok := readByte()
		if !ok || b == 0x07 || last == 0x1b && b == '\\' {
			break
		}
		last = b
	}
	return true
}

// readEvent reads one input event.
func readEvent() *Key {
	c, ok := readByteIn(IdleWait)
	if !ok {
		return nil
	}
	if c == 0x1b {
		a, ok := readByte()
		if !ok {
			return NamedKey("esc")
		}
		switch {
		case a == '[':
			return readCSI()
		case a == 'O':
			b, ok := readByte()
			if !ok {
				return NamedKey("esc")
			}
			if n, ok := finalKeys[b]; ok {
				return NamedKey(n)
			}
			return nil
		case a == 'P' && lateVersion():
			return Swallowed
		case a == 0x1b:
			return NamedKey("esc")
		case a == '\r' || a == '\n':
			// Alt+Enter, or Esc and Enter pressed together.
			return NamedKey("M-\r")
		case a >= 0xC2:
			s := readUTF8(a)
			if !utf8.ValidString(s) {
				return nil
			}
			return NamedKey("M-" + s)
		case a >= 32 && a < 0x7f:
			return NamedKey("M-" + string([]byte{a}))
		}
		return NamedKey("esc")
	}
	if c >= 0x80 {
		// A character must be valid UTF-8: a stray or cut-off byte, or a
		// code past U+10FFFF, is dropped, never typed into a box (and so
		// never into a command line).
		if s := readUTF8(c); utf8.ValidString(s) {
			return TextKey(s)
		}
		return nil
	}
	return TextKey(string([]byte{c}))
}

// IsTerminal reports whether standard input is a terminal.
func IsTerminal() bool {
	_, err := tcget(0)
	return err == nil
}
