package engine

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/internal/synth/sfztest"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// toneFeed plays one chain: a steady value, so levels are easy to read.
type toneFeed struct {
	names []string
	level float32
	bufs  [][]float32
}

func (f *toneFeed) Chains(_ int64, n int) ([]string, [][]float32) {
	f.bufs = f.bufs[:0]
	for range f.names {
		b := make([]float32, 2*n)
		for i := range b {
			b[i] = f.level
		}
		f.bufs = append(f.bufs, b)
	}
	return f.names, f.bufs
}

func last(s []float32) float64 { return float64(s[len(s)-1]) }

func TestChainsReachTheMixAtGlicolsLevel(t *testing.T) {
	e := New()
	f := &toneFeed{names: []string{"lead"}, level: 0.25}
	e.SetChains(f)
	e.Play()
	var out []float32
	for i := 0; i < 20; i++ { // past the limiter's look-ahead
		out = e.Render(480)
	}
	if got := last(out); math.Abs(got-0.25) > 0.002 {
		t.Fatalf("a chain at 0.25 leaves the master at %v", got)
	}
	v := e.Snapshot()
	if len(v.Tracks) != 1 || v.Tracks[0].Name != "lead" {
		t.Fatalf("tracks: %+v", v.Tracks)
	}
	id := v.Tracks[0].ID

	// Muting the track silences the chain; the gain glides, so give it time.
	e.ToggleMute(id)
	for i := 0; i < 20; i++ {
		out = e.Render(480)
	}
	if got := last(out); math.Abs(got) > 1e-4 {
		t.Fatalf("a muted chain still sounds: %v", got)
	}
	e.ToggleMute(id)

	// A second chain is a second track, and the two add up.
	f.names = []string{"lead", "bass"}
	for i := 0; i < 20; i++ {
		out = e.Render(480)
	}
	if got := last(out); math.Abs(got-0.5) > 0.004 {
		t.Fatalf("two chains at 0.25 leave the master at %v", got)
	}
	if v := e.Snapshot(); len(v.Tracks) != 2 {
		t.Fatalf("tracks: %+v", v.Tracks)
	}

	// A chain that is gone ends its track, once a bar has passed.
	f.names = []string{"bass"}
	for i := 0; i < 1000; i++ {
		e.Render(480)
	}
	if v := e.Snapshot(); len(v.Tracks) != 1 || v.Tracks[0].Name != "bass" {
		t.Fatalf("tracks after lead ended: %+v", v.Tracks)
	}
}

// noteFeed is a toneFeed that also plays notes, once each, on the frames
// asked for.
type noteFeed struct {
	toneFeed
	at    int64 // the sample of the last Chains call
	n     int
	plays []Played
	out   []ChainNote
}

func (f *noteFeed) Chains(at int64, n int) ([]string, [][]float32) {
	f.at, f.n = at, n
	return f.toneFeed.Chains(at, n)
}

func (f *noteFeed) Notes() []ChainNote {
	f.out = f.out[:0]
	for _, p := range f.plays {
		if p.At >= f.at && p.At < f.at+int64(f.n) {
			f.out = append(f.out, ChainNote{Chain: p.Chain, Frame: int(p.At - f.at), Note: p.Note, Voice: p.Voice, Length: p.Length, Level: p.Level, Drum: p.Drum})
		}
	}
	return f.out
}

func TestChainNotesReachTheRoll(t *testing.T) {
	e := New()
	e.SetBPM(120)
	beat := int64(SampleRate / 2)
	f := &noteFeed{toneFeed: toneFeed{names: []string{"lead", "drums"}, level: 0.1}, plays: []Played{
		{Chain: "lead", At: 1000, Note: 60, Voice: "sawsynth", Length: 5},
		{Chain: "lead", At: 1000 + beat, Note: 64, Voice: "sawsynth", Length: 5},
		{Chain: "lead", At: 1000 + 2*beat, Note: 67, Voice: "squsynth", Length: 0.1},
		{Chain: "drums", At: 2000, Voice: "bd", Drum: "bd"},
		{Chain: "drums", At: 3000, Voice: "sp:808cp", Drum: "808cp"},
	}}
	e.SetChains(f)
	e.Play()
	for range 3*beat/480 + 1 {
		e.Render(480)
	}
	v := e.Roll(10, 1)
	type rn struct {
		at, end int64
		note    float64
		drum    string
		name    string
	}
	var got []rn
	for _, n := range v.Notes {
		got = append(got, rn{n.At, n.End, n.Note, n.Drum, n.Name})
	}
	want := []rn{
		{1000, 1000 + beat, 60, "", "lead"}, // ended by the next note
		{2000, 2000 + SampleRate/20, 0, "bd", "drums"},
		{3000, 3000 + SampleRate/20, 0, "808cp", "drums"},
		{1000 + beat, 1000 + 5*beat, 64, "", "lead"}, // a bar, its longest: the squsynth is another voice
		{1000 + 2*beat, 1000 + 2*beat + SampleRate/10, 67, "", "lead"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("note %d: got %v, want %v", i, got[i], want[i])
		}
	}
	if v.Span.Empty() || len(v.Span.Drums) != 2 {
		t.Errorf("the roll's span: %+v", v.Span)
	}
}

// A chain's notes go to the outputs too: pitched notes by number with
// their synth's length, drums by name. With the internal synth off the
// chains are not heard, and the notes still go out.
func TestChainNotesReachTheOutputs(t *testing.T) {
	e := New()
	e.SetBPM(120)
	rec := &recorder{}
	e.SetOutputs([]Output{rec})
	e.SetInternal(false)
	e.mu.Lock()
	e.wallBegin, e.samplesAtBegin = time.Now(), 0
	e.mu.Unlock()
	f := &noteFeed{toneFeed: toneFeed{names: []string{"lead", "drums"}, level: 0.5}, plays: []Played{
		{Chain: "lead", At: 1000, Note: 60.2, Voice: "sawsynth", Length: 0.25},
		{Chain: "drums", At: 2000, Voice: "sp:808cp", Drum: "808cp"},
	}}
	e.SetChains(f)
	e.Play()
	var out []float32
	for range 20 {
		out = e.Render(480)
	}
	var notes []Event
	for _, ev := range rec.evs {
		if ev.Kind == KindNote {
			notes = append(notes, ev)
		}
	}
	if len(notes) != 2 {
		t.Fatalf("notes out: %+v", notes)
	}
	if n := notes[0]; n.Word != "60" || n.Params.Wave != "sawsynth" || n.Dur != 250*time.Millisecond || n.Track == 0 {
		t.Errorf("the lead's note: %+v", n)
	}
	if n := notes[1]; n.Word != "808cp" || n.Track == notes[0].Track {
		t.Errorf("the clap: %+v", n)
	}
	if gap := notes[1].At.Sub(notes[0].At); gap != time.Duration(1000)*time.Second/SampleRate {
		t.Errorf("the notes are %v apart, want 1000 samples", gap)
	}
	if p := peakOf(out); p > 1e-6 {
		t.Errorf("internal synth off, but the chains are heard: %v", p)
	}
}

func peakOf(s []float32) (p float32) {
	for _, x := range s {
		p = max(p, x, -x)
	}
	return p
}

// A feed that takes live input gets each block's, before its chains.
type inputFeed struct {
	toneFeed
	got []float32
}

func (f *inputFeed) TakeInput(in []float32) { f.got = append(f.got, in...) }

type steadyInput float32

func (s steadyInput) Take(dst []float32) {
	for i := range dst {
		dst[i] = float32(s)
	}
}

func TestChainsTakeTheInput(t *testing.T) {
	e := New()
	f := &inputFeed{toneFeed: toneFeed{names: []string{"o"}}}
	e.SetChains(f)
	e.SetInput(steadyInput(0.25))
	e.Play()
	e.Render(480)
	if len(f.got) != 960 || f.got[0] != 0.25 || f.got[959] != 0.25 {
		t.Fatalf("the feed got %d samples of input", len(f.got))
	}
}

// halveFX is a fakeHost that also runs effects: each halves the sound.
type halveFX struct{ *fakeHost }

func (h halveFX) WantFX(string) {}
func (h halveFX) Process(name string, buf, _ []float32) bool {
	if h.status[name] != plugin.Ready {
		return false
	}
	for i := range buf {
		buf[i] *= 0.5
	}
	return true
}
func (h halveFX) Latency(string) int { return 0 }

// A chain that plays a plug-in gives it its notes, and is heard through
// it in place of Glicol's sound once it is ready; until then Glicol's
// plays. A chain through an effect is heard through it.
func TestChainsPlayPlugins(t *testing.T) {
	host := halveFX{newFakeHost()}
	host.status["Synth"] = plugin.Pending
	host.status["Halve"] = plugin.Ready
	e := New()
	e.SetBPM(120)
	e.SetPlugins(host)
	f := &noteFeed{toneFeed: toneFeed{names: []string{"lead"}, level: 0.5}}
	e.SetChains(f)
	e.SetChainPlugs(map[string]ChainPlug{"lead": {Instrument: "Synth"}})
	e.Play()
	var out []float32
	for range 20 {
		out = e.Render(480)
	}
	if got := last(out); math.Abs(got-0.5) > 0.002 {
		t.Fatalf("while the plug-in loads, Glicol's sound plays: %v", got)
	}
	host.status["Synth"] = plugin.Ready
	at := int64(20*480 + 100)
	f.plays = []Played{{Chain: "lead", At: at, Note: 64, Voice: "sawsynth", Length: 0.1}}
	for range 40 {
		out = e.Render(480)
	}
	want := []string{fmt.Sprintf("Synth on 64 @%d", at), fmt.Sprintf("Synth off 64 @%d", at+4800)}
	if fmt.Sprint(host.log) != fmt.Sprint(want) {
		t.Errorf("the plug-in was told %v, want %v", host.log, want)
	}
	if got := last(out); math.Abs(got) > 1e-4 {
		t.Errorf("the note is over and Glicol's sound is not heard: %v", got)
	}
	if v := e.Snapshot(); len(v.Tracks) != 1 || v.Tracks[0].Plugin != "Synth" {
		t.Errorf("the track says what it plays: %+v", v.Tracks)
	}

	// an effect on the chain: Glicol's sound, halved
	e.SetChainPlugs(map[string]ChainPlug{"lead": {Effects: []string{"Halve", "Halve"}}})
	for range 20 {
		out = e.Render(480)
	}
	if got := last(out); math.Abs(got-0.125) > 0.002 {
		t.Errorf("through two halvings: %v, want 0.125", got)
	}
	if v := e.Snapshot(); len(v.Tracks[0].FX) != 1 || v.Tracks[0].FX[0] != "Halve" {
		t.Errorf("the track lists its effect: %+v", v.Tracks[0].FX)
	}
}

// clickFeed plays one click on every chain, at sample at.
type clickFeed struct {
	names []string
	at    int64
	bufs  [][]float32
}

func (f *clickFeed) Chains(from int64, n int) ([]string, [][]float32) {
	f.bufs = f.bufs[:0]
	for range f.names {
		b := make([]float32, 2*n)
		if f.at >= from && f.at < from+int64(n) {
			i := int(f.at - from)
			b[2*i], b[2*i+1] = 0.5, 0.5
		}
		f.bufs = append(f.bufs, b)
	}
	return f.names, f.bufs
}

// lateFX is an effect that gives its sound out frames late, unchanged.
type lateFX struct {
	*fakeHost
	frames int
	held   []float32
}

func (h *lateFX) WantFX(string) {}
func (h *lateFX) Process(name string, buf, _ []float32) bool {
	if h.status[name] != plugin.Ready {
		return false
	}
	if h.held == nil {
		h.held = make([]float32, 2*h.frames)
	}
	all := append(h.held, buf...)
	copy(buf, all[:len(buf)])
	h.held = append([]float32(nil), all[len(buf):]...)
	return true
}
func (h *lateFX) Latency(string) int { return h.frames }

// A chain through an effect that is late holds every chain back to meet
// it: the clicks the two chains play together are heard together, that
// much later, and the engine knows the sound is that much later.
func TestLateEffectsKeepTheChainsTogether(t *testing.T) {
	heard := func(effects []string) ([]int, int64) {
		host := &lateFX{fakeHost: newFakeHost(), frames: 100}
		host.status["Late"] = plugin.Ready
		e := New()
		e.SetPlugins(host)
		e.SetChains(&clickFeed{names: []string{"dry", "wet"}, at: 2000})
		e.SetChainPlugs(map[string]ChainPlug{"wet": {Effects: effects}})
		e.Play()
		var out []float32
		for range 10 {
			out = append(out, e.Render(480)...)
		}
		var at []int
		for i := 0; i < len(out)/2; i++ {
			if out[2*i] != 0 {
				at = append(at, i)
			}
		}
		return at, e.mixLate()
	}
	on, lateOn := heard(nil)
	at, late := heard([]string{"Late"})
	if len(on) != 1 || len(at) != 1 || at[0] != on[0]+100 {
		t.Fatalf("the clicks are heard at %v, and at %v without the effect: want one place, 100 later", at, on)
	}
	if late-lateOn != 100 {
		t.Errorf("the engine reckons the sound %d frames later, want 100", late-lateOn)
	}
}

// A chain on an SFZ instrument goes through its effects too.
func TestSFZChainsGoThroughTheirEffects(t *testing.T) {
	file, err := sfztest.Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	z, err := synth.LoadSFZ(990, file)
	if err != nil {
		t.Fatal(err)
	}
	peakWith := func(effects []string) float32 {
		host := halveFX{newFakeHost()}
		host.status["Halve"] = plugin.Ready
		e := New()
		e.SetBPM(120)
		e.SetPlugins(host)
		e.SetSFZWait(true)
		f := &noteFeed{toneFeed: toneFeed{names: []string{"keys"}, level: 0.9}, plays: []Played{{Chain: "keys", At: 480, Note: 69, Voice: "sawsynth", Length: 0.3}}}
		e.SetChains(f)
		e.SetChainPlugs(map[string]ChainPlug{"keys": {SFZ: z, Effects: effects}})
		e.Play()
		var out []float32
		for range 40 {
			out = append(out, e.Render(480)...)
		}
		return peakOf(out)
	}
	dry, wet := peakWith(nil), peakWith([]string{"Halve"})
	if dry < 0.1 || math.Abs(float64(wet/dry)-0.5) > 0.02 {
		t.Errorf("the SFZ chain peaks at %v alone and %v through a halving, want half", dry, wet)
	}
}

// A chain's notes show in its Tracks steps: a
// drum's or sample's first letter, or the note's name, and the track says
// what it last played.
func TestChainStep(t *testing.T) {
	for _, c := range []struct {
		cn    ChainNote
		label byte
		src   string
	}{
		{ChainNote{Voice: "bd", Drum: "bd", Note: 60}, 'b', "bd"},
		{ChainNote{Voice: "hh", Drum: "hh", Note: 60}, 'h', "hh"},
		{ChainNote{Voice: "sp:808sd", Drum: "808sd", Shown: "@sp.808sd", Note: 60}, 's', "@sp.808sd"},
		{ChainNote{Voice: "sp:guitar", Drum: "guitar", Shown: "@sp.guitar", Note: 60}, 'g', "@sp.guitar"},
		{ChainNote{Voice: "bd", Note: 60}, 'c', "60"}, // a voice's name alone says nothing: the language says what is a drum
		{ChainNote{Voice: "sawsynth", Note: 36}, 'c', "36"},
		{ChainNote{Voice: "squsynth", Note: 75}, 'e', "75"},
		{ChainNote{Voice: "trisynth", Note: 64.02}, 'e', "64"},
	} {
		if l, s := chainStep(c.cn); l != c.label || s != c.src {
			t.Errorf("%+v: %q %q, want %q %q", c.cn, l, s, c.label, c.src)
		}
	}
}

// A chain's note lights where it is written, as the sound starts; a muted
// chain's and the old set's do not.
func TestChainNotesLight(t *testing.T) {
	e := New()
	e.Play()
	e.mu.Lock()
	e.playChainNotes([]ChainNote{
		{Chain: "bass", Frame: 10, Note: 43, Voice: "sawsynth", Line: 2, From: 14, To: 16, Text: "43", Run: 3},
		{Chain: OldPrefix + "lead", Frame: 10, Note: 60, Voice: "sawsynth", Line: 9, Run: 2},
	})
	e.mu.Unlock()
	e.Render(SampleRate / 50)
	l := e.LitLines(1)
	if len(l) != 1 || l[0].Line != 2 || l[0].From != 14 || l[0].To != 16 || l[0].Text != "43" || l[0].Run != 3 {
		t.Fatalf("lit %+v", l)
	}
}

// A note the set gives a level is played that hard by the chain's
// instrument, and the roll knows it; one it gives none is played as hard
// as the chain says, as every note was.
func TestANotesLevelReachesItsInstrumentAndTheRoll(t *testing.T) {
	host := newFakeHost()
	host.status["Synth"] = plugin.Ready
	e := New()
	e.SetBPM(120)
	e.SetPlugins(host)
	f := &noteFeed{toneFeed: toneFeed{names: []string{"lead"}, level: 0.1}, plays: []Played{
		{Chain: "lead", At: 1000, Note: 60, Voice: "sawsynth", Length: 0.1},
		{Chain: "lead", At: 9000, Note: 62, Voice: "sawsynth", Length: 0.1, Level: 0.4},
		{Chain: "lead", At: 17000, Note: 64, Voice: "sawsynth", Length: 0.1, Level: 3},
	}}
	e.SetChains(f)
	e.SetChainPlugs(map[string]ChainPlug{"lead": {Instrument: "Synth"}})
	e.Play()
	for range 60 {
		e.Render(480)
	}
	if fmt.Sprint(host.vels) != "[0.8 0.4 1]" {
		t.Errorf("the notes were begun at %v, want [0.8 0.4 1]", host.vels)
	}
	var got []float64
	for _, n := range e.Roll(10, 1).Notes {
		got = append(got, n.Level)
	}
	if fmt.Sprint(got) != "[0 0.4 3]" {
		t.Errorf("the roll has levels %v", got)
	}
}

// A chain a song's section leaves out plays no notes on its instrument,
// and a note it holds when the section leaves it out ends there: nothing
// it plays rings on into the next section.
func TestAChainOutOfItsSectionPlaysNoNotes(t *testing.T) {
	run := func(plays []Played, gate func(e *Engine)) *fakeHost {
		host := newFakeHost()
		host.status["Synth"] = plugin.Ready
		e := New()
		e.SetBPM(120)
		e.SetPlugins(host)
		e.SetChains(&noteFeed{toneFeed: toneFeed{names: []string{"lead"}, level: 0.1}, plays: plays})
		e.SetChainPlugs(map[string]ChainPlug{"lead": {Instrument: "Synth"}})
		e.Play()
		gate(e)
		for range 40 {
			e.Render(480)
		}
		return host
	}
	h := run([]Played{{Chain: "lead", At: 1000, Note: 60, Voice: "sawsynth", Length: 0.1}, {Chain: "lead", At: 9000, Note: 62, Voice: "sawsynth", Length: 0.1}},
		func(e *Engine) {
			e.SilenceFrom(0, map[string]bool{"lead": true})
			e.Render(480)
			e.SilenceFrom(8000, nil)
		})
	if len(h.vels) != 1 {
		t.Errorf("only the note after the section lets lead in should play: %v", h.log)
	}
	h = run([]Played{{Chain: "lead", At: 1000, Note: 60, Voice: "sawsynth", Length: 1}},
		func(e *Engine) { e.SilenceFrom(5000, map[string]bool{"lead": true}) })
	if !slices.Contains(h.log, "Synth off 60 @5000") {
		t.Errorf("the held note should end where the section leaves lead out: %v", h.log)
	}
}

// A note a little before the section that brings its chain in is that
// section's, and plays: Glicol puts a bar line's step a few frames off it
// when a bar is not a whole number of frames, and humanise plays notes
// early. One well before it is still the section's before, and does not.
func TestANoteJustBeforeItsSectionPlays(t *testing.T) {
	run := func(at int64) int {
		host := newFakeHost()
		host.status["Synth"] = plugin.Ready
		e := New()
		e.SetBPM(120)
		e.SetPlugins(host)
		e.SetChains(&noteFeed{toneFeed: toneFeed{names: []string{"lead"}, level: 0.1}, plays: []Played{{Chain: "lead", At: at, Note: 60, Voice: "sawsynth", Length: 0.1}}})
		e.SetChainPlugs(map[string]ChainPlug{"lead": {Instrument: "Synth"}})
		e.Play()
		e.SilenceFrom(0, map[string]bool{"lead": true})
		e.Render(480)
		e.SilenceFrom(20000, nil) // lead comes in at frame 20000
		for range 60 {
			e.Render(480)
		}
		return len(host.vels)
	}
	if n := run(20000 - 4); n != 1 {
		t.Errorf("a note 4 frames before its section: %d played, want 1", n)
	}
	if n := run(20000 - SampleRate/10); n != 0 {
		t.Errorf("a note a tenth of a second before its section: %d played, want 0", n)
	}
}

// soundedFeed is a noteFeed whose notes are sounded already, or are not.
type soundedFeed struct {
	noteFeed
	sounded bool
}

func (f *soundedFeed) Notes() []ChainNote {
	notes := f.noteFeed.Notes()
	for i := range notes {
		notes[i].Sounded = f.sounded
	}
	return notes
}

// A chain's own sound, and the samples its notes name beside it: a note that
// is sounded already is not played by the sampler as well, and a soft note
// the sampler plays does not turn the chain's own sound down.
func TestANoteThatIsSoundedIsNotPlayedTwice(t *testing.T) {
	const own = 0.1
	loudest := func(sounded bool, level float64) (lo, hi float64) {
		e := New()
		e.SetSFZWait(true)
		f := &soundedFeed{sounded: sounded}
		f.names, f.level = []string{"kit"}, own
		f.plays = []Played{{Chain: "kit", At: 9600, Voice: "bd", Drum: "bd", Level: level}}
		e.SetChains(f)
		e.SetChainPlugs(map[string]ChainPlug{"kit": {Drums: true}})
		e.Play()
		lo = 9
		for i := range 40 {
			out := e.Render(480)
			if i < 25 || i > 30 {
				continue
			}
			for _, x := range out {
				lo, hi = min(lo, float64(x)), max(hi, float64(x))
			}
		}
		return lo, hi
	}
	if lo, hi := loudest(true, 1); math.Abs(lo-own) > 0.001 || math.Abs(hi-own) > 0.001 {
		t.Errorf("a note that is sounded: from %v to %v, and its sound is %v", lo, hi, own)
	}
	if lo, hi := loudest(false, 1); hi-lo < 0.1 {
		t.Errorf("a note that is not is not played: from %v to %v", lo, hi)
	}
	if lo, hi := loudest(false, 0.01); hi > own+0.02 || hi < own-0.005 || lo < own-0.02 {
		t.Errorf("a soft sample turned the chain's own sound: from %v to %v, and it is %v", lo, hi, own)
	}
}

// sentFeed is a chain that sends a message, and ends a note, in each block.
type sentFeed struct{ toneFeed }

func (f *sentFeed) Sent() []ChainSent {
	return []ChainSent{
		{Chain: "a", Frame: 10, Event: lang.Event{Kind: lang.EventOSC, Text: "/a"}},
		{Chain: "a", Frame: 20, Event: lang.Event{Kind: lang.EventMIDI, Bytes: []int{0x80, 60, 0}}},
	}
}

// What a chain sends goes to the outputs at the moment it is heard. Muted, a chain sends nothing;
// and a render, which has no clock, sends nothing.
func TestAChainSendsAtItsMoment(t *testing.T) {
	for _, c := range []struct {
		live, mute bool
		want       int
	}{{true, false, 2}, {true, true, 0}, {false, false, 0}} {
		e := New()
		rec := &recorder{}
		e.SetOutputs([]Output{rec})
		e.SetChains(&sentFeed{toneFeed{names: []string{"a"}, level: 0.1}})
		begun := time.Now()
		if c.live {
			e.wallBegin = begun
		}
		e.Play()
		e.Render(480)
		if c.mute {
			e.track("a").mute = true
		}
		rec.evs = nil
		e.Render(480)
		var got []time.Duration
		for _, ev := range rec.evs {
			if ev.Kind == KindSent {
				got = append(got, ev.At.Sub(begun)-e.heardDelay())
			}
		}
		if len(got) != c.want || len(got) > 0 && got[len(got)-1].Round(time.Microsecond) != (500*time.Second/SampleRate).Round(time.Microsecond) {
			t.Errorf("%+v: sent at %v", c, got)
		}
	}
}

// twoSend are two chains that send what a test says, in the block to come.
type twoSend struct {
	toneFeed
	sent []ChainSent
}

func (f *twoSend) Sent() []ChainSent { sent := f.sent; f.sent = nil; return sent }

// The end of a note goes out for a note that did: a chain that is muted ends what it holds, at once and once, and not what it was
// kept from beginning, now or when it is heard again, as another chain may hold that key.
func TestTheEndOfANoteThatWasNotSent(t *testing.T) {
	e := New()
	rec := &recorder{}
	e.SetOutputs([]Output{rec})
	f := &twoSend{toneFeed: toneFeed{names: []string{"a", "b"}, level: 0.1}}
	e.SetChains(f)
	e.wallBegin = time.Now()
	e.Play()
	e.Render(480)
	mute := func(on bool) { e.track("a").mute = on }
	on := func(chain string, key int) ChainSent {
		return ChainSent{Chain: chain, Event: lang.Event{Kind: lang.EventMIDI, Text: chain, Bytes: []int{0x90, key, 100}}}
	}
	off := func(chain string, key int) ChainSent {
		return ChainSent{Chain: chain, Event: lang.Event{Kind: lang.EventMIDI, Text: chain, Bytes: []int{0x80, key, 0}}}
	}
	for i, c := range []struct {
		mute bool
		sent []ChainSent
		want string
	}{
		{false, []ChainSent{on("a", 60), on("b", 62)}, "a144 60 b144 62"},
		{true, nil, "a128 60"},                              // what it holds ends as it is muted
		{true, []ChainSent{on("a", 62), off("a", 60)}, ""},  // and not again
		{true, []ChainSent{off("a", 62), off("a", 70)}, ""}, // and b's 62 is not cut
		{true, []ChainSent{on("a", 64)}, ""},
		{false, []ChainSent{off("a", 64), off("b", 62)}, "b128 62"},
		{false, []ChainSent{off("a", 71)}, "a128 71"}, // the end of a note that another loop began, as a set may have it
	} {
		mute(c.mute)
		rec.evs = nil
		f.sent = c.sent
		e.Render(480)
		var got []string
		for _, ev := range rec.evs {
			if ev.Kind == KindSent {
				got = append(got, fmt.Sprintf("%s%d %d", ev.Sent.Text, ev.Sent.Bytes[0], ev.Sent.Bytes[1]))
			}
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%d: sent %q, want %q", i, s, c.want)
		}
	}
}
