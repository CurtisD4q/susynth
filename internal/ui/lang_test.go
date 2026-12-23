package ui

import (
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/lang/langtest"
)

// The panes that name no language work on a set in another one: the
// arrangement makes and changes sections in that language's comments, and
// says its word for a part.
func TestArrangementInAnotherLanguage(t *testing.T) {
	a := testApp()
	a.lang = langtest.Taps.Reader
	a.ed = newEditor("# bpm 100\ntempo 100\ntune: 60 _ 62\nkick!: x _ x _\n")
	a.lineSnap = a.ed.Lines()
	a.arrangeKey(key{kind: kRune, r: 'n'})
	if got := a.ed.Text(); !strings.HasPrefix(got, "# bpm 100\n# section intro 8 bars: all\n") {
		t.Fatalf("n in a set with no sections gives:\n%s", got)
	}
	if !strings.Contains(a.status, "every line, 8 bars") || strings.Contains(a.status, "chain") {
		t.Errorf("it says %q", a.status)
	}
	a.arr.row, a.arr.col = arrChains+1, 0 // kick, in the intro
	a.arrangeKey(key{kind: kRune, r: ' '})
	if got := a.ed.Text(); !strings.Contains(got, "# section intro 8 bars: tune\n") {
		t.Errorf("Space on kick gives:\n%s", got)
	}
	if set := a.song(); len(set.Song.Sections) != 1 || set.Song.Sections[0].Plays("kick") || !set.Song.Sections[0].Plays("tune") {
		t.Errorf("the song is %+v", set.Song)
	}
}
