package voicehost

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/CurtisD4q/susynth/internal/synth"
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
	struck bool   // by a note
	why    string // what was said of why it is not there, or not as its file is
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
	stamp, ok := o.from.Stamp(name)
	var sound *voicehelp.Sound
	err := errors.New("its file is gone")
	if ok {
		sound, err = o.from.Read(name)
	}
	had := 0
	if err == nil {
		had, err = o.room(l, x, sound.Size())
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
	var room noRoom
	switch {
	case errors.Is(err, voicehelp.ErrGone): // that is said by the host, and the next helper is handed it anew
	case errors.As(err, &room):
		x.stamp, x.why = "", err.Error() // there may be room the next time
		if !o.full {
			o.full, said = true, fmt.Sprintf("%s: %s is silent, and so is any other that is new", err, name)
		}
	case err != nil:
		x.stamp = stamp
		text := fmt.Sprintf("the sample %s cannot be read, and is silent: %v", name, err)
		if x.size > 0 {
			text = fmt.Sprintf("the file of the sample %s cannot be read now (%v): what was read of it before plays on", name, err)
		}
		if text != x.why {
			x.why, said = text, text
		}
	default:
		x.stamp, x.why = stamp, ""
	}
	close(x.busy)
	x.busy = nil
	o.mu.Unlock()
	if said != "" {
		o.log(said)
	}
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
			if y := o.have[name]; y != x && y.busy == nil && y.size > 0 && time.Since(y.used) > played && (oldest == "" || y.used.Before(o.have[oldest].used)) {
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

// ---- for a source (ahead.Keeper)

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
	s.mu.Lock()
	s.own = plays
	s.mu.Unlock()
	s.h.own.look(s.h.now(), plays)
	return plays
}

func (s *source) Ready(names []string, wait time.Duration) {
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
