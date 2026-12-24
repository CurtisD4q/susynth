// Command badmod is a reader that does what a reader must not, for the
// tests of internal/modhost: what it does is chosen by the set it is given.
package main

import (
	"strings"

	"github.com/CurtisD4q/susynth/internal/lang"
	"github.com/CurtisD4q/susynth/internal/modguest"
)

type bad struct{}

func (bad) Describe() lang.Description {
	return lang.Description{
		Name: "bad", Kind: lang.Notes, Version: "1\x1b[2J", Extensions: []string{".bad"}, CommentMark: "#", PartWord: "line",
		MinTempo: 30, MaxTempo: 300, Cannot: []string{"be\ntrusted\x07"},
	}
}

var sink []byte

func (bad) Read(code string) lang.Reading {
	switch {
	case strings.HasPrefix(code, "loop"):
		for {
		}
	case strings.HasPrefix(code, "panic"):
		panic("as asked")
	case strings.HasPrefix(code, "grow"):
		for {
			sink = append(sink, make([]byte, 64<<20)...)
		}
	}
	return lang.Reading{
		Tempo: -5,
		Parts: []lang.Part{
			{Name: "good", First: 1, Last: 1, Heard: true},
			{Name: "beyond", First: 1, Last: 99},
			{Name: "backwards", First: 2, Last: 1},
			{Name: "before", First: 0, Last: 1},
			{Name: "esc\x1b[31m", First: 1, Last: 1},
			{Name: "", First: 1, Last: 1},
		},
		Comments: []lang.Comment{{Line: 1, Text: "kept"}, {Line: 50, Text: "beyond"}, {Line: -1}},
		Samples:  []string{"kick", "", "bell\x07"},
		Mistakes: []lang.Mistake{{Line: 1, Text: "red\x1b[31m\nalert"}, {Line: 70, Text: "beyond"}, {Line: -2}, {Text: strings.Repeat("long ", 500)}},
	}
}

func init() { modguest.Serve(bad{}) }

func main() {}
