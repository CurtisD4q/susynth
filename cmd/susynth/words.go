package main

import "github.com/CurtisD4q/susynth/internal/words"

// inWords is a line of a command's in the words of the language of the set it
// was given: {part} {parts} {Part} {PART} its word for a part, {Lang} its
// name, {notes} its word for where a part's notes are written, {//} its
// comment mark, {.ext} its files' ending; and of [[one||other]] the
// wording for a language that has, or has not, a word for where notes are
// written. The editor fills its lines the same way (internal/words).
//
// What a command says of a set goes through here. Its usage text does
// not: that is printed with no set given, and there is no language to ask.
func inWords(s string) string { return words.In(language.Describe(), s) }
