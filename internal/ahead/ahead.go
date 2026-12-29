// Package ahead plays a language that gives its notes ahead of time
// (lang.NotePlayer): it is the lang.Engine of such a language, as the
// sequencer runs one. The language is asked, beside the thread that makes
// the sound, for the notes of the moments to come; each block is then given
// those that start in it. The language makes no sound: what plays its notes
// is a source of sound its module brings (Source), and the program's voices
// and samples for the rest.
//
// These have a rule here, so that a language cannot cost the rest of
// the sound anything:
//
//   - A late note, one that comes for a moment that is past. It is played
//     at once if it is late by less than Late, and is left out past that:
//     a note that comes a beat late is worse than none.
//   - A set that starts from silence. Its time begins when its first notes
//     are there, so that none is late however long the language takes to be
//     ready: Render gives silence until then, and its clock stands. The
//     language has Options.Limit twice over for that, and no longer but for a
//     long set (runner.Longer), as wherever it is waited for.
//   - Too many notes. No block is given more than MostInBlock, and no more
//     than Kept are held: the rest are left out. A language that answers
//     short (lang.Given.UpTo) is asked again from there.
//   - What a set sends (sends.go): it goes at its moment, and only so much of it.
//   - A language that does not answer. Rendering never waits for it longer
//     than Options.Wait. Past Options.Limit it is taken for hung: it is
//     started again and given its set from the moment that has come, and
//     after Hangs of those in a row it is left stopped, and that is said.
//   - A language that answers, and is behind: a set asks for more than it
//     can work out in the time there is. That is said, past Slow. A set
//     that is run then is not to wait until the language has worked
//     through all that the one before still has to come: past Behind it is
//     given to the language started again, and plays from its moment.
//
// Each is counted (Counts), for the program to say.
package ahead

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

const (
	// Late is how late a note may come and still be played, at once.
	Late = 0.05 // seconds
	// MostInBlock is the most notes one block is given.
	MostInBlock = 256
	// Kept is the most events held for the moments to come.
	Kept = 8192
	// Hangs is how many times in a row a language may not answer before
	// it is left stopped.
	Hangs = 3
	// Settled is how long a language has to have answered since it last
	// did not, before that is forgotten. A set that sleeps and then takes
	// too long answers in between each time.
	Settled = 30 * time.Second
	// Behind is how far behind the moment that has come a language may be
	// and still go on with a set that is run again, its loops where they are.
	Behind = 0.5 // seconds
	// Slow is how far behind it may be before the person is told.
	Slow = 2.0 // seconds
)

// Options are how a language is asked.
type Options struct {
	// Ahead is how far before its moment a note is asked for, in seconds
	// (0: a quarter of one). A change of the set is heard that much after
	// it is run, at most: notes that were given are not taken back.
	Ahead float64
	// Wait is the longest a block waits for the notes of its own frames
	// when they are not there yet (0: not at all). What plays as it is
	// heard waits a moment or not at all; what renders to a file, faster
	// than the music, waits as long as the language may take.
	Wait time.Duration
	// Limit is how long the language may take to answer before it is
	// taken for hung (0: two seconds).
	Limit time.Duration
	// Parts are the names of the parts a set has (nil: none are asked
	// for). Each is given in every block, with silence for its sound, so
	// that it has a track: the program's own voices play its notes there.
	Parts func(code string) []string
	// Sound opens what makes the sound of a Player's notes (nil: nothing of
	// the language's does, and each part has silence, for the program's
	// voices to be heard on). Where it gives an error that is said, and the
	// notes are silent.
	Sound func(o lang.Options) (Source, error)
	// Samples are the names of the samples the program can play itself (nil:
	// none are known): a set is told of them as it is run, and a note that
	// names one is the program's to play, whatever the source has.
	Samples func() []string
	// SamplesAre is another number when those samples may be others than they were, so that a set
	// that has not changed is to be run again for them (nil: it never is).
	SamplesAre func() int64
	// Lengths are how many seconds those last (nil: a set is told of none).
	Lengths func(names []string) []float64
	// Uses are the samples a set names in so many words (nil: what its reader finds): those
	// of the person's own are made ready as it is run, for a source that sounds them.
	Uses func(code string) []string
}

// Open starts the language afresh: once for each Player, and again each
// time it has hung. close lets it go (nil: nothing to let go).
type Open func() (np lang.NotePlayer, close io.Closer, err error)

// Engine is the lang.Engine of the language open starts.
func Engine(open Open, o Options) lang.Engine {
	if o.Ahead <= 0 {
		o.Ahead = 0.25
	}
	if o.Limit <= 0 {
		o.Limit = 2 * time.Second
	}
	return &engine{open: open, o: o}
}

// remembered is how many sets an engine remembers a Player of it took.
const remembered = 8

type engine struct {
	open Open
	o    Options

	mu   sync.Mutex
	took []string // the sets a Player of it took when asked at once, the newest last
}

// taken notes that a Player took code, and wasTaken reports whether one did.
func (e *engine) taken(code string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if i := slices.Index(e.took, code); i >= 0 {
		e.took = slices.Delete(e.took, i, i+1)
	}
	if e.took = append(e.took, code); len(e.took) > remembered {
		e.took = e.took[1:]
	}
}

func (e *engine) wasTaken(code string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Contains(e.took, code)
}

func (e *engine) Start(o lang.Options) (lang.Player, error) {
	if o.SampleRate <= 0 {
		return nil, errors.New("ahead: no sample rate")
	}
	p := &Player{e: e, open: e.open, o: e.o, rate: float64(o.SampleRate), wake: make(chan struct{}, 1), done: make(chan struct{}), effects: map[int64]string{}}
	p.came = sync.NewCond(&p.mu)
	if err := p.reopen(); err != nil {
		return nil, err
	}
	if e.o.Sound != nil {
		if p.src, p.noSrc = e.o.Sound(o); p.noSrc != nil {
			p.src = nil
			p.said = append(p.said, lang.Event{Kind: lang.EventMistake, Text: "the voices are not here, and what they play is silent: " + p.noSrc.Error()})
		}
	}
	go p.ask()
	return p, nil
}

// Refused is the error of an Update the language refused: its mistakes,
// with the lines they are on.
type Refused struct{ Mistakes []lang.Mistake }

func (r *Refused) Error() string {
	if len(r.Mistakes) == 0 {
		return "refused"
	}
	m, more := r.Mistakes[0], len(r.Mistakes)-1
	if i := slices.IndexFunc(r.Mistakes, func(m lang.Mistake) bool { return !m.Warning }); i >= 0 {
		m = r.Mistakes[i] // what it was refused for, and not a warning before it
	}
	if more > 0 {
		return fmt.Sprintf("line %d: %s (and %d more)", m.Line, m.Text, more)
	}
	return fmt.Sprintf("line %d: %s", m.Line, m.Text)
}

// ErrHung is the error of a language that did not answer in time.
var ErrHung = errors.New("the language did not answer")

// Counts are what went other than it should, since the Player began.
type Counts struct {
	Late    int // notes played at once, as their moment was past
	LeftOut int // notes left out: too late, or too many
	Behind  int // blocks whose notes were not there in time
	Hung    int // times the language did not answer, and was started again
	Silent  int // blocks the source of sound had no sound ready for
	Stopped bool
}

// Player is a language playing. Update, SetTempo, Render and Close are
// called one at a time, by the thread that renders; the asking goes on
// beside them.
type Player struct {
	e    *engine
	open Open
	o    Options
	rate float64

	src   Source // what sounds its notes (nil: nothing of the language's)
	noSrc error  // why there is none, where there was to be one
	// order is held as the source is given notes, or told to forget them, so
	// that none from before come after. It is taken before mu.
	order sync.Mutex
	bufs  [][]float32 // the parts' sound; Render's alone

	// call is held while the language is asked anything: its calls come
	// one at a time.
	call  sync.Mutex
	np    lang.NotePlayer
	close io.Closer

	mu       sync.Mutex
	came     *sync.Cond    // an answer came, or none will
	clock    int64         // frames rendered
	queue    []due         // to come, in the order they were given
	upTo     float64       // how far the queue is complete
	need     float64       // the end of the block that is being made, or was last
	code     string        // the set that plays ("": none yet)
	next     *string       // a set to run beside the sound's thread (nil: none)
	set      int           // which set the code given from here on is of (OfSet),
	codeSet  int           // the code that plays,
	nextSet  int           // the one that waits to be run,
	taking   bool          // one that waited is being run now, and does not play yet
	holds    int           // and what np holds,
	holding  bool          // where it holds one
	parts    []string      // the parts of the set that plays, each given a track
	sets     int           // how many sets it has taken
	unheard  time.Duration // how long a block waits when nobody hears it as it is made (0: it is heard)
	broke    error         // why the set cannot go on to be made for a file
	leftSaid int           // the notes left out that have been said
	afresh   bool          // the language is to be started afresh before it is asked again
	tempo    float64       // the program's, as it was last told
	beat     float64       // the beat of the program's bars at beatAt,
	beatAt   int64         // a frame of the clock,
	beat0    float64       // and at the clock's 0
	own      float64       // the set's own, as it last said (0: it has not)
	said     []lang.Event  // what it said and what went wrong, not yet taken
	counts   Counts
	hung     int       // times it did not answer, not yet forgotten
	hungAt   time.Time // when it last did not answer
	slowSaid bool      // that it is behind with the set that plays has been said
	closed   bool
	wake     chan struct{}
	done     chan struct{}
	stopped  bool

	// mu's too, for the source of sound
	mine    map[string]bool  // the program's own samples, as the set was last told
	samples int64            // which those were (Options.SamplesAre)
	theirs  map[string]bool  // and those of them that the source sounds
	leaving []string         // parts the set had, which still sound
	base    int64            // the frame the source's clock began at
	era     int              // how many times it has begun again
	quiet   int              // the blocks without the voices' sound that have been said
	copies  int64            // how many copies of the language there have been (numbered)
	effects map[int64]string // the effects that are open, and the part each is of
	dried   map[int]bool     // the lines whose notes were said to go by one

	sending // what the set sends, mu's too (sends.go)

	// holdTo is until when a set that starts from silence is waited for, its
	// clock where it is (zero: none is). mu's too.
	holdTo time.Time
	long   time.Duration // how much longer than Options.Limit the language has for the set it was last given; mu's
	gave   float64       // how far the source has been given its notes
}

// hold has the clock stand until the first notes of the set that starts are
// there, so that none of them is late, however long the language takes to be
// ready; but no longer than it may take to answer twice, to the set and to the
// first asking. Only a set that starts from silence is held, and none that is
// made for a file: that waits for its notes. p.mu is held.
func (p *Player) hold() {
	if p.unheard == 0 {
		p.holdTo = time.Now().Add(2 * (p.o.Limit + p.long))
	}
}

// there reports whether the notes of a block that ends at to are there, and,
// for a set that has yet to begin, with what sounds them too. p.mu is held.
func (p *Player) there(to float64) bool {
	return p.upTo >= to && (p.holdTo.IsZero() || p.src == nil || p.gave >= to)
}

// held reports whether the clock stands yet, for want of notes, in a block that
// ends at to. p.mu is held.
func (p *Player) held(to float64) bool {
	if p.holdTo.IsZero() {
		return false
	}
	if p.stopped || p.closed || !time.Now().Before(p.holdTo) {
		p.holdTo = time.Time{}
		return false
	}
	return p.next != nil || p.taking || p.code != "" && !p.there(to)
}

// reopen starts the language afresh. call is held, or nothing else runs yet.
func (p *Player) reopen() error {
	p.put(nil, nil) // first, as it may be busy yet with what it did not answer
	np, c, err := p.open()
	if err == nil {
		p.put(np, c)
	}
	return err
}

// put has np be what is asked, in place of what was, which is let go. call is
// held, or nothing else runs yet.
func (p *Player) put(np lang.NotePlayer, c io.Closer) {
	if p.close != nil {
		p.close.Close()
	}
	p.endAll()
	p.np, p.close = np, c
	p.mu.Lock()
	p.holding = false
	p.mu.Unlock()
}

// Stale is whether the set that plays was told of other samples than there are now (runner.Staler).
func (p *Player) Stale() bool {
	if p.o.SamplesAre == nil {
		return false
	}
	now := p.o.SamplesAre()
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.code != "" && p.samples != now
}

// OfSet says which set the code given from here on is of (runner.Setter). The
// same set run again goes on where it is, by the language's own rule for one
// that is changed. Another has a copy of the language to itself, and what the
// one before defined, kept and counted goes with the copy it was in.
func (p *Player) OfSet(set int) {
	p.mu.Lock()
	p.set = set
	p.mu.Unlock()
}

// another says whether the copy of the language there is holds another set.
func (p *Player) another(set int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.holding && p.holds != set
}

// lead is how long before a set begins a new copy of the language is given it,
// where another plays: its first notes are then there in time.
const lead = 0.1 // seconds

// run has code, of a set, be what plays from the moment that has come: at. It is
// given to the copy of the language that there is, or, where that holds another
// set or is too far behind to go on from, to a new one, which takes its place once it has taken the code. An error,
// or a mistake that is no warning, leaves the copy that there is. call is held.
//
// Where the Player was told to begin again (Restart) since era, the error is
// errBegunAgain: the set is of before, and nothing of it is kept.
func (p *Player) run(code string, set, era int) (wrong []lang.Mistake, at float64, err error) {
	if p.np == nil {
		if err := p.reopen(); err != nil {
			return nil, 0, err
		}
	}
	p.mu.Lock()
	behind := 0.0
	if p.holding && p.code != "" && p.unheard == 0 {
		behind = p.now() - p.upTo
	}
	p.mu.Unlock()
	another := p.another(set) || behind > Behind
	np, c := p.np, p.close
	if another {
		if np, c, err = p.open(); err != nil {
			return nil, 0, err
		}
	}
	p.mu.Lock()
	at = p.now()
	tempo := p.tempo
	if another && p.code != "" { // after what has been given of the one before
		at = max(at+lead, p.upTo)
	}
	beat := p.beatOf(at)
	p.mu.Unlock()
	run := p.named(lang.Run{Code: code, At: at, Beat: beat, Tempo: tempo})
	wrong, err = within(p.done, p.o.Limit+runner.Longer(len(code)), func() ([]lang.Mistake, error) { return np.Run(run) })
	taken := err == nil && !slices.ContainsFunc(wrong, func(m lang.Mistake) bool { return !m.Warning })
	switch {
	case another && taken:
		p.put(np, c)
	case another && c != nil:
		c.Close()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.era != era {
		return nil, at, errBegunAgain
	}
	if taken {
		p.holds, p.holding = set, true
		if p.code == "" { // nothing of it is there yet, whatever there was of one before
			p.upTo, p.gave = at, at
		} else if another {
			p.upTo = max(p.upTo, at)
		}
		if behind > Behind && len(p.said) < saidKept {
			p.said = append(p.said, lang.Event{At: at, Kind: lang.EventMistake,
				Text: "the language was " + seconds(math.Ceil(behind)) + " behind with the set before this one, and is started again: this one begins anew"})
		}
	}
	return wrong, at, err
}

// within is what f gives, or ErrHung if it takes longer than the limit.
// What still runs then is left to end by itself: the language it asks is
// let go. So it is where done is closed, which is the Player's end: nobody waits
// for a language then.
func within[T any](done <-chan struct{}, limit time.Duration, f func() (T, error)) (T, error) {
	type answer struct {
		v   T
		err error
	}
	got := make(chan answer, 1)
	go func() {
		v, err := f()
		got <- answer{v, err}
	}()
	t := time.NewTimer(limit)
	defer t.Stop()
	select {
	case a := <-got:
		return a.v, a.err
	case <-t.C:
	case <-done:
	}
	var none T
	return none, ErrHung
}

func (p *Player) now() float64 { return float64(p.clock) / p.rate }

var errBegunAgain = errors.New("ahead: begun again")

// Update runs code from the moment that has come. The notes already given
// for the moments after it still play (Options.Ahead of them at most).
//
// A set no Player of this engine has taken yet is run at once, and what is
// wrong with it is the error. One that a Player has taken (the sequencer
// tries every set on an engine nobody hears first) is run beside the
// thread that calls, which is the one that makes the sound: Update does
// not wait for the language then. Should the language refuse it after
// all, that is said (Said), and what played plays on.
func (p *Player) Update(code string) error {
	p.mu.Lock()
	set, era := p.set, p.era
	p.long = runner.Longer(len(code))
	if code == "" {
		p.holdTo = time.Time{}
	} else if p.code == "" {
		p.hold()
	}
	if p.e != nil && p.e.wasTaken(code) {
		p.next, p.nextSet = &code, set
		p.hung, p.stopped, p.counts.Stopped = 0, false, false
		p.mu.Unlock()
		p.nudge()
		return nil
	}
	p.mu.Unlock()
	p.call.Lock()
	defer p.call.Unlock()
	p.fresh()
	wrong, at, err := p.run(code, set, era)
	if errors.Is(err, errBegunAgain) {
		return nil
	}
	if errors.Is(err, ErrHung) {
		if !p.another(set) {
			p.reopen() // it holds the old set no more: the next Update, or the asking, gives it one
		}
		p.mu.Lock()
		p.counts.Hung++
		p.mu.Unlock()
		return err
	}
	if err != nil {
		return err
	}
	if refuses := slices.ContainsFunc(wrong, func(m lang.Mistake) bool { return !m.Warning }); refuses {
		return &Refused{Mistakes: wrong}
	}
	if p.e != nil {
		p.e.taken(code)
	}
	p.warned(at, wrong)
	p.took(code, set, era)
	p.nudge()
	return nil
}

// past is how much further than a block's end is asked for, in seconds: what makes
// the sound of effects makes it in steps, of which one may begin before that end.
const past = 0.01

// saidKept is how much of what a language said is kept for one who has not
// asked: the trial engine is never asked, and must not gather it for ever.
const saidKept = 256

// warned keeps the warnings a language gave as it took a set, to be said
// (Said): the set plays, and the person is told what is not right in it.
func (p *Player) warned(at float64, wrong []lang.Mistake) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, m := range wrong {
		if m.Warning && len(p.said) < saidKept {
			p.said = append(p.said, lang.Event{At: at, Kind: lang.EventMistake, Line: m.Line, Text: m.Text, Absent: m.Absent})
		}
	}
}

// took has code, of a set, be what plays, unless it was told to begin again since era.
func (p *Player) took(code string, set, era int) {
	var parts []string
	if p.o.Parts != nil && code != "" {
		parts = p.o.Parts(code)
	}
	take := func() {
		if p.era != era {
			return
		}
		for _, part := range p.parts {
			if p.src != nil && !slices.Contains(parts, part) && !slices.Contains(p.leaving, part) {
				p.leaving = append(p.leaving, part) // a long note is not cut off (partsNow)
			}
		}
		p.code, p.parts, p.hung, p.stopped, p.counts.Stopped = code, parts, 0, false, false
		p.sets++
		p.codeSet, p.slowSaid, p.dried, p.sentSaid = set, false, nil, nil
	}
	if code == "" { // nothing plays now
		p.forget(func() { p.owe(); take() })
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	take()
}

// fresh starts the language afresh if Restart asked for it. call is held.
func (p *Player) fresh() {
	p.mu.Lock()
	afresh := p.afresh
	p.afresh = false
	p.mu.Unlock()
	if afresh {
		p.reopen()
	}
}

// Unheard tells it whether the sound is made for a file, faster or slower
// than it is heard, and not for the ear (runner.Unheard). A block then
// waits for its notes as long as the language may take to give them, so
// that a file has every note in its place. Where the language does not give
// them, Render says so and gives no more: what is heard goes on without
// them, and a file is not to have a hole in it that nobody is told of.
func (p *Player) Unheard(unheard bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.unheard = 0; unheard {
		p.unheard, p.holdTo = 2*p.o.Limit, time.Time{}
	}
	if f, ok := p.src.(FileMaker); ok {
		f.ForAFile(unheard)
	}
}

// waits is how long a block waits for its notes, and for its sound. p.mu is held.
func (p *Player) waits() time.Duration {
	if p.unheard == 0 {
		return p.o.Wait
	}
	return max(p.o.Wait, p.unheard+2*p.long)
}

// WaitForBar is taken and not used: when a change of the set is heard is
// the language's own to say (lang.BarWaiter).
func (p *Player) WaitForBar(bool) error { return nil }

// Taken is how many sets it has taken.
func (p *Player) Taken() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sets
}

// Restart forgets the set and the notes to come, and starts the clock
// again (lang.Restarter). The language is started afresh before it is
// next asked: that is not waited for here.
func (p *Player) Restart() error {
	p.forget(func() {
		p.code, p.next, p.parts, p.queue = "", nil, nil, nil
		p.clock, p.upTo, p.need, p.own, p.holdTo = 0, 0, 0, 0, time.Time{}
		p.beat, p.beatAt, p.beat0 = 0, 0, 0
		p.hung, p.stopped, p.counts.Stopped, p.afresh, p.broke = 0, false, false, true, nil
	})
	return nil
}

// runNext runs the set that waits to be run, if one does. call is held.
func (p *Player) runNext() {
	p.mu.Lock()
	next, set, era := p.next, p.nextSet, p.era
	p.next, p.taking = nil, next != nil // a block that waits for it waits on
	p.mu.Unlock()
	if next == nil {
		return
	}
	defer func() {
		p.mu.Lock()
		p.taking = false
		p.came.Broadcast()
		p.mu.Unlock()
	}()
	if p.np == nil && p.reopen() != nil {
		return
	}
	wrong, at, err := p.run(*next, set, era)
	if errors.Is(err, errBegunAgain) {
		return
	}
	if err != nil { // it holds a set no more: started again, it is given this one
		p.took(*next, set, era)
		p.failed(err)
		return
	}
	if i := slices.IndexFunc(wrong, func(m lang.Mistake) bool { return !m.Warning }); i >= 0 {
		p.mu.Lock()
		p.said = append(p.said, lang.Event{At: at, Kind: lang.EventMistake, Line: wrong[i].Line, Text: wrong[i].Text})
		p.mu.Unlock()
		return
	}
	p.warned(at, wrong)
	p.took(*next, set, era)
}

func (p *Player) SetTempo(bpm float64) error {
	p.mu.Lock()
	p.beat, p.beatAt = p.beatOf(p.now())+p.beat0, p.clock
	p.tempo = bpm
	p.mu.Unlock()
	return nil
}

// BeatIs says which beat the program's bars are at, at the first of the frames that are
// rendered next (runner.BeatTaker). They are the program's to count: through a change of tempo they go on
// from where they were.
func (p *Player) BeatIs(beat float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.clock == 0 { // the set begins here, or is waited for yet
		p.beat0 = beat
	}
	p.beat, p.beatAt = beat, p.clock
}

// beatOf is the beat of the program's bars at a time, from the set's start, at the tempo
// there is. p.mu is held.
func (p *Player) beatOf(at float64) float64 {
	return p.beat - p.beat0 + (at-float64(p.beatAt)/p.rate)*p.tempo/60
}

// AddSample is not for a language that makes no sound: the program plays
// the samples its notes name.
func (p *Player) AddSample(string, []float32, []float32, int) error { return nil }

func (p *Player) nudge() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// ask keeps the notes of the moments to come asked for, until Close.
func (p *Player) ask() {
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-p.wake:
		case <-tick.C:
		}
		for p.askOnce() {
		}
	}
}

// askOnce asks for what is wanted and not there, once. more: there is more
// to ask for at once.
func (p *Player) askOnce() (more bool) {
	p.mu.Lock()
	want := max(p.now()+p.o.Ahead, p.need+past) // a block longer than Ahead is asked for whole
	idle := p.next == nil && (p.closed || p.stopped || p.code == "" || p.upTo >= want || len(p.queue) >= Kept)
	p.mu.Unlock()
	if idle {
		return false
	}
	p.call.Lock()
	defer p.call.Unlock()
	p.fresh()
	p.runNext()
	p.mu.Lock()
	want = max(p.now()+p.o.Ahead, p.need+past)
	idle = p.closed || p.stopped || p.code == "" || p.upTo >= want || len(p.queue) >= Kept
	room, era, limit := Kept-len(p.queue), p.era, p.o.Limit+p.long
	p.mu.Unlock()
	if idle {
		return false
	}
	np := p.np
	if np == nil {
		return false
	}
	given, err := within(p.done, limit, func() (lang.Given, error) { return np.Until(want, room) })
	p.mu.Lock()
	if p.era != era { // told to forget it all meanwhile: these are of before
		p.mu.Unlock()
		return true
	}
	if err != nil {
		p.mu.Unlock()
		p.failed(err)
		return false
	}
	if time.Since(p.hungAt) >= Settled { // a set that hangs again and again is not let begin anew for ever
		p.hung = 0
	}
	var sounded []lang.Event
	for _, ev := range given.Events {
		if ev = p.numbered(ev); beyond(ev) { // never one too many: a note would play into nothing
			sounded = append(sounded, ev)
			continue
		}
		d := due{Event: ev, sounded: p.sounds(ev)}
		if ev.Sends() && !p.sends(&d) {
			continue
		}
		if len(p.queue) >= Kept && !d.owed {
			p.counts.LeftOut++
			continue
		}
		p.dry(ev)
		if p.queue = append(p.queue, d); d.sounded {
			sounded = append(sounded, ev)
		}
	}
	short := given.UpTo < want
	p.upTo = max(p.upTo, min(given.UpTo, want))
	if p.now()-p.upTo > Slow && p.unheard == 0 && !p.slowSaid && len(p.said) < saidKept {
		p.slowSaid = true
		p.said = append(p.said, lang.Event{At: p.now(), Kind: lang.EventMistake,
			Text: "the language cannot keep up with this set, so its notes come too late to be heard: it asks for more than there is time to work out. Have its loops do less, and run it again"})
	}
	upTo, unheard := p.upTo, p.unheard
	var struck []string // of the person's own, for a file, which waits for them
	if unheard > 0 {
		for _, ev := range sounded {
			if p.theirs[ev.Drum] && !slices.Contains(struck, ev.Drum) {
				struck = append(struck, ev.Drum)
			}
		}
	}
	p.came.Broadcast()
	p.mu.Unlock()
	if len(struck) > 0 {
		p.src.(Keeper).Ready(struck, unheard)
	}
	p.give(sounded, upTo, era)
	return short && given.UpTo > 0 && len(given.Events) > 0
}

// failed is for a language that did not answer, or answered with an error:
// it is started again and given its set from the moment that has come. Where
// the sound is made for a file it is not, and why is what Render says.
// call is held.
func (p *Player) failed(why error) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.counts.Hung++
	p.hung++
	p.hungAt = time.Now()
	code, at, era := p.code, p.now(), p.era
	give := p.hung < Hangs
	if p.unheard > 0 {
		give, p.stopped, p.broke = false, true, fmt.Errorf("%w, %.1f seconds into the set", why, at)
	} else if !give {
		p.stopped, p.counts.Stopped = true, true
		p.said = append(p.said, lang.Event{At: at, Kind: lang.EventMistake,
			Text: fmt.Sprintf("the language did not answer %d times running, and is stopped: something in the set takes too long. Run the set again when it is mended", Hangs)})
	} else if len(p.said) < saidKept {
		what := "did not answer in time"
		if !errors.Is(why, ErrHung) {
			what = "stopped (" + strings.TrimSpace(strings.SplitN(why.Error(), "\n", 2)[0]) + ")"
		}
		p.said = append(p.said, lang.Event{At: at, Kind: lang.EventMistake,
			Text: "the language " + what + ", and is started again: the set is given to it from here on"})
	}
	if give && !p.holdTo.IsZero() { // it has not begun, and is given as long again
		p.hold()
	}
	p.came.Broadcast()
	p.mu.Unlock()
	if p.reopen() != nil || !give {
		return
	}
	np := p.np
	p.mu.Lock()
	at = max(p.now(), p.upTo) // what it had given is played: it goes on from there
	beat := p.beatOf(at)
	tempo := p.tempo
	p.mu.Unlock()
	run := p.named(lang.Run{Code: code, At: at, Beat: beat, Tempo: tempo})
	within(p.done, p.o.Limit+runner.Longer(len(code)), func() ([]lang.Mistake, error) { return np.Run(run) }) // if this hangs too, the next asking finds it
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.era != era { // told to begin again meanwhile
		return
	}
	p.holds, p.holding = p.codeSet, true
	p.upTo = max(p.upTo, at) // what it had given before is played; it goes on from here
}

func seconds(n float64) string {
	if n == 1 {
		return "1 second"
	}
	return fmt.Sprintf("%.0f seconds", n)
}

// leftOut says that n notes were left out.
func leftOut(n int) string {
	if n == 1 {
		return "1 note was left out: it came too late, or there were too many at once"
	}
	return fmt.Sprintf("%d notes were left out: they came too late, or there were too many at once", n)
}

// Render gives the notes that start in the next frames, and the sound the
// source has made of those that are its.
func (p *Player) Render(frames int) (lang.Block, error) {
	p.mu.Lock()
	from, wait := p.clock-p.base, p.waits()
	blk, err := p.notes(frames)
	p.mu.Unlock()
	if err == nil && blk.Sound == nil {
		err = p.sound(&blk, from, frames, wait)
	}
	if err != nil {
		return lang.Block{}, err
	}
	return blk, nil
}

// notes is the next block, but for its sound: that is there only where the set
// has not begun, or begins in it. p.mu is held.
func (p *Player) notes(frames int) (lang.Block, error) {
	from := p.now()
	to := from + float64(frames)/p.rate
	p.need = to
	if (p.code != "" || p.next != nil || p.taking) && (p.upTo < to || !p.holdTo.IsZero()) && !p.stopped {
		p.nudge()
		if wait := p.waits(); wait > 0 {
			until := time.Now().Add(wait)
			stop := time.AfterFunc(wait, func() {
				p.mu.Lock()
				p.came.Broadcast()
				p.mu.Unlock()
			})
			for (!p.there(to) || p.next != nil || p.taking) && !p.stopped && !p.closed && time.Now().Before(until) {
				p.came.Wait()
			}
			stop.Stop()
		}
		if p.held(to) {
			blk := lang.Block{Parts: p.partsNow()}
			p.silence(&blk, frames)
			return blk, nil
		}
		if p.upTo < to {
			p.counts.Behind++
			if p.unheard > 0 && p.broke == nil && !p.closed {
				p.broke = fmt.Errorf("%w, %.1f seconds into the set", ErrHung, from)
			}
		}
	}
	if p.broke != nil && p.upTo < to {
		return lang.Block{}, p.broke
	}
	var blk lang.Block
	if !p.holdTo.IsZero() { // its first notes are there: it begins, once what sounds them has made their sound
		if p.src != nil && p.code != "" {
			blk.Parts = p.partsNow()
			p.silence(&blk, frames)
			base := p.base
			p.mu.Unlock()
			missed := p.src.Render(p.clock-base, frames, blk.Parts, blk.Sound, p.o.Wait)
			p.mu.Lock()
			if missed && !p.stopped && !p.closed && time.Now().Before(p.holdTo) {
				return blk, nil
			}
		}
		p.holdTo = time.Time{}
	}
	keep := p.queue[:0]
	for _, ev := range p.queue {
		if ev.At >= to {
			keep = append(keep, ev)
			continue
		}
		switch ev.Kind {
		case lang.EventNote:
			late := from - ev.At
			if late > Late || len(blk.Notes) >= MostInBlock {
				p.counts.LeftOut++
				continue
			}
			frame := 0
			if late > 0 {
				p.counts.Late++
			} else {
				frame = min(frames-1, int(math.Round((ev.At-from)*p.rate)))
			}
			if ev.sounded && p.noSrc != nil && p.unheard > 0 {
				p.broke = fmt.Errorf("the voices are not here: %w", p.noSrc)
				return lang.Block{}, p.broke
			}
			blk.Notes = append(blk.Notes, lang.Note{Part: ev.Part, Sounded: ev.sounded, Frame: frame, Pitch: ev.Pitch, Voice: ev.Voice,
				Drum: ev.Drum, Length: ev.Length, Level: ev.Level, Line: ev.Line, From: ev.From, To: ev.To})
		case lang.EventMIDI, lang.EventOSC:
			p.send(&blk, ev, from, frames)
		case lang.EventTempo:
			if ev.Tempo > 0 {
				p.own = ev.Tempo
			}
		default: // what it said, and what went wrong
			p.said = append(p.said, ev.Event)
		}
	}
	p.queue = keep
	p.clock += int64(frames)
	blk.Parts = p.partsNow() // a track each, for the program's voices to play their notes on too
	return blk, nil
}

// VoicesLate is said for as long as the voices do not keep up, several times a second.
const VoicesLate = "the voices were late, and some of their sound is missing"

// Said gives what the set said and what went wrong as it played, since
// the last asking.
func (p *Player) Said() []lang.Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	said := p.said
	p.said = nil
	if n := p.counts.LeftOut - p.leftSaid; n > 0 {
		p.leftSaid = p.counts.LeftOut
		said = append(said, lang.Event{At: p.now(), Kind: lang.EventMistake,
			Text: leftOut(n)})
	}
	if n := p.counts.Silent - p.quiet; n >= silentSaid {
		p.quiet = p.counts.Silent
		said = append(said, lang.Event{At: p.now(), Kind: lang.EventMistake,
			Text: VoicesLate})
	}
	if p.src != nil {
		said = append(said, p.src.Said()...)
	}
	return said
}

// OwnTempo is the tempo the set last said for itself (0: it has said none).
func (p *Player) OwnTempo() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.own
}

// Counts are what went other than it should so far.
func (p *Player) Counts() Counts {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.counts
}

// Came tells the language of something that came in, now.
func (p *Player) Came(c lang.Came) error {
	p.mu.Lock()
	c.At = p.now()
	p.mu.Unlock()
	p.call.Lock()
	defer p.call.Unlock()
	np := p.np
	if np == nil {
		return ErrHung
	}
	_, err := within(p.done, p.o.Limit, func() (struct{}, error) { return struct{}{}, np.Came(c) })
	return err
}

func (p *Player) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.came.Broadcast()
	p.mu.Unlock()
	close(p.done)
	p.call.Lock()
	defer p.call.Unlock()
	var err error
	if p.src != nil {
		p.order.Lock()
		err = p.src.Close()
		p.order.Unlock()
	}
	if p.close != nil {
		err = errors.Join(err, p.close.Close())
	}
	return err
}
