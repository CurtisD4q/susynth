package term

import "github.com/CurtisD4q/min-kit/theme"

// Hooks are how the terminal layer tells the screens above it what
// happened. The terminal code calls them and knows nothing else about
// screens; the kit fills them in (see SetHooks). A nil hook does
// nothing.
type Hooks struct {
	// Enter runs when the screen is taken over, after the terminal's
	// profile is known and before raw mode starts.
	Enter func()
	// Idle runs each time a key is waited for.
	Idle func()
	// Focus runs when the terminal gains or loses focus.
	Focus func(focused bool)
	// PointerMove records mouse motion; up is true when no button is held.
	// It reports whether the screen needs to redraw.
	PointerMove func(row, col int, up bool) bool
	// PointerPress records a left-button press.
	PointerPress func(row, col int)
	// PointerRelease records a left-button release. It reports whether the
	// screen needs to redraw.
	PointerRelease func(row, col int) bool
}

var hooks Hooks

// SetHooks installs the screens' hooks.
func SetHooks(h Hooks) { hooks = h }

// Profile is the terminal profile in use.
func Profile() TermProfile { return rt.profile }

// ConsumeResize reports whether the terminal was resized since it was last
// asked, and clears the flag.
func ConsumeResize() bool { return rt.consumeResize() }

// QuantizePalette fits p to the colours the terminal can show.
func QuantizePalette(p theme.Palette) theme.Palette { return rt.quantizePalette(p) }

// LastFrame is the last frame written, before any dimming.
func LastFrame() string {
	lastFrame.Lock()
	defer lastFrame.Unlock()
	return lastFrame.s
}

// ScreenActive reports whether the screen has been taken over.
func ScreenActive() bool { return screenActive }

// For tests. These let a test stand in for a terminal; programs do not
// need them.

// TestProfile is the live terminal profile, for a test to change.
func TestProfile() *TermProfile { return &rt.profile }

// SetResized marks the terminal as resized, or not.
func SetResized(v bool) { rt.resized.Store(v) }

// StoreFocused records focus without drawing anything.
func StoreFocused(v bool) { rt.focused.Store(v) }

// Focused reports whether the terminal has focus.
func Focused() bool { return rt.focused.Load() }

// EnterSeq and LeaveSeq are what ScreenEnter and ScreenLeave write.
func EnterSeq() string { return rt.enterSeq() }
func LeaveSeq() string { return rt.leaveSeq() }

// SetLastFrame replaces the remembered last frame.
func SetLastFrame(s string) {
	lastFrame.Lock()
	lastFrame.s = s
	lastFrame.Unlock()
}

// ResetDiff forgets what was last sent, so the next frame is sent whole.
func ResetDiff() {
	lastSent.Lock()
	lastSent.rows = nil
	lastSent.Unlock()
}

// ResetInput forgets any input read but not yet decoded.
func ResetInput() { inPos, inLen, unread = 0, 0, nil }

// ProbeFeatures probes the terminal from its environment only, without
// asking it anything.
func ProbeFeatures() TermProfile { return probeTerminalFeatures(false) }

// QuantizeFor fits pal to the colours a terminal with profile p can show.
func QuantizeFor(p TermProfile, pal theme.Palette) theme.Palette {
	return (&level1Runtime{baseRuntime: baseRuntime{profile: p}}).quantizePalette(pal)
}

// SetScreenActive marks the screen as taken over, or not, without
// touching the terminal.
func SetScreenActive(v bool) { screenActive = v }
