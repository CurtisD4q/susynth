package mint

// Four layouts for a pane, by the room it has.
//
// A pane that is drawn in more than one place (beside another pane, on a
// page of its own, in a small window) reads well in each when it has a
// layout for each kind of room, chosen by the room and nothing else:
//
//	             wide enough    too narrow
//	tall enough  SizeFull       SizeNarrow
//	too short    SizeShort      SizeTiny
//
// The pane says what narrow and short mean for it (the columns and rows
// its full layout needs) and SizeOf, or Paint.Fit while drawing, says
// which layout to draw.

// Size is which of a pane's four layouts fits.
type Size int

const (
	SizeFull   Size = iota // room for the whole layout
	SizeNarrow             // too few columns
	SizeShort              // too few rows
	SizeTiny               // too few of both
)

func (s Size) String() string {
	return [...]string{"full", "narrow", "short", "tiny"}[max(0, min(3, int(s)))]
}

// Narrow reports whether the layout is one for too few columns.
func (s Size) Narrow() bool { return s == SizeNarrow || s == SizeTiny }

// Short reports whether the layout is one for too few rows.
func (s Size) Short() bool { return s == SizeShort || s == SizeTiny }

// SizeOf is the layout for w columns and h rows: narrow under minW
// columns, short under minH rows, tiny under both.
func SizeOf(w, h, minW, minH int) Size {
	switch narrow, short := w < minW, h < minH; {
	case narrow && short:
		return SizeTiny
	case narrow:
		return SizeNarrow
	case short:
		return SizeShort
	}
	return SizeFull
}

// Fit is the layout for the grid's own size.
func (p *Paint) Fit(minW, minH int) Size { return SizeOf(p.w, p.h, minW, minH) }
