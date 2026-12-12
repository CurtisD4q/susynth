package live

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/engine"
)

// clock renders and steps Ruby in 10 ms blocks until seconds of audio exist.
func clock(e *engine.Engine, s *Seq, seconds float64) {
	for e.Now() < seconds {
		e.Render(engine.SampleRate / 100)
		s.tick()
	}
}

// heard lists the notes the engine has started, as "seconds track sound".
func heard(e *engine.Engine) []string {
	r := e.Roll(1000, 0)
	var out []string
	for _, n := range r.Notes {
		if n.At > r.Now {
			continue
		}
		w := n.Drum
		if w == "" {
			w = fmt.Sprint(n.Note)
		}
		out = append(out, fmt.Sprintf("%.2f %s %s", float64(n.At)/engine.SampleRate, n.Name, w))
	}
	sort.Strings(out)
	return out
}

func TestChangeIsHeardOnTheNextBeat(t *testing.T) {
	v := vm(t)
	e := engine.New()
	s := New(v, e)
	s.Run("use_bpm 60\nlive_loop :a do\n  sample :bd_haus\n  sleep 1\nend\n", 0)
	clock(e, s, 1.3)
	s.Run("use_bpm 60\nlive_loop :a do\n  sample :drum_snare_hard\n  sleep 1\nend\n", 2)
	clock(e, s, 3.5)
	got := strings.Join(heard(e), "\n")
	// Ruby had already sent the note at 1.5 s or so; the next beat is 2 s.
	for _, w := range []string{"1.15 a @sp.bd_haus", "2.15 a @sp.drum_snare_hard", "3.15 a @sp.drum_snare_hard"} { // the first run started at 0.15
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in\n%s", w, got)
		}
	}
	if strings.Contains(got, "2.15 a @sp.bd_haus") {
		t.Errorf("the old loop played on the beat it handed over:\n%s", got)
	}
	var ran *Note
	for _, n := range s.Notes() {
		if n.Kind == "ran" && n.First == 2 {
			n := n
			ran = &n
		}
		if n.Kind == "err" {
			t.Error(n.Text)
		}
	}
	if ran == nil || ran.When != OnBeat {
		t.Errorf("ran note %+v", ran)
	}
}

func TestMixInKeepsTheOldSetAndMutesTheNew(t *testing.T) {
	v := vm(t)
	e := engine.New()
	s := New(v, e)
	s.Run("use_bpm 120\nlive_loop :drums do\n  sample :bd_haus\n  sleep 1\nend\n", 0)
	clock(e, s, 0.7)
	if _, err := s.MixIn("use_bpm 120\nlive_loop :drums do\n  sample :drum_snare_hard\n  sleep 1\nend\nlive_loop :hats do\n  sample :drum_cymbal_closed\n  sleep 0.5\nend\n"); err != nil {
		t.Fatal(err)
	}
	clock(e, s, 3)
	tv := e.Snapshot().Tracks
	byName := map[string]engine.TrackView{}
	for _, tr := range tv {
		byName[tr.Name] = tr
	}
	if !byName["old/drums"].Old || byName["old/drums"].Mute || !byName["drums"].Mute || !byName["hats"].Mute {
		t.Fatalf("tracks %+v", tv)
	}
	got := strings.Join(heard(e), "\n")
	// the new set starts on the next bar, 2 s at 120 bpm
	// (the first run started at 0.15, and the bars count from there)
	if !strings.Contains(got, "2.15 drums @sp.drum_snare_hard") || !strings.Contains(got, "2.15 old/drums @sp.bd_haus") || strings.Contains(got, "1.65 drums @sp.drum_snare_hard") {
		t.Errorf("notes:\n%s", got)
	}
	s.StopOld()
	clock(e, s, 6.5)
	for _, n := range heard(e) {
		if strings.Contains(n, "old/") && n > "3.20" {
			t.Errorf("the old set played after it was stopped: %s", n)
		}
	}
	for _, tr := range e.Snapshot().Tracks {
		if tr.Old {
			t.Errorf("old track left after StopOld: %+v", tr)
		}
	}
}

// Running the code again and again does not leave the loops it replaced
// behind: their fibers end, and Ruby's memory stops growing. Each run
// used to keep every earlier version of each loop, a fiber and its stack
// each; Ruby's memory grew by megabytes a run, susynth-sonicpi's collector took
// longer and longer over it, and notes came late.
func TestRunAgainKeepsNothingBehind(t *testing.T) {
	v := vm(t)
	e := engine.New()
	s := New(v, e)
	defer s.Stop(true)
	code := "use_bpm 120\n" +
		"live_loop :kick do\n  sample :bd_haus\n  sleep 1\nend\n" +
		"live_loop :hats do\n  4.times { sample :drum_cymbal_closed, amp: 0.3; sleep 0.25 }\nend\n" +
		"live_loop :bass do\n  play scale(:e1, :minor_pentatonic).choose, release: 0.2\n  sleep 8\nend\n"
	s.Run(code, 0)
	clock(e, s, 1)
	base, err := v.Fibers()
	if err != nil {
		t.Fatal(err)
	}
	var mem10 uint64
	for i := 1; i <= 40; i++ {
		s.Run(code, 0)
		// most runs come before :bass has finished a pass, which kept the
		// chain of versions longest
		clock(e, s, e.Now()+0.6)
		if i == 10 {
			mem10 = v.Memory()
		}
	}
	n, err := v.Fibers()
	if err != nil {
		t.Fatal(err)
	}
	if n > base+3 {
		t.Errorf("after 40 runs %d fibers are alive, against %d after the first: the loops replaced are kept", n, base)
	}
	if mem10 == 0 {
		t.Fatal("Ruby's memory could not be read")
	}
	if grew := int64(v.Memory()) - int64(mem10); grew > 8<<20 {
		t.Errorf("Ruby's memory grew by %d MB over 30 runs of the same code", grew>>20)
	}
	for _, nn := range s.Notes() {
		if nn.Kind == "err" {
			t.Fatalf("the code has an error: %s", nn.Text)
		}
	}
}

// A change made while music plays lands at least changeAhead off, and
// Ruby takes it in with that much in hand: it steps up to just before the
// change in ordinary steps first. Taking a change in is Ruby's heaviest
// step; with only ahead in hand, a slow one made notes late.
func TestAChangeLandsWithTimeInHand(t *testing.T) {
	v := vm(t)
	e := engine.New()
	s := New(v, e)
	defer s.Stop(true)
	code := "use_bpm 120\nlive_loop :drums do\n  sample :bd_haus\n  sleep 0.5\nend\n"
	s.Run(code, 0)
	clock(e, s, 1.07)
	ranAt := e.Now()
	s.Run(code, 0)
	s.mu.Lock()
	at := s.changeAt
	s.mu.Unlock()
	if at < ranAt+changeAhead-1e-9 {
		t.Fatalf("the change lands at %.3f, less than %.1f s after it was made at %.3f", at, changeAhead, ranAt)
	}
	for e.Now() < at {
		s.mu.Lock()
		h := s.horizon
		s.mu.Unlock()
		e.Render(engine.SampleRate / 100)
		s.tick()
		s.mu.Lock()
		crossed := s.horizon > at
		s.mu.Unlock()
		if crossed {
			if inHand := at - e.Now(); inHand < changeAhead-0.1 {
				t.Errorf("Ruby took the change in with %.0f ms in hand", inHand*1000)
			}
			if h < at-0.01 {
				t.Errorf("Ruby was at %.3f, not just before the change at %.3f, when it took it in", h, at)
			}
			break
		}
	}
	s.mu.Lock()
	pending := s.changeAt
	s.mu.Unlock()
	if pending != 0 {
		t.Errorf("the change is still on its way after Ruby passed it")
	}
	clock(e, s, at+1)
	if late := e.Stats().LateHits; late > 0 {
		t.Errorf("%d notes came late", late)
	}
}

// Mixing a set in does not hold Ruby until the bar it starts on: the run
// returns at once, its tracks start muted when Ruby gets there, and what
// starts after that starts as usual.
func TestMixInDoesNotHoldRuby(t *testing.T) {
	v := vm(t)
	e := engine.New()
	s := New(v, e)
	defer s.Stop(true)
	s.Run("use_bpm 120\nlive_loop :drums do\n  sample :bd_haus\n  sleep 0.5\nend\n", 0)
	clock(e, s, 1.07)
	s.mu.Lock()
	before := s.horizon
	s.mu.Unlock()
	if _, err := s.MixIn("use_bpm 120\nlive_loop :bass do\n  play :e2\n  sleep 1\nend\n"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	after, until := s.horizon, s.mixUntil
	s.mu.Unlock()
	if after > before+0.01 {
		t.Errorf("mixing in stepped Ruby from %.3f to %.3f there and then", before, after)
	}
	if until == 0 {
		t.Fatal("no bar for the mixed-in set to start on")
	}
	clock(e, s, until+0.6)
	muted := map[string]bool{}
	for _, tr := range e.Snapshot().Tracks {
		muted[tr.Name] = tr.Mute
	}
	if !muted["bass"] {
		t.Errorf("the mixed-in :bass started unmuted: %v", muted)
	}
	if muted["old/drums"] {
		t.Errorf("the old set was muted: %v", muted)
	}
	s.mu.Lock()
	left := s.mixUntil
	s.mu.Unlock()
	if left != 0 {
		t.Error("tracks that start from now on would still start muted")
	}
}

// Ruby's memory stays put however many times the code is run again. In
// WebAssembly an exception that passes over a catch (or a C iterator such
// as each) on its way out leaves 23 KB behind for good, and each loop a
// run replaces is ended by one. Every thread ran inside a catch, so every
// run of a five-loop set left about 115 KB, without end; and so did a loop
// replaced while it slept inside each, and every break out of one.
func TestRunAgainDoesNotGrowRubysMemory(t *testing.T) {
	if testing.Short() || raceOn {
		// it measures Ruby's memory, which the race detector has nothing to
		// say about, and under it takes minutes
		t.Skip("160 runs of a set")
	}
	v := vm(t)
	e := engine.New()
	s := New(v, e)
	defer s.Stop(true)
	code := "use_bpm 120\n" +
		"live_loop :kick do\n  sample :bd_haus\n  sleep 1\nend\n" +
		"live_loop :hats do\n  4.times { sample :drum_cymbal_closed, amp: 0.3; sleep 0.25 }\nend\n" +
		"live_loop :bass do\n  with_fx :lpf, cutoff: 80 do\n    play :e1, release: 0.2\n    sleep 2\n  end\nend\n" +
		"live_loop :keys do\n  play_pattern_timed [:e3, :g3, :b3, :d4], [0.5]\nend\n" +
		"live_loop :lead do\n  play scale(:e4, :minor_pentatonic).choose\n  sleep 0.5\nend\n" +
		// as Sonic Pi code is written: asleep inside each when it is replaced,
		// and leaving blocks early every way there is (the ruby.wasm before
		// 2.10 left 24 KB behind for each, and a fiber that raised a few
		// hundred times took Ruby down)
		"live_loop :arp do\n  [60, 64, 67, 72].each do |n|\n    play n\n    sleep 0.5\n  end\nend\n" +
		"live_loop :rings do\n  (ring 48, 52, 55).each_with_index do |n, i|\n    play n\n    sleep 0.5\n  end\nend\n" +
		"live_loop :pick do\n  (1..8).each { |i| break if i > 2 }\n  {a: 1, b: 2}.each { |k, v| break }\n  [1, 2].each_with_index.map { |x, i| break }\n  catch(:x) { throw :x }\n  begin; [1].each { raise ArgumentError }; rescue ArgumentError; end\n  play [:c5, :e5].find { |n| n == :e5 }\n  sleep 0.25\nend\n"
	s.Run(code, 0)
	clock(e, s, 1)
	again := func(n int) {
		for i := 0; i < n; i++ {
			s.Run(code, 0)
			clock(e, s, e.Now()+0.7)
		}
	}
	again(40) // let what Ruby uses over and over settle
	// Ruby's memory also grows in steps of several MB now and then, as its
	// heap does: a leak grows in every stretch of runs, a step in one
	least := int64(1) << 40
	var grew []string
	for i := 0; i < 3; i++ {
		before := v.Memory()
		again(40)
		g := int64(v.Memory()) - int64(before)
		least = min(least, g)
		grew = append(grew, fmt.Sprintf("%.1f", float64(g)/(1<<20)))
	}
	if least > 1<<20 {
		t.Errorf("Ruby's memory grew in every stretch of 40 runs of the same code: by %s MB", strings.Join(grew, ", "))
	}
	for _, nn := range s.Notes() {
		if nn.Kind == "err" {
			t.Fatalf("the code has an error: %s", nn.Text)
		}
	}
}
