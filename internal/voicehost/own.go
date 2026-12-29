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
	from Samples
	log  func(string)
	turn chan struct{} // held by who reads one: a long one is much memory

	mu   sync.Mutex
	line *voicehelp.Line // whose they are
	have map[string]*one
}

// one is a sample the helper has, or that is on its way.
type one struct {
	stamp string        // as it was read
	size  int           // what the helper holds of it: 0 is nothing
	busy  chan struct{} // closed when it is there, or is not coming; nil: neither is waited for
	used  time.Time
	why   string // what was said of why it is not there
}

func newOwn(from Samples, log func(string)) *own {
	return &own{from: from, log: log, turn: make(chan struct{}, 1)}
}

// of has what there is be the helper's of l: another has none yet. mu is held.
func (o *own) of(l *voicehelp.Line) {
	if o.line != l {
		o.line, o.have = l, map[string]*one{}
	}
}

// ready has samples handed to the helper of l where it has not got them, and gives what
// says of each on its way that it is there.
func (o *own) ready(l *voicehelp.Line, names []string) (busy []chan struct{}) {
	if l == nil || len(names) == 0 {
		return nil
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
		x.used = time.Now()
		if x.busy != nil {
			busy = append(busy, x.busy)
		}
	}
	return busy
}

// look has each sample that the helper of l has read again if it has changed, and lets go of
// those there are no more. there are those there are.
func (o *own) look(l *voicehelp.Line, there map[string]bool) {
	if l == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.of(l)
	for name, x := range o.have {
		switch {
		case x.busy != nil:
		case !there[name]:
			delete(o.have, name)
			l.LetGo(name)
		default:
			x.busy = make(chan struct{})
			go o.bring(l, name, x)
		}
	}
}

// bring reads a sample, if it is another than the helper has, and hands it over. x is busy.
func (o *own) bring(l *voicehelp.Line, name string, x *one) {
	o.turn <- struct{}{}
	defer func() { <-o.turn }()
	stamp, ok := o.from.Stamp(name)
	if ok && stamp == x.stamp { // no other changes it while x is busy
		o.settle(x, func() {})
		return
	}
	var sound *voicehelp.Sound
	err := errors.New("its file is gone")
	if ok {
		sound, err = o.from.Read(name)
	}
	if err == nil {
		if err = o.room(l, x, sound.Size()); err != nil {
			stamp = "" // there may be room the next time
		}
	}
	if err == nil {
		done := make(chan error, 1)
		if err = l.Hand(name, sound, func(err error) { done <- err }); err == nil {
			err = <-done
		}
	}
	if errors.Is(err, voicehelp.ErrGone) { // that is said by the host, and the next helper is handed it anew
		o.settle(x, func() {})
		return
	}
	said := ""
	o.settle(x, func() {
		x.stamp = stamp
		if err == nil {
			x.why = ""
			return
		}
		if why := err.Error(); why != x.why {
			x.why, said = why, why
		}
	})
	if said != "" {
		o.log(fmt.Sprintf("the sample %s cannot be played: %s", name, said))
	}
}

func (o *own) settle(x *one, change func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	change()
	close(x.busy)
	x.busy = nil
}

// room lets samples go that were struck longest ago, until there is room for size bytes in the place of what x has.
func (o *own) room(l *voicehelp.Line, x *one, size int) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.line != l {
		return voicehelp.ErrGone
	}
	for {
		held, n := size, 1
		for _, y := range o.have {
			if y != x && y.size > 0 {
				held, n = held+y.size, n+1
			}
		}
		if held <= voicehelp.MostHeld && n <= voicehelp.MostSamples {
			x.size = size
			return nil
		}
		oldest := ""
		for _, name := range slices.Sorted(maps.Keys(o.have)) {
			if y := o.have[name]; y != x && y.busy == nil && y.size > 0 && time.Since(y.used) > played && (oldest == "" || y.used.Before(o.have[oldest].used)) {
				oldest = name
			}
		}
		if oldest == "" {
			return fmt.Errorf("the samples that play now take all the room there is for them, %d MB", voicehelp.MostHeld>>20)
		}
		delete(o.have, oldest)
		l.LetGo(oldest)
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
	busy := s.h.own.ready(s.h.now(), names)
	if wait <= 0 || len(busy) == 0 {
		return
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	for _, b := range busy {
		select {
		case <-b:
		case <-t.C:
			return
		}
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
