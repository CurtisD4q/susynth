package mint

import "github.com/CurtisD4q/min-kit/term"

// The terminal layer lives in the term package. These names keep the
// terminal API available from mint, so programs need only one import.

type (
	// Key is one key press, paste or mouse event.
	Key = term.Key
	// Mouse is a mouse event.
	Mouse = term.Mouse
	// TermProfile is what Mint knows about one terminal.
	TermProfile = term.TermProfile
	// TermCacheFile is the whole of termcaps.json.
	TermCacheFile = term.TermCacheFile
)

// Reset ends all colours and styles.
const Reset = term.Reset

// ReadKey waits up to about 100 ms for one key or mouse event.
func ReadKey() *Key { return term.ReadKey() }

// ScreenEnter takes over the screen: alternate screen, raw mode, mouse.
func ScreenEnter() { term.ScreenEnter() }

// ScreenLeave gives the screen back as it was.
func ScreenLeave() { term.ScreenLeave() }

// SetMouse takes the mouse, or gives it back to the terminal for its own
// select and copy (see term.SetMouse).
func SetMouse(on bool) { term.SetMouse(on) }

// MouseOn reports whether the program has the mouse (see term.MouseOn).
func MouseOn() bool { return term.MouseOn() }

// TermSize is the terminal's size in rows and columns.
func TermSize() (rows, cols int) { return term.TermSize() }

// DetectProgram names the terminal program in use.
func DetectProgram() string { return term.DetectProgram() }

// EnsureTermProfile loads the terminal's profile, probing it if needed.
func EnsureTermProfile(forceProbe bool) (prof TermProfile, path string, cached bool) {
	return term.EnsureTermProfile(forceProbe)
}

// TermSummary says in one line what a terminal profile allows.
func TermSummary(p TermProfile, cached bool) string { return term.TermSummary(p, cached) }
