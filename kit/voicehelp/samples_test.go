package voicehelp

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// tapes is steps that sounds what it is handed too: the left side as it is, at the note's level.
type tapes struct{ steps }

func (*tapes) Names() Names {
	return Names{Voices: []string{"step"}, Samples: []string{"thud"}, Own: true}
}
func (s *tapes) Open(int) Voices { return s }

type tape struct {
	x     *Sound
	at    int
	level float32
}

func (s *tapes) Sample(ev lang.Event, x *Sound) (Voice, error) {
	return &tape{x: x, level: float32(ev.Level)}, nil
}

func (v *tape) Make(out []float32) bool {
	for i := 0; i+1 < len(out) && v.at < len(v.x.Left); i += 2 {
		out[i] += v.x.Left[v.at] * v.level
		out[i+1] -= v.x.Left[v.at] * v.level
		v.at++
	}
	return v.at < len(v.x.Left)
}

func flat(frames int, level float32) *Sound {
	return &Sound{Rate: rate, Left: slices.Repeat([]float32{level}, frames)}
}

func strikes(slot, frame int, name string) Note {
	n := note(slot, float64(frame)/rate, 0, 1, name)
	n.Drum, n.Own = name, true
	return n
}

// hand gives a sample and waits until the helper has it, or says why not.
func hand(t *testing.T, l *Line, name string, s *Sound) error {
	t.Helper()
	done := make(chan error, 1)
	if err := l.Hand(name, s, func(err error) { done <- err }); err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("it does not say that it has it")
		return nil
	}
}

// A sample that is handed over is struck by its name, whatever the helper has by that name;
// the next by the name takes its place, and a note that sounds the one before goes on with it.
func TestASampleIsHandedOver(t *testing.T) {
	l, _ := talk(t, &tapes{})
	p := open(t, l)
	stereo := flat(1000, 0.5)
	stereo.Right = slices.Repeat([]float32{0.25}, 1000)
	stereo.Left[10] = float32(math.NaN())
	if err := hand(t, l, "thud", stereo); err != nil {
		t.Fatal(err)
	}
	p.Give([]Note{strikes(0, 100, "thud")}, 0.012)
	got := heard(t, p, 0, 480, 480, 0)
	if at, to := edges(got[0]); !slices.Equal(at, []int{100, 110, 111}) || to[0] != 0.5 || to[1] != 0 {
		t.Fatalf("it changes at %v to %v", at, to)
	}
	if err := hand(t, l, "thud", flat(100, 0.125)); err != nil {
		t.Fatal(err)
	}
	p.Give([]Note{strikes(1, 1000, "thud"), strikes(2, 1000, "nosuch")}, 1)
	got = heard(t, p, 480, 4800, 480, 0, 1, 2)
	if at, _ := edges(got[0]); !slices.Equal(at, []int{0, 620}) {
		t.Errorf("the note that sounded it changes at %v", at)
	}
	if at, to := edges(got[1]); !slices.Equal(at, []int{520, 620}) || to[0] != 0.125 {
		t.Errorf("the next changes at %v to %v", at, to)
	}
	if at, _ := edges(got[2]); len(at) != 0 {
		t.Errorf("one that is not there sounds at %v", at)
	}
	if wrong, _ := p.Said(); len(wrong) != 1 || wrong[0].Line != 7 || !strings.Contains(wrong[0].Text, "nosuch is not read yet") {
		t.Errorf("it says %v", wrong)
	}
	l.LetGo("thud")
	if err := hand(t, l, "other", flat(10, 1)); err != nil { // and so it is gone by now
		t.Fatal(err)
	}
	p.Give([]Note{strikes(3, 48500, "thud")}, 2)
	if at, _ := edges(heard(t, p, 47520, 4800, 480, 3)[0]); len(at) != 0 {
		t.Errorf("one that was let go sounds at %v", at)
	}
}

// There is a most of them, and of each; and voices that take none are given none.
func TestSamplesThatAreNotTaken(t *testing.T) {
	l, _ := talk(t, &tapes{})
	for what, s := range map[string]*Sound{
		"nothing": {Rate: rate}, "no rate": {Left: []float32{1}}, "one side longer": {Rate: rate, Left: []float32{1}, Right: []float32{1, 2}},
		"too long": flat(MostSample/4+1, 0),
	} {
		if err := hand(t, l, "a", s); err == nil {
			t.Errorf("%s: it is taken", what)
		}
	}
	var s shelf
	big := flat(MostSample/4, 0)
	for i, name := range []string{"a", "b", "c", "d", "a", "e"} {
		if err := s.put(name, big); (err != nil) != (name == "e") {
			t.Errorf("%d: %s: %v", i, name, err)
		}
	}
	if s.put("a", nil); s.put("e", big) != nil {
		t.Error("there is no room where one was let go")
	}
	none, _ := talk(t, &steps{})
	if err := none.Hand("a", flat(10, 1), func(error) { t.Error("it answers") }); err == nil {
		t.Error("voices that take none are handed one")
	}
	// a helper that ends has none of what was on its way
	done := make(chan error, 1)
	l.mu.Lock()
	l.handed = nil
	l.mu.Unlock()
	l.End(errors.New("over"))
	if err := l.Hand("a", flat(10, 1), func(err error) { done <- err }); err == nil {
		t.Error("one that is gone takes a sample")
	}
}
