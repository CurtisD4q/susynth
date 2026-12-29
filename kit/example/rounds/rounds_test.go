package rounds_test

import (
	"math"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// Rounds passes what every language is held to, as a reader and as one
// that gives notes: in Go, and as its questions and answers cross.
func TestRoundsIsALanguageOfNotes(t *testing.T) {
	r := rounds.New()
	for _, s := range langtest.Rounds {
		langtest.Check(t, r, s.Code)
	}
	t.Run("in Go", func(t *testing.T) {
		langtest.CheckNotes(t, func() (lang.Reader, error) { return rounds.New(), nil }, langtest.Rounds...)
	})
	t.Run("as it crosses", func(t *testing.T) {
		langtest.CheckNotes(t, func() (lang.Reader, error) {
			p := rounds.New()
			return modwire.Asked{Ask: modwire.Asker(func(q []byte) ([]byte, error) { return modwire.Reply(p, q), nil })}, nil
		}, langtest.Rounds...)
	})
}

// given is what a set plays before a time.
func given(t *testing.T, p *rounds.Player, to float64) []lang.Event {
	t.Helper()
	var out []lang.Event
	for {
		g, err := p.Until(to, 0)
		if err != nil {
			t.Fatal(err)
		}
		if out = append(out, g.Events...); g.UpTo >= to {
			return out
		}
	}
}

func run(t *testing.T, p *rounds.Player, r lang.Run) []lang.Mistake {
	t.Helper()
	m, err := p.Run(r)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// What a line says is what is played.
func TestWhatIsWrittenIsPlayed(t *testing.T) {
	p := rounds.New()
	m := run(t, p, lang.Run{Code: "tempo 60\nlead:\n play 60 for 0.5 level 0.8 on piano cutoff 80\n rest 1\n hit bd\n rest 1\nback:\n hear key\n play it\n say you called",
		At: 2, Samples: []string{"sn"}, Voices: []string{"tone"}})
	if len(m) != 2 || !m[0].Warning || m[0].Text != "there is no voice called piano" || m[0].Line != 3 || !m[1].Warning || m[1].Text != "there is no sample called bd" {
		t.Errorf("of what is not there it says %+v", m)
	}
	if err := p.Came(lang.Came{At: 3.5, Kind: lang.CameNote, Name: "keys", Channel: 1, Number: 72, Level: 0.7}); err != nil {
		t.Fatal(err)
	}
	p.Came(lang.Came{At: 3.6, Kind: lang.CameNote, Number: 72}) // let go: nothing
	es := given(t, p, 4)
	want := []lang.Event{
		{At: 2, Kind: "tempo", Tempo: 60},
		{At: 2, Kind: "note", Part: "lead", Line: 3, Voice: "piano", Pitch: 60, Level: 0.8, Length: 0.5, Options: []lang.Option{{Name: "cutoff", Value: 80}}},
		{At: 3, Kind: "note", Part: "lead", Line: 5, Voice: "bd", Drum: "bd"},
		{At: 3.5, Kind: "note", Part: "back", Line: 9, Voice: "bell", Pitch: 72},
		{At: 3.5, Kind: "said", Part: "back", Line: 10, Text: "you called"},
	}
	if len(es) != len(want) {
		t.Fatalf("%+v", es)
	}
	for i := range want {
		a, b := es[i], want[i]
		if len(a.Options) != len(b.Options) || len(a.Options) > 0 && a.Options[0] != b.Options[0] {
			t.Errorf("event %d: %+v", i, a)
		}
		if a.Options, b.Options = nil, nil; !same(a, b) {
			t.Errorf("event %d: %+v, want %+v", i, a, b)
		}
	}
	// a number that is no note is said, and the round goes on
	p.Came(lang.Came{At: 5, Kind: lang.CameControl, Level: 1})
	run(t, p, lang.Run{Code: "back:\n hear go\n play it\n say on", At: 4, Tempo: 60})
	p.Came(lang.Came{At: 5, Kind: lang.CameCue, Name: "go", Values: []lang.Value{{Number: 200}}})
	es = given(t, p, 6)
	if len(es) != 2 || es[0].Kind != lang.EventMistake || es[0].Text != "200 is no note's number" || es[0].Line != 3 || es[1].Text != "on" {
		t.Errorf("a cue with 200: %+v", es)
	}
}

func same(a, b lang.Event) bool {
	return a.At == b.At && a.Kind == b.Kind && a.Part == b.Part && a.Line == b.Line && a.Voice == b.Voice && a.Drum == b.Drum &&
		a.Pitch == b.Pitch && a.Level == b.Level && a.Length == b.Length && a.Tempo == b.Tempo && a.Text == b.Text
}

// A change goes on where the round was, and keeps its place among the
// numbers it picks by.
func TestAChangeGoesOn(t *testing.T) {
	const set = "tempo 60\nlead:\n pick 60 61 62 63 64 65 66 67\n rest 1"
	plain, changed := rounds.New(), rounds.New()
	run(t, plain, lang.Run{Code: set})
	run(t, changed, lang.Run{Code: set})
	run(t, changed, lang.Run{Code: set + "\n# and\nmore:\n play 40\n rest 1", At: 8.5})
	a, b := given(t, plain, 20), given(t, changed, 20)
	i := 0
	for _, e := range b {
		if e.Part == "more" {
			continue
		}
		if i >= len(a) || !same(a[i], e) {
			t.Fatalf("event %d: %+v", i, e)
		}
		i++
	}
	if i != len(a) || len(b) != len(a)+12 {
		t.Errorf("%d and %d events, %d of them lead's", len(a), len(b), i)
	}
}

// Too many notes come in answers that stop short, and each gets further.
func TestTooManyNotesStopShort(t *testing.T) {
	p := rounds.New()
	run(t, p, lang.Run{Code: "tempo 120\nflood:\n play 60\n rest 0.0001"})
	g, err := p.Until(0.25, 1000)
	if err != nil || len(g.Events) != 1000 || !(g.UpTo < 0.06) {
		t.Fatalf("%d events, up to %v (%v)", len(g.Events), g.UpTo, err)
	}
	if n := len(g.Events) + len(given(t, p, 0.25)); n < 5001 || n > 5002 { // the tempo too, and one more where its times add up to a little under
		t.Errorf("%d events in all", n)
	}
	// much to work out and nothing to give: it still stops short
	p = rounds.New()
	run(t, p, lang.Run{Code: "still:\n rest 0.0001", At: 1, Tempo: 120})
	g, err = p.Until(100, 0)
	if err != nil || !(g.UpTo > 1 && g.UpTo < 100) {
		t.Errorf("nothing to give: up to %v, %d events (%v)", g.UpTo, len(g.Events), err)
	}
}

// Each mistake is found where it is, and no text is refused with a crash.
func TestMistakesAreFound(t *testing.T) {
	for text, want := range map[string]string{
		"play 60":                            "this is in no round",
		"a:\n play 60":                       "a has no rest and nothing to hear",
		"a:\n rest 0":                        "rest is a number of beats",
		"a:\n rest NaN":                      "rest is a number of beats",
		"a:\n rest 1\n play":                 "play is a note's number",
		"a:\n rest 1\n play 128":             "play is a note's number",
		"a:\n rest 1\n play 60 61":           "61 is to have a number after it",
		"a:\n rest 1\n play 60 x y":          "x is to have a number after it",
		"a:\n rest 1\n play 60 level 0":      "level is a number above 0",
		"a:\n rest 1\n play 60 for 0":        "for is a number of beats",
		"a:\n rest 1\n hit":                  "hit is a sample's name",
		"a:\n rest 1\n hear":                 "hear is one name",
		"a:\n rest 1\n sing la":              "sing is not a word of rounds",
		"tempo 10":                           "tempo is a number from 30 to 300",
		"a:\n rest 1\na:\n rest 1\n play 60": "there is a round called a already",
	} {
		m := rounds.New().Read(text).Mistakes
		if len(m) == 0 || !strings.HasPrefix(m[0].Text, want) {
			t.Errorf("%q: %+v, want %q", text, m, want)
		}
		if p := rounds.New(); len(run(t, p, lang.Run{Code: text})) == 0 {
			t.Errorf("%q is taken", text)
		}
	}
}

func FuzzRounds(f *testing.F) {
	for _, s := range langtest.Rounds {
		f.Add(s.Code, 0.3, 7)
	}
	f.Fuzz(func(t *testing.T, code string, at float64, most int) {
		p := rounds.New()
		p.Read(code)
		if !(at >= 0 && at < 1e6) {
			at = 0
		}
		m, err := p.Run(lang.Run{Code: code, At: at})
		if err != nil {
			t.Fatal(err)
		}
		if len(m) > 0 && !m[0].Warning {
			return
		}
		last := 0.0
		for range 20 {
			g, err := p.Until(at+1, most)
			if err != nil || g.UpTo < last || math.IsNaN(g.UpTo) {
				t.Fatalf("up to %v after %v (%v)", g.UpTo, last, err)
			}
			last = g.UpTo
		}
	})
}
