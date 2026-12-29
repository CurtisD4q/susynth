package voicehost

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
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
	far   string        // the names of those whose files take long to look at
	long  int           // how many frames they have; 0: a second
	none  string        // one that has none
}

func (d *drawer) Fits(name string) bool { return name != "huge" }
func (d *drawer) Stamp(name string) (string, bool) {
	if strings.Contains(d.far, name) {
		time.Sleep(200 * time.Millisecond)
	}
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
	if name == d.none {
		return &voicehelp.Sound{Rate: rate}, nil
	}
	return &voicehelp.Sound{Rate: rate, Left: slices.Repeat([]float32{v}, cmp.Or(d.long, rate))}, nil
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
	if text := l.String(); strings.Count(text, "the sample bad cannot be read, and is silent: it is damaged") != 1 {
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
	// a file that breaks, or goes, leaves what there was of it
	for _, broken := range []func(){func() { d.set("thud", -1) }, func() { d.Lock(); delete(d.level, "thud"); d.Unlock() }} {
		broken()
		s := open(t, h)
		s.(ahead.Keeper).Own([]string{"thud"})
		s.(ahead.Keeper).Ready([]string{"thud"}, long)
		s.Give([]lang.Event{strike("a", "thud", 0)}, 10)
		if s.Render(0, 480, []string{"a"}, into, long); into[0][500] != 0.75 {
			t.Errorf("after its file broke it is at %v", into[0][500])
		}
	}
	if text := l.String(); !strings.Contains(text, "thud cannot be read now (it is damaged): what was read of it before plays on") ||
		!strings.Contains(text, "thud cannot be read now (its file is gone)") || strings.Contains(text, "still being read") {
		t.Errorf("it says %q", text)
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
	peaks, _, longest := hear(s, 0, 130, "a")
	if slices.Max(peaks) != 0 || longest > 50*time.Millisecond {
		t.Errorf("before it is read it is at %v, and a block takes %v", slices.Max(peaks), longest)
	}
	if text := l.String(); strings.Count(text, "the sample thud is still being read, and is silent until it is") != 1 {
		t.Errorf("it says %q", text)
	}
	close(d.slow)
	if peaks, _, _ = hear(s, 130*480, 50, "a"); peaks[len(peaks)-1] < 0.5 {
		t.Errorf("once it is read it is at %v", peaks[len(peaks)-1])
	}
	peaks, _, _ = hear(s, 180*480, 150, "a") // the helper ends meanwhile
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
	o.ready(l, []string{"thud"}, true)
	hold := func(name string, ago time.Duration) *one {
		x := &one{size: voicehelp.MostSample, used: time.Now().Add(-ago)}
		o.mu.Lock()
		o.have[name] = x
		o.mu.Unlock()
		return x
	}
	o.wait(l, []string{"thud"}, time.Now().Add(long))
	for i, name := range []string{"a", "b", "c"} {
		hold(name, time.Duration(3-i)*time.Hour)
	}
	if _, err := o.room(l, hold("new", 0), voicehelp.MostSample); err != nil || o.have["a"] != nil || o.have["b"] == nil {
		t.Errorf("the one struck longest ago is not let go: %v", err)
	}
	for _, name := range []string{"b", "c"} {
		hold(name, 0)
	}
	if _, err := o.room(l, hold("newer", 0), voicehelp.MostSample); err == nil {
		t.Error("room is made of what plays")
	}
}

// Room is made for a new sample as a set is run, though every file is looked at then.
func TestANewSampleTakesTheRoomOfOldOnes(t *testing.T) {
	d := &drawer{level: map[string]float32{"a": 0.1, "b": 0.2, "c": 0.3, "d": 0.4, "e": 0.5}, long: 61 << 20 / 4, far: "abcd"}
	h, l := ownHost(t, d)
	k := open(t, h).(ahead.Keeper)
	const most = time.Minute // each sample is 61 MB: on a busy computer all of them can take longer than long
	all, old := []string{"a", "b", "c", "d", "e"}, []string{"a", "b", "c", "d"}
	for n := range 5 {
		k.Own(all)
		k.Ready(old, most)
		h.own.mu.Lock()
		for _, x := range h.own.have { // half a minute and more goes by
			x.used = x.used.Add(-played - time.Second)
		}
		h.own.mu.Unlock()
		k.Own(all)
		k.Ready([]string{"e"}, most)
		h.own.mu.Lock()
		x := h.own.have["e"]
		there := x != nil && x.size > 0
		delete(h.own.have, "e")
		h.now().LetGo("e")
		h.own.mu.Unlock()
		if !there {
			t.Fatalf("run %d: there is room to make, and it is not made: %s", n, l)
		}
	}
	// where all of them play there is none, and that is said once in a run
	k.Own(all)
	k.Ready(all, most)
	k.Ready(all, most)
	if text := l.String(); strings.Count(text, "take all the room there is for them, 256 MB") != 1 {
		t.Errorf("it says %q", text)
	}
}

// Who waits for a sample that cannot be had is told so before the wait is over, however long the telling takes.
func TestWhatIsSaidOfASampleIsSaidBeforeTheWaitIsOver(t *testing.T) {
	l := &logs{}
	h := New(Config{Name: "the test module's voices", Program: func() (string, error) { return helper, nil }, Hangs: 300 * time.Millisecond,
		Samples: &drawer{level: map[string]float32{"bad": -1}}, Log: func(text string) {
			time.Sleep(100 * time.Millisecond)
			l.log(text)
		}})
	t.Cleanup(h.Close)
	k := open(t, h).(ahead.Keeper)
	k.Own([]string{"bad"})
	k.Ready([]string{"bad"}, long)
	if text := l.String(); !strings.Contains(text, "the sample bad cannot be read") {
		t.Errorf("once it is waited for it says %q", text)
	}
}

// Past the most there may be, the number is the reason, in one line for all.
func TestMoreSamplesThanThereMayBe(t *testing.T) {
	d := &drawer{level: map[string]float32{}, long: 10}
	var all []string
	for i := range voicehelp.MostSamples + 20 {
		all = append(all, fmt.Sprintf("s%d", i))
		d.level[all[i]] = 0.5
	}
	h, l := ownHost(t, d)
	k := open(t, h).(ahead.Keeper)
	k.Own(all)
	k.Ready(all, 10*long)
	if text := l.String(); strings.Count(text, "1024 samples play now, and there can be no more at once") != 1 || strings.Contains(text, "MB") {
		t.Errorf("it says %q", text)
	}
}

// A helper that says nothing of a sample it is handed is ended, and holds up no other for good.
func TestAHelperThatTakesNoSample(t *testing.T) {
	l := &logs{}
	h := New(Config{Name: "the test module's voices", Program: func() (string, error) { return liar, nil }, Log: l.log, Samples: &drawer{level: map[string]float32{"a": 1, "b": 1}}})
	t.Cleanup(h.Close)
	h.own.takes = 100 * time.Millisecond
	k := open(t, h).(ahead.Keeper)
	k.Own([]string{"a", "b"})
	began := time.Now()
	k.Ready([]string{"a", "b"}, long)
	took := time.Since(began)
	for end := time.Now().Add(long); time.Now().Before(end) && !strings.Contains(l.String(), "100ms"); time.Sleep(10 * time.Millisecond) {
	}
	if took > long/2 || !strings.Contains(l.String(), "they did not take a sample in 100ms") {
		t.Errorf("after %v it says %q", took, l)
	}
}

// forAFile makes so many seconds of a set for a file: its notes are given a quarter of a second ahead of what is
// read, as ahead.Player does. It gives the loudest of each 10 ms of a part, and what was said.
func forAFile(t *testing.T, h *Host, names []string, notes []lang.Event, seconds float64, part string) (peaks []float32, said []lang.Event) {
	t.Helper()
	s := open(t, h).(*source)
	defer s.Close()
	s.ForAFile(true)
	s.Own(names)
	s.Ready(names, long)
	given, read := make(chan float64, 1), make(chan float64, 1<<16)
	go func() {
		defer close(given)
		for up, i := 0.0, 0; up < seconds; {
			for now := range read {
				if up < now+0.25 {
					break
				}
			}
			up += 0.25
			j := i
			for j < len(notes) && notes[j].At < up {
				j++
			}
			s.Give(slices.Clone(notes[i:j]), up)
			i = j
		}
	}()
	const n = 480
	into := [][]float32{make([]float32, 2*n)}
	for f := int64(0); float64(f) < (seconds-0.5)*rate; f += n {
		read <- float64(f) / rate
		if s.Render(f, n, []string{part}, into, 4*time.Second) {
			t.Fatalf("missed at %.2f s: %+v", float64(f)/rate, s.Said())
		}
		peaks = append(peaks, slices.Max(into[0]))
	}
	for range 200 {
		read <- seconds
	}
	<-given
	return peaks, s.Said()
}

// A file has every sample that there is room for by the set's own time, however fast it is made: more than there may
// be at once, one after another, are all heard.
func TestAFileHasMoreSamplesThanThereMayBeAtOnce(t *testing.T) {
	d := &drawer{level: map[string]float32{}, long: 480}
	var names []string
	var notes []lang.Event
	for i := range voicehelp.MostSamples + 60 {
		name := fmt.Sprintf("s%d", i)
		names, d.level[name] = append(names, name), 0.5
		notes = append(notes, strike("a", name, float64(i)*0.08))
	}
	h, l := ownHost(t, d)
	peaks, said := forAFile(t, h, names, notes, float64(len(notes))*0.08+1, "a")
	silent := 0
	for i := range notes {
		if peaks[i*8] < 0.4 {
			silent++
		}
	}
	if silent > 0 || len(said) > 0 || strings.Contains(l.String(), "silent") {
		t.Errorf("%d of %d are silent; it is said %+v, and %q", silent, len(notes), said, l)
	}
}

// Those that sound together and are more than there is room for are named, and are the same each time.
func TestAFileNamesTheSamplesThereIsNoRoomFor(t *testing.T) {
	d := &drawer{level: map[string]float32{}, long: 61 << 20 / 4}
	names := []string{"a", "b", "c", "d", "e", "f"}
	var notes []lang.Event
	for i := range 12 {
		name := names[i%6]
		d.level[name] = 0.1
		ev := strike(name, name, float64(i)*0.2)
		ev.Line = i%6 + 1
		notes = append(notes, ev)
	}
	h, _ := ownHost(t, d)
	tried := open(t, h).(ahead.Keeper) // the set is tried first, which has some there already
	tried.Own(names)
	tried.Ready(names[:2], long)
	for n := range 3 {
		var got []string
		_, said := forAFile(t, h, names, notes, 4, "a")
		for _, ev := range said {
			got = append(got, fmt.Sprint(ev.Line, " ", ev.Text))
		}
		const why = " is silent where there is no room for it: the samples that sound then take all the room there is for them, 256 MB"
		if want := []string{"5 the sample e" + why, "6 the sample f" + why}; !slices.Equal(got, want) {
			t.Errorf("render %d: it is said %q", n, got)
		}
	}
}

// A sample takes room for as long as it sounds, and not for as long as it is: by what a note says of the piece it plays, and
// where it says nothing that is known here, by when it is silent.
func TestAFileHasPiecesOfLongSamples(t *testing.T) {
	d := &drawer{level: map[string]float32{}, long: 61 << 20 / 4}
	names := []string{"a", "b", "c", "d", "e", "f", "g"}
	for _, n := range names {
		d.level[n] = 0.1
	}
	for what, options := range map[string][]lang.Option{
		"a piece":      {{Name: "start", Value: 0.5}, {Name: "finish", Value: 0.502}},
		"its envelope": {{Name: "sustain", Value: 0.1}, {Name: "release", Value: 0.2}},
		"its silence":  {{Name: "frames", Value: 9600}},
	} {
		var notes []lang.Event
		for i, name := range names {
			ev := strike(name[:1], name, float64(i))
			ev.Options = options
			notes = append(notes, ev)
		}
		h, _ := ownHost(t, d)
		for _, part := range []string{"e", "g"} { // four fit: these are the first that did not, and the last
			peaks, said := forAFile(t, h, names, notes, 8, part)
			at := 100*slices.Index(names, part) + 5
			if len(said) > 0 || peaks[at] < 0.09 {
				t.Errorf("%s: %s is at %v, and it is said %+v", what, part, peaks[at], said)
			}
		}
		h.Close()
	}
}

func TestHowLongAPieceSounds(t *testing.T) {
	for want, options := range map[float64]string{160: "", 80: "finish 0.5", 320: "rate 0.5", 40: "start 0.75 rate -1", 16: "start 0.3 finish 0.1 rate 2", 3: "attack 1 release 1 sustain 1", 159: "sustain 159", 161: "",
		20: "finish 7 start -3 rate 8"} {
		var all []lang.Option
		f := strings.Fields(options)
		for i := 0; i+1 < len(f); i += 2 {
			v, _ := strconv.ParseFloat(f[i+1], 64)
			all = append(all, lang.Option{Name: f[i], Value: v})
		}
		lasts := 160.0
		if want == 161 {
			lasts = 161
		}
		if got := piece(all, lasts); math.Abs(got-want) > 1e-9 {
			t.Errorf("%q: %v s, want %v", options, got, want)
		}
	}
}

// Making a file waits for as long as a sample is being read, which may be longer than notes are waited for.
func TestAFileWaitsForASampleThatIsSlowToRead(t *testing.T) {
	d := &drawer{level: map[string]float32{"a": 0.5}, slow: make(chan struct{})}
	h, _ := ownHost(t, d)
	s := open(t, h).(*source)
	s.ForAFile(true)
	s.Own([]string{"a"})
	go s.Give([]lang.Event{strike("a", "a", 0)}, 1)
	time.AfterFunc(700*time.Millisecond, func() { close(d.slow) })
	into := [][]float32{make([]float32, 960)}
	began := time.Now()
	for !s.loading.Load() && time.Since(began) < long {
		time.Sleep(time.Millisecond)
	}
	if s.Render(0, 480, []string{"a"}, into, 200*time.Millisecond) || into[0][500] < 0.4 {
		t.Errorf("after %v it is missed, or silent: %v", time.Since(began), into[0][500])
	}
}

// What cannot be had is said, at its line: one that is damaged, one with nothing in it. And a helper that takes no
// sample ends the file, with what it did.
func TestAFileSaysWhatFailed(t *testing.T) {
	d := &drawer{level: map[string]float32{"bad": -1, "none": 0.5}}
	h, _ := ownHost(t, d)
	d.none = "none"
	bad, none := strike("a", "bad", 0.1), strike("a", "none", 0.2)
	bad.Line, none.Line = 3, 4
	_, said := forAFile(t, h, []string{"bad", "none"}, []lang.Event{bad, none, strike("a", "bad", 0.3)}, 1, "a")
	if got, want := fmt.Sprintln(len(said), said[0].Line, said[0].Text, said[1].Line, said[1].Text), "2 3 the sample bad cannot be read, and is silent: it is damaged 4 the sample none has no sound in it, and is silent"; strings.Join(strings.Fields(got), " ") != want {
		t.Errorf("it is said %q", got)
	}

	h = New(Config{Name: "the test module's voices", Program: func() (string, error) { return liar, nil }, Log: func(string) {}, Samples: &drawer{level: map[string]float32{"a": 1}}})
	t.Cleanup(h.Close)
	h.own.takes = 300 * time.Millisecond
	s := open(t, h).(*source)
	s.ForAFile(true)
	s.Own([]string{"a"})
	go s.Give([]lang.Event{strike("a", "a", 0)}, 1)
	time.Sleep(50 * time.Millisecond)
	if !s.Render(0, 480, []string{"a"}, [][]float32{make([]float32, 960)}, 100*time.Millisecond) || s.Stopped() != "they did not take a sample in 300ms" {
		t.Errorf("a helper that takes none: %q", s.Stopped())
	}
}
