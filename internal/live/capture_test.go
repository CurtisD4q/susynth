package live

import (
	"fmt"
	"github.com/susynth/susynth-sonicpi/internal/midi"
	"math"
	"strings"
	"testing"

	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/journal"
	"github.com/susynth/susynth-sonicpi/internal/synth/sfztest"
)

// Moves played live come back as code; run, that code makes the same moves
// at the same distances apart.
func TestMovesCodeRoundTrip(t *testing.T) {
	j := journal.New()
	j.Add("track:drums", 9, "level", "0.75")    // bar 2, beat 1
	j.Add("track:bass", 10.5, "filter", "1200") // a beat and a half later
	j.Add("track:keys", 12, "mute", "on")
	j.Add("track:keys", 12.5, "solo", "on") // not written
	j.Add("master", 13, "fade", "4")        // not written
	code, last := MovesCode(j, 0, 120)
	if last != 3 {
		t.Fatalf("last move %d, want 3", last)
	}
	for _, want := range []string{"3 live moves", "use_bpm 120", `at(1) { track_level "drums", 0.75 }`,
		`at(2.5) { track_filter "bass", 1200 }`, `at(4) { track_mute "keys", true }`} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %q in\n%s", want, code)
		}
	}
	if again, _ := MovesCode(j, last, 120); again != "" {
		t.Errorf("wrote the same moves twice:\n%s", again)
	}

	// run it: the engine gets the moves at 1, 2.5 and 4 beats (0.5, 1.25 and 2 s at 120 bpm)
	v := vm(t)
	e := engine.New()
	e.Play()
	for _, n := range []string{"drums", "bass", "keys"} {
		e.ThreadStarted(n, true)
	}
	s := New(v, e)
	s.Run(code, 0)
	clock(e, s, 0.72) // 0.6 s into the run, which starts 0.15 s ahead
	for _, n := range s.Notes() {
		if n.Kind == "err" {
			t.Fatalf("the code has an error: %s", n.Text)
		}
	}
	level := func(name string) (float64, bool, float64) {
		for _, tr := range e.Snapshot().Tracks {
			if tr.Name == name {
				return tr.Level, tr.Mute, tr.LPF
			}
		}
		t.Fatalf("no track %s", name)
		return 0, false, 0
	}
	if l, _, _ := level("drums"); math.Abs(l-0.75) > 1e-9 {
		t.Errorf("drums level %v at 0.6 s", l)
	}
	if _, _, lpf := level("bass"); lpf != 0 {
		t.Errorf("bass filtered too soon: %v", lpf)
	}
	clock(e, s, 2.32)
	if _, _, lpf := level("bass"); lpf < 1000 || lpf > 1400 {
		t.Errorf("bass filter %v Hz, want about 1200", lpf)
	}
	if _, m, _ := level("keys"); !m {
		t.Error("keys not muted")
	}
}

// A knob that was swept is written as a glide to where it went, not as
// every step; the master and plug-in controls are written too; and run,
// the glide passes through the values between.
func TestMovesCodeSweeps(t *testing.T) {
	j := journal.New()
	// a fader pushed up over two beats, then pulled half way back over one
	for i := 0; i <= 8; i++ {
		j.Add("track:drums", 4+float64(i)*0.25, "level", trim(0.2+0.1*float64(i)))
	}
	for i := 1; i <= 4; i++ {
		j.Add("track:drums", 6+float64(i)*0.25, "level", trim(1.0-0.1*float64(i)))
	}
	j.Add("master", 8, "mixer", "amp", "0.5")
	j.Add("plugin:Dexed", 9, "set", "Cutoff", "0.3")
	j.Add("plugin:Dexed", 9.2, "set", "Cutoff", "0.4")
	j.Add("plugin:Dexed", 9.4, "set", "Cutoff", "0.6")
	// a control held at the top of its range: many moves, all the same
	for i := 0; i < 5; i++ {
		j.Add("plugin:Surge", 12+float64(i)*0.2, "set", "Cutoff", "1")
	}
	code, _ := MovesCode(j, 0, 120)
	if strings.Contains(code, `"Surge", "Cutoff", 1, over:`) {
		t.Errorf("a glide to where it already was:\n%s", code)
	}
	for _, want := range []string{"22 live moves", `plugin_set "Surge", "Cutoff", 1 }`,
		`at(0) { track_level "drums", 0.2 }`,
		`at(0) { track_level "drums", 1, over: 2 }`,
		`at(2) { track_level "drums", 0.6, over: 1 }`,
		`at(4) { set_mixer_control! amp: 0.5 }`,
		`at(5) { plugin_set "Dexed", "Cutoff", 0.3 }`,
		`at(5) { plugin_set "Dexed", "Cutoff", 0.6, over: 0.4 }`} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %q in\n%s", want, code)
		}
	}
	if n := strings.Count(code, "at("); n != 7 {
		t.Errorf("%d lines for 22 moves, want 7:\n%s", n, code)
	}

	v := vm(t)
	e := engine.New()
	e.Play()
	e.ThreadStarted("drums", true)
	s := New(v, e)
	s.Run(code, 0)
	level := func() float64 {
		for _, tr := range e.Snapshot().Tracks {
			if tr.Name == "drums" {
				return tr.Level
			}
		}
		return -1
	}
	clock(e, s, 0.62) // a beat in: half way up the glide
	for _, n := range s.Notes() {
		if n.Kind == "err" {
			t.Fatalf("the code has an error: %s", n.Text)
		}
	}
	if l := level(); l < 0.5 || l > 0.7 {
		t.Errorf("a beat into a two-beat glide from 0.2 to 1 the level is %v, want about 0.6", l)
	}
	clock(e, s, 1.22)
	if l := level(); l < 0.9 {
		t.Errorf("at the top of the glide the level is %v, want about 1", l)
	}
	clock(e, s, 1.82)
	if l := level(); math.Abs(l-0.6) > 0.05 {
		t.Errorf("after gliding back the level is %v, want 0.6", l)
	}
	if amp := e.Mixer().Amp; amp != 1 {
		t.Errorf("the master moved too soon: %v", amp)
	}
	clock(e, s, 2.32)
	if amp := e.Mixer().Amp; amp != 0.5 {
		t.Errorf("the master is at %v, want 0.5", amp)
	}
}

// toneIn is live input for a test: silence, then a tone from a given time.
type toneIn struct {
	frame int
	from  int
}

func (in *toneIn) Take(dst []float32) {
	for i := 0; i+1 < len(dst); i += 2 {
		var v float32
		if in.frame >= in.from {
			v = float32(0.5 * math.Sin(2*math.Pi*440*float64(in.frame)/engine.SampleRate))
		}
		dst[i], dst[i+1] = v, v
		in.frame++
	}
}

// record_input records live input into a buffer that sample then plays,
// lined up with the beat: what was played on a beat is on that beat in the
// recording, though the input arrives late.
func TestRecordInput(t *testing.T) {
	const late = 0.1 // the input is this far behind, and Ruby is told so
	v := vm(t)
	v.SetCapabilities([]string{"sound_in", "input_latency=0.1000"})
	defer v.SetCapabilities(nil)
	e := engine.New()
	// a note played a quarter of a second in reaches the engine 0.1 s after
	e.SetInput(&toneIn{from: int((0.25 + late) * engine.SampleRate)})
	var out []float32
	code := "use_bpm 60\nrecord_input :take, 1\nsleep 1.5\nsample :take\nsleep 1.5\n"
	notes, err := Render(v, e, code, 3, func(b []float32) error { out = append(out, b...); return nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		if n.Kind == "err" {
			t.Fatalf("line %d: %s", n.Line, n.Text)
		}
	}
	onset := -1.0
	for i := 0; i+1 < len(out); i += 2 {
		if math.Abs(float64(out[i])) > 0.02 {
			onset = float64(i/2) / engine.SampleRate
			break
		}
	}
	// silent while it records (monitor is off), then the take from 1.5 s,
	// with the note a quarter of a second into it
	if math.Abs(onset-1.75) > 0.02 {
		t.Errorf("the recorded note is heard at %.3f s, want 1.75 (1.85 would be the input's delay left in)", onset)
	}
}

// stretch_mode: plays a stretched copy that lasts the beats asked for, and
// a mode that does not exist is refused with the ones that do.
func TestStretchMode(t *testing.T) {
	v := vm(t)
	for _, mode := range []string{"tones", "beats"} {
		e := engine.New()
		var out []float32
		code := "use_bpm 60\nsample :loop_amen, pitch_stretch: 3, stretch_mode: :" + mode + "\nsleep 4\n"
		notes, err := Render(v, e, code, 4, func(b []float32) error { out = append(out, b...); return nil })
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range notes {
			if n.Kind == "err" {
				t.Fatalf("%s, line %d: %s", mode, n.Line, n.Text)
			}
		}
		last := 0
		for i := 0; i+1 < len(out); i += 2 {
			if math.Abs(float64(out[i])) > 0.01 {
				last = i / 2
			}
		}
		if secs := float64(last) / engine.SampleRate; secs < 2.6 || secs > 3.05 {
			t.Errorf("%s: the break stretched to 3 beats ends at %.2f s, want about 3", mode, secs)
		}
	}
	e := engine.New()
	notes, _ := Render(v, e, "sample :loop_amen, pitch_stretch: 3, stretch_mode: :warp\n", 0.1, func([]float32) error { return nil })
	found := false
	for _, n := range notes {
		found = found || n.Kind == "err" && strings.Contains(n.Text, ":tones") && strings.Contains(n.Text, ":beats")
	}
	if !found {
		t.Errorf("a wrong mode should be refused, naming the modes: %+v", notes)
	}
}

// The section keys reach a playing song: the next section is asked for,
// the footer is told, and the song goes there; hold keeps it.
func TestSectionKeys(t *testing.T) {
	v := vm(t)
	e := engine.New()
	e.Play()
	s := New(v, e)
	s.Run("use_bpm 240\nsong repeat: true do\n  section :a, bars: 2 do end\n  section :b, bars: 2 do end\n  section :c, bars: 2 do end\nend\n", 0)
	clock(e, s, 0.5)
	if sg := s.Song(); sg.Current != "a" || strings.Join(sg.Sections, ",") != "a,b,c" || sg.Next != "" {
		t.Fatalf("the song: %+v", sg)
	}
	if err := s.GotoSection("c", false); err != nil {
		t.Fatal(err)
	}
	if sg := s.Song(); sg.Current != "a" || sg.Next != "c" {
		t.Errorf("after asking for c: %+v", sg)
	}
	clock(e, s, 2.2) // a ended at 2 s
	if sg := s.Song(); sg.Current != "c" || sg.Next != "" {
		t.Errorf("after a ended: %+v", sg)
	}
	s.HoldSection()
	clock(e, s, 4.5) // c ended at 4 s, and is held
	if sg := s.Song(); sg.Current != "c" || !sg.Hold {
		t.Errorf("held in c: %+v", sg)
	}
	s.GotoSection("nowhere", false)
	warned := false
	for _, n := range s.Notes() {
		warned = warned || strings.Contains(n.Text, "no section :nowhere")
	}
	if !warned {
		t.Error("a section that is not there should be said")
	}
	s.Stop(true)
	if sg := s.Song(); sg.Current != "" {
		t.Errorf("after stop: %+v", sg)
	}
}

// A bus is an effect that stays; send puts a share of a loop's sound
// through it, on top of the loop's own. Ruby's own send still works.
func TestBusAndSend(t *testing.T) {
	v := vm(t)
	render := func(code string, secs float64) ([]float32, []Note) {
		e := engine.New()
		var out []float32
		notes, err := Render(v, e, code, secs, func(b []float32) error { out = append(out, b...); return nil })
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range notes {
			if n.Kind == "err" {
				t.Fatalf("line %d: %s\n%s", n.Line, n.Text, code)
			}
		}
		return out, notes
	}
	rms := func(b []float32, from, to float64) float64 {
		var e float64
		a, z := int(from*engine.SampleRate)*2, int(to*engine.SampleRate)*2
		for _, x := range b[a:z] {
			e += float64(x) * float64(x)
		}
		return math.Sqrt(e / float64(z-a))
	}
	hit := "sample :drum_snare_hard\nsleep 2\n"
	dry, _ := render(hit, 2)
	// an echo a quarter of a second on: the hit comes again from the bus
	wet, _ := render("bus :rep, :echo, phase: 0.5, decay: 0.01, max_phase: 1\nsend :rep, 0.5\n"+hit, 2)
	// (Sonic Pi's echo passes its input on as well, so the hit itself is
	// there one and a half times: the loop's, and half again from the bus)
	if a, b := rms(dry, 0, 0.2), rms(wet, 0, 0.2); math.Abs(1.5*a-b) > 0.03*a {
		t.Errorf("the hit with half of it sent to an echo: %.4f, want 1.5 x %.4f", b, a)
	}
	if a, b := rms(dry, 0.5, 0.7), rms(wet, 0.5, 0.7); b < 20*a || b < 0.2*rms(dry, 0, 0.2) {
		t.Errorf("the bus's echo at half a second: %.5f (without the send %.5f)", b, a)
	}
	// no send, or a send set back to 0, or after its block: nothing from the bus
	for _, code := range []string{
		"bus :rep, :echo, phase: 0.5, decay: 0.01, max_phase: 1\n" + hit,
		"bus :rep, :echo, phase: 0.5, decay: 0.01, max_phase: 1\nsend :rep, 0.5\nsend :rep, 0\n" + hit,
		"bus :rep, :echo, phase: 0.5, decay: 0.01, max_phase: 1\nsend :rep, 0.5 do\nend\n" + hit,
	} {
		none, _ := render(code, 2)
		if a, b := rms(dry, 0.5, 0.7), rms(none, 0.5, 0.7); b > 2*a+1e-5 {
			t.Errorf("sound came from the bus with nothing sent: %.5f\n%s", b, code)
		}
	}
	// a loop started after send carries it; Ruby's send is still itself
	_, notes := render("bus :rep, :echo\nsend :rep, 0.4\nlive_loop :a do\n  play 60\n  sleep 1\nend\nputs send(:max, 2) rescue puts [3, 4].send(:max)\nputs 5.send(:+, 2)\n", 0.3)
	var said []string
	for _, n := range notes {
		said = append(said, n.Text)
	}
	if all := strings.Join(said, "|"); !strings.Contains(all, "4") || !strings.Contains(all, "7") {
		t.Errorf("Ruby's own send should still work: %s", all)
	}
	// a send to a bus that is not there says how to make one
	e := engine.New()
	notes, _ = Render(v, e, "send :nowhere, 0.5\n", 0.1, func([]float32) error { return nil })
	ok := false
	for _, n := range notes {
		ok = ok || n.Kind == "err" && strings.Contains(n.Text, "there is no bus :nowhere")
	}
	if !ok {
		t.Errorf("a send to no bus: %+v", notes)
	}
}

// sidechain: has a compressor listen to another loop: the pad is turned
// down while the kick sounds and comes back between hits, and without the
// kick playing it is left alone.
func TestSidechain(t *testing.T) {
	v := vm(t)
	render := func(code string) []float32 {
		e := engine.New()
		var out []float32
		notes, err := Render(v, e, code, 2, func(b []float32) error { out = append(out, b...); return nil })
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range notes {
			if n.Kind == "err" {
				t.Fatalf("line %d: %s", n.Line, n.Text)
			}
		}
		return out
	}
	rms := func(b []float32, from, to float64) float64 {
		var e float64
		a, z := int(from*engine.SampleRate)*2, int(to*engine.SampleRate)*2
		for _, x := range b[a:z] {
			e += float64(x) * float64(x)
		}
		return math.Sqrt(e / float64(z-a))
	}
	// the kick loop is silent to the ear (amp 0 on the master would hide it
	// from the key too, so it plays into a level of 0 instead)
	kick := "live_loop :kick do\n  with_fx :level, amp: 0 do\n    sample :bd_haus\n  end\n  sleep 1\nend\n"
	pad := func(opts string) string {
		return "live_loop :pad do\n  with_fx :compressor, threshold: 0.05, slope_above: 0.1, clamp_time: 0.005, relax_time: 0.1" + opts + " do\n    use_synth :beep\n    play :a3, sustain: 1.9, release: 0, attack: 0, amp: 0.2\n  end\n  sleep 2\nend\n"
	}
	free := render(pad(""))
	ducked := render(kick + pad(", sidechain: :kick"))
	alone := render(pad(", sidechain: :kick")) // nothing to listen to
	onHit, between := rms(ducked, 0.02, 0.08)/rms(free, 0.02, 0.08), rms(ducked, 0.6, 0.9)/rms(free, 0.6, 0.9)
	if onHit > 0.6 {
		t.Errorf("on the kick the pad is at %.2f of its level, want it turned well down", onHit)
	}
	if between < 0.9 {
		t.Errorf("between kicks the pad is at %.2f of its level, want it back", between)
	}
	if r := rms(alone, 0.02, 0.08) / rms(free, 0.02, 0.08); r < 0.95 {
		t.Errorf("with no kick playing the pad is at %.2f of its level", r)
	}
}

// use_synth :sfz plays an SFZ instrument from code: the right sample at
// the right pitch, held for the note, with no plug-in.
func TestSFZFromCode(t *testing.T) {
	v := vm(t)
	file, err := sfztest.Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New()
	var out []float32
	code := "use_synth :sfz, file: \"" + file + "\"\nplay :a4, sustain: 0.3, release: 0.05\nsleep 0.5\nplay :a5, sustain: 0.3, release: 0.05\nsleep 0.5\nplay 120\nsleep 0.5\n"
	notes, rerr := Render(v, e, code, 1.5, func(b []float32) error { out = append(out, b...); return nil })
	if rerr != nil {
		t.Fatal(rerr)
	}
	var said []string
	for _, n := range notes {
		if n.Kind == "err" {
			t.Fatalf("line %d: %s", n.Line, n.Text)
		}
		said = append(said, n.Text)
	}
	if all := strings.Join(said, "|"); !strings.Contains(all, "SFZ test.sfz: 7 samples mapped") {
		t.Errorf("what it found should be said: %s", all)
	}
	hz := func(from, to float64) float64 {
		zc := 0
		a, z := int(from*engine.SampleRate), int(to*engine.SampleRate)
		for i := a + 1; i < z; i++ {
			if (out[2*i] > 0) != (out[2*(i-1)] > 0) {
				zc++
			}
		}
		return float64(zc) / 2 / (to - from)
	}
	if f := hz(0.05, 0.25); math.Abs(f-440) > 6 {
		t.Errorf("A4 sounds at %.0f Hz", f)
	}
	if f := hz(0.55, 0.75); math.Abs(f-880) > 12 {
		t.Errorf("A5 (the A4 sample, an octave up) sounds at %.0f Hz", f)
	}
	var e3 float64
	for _, x := range out[2*int(1.05*engine.SampleRate) : 2*int(1.4*engine.SampleRate)] {
		e3 += float64(x) * float64(x)
	}
	if e3 > 1e-6 {
		t.Error("a key with no sample should be silent")
	}
}

// Where code is run without playing it (susynth-sonicpi check, MIDI export), an
// SFZ instrument is still read, its notes keep their pitch for the MIDI
// file, and a plug-in bus can be sent to though no plug-in is running.
func TestCollectReadsSFZAndBuses(t *testing.T) {
	v := vm(t)
	file, err := sfztest.Write(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	code := "use_synth :sfz, file: \"" + file + "\"\nplay :a4, sustain: 0.3\nsleep 0.5\nplay :a5\nsleep 0.5\n" +
		"bus :hall, plugin: \"Some Reverb\"\nsend :hall, 0.3\nplay 60\nsleep 0.5\n"
	hits, bpm, notes, err := Collect(v, code, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		if n.Kind == "err" || n.Warn {
			t.Errorf("said: %s", n.Text)
		}
	}
	mn, _, skipped := midi.FromHits(hits, bpm)
	var got []int
	for _, n := range mn {
		got = append(got, n.Note)
	}
	if fmt.Sprint(got) != "[69 81 60]" || skipped != 0 {
		t.Errorf("MIDI notes %v (skipped %d), want [69 81 60]: the SFZ notes, the last sent to the bus", got, skipped)
	}
}
