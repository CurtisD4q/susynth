package main

import (
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/songmodel"
)

// language is the language of the sets the commands read. It is the one
// place they learn that: a command that asks what a set says asks the song
// model for the set in this language, and names none itself. Glicol is the
// only language there is until the program finds its languages in a
// registry.
var language lang.Reader = glicol.Lang

// songOf is the set code makes, as the song model knows it in any
// language: its lines, its parts and the song its comments make.
func songOf(code string) *songmodel.Set { return songmodel.For(language, code) }

// mark is what a comment starts with in the sets' language.
func mark() string { return language.Describe().CommentMark }

// tempoOf is the tempo code asks for in a comment, if it does.
func tempoOf(code string) (bpm float64, ok bool) {
	s := songOf(code)
	return s.Tempo, s.Tempo != 0
}

// timeOf is the time signature of code.
func timeOf(code string) (num, den int) { s := songOf(code); return s.Num, s.Den }

// masterOf is the loudness code asks to be exported at, or nil: the
// caller's own, to change.
func masterOf(code string) *songmodel.Mastering {
	if m := songOf(code).Master; m != nil {
		c := *m
		return &c
	}
	return nil
}

// mistakesOf are what code says that cannot be done; hintsOf what is done
// but not as it may seem; aimlessOf the lines aimed at nothing the set has.
// A language that checks no more than it reads has only its reading's
// mistakes.
func mistakesOf(code string) []lang.Mistake {
	if c, ok := language.(lang.Checker); ok {
		return c.Mistakes(code)
	}
	return language.Read(code).Mistakes
}

func hintsOf(code string) []lang.Mistake {
	if c, ok := language.(lang.Checker); ok {
		return c.Hints(code)
	}
	return nil
}

func aimlessOf(code string) []lang.Mistake {
	if c, ok := language.(lang.Checker); ok {
		return c.Aimless(code)
	}
	return nil
}
