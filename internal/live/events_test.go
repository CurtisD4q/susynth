package live

import (
	"io"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Events tells what a set does: its chains, each note and where it lights,
// a section starting, a change run halfway and what the log says.
func TestEvents(t *testing.T) {
	code := "// bpm 120\n// section a 1 bar: kick\nkick: seq 60 _ 60 _ >> bd 0.1\nhat: seq 60 60 60 60 >> hh 0.02"
	then := code + "\n// bus space revrb"
	lines, err := Events(engine.New(), testCache, code, 2, then)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(lines, "\n")
	for _, want := range []string{"0 ran lines 1-4", "chains kick hat", "section a", "note kick 60.00 bd lights 3:10-12 60",
		"ran lines 1-5", "log line 5: bus space: there is no effect called revrb (did you mean reverb?)"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in\n%s", want, all)
		}
	}
}

// A set's ##...# JavaScript moves its code about as it runs; what lights
// up, and the line a refusal names, is still where it is written.
func TestJavaScriptKeepsPlaces(t *testing.T) {
	code := "##\nwindow.n = 60;\nreturn \"\"\n#\nkick: seq ##n# _ ##n# _ >> sp \\test_kick >> mul 0.5\n"
	lines, err := Events(engine.New(), testCache, code, 1.1, "")
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(lines, "\n")
	if !strings.Contains(all, "lights 5:10-14 ##n#") || !strings.Contains(all, "lights 5:17-21 ##n#") {
		t.Errorf("the steps light elsewhere:\n%s", all)
	}
	s := New(engine.New(), testCache)
	defer s.Close()
	ns := s.Check("##\nwindow.n = 1;\nreturn \"\"\n#\na: sin ##n*220# >> nosuch 3\n")
	if len(ns) == 0 || ns[0].Line != 5 {
		t.Errorf("the refusal names line %v, want 5", ns)
	}
}

// What is told is of the seconds asked for: a note that begins as they end is not among it.
func TestEventsEndWhereTheyAreToldTo(t *testing.T) {
	lines, err := EventsIn(ahead.Runner(rounds.New(), openRounds, ahead.Options{}), engine.New(), testCache, "tempo 120\nlead:\n  play 60 for 0.1\n  rest 1\n", 2, "")
	if err != nil {
		t.Fatal(err)
	}
	var notes []string
	for _, l := range lines {
		if at, what, _ := strings.Cut(l, " "); strings.HasPrefix(what, "note ") {
			notes = append(notes, at)
		}
	}
	if strings.Join(notes, " ") != "0 24000 48000 72000" {
		t.Errorf("in two seconds there are notes at %v", notes)
	}
}

// toldBeat is rounds that keeps what it was given to run.
type toldBeat struct {
	*rounds.Player
	runs *[]lang.Run
	mu   *sync.Mutex
}

func (p toldBeat) Run(r lang.Run) ([]lang.Mistake, error) {
	p.mu.Lock()
	*p.runs = append(*p.runs, r)
	p.mu.Unlock()
	return p.Player.Run(r)
}

// A set that is run after the tempo has changed is told the beat that the engine's bars are at.
func TestTheBeatIsThatOfTheBars(t *testing.T) {
	var runs []lang.Run
	var mu sync.Mutex
	open := func() (lang.NotePlayer, io.Closer, error) { return toldBeat{rounds.New(), &runs, &mu}, nil, nil }
	eng := engine.New()
	set := func(tempo string) string { return "tempo " + tempo + "\nlead:\n  play 60 for 0.1\n  rest 1\n" }
	if _, err := EventsIn(ahead.Runner(rounds.New(), open, ahead.Options{}), eng, testCache, set("113"), 4, set("90")); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	last := runs[len(runs)-1]
	if want := eng.BeatAt(int64(math.Round(last.At * engine.SampleRate))); last.At < 1.9 || last.Tempo != 90 || math.Abs(last.Beat-want) > 1e-3 || math.Abs(last.Beat-last.At*1.5) < 0.1 {
		t.Errorf("given %+v, and the bars are at %v then", last, want)
	}
}

// What is written of a set's notes (a MIDI file, a score) is of the seconds asked for: a note that
// begins as they end is not among it, in a language of notes and in Glicol.
func TestTheNotesEndWhereTheyAreToldTo(t *testing.T) {
	at := func(played []engine.Played, err error) (at []int64) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range played {
			at = append(at, (n.At+engine.OnTheLine)/1000)
		}
		return at
	}
	want := []int64{0, 24, 48, 72}
	played, _, _, err := CollectIn(ahead.Runner(rounds.New(), openRounds, ahead.Options{}), engine.New(), testCache, "tempo 120\nlead:\n  play 60 for 0.1\n  rest 1\n", 2)
	if got := at(played, err); !slices.Equal(got, want) {
		t.Errorf("a language of notes: thousands of samples %v, want %v", got, want)
	}
	played, _, _, err = Collect(engine.New(), testCache, "a: seq 60 60 60 60 >> bd 0.1\n", 2)
	if got := at(played, err); !slices.Equal(got, want) {
		t.Errorf("Glicol: thousands of samples %v, want %v", got, want)
	}
}
