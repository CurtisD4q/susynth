// Command badmod is a reader that does what a reader must not, for the
// tests of internal/modhost: what it does is chosen by the set it is given.
package main

import (
	"errors"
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

func (bad) PlanDrums() ([]lang.Entry, string) {
	return []lang.Entry{{Name: "kick", Desc: "a\x07 kick", Example: "k: x"}, {Name: ""}, {Name: "a\nword"}}, "at\x1b[31m home\nhere"
}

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

// Its steps are not in the set, and its changes do not fit it.
func (bad) Grid(code, part string) lang.Grid {
	if part == "fine" {
		return lang.Grid{Part: "another", Speed: -3, Why: "be\x1b[1mcause", Cells: []lang.GridCell{{Text: "60", Line: 1, From: 0, To: 2}}}
	}
	return lang.Grid{Part: part, Speed: 1, Cells: []lang.GridCell{{Text: "60", Line: 1, From: 0, To: 2}, {Text: "62", Line: 7, From: 0, To: 2}}}
}
func (bad) GridDoubled(g lang.Grid) []string              { return []string{"60", "", "_", "es\x1b[c"} }
func (bad) GridHalved(g lang.Grid) ([]string, bool)       { return []string{"60"}, false }
func (bad) GridNotesBefore(g lang.Grid, i int) (int, int) { return -4, 1 << 40 }

func (bad) TypeNotes(code string, line, col int, notes []int) ([]lang.Edit, bool) {
	return []lang.Edit{{First: line, Last: line, Lines: []string{"typed"}}}, true
}
func (bad) SlideNotes(code string, line, from, to int) ([]lang.Edit, string, bool) {
	return []lang.Edit{{First: line, Last: line, Lines: []string{"slid"}}}, "they\x1b[1m slide", true
}
func (bad) Transpose(code string, first, last, semitones int) ([]lang.Edit, int, error) {
	return []lang.Edit{{First: first, Last: last, Lines: []string{"moved"}}}, 3, nil
}
func (bad) NoteAt(code string, line, col int) ([]string, int, string, bool) {
	return []string{"lead", "", "es\x1b[c"}, -2, "6\x1b[c0", true
}
func (bad) NoteCount(code, part string) int                  { return -1 }
func (bad) FreeName(code, base string) string                { return "two\nlines" }
func (bad) ScaleCode(name, label string, notes []int) string { return name + ": 60\x00" }
func (bad) ChordsCode(name, label string, c [][]int) string  { return "" }

// As a language of notes it gives a note a second, and does what its set
// says once it is asked for more than three.
func (bad) Run(r lang.Run) ([]lang.Mistake, error) { playing = r.Code; return nil, nil }
func (bad) Until(to float64, most int) (lang.Given, error) {
	if playing == "" {
		return lang.Given{}, errors.New("no set has been run")
	}
	if to > 3 {
		switch playing {
		case "hang":
			for {
			}
		case "fail":
			panic("as asked")
		}
	}
	g := lang.Given{UpTo: to}
	for ; float64(second) < to; second++ {
		g.Events = append(g.Events, lang.Event{At: float64(second), Kind: lang.EventNote, Part: "good", Line: 1, Voice: "tap", Pitch: 60})
	}
	return g, nil
}
func (bad) Came(lang.Came) error       { return nil }
func (bad) Stop(float64, string) error { return nil }

var (
	playing string
	second  int
)

func init() { modguest.Serve(bad{}) }

func main() {}
