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
