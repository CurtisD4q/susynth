package voicehost

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/kit/beside"
	"github.com/CurtisD4q/susynth/kit/lang"
)

const rate = 48000

var helper, liar string

func TestMain(m *testing.M) {
	if !beside.CanShare() {
		os.Exit(0)
	}
	dir, err := os.MkdirTemp("", "voicehost")
	if err != nil {
		panic(err)
	}
	helper = filepath.Join(dir, "helper")
	if b, err := exec.Command("go", "build", "-o", helper, "./testdata/helper").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building the helper: %v\n%s", err, b)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	liar = filepath.Join(dir, "liar")
	if b, err := exec.Command("go", "build", "-o", liar, "./testdata/liar").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building the other helper: %v\n%s", err, b)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type logs struct {
	sync.Mutex
	lines []string
}

func (l *logs) log(text string) {
	l.Lock()
	defer l.Unlock()
	l.lines = append(l.lines, text)
}

func (l *logs) String() string {
	l.Lock()
	defer l.Unlock()
	return strings.Join(l.lines, "\n")
}

func host(t *testing.T) (*Host, *logs) {
	t.Helper()
	l := &logs{}
	h := New(Config{Name: "the test module's voices", Program: func() (string, error) { return helper, nil }, Log: l.log, Hangs: 300 * time.Millisecond})
	t.Cleanup(h.Close)
	return h, l
}

func open(t *testing.T, h *Host) ahead.Source {
	t.Helper()
	s, err := h.Open(lang.Options{SampleRate: rate})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func note(part, voice string, at, length float64) lang.Event {
	return lang.Event{At: at, Kind: lang.EventNote, Part: part, Voice: voice, Pitch: 69, Length: length, Level: 1, Line: 3}
}

// hear renders a part's sound from a frame on in blocks of 480 frames, as it is
// heard, and gives the loudest of each, and how many blocks had none ready.
func hear(s ahead.Source, from int64, blocks int, part string) (peaks []float32, missed int, longest time.Duration) {
	into := [][]float32{make([]float32, 960)}
	for b := range blocks {
		began := time.Now()
		if s.Render(from+int64(480*b), 480, []string{part}, into, 0) {
			missed++
		}
		longest = max(longest, time.Since(began))
		var peak float32
		for _, x := range into[0] {
			peak = max(peak, x, -x)
		}
		peaks = append(peaks, peak)
		time.Sleep(10*time.Millisecond - time.Since(began))
	}
	return peaks, missed, longest
}

// The helper is started once for all the sets that play, says what it can sound,
// and makes the sound of each apart from the others. What it is asked for in one
// go, as for a file, is all there.
func TestTheSoundOfAHelpersVoices(t *testing.T) {
	h, l := host(t)
	a, b := open(t, h), open(t, h)
	voices, samples := a.(ahead.Named).Names()
	if !slices.Contains(voices, "bell") || !slices.Contains(samples, "thud") {
		t.Errorf("names: %v, %v", voices, samples)
	}
	for ev, want := range map[*lang.Event]bool{
		{Voice: "bell"}: true, {Voice: "nobody"}: false, {Voice: "bell", Drum: "nothing"}: false, {Voice: "x", Drum: "thud"}: true,
	} {
		if got := a.Sounds(*ev); got != want {
			t.Errorf("%+v: %v", *ev, got)
		}
	}
	into := [][]float32{make([]float32, 2*48000), make([]float32, 2*48000), make([]float32, 2*48000)}
	go func() { // it is waited for
		time.Sleep(50 * time.Millisecond)
		a.Give([]lang.Event{note("lead", "organ", 0.25, 0.5), {At: 0.5, Kind: lang.EventNote, Part: "kick", Drum: "thud", Level: 1}}, 1)
	}()
	if a.Render(0, 48000, []string{"kick", "nobody", "lead"}, into, 10*time.Second) {
		t.Fatal("it is not all there")
	}
	loud := func(x []float32, from, to float64) (peak float64) {
		for _, v := range x[2*int(from*rate) : 2*int(to*rate)] {
			peak = max(peak, math.Abs(float64(v)))
		}
		return peak
	}
	for _, c := range []struct {
		i        int
		from, to float64
		sounds   bool
	}{{0, 0, 0.5, false}, {0, 0.5, 0.6, true}, {0, 0.8, 1, false}, {1, 0, 1, false}, {2, 0, 0.25, false}, {2, 0.25, 0.75, true}, {2, 0.77, 1, false}} {
		if got := loud(into[c.i], c.from, c.to); got > 0.1 != c.sounds {
			t.Errorf("part %d from %g to %g is at %v", c.i, c.from, c.to, got)
		}
	}
	b.Give(nil, 1)
	if b.Render(0, 48000, []string{"lead"}, into[:1], 10*time.Second) || loud(into[0], 0, 1) != 0 {
		t.Error("a set with no notes sounds, or is waited for in vain")
	}
	if got := l.String(); got != "" {
		t.Errorf("said %q", got)
	}
}

// A part rings for as long as it sounds or has a note to come, and more parts
// can sound one after another than there are places for at once.
func TestPartsComeAndGo(t *testing.T) {
	h, _ := host(t)
	s := open(t, h)
	into := [][]float32{make([]float32, 9600)}
	for n := range 200 {
		part, at := fmt.Sprint("part", n), float64(n)/10
		s.Give([]lang.Event{note(part, "organ", at+0.01, 0.02)}, at+0.1)
		if !s.Rings(part) {
			t.Fatalf("%s has a note to come", part)
		}
		if s.Render(int64(n*4800), 4800, []string{part}, into, 10*time.Second) {
			t.Fatalf("%s is not there", part)
		}
		if peak := slices.Max(into[0]); peak < 0.5 {
			t.Fatalf("%s is at %v", part, peak)
		}
		if s.Rings(part) {
			t.Fatalf("%s rings when it is over", part)
		}
	}
	var many []lang.Event
	for n := range 70 {
		many = append(many, note(fmt.Sprint("many", n), "organ", 20.1, 1))
	}
	s.Give(many, 21)
	if said := s.Said(); len(said) != 1 || !strings.Contains(said[0].Text, "more than 64 parts") {
		t.Errorf("said %+v", said)
	}
}

// Whatever becomes of the helper, no block waits for it, and its parts are
// silent within a tenth of a second. It is started again, that is said with the
// reason, and the notes from then on are heard.
func TestAHelperThatIsGoneIsStartedAgain(t *testing.T) {
	for voice, why := range map[string]string{"dies": "it ended", "hangs": "made no sound in", "freezes": "made no sound in"} {
		h, l := host(t)
		s := open(t, h)
		notes := []lang.Event{note("a", "steady", 0, 9), note("b", voice, 0.5, 1)}
		for n := range 40 {
			notes = append(notes, note("a", "organ", 1+float64(n)/10, 0.05))
		}
		slices.SortStableFunc(notes, func(a, b lang.Event) int { return int(1000 * (a.At - b.At)) })
		s.Give(notes, 5)
		time.Sleep(300 * time.Millisecond) // it is a tenth of a second ahead by now
		before, missed, longest := hear(s, 0, 40, "a")
		if slices.Min(before) != 0.5 || missed != 0 {
			t.Errorf("%s: before it is gone it is at %v, %d blocks missed", voice, slices.Min(before), missed)
		}
		after, _, long := hear(s, 40*480, 300, "a")
		if longest = max(longest, long); longest > 60*time.Millisecond {
			t.Errorf("%s: a block took %v", voice, longest)
		}
		if quiet := slices.Index(after, 0); quiet < 0 || quiet > 25 {
			t.Errorf("%s: it is silent %d blocks on", voice, quiet)
		}
		if end := after[200:]; slices.Max(end) < 0.5 {
			t.Errorf("%s: what comes after is not heard: said %q", voice, l)
		}
		if slices.Index(after[200:], 0) < 0 {
			t.Errorf("%s: what was ringing before still is", voice)
		}
		if got := l.String(); strings.Count(got, "\n") != 0 || !strings.Contains(got, "the test module's voices stopped, and were started again") || !strings.Contains(got, why) {
			t.Errorf("%s: said %q", voice, got)
		}
	}
}

// One that ends again and again is left stopped, and that is said once. What it
// was to play is silent, and is not said to be late. When everything is stopped
// it is tried once more.
func TestOneThatEndsAgainAndAgainIsLeftStopped(t *testing.T) {
	h, l := host(t)
	s := open(t, h)
	var notes []lang.Event
	for n := range 100 {
		notes = append(notes, note("a", "dies", float64(n)/10, 0.1))
	}
	s.Give(notes, 10)
	hear(s, 0, 200, "a")
	if got := l.String(); strings.Count(got, "started again") != often-1 || strings.Count(got, "are left stopped") != 1 {
		t.Fatalf("said %q", got)
	}
	peaks, missed, _ := hear(s, 200*480, 20, "a")
	if slices.Max(peaks) != 0 || missed != 0 {
		t.Errorf("with no helper: at %v, %d missed", slices.Max(peaks), missed)
	}
	into := [][]float32{make([]float32, 960)}
	if !s.Render(220*480, 480, []string{"a"}, into, 50*time.Millisecond) {
		t.Error("a file has a hole that is not told of")
	}
	s.Restart()
	for until := time.Now().Add(5 * time.Second); h.now() == nil; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("it is not tried once more")
		}
	}
	s.Give([]lang.Event{note("a", "steady", 0, 1)}, 1)
	if s.Render(0, 480, []string{"a"}, into, 5*time.Second) || into[0][0] != 0.5 {
		t.Errorf("tried once more, it is at %v", into[0][0])
	}
}

// A file is told of a helper that ended as it was made, though another has
// taken its place: what was ringing is missing from it.
func TestAFileIsToldOfAHelperThatEnded(t *testing.T) {
	h, _ := host(t)
	s := open(t, h)
	s.Give([]lang.Event{note("a", "steady", 0, 9), note("a", "dies", 0.5, 1)}, 5)
	into := [][]float32{make([]float32, 960)}
	for b := range 400 {
		if s.Render(int64(b*480), 480, []string{"a"}, into, 5*time.Second) {
			if b < 30 || b > 51 {
				t.Errorf("told at block %d, and it ended at 50", b)
			}
			return
		}
		if into[0][0] != 0.5 {
			t.Fatalf("a hole at block %d that is not told of", b)
		}
	}
	t.Error("not told")
}

// Voices that have no program, or do not greet, are an error with the reason.
func TestVoicesThatDoNotStart(t *testing.T) {
	for want, program := range map[string]func() (string, error){
		"it has no program":        func() (string, error) { return "", errors.New("it has no program") },
		"the x module's voices do": func() (string, error) { return "/bin/true", nil },
	} {
		h := New(Config{Name: "the x module's voices", Program: program})
		if _, err := h.Open(lang.Options{SampleRate: rate}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v, want %q", err, want)
		}
	}
	h, _ := host(t)
	h.Close()
	if _, err := h.Open(lang.Options{SampleRate: rate}); err == nil {
		t.Error("opened after it was closed")
	}
}

// BenchmarkABlockOfEightParts is what a block of eight parts costs the thread
// that makes the sound: the voices are made elsewhere, and it copies them.
func BenchmarkABlockOfEightParts(b *testing.B) {
	h := New(Config{Name: "voices", Program: func() (string, error) { return helper, nil }})
	defer h.Close()
	s, err := h.Open(lang.Options{SampleRate: rate})
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	var parts []string
	var notes []lang.Event
	var into [][]float32
	for i := range 8 {
		parts = append(parts, fmt.Sprint(i))
		notes = append(notes, note(parts[i], "steady", 0, 1))
		into = append(into, make([]float32, 960))
	}
	s.Give(notes, 1e6)
	var spent time.Duration
	n := int64(0)
	b.ReportAllocs()
	for b.Loop() {
		s.Render(n*480, 480, parts, into, time.Second) // it is waited for: a block in 10 ms is none
		for !(s.(*source).player().Made() >= (n+2)*480) {
			time.Sleep(20 * time.Microsecond)
		}
		n++
		began := time.Now()
		s.Render(n*480, 480, parts, into, 0)
		spent += time.Since(began)
		n++
	}
	b.ReportMetric(float64(spent.Nanoseconds())/float64(n/2), "ns/block")
}

// A helper that marks its sound as another era's, however busily, is one that makes
// none: it is ended, and that is said. It cannot cut the memory short under
// susynth, which would end as it reads it.
func TestAHelperThatMarksAnotherEra(t *testing.T) {
	l := &logs{}
	h := New(Config{Name: "the test module's voices", Program: func() (string, error) { return liar, nil }, Log: l.log, Hangs: 200 * time.Millisecond})
	t.Cleanup(h.Close)
	s := open(t, h)
	s.Give([]lang.Event{note("a", "bell", 0, 5)}, 60)
	peaks, missed, _ := hear(s, 0, 150, "a")
	if missed == 0 || slices.Max(peaks) > 0 {
		t.Errorf("%d blocks were missed, and the loudest is %v", missed, slices.Max(peaks))
	}
	if said := l.String(); !strings.Contains(said, "they made no sound in 200ms") || strings.Contains(said, "cut short") {
		t.Errorf("said:\n%s", said)
	}
}

// Many notes given at once hold up nobody who renders meanwhile: they are written
// out for the helper with nothing held that a block needs.
func TestManyNotesDoNotHoldUpABlock(t *testing.T) {
	h, _ := host(t)
	s := open(t, h).(*source)
	notes := make([]lang.Event, 4000)
	for i := range notes {
		notes[i] = note(fmt.Sprint("p", i%20), "bell", 10+float64(i)/100, 0.1)
		for o := range 20 {
			notes[i].Options = append(notes[i].Options, lang.Option{Name: fmt.Sprint("option", o), Value: float64(o) / 3})
		}
	}
	s.Give(notes[:1], 1)
	// whoever gives, or says what went wrong, holds these; a block is made all the same
	s.turn.Lock()
	s.mu.Lock()
	done := make(chan bool)
	go func() {
		hear(s, 0, 3, "p1")
		s.Rings("p1")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a block waits for one who gives")
	}
	s.mu.Unlock()
	s.turn.Unlock()
	given := make(chan bool)
	go func() {
		for range 5 {
			s.Give(notes, 60)
		}
		close(given)
	}()
	for on := true; on; { // and with -race: what the two share is seen whole
		select {
		case <-given:
			on = false
		default:
			hear(s, 1440, 1, "p1")
		}
	}
	if !s.Rings("p19") || s.Rings("p20") {
		t.Error("the parts that have notes are not those that ring")
	}
}

// The effects that the code has open are open in a helper that is started again,
// as they were changed since; and what an effect rings on for is heard of a part
// that is over.
func TestTheEffectsOfTheCode(t *testing.T) {
	h, l := host(t)
	s := open(t, h)
	in := func(ev lang.Event, id int64) lang.Event { ev.Into = id; return ev }
	fx := func(id, in int64, name string, at float64, options ...lang.Option) lang.Event {
		return lang.Event{At: at, Kind: lang.EventEffect, Part: "a", Voice: name, ID: id, Into: in, Options: options, Line: 2}
	}
	change := func(id int64, at float64, by float64) lang.Event {
		return lang.Event{At: at, Kind: lang.EventChange, ID: id, Options: []lang.Option{{Name: "by", Value: by}}}
	}
	s.Give([]lang.Event{
		fx(1, 0, "times", 0, lang.Option{Name: "by", Value: 0.5}),
		fx(2, 1, "times", 0),
		fx(3, 0, "times", 0, lang.Option{Name: "by", Value: 0}),
		in(note("a", "steady", 0, 9), 2),
		{At: 0.1, Kind: lang.EventEffectEnd, ID: 3},
		change(2, 0.2, 0.5),
		note("b", "dies", 0.5, 1),
		in(note("a", "steady", 1.5, 9), 2),
		change(1, 2, 1),
	}, 5)
	time.Sleep(300 * time.Millisecond)
	peaks, _, _ := hear(s, 0, 250, "a")
	for block, want := range map[int]float32{10: 0.25, 30: 0.125, 100: 0, 170: 0.125, 230: 0.25} {
		if peaks[block] != want {
			t.Errorf("after %d blocks it is at %v, want %v", block, peaks[block], want)
		}
	}
	if got := l.String(); !strings.Contains(got, "started again") {
		t.Errorf("said %q", got)
	}
	if said := s.Said(); len(said) != 0 {
		t.Errorf("said %+v", said)
	}
	s.Restart()
	s.Give([]lang.Event{fx(4, 0, "echo", 0), in(note("c", "bell", 0.1, 0.05), 4), {At: 0.2, Kind: lang.EventEffectEnd, ID: 4}}, 3)
	time.Sleep(300 * time.Millisecond)
	peaks, _, _ = hear(s, 0, 60, "c")
	if peaks[12] < 0.1 || peaks[25] != 0 || peaks[37] < 0.05 || !s.Rings("c") {
		t.Errorf("an echo is at %v, %v, %v, and rings: %v", peaks[12], peaks[25], peaks[37], s.Rings("c"))
	}
}

// A held note keeps its part's place in the memory, however fast its sound is
// read: a file has the same sound each time it is made, and no part has another's.
func TestAFileIsTheSameEachTime(t *testing.T) {
	h, l := host(t)
	parts := []string{"held", "long"}
	notes := []lang.Event{note("held", "steady", 0, 0), note("long", "steady", 0.3, 0)}
	for i := range 80 {
		part := fmt.Sprint("short", i%40)
		if i < 40 {
			parts = append(parts, part)
		}
		notes = append(notes, note(part, "bell", 0.05*float64(i), 0.02))
	}
	slices.SortStableFunc(notes, func(a, b lang.Event) int { return cmp.Compare(a.At, b.At) })
	var first [][]float32
	for turn := range 6 {
		s := open(t, h)
		asked := make(chan int)
		go func() { // each block's notes as it is asked for, as a language that is no quicker gives them
			rest := notes
			for b := range asked {
				upTo := float64(480*(b+1)) / rate
				n := 0
				for n < len(rest) && rest[n].At < upTo {
					n++
				}
				s.Give(slices.Clone(rest[:n]), upTo)
				rest = rest[n:]
			}
		}()
		all := make([][]float32, len(parts))
		into := make([][]float32, len(parts))
		for i := range into {
			into[i] = make([]float32, 960)
		}
		for b := range 420 {
			asked <- b
			if s.Render(int64(480*b), 480, parts, into, 10*time.Second) {
				t.Fatalf("block %d is not there: %s", b, l)
			}
			for i := range parts {
				all[i] = append(all[i], into[i]...)
			}
		}
		close(asked)
		s.Close()
		if i := slices.IndexFunc(all[0], func(x float32) bool { return x != 0.5 }); i >= 0 {
			t.Fatalf("turn %d: the held note is at %v at frame %d", turn, all[0][i], i/2)
		}
		if first == nil {
			first = all
			continue
		}
		for i := range all {
			if !slices.Equal(all[i], first[i]) {
				t.Fatalf("turn %d: part %s is not as it was", turn, parts[i])
			}
		}
	}
}

// Nor does a part lose its place as it is heard live, where the helper is late:
// neither one that sounds, nor one whose note it has not begun.
func TestALateHelperKeepsThePartsPlaces(t *testing.T) {
	h, _ := host(t)
	s := open(t, h).(*source)
	s.Give([]lang.Event{note("held", "steady", 0, 0), note("later", "steady", 1, 0)}, 2)
	hear(s, 0, 20, "held")
	into := [][]float32{make([]float32, 960), make([]float32, 960)}
	far := int64(3 * rate) // past all that has been made
	s.Render(far, 480, []string{"held", "later"}, into, 0)
	if !s.Rings("held") || !s.Rings("later") || s.Rings("nobody") {
		t.Errorf("held rings: %v, later: %v, nobody: %v", s.Rings("held"), s.Rings("later"), s.Rings("nobody"))
	}
	s.Give([]lang.Event{note("new", "bell", 3.2, 0.1)}, 4)
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, b, c := s.slots["held"], s.slots["later"], s.slots["new"]; len(s.slots) != 3 || a == b || b == c || a == c {
		t.Errorf("their places: %v", s.slots)
	}
}

// A part that is silent for a while, in an effect that goes on, has the same effect
// when it is heard again: parts that come meanwhile are given places that nobody
// has. So its sound is the same however few notes are given at a time.
func TestAPartKeepsItsEffects(t *testing.T) {
	h, l := host(t)
	parts := []string{"far"}
	notes := []lang.Event{{Kind: lang.EventEffect, Part: "far", Voice: "echo", ID: 1}}
	for i := range 4 {
		n := note("far", "bell", 0.1+3.3*float64(i), 0.05)
		n.Into = 1
		notes = append(notes, n)
	}
	for i := range 40 {
		p := fmt.Sprint("p", i)
		parts = append(parts, p)
		notes = append(notes, note(p, "bell", 0.28*float64(i), 0.02))
	}
	slices.SortStableFunc(notes, func(a, b lang.Event) int { return cmp.Compare(a.At, b.At) })
	var first []float32 // with all the notes given at once
	for turn := range 3 {
		s := open(t, h)
		if turn == 0 {
			s.Give(slices.Clone(notes), 13)
		}
		rest := notes
		var all []float32
		into := make([][]float32, len(parts))
		for i := range into {
			into[i] = make([]float32, 960)
		}
		for b := range 1150 {
			if turn > 0 {
				upTo := float64(480*(b+1)+200) / rate
				n := 0
				for n < len(rest) && rest[n].At < upTo {
					n++
				}
				s.Give(slices.Clone(rest[:n]), upTo)
				rest = rest[n:]
			}
			if s.Render(int64(480*b), 480, parts, into, 10*time.Second) {
				t.Fatal(b, l)
			}
			all = append(all, into[0]...)
		}
		s.Close()
		if first == nil {
			first = all
			continue
		}
		if i := slices.IndexFunc(all, func(x float32) bool { return x != 0 }); i < 0 {
			t.Fatal("nothing is heard")
		}
		for i := range all {
			if all[i] != first[i] {
				t.Fatalf("turn %d: it is %v and not %v at frame %d", turn, all[i], first[i], i/2)
			}
		}
	}
}
