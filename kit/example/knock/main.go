// Command knock is a whole language for susynth in one file, as an
// example of how one is written: build it as below and it is the
// reader.wasm of a module.
//
// The language: a line that starts with # is a comment; any other line
// is a part, its name, a colon, and its steps, where x is a knock and .
// is a rest:
//
//	# two doors
//	front: x . x .
//	back:  . x . x
//
// To build it, from a repository of your own that requires
// github.com/CurtisD4q/susynth:
//
//	GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -o reader.wasm .
package main

import (
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modguest"
)

// knock is the language's reader: it says what the language is, and
// reads a set's text.
type knock struct{}

func (knock) Describe() lang.Description {
	return lang.Description{
		Name: "knock", Kind: lang.Notes, Version: "1", Extensions: []string{".knock"},
		CommentMark: "#", PartWord: "door", MinTempo: 30, MaxTempo: 300,
		Words:  []lang.Word{{Text: "x", Group: "steps", About: "a knock"}, {Text: ".", Group: "steps", About: "a rest"}},
		Cannot: []string{"make sound of its own: its knocks play the program's voices"},
	}
}

// Read must be quick, give the same answer for the same text, and never
// fail, whatever it is given.
func (knock) Read(code string) lang.Reading {
	var got lang.Reading
	for i, line := range strings.Split(code, "\n") {
		n, body := i+1, strings.TrimSpace(line)
		if body == "" {
			continue
		}
		if text, ok := strings.CutPrefix(body, "#"); ok {
			got.Comments = append(got.Comments, lang.Comment{Line: n, Text: strings.TrimSpace(text)})
			continue
		}
		name, steps, ok := strings.Cut(body, ":")
		if name = strings.TrimSpace(name); !ok || name == "" || strings.ContainsAny(name, " \t") {
			got.Mistakes = append(got.Mistakes, lang.Mistake{Line: n, Text: "not a door (name: x . x .) or a comment"})
			continue
		}
		for _, s := range strings.Fields(steps) {
			if s != "x" && s != "." {
				got.Mistakes = append(got.Mistakes, lang.Mistake{Line: n, Text: s + " is not a step: x knocks and . rests"})
			}
		}
		got.Parts = append(got.Parts, lang.Part{Name: name, First: n, Last: n, Heard: true})
	}
	return got
}

// A reactor's main is never run: the reader is served as the module
// starts.
func init() { modguest.Serve(knock{}) }

func main() {}
