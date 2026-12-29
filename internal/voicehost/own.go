package voicehost

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/voicehelp"
)

// The samples of the person's own, for voices that sound them (voicehelp.Names.Own): each is read here, as the
// helper is to open no file, and handed over as a set that names it is run, or as the first note strikes it.
// Nobody waits for that but who makes a file: until the helper has a sample its notes are silent, and
// from then on they are not.

// Samples are those that can be handed over.
type Samples interface {
	// Fits reports whether one is short enough. It is asked of every sample there is, and is
	// to read nothing.
	Fits(name string) bool
	// Stamp is another text when a sample is not what it was; false: it is gone.
	Stamp(name string) (string, bool)
	Read(name string) (*voicehelp.Sound, error)
}

// folder is the samples a note of susynth's can name.
type folder struct{}

func (folder) Fits(name string) bool            { return synth.SampleBytes(name) <= voicehelp.MostSample }
func (folder) Stamp(name string) (string, bool) { return synth.SampleStamp(name) }
func (folder) Read(name string) (*voicehelp.Sound, error) {
	rate, left, right, err := synth.ReadSample(name)
	if err != nil {
		return nil, err
	}
	return &voicehelp.Sound{Rate: rate, Left: left, Right: right}, nil
}

// played is how long ago a note struck a sample that is not let go to make room.
const played = 30 * time.Second

// own is what a helper has been handed.
type own struct {
	from  Samples
	log   func(string)
	turn  chan struct{} // held by who reads one: a long one is much memory
	takes time.Duration

	mu   sync.Mutex
	line *voicehelp.Line // whose they are
	have map[string]*one
	full bool // that there is no room for one has been said in this run
}

// one is a sample the helper has, or that is on its way.
type one struct {
	stamp  string        // as it was read
	size   int           // what the helper holds of it: 0 is nothing
	busy   chan struct{} // closed when it is there, or is not coming; nil: it is not on its way
	looked chan struct{} // closed when its file has been looked at; nil: it is not being
	used   time.Time
	struck bool // by a note
	file   bool // by one of a set that is made for a file: last, ends and slots are of the set's own time
	last   float64
	ends   float64   // when the last of those notes is over, as far as they say
	slots  []int     // where they sound
	lasts  float64   // how long it sounds at its own speed, in seconds
	heard  time.Time // when a note of a set that is heard struck it last
	why    string    // what was said of why it is not there, or not as its file is
}

const (
	// takes is how long a helper has to take a sample. One that does not is ended: others wait.
	takes = 10 * time.Second
	// lasts is how long a sample is read before the notes that strike it are said to be silent for that.
	lasts = time.Second
)

// noRoom is that a sample cannot be had beside those that play now. It is said once in a run, and not of each.
type noRoom string

func (n noRoom) Error() string { return string(n) }

func newOwn(from Samples, log func(string)) *own {
	return &own{from: from, log: log, takes: takes, turn: make(chan struct{}, 1)}
}

// of has what there is be the helper's of l: another has none yet. mu is held.
func (o *own) of(l *voicehelp.Line) {
	if o.line != l {
		o.line, o.have = l, map[string]*one{}
	}
}

// ready has samples handed to the helper of l where it has not got them. struck is that notes strike them.
func (o *own) ready(l *voicehelp.Line, names []string, struck bool) {
	o.readyFor(l, names, struck, false)
}

// readyFor is ready, where heard is that the set is one that is heard, and not only tried.
func (o *own) readyFor(l *voicehelp.Line, names []string, struck, heard bool) {
	if l == nil || len(names) == 0 {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.of(l)
	for _, name := range names {
		x := o.have[name]
		if x == nil {
			x = &one{busy: make(chan struct{})}
			o.have[name] = x
			go o.bring(l, name, x)
		}
		x.used, x.struck = time.Now(), x.struck || struck
		if heard {
			x.heard = x.used
		}
	}
}

// wait waits until none of these is being looked at, or is on its way, and at most until a moment.
func (o *own) wait(l *voicehelp.Line, names []string, until time.Time) {
	t := time.NewTimer(time.Until(until))
	defer t.Stop()
	for _, name := range names {
		for {
			var c chan struct{}
			o.mu.Lock()
			if x := o.have[name]; o.line == l && x != nil {
				if c = x.busy; c == nil {
					c = x.looked
				}
			}
			o.mu.Unlock()
			if c == nil {
				break
			}
			select {
			case <-c:
			case <-t.C:
				return
			}
		}
	}
}

// silent are those of some samples that cannot be had: that is said, and a note that strikes one is
// given to nobody.
func (o *own) silent(names []string) map[string]bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out map[string]bool
	for _, name := range names {
		if x := o.have[name]; x != nil && x.busy == nil && x.size == 0 && x.why != "" {
			if out == nil {
				out = map[string]bool{}
			}
			out[name] = true
		}
	}
	return out
}

// look has the file of each sample that the helper of l has looked at, and read again if it has changed, and lets
// go of those there are no more. there are those there are. One whose file is only looked at can be let go
// meanwhile, as any other.
func (o *own) look(l *voicehelp.Line, there map[string]bool) {
	if l == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.of(l)
	o.full = false
	for name, x := range o.have {
		switch {
		case x.busy != nil || x.looked != nil:
		case !there[name]:
			delete(o.have, name)
			l.LetGo(name)
		default:
			x.looked = make(chan struct{})
			go func(was string) {
				stamp, _ := o.from.Stamp(name)
				o.mu.Lock()
				defer o.mu.Unlock()
				close(x.looked)
				x.looked = nil
				if stamp != was && x.busy == nil && o.line == l && o.have[name] == x {
					x.busy = make(chan struct{})
					go o.bring(l, name, x)
				}
			}(x.stamp)
		}
	}
}

// bring reads a sample and hands it over. x is busy, and no other changes it until it is not.
func (o *own) bring(l *voicehelp.Line, name string, x *one) {
	slow := time.AfterFunc(lasts, func() {
		o.mu.Lock()
		say := x.busy != nil && x.struck && x.size == 0
		o.mu.Unlock()
		if say {
			o.log("the sample " + name + " is still being read, and is silent until it is")
		}
	})
	defer slow.Stop()
	o.turn <- struct{}{}
	defer func() { <-o.turn }()
	o.bringIn(l, name, x, func(size int) (int, error) { return o.room(l, x, size) })
}

// bringIn is bring, for who has the turn. room makes room for so many bytes.
func (o *own) bringIn(l *voicehelp.Line, name string, x *one, room func(size int) (had int, err error)) {
	stamp, ok := o.from.Stamp(name)
	var sound *voicehelp.Sound
	err := errors.New("its file is gone")
	if ok {
		sound, err = o.from.Read(name)
	}
	had := 0
	if err == nil {
		had, err = room(sound.Size())
	}
	if err == nil {
		if err = o.hand(l, name, sound); err != nil {
			o.mu.Lock()
			x.size = had
			o.mu.Unlock()
		}
	}
	said := ""
	o.mu.Lock()
	var none noRoom
	switch {
	case errors.Is(err, voicehelp.ErrGone): // that is said by the host, and the next helper is handed it anew
	case errors.As(err, &none):
		x.stamp, x.why = "", err.Error() // there may be room the next time
		if !x.file && !o.full {
			o.full, said = true, fmt.Sprintf("%s: %s is silent, and so is any other that is new", err, name)
		}
	case err != nil:
		x.stamp = stamp
		text := fmt.Sprintf("the sample %s cannot be read, and is silent: %v", name, err)
		if errors.Is(err, voicehelp.ErrNoSound) {
			text = "the sample " + name + " has no sound in it, and is silent"
		}
		if x.size > 0 {
			text = fmt.Sprintf("the file of the sample %s cannot be read now (%v): what was read of it before plays on", name, err)
		}
		if text != x.why {
			x.why, said = text, text
		}
	default:
		x.stamp, x.why = stamp, ""
		x.lasts = float64(len(sound.Left)) / float64(max(1, sound.Rate))
	}
	if said != "" { // before those who wait for the sample go on: what they then look for is there
		o.mu.Unlock()
		o.log(said)
		o.mu.Lock()
	}
	close(x.busy)
	x.busy = nil
	o.mu.Unlock()
}

// hand gives the helper a sample, and waits until it has it. One that does not take it in time
// is ended, as one that hangs.
func (o *own) hand(l *voicehelp.Line, name string, sound *voicehelp.Sound) error {
	done := make(chan error, 1)
	if err := l.Hand(name, sound, func(err error) { done <- err }); err != nil {
		return err
	}
	t := time.NewTimer(o.takes)
	defer t.Stop()
	select {
	case err := <-done:
		return err
	case <-t.C:
		l.End(fmt.Errorf("they did not take a sample in %v", o.takes))
		return <-done
	}
}

// room lets samples go that were struck longest ago, until there is room for size bytes in the place of what x has,
// and gives how much that was.
func (o *own) room(l *voicehelp.Line, x *one, size int) (had int, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.line != l {
		return 0, voicehelp.ErrGone
	}
	for {
		held, n := size, 1
		for _, y := range o.have {
			if y != x && y.size > 0 {
				held, n = held+y.size, n+1
			}
		}
		if held <= voicehelp.MostHeld && n <= voicehelp.MostSamples {
			had, x.size = x.size, size
			return had, nil
		}
		oldest := ""
		for _, name := range slices.Sorted(maps.Keys(o.have)) {
			if y := o.have[name]; y != x && y.busy == nil && y.size > 0 && !y.file && time.Since(y.used) > played && (oldest == "" || y.used.Before(o.have[oldest].used)) {
				oldest = name
			}
		}
		switch {
		case oldest != "":
			delete(o.have, oldest)
			l.LetGo(oldest)
		case n > voicehelp.MostSamples:
			return 0, noRoom(fmt.Sprintf("%d samples play now, and there can be no more at once", voicehelp.MostSamples))
		default:
			return 0, noRoom(fmt.Sprintf("the samples that play now take all the room there is for them, %d MB", voicehelp.MostHeld>>20))
		}
	}
}

// after is how long after a note that strikes a sample is over another may have the sample's room: the notes that
// strike it have begun by then, and what sounds it has it still, whatever is let go.
const after = 0.05 // seconds

// piece is how many seconds a note sounds of a sample that lasts so long at its own speed, by those of its options
// that say so in the words that Sonic Pi has for it, and its slices and stretches come as: start and finish, from 0 to 1 of
// it, rate, and the times of its envelope where it says how long it is held. It goes by no others, and need not be right: what is
// let go too early sounds on, and only takes more memory than it is to.
func piece(options []lang.Option, lasts float64) float64 {
	said := func(name string, is float64) float64 {
		for _, o := range options {
			if o.Name == name {
				is = o.Value
			}
		}
		return is
	}
	part := func(x float64) float64 { return max(0, min(1, x)) }
	lasts *= math.Abs(part(said("finish", 1)) - part(said("start", 0)))
	if rate := math.Abs(said("rate", 1)); rate > 0 {
		lasts /= rate
	}
	if held := said("sustain", -1); held >= 0 {
		lasts = min(lasts, held+max(0, said("attack", 0))+max(0, said("decay", 0))+max(0, said("release", 0)))
	}
	return lasts
}

// sounds has a note of a set that is made for a file strike the sample. mu is held.
func (x *one) sounds(n voicehelp.Note) {
	if !x.file || n.At >= x.ends {
		x.slots = nil
	}
	x.file, x.last, x.used = true, n.At, time.Now()
	x.ends = max(x.ends, n.At+piece(n.Options, x.lasts))
	if !slices.Contains(x.slots, n.Slot) {
		x.slots = append(x.slots, n.Slot)
	}
}

// strike has a sample there for a note at a time of a set that is made for a file, and waits for it. What there is
// room for goes by the set's own time alone, as it is to be the same each time that the file is made: a sample is in use from
// a note that strikes it for as long as that sounds (piece), or until where it sounds is silent, and any other gives its
// room up. made waits until the sound is made as far as a time, and over reports whether a slot is silent then. why is
// what to say where the note is silent: "" where the helper is gone.
func (o *own) strike(l *voicehelp.Line, n voicehelp.Note, made func(to float64), over func(slot int, at float64) bool) (heard bool, why string) {
	name, at := n.Drum, n.At
	if l == nil {
		return false, ""
	}
	var x *one
	for {
		o.mu.Lock()
		o.of(l)
		if x = o.have[name]; x == nil {
			x = &one{}
			o.have[name] = x
		}
		wait := x.busy
		if wait == nil {
			wait = x.looked
		}
		if wait == nil {
			break // with mu
		}
		o.mu.Unlock()
		<-wait
	}
	var none noRoom
	switch {
	case x.size > 0:
		x.sounds(n)
		o.mu.Unlock()
		return true, ""
	case x.stamp != "" && x.why != "": // it cannot be read
		defer o.mu.Unlock()
		return false, x.why
	}
	x.busy, x.file, x.ends, x.slots = make(chan struct{}), true, 0, nil
	o.mu.Unlock()
	made(at)
	o.turn <- struct{}{}
	o.bringIn(l, name, x, func(size int) (int, error) {
		had, err := o.roomAt(l, x, size, at, over)
		if err == nil {
			o.mu.Lock()
			x.last, x.used = at, time.Now()
			o.mu.Unlock()
		}
		errors.As(err, &none)
		return had, err
	})
	<-o.turn
	o.mu.Lock()
	defer o.mu.Unlock()
	if x.size > 0 {
		x.sounds(n)
		return true, ""
	}
	x.file = false
	if none != "" {
		return false, "the sample " + name + " is silent where there is no room for it: " + string(none)
	}
	return false, x.why
}

// roomAt is room at a time of a set that is made for a file. The turn is held.
func (o *own) roomAt(l *voicehelp.Line, x *one, size int, at float64, over func(slot int, at float64) bool) (had int, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.line != l {
		return 0, voicehelp.ErrGone
	}
	for _, y := range o.have { // what does not sound any more, though its notes say that it may
		if y.file && y.size > 0 && at < y.ends+after && !slices.ContainsFunc(y.slots, func(slot int) bool { return !over(slot, at) }) {
			y.ends = at - after
		}
	}
	for {
		held, n := size, 1 // with those that are in use
		all, many := size, 1
		oldest := ""
		for _, name := range slices.Sorted(maps.Keys(o.have)) {
			y := o.have[name]
			if y == x || y.size == 0 {
				continue
			}
			all, many = all+y.size, many+1
			switch {
			case y.file && at < y.ends+after, y.busy != nil, !y.heard.IsZero() && time.Since(y.heard) <= played:
				held, n = held+y.size, n+1
			case oldest == "" || y.last < o.have[oldest].last:
				oldest = name
			}
		}
		switch {
		case n > voicehelp.MostSamples:
			return 0, noRoom(fmt.Sprintf("%d samples sound then, and there can be no more at once", voicehelp.MostSamples))
		case held > voicehelp.MostHeld:
			return 0, noRoom(fmt.Sprintf("the samples that sound then take all the room there is for them, %d MB", voicehelp.MostHeld>>20))
		case all <= voicehelp.MostHeld && many <= voicehelp.MostSamples:
			had, x.size = x.size, size
			return had, nil
		}
		delete(o.have, oldest) // there is one: what is in use fits
		l.LetGo(oldest)
	}
}

// done has the samples that were for a file be as any others.
func (o *own) done() {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, x := range o.have {
		x.file = false
	}
}

// ---- for a source (ahead.Keeper)

// ForAFile is ahead.FileMaker.
func (s *source) ForAFile(file bool) {
	s.turn.Lock()
	defer s.turn.Unlock()
	if s.file && !file {
		s.h.own.done()
	}
	s.file, s.unroomed, s.began = file, nil, map[int]float64{}
}

// giveForAFile is the last of Give for a set that is made for a file: a note that strikes a sample of the person's own
// waits until the voices have that, and what comes before it is given and made meanwhile. turn is held.
func (s *source) giveForAFile(notes []voicehelp.Note, upTo float64) {
	s.loading.Store(true)
	defer s.loading.Store(false)
	from := 0
	// over reports whether a slot is silent at a time, by what has been made: not where a note began in it just before, as
	// it may have been made or not
	over := func(slot int, at float64) bool {
		p, frame := s.player(), s.frame(at)-voicehelp.Block
		return p != nil && s.frame(s.began[slot]) < frame && !p.Rings(slot, frame-1)
	}
	hand := func(to int, upTo float64) {
		some := notes[from:to]
		from = to
		s.notes = append(s.notes, some...) // for a helper started again, as Give keeps them
		s.pass(some, upTo)
	}
	for i := 0; i < len(notes); i++ {
		n := notes[i]
		if n.Slot < 0 { // it changes something, in whatever slots
			continue
		}
		if !n.Own {
			s.began[n.Slot] = n.At
			continue
		}
		heard, why := s.h.own.strike(s.h.now(), n, func(at float64) {
			hand(i, at)
			s.madeTo(s.frame(at) - voicehelp.Block)
		}, over)
		if heard {
			s.began[n.Slot] = n.At
		}
		if heard {
			continue
		}
		hand(i, n.At)
		from = i + 1   // it is given to nobody
		if why == "" { // the voices are gone, and the file with them
			s.lost.Store(true)
			continue
		}
		if !s.unroomed[n.Drum] {
			if s.unroomed == nil {
				s.unroomed = map[string]bool{}
			}
			s.unroomed[n.Drum] = true
			s.mu.Lock()
			s.say(n.Line, why)
			s.mu.Unlock()
		}
	}
	hand(len(notes), upTo)
}

// madeTo waits until the sound is made as far as a frame, which it is as it is read. It waits no longer than for a
// helper that has stopped.
func (s *source) madeTo(frame int64) {
	p, was := s.player(), int64(-1)
	for still := time.Now(); p != nil && !p.Stopped() && time.Since(still) < s.h.cfg.Hangs; time.Sleep(time.Millisecond) {
		now := p.Made()
		if now >= frame || s.view.Load().closed {
			return
		}
		if now != was {
			was, still = now, time.Now()
		}
	}
}

func (s *source) Own(names []string) map[string]bool {
	if !s.h.Names().Own {
		return nil
	}
	plays := make(map[string]bool, len(names))
	for _, n := range names {
		if s.h.own.from.Fits(n) {
			plays[n] = true
		}
	}
	s.turn.Lock()
	s.unroomed = nil // said once in each run
	s.turn.Unlock()
	s.mu.Lock()
	s.own = plays
	s.mu.Unlock()
	s.h.own.look(s.h.now(), plays)
	return plays
}

func (s *source) Ready(names []string, wait time.Duration) {
	s.turn.Lock()
	file := s.file
	s.turn.Unlock()
	if file { // each is had as a note strikes it (strike)
		return
	}
	s.mu.Lock()
	names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return !s.own[n] })
	s.mu.Unlock()
	l := s.h.now()
	s.h.own.ready(l, names, false)
	if wait > 0 {
		s.h.own.wait(l, names, time.Now().Add(wait))
	}
}

// struck are the samples of the person's own that notes strike.
func struck(notes []voicehelp.Note) (names []string) {
	for i := range notes {
		if notes[i].Own && !slices.Contains(names, notes[i].Drum) {
			names = append(names, notes[i].Drum)
		}
	}
	return names
}
