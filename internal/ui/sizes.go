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
)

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
