package modhost

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// says is a guest that answers what it is told to.
type says struct{ next *string }

func (s says) answer([]byte, time.Duration) ([]byte, error) { return []byte(*s.next), nil }
func (s says) quit()                                        {}
func (s says) shut() error                                  { return nil }

// What a module gives to play is held to what can be.
func TestTheNotesAModuleGives(t *testing.T) {
	var next string
	r := &Reader{name: "it", guest: says{&next}, plays: true, desc: lang.Description{MinTempo: 30, MaxTempo: 300}}
	open := func() lang.NotePlayer {
		t.Helper()
		n, err := Notes(r)
		if err != nil {
			t.Fatal(err)
		}
		next = `{}`
		if _, err := n.Run(lang.Run{Code: "one\ntwo two"}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	long := strings.Repeat("x", maxText+1)
	for what, x := range map[string]struct{ events, want string }{
		"a note":           {`{"at":0.5,"kind":"note","part":"a","line":2,"from":1,"to":3,"voice":"v","drum":"d","pitch":60.5,"level":0.5,"length":2,"options":[{"name":"cutoff","value":80}]}`, `[{At:0.5 Kind:note Part:a Line:2 From:1 To:3 Voice:v Drum:d Pitch:60.5 Level:0.5 Length:2 Options:[{Name:cutoff Value:80 Type: Text:}] ID:0 Into:0 Tempo:0 Beats:0 Text:}]`},
		"no line":          {`{"at":0,"kind":"note","line":9,"from":1,"to":2}`, `[{At:0 Kind:note Part: Line:0 From:0 To:0 Voice: Drum: Pitch:0 Level:0 Length:0 Options:[] ID:0 Into:0 Tempo:0 Beats:0 Text:}]`},
		"past its line":    {`{"at":0,"kind":"note","line":1,"from":1,"to":9}`, `[{At:0 Kind:note Part: Line:1 From:0 To:0 Voice: Drum: Pitch:0 Level:0 Length:0 Options:[] ID:0 Into:0 Tempo:0 Beats:0 Text:}]`},
		"a voice":          {`{"at":0,"kind":"note","voice":"a\u001b[31m"}`, `[]`},
		"a long voice":     {`{"at":0,"kind":"note","voice":"` + long + `"}`, `[]`},
		"a sample":         {`{"at":0,"kind":"note","drum":"a\nb"}`, `[]`},
		"a pitch":          {`{"at":0,"kind":"note","pitch":1e300}`, `[]`},
		"too loud":         {`{"at":0,"kind":"note","level":1.5}`, `[]`},
		"below nothing":    {`{"at":0,"kind":"note","length":-1}`, `[]`},
		"a part":           {`{"at":0,"kind":"note","part":"a\u0007"}`, `[{At:0 Kind:note Part: Line:0 From:0 To:0 Voice: Drum: Pitch:0 Level:0 Length:0 Options:[] ID:0 Into:0 Tempo:0 Beats:0 Text:}]`},
		"an option":        {`{"at":0,"kind":"note","options":[{"name":"","value":1},{"name":"a\tb","value":1},{"name":"ok","value":1}]}`, `[{At:0 Kind:note Part: Line:0 From:0 To:0 Voice: Drum: Pitch:0 Level:0 Length:0 Options:[{Name:ok Value:1 Type: Text:}] ID:0 Into:0 Tempo:0 Beats:0 Text:}]`},
		"words":            {`{"at":0,"kind":"said","text":"red\u001b[31m\nalert"}`, `[{At:0 Kind:said Part: Line:0 From:0 To:0 Voice: Drum: Pitch:0 Level:0 Length:0 Options:[] ID:0 Into:0 Tempo:0 Beats:0 Text:red[31m alert}]`},
		"an effect":        {`{"at":0,"kind":"effect","id":3,"into":2,"voice":"echo","options":[{"name":"phase","value":0.5}],"line":1}`, `[{At:0 Kind:effect Part: Line:1 From:0 To:0 Voice:echo Drum: Pitch:0 Level:0 Length:0 Options:[{Name:phase Value:0.5 Type: Text:}] ID:3 Into:2 Tempo:0 Beats:0 Text:}]`},
		"no effect":        {`{"at":0,"kind":"effect","voice":"echo"},{"at":0,"kind":"effect","id":1},{"at":0,"kind":"effect","id":1,"voice":"a\tb"},{"at":0,"kind":"effect","id":1099511627776,"voice":"echo"}`, `[]`},
		"no number":        {`{"at":0,"kind":"note","id":-1},{"at":0,"kind":"note","into":-1},{"at":0,"kind":"effect-end"},{"at":0,"kind":"change","options":[{"name":"amp","value":1}]},{"at":0,"kind":"change","id":4}`, `[]`},
		"its end":          {`{"at":0,"kind":"effect-end","id":3,"text":"x"}`, `[{At:0 Kind:effect-end Part: Line:0 From:0 To:0 Voice: Drum: Pitch:0 Level:0 Length:0 Options:[] ID:3 Into:0 Tempo:0 Beats:0 Text:}]`},
		"a change":         {`{"at":0,"kind":"change","id":3,"options":[{"name":"amp","value":0},{"name":"","value":1}]}`, `[{At:0 Kind:change Part: Line:0 From:0 To:0 Voice: Drum: Pitch:0 Level:0 Length:0 Options:[{Name:amp Value:0 Type: Text:}] ID:3 Into:0 Tempo:0 Beats:0 Text:}]`},
		"a tempo":          {`{"at":0,"kind":"tempo","tempo":100000}`, `[]`},
		"a text":           {`{"at":0,"kind":"note","options":[{"name":"vowel","value":3,"type":"text","text":"a"},{"name":"red","type":"text","text":"\u001b[31m"},{"name":"later","value":2,"type":"colour"},{"name":"amp","value":1,"text":"x"}]}`, `[{At:0 Kind:note Part: Line:0 From:0 To:0 Voice: Drum: Pitch:0 Level:0 Length:0 Options:[{Name:vowel Value:0 Type:text Text:a} {Name:amp Value:1 Type: Text:}] ID:0 Into:0 Tempo:0 Beats:0 Text:}]`},
		"a bar":            {`{"at":0,"kind":"tempo","tempo":90,"beats":3},{"at":0,"kind":"tempo","tempo":90,"beats":-1}`, `[{At:0 Kind:tempo Part: Line:0 From:0 To:0 Voice: Drum: Pitch:0 Level:0 Length:0 Options:[] ID:0 Into:0 Tempo:90 Beats:3 Text:} {At:0 Kind:tempo Part: Line:0 From:0 To:0 Voice: Drum: Pitch:0 Level:0 Length:0 Options:[] ID:0 Into:0 Tempo:90 Beats:0 Text:}]`},
		"no kind known":    {`{"at":0,"kind":"run"}`, `[]`},
		"after its time":   {`{"at":1,"kind":"said"},{"at":7,"kind":"said"}`, `[]`},
		"before its time":  {`{"at":-1,"kind":"said"}`, `[]`},
		"out of its order": {`{"at":0.5,"kind":"tempo","tempo":90},{"at":0.25,"kind":"tempo","tempo":80}`, `[{At:0.5 Kind:tempo Part: Line:0 From:0 To:0 Voice: Drum: Pitch:0 Level:0 Length:0 Options:[] ID:0 Into:0 Tempo:90 Beats:0 Text:}]`},
	} {
		n := open()
		next = `{"given":{"up_to":1,"events":[` + x.events + `]}}`
		g, err := n.Until(1, 0)
		if got := strings.ReplaceAll(fmt.Sprintf("%+v", g.Events), " Port: Bytes:[] Values:[]}", "}"); err != nil || got != x.want || g.UpTo != 1 {
			t.Errorf("%s: %s (%v), want %s", what, got, err, x.want)
		}
	}
	for what, answer := range map[string]string{
		"nothing":          `{}`,
		"more than is due": `{"given":{"up_to":1,"events":[{"kind":"said"},{"kind":"said"},{"kind":"said"}]}}`,
		"too far":          `{"given":{"up_to":2}}`,
		"back":             `{"given":{"up_to":-1}}`,
	} {
		n := open()
		next = answer
		if g, err := n.Until(1, 2); err == nil {
			t.Errorf("%s: %+v", what, g)
		}
	}
	// a line is of the set that plays at the time
	n := open()
	next = `{"mistakes":[{"line":1,"text":"hm","warning":true}]}`
	if m, err := n.Run(lang.Run{Code: "one", At: 0.5}); err != nil || len(m) != 1 {
		t.Fatalf("%+v (%v)", m, err)
	}
	next = `{"given":{"up_to":1,"events":[{"at":0.25,"kind":"said","line":2},{"at":0.75,"kind":"said","line":2}]}}`
	if g, err := n.Until(1, 0); err != nil || len(g.Events) != 2 || g.Events[0].Line != 2 || g.Events[1].Line != 0 {
		t.Errorf("%+v (%v)", g, err)
	}
	// a set refused on a line it has not is refused
	next = `{"mistakes":[{"line":70,"text":"beyond"}]}`
	if m, err := n.Run(lang.Run{Code: "one"}); err != nil || len(m) != 1 || m[0].Line != 0 || m[0].Warning {
		t.Errorf("%+v (%v)", m, err)
	}
	if _, err := Notes(&Reader{name: "it"}); err == nil || errors.Unwrap(err) != nil {
		t.Errorf("one that gives no notes: %v", err)
	}
}

// Which effects a language takes is asked of its module by name, and an answer that
// leaves one out says nothing against it.
func TestWhichEffectsAModuleTakes(t *testing.T) {
	next := `{"taken":[{"name":"echo","taken":true},{"name":"ixi","taken":false,"instead":"use wobble\n\u001b[31m"},{"name":"nobody","taken":false}]}`
	r := &Reader{name: "it", guest: says{&next}, can: []string{modwire.CanTakesFX}}
	l, ok := lang.As[lang.EffectTaker](r.Lang())
	if !ok {
		t.Fatal("it is not asked")
	}
	want := []lang.Taken{{Name: "ixi", Instead: "use wobble [31m"}, {Name: "echo", Taken: true}, {Name: "reverb", Taken: true}}
	if got := l.TakesEffects([]string{"ixi", "echo", "reverb"}); !slices.Equal(got, want) {
		t.Errorf("%+v, want %+v", got, want)
	}
}
