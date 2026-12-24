// Package words puts a language's own words into a line of the program's,
// so that what the program says of a set is said as the set's language
// says it: chain in Glicol, another word in another language. The editor
// and the commands write their lines once, with placeholders, and both
// fill them here, so that there is one way of doing it.
//
//	{part} {parts} {Part} {PART}   the language's word for a part
//	{Lang}                         its name, as written for a person
//	{notes}                        its word for where a part's notes are written
//	{//}                           its comment mark
//	{.ext}                         the ending of its files
//
// Some languages have no word for where a part's notes are written
// (Glicol's is seq). A line that says it has two wordings,
// [[one||other]]: one for a language that has the word, other for a
// language that has not.
package words

import (
	"regexp"
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// Of is what fills a line's placeholders with d's words.
func Of(d lang.Description) *strings.Replacer {
	part, ext := d.PartWord, ""
	if len(d.Extensions) > 0 {
		ext = d.Extensions[0]
	}
	capital := part
	if part != "" {
		capital = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.NewReplacer("{parts}", part+"s", "{part}", part, "{PART}", strings.ToUpper(part), "{Part}", capital,
		"{Lang}", d.Titled(), "{notes}", d.NotesWord, "{//}", d.CommentMark, "{.ext}", ext)
}

// In is the line s in d's words: of each [[one||other]] the wording for
// d, and every placeholder filled.
func In(d lang.Description, s string) string {
	pick := "$2"
	if d.NotesWord != "" {
		pick = "$1"
	}
	return Of(d).Replace(either.ReplaceAllString(s, pick))
}

var either = regexp.MustCompile(`\[\[(.*?)\|\|(.*?)\]\]`)
