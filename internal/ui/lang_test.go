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

// What only some languages can do is not done, and is said, for a set in
// a language that cannot: nothing is written and nothing breaks.
func TestALanguageWithoutAnAbilitySaysSo(t *testing.T) {
	a := testApp()
	a.lang = langtest.Taps.Reader
	code := "# bpm 100\ntempo 100\ntune: 60 _ 62\n"
	a.ed = newEditor(code)
	a.lineSnap = a.ed.Lines()
	a.ed.row = 2
	for name, do := range map[string]func(){
		"the note under the cursor": a.askNote,
		"transposing":               func() { a.transpose(1) },
		"a preset":                  func() { a.presetChain = "tune"; a.savePreset("mine") },
	} {
		a.status = ""
		do()
		if !strings.Contains(a.status, "taps has no way to") {
			t.Errorf("%s: it says %q", name, a.status)
		}
		if a.ed.Text() != code {
			t.Errorf("%s changed the set:\n%s", name, a.ed.Text())
		}
	}
	if g := a.grid(a.song(), "tune"); g.Why == "" || len(g.Cells) != 0 {
		t.Errorf("a grid of a language without steps: %+v", g)
	}
	if takes, now := a.keptTakes(a.song(), "tune"); takes != nil || now != -1 {
		t.Errorf("takes of a language that keeps none: %v, %d", takes, now)
	}
	if a.isWord("seq") {
		t.Error("seq is drawn as a word of a language that has no such word")
	}
}
