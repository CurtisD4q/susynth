// Package langhelp is how susynth asks a language that a module runs in a
// helper: a program of the module's own, beside susynth, and not a file
// susynth runs inside itself (kit/modguest). Both ends are here. The helper's
// main gives Serve what opens its language, and susynth's end is a Line.
//
// The two talk in lines over the helper's input and output, as with an effects
// helper (kit/fxhelp). A question and its answer are those of kit/modwire,
// each on one line:
//
//	hello susynth-lang 1        the helper's first line
//	open  ID MS CACHE           open a copy of the language, called ID, in MS
//	                            milliseconds at most; CACHE is a folder to keep
//	                            what is made of its files in ("": none)
//	                              -> opened ID
//	ask   ID N MS QUESTION      ask the copy, in MS milliseconds at most; N
//	                            counts its questions from 1
//	                              -> answer ID N ANSWER
//	close ID                    it is done with
//
// Fields are parted by tabs. Instead of opened or answer the helper may say
//
//	stopped ID N WORDS          the copy is no more, and why (N 0: as it opened)
//
// for one that failed, that took longer than it may, or whose answer is not
// one. The other copies go on, and susynth opens another in its place.
//
// A copy is asked one question at a time, and the copies are asked beside each
// other: one reads for the editor, and one plays.
//
// # What each end holds the other to
//
// What a language answers may be written by the set it was given, so the helper
// sends on no answer that is not one line: a line is the helper's own word.
// susynth holds a helper to the lines above, and to what it was asked. One that
// writes anything else, or does not answer in time, is ended.
//
// The helper always reads, whatever its language is doing. susynth does not
// count on that: nothing here that ends a helper waits for it to read.
package langhelp

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Protocol and Version are what the helper greets with.
const (
	Protocol = "susynth-lang"
	Version  = 1
)

// Arg is what susynth starts a helper with to have its language and not its
// effects: a module's one program is both, each in a process of its own, so
// that a language that hangs stops no sound.
const Arg = "language"

// MostAnswer is the most bytes a question or an answer may have.
const MostAnswer = 32 << 20

// mostLine is the longest line: an answer and what is before it.
const mostLine = MostAnswer + 256

// Grace is how much longer than the helper may take susynth waits for it.
const Grace = time.Second

// mostWords is the most letters of what the helper says that are kept.
const mostWords = 400

// oneLine reports whether b crosses as one line: it has no end of a line in it,
// nor any other character that is not one to read. JSON needs none.
func oneLine[T string | []byte](b T) bool {
	for i := range len(b) {
		if b[i] < ' ' || b[i] == 0x7f {
			return false
		}
	}
	return true
}

// Words is text as one line of plain words, cut where it is too long: what a
// helper says is shown to a person, and is not to be more than that.
func Words(text string) string {
	text = strings.Join(strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }), " ")
	if r := []rune(text); len(r) > mostWords {
		text = string(r[:mostWords]) + "…"
	}
	return text
}

// number is a field that is a count.
func number(s string) (uint32, bool) {
	n, err := strconv.ParseUint(s, 10, 32)
	return uint32(n), err == nil
}

// limit is a field that is a time in milliseconds, and ms writes one.
func limit(s string) (time.Duration, bool) {
	n, ok := number(s)
	return time.Duration(n) * time.Millisecond, ok
}

func ms(d time.Duration) string {
	return strconv.FormatInt(max(1, min(d.Milliseconds(), 1<<31)), 10)
}

func hello() string { return fmt.Sprintf("hello %s %d", Protocol, Version) }
