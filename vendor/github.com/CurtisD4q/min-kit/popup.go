package mint

import (
	"github.com/CurtisD4q/min-kit/term"
	"strings"
)

// Pop-up boxes.
//
// A dialog is drawn as a box in the middle of the screen, over a faint
// copy of the screen it was opened from, so it is plain what it belongs
// to. Its title is set into the top border and its keys into the bottom
// border, the way a boxed pane carries its title:
//
//	╭─ Delete the job? ───────────────────╮
//	│                                     │
//	│ This removes its history too.       │
//	│                                     │
//	│  Yes    No                          │
//	╰────────── ←→ choose · Esc cancel ─╯
//
// Inside the box, row 1 and column 1 are the border and the contents start
// at column 3, as on a full screen, so a dialog draws its rows the same way.
//
// In the banded frame (App.Banded) a dialog is a small page instead: its
// title is a heading's band across the top (the name on the key colour),
// a thin line in the band's grey runs down each side, and its keys are in
// a band across the bottom. Nothing in it is shaded and it casts no
// shadow: the chosen row and the chosen answer are marked, as on a banded
// screen. The rows inside are where they are in a box, so a dialog draws
// them the same way in either frame.
//
//	 Delete the set?  ▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   (a band; the title on blue)
//	│                                     │
//	│ This removes the file for good.     │
//	│                                     │
//	│ ▸ Yes    No                         │
//	 ←→ choose · Esc cancel ▁▁▁▁▁▁▁▁▁▁▁▁▁   (a band)

// activeScreen is the screen whose loop is running. A dialog opened from it
// draws it, faint, behind the box.
var activeScreen *Screen

// drawingBackdrop is set while the screen behind a dialog is being drawn.
var drawingBackdrop bool

// backdrop is the faint screen behind a dialog. It is drawn once, and again
// only when the terminal size changes, so typing into a dialog does not
// redraw the screen underneath on every key.
type backdrop struct {
	h, w  int
	frame string
}

func (b *backdrop) at(h, w int) string {
	if b.frame != "" && b.h == h && b.w == w {
		return b.frame
	}
	frame := ""
	// A dialog opened while the screen is being drawn (from its Refresh,
	// say) must not draw that screen again: it would open the dialog again.
	if s := activeScreen; s != nil && s.redraw != nil && !drawingBackdrop {
		drawingBackdrop = true
		protect(func() { frame = s.renderFrame(h, w) })
		drawingBackdrop = false
	}
	if frame == "" {
		frame = term.LastFrame()
	}
	if frame != "" {
		frame = term.DimFrame(frame) + term.Reset
	}
	b.h, b.w, b.frame = h, w, frame
	return frame
}

// popupSize fits a box wanting wantW by wantH cells into an h by w
// terminal, leaving a margin of the screen around it where there is room.
func popupSize(h, w, wantW, wantH int) (bh, bw int) {
	bw = min(wantW, w-4)
	if bw < 24 {
		bw = min(24, w)
	}
	bh = min(wantH, h-2)
	if bh < 3 {
		bh = min(3, h)
	}
	return bh, bw
}

// popup draws the screen behind, faint, and a box of bh by bw cells in the
// middle of it with title in the top border and keys in the bottom border.
// It returns the canvas to paint and a canvas for the inside of the box.
func popup(bd *backdrop, h, w, bh, bw int, title, keys string) (root, box *canvas) {
	if hideKeys {
		keys = ""
	}
	root = &canvas{w: w, bg: C.Page}
	if bg := bd.at(h, w); bg != "" {
		root.b.WriteString(bg)
	} else {
		root.b.WriteString(term.Reset + C.Page + term.Esc + "2J")
	}
	top := (h-bh)/2 + 1
	left := (w-bw)/2 + 1
	right := left + bw - 1
	bottom := top + bh - 1
	if banded {
		side := bandRule() + look.Side + term.Reset
		blank := term.Reset + C.Page + strings.Repeat(" ", max(0, bw-2)) + term.Reset
		for r := top + 1; r < bottom; r++ {
			root.put(r, left, side+blank+side)
		}
		paintBand(root, top, left, right, boxLabel{title: title}, true)
		paintKeysBand(root, bottom, left, right, keys)
		return root, pageArea(root, top, left, bw)
	}
	side := C.Accent + look.Side + term.Reset
	blank := term.Reset + C.Page + strings.Repeat(" ", max(0, bw-2)) + term.Reset
	for r := top + 1; r < bottom; r++ {
		root.put(r, left, side+blank+side)
	}
	paintBoxEdge(root, top, left, right, boxLabel{title: CleanLine(title)}, true, true)
	paintKeysEdge(root, bottom, left, right, keys)
	// Not over the footer or the rule above it (h-2 for a two-row footer):
	// what they say stays readable.
	paintShadow(root, h-3, w, top, bottom, left, right)
	return root, pageArea(root, top, left, bw)
}

// pageArea is the inside of a box: on a theme that paints its own page,
// everything put there is on it (Palette.Page).
func pageArea(root *canvas, top, left, bw int) *canvas {
	box := root.area(top, left, bw)
	box.bg = C.Page
	return box
}

// paintShadow is the shadow a box casts on the page behind it: a cell to
// its right and half a row beneath, set off down and right, in the theme's
// Shadow. It is what lifts a pop-up off the page. A theme with no Shadow
// (16 colours, no colour) and the plain looks have none, and it is left
// off where the screen has no room for it. h is the last row it may
// touch and w the last column.
func paintShadow(cv *canvas, h, w, top, bottom, left, right int) {
	if C.Shadow == "" || look.Name == "ascii" || look.Name == "minimal" {
		return
	}
	if right+1 <= w {
		cell := C.Shadow + " " + term.Reset
		for r := top + 1; r <= min(bottom, h); r++ {
			cv.put(r, right+1, cell)
		}
	}
	if bottom+1 <= h {
		// The upper half of the row only, in the shadow's colour as ink.
		ink := strings.Replace(C.Shadow, "[48;", "[38;", 1)
		if n := min(right+1, w) - (left + 1) + 1; n > 0 && ink != C.Shadow {
			cv.put(bottom+1, left+1, ink+strings.Repeat("▀", n)+term.Reset)
		}
	}
}

// paintKeysEdge is a box's bottom border with the keys set into it at the
// right:
//
//	╰──────── ↑↓ move · Enter select ─╯
func paintKeysEdge(cv *canvas, row, left, right int, keys string) {
	inner := right - left - 1
	if inner < 0 {
		return
	}
	keys = keysText(keys)
	label := ""
	if room := inner - 4; room >= 6 && keys != "" {
		label = " " + Truncate(keys, room) + " "
	}
	fill := inner - 1 - VLen(label)
	if label == "" {
		fill = inner
	}
	line := C.Accent
	var b strings.Builder
	b.WriteString(line + look.BottomLeft + strings.Repeat(look.Edge, max(0, fill)) + term.Reset)
	if label != "" {
		b.WriteString(C.Muted + label + term.Reset + line + look.Edge + term.Reset)
	}
	b.WriteString(line + look.BottomRight + term.Reset)
	cv.put(row, left, b.String())
}

// inputField draws a text field: a shaded band of width cells at row, col
// with text (already styled for the band) in it. With nothing to shade it
// with (a dialog in the banded frame), the field is its text over a thin
// line on the row beneath, which a dialog keeps clear for it.
func inputField(cv *canvas, row, col, width int, text string) {
	if width < 1 {
		return
	}
	pad := max(0, width-VLen(text))
	if C.SelBg == "" {
		cv.put(row, col, C.Bright+text+term.Reset+strings.Repeat(" ", pad))
		cv.put(row+1, col, C.Muted+strings.Repeat(look.Edge, width)+term.Reset)
		return
	}
	cv.put(row, col, C.SelBg+C.Bright+text+C.SelBg+strings.Repeat(" ", pad)+term.Reset)
}

// unshaded is a dialog's draw, drawn as a banded screen is (screen_draw.go)
// when the frame is banded: with no SelBg, so nothing in the dialog is
// shaded and the bands are the only colour. A dialog opened while a banded
// screen draws finds SelBg empty already.
func unshaded(draw func()) func() {
	return func() {
		if !banded || C.SelBg == "" {
			draw()
			return
		}
		was := bandSel
		bandSel = C.SelBg
		C.SelBg = ""
		defer func() { C.SelBg, bandSel = bandSel, was }()
		draw()
	}
}

// answer is one of a dialog's answers (a button), label padded to the
// same width either way: shaded when chosen, or, with nothing to shade
// it with, marked.
func answer(label string, chosen bool) string {
	if C.SelBg == "" {
		if chosen {
			return C.Accent + C.Bold + look.Cursor + " " + C.Bright + label + term.Reset
		}
		return "  " + C.Muted + label + term.Reset
	}
	if chosen {
		return C.SelBg + C.Bright + " " + label + " " + term.Reset
	}
	return C.Muted + " " + label + " " + term.Reset
}

// widest is the widest of lines, in cells.
func widest(lines ...string) int {
	n := 0
	for _, l := range lines {
		for _, part := range strings.Split(l, "\n") {
			n = max(n, VLen(part))
		}
	}
	return n
}

// keysText is a footer's keys as a bottom border shows them, joined by dots.
func keysText(keys string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(keys, "   ", " · ")), " ")
}

// keysWidth is how wide a box must be for keys to fit in its bottom border.
func keysWidth(keys string) int { return VLen(keysText(keys)) + 6 }
