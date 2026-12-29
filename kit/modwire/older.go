package modwire

import (
	"bytes"
	"encoding/json"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// For susynth 2.0.x alone, which looks for seven names as Go wrote them before interface 1 had all
// in small letters: a module that is built with this kit is to play there as in a later one. This is no
// part of interface 1, no module need do it, and it goes when nobody has a 2.0.x any more. What has one
// word in its name is read there in small letters as it is.

type descriptionToo struct {
	lang.Description
	CommentMark string
	PartWord    string
	NotesWord   string
	MinTempo    float64
	MaxTempo    float64
}

type takeToo struct {
	lang.KeptTake
	VelLine int
	LenLine int
}

// writeOlder is writeAnswer of an answer that has those names, with both.
func writeOlder(a Answer) ([]byte, error) {
	too := struct {
		Answer
		Description *descriptionToo `json:"description,omitempty"`
		Takes       []takeToo       `json:"takes,omitempty"`
	}{Answer: a}
	if d := a.Description; d != nil {
		too.Description = &descriptionToo{*d, d.CommentMark, d.PartWord, d.NotesWord, d.MinTempo, d.MaxTempo}
	}
	for _, t := range a.Takes {
		too.Takes = append(too.Takes, takeToo{t, t.VelLine, t.LenLine})
	}
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	err := e.Encode(too)
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), err
}
