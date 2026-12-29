package modwire

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// asked is a language that keeps what it was told.
type asked struct {
	number int
	knows  []string
	came   []lang.Came
}

func (a *asked) AskedBy(number int, knows []string)        { a.number, a.knows = number, knows }
func (*asked) Describe() lang.Description                  { return lang.Description{Name: "asked"} }
func (*asked) Read(string) lang.Reading                    { return lang.Reading{} }
func (*asked) Run(lang.Run) ([]lang.Mistake, error)        { return nil, nil }
func (*asked) Until(to float64, _ int) (lang.Given, error) { return lang.Given{UpTo: to}, nil }
func (a *asked) Came(c lang.Came) error                    { a.came = append(a.came, c); return nil }
func (*asked) Stop(float64, string) error                  { return nil }

// A language is told which interface it is asked by, and what is known beyond it.
func TestWhoAsks(t *testing.T) {
	a := &asked{}
	Reply(a, []byte(`{"ask":"describe","interface":1,"knows":["comment-end"]}`))
	if a.number != 1 || !slices.Equal(a.knows, []string{"comment-end"}) {
		t.Errorf("it is told %d, %q", a.number, a.knows)
	}
}

// A cue with a value of a type that is not known is left out whole, and what comes in is
// said with its numbers though they are 0.
func TestWhatCameIn(t *testing.T) {
	a := &asked{}
	m := Asked{Ask: Asker(func(q []byte) ([]byte, error) {
		if s := string(q); strings.Contains(s, `"note"`) && !strings.Contains(s, `"at":0,"kind":"note","number":0,"level":0`) {
			t.Errorf("a key that is let go is said %s", s)
		}
		return Reply(a, q), nil
	})}
	for _, c := range []lang.Came{
		{Kind: lang.CameNote},
		{Kind: lang.CameCue, Name: "go", Values: []lang.Value{{Number: 1}, {Text: "a"}, {Type: lang.ValueInt, Number: 2}}},
		{Kind: lang.CameCue, Name: "not", Values: []lang.Value{{Number: 1}, {Type: "colour", Number: 2}}},
	} {
		if err := m.Came(c); err != nil {
			t.Error(err)
		}
	}
	if len(a.came) != 2 || a.came[1].Name != "go" {
		t.Errorf("it is told of %+v", a.came)
	}
}

// kept is asked with a take kept.
type kept struct {
	*asked
	lang.TakeKeeper
}

func (kept) Describe() lang.Description {
	return lang.Description{Name: "kept", CommentMark: "//", PartWord: "chain", NotesWord: "seq", MinTempo: 20, MaxTempo: 400}
}
func (kept) KeptTakes(string, string) ([]lang.KeptTake, int) {
	return []lang.KeptTake{{N: 1, Notes: "<60>", Line: 2, VelLine: 3, LenLine: 4}}, 1
}

// susynth 2.0.x says no interface, and finds the names of before; a later one is not given them.
func TestWhatIsForAnOlderSusynth(t *testing.T) {
	// as 2.0.3 has them (kit/lang there), with no word of what they are called in JSON
	var was struct {
		Description struct {
			Name, CommentMark, PartWord, NotesWord string
			MinTempo, MaxTempo                     float64
		}
		Takes []struct {
			N, Line, VelLine, LenLine int
			Notes                     string
		}
	}
	for _, q := range []string{`{"ask":"describe"}`, `{"ask":"kept-takes","part":"a"}`} {
		out := Reply(kept{asked: &asked{}}, []byte(q))
		if err := json.Unmarshal(out, &was); err != nil || strings.Contains(string(out), "\n") {
			t.Fatalf("%s: %v", out, err)
		}
		var a Answer
		if err := json.Unmarshal(out, &a); err != nil || a.Description != nil && a.Description.CommentMark != "//" || a.Takes != nil && a.Takes[0].LenLine != 4 {
			t.Errorf("it is read now as %+v (%v)", a, err)
		}
	}
	if d := was.Description; d.Name != "kept" || d.CommentMark != "//" || d.PartWord != "chain" || d.NotesWord != "seq" || d.MinTempo != 20 || d.MaxTempo != 400 {
		t.Errorf("2.0.x reads %+v", d)
	}
	if len(was.Takes) != 1 || was.Takes[0].VelLine != 3 || was.Takes[0].LenLine != 4 || was.Takes[0].Notes != "<60>" {
		t.Errorf("2.0.x reads the takes %+v", was.Takes)
	}
	if out := string(Reply(kept{asked: &asked{}}, []byte(`{"ask":"describe","interface":1}`))); strings.Contains(out, "CommentMark") {
		t.Errorf("a later susynth is given %s", out)
	}
}

// The lowest key is a pitch, and is written.
func TestTheLowestKeyIsWritten(t *testing.T) {
	for want, e := range map[string]lang.Event{
		`{"at":0,"kind":"note","pitch":0}`:                {Kind: lang.EventNote},
		`{"at":0,"kind":"note","pitch":60}`:               {Kind: lang.EventNote, Pitch: 60},
		`{"at":0,"kind":"note","voice":"bd","drum":"bd"}`: {Kind: lang.EventNote, Voice: "bd", Drum: "bd"},
		`{"at":0,"kind":"effect-end","id":2}`:             {Kind: lang.EventEffectEnd, ID: 2},
	} {
		b, err := json.Marshal(e)
		if err != nil || string(b) != want {
			t.Errorf("%s (%v), want %s", b, err, want)
		}
	}
}
