// Command badmod is a reader that does what a reader must not, for the
// tests of internal/modhost: what it does is chosen by the set it is given.
package main

import (
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modguest"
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

// What it has to show is no better: names that are none, words that are
// not plain, code with more in it than code, and more than is read.
func (bad) Sounds() []lang.Entry {
	return []lang.Entry{
		{Name: "good", Group: "a\x1b[1mgroup", Desc: "two\nlines", Example: "one\n\ttwo\x1b[2J\x00"},
		{Name: ""},
		{Name: "esc\x1b[31m"},
		{Name: "huge", Example: strings.Repeat("x", 100<<10)},
	}
}
func (bad) SampleExample(name string) string {
	if name == "panic" {
		panic("as asked")
	}
	return "sample " + name + "\x07"
}
func (bad) AliasExample(string) string            { return "" }
func (bad) InstrumentExample(string, bool) string { return "" }
func (bad) BuiltinExample(string) string          { return "" }
func (bad) FirstSet() string                      { return "" }

func (bad) FXNames() []string { return []string{"echo", "", "two words", "echo", "bell\x07", "wide"} }

func (bad) Site() string { return "a\x1b[31m.site\nhere" }
func (bad) ForSite(code string) (string, []lang.Mistake) {
	return code, []lang.Mistake{{Line: 1, Text: "kept"}, {Line: 40, Text: "beyond"}}
}

func (bad) Varies(code string) bool { return true }
func (bad) Vary(code string) (string, []lang.Mistake) {
	if strings.HasPrefix(code, "loop") {
		for {
		}
	}
	return code + "\nvaried", []lang.Mistake{{Line: 9, Text: "beyond"}}
}

func init() { modguest.Serve(bad{}) }

func main() {}
