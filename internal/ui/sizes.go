package ui

// Tracks, the piano roll, the Mixer and the log each have four layouts,
// chosen by the room they are given and nothing else, so a tool looks
// the same beside the code, on its own page and in a window of its own:
//
//	             wide enough    too narrow
//	tall enough  full           narrow
//	too short    short          tiny
//
// Each tool has its own idea of narrow and short (the columns and rows
// its full layout needs), given to sizeFor.
type viewSize int

const (
	sizeFull viewSize = iota
	sizeNarrow
	sizeShort
	sizeTiny
)

func (s viewSize) String() string {
	return [...]string{"full", "narrow", "short", "tiny"}[s]
}

// sizeFor is the layout for w columns and h rows: narrow under minW
// columns, short under minH rows, tiny under both.
func sizeFor(w, h, minW, minH int) viewSize {
	switch narrow, short := w < minW, h < minH; {
	case narrow && short:
		return sizeTiny
	case narrow:
		return sizeNarrow
	case short:
		return sizeShort
	}
	return sizeFull
}

// The columns and rows under which each tool leaves its full layout.
const (
	tracksNarrowW, tracksShortH = 30, 9
	rollNarrowW, rollShortH     = 36, 9
	logNarrowW, logShortH       = 36, 6

	// The Mixer's are mixerLayout's: the full desk, the slim desk it
	// narrows to, and the least a row a strip needs before it is a line.
	mixerFullW, mixerFullH = 100, 17
	mixerSlimW, mixerSlimH = 24, 12
	mixerPanelW            = 40 // under this the slim desk has no room for the master's controls
	mixerRowsW             = 50
)

// place is somewhere a tool is drawn: the pane beside the code, the
// tool's own page, or a window. What differs between them is here, and
// is handed to the tool when it is drawn, so a tool never asks which page
// the main window is on or whether a window is open, and each place
// scrolls on its own. (The Mixer's and the plug-ins' places are a
// pageState each, swapped in by withState.)
type place struct {
	keys   bool // the place has the tool's keys, so its chosen row is marked
	spread bool // the tool has the width to itself, and may spread to fill it
	top    int  // the first row shown when they do not all fit
}

// withState runs fn with ps in place of the page's own state: the pane
// beside the code and each window keep their own cursor, scroll and
// layout, and the pages' drawing and keys serve them all.
func (a *App) withState(ps *pageState, fn func()) {
	a.ps, *ps = *ps, a.ps
	defer func() { a.ps, *ps = *ps, a.ps }()
	fn()
}

// cutRunes is s cut to at most n letters, never inside one.
func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:max(0, n)])
	}
	return s
}

// emptyNote writes the lines said when a tool has nothing to show, from
// the third row where there is room and the first where there is not.
func (a *App) emptyNote(f *frame, x, y, w, h int, lines ...string) {
	row := 2
	if h < len(lines)+2 {
		row = 1
	}
	for _, l := range lines {
		if row > h {
			return
		}
		f.text(x, y+row, l, a.th.Muted, w)
		row++
	}
}
