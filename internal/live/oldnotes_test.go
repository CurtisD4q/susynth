package live

import (
	"slices"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
)

// Of a block's notes, those the old Glicol played on the bar line it is
// begun afresh on are taken out, for the new one plays them. Which those
// are: only the old ones (the first of the block's), and only those on the
// line or after it, a note that comes just before the line being on it.
func TestOnlyTheOldNotesOnTheLineAreTakenOut(t *testing.T) {
	const n = 480 // a block's frames
	near := engine.OnTheLine
	frames := []int{0, 100, 200 - near - 1, 200 - near, 200, 300, n - 1}
	for _, c := range []struct {
		what      string
		old, line int
		want      []int
	}{
		{"no line in sight", len(frames), n + 2*near, frames},
		{"a line in a block to come", len(frames), n + near + 1, frames},
		{"a line just after this block: the last frames are on it", len(frames), n + near - 1, frames[:6]},
		{"a line at frame 200", len(frames), 200, frames[:3]},
		{"a line at frame 200, the new Glicol's notes after the first four", 4, 200, []int{0, 100, 200 - near - 1, 200, 300, n - 1}},
		{"a line at the block's first frame", len(frames), 0, nil},
		{"begun afresh at the block's first frame: all are the new one's", 0, 0, frames},
		{"a line that is past, and not yet begun afresh on", len(frames), -50, nil},
	} {
		f := &feed{}
		for _, at := range frames {
			f.notes = append(f.notes, engine.ChainNote{Chain: "o", Frame: at})
		}
		f.oldNotes(c.old, c.line)
		var got []int
		for _, cn := range f.notes {
			got = append(got, cn.Frame)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: the notes left are at %v, want %v", c.what, got, c.want)
		}
	}
}
