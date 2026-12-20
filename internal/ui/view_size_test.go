package ui

import "testing"

// A viewer's size comes from another program: one that says it is huge, or
// less than nothing, is drawn at a size a window can be.
func TestAViewerIsNeverDrawnBiggerThanAWindow(t *testing.T) {
	for _, c := range []struct{ w, h, ww, wh int }{
		{80, 24, 80, 24},
		{-5, -1, 0, 0},
		{1 << 30, 1 << 30, viewMaxW, viewMaxH},
		{viewMaxW + 1, 3, viewMaxW, 3},
	} {
		if w, h := viewSize(c.w, c.h); w != c.ww || h != c.wh {
			t.Errorf("viewSize(%d, %d) = %d, %d, want %d, %d", c.w, c.h, w, h, c.ww, c.wh)
		}
	}
}
