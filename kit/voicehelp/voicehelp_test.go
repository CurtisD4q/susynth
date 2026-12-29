package voicehelp

import (
	"errors"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/beside"
	"github.com/CurtisD4q/susynth/kit/lang"
)

const rate = 48000

// steps is a source whose notes are steps: as high as their level, for as long
// as they are held. Some fail, each in its way.
type steps struct {
	prepared atomic.Int32
	hang     chan struct{} // a note "hangs" waits for it
}

func (*steps) Names() Names {
	return Names{Voices: []string{"step", "panics", "nan", "refuses", "hangs"}, Samples: []string{"thud"}}
}
func (s *steps) Open(int) Voices    { return s }
func (s *steps) Prepare(lang.Event) { s.prepared.Add(1) }

type step struct {
	name string
	left int
	high float32
	s    *steps
}

func (s *steps) Start(ev lang.Event) (Voice, error) {
	if ev.Voice == "refuses" {
		return nil, errors.New("this one refuses\tto play\n")
	}
	return &step{ev.Voice, int(math.Round(ev.Length * rate)), float32(ev.Level), s}, nil
}

func (v *step) Make(out []float32) bool {
	switch v.name {
	case "panics":
		panic("as it is asked")
	case "nan":
		out[0] = float32(math.NaN())
	case "hangs":
		<-v.s.hang
	}
	for i := 0; i+1 < len(out) && v.left > 0; i += 2 {
		out[i] += v.high
		out[i+1] -= v.high
		v.left--
	}
	return v.left > 0
}

// talk is a Line to a helper that serves src in this program.
func talk(t *testing.T, src Source) (*Line, *said) {
	t.Helper()
	if !beside.CanShare() {
		t.Skip("no memory to share here")
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() {
		err := Serve(src, inR, outW)
		inR.CloseWithError(io.EOF)
		outW.CloseWithError(err)
	}()
	s := &said{}
	l, err := Talk(inW, outR, func() { outR.CloseWithError(io.EOF) }, 5*time.Second, s.say)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.End(errors.New("the test is over")) })
	return l, s
}

type said struct {
	sync.Mutex
	lines []string
}

func (s *said) say(text string) {
	s.Lock()
	defer s.Unlock()
	s.lines = append(s.lines, text)
}

func open(t *testing.T, l *Line) *Player {
	t.Helper()
	p, err := l.Open(rate)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func note(slot int, at, length, level float64, voice string) Note {
	return Note{Slot: slot, Event: lang.Event{At: at, Kind: lang.EventNote, Voice: voice, Length: length, Level: level, Line: 7}}
}

// heard is the left side of each slot from a frame on, read in blocks.
func heard(t *testing.T, p *Player, from int64, frames, block int, slots ...int) [][]float32 {
	t.Helper()
	out := make([][]float32, len(slots))
	into := make([][]float32, len(slots))
	for i := range into {
		into[i] = make([]float32, 2*block)
	}
	for at := 0; at < frames; at += block {
		if !p.Render(from+int64(at), block, slots, into, 5*time.Second) {
			t.Fatalf("nothing is made at %d", from+int64(at))
		}
		for i, x := range into {
			for f := range block {
				if x[2*f] != -x[2*f+1] {
					t.Fatalf("the sides are %v and %v", x[2*f], x[2*f+1])
				}
				out[i] = append(out[i], x[2*f])
			}
		}
	}
	return out
}

// edges are the frames a sound changes at, and what to.
func edges(x []float32) (at []int, to []float32) {
	was := float32(0)
	for i, v := range x {
		if v != was {
			at, to, was = append(at, i), append(to, v), v
		}
	}
	return at, to
}

// Every note's sound is in its part's slot, from its own frame for as long as it
// lasts, whatever the size of the blocks it is read in, past the end of the ring
// and past the voices of other parts.
func TestEveryNoteIsOnItsFrame(t *testing.T) {
	src := &steps{}
	l, _ := talk(t, src)
	if n := l.Names(); len(n.Voices) != 5 || !slices.Equal(n.Samples, []string{"thud"}) {
		t.Errorf("names: %+v", n)
	}
	for _, block := range []int{64, 480, 4096, 9600, 24000} {
		p := open(t, l)
		notes := []Note{note(3, 0, 0.5, 0.5, "step"), note(0, 0.0101, 0.001, 0.25, "step"), note(3, 0.25, 0.5, 0.125, "step"),
			{Slot: 0, Event: lang.Event{At: 1.5, Kind: lang.EventNote, Drum: "thud", Length: 0.1, Level: 1}}}
		if err := p.Give(notes[:3], 1); err != nil {
			t.Fatal(err)
		}
		p.Give(notes[3:], 3)
		got := heard(t, p, 0, 96000, block, 0, -1, 3)
		at, to := edges(got[0])
		if !slices.Equal(at, []int{485, 533, 72000, 76800}) || !slices.Equal(to, []float32{0.25, 0, 1, 0}) {
			t.Errorf("blocks of %d: the first part changes at %v to %v", block, at, to)
		}
		if at, _ := edges(got[1]); len(at) != 0 {
			t.Errorf("no slot sounds at %v", at)
		}
		at, to = edges(got[2])
		if !slices.Equal(at, []int{0, 12000, 24000, 36000}) || !slices.Equal(to, []float32{0.5, 0.625, 0.125, 0}) {
			t.Errorf("blocks of %d: the other part changes at %v to %v", block, at, to)
		}
		if p.Rings(3, 96000) || p.Rings(3, 36480) || !p.Rings(3, 35000) || p.Rings(9, 0) {
			t.Errorf("blocks of %d: what rings is not right", block)
		}
		if wrong, late := p.Said(); len(wrong) != 0 || late != 0 {
			t.Errorf("said %v, %d late", wrong, late)
		}
		if _, err := os.Stat(p.reg.Path); !os.IsNotExist(err) {
			t.Errorf("the memory's file is left: %v", err)
		}
	}
	if src.prepared.Load() == 0 {
		t.Error("the voices were not told of the notes to come")
	}
}

// It makes no more than all the notes are given for, nor than a tenth of a
// second past what is read; and who does not wait is given silence at once.
func TestItIsMadeATenthOfASecondAhead(t *testing.T) {
	l, _ := talk(t, &steps{})
	p := open(t, l)
	into := [][]float32{make([]float32, 960)}
	began := time.Now()
	if p.Render(0, 480, []int{0}, into, 0) || time.Since(began) > 100*time.Millisecond {
		t.Errorf("there is sound before a note is given, or it was waited for: %v", time.Since(began))
	}
	p.Give([]Note{note(0, 0, 9, 0.5, "step")}, 0.05)
	until := func(want int64) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); p.ready() != want; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("made up to %d, want %d", p.ready(), want)
			}
		}
		time.Sleep(30 * time.Millisecond)
		if got := p.ready(); got != want {
			t.Fatalf("made up to %d, want %d and no more", got, want)
		}
	}
	until(2400) // as far as the notes are given
	p.Give(nil, 9)
	until(4800) // a tenth of a second
	if _, wants := p.Progress(); wants {
		t.Error("it is to make more, and has all it may")
	}
	if !p.Render(0, 480, []int{0}, into, 0) || into[0][0] != 0.5 {
		t.Errorf("what is made is not there: %v", into[0][0])
	}
	until(5280)
}

// A restart forgets every note and every sound, and the clock goes on from
// where it is said to. Nothing of before is heard after it.
func TestARestart(t *testing.T) {
	l, _ := talk(t, &steps{})
	p := open(t, l)
	for n := range 50 {
		frame := int64(1000 * n)
		p.Give([]Note{note(0, float64(frame)/rate, 9, 0.5, "step"), note(1, float64(frame)/rate+0.05, 9, 0.5, "step")}, float64(frame)/rate+1)
		heard(t, p, frame, 480*(n%5), 480, 0, 1)
		p.Restart(frame + 1000)
		p.Give([]Note{note(1, float64(frame+1240)/rate, 0.005, 0.25, "step")}, float64(frame+1000)/rate+1)
		got := heard(t, p, frame+1000, 960, 480, 0, 1)
		if at, _ := edges(got[0]); len(at) != 0 {
			t.Fatalf("restart %d: what was forgotten is heard at %v", n, at)
		}
		if at, to := edges(got[1]); !slices.Equal(at, []int{240, 480}) || to[0] != 0.25 {
			t.Fatalf("restart %d: the new note is at %v, %v", n, at, to)
		}
		p.Restart(frame + 1000)
	}
}

// A note that is a little late starts at once; one that is later is left out,
// and counted. One that cannot be sounded, or fails, is silent, and said once
// with its line: the others play on.
func TestNotesThatGoWrong(t *testing.T) {
	l, _ := talk(t, &steps{})
	p := open(t, l)
	p.Give([]Note{note(0, 0, 9, 0.5, "step")}, 0.1) // all of it is made
	heard(t, p, 0, 480, 480, 0)
	for end := time.Now().Add(5 * time.Second); p.ready() < 4800 && time.Now().Before(end); time.Sleep(time.Millisecond) {
	}
	p.Give([]Note{note(1, 0.06, 0.01, 0.5, "step"), note(1, 0.02, 0.01, 0.5, "step")}, 0.3)
	got := heard(t, p, 480, 9600, 480, 0, 1)
	if at, _ := edges(got[1]); !slices.Equal(at, []int{4320, 4800}) {
		t.Errorf("the note that was 40 ms late sounds at %v", at)
	}
	var bad []Note
	for _, v := range []string{"panics", "nan", "refuses", "refuses", "nobody"} {
		bad = append(bad, note(2, 0.5, 0.1, 0.5, v))
	}
	p.Give(bad[:4], 2)
	got = heard(t, p, 10080, 24000, 480, 0, 2)
	if at, _ := edges(got[0]); !slices.Equal(at, []int{0}) {
		t.Errorf("the note beside them changes at %v", at)
	}
	if at, _ := edges(got[1]); len(at) != 0 {
		t.Errorf("a note that failed is heard at %v", at)
	}
	var wrong []Wrong
	late := 0
	for end := time.Now().Add(5 * time.Second); len(wrong) < 3 && time.Now().Before(end); time.Sleep(time.Millisecond) {
		w, n := p.Said()
		wrong, late = append(wrong, w...), late+n
	}
	var text []string
	for _, w := range wrong {
		if text = append(text, w.Text); w.Line != 7 {
			t.Errorf("%q is on line %d", w.Text, w.Line)
		}
	}
	slices.Sort(text)
	if want := []string{"nan gave what is not sound", "panics failed as it sounded: as it is asked", "this one refuses to play"}; !slices.Equal(text, want) || late != 1 {
		t.Errorf("said %q, %d late", text, late)
	}
}

// What a later susynth sends is no mistake: an event of a kind that is not known
// is passed over, however late, and a field that is not known is left alone. The
// notes beside them play on their frames, and nothing is said.
func TestWhatIsToComeIsPassedOver(t *testing.T) {
	l, _ := talk(t, &steps{})
	p := open(t, l)
	p.Restart(9600) // so that a time can be past
	p.l.send("notes", p.id, `{"up_to":1,"more":{"a":[1]},"notes":[`+
		`{"slot":0,"at":0.2,"kind":"weather","of":7,"voice":"rain","options":[{"name":"mix","value":0.4}],"part":"a","line":2},`+
		`{"slot":0,"at":0.25,"kind":"note","under":7,"voice":"step","level":0.5,"length":0.01,"shape":"round"},`+
		`{"slot":0,"at":0,"kind":"wind","of":8,"options":[{"name":"amp","value":0},{"name":"amp_slide","value":2}]},`+
		`{"slot":0,"at":0.3,"kind":"weather-end","of":7}]}`)
	at, to := edges(heard(t, p, 9600, 24000, 480, 0)[0])
	if !slices.Equal(at, []int{2400, 2880}) || !slices.Equal(to, []float32{0.5, 0}) {
		t.Errorf("the note changes at %v to %v", at, to)
	}
	if err := l.Err(); err != nil {
		t.Errorf("the helper was ended: %v", err)
	}
	if wrong, late := p.Said(); len(wrong) != 0 || late != 0 {
		t.Errorf("said %v, %d late", wrong, late)
	}
}

// A voice that hangs holds nothing up at susynth's end, which can tell. When the
// helper is ended whoever waits stops waiting.
func TestAVoiceThatHangs(t *testing.T) {
	src := &steps{hang: make(chan struct{})}
	defer close(src.hang)
	l, _ := talk(t, src)
	p := open(t, l)
	p.Give([]Note{note(0, 0.05, 1, 0.5, "hangs")}, 1)
	into := [][]float32{make([]float32, 960)}
	for i := range 20 {
		began := time.Now()
		p.Render(int64(480*i), 480, []int{0}, into, 0)
		if took := time.Since(began); took > 100*time.Millisecond {
			t.Errorf("a block took %v", took)
		}
		time.Sleep(10 * time.Millisecond)
	}
	count, wants := p.Progress()
	time.Sleep(50 * time.Millisecond)
	if again, _ := p.Progress(); !wants || again != count {
		t.Errorf("it is not told that it hangs: %v, %d then %d", wants, count, again)
	}
	done := make(chan bool)
	go func() { done <- p.Render(9600, 480, []int{0}, into, time.Minute) }()
	time.Sleep(20 * time.Millisecond)
	l.End(errors.New("it hangs"))
	select {
	case made := <-done:
		if made {
			t.Error("sound of a helper that is gone")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it waits for a helper that is gone")
	}
	if err := l.Err(); !errors.Is(err, ErrGone) || !strings.Contains(err.Error(), "it hangs") {
		t.Errorf("why: %v", err)
	}
	if _, err := l.Open(rate); !errors.Is(err, ErrGone) {
		t.Errorf("a player of a helper that is gone: %v", err)
	}
}

// A helper that does not say what it should is ended, and why is told.
func TestAHelperThatSpeaksOtherwise(t *testing.T) {
	for wrote, want := range map[string]string{
		"hello susynth-fx 1\n":               "it greets with",
		"":                                   "it ended",
		"hello susynth-voices 1\nnames\t{\n": "is not read",
		"hello susynth-voices 1\nnames\t{\"voices\":[\"a\\nb\"]}\n": "not a word",
		"hello susynth-voices 1\nopened\t4\n":                       "of nothing",
		"hello susynth-voices 1\nwhat\n":                            "none of susynth-voices's",
	} {
		_, in := io.Pipe()
		go func() { _, _ = io.Copy(io.Discard, strings.NewReader("")) }()
		_, err := Talk(in, strings.NewReader(wrote), func() {}, time.Second, nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", wrote, err, want)
		}
	}
}

// Serve takes no line that is not the protocol's.
func FuzzServe(f *testing.F) {
	f.Add("names\nopen\t1\t48000\t/nowhere\nnotes\t1\t{\"up_to\":1}\nrestart\t1\t1\t0\nclose\t1\n")
	f.Add("notes\t9\t{\nrestart\t1\n")
	f.Fuzz(func(t *testing.T, lines string) {
		if strings.Contains(lines, "open") && !strings.Contains(lines, "/nowhere") {
			t.Skip() // it opens the file it is told to
		}
		_ = Serve(&steps{}, strings.NewReader(lines), io.Discard)
	})
}

// ramps are notes that say where they are: each frame is its number, in thousands. A "stiff" one cannot be begun part-way.
type ramps struct{}

type ramp struct{ at, end int }

type stiff struct{ r *ramp }

func (ramps) Names() Names    { return Names{Voices: []string{"ramp", "stiff"}} }
func (ramps) Open(int) Voices { return ramps{} }
func (ramps) Start(ev lang.Event) (Voice, error) {
	r := &ramp{end: int(math.Round(ev.Length * rate))}
	if ev.Voice == "stiff" {
		return stiff{r}, nil
	}
	return r, nil
}

func (r *ramp) Skip(frames int) bool { r.at += frames; return r.at < r.end }
func (r *ramp) Make(out []float32) bool {
	for i := 0; i+1 < len(out) && r.at < r.end; i += 2 {
		out[i], out[i+1] = float32(r.at)/1000, -float32(r.at)/1000
		r.at++
	}
	return r.at < r.end
}
func (s stiff) Make(out []float32) bool { return s.r.Make(out) }

// Where the helper is held up as a long note begins, the note is heard from where it would be by then, and ends when it
// would. One that is nearly over, or is short, is left out and counted, as is one that cannot be begun part-way.
func TestALongNoteThatBeganInAGap(t *testing.T) {
	l, _ := talk(t, ramps{})
	p := open(t, l)
	p.Give([]Note{
		note(0, 1, 6, 1, "ramp"),     // four seconds of it to come
		note(1, 1, 2.3, 1, "ramp"),   // less than has passed
		note(2, 2.8, 0.6, 1, "ramp"), // short
		note(3, 1, 6, 1, "stiff"),
		note(4, 3.07, 0.2, 1, "ramp"), // no more than a little late
	}, 9)
	at := int64(3 * rate)
	into := make([][]float32, 5)
	for i := range into {
		into[i] = make([]float32, 960)
	}
	slots := []int{0, 1, 2, 3, 4}
	p.Render(at, 480, slots, into, 0) // the helper is at 0, or not much after it
	for end := time.Now().Add(5 * time.Second); p.ready() < at+480 && time.Now().Before(end); time.Sleep(time.Millisecond) {
	}
	if !p.Rings(0, at) || !p.Rings(4, at) || p.Rings(1, at+48000) || p.Rings(2, at+48000) || p.Rings(3, at+48000) {
		t.Errorf("rings: %v, %v, %v, %v, %v", p.Rings(0, at), p.Rings(1, at), p.Rings(2, at), p.Rings(3, at), p.Rings(4, at))
	}
	got := heard(t, p, at, 5*rate, 480, slots...)
	first := slices.IndexFunc(got[0], func(v float32) bool { return v != 0 })
	if first < 0 || first > rate/2 {
		t.Fatalf("the long note is heard from %d", first)
	}
	for i, v := range got[0] {
		want := float32(0)
		if n := 2*rate + i; i >= first && n < 6*rate {
			want = float32(n) / 1000
		}
		if v != want {
			t.Fatalf("frame %d of the long note is %v, want %v", i, v, want)
		}
	}
	for i := 1; i < 4; i++ {
		if n := slices.IndexFunc(got[i], func(v float32) bool { return v != 0 }); n >= 0 {
			t.Errorf("note %d is heard at %d", i, n)
		}
	}
	if !slices.Contains(got[4], 9) {
		t.Error("the note that was a little late is not heard whole")
	}
	late := 0
	for end := time.Now().Add(5 * time.Second); late < 3 && time.Now().Before(end); time.Sleep(time.Millisecond) {
		_, n := p.Said()
		late += n
	}
	if late != 3 {
		t.Errorf("%d are late", late)
	}
}

// The numbers of players and samples are below 1<<32, and none is used twice: a helper that
// has had them all is ended, and another counts from 1.
func TestTheNumbersEnd(t *testing.T) {
	l, _ := talk(t, &steps{})
	l.mu.Lock()
	l.last = math.MaxUint32 - 1
	l.mu.Unlock()
	if p := open(t, l); p.id != "4294967295" {
		t.Errorf("the last is %s", p.id)
	}
	if _, err := l.Open(rate); !errors.Is(err, ErrGone) || l.Err() == nil {
		t.Errorf("one more: %v, and the helper is ended for %v", err, l.Err())
	}
}
