package live

import (
	"math"
	"strings"
	"testing"

	"github.com/susynth/susynth/internal/engine"
	"github.com/susynth/susynth/internal/journal"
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
	clock(e, s, 0.6)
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
	clock(e, s, 2.2)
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
	code, _ := MovesCode(j, 0, 120)
	for _, want := range []string{"17 live moves",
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
	if n := strings.Count(code, "at("); n != 6 {
		t.Errorf("%d lines for 17 moves, want 6:\n%s", n, code)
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
	clock(e, s, 0.5) // a beat in: half way up the glide
	for _, n := range s.Notes() {
		if n.Kind == "err" {
			t.Fatalf("the code has an error: %s", n.Text)
		}
	}
	if l := level(); l < 0.5 || l > 0.7 {
		t.Errorf("a beat into a two-beat glide from 0.2 to 1 the level is %v, want about 0.6", l)
	}
	clock(e, s, 1.1)
	if l := level(); l < 0.9 {
		t.Errorf("at the top of the glide the level is %v, want about 1", l)
	}
	clock(e, s, 1.7)
	if l := level(); math.Abs(l-0.6) > 0.05 {
		t.Errorf("after gliding back the level is %v, want 0.6", l)
	}
	if amp := e.Mixer().Amp; amp != 1 {
		t.Errorf("the master moved too soon: %v", amp)
	}
	clock(e, s, 2.2)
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
