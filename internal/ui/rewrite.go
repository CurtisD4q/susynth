package ui

import (
	"strings"

	"github.com/CurtisD4q/susynth/internal/songmodel"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// rewriting begins a change to the set as the editor has it. Every command
// that writes into the set makes its change this way and gives it to
// rewrite.
func (a *App) rewriting() *songmodel.Rewrite {
	return songmodel.For(a.language(), strings.Join(a.ed.Lines(), "\n")).Rewrite()
}

// editsOf is the change a language gave as line edits of set's text, to
// give to rewrite. Edits that do not fit the set are the language's
// error: it is said, and there is no change.
func (a *App) editsOf(set *songmodel.Set, edits []lang.Edit) (*songmodel.Rewrite, bool) {
	r := set.Rewrite()
	if err := r.Edit(edits); err != nil {
		a.say(a.language().Describe().Name+" gave a change that does not fit the set: "+err.Error(), true)
		return nil, false
	}
	return r, true
}

// change is a change to the set's lines: the song model's Rewrite, or a
// language's own that holds one.
type change interface {
	Changed() bool
	Lines() []string
	Text() string
	Where(n int) int
	Added() bool
}

// rewrite makes r's change to the set, as one edit ^Z takes back. The
// cursor stays on the line it was on, wherever that line now is; when
// the change adds to the end of the set, it goes to the end of what was
// added. Changes of the same kind in a row are undone together, as typing
// is; "" keeps each apart.
func (a *App) rewrite(kind string, r change) {
	if !r.Changed() {
		return
	}
	ed := a.ed
	lines := r.Lines()
	row, col := ed.row, ed.col
	switch at := r.Where(ed.row + 1); {
	case r.Added():
		row = len(lines) - 1
		col = len([]rune(lines[row]))
	case at > 0:
		row = at - 1
	}
	ed.Checkpoint(kind)
	ed.Replace(r.Text(), row, col)
	a.edited()
}
