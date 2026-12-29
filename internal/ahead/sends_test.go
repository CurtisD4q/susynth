package ahead

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/lang"
)

func midi(at float64, b ...int) lang.Event {
	return lang.Event{At: at, Kind: lang.EventMIDI, Part: "a", Line: 2, Bytes: b}
}

// once is a language that gives the events, and no more, to each copy that is opened of it; the first is given all, and
// the rest nothing.
func once(events ...lang.Event) Open {
	copies := 0
	return func() (lang.NotePlayer, io.Closer, error) {
		mine := events
		if copies++; copies > 1 {
			mine = nil
		}
		return &stub{until: func(to float64, most int) (lang.Given, error) {
			i := slices.IndexFunc(mine, func(e lang.Event) bool { return e.At >= to })
			if i < 0 {
				i = len(mine)
			}
			g := lang.Given{UpTo: to, Events: mine[:i:i]}
			mine = mine[i:]
			return g, nil
		}}, nil, nil
	}
}

// sentBy is what goes out in so many blocks of 480 frames, with the frame of each.
func sentBy(t *testing.T, p *Player, blocks int) (out []string) {
	t.Helper()
	for b := range blocks {
		blk, err := p.Render(480)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range blk.Sent {
			out = append(out, fmt.Sprint(b*480+s.Frame, s.Event.Bytes, s.Event.Text))
		}
	}
	return out
}

func TestWhatASetSendsGoesAtItsMoment(t *testing.T) {
	p := start(t, once(midi(0.01, 0x90, 60, 100), lang.Event{At: 0.0125, Kind: lang.EventOSC, Text: "/go", Values: []lang.Value{{Number: 1}}}, midi(0.03, 0x80, 60, 0)), Options{Wait: time.Second})
	p.Update("x")
	want := []string{"480 [144 60 100]", "600 []/go", "1440 [128 60 0]"}
	if got := sentBy(t, p, 10); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

// What is no message is left out here, whatever the language is, and that is said with its line, once.
func TestWhatIsNoMessageIsNotSent(t *testing.T) {
	p := start(t, once(midi(0.01, 0xF0, 1, 0xF7), midi(0.02, 0xF0, 1, 0xF7), midi(0.02, 0x90, 200, 1), lang.Event{At: 0.02, Kind: lang.EventOSC, Text: "go"}), Options{Wait: time.Second})
	p.Update("x")
	if got := sentBy(t, p, 10); len(got) != 0 {
		t.Errorf("sent %q", got)
	}
	said := p.Said()
	if len(said) != 3 || said[0].Line != 2 || !strings.Contains(said[0].Text, "sysex") {
		t.Errorf("said %+v", said)
	}
}

// Another set is run, or none, as notes sound: they are ended, once each, and before anything of the next set's.
func TestTheNotesOfASetThatIsGoneAreEnded(t *testing.T) {
	for _, next := range []string{"another", ""} {
		p := start(t, once(midi(0.01, 0x93, 60, 100), midi(0.01, 0x90, 64, 100), midi(0.02, 0x90, 70, 100), midi(0.03, 0x90, 70, 0)), Options{Wait: time.Second})
		p.OfSet(1)
		p.Update("one")
		sentBy(t, p, 5)
		p.OfSet(2)
		p.Update(next)
		got := sentBy(t, p, 60)
		for i := range got {
			_, got[i], _ = strings.Cut(got[i], " ")
		}
		if want := []string{"[128 64 0]", "[131 60 0]"}; !slices.Equal(got, want) {
			t.Errorf("then %q: %q, want %q", next, got, want)
		}
	}
}

// Two loops hold one key as the set goes: each note is ended, once.
func TestTwoLoopsThatHoldOneKey(t *testing.T) {
	b := midi(0.02, 0x90, 60, 100)
	b.Part = "b"
	end := midi(0.03, 0x80, 60, 0) // a's, and b holds it on
	for _, c := range []struct {
		events []lang.Event
		want   []string
	}{
		{[]lang.Event{midi(0.01, 0x90, 60, 100), b}, []string{"a [128 60 0]", "b [128 60 0]"}},
		{[]lang.Event{midi(0.01, 0x90, 60, 100), b, end}, []string{"b [128 60 0]"}},
	} {
		p := start(t, once(c.events...), Options{Wait: time.Second})
		p.OfSet(1)
		p.Update("one")
		sentBy(t, p, 5)
		p.Update("")
		var got []string
		for range 60 {
			blk, err := p.Render(480)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range blk.Sent {
				got = append(got, fmt.Sprint(s.Event.Part, " ", s.Event.Bytes))
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

// More than so many in a second are left out, but for the ends of notes, and that is said once.
func TestASetSendsNoMoreThanSoMuch(t *testing.T) {
	var evs []lang.Event
	for i := range 128 {
		evs = append(evs, midi(0.01, 0x90, i, 1))
	}
	for i := range 3000 {
		evs = append(evs, midi(0.02, 0xB0, 1, i%128), lang.Event{At: 0.02, Kind: lang.EventOSC, Text: "/a"})
	}
	for i := range 128 {
		evs = append(evs, midi(0.03, 0x80, i, 0))
	}
	evs = append(evs, midi(1.5, 0xF8))
	p := start(t, once(evs...), Options{Wait: time.Second})
	p.Update("x")
	got := sentBy(t, p, 160)
	if want := 2*MostSent + 128 + 1; len(got) != want || got[len(got)-1] != "72000 [248]" {
		t.Errorf("%d go out, want %d; the last is %q", len(got), want, got[len(got)-1])
	}
	if said := p.Said(); len(said) != 2 || !strings.Contains(said[0].Text, "more than 1000") {
		t.Errorf("said %+v", said)
	}
}

// What is made for a file sends nothing, and says so once.
func TestAFileSendsNothing(t *testing.T) {
	p := start(t, once(midi(0.01, 0x90, 60, 100), midi(0.02, 0x80, 60, 100)), Options{Wait: time.Second})
	p.Unheard(true)
	p.Update("x")
	if got := sentBy(t, p, 10); len(got) != 0 {
		t.Errorf("sent %q", got)
	}
	if said := p.Said(); len(said) != 1 || !strings.Contains(said[0].Text, "only as it is played live") {
		t.Errorf("said %+v", said)
	}
}
