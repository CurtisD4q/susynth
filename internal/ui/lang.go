package ui

import (
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// language is the language of the set the editor has open. It is the one
// place the editor's song panes learn that: they ask it, and the song
// model, and name no language themselves. Glicol is the only language
// there is until the program finds its languages in a registry; a.lang is
// another, for a set that is in one (the tests have such a set).
func (a *App) language() lang.Reader {
	if a.lang != nil {
		return a.lang
	}
	return glicol.Lang
}

// song is the set the editor has, as the song model knows it in any
// language: its lines, its parts and the song its comments make.
func (a *App) song() *songmodel.Set { return songmodel.For(a.language(), a.ed.Text()) }

// rewritingSong begins a change to the set as the editor has it, for a
// command that writes what the song model knows: a line about the song, a
// section, a move. It is given to rewrite, as rewriting's is.
func (a *App) rewritingSong() *songmodel.Rewrite {
	return songmodel.For(a.language(), strings.Join(a.ed.Lines(), "\n")).Rewrite()
}

// songOf is the set code makes in the editor's language: a set read from
// a file, or the one last run.
func (a *App) songOf(code string) *songmodel.Set { return songmodel.For(a.language(), code) }

// mark is what a comment starts with in the editor's language.
func (a *App) mark() string { return a.language().Describe().CommentMark }

// partWord is what the editor's language calls a part: a chain in Glicol,
// a live_loop in Sonic Pi. The panes that name no language say it in what
// they tell the person.
func (a *App) partWord() string { return a.language().Describe().PartWord }
