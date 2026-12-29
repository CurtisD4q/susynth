package modwire

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// The questions of lang.NotePlayer, a language that gives notes ahead of
// time. They are asked of an instance of the module that plays one set,
// one at a time and in order, and what it was asked before is what it
// answers from: the others here may be asked in any order.
//
//	{"ask":"run","code":"…","play":{"run":{"at":0,"tempo":120}}}   {} or {"mistakes":[…]}
//	{"ask":"until","play":{"to":0.25,"most":1000}}                 {"given":{"events":[…],"up_to":0.25}}
//	{"ask":"came","play":{"came":{"at":0.31,"kind":"cue","name":"go"}}}   {}
//	{"ask":"stop","part":"lead","play":{"at":4}}                   {}
const (
	AskRun   = "run"   // NotePlayer.Run
	AskUntil = "until" // NotePlayer.Until
	AskCame  = "came"  // NotePlayer.Came
	AskStop  = "stop"  // NotePlayer.Stop
)

// CanPlay is the ability they are asked under.
const CanPlay = "play"

// Play is what a question of a NotePlayer carries beyond the code (run) and
// the part (stop).
type Play struct {
	Run  *lang.Run  `json:"run,omitempty"`
	To   float64    `json:"to,omitempty"`   // until
	Most int        `json:"most,omitempty"` // until
	Came *lang.Came `json:"came,omitempty"`
	At   float64    `json:"at,omitempty"` // stop
}

// play answers ask if it is a question of a NotePlayer that r is, and
// reports whether it was.
func play(r lang.Reader, ask Question, a *Answer) (known bool, err error) {
	p, ok := lang.As[lang.NotePlayer](r)
	if !ok {
		return false, nil
	}
	q := ask.Play
	if q == nil {
		q = &Play{}
	}
	switch ask.Ask {
	case AskRun:
		run := lang.Run{}
		if q.Run != nil {
			run = *q.Run
		}
		run.Code = ask.Code
		a.Mistakes, err = p.Run(run)
	case AskUntil:
		var g lang.Given
		g, err = p.Until(q.To, q.Most)
		a.Given = &g
	case AskCame:
		if q.Came == nil {
			return true, errors.New("nothing is said to have come in")
		}
		if slices.ContainsFunc(q.Came.Values, func(v lang.Value) bool { return !v.Known() }) {
			return true, nil // it would be read as what it is not
		}
		err = p.Came(*q.Came)
	case AskStop:
		err = p.Stop(q.At, ask.Part)
	default:
		return false, nil
	}
	return true, err
}

// Asked is a module as the language it is: a lang.Reader and a
// lang.NotePlayer that puts each call to the module as its question. It is
// what langtest.CheckNotes and langtest.Check are given to hold a module to
// what they hold a language in Go to, whatever the module is written in:
//
//	langtest.CheckNotes(t, func() (lang.Reader, error) {
//		call, err := opened("reader.wasm") // a new instance of it
//		return modwire.Asked{Ask: modwire.Asker(call)}, err
//	}, songs...)
//
// It checks nothing: a program that plays a module it does not trust
// checks what it is given.
type Asked struct {
	Ask func(Question) (Answer, error)
}

// Asker asks questions of what answers their bytes: a module's
// susynth_call, or in Go func(q []byte) ([]byte, error) { return
// Reply(reader, q), nil }. An answer that says it is an error is one.
func Asker(call func(question []byte) ([]byte, error)) func(Question) (Answer, error) {
	return func(q Question) (Answer, error) {
		var a Answer
		b, err := json.Marshal(q)
		if err != nil {
			return a, err
		}
		if b, err = call(b); err != nil {
			return a, err
		}
		if err := json.Unmarshal(b, &a); err != nil {
			return a, fmt.Errorf("its answer is not read: %w", err)
		}
		if a.Error != "" {
			return a, errors.New(a.Error)
		}
		return a, nil
	}
}

func (m Asked) Describe() lang.Description {
	a, err := m.Ask(Question{Ask: AskDescribe})
	if err != nil || a.Description == nil {
		return lang.Description{}
	}
	return *a.Description
}

func (m Asked) Read(code string) lang.Reading {
	a, err := m.Ask(Question{Ask: AskRead, Code: code})
	if err == nil && a.Reading == nil {
		err = errors.New("no reading")
	}
	if err != nil {
		return lang.Reading{Mistakes: []lang.Mistake{{Text: "it gave no answer: " + err.Error()}}}
	}
	return *a.Reading
}

func (m Asked) Run(r lang.Run) ([]lang.Mistake, error) {
	a, err := m.Ask(Question{Ask: AskRun, Code: r.Code, Play: &Play{Run: &r}})
	return a.Mistakes, err
}

func (m Asked) Until(to float64, most int) (lang.Given, error) {
	a, err := m.Ask(Question{Ask: AskUntil, Play: &Play{To: to, Most: most}})
	if err == nil && a.Given == nil {
		err = errors.New("it does not say what plays")
	}
	if err != nil {
		return lang.Given{}, err
	}
	return *a.Given, nil
}

func (m Asked) Came(c lang.Came) error {
	_, err := m.Ask(Question{Ask: AskCame, Play: &Play{Came: &c}})
	return err
}

func (m Asked) Stop(at float64, part string) error {
	_, err := m.Ask(Question{Ask: AskStop, Part: part, Play: &Play{At: at}})
	return err
}
