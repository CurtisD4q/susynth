package engine

import (
	"fmt"
	"testing"

	"github.com/susynth/susynth-glicol/internal/plugin"
)

// fakeHost is a plug-in host that plays a steady 0.25 while any note is
// held, switching on the frame it is told to, and writes down what it is
// asked.
type fakeHost struct {
	status map[string]plugin.Status
	log    []string
	pos    int64
	evs    map[string][]fakeEv
	held   map[string]int
	out    map[string][]float32
	quiet  int
	vels   []float64 // how hard each note was begun
}

type fakeEv struct {
	at int
	d  int
}

func newFakeHost() *fakeHost {
	return &fakeHost{status: map[string]plugin.Status{}, evs: map[string][]fakeEv{}, held: map[string]int{}, out: map[string][]float32{}}
}

func (f *fakeHost) Want(name string)                 {}
func (f *fakeHost) Preset(name, path string)         {}
func (f *fakeHost) Status(name string) plugin.Status { return f.status[name] }
func (f *fakeHost) Quiet()                           { f.quiet++; clear(f.held) }
func (f *fakeHost) Out(name string) []float32        { return f.out[name] }
func (f *fakeHost) Note(name string, on bool, key int, vel float64, at int) {
	d, w := -1, "off"
	if on {
		d, w = 1, "on"
		f.vels = append(f.vels, vel)
	}
	f.log = append(f.log, fmt.Sprintf("%s %s %d @%d", name, w, key, f.pos+int64(at)))
	f.evs[name] = append(f.evs[name], fakeEv{at, d})
}
func (f *fakeHost) Set(name, param string, v float64, at int) {
	f.log = append(f.log, fmt.Sprintf("%s %s=%g @%d", name, param, v, f.pos+int64(at)))
}
func (f *fakeHost) Tick(n int) {
	for name, st := range f.status {
		if st != plugin.Ready {
			delete(f.out, name)
			continue
		}
		buf := make([]float32, 2*n)
		for i := 0; i < n; i++ {
			for _, e := range f.evs[name] {
				if e.at == i {
					f.held[name] += e.d
				}
			}
			if f.held[name] > 0 {
				buf[2*i], buf[2*i+1] = 0.25, 0.25
			}
		}
		f.evs[name] = nil
		f.out[name] = buf
	}
	f.pos += int64(n)
}

func plugHit(at int64, track, name string, note float64, gate int) Hit {
	h := hit(at, track, "60")
	h.Params.Note, h.Params.Gain, h.Gate = note, 1, gate
	h.Plugin = &PluginNote{Name: name, Velocity: 0.8, Sets: map[string]float64{"cutoff": 0.5}}
	return h
}

// span is the first and last frames that sound.
func span(buf []float32) (first, last int) {
	first, last = -1, -1
	for i := 0; i < len(buf)/2; i++ {
		if buf[2*i] != 0 {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	return
}

// A plug-in's note starts and ends on its own sample, with its parameter
// changes, and its sound comes out in the mix.
func TestPluginNotesLandOnTheSample(t *testing.T) {
	f := newFakeHost()
	f.status["Dexed"] = plugin.Ready
	e := New()
	e.SetPlugins(f)
	e.Play()
	e.ThreadStarted("keys", true)
	e.Schedule(plugHit(1234, "keys", "Dexed", 64.2, 3000))
	out := renderSecs(e, 0.2)
	want := []string{"Dexed cutoff=0.5 @1234", "Dexed on 64 @1234", "Dexed off 64 @4234"}
	if fmt.Sprint(f.log) != fmt.Sprint(want) {
		t.Fatalf("got %v\nwant %v", f.log, want)
	}
	first, last := span(out)
	lat := Latency()
	if first != 1234+lat || last < 4233+lat || last > 4233+lat+2*lat {
		t.Errorf("sound from %d to %d, want from %d to about %d", first, last, 1234+lat, 4233+lat)
	}
}

// The same key played again ends the note that was held before starting
// the new one, and leaves a single ending for it.
func TestPluginRetrigger(t *testing.T) {
	f := newFakeHost()
	f.status["Dexed"] = plugin.Ready
	e := New()
	e.SetPlugins(f)
	e.Play()
	a, b := plugHit(100, "keys", "Dexed", 60, 5000), plugHit(1100, "keys", "Dexed", 60, 500)
	a.Plugin.Sets, b.Plugin.Sets = nil, nil
	e.Schedule(a, b)
	renderSecs(e, 0.2)
	want := []string{"Dexed on 60 @100", "Dexed off 60 @1100", "Dexed on 60 @1100", "Dexed off 60 @1600"}
	if fmt.Sprint(f.log) != fmt.Sprint(want) {
		t.Fatalf("got %v\nwant %v", f.log, want)
	}
}

// A plug-in's sound belongs to the track that plays it: muting the track
// silences it, and it is in that track's stem and no other.
func TestPluginSoundFollowsItsTrack(t *testing.T) {
	play := func(mute bool, only string) float64 {
		f := newFakeHost()
		f.status["Dexed"] = plugin.Ready
		e := New()
		e.SetPlugins(f)
		e.Play()
		e.OnlyTrack(only)
		e.ThreadStarted("keys", true)
		e.ThreadStarted("drums", true)
		e.Schedule(plugHit(0, "keys", "Dexed", 60, 20000))
		e.Render(480)
		if mute {
			e.SilenceTrack("keys")
		}
		renderSecs(e, 0.1) // let the gain settle
		return rmsOf(renderSecs(e, 0.1))
	}
	if play(false, "") == 0 {
		t.Fatal("the plug-in should sound")
	}
	if v := play(true, ""); v != 0 {
		t.Errorf("a muted track's plug-in still sounds: %v", v)
	}
	if play(false, "keys") == 0 {
		t.Error("the plug-in should be in its track's stem")
	}
	if v := play(false, "drums"); v != 0 {
		t.Errorf("the plug-in is in another track's stem: %v", v)
	}
}

// While a plug-in loads its notes are skipped; one that will not load is
// played by the stand-in synth; with no host at all the stand-in plays.
func TestPluginPendingAndFailed(t *testing.T) {
	play := func(st plugin.Status, host bool) (float64, []string) {
		f := newFakeHost()
		f.status["Dexed"] = st
		e := New()
		if host {
			e.SetPlugins(f)
		}
		e.Play()
		e.Schedule(plugHit(0, "keys", "Dexed", 60, 20000))
		return rmsOf(renderSecs(e, 0.2)), f.log
	}
	// the note is skipped; the control it set is passed on, to be made when
	// the plug-in is ready
	if v, log := play(plugin.Pending, true); v != 0 || fmt.Sprint(log) != "[Dexed cutoff=0.5 @0]" {
		t.Errorf("a loading plug-in's note should be skipped: %v %v", v, log)
	}
	if v, log := play(plugin.Failed, true); v == 0 || len(log) != 0 {
		t.Errorf("the stand-in should play for a failed plug-in: %v %v", v, log)
	}
	if v, _ := play(plugin.Ready, false); v == 0 {
		t.Error("the stand-in should play when there is no host")
	}
}

func TestStopQuietsPlugins(t *testing.T) {
	f := newFakeHost()
	f.status["Dexed"] = plugin.Ready
	e := New()
	e.SetPlugins(f)
	e.Play()
	e.Schedule(plugHit(0, "keys", "Dexed", 60, 480000))
	e.Render(480)
	e.Stop()
	e.Render(480)
	if f.quiet != 1 {
		t.Fatalf("Stop should end the plug-ins' notes once, did %d times", f.quiet)
	}
	e.Render(480)
	if out := f.out["Dexed"]; out[0] != 0 {
		t.Error("the note is still held after Stop")
	}
	e.Schedule(Hit{At: e.samples, PluginSet: &PluginSet{Name: "Dexed", Sets: map[string]float64{"gain": 1}}})
	e.Render(480)
	if got := f.log[len(f.log)-1]; got != fmt.Sprintf("Dexed gain=1 @%d", e.samples-480) {
		t.Errorf("a parameter change alone: %q", got)
	}
}
