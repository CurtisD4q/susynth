package voicehost

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/voicehelp"
)

// drawer is a folder of samples: each a second of one level.
type drawer struct {
	sync.Mutex
	level map[string]float32
	reads []string
	slow  chan struct{} // where there is one, each reading waits for it
}

func (d *drawer) Fits(name string) bool { return name != "huge" }
func (d *drawer) Stamp(name string) (string, bool) {
	d.Lock()
	defer d.Unlock()
	v, ok := d.level[name]
	return time.Duration(v * 1e9).String(), ok
}

func (d *drawer) Read(name string) (*voicehelp.Sound, error) {
	d.Lock()
	v, slow := d.level[name], d.slow
	d.reads = append(d.reads, name)
	d.Unlock()
	if slow != nil {
		<-slow
	}
	if v < 0 {
		return nil, errors.New("it is damaged")
	}
	return &voicehelp.Sound{Rate: rate, Left: slices.Repeat([]float32{v}, rate)}, nil
}

func (d *drawer) set(name string, level float32) {
	d.Lock()
	defer d.Unlock()
	d.level[name] = level
}

func (d *drawer) read() []string {
	d.Lock()
	defer d.Unlock()
	return slices.Clone(d.reads)
}

func ownHost(t *testing.T, d *drawer) (*Host, *logs) {
	t.Helper()
	l := &logs{}
	h := New(Config{Name: "the test module's voices", Program: func() (string, error) { return helper, nil }, Log: l.log, Hangs: 300 * time.Millisecond, Samples: d})
	t.Cleanup(h.Close)
	return h, l
}

func strike(part, name string, at float64) lang.Event {
	ev := note(part, name, at, 0)
	ev.Drum = name
	return ev
}

const long = 5 * time.Second

// A sample of the person's own is the helper's to sound, though it has one of that name, through the effects
// it is in; one whose file has changed is another when the set is run again, and is read no
// more than that; one that is gone is let go.
func TestTheirOwnSamplesAreHandedOver(t *testing.T) {
	d := &drawer{level: map[string]float32{"thud": 0.5, "bad": -1}}
	h, l := ownHost(t, d)
	s := open(t, h)
	k := s.(ahead.Keeper)
	if plays := k.Own([]string{"thud", "bad", "huge"}); !plays["thud"] || !plays["bad"] || plays["huge"] {
		t.Fatalf("it plays %v", plays)
	}
	k.Ready([]string{"thud", "bad", "huge", "nosuch"}, long)
	s.Give([]lang.Event{
		{Kind: lang.EventEffect, ID: 1, Voice: "times", Options: []lang.Option{{Name: "by", Value: 0.5}}},
		{At: 0, Kind: lang.EventNote, Part: "a", Voice: "thud", Drum: "thud", Into: 1, Line: 2}, strike("b", "thud", 0), strike("c", "bad", 0)}, 10)
	time.Sleep(100 * time.Millisecond) // it is made ahead
	for part, want := range map[string]float32{"a": 0.25, "b": 0.5, "c": 0} {
		into := [][]float32{make([]float32, 960)}
		if s.Render(0, 480, []string{part}, into, long); into[0][500] != want {
			t.Errorf("%s is at %v, and not %v", part, into[0][500], want)
		}
	}
	if text := l.String(); strings.Count(text, "bad cannot be played: it is damaged") != 1 {
		t.Errorf("it says %q", text)
	}
	k.Own([]string{"thud", "bad"}) // run again: nothing is read twice
	k.Ready([]string{"thud", "bad"}, long)
	if got := d.read(); !slices.Equal(got, []string{"thud", "bad"}) && !slices.Equal(got, []string{"bad", "thud"}) {
		t.Errorf("read are %v", got)
	}
	d.set("thud", 0.75)
	again := open(t, h)
	again.(ahead.Keeper).Own([]string{"thud"})
	again.(ahead.Keeper).Ready([]string{"thud"}, long)
	again.Give([]lang.Event{strike("a", "thud", 0)}, 10)
	into := [][]float32{make([]float32, 960)}
	if again.Render(0, 480, []string{"a"}, into, long); into[0][500] != 0.75 {
		t.Errorf("after its file has changed it is at %v", into[0][500])
	}
	again.(ahead.Keeper).Own(nil)
	h.own.mu.Lock()
	defer h.own.mu.Unlock()
	if len(h.own.have) != 0 {
		t.Errorf("there are none, and the helper has %d", len(h.own.have))
	}
}

// One that takes long to read is silent until it is there, holds up nothing meanwhile, and is then
// heard; and a helper that is started again is handed it anew.
func TestTheirOwnSampleThatIsSlowToRead(t *testing.T) {
	d := &drawer{level: map[string]float32{"thud": 0.5}, slow: make(chan struct{})}
	h, l := ownHost(t, d)
	s := open(t, h)
	began := time.Now()
	s.(ahead.Keeper).Own([]string{"thud"})
	s.(ahead.Keeper).Ready([]string{"thud"}, 0)
	var notes []lang.Event
	for i := range 40 {
		notes = append(notes, strike("a", "thud", float64(i)/4), note("b", "steady", float64(i)*20, 1))
	}
	notes = slices.DeleteFunc(notes, func(ev lang.Event) bool { return ev.At > 11 })
	notes = append(notes, note("b", "dies", 1.9, 1))
	slices.SortStableFunc(notes, func(a, b lang.Event) int { return int(1000 * (a.At - b.At)) })
	s.Give(notes, 11)
	if took := time.Since(began); took > 200*time.Millisecond {
		t.Errorf("to be given it takes %v", took)
	}
	peaks, _, longest := hear(s, 0, 70, "a")
	if slices.Max(peaks) != 0 || longest > 50*time.Millisecond {
		t.Errorf("before it is read it is at %v, and a block takes %v", slices.Max(peaks), longest)
	}
	if said := s.Said(); len(said) == 0 || !strings.Contains(said[0].Text, "not read yet") {
		t.Errorf("it says %v", said)
	}
	close(d.slow)
	if peaks, _, _ = hear(s, 70*480, 100, "a"); peaks[len(peaks)-1] < 0.5 {
		t.Errorf("once it is read it is at %v", peaks[len(peaks)-1])
	}
	peaks, _, _ = hear(s, 170*480, 150, "a") // the helper ends meanwhile
	if peaks[len(peaks)-1] < 0.5 || !strings.Contains(l.String(), "started again") {
		t.Errorf("after the helper ended it is at %v: %s", peaks[len(peaks)-1], l)
	}
}

// There is a most of what a helper holds: those struck longest ago are let go, and none that
// plays now.
func TestThereIsAMostOfTheirSamples(t *testing.T) {
	h, _ := ownHost(t, &drawer{level: map[string]float32{"thud": 0.5}})
	open(t, h)
	o, l := h.own, h.now()
	o.ready(l, []string{"thud"})
	hold := func(name string, ago time.Duration) *one {
		x := &one{size: voicehelp.MostSample, used: time.Now().Add(-ago)}
		o.mu.Lock()
		o.have[name] = x
		o.mu.Unlock()
		return x
	}
	for _, b := range o.ready(l, []string{"thud"}) {
		<-b
	}
	for i, name := range []string{"a", "b", "c"} {
		hold(name, time.Duration(3-i)*time.Hour)
	}
	if err := o.room(l, hold("new", 0), voicehelp.MostSample); err != nil || o.have["a"] != nil || o.have["b"] == nil {
		t.Errorf("the one struck longest ago is not let go: %v", err)
	}
	for _, name := range []string{"b", "c"} {
		hold(name, 0)
	}
	if err := o.room(l, hold("newer", 0), voicehelp.MostSample); err == nil {
		t.Error("room is made of what plays")
	}
}
