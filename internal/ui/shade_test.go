package ui

import (
	"strings"
	"testing"

	mint "github.com/CurtisD4q/min-kit"
)

// Nothing is shaded but the headings: a row a frame-drawn list shaded
// loses its shading, is bold, and has ▸ before it.
func TestUnshadeMarksTheRow(t *testing.T) {
	th := themeByName("default-dark")
	f := newFrame(12, 4, th.Base)
	f.fill(0, 1, 12, 1, th.CursorRow) // its words start two columns in
	f.text(2, 1, "beep", style{fg: th.Text.fg, bg: th.CursorRow.bg}, 0)
	f.fill(0, 2, 12, 1, th.CursorRow) // its words fill the row from the start
	f.text(0, 2, "▾ Synths", style{fg: th.Text.fg, bg: th.CursorRow.bg}, 0)
	f.text(0, 3, "sine", th.Text, 0)

	rows := f.unshade(th.CursorRow.bg)
	if len(rows) != 2 || rows[1] != 0 || rows[2] != 0 {
		t.Fatalf("rows = %v, want rows 1 and 2 from column 0", rows)
	}
	mark := cell{'▸', th.Title}
	f.mark(rows, mark)
	for i, c := range f.cells {
		if c.s.bg == th.CursorRow.bg {
			t.Fatalf("cell %d is still shaded", i)
		}
	}
	if c := f.cells[1*f.w]; c != mark {
		t.Errorf("row 1 starts with %q, want the mark", c.r)
	}
	if c := f.cells[1*f.w+2]; c.r != 'b' || !c.s.bold {
		t.Errorf("row 1's words: %q bold=%v, want bold b", c.r, c.s.bold)
	}
	// no empty cell for the mark: the row takes its colour
	if c := f.cells[2*f.w]; c.r != '▾' || c.s.fg != mark.s.fg {
		t.Errorf("row 2 starts with %q in %d, want ▾ in the mark's colour", c.r, c.s.fg)
	}
	if c := f.cells[3*f.w]; c.s.bold || c.r != 's' {
		t.Errorf("a row that was not shaded changed: %+v", c)
	}
}

// A list beside the code stands two columns in, so the mark and a space
// come before its chosen row; a pane too narrow keeps every column.
func TestListPaneLeavesRoomForTheMark(t *testing.T) {
	a := sizesApp(t)
	draw := func(f *frame, w, h int) (int, int) {
		f.fill(0, 1, w, 1, a.th.CursorRow)
		f.text(0, 1, "Dexed", style{fg: a.th.Text.fg, bg: a.th.CursorRow.bg}, 0)
		f.text(0, 2, "sfizz", a.th.Text, 0)
		return -1, -1
	}
	got := paintText(a.paneDrawIn(2, draw), 30, 3)
	if !strings.HasPrefix(got[0], "▸ Dexed") || !strings.HasPrefix(got[1], "  sfizz") {
		t.Errorf("a list 30 wide:\n%s", strings.Join(got, "\n"))
	}
	got = paintText(a.paneDrawIn(2, draw), 12, 3)
	if !strings.HasPrefix(got[0], "Dexed") || !strings.HasPrefix(got[1], "sfizz") {
		t.Errorf("a list 12 wide:\n%s", strings.Join(got, "\n"))
	}
}

// paintText is what draw puts on a Mint pane w by h, a string a row.
func paintText(draw func(*mint.Paint, bool), w, h int) []string {
	p := mint.NewPaint(w, h)
	draw(p, true)
	var out []string
	for y := 0; y < h; y++ {
		var b strings.Builder
		for x := 0; x < w; x++ {
			r, _, _, _ := p.CellInk(x, y)
			if r == 0 {
				r = ' '
			}
			b.WriteRune(r)
		}
		out = append(out, b.String())
	}
	return out
}

// A window's band names a tool in small letters, as every pane's does,
// and a plug-in as its maker wrote it.
func TestWindowBandKeepsAPlugInsName(t *testing.T) {
	for _, c := range []struct {
		page viewPage
		want string
	}{
		{viewPage{"roll", "Piano roll"}, "piano roll"},
		{viewPage{plugViewPrefix + "Surge XT", "Surge XT"}, "Surge XT"},
	} {
		cl := &viewClient{page: c.page}
		if got := cl.bandTitle(); got != c.want {
			t.Errorf("band of %q = %q, want %q", c.page.name, got, c.want)
		}
	}
}
