package voicehelp

import (
	"errors"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// fxSteps is steps with effects whose sound is known to the frame.
type fxSteps struct{ steps }

func (s *fxSteps) Open(int) Voices { return s }

// Effect: times is the sound times by; delay the sound so many frames later; ramp
// is a sound that is not of what plays into it, but of how long it has been open.
func (s *fxSteps) Effect(ev lang.Event, after int64) (Effect, error) {
	switch ev.Voice {
	case "refused":
		return nil, errors.New("there is no effect called refused")
	case "panics":
		panic("as it is made")
	}
	f := &toy{name: ev.Voice, at: after, by: 1}
	f.Change(ev.Options)
	return f, nil
}

type toy struct {
	name   string
	by     float32
	frames int
	at     int64
	line   []float32
	sum    [2]float32
}

func (f *toy) Change(options []lang.Option) {
	for _, o := range options {
		switch o.Name {
		case "by":
			f.by = float32(o.Value)
		case "frames":
			f.frames = int(o.Value)
		case "panic":
			panic("as it is changed")
		}
	}
}

func (f *toy) Rings() float64 { return float64(f.frames) / rate }

func (f *toy) Process(x []float32) {
	if len(x) > 2*Block {
		panic("more than a block")
	}
	switch f.name {
	case "nan":
		x[0] = float32(math.NaN())
	case "delay":
		for len(f.line) < 2*f.frames {
			f.line = append(f.line, 0)
		}
		f.line = append(f.line, x...)
		f.line = f.line[copy(x, f.line):]
	case "cuts": // the first frame of each block it is given
		clear(x)
		x[0], x[1] = 1, -1
	case "sums": // all that has played into it
		for i := range x {
			f.sum[i%2] += x[i]
			x[i] = f.sum[i%2]
		}
	case "ramp":
		for i := 0; i < len(x); i += 2 {
			x[i], x[i+1] = float32(f.at), -float32(f.at)
			f.at++
		}
	}
	for i := range x {
		x[i] *= f.by
	}
}

// Change is a voice's: its level is so high from here on.
func (v *step) Change(options []lang.Option) {
	for _, o := range options {
		switch o.Name {
		case "level":
			v.high = float32(o.Value)
		case "panic":
			panic("as it is changed")
		}
	}
}

func effect(id, into int64, frame int, name string, options ...lang.Option) Note {
	return Note{Slot: -1, Event: lang.Event{At: float64(frame) / rate, Kind: lang.EventEffect, ID: id, Into: into, Voice: name, Line: 3, Options: options}}
}

func ends(id int64, frame int) Note {
	return Note{Slot: -1, Event: lang.Event{At: float64(frame) / rate, Kind: lang.EventEffectEnd, ID: id}}
}

func changes(id int64, frame int, options ...lang.Option) Note {
	return Note{Slot: -1, Event: lang.Event{At: float64(frame) / rate, Kind: lang.EventChange, ID: id, Options: options}}
}

func by(v float64) lang.Option     { return lang.Option{Name: "by", Value: v} }
func frames(v float64) lang.Option { return lang.Option{Name: "frames", Value: v} }

// into is a note of so many frames, that plays into an effect.
func into(effect, id int64, slot, frame, length int, level float64) Note {
	n := note(slot, float64(frame)/rate, float64(length)/rate, level, "step")
	n.Into, n.ID = effect, id
	return n
}

// Notes go through the effects they are in, on their frames, whatever the size of
// the blocks they are read in: one in another, each changed on its own frame, a
// part with one of its own of each, and what an effect holds back sounding on
// after its notes and after the code has ended it.
func TestNotesGoThroughTheirEffects(t *testing.T) {
	l, _ := talk(t, &fxSteps{})
	given := []Note{
		effect(1, 0, 0, "times", by(0.5)),
		effect(2, 1, 0, "delay", frames(1000)),
		into(1, 10, 0, 100, 1000, 0.5),   // 0.25 from 100 to 1100
		into(2, 11, 0, 2000, 500, 1),     // 0.5 from 3000 to 3500
		into(0, 12, 0, 5000, 10, 0.125),  // round them
		into(1, 13, 1, 100, 1000, 0.125), // another part's own
		ends(2, 2100),
		changes(1, 3100, by(0.25)), // both parts' own of it: 0.25 from 3100
		changes(13, 200, lang.Option{Name: "level", Value: 0.25}),
		changes(12, 5004, lang.Option{Name: "level", Value: 0.5}),
		into(1, 14, 1, 3000, 200, 1),
		ends(1, 3300),
	}
	slices.SortStableFunc(given, func(a, b Note) int { return int(math.Round((a.At - b.At) * rate)) })
	for _, block := range []int{64, 480, 4096, 9600} {
		p := open(t, l)
		for i, n := range given { // as they come, some at a time
			p.Give([]Note{n}, given[min(i+1, len(given)-1)].At)
		}
		p.Give(nil, 1)
		got := heard(t, p, 0, 9600, block, 0, 1)
		at, to := edges(got[0])
		if !slices.Equal(at, []int{100, 1100, 3000, 3100, 3500, 5000, 5004, 5010}) || !slices.Equal(to, []float32{0.25, 0, 0.5, 0.25, 0, 0.125, 0.5, 0}) {
			t.Errorf("blocks of %d: the first part changes at %v to %v", block, at, to)
		}
		at, to = edges(got[1])
		if !slices.Equal(at, []int{100, 200, 1100, 3000, 3100, 3200}) || !slices.Equal(to, []float32{0.0625, 0.125, 0, 0.5, 0.25, 0}) {
			t.Errorf("blocks of %d: the other changes at %v to %v", block, at, to)
		}
		if wrong, late := p.Said(); len(wrong) != 0 || late != 0 {
			t.Errorf("said %v, %d late", wrong, late)
		}
		if p.Rings(0, 9500) || p.Rings(1, 9500) {
			t.Error("what is over is said to ring")
		}
	}
}

// An effect is given its sound in the same blocks each time, whenever the helper gets
// to them and however much is read at once: a block ends at each 128th frame from the
// start, and where the effect is changed.
func TestAnEffectIsCutTheSameEachTime(t *testing.T) {
	l, _ := talk(t, &fxSteps{})
	want := []int{100, 1000}
	for f := Block; f < 24000; f += Block {
		want = append(want, f)
	}
	slices.Sort(want)
	for _, block := range []int{64, 100, 480, 1000, 4096} {
		p := open(t, l)
		p.Give([]Note{effect(1, 0, 0, "cuts"), into(1, 10, 0, 100, 30000, 1), changes(1, 1000, by(1))}, 0.02)
		for at := 0.1; at < 1.05; at += 0.09 { // the notes are given up to moments that are no block's end
			p.Give(nil, at)
		}
		var at []int
		for i, v := range heard(t, p, 0, 24000, block, 0)[0][:24000] {
			if v != 0 {
				at = append(at, i)
			}
		}
		if !slices.Equal(at, want) {
			t.Errorf("read %d frames at once: %d blocks and not %d: they begin at %v", block, len(at), len(want), at[:min(len(at), 20)])
		}
	}
}

// An effect that has ended is kept for as long as one in it is open: a note may play
// into that yet, whether it has been given by then or not.
func TestAnEffectIsKeptForTheOnesInIt(t *testing.T) {
	l, _ := talk(t, &fxSteps{})
	given := []Note{
		effect(1, 0, 0, "sums"),
		effect(2, 1, 0, "times"),
		effect(3, 2, 0, "times"),
		into(1, 10, 0, 100, 2, 0.25),
		ends(1, 200),
		ends(2, 300),
		into(3, 11, 0, 20000, 2, 0.25),
		ends(3, 20100),
	}
	var ways [2][]float32
	for way := range ways {
		p := open(t, l)
		if way == 0 {
			p.Give(given, 1)
			ways[way] = heard(t, p, 0, 24000, 480, 0)[0]
			continue
		}
		p.Give(given[:6], given[6].At)
		first := heard(t, p, 0, 14400, 480, 0)[0]
		p.Give(given[6:], 1)
		ways[way] = append(first, heard(t, p, 14400, 9600, 480, 0)[0]...)
	}
	if !slices.Equal(ways[0], ways[1]) {
		a, x := edges(ways[0])
		b, y := edges(ways[1])
		t.Errorf("given at once it changes at %v to %v, and in two pieces at %v to %v", a, x, b, y)
	}
}

// A part's own of an effect is made where the effect has got to, and as it has been
// changed; and it says how long it may be heard.
func TestAnEffectIsWhereItHasGotTo(t *testing.T) {
	l, _ := talk(t, &fxSteps{})
	p := open(t, l)
	p.Give([]Note{
		effect(1, 0, 100, "ramp", by(3)),
		changes(1, 500, by(2)),
		into(1, 0, 4, 1100, 10, 1), // 1000 frames after it opened, times 2
		effect(2, 0, 2000, "delay", frames(20000)),
		into(2, 0, 5, 2000, 1, 1),
		ends(2, 2001),
	}, 1)
	got := heard(t, p, 0, 9600, 480, 4, 5)
	if got[0][1099] != 0 || got[0][1100] != 2000 || got[0][1101] != 2002 || got[0][9000] != 2*8900 {
		t.Errorf("it is at %v, %v, %v and %v", got[0][1099], got[0][1100], got[0][1101], got[0][9000])
	}
	if !p.Rings(5, 9500) {
		t.Error("what is held back is not said to ring")
	}
	got = heard(t, p, 9600, 24000, 480, 5)
	if at, _ := edges(got[0]); !slices.Equal(at, []int{12400, 12401}) {
		t.Errorf("it is heard at %v", at)
	}
	if p.Rings(5, 33600) {
		t.Error("it rings on when all is over")
	}
}

// An effect that is not there, or fails, is left out: what is in it is heard, and
// that is said once with the line of the effect. Voices that have none say so.
func TestEffectsThatGoWrong(t *testing.T) {
	said := func(p *Player, want int) (text []string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); len(text) < want && time.Now().Before(end); time.Sleep(time.Millisecond) {
			wrong, _ := p.Said()
			for _, w := range wrong {
				if text = append(text, w.Text); w.Line != 3 && w.Line != 7 {
					t.Errorf("%q is on line %d", w.Text, w.Line)
				}
			}
		}
		slices.Sort(text)
		return text
	}
	l, _ := talk(t, &fxSteps{})
	p := open(t, l)
	var given []Note
	for i, name := range []string{"refused", "panics", "nan", "times"} {
		given = append(given, effect(int64(i+1), 0, 0, name), into(int64(i+1), 0, i, 100, 1000, 0.5), into(int64(i+1), 0, i, 2000, 100, 0.5))
	}
	given = append(given, into(99, 20, 4, 100, 1000, 0.5), // an effect there is none of
		changes(4, 500, lang.Option{Name: "panic"}), changes(20, 600, lang.Option{Name: "panic"}), changes(77, 600, by(2)))
	slices.SortStableFunc(given, func(a, b Note) int { return int(math.Round((a.At - b.At) * rate)) })
	p.Give(given, 1)
	got := heard(t, p, 0, 9600, 480, 0, 1, 2, 3, 4)
	for i, want := range [][]int{{100, 1100, 2000, 2100}, {100, 1100, 2000, 2100}, nil, {100, 1100, 2000, 2100}, {100, 600}} {
		at, _ := edges(got[i])
		if want != nil && !slices.Equal(at, want) {
			t.Errorf("part %d sounds at %v, want %v", i, at, want)
		}
		if i == 2 && (len(at) < 2 || !slices.Equal(at[len(at)-2:], []int{2000, 2100})) {
			t.Errorf("after an effect that gave no sound the next note is at %v", at)
		}
	}
	want := []string{"nan gave what is not sound", "panics failed as it was made: as it is made", "step failed as it was changed: as it is changed",
		"there is no effect called refused: what is in it", "times failed as it was changed: as it is changed"}
	text := said(p, len(want))
	for i, w := range want {
		if len(text) != len(want) || !strings.HasPrefix(text[i], w) {
			t.Fatalf("it says %q", text)
		}
	}

	// one in another, too deep, and voices that have none
	p = open(t, l)
	given = nil
	for i := range MostDeep + 5 {
		given = append(given, effect(int64(i+1), int64(i), 0, "times", by(1)))
	}
	p.Give(append(given, into(MostDeep+5, 0, 0, 100, 1000, 0.5), ends(MostDeep+3, 200)), 1)
	if at, to := edges(heard(t, p, 0, 4800, 480, 0)[0]); !slices.Equal(at, []int{100, 1100}) || to[0] != 0.5 {
		t.Errorf("in very many effects a note is at %v, %v", at, to)
	}
	if text := said(p, 1); len(text) != 1 || !strings.Contains(text[0], "more than 32 effects lie in each other") {
		t.Errorf("it says %q", text)
	}
	plain, _ := talk(t, &steps{})
	p = open(t, plain)
	p.Give([]Note{effect(1, 0, 0, "times", by(0.5)), into(1, 0, 0, 100, 1000, 0.5)}, 1)
	if at, to := edges(heard(t, p, 0, 4800, 480, 0)[0]); !slices.Equal(at, []int{100, 1100}) || to[0] != 0.5 {
		t.Errorf("without effects a note is at %v, %v", at, to)
	}
	if text := said(p, 1); len(text) != 1 || !strings.Contains(text[0], "times is not heard") {
		t.Errorf("it says %q", text)
	}
}

// sized is fxSteps of which only so many have room, and that take unlike times to make.
type sized struct {
	fxSteps
	most int64
}

func (s *sized) Open(int) Voices { return s }

func (s *sized) Holds(lang.Event) int64 { return 1 << 20 }

func (s *sized) Most() (int64, string) { return s.most << 20, "Use fewer" }

func (s *sized) Effect(ev lang.Event, after int64) (Effect, error) {
	time.Sleep(time.Duration(ev.ID*5%7) * time.Millisecond)
	return s.fxSteps.Effect(ev, after)
}

// Of more effects than there is room for, those that begin last are left out, the same each time, and the person is told; and
// there is room again when the others are over.
func TestRoomGoesByWhatBeginsFirst(t *testing.T) {
	const most, all = 5, 24
	l, _ := talk(t, &sized{most: most})
	for range 3 {
		p := open(t, l)
		var given []Note
		slots := make([]int, all)
		for i := range int64(all) {
			slots[i] = int(i)
			given = append(given, effect(i+1, 0, 0, "times", by(3)), into(i+1, 0, int(i), 100, 1000, 0.25))
		}
		for i := range int64(all) {
			given = append(given, ends(i+1, 1200))
		}
		given = append(given, effect(all+1, 0, 9600, "times", by(3)), into(all+1, 0, 0, 9600, 1000, 0.25))
		p.Give(given, 1)
		got := heard(t, p, 0, 14400, 480, slots...)
		for i := range got {
			want := []float32{0.25}
			if i < most {
				want[0] = 0.75
			}
			if i == 0 {
				want = append(want, 0.75) // the later one, for which there is room again
			}
			var levels []float32
			_, to := edges(got[i])
			for _, v := range to {
				if v != 0 {
					levels = append(levels, v)
				}
			}
			if !slices.Equal(levels, want) {
				t.Errorf("part %d is at %v, want %v", i, levels, want)
			}
		}
		p.Close()
	}
}

// staged is fxSteps with a last stage for each part: half the level, and what came before, once more.
type staged struct{ fxSteps }

func (s *staged) Open(int) Voices { return s }
func (s *staged) Part() Part      { return &half{} }

type half struct{ was [2]float32 }

func (h *half) Process(x []float32) {
	for i, v := range x {
		if v > 90 {
			panic("too loud")
		}
		x[i], h.was[i%2] = (v+h.was[i%2])/2, v
	}
}

// The last stage of a part comes after its effects, is the part's own, and is asked
// until nothing comes out. One that fails is made anew.
func TestAPartHasALastStage(t *testing.T) {
	l, _ := talk(t, &staged{})
	p := open(t, l)
	inside := note(0, 0.01, 0.01, 0.5, "step")
	inside.Into = 5
	p.Give([]Note{
		{Slot: -1, Event: lang.Event{Kind: lang.EventEffect, ID: 5, Voice: "times", Options: []lang.Option{{Name: "by", Value: 4}}}},
		inside, note(0, 0.01, 0.01, 1, "step"), note(1, 0.01, 0.01, 1, "step"),
		note(2, 0.01, 0.01, 99, "step"), note(2, 0.1, 0.01, 1, "step"),
	}, 1)
	x := heard(t, p, 0, 6000, 200, 0, 1, 2)
	for slot, high := range []float32{3, 1} { // half of 0.5 four times and 1, twice
		for i, want := range map[int]float32{479: 0, 480: high / 2, 481: high, 959: high, 960: high / 2, 961: 0} {
			if x[slot][i] != want {
				t.Errorf("slot %d is at %v on frame %d, want %v", slot, x[slot][i], i, want)
			}
		}
	}
	if x[2][700] != 0 || x[2][4900] != 1 {
		t.Errorf("a stage that failed: %v, and then %v", x[2][700], x[2][4900])
	}
	if wrong, _ := p.Said(); !slices.ContainsFunc(wrong, func(w Wrong) bool { return strings.Contains(w.Text, "too loud") }) {
		t.Errorf("said: %+v", wrong)
	}
}

// grows is sized whose effects hold what their option "mb" says, and that count how many of them are done with.
type grows struct {
	sized
	made, released atomic.Int64
}

func (g *grows) Open(int) Voices { return g }

func (g *grows) Holds(ev lang.Event) int64 {
	mb := 1.0
	for _, o := range ev.Options {
		if o.Name == "mb" {
			mb = o.Value
		}
	}
	return int64(mb) << 20
}

func (g *grows) Effect(ev lang.Event, after int64) (Effect, error) {
	fx, err := g.fxSteps.Effect(ev, after)
	g.made.Add(1)
	return &released{fx, g}, err
}

type released struct {
	Effect
	by *grows
}

func (r *released) Release() { r.by.released.Add(1) }

// An effect that is changed to hold more is counted anew, and stays as it was where there is no room for that; and each
// that was made is given back once, heard or not.
func TestAnEffectThatGrowsIsCounted(t *testing.T) {
	v := &grows{sized: sized{most: 4}}
	l, _ := talk(t, v)
	p := open(t, l)
	var given []Note
	for id := range int64(4) {
		given = append(given, effect(id+1, 0, 0, "times", by(3)))
	}
	mb := func(id int64, frame int, n float64) Note {
		return changes(id, frame, lang.Option{Name: "mb", Value: n}, by(2))
	}
	given = append(given,
		into(1, 11, 0, 0, 4800, 0.25), into(2, 12, 1, 0, 4800, 0.25), // 2 MB
		mb(1, 960, 2),                   // 3: there is room
		mb(2, 1920, 3),                  // 5: there is none
		into(3, 13, 2, 2880, 960, 0.25), // 4
		into(4, 14, 3, 2890, 960, 0.25), // 5: none
	)
	for id := range int64(4) {
		given = append(given, ends(id+1, 4900))
	}
	p.Give(given, 1)
	got := heard(t, p, 0, 9600, 480, 0, 1, 2, 3)
	for i, want := range [][]float32{{0.75, 0.5, 0}, {0.75, 0}, {0.75, 0}, {0.25, 0}} {
		var levels []float32
		_, to := edges(got[i])
		for k, x := range to {
			if x != 0 || k > 0 {
				levels = append(levels, x)
			}
		}
		if !slices.Equal(levels, want) {
			t.Errorf("part %d is at %v, want %v", i, levels, want)
		}
	}
	var wrong []Wrong
	for end := time.Now().Add(5 * time.Second); len(wrong) < 2 || v.released.Load() < 4; time.Sleep(time.Millisecond) {
		more, _ := p.Said()
		if wrong = append(wrong, more...); time.Now().After(end) {
			t.Fatalf("%d are given back, of %d; said %+v", v.released.Load(), v.made.Load(), wrong)
		}
	}
	if len(wrong) != 2 || !strings.Contains(wrong[0].Text, "stays as it was") {
		t.Errorf("said %+v", wrong)
	}
	if v.made.Load() != 4 || v.released.Load() != 4 {
		t.Errorf("%d were made, and %d given back", v.made.Load(), v.released.Load())
	}
}

// counts is steps whose voices count the frames they are asked for.
type counts struct {
	steps
	frames atomic.Int64
}

func (c *counts) Open(int) Voices { return c }

func (c *counts) Start(ev lang.Event) (Voice, error) {
	v, err := c.steps.Start(ev)
	return &counted{v, c}, err
}

type counted struct {
	Voice
	by *counts
}

func (c *counted) Make(x []float32) bool {
	c.by.frames.Add(int64(len(x) / 2))
	return c.Voice.Make(x)
}

// A helper that has been held up goes on from where susynth is: it does not make first what nobody hears any more, and
// notes whose moment is past are left out, and counted. What sounds goes on, and what comes is on its frame.
func TestALateHelperDoesNotWorkThroughThePast(t *testing.T) {
	v := &counts{}
	l, _ := talk(t, v)
	p := open(t, l)
	const at = 20 * rate // it is read there of a sudden: 20 seconds were lost
	given := []Note{note(0, 0, 60, 0.25, "step")}
	for i := range 100 {
		given = append(given, note(1, 1+float64(i)/10, 0.05, 0.5, "step"))
	}
	given = append(given, note(1, 20.5, 0.05, 0.5, "step"))
	p.Give(given, 30)
	heard(t, p, 0, 4800, 480, 0)
	was := v.frames.Load()
	into := [][]float32{make([]float32, 960), make([]float32, 960)}
	if !p.Render(at, 480, []int{0, 1}, into, 5*time.Second) {
		t.Fatal("it does not go on")
	}
	got := heard(t, p, at+480, rate-480, 480, 0, 1)
	if n := v.frames.Load() - was; n > 2*rate {
		t.Errorf("it made %d frames of the voices to give one second", n)
	}
	if from, to := edges(got[0]); len(to) > 1 || got[0][rate-481] != 0.25 {
		t.Errorf("what sounded does not go on: %v %v", from, to)
	}
	from, to := edges(got[1])
	if len(to) != 2 || from[0] != rate/2-480 || to[0] != 0.5 {
		t.Errorf("the note to come is at %v, %v", from, to)
	}
	late := 0
	for end := time.Now().Add(5 * time.Second); late == 0 && time.Now().Before(end); time.Sleep(time.Millisecond) {
		_, late = p.Said()
	}
	if late != 100 {
		t.Errorf("%d are said to be late", late)
	}
}

// skips is steps whose voices can be taken on.
type skips struct{ steps }

func (s *skips) Open(int) Voices { return s }

func (s *skips) Start(ev lang.Event) (Voice, error) {
	v, err := s.steps.Start(ev)
	return skipping{v.(*step)}, err
}

type skipping struct{ *step }

func (s skipping) Skip(frames int) bool {
	s.left -= frames
	return s.left > 0
}

// A note that sounds as the helper is held up ends when it would have, and not later by as long as that was.
func TestWhatSoundsEndsInTimeAfterAPause(t *testing.T) {
	l, _ := talk(t, &skips{})
	p := open(t, l)
	p.Give([]Note{note(0, 0, 3, 0.25, "step"), note(1, 0, 1, 0.5, "step")}, 10)
	heard(t, p, 0, 4800, 480, 0)
	into := [][]float32{make([]float32, 960)}
	if !p.Render(2*rate, 480, []int{0}, into, 5*time.Second) {
		t.Fatal("it does not go on")
	}
	got := heard(t, p, 2*rate+480, 2*rate-480, 480, 0, 1)
	at, to := edges(got[0])
	if len(at) != 2 || to[0] != 0.25 || to[1] != 0 || at[1] != rate-480 {
		t.Errorf("the long note is at %v from %v", to, at)
	}
	if _, to := edges(got[1]); len(to) != 0 {
		t.Errorf("the one that was over sounds: %v", to)
	}
}

// Whether a note is in an effect goes by their times: one that begins after the effect's end
// is played without it, and one before it goes through it, however the notes were given.
func TestANoteAfterTheEndOfItsEffect(t *testing.T) {
	l, _ := talk(t, &fxSteps{})
	given := []Note{
		effect(1, 0, 0, "times", by(0.5)),
		into(1, 10, 0, 100, 100, 0.5),
		into(1, 11, 0, 1990, 100, 0.5),
		ends(1, 2000),
		effect(2, 1, 2500, "times", by(0.5)), // opened in it too late
		into(1, 12, 0, 10000, 100, 0.5),
		into(2, 13, 0, 18000, 100, 0.5),
	}
	for _, pieces := range []int{1, 2, len(given)} {
		p := open(t, l)
		var got []float32
		for i := 0; i < len(given); i += len(given) / pieces {
			some := given[i:min(i+len(given)/pieces, len(given))]
			end, upTo := 24000, 48000
			if i+len(some) < len(given) {
				upTo = int(math.Round(given[i+len(some)].At * rate))
				end = upTo - upTo%480 - 1920 // what is certain to be made by then
			}
			if p.Give(some, float64(upTo)/rate); end > len(got) {
				got = append(got, heard(t, p, int64(len(got)), end-len(got), 480, 0)[0]...)
			}
		}
		at, to := edges(got)
		if !slices.Equal(at, []int{100, 200, 1990, 2090, 10000, 10100, 18000, 18100}) || !slices.Equal(to, []float32{0.25, 0, 0.25, 0, 0.5, 0, 0.25, 0}) {
			t.Errorf("given in %d: it changes at %v to %v", pieces, at, to)
		}
	}
}
