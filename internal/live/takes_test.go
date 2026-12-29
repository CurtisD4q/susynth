package live

import (
	"math"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/glicoltest"
)

type toneIn struct{ n int }

func (f *toneIn) Take(dst []float32) {
	for i := 0; i+1 < len(dst); i += 2 {
		v := float32(0.5 * math.Sin(float64(f.n)*2*math.Pi*440/engine.SampleRate))
		dst[i], dst[i+1] = v, v
		f.n++
	}
}

// A recording is made from the next bar, and once it is whole the code
// plays it under the sample's name; until then the name is silence.
func TestRecordATake(t *testing.T) {
	e := engine.New()
	e.SetInput(&toneIn{})
	s := New(e, testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnNow)
	code := "// bpm 120\n// record \\take 2 beats\nplay: seq 60 _ _ _ >> sp \\take >> mul 1"
	s.Run(code, 1)
	play(s, 0.8) // recording the first second
	if l := levels(s)["play"]; l > 1e-3 {
		t.Errorf("the take plays %v before it is recorded", l)
	}
	play(s, 1.6)
	said := false
	for _, n := range s.Notes() {
		said = said || strings.Contains(n.Text, "recorded")
		if n.Kind == "err" {
			t.Fatalf("%+v", n)
		}
	}
	if !said {
		t.Fatal("the recording was not taken in")
	}
	play(s, 2.2) // the next bar plays it
	if l := levels(s)["play"]; l < 0.01 {
		t.Errorf("the take plays at %v", l)
	}
	showsItsName(t, s, "take")
}

// showsItsName checks that each track is said to play what the set calls name.
func showsItsName(t *testing.T, s *Seq, name string) {
	t.Helper()
	tracks := s.Eng.Snapshot().Tracks
	if len(tracks) == 0 {
		t.Error("no tracks")
	}
	for _, tr := range tracks {
		if strings.TrimPrefix(tr.Src, "@sp.") != name {
			t.Errorf("track %s says it plays %q, want %s", tr.Name, tr.Src, name)
		}
	}
}

func TestTheSetsNameOfASample(t *testing.T) {
	for name, want := range map[string]string{
		"take__r0": "take", "loop__f12": "loop", "take__r2__f1": "take__r2", "guitar__here": "guitar", "@sp.take__r1": "@sp.take",
		"bd": "bd", "my__snare": "my__snare", "a__r": "a__r", "__r1": "__r1", "": "",
	} {
		if got := setsName(name); got != want {
			t.Errorf("%q is shown as %q, want %q", name, got, want)
		}
	}
}

// A fitted sample is the sample made as long as the beats it is fitted to,
// at the tempo, and made again when the tempo changes.
func TestFitASample(t *testing.T) {
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	code := "// fit \\test_string 2 beats\nb: seq 60 >> sp \\test_string"
	s.Eng.SetBPM(120)
	gl, extra, notes := s.prepareSamples(code, false)
	if len(notes) > 0 || len(extra) != 1 {
		t.Fatalf("%v %v", extra, notes)
	}
	if want := extra[0].rate; math.Abs(float64(len(extra[0].left)-want)) > 2 {
		t.Errorf("2 beats at 120 is a second: %d frames", len(extra[0].left))
	}
	if !strings.Contains(gl, `sp \`+extra[0].name) {
		t.Errorf("code for Glicol:\n%s", gl)
	}
	s.Eng.SetBPM(60)
	_, again, _ := s.prepareSamples(code, false)
	if again[0].name == extra[0].name || len(again[0].left) < len(extra[0].left)*19/10 {
		t.Errorf("at half the tempo: %s, %d frames", again[0].name, len(again[0].left))
	}
	if n := s.Check(code); len(n) > 0 {
		t.Errorf("check: %+v", n)
	}
	s.Run(code, 1)
	play(s, 1)
	showsItsName(t, s, "test_string")
	if n := s.Check("// fit \\nosuch 2 beats\nb: seq 60 >> sp \\nosuch"); len(n) == 0 || !strings.Contains(n[0].Text, "no sample") {
		t.Errorf("check of a sample not there: %+v", n)
	}
}

// A bounce records a chain's own sound, with no input: once it is whole
// the sample plays it, and the chain it came from can be muted or gone.
func TestBounceAChainToASample(t *testing.T) {
	if ms := glicoltest.Mistakes("// record \\riff 2 beats from nothing\na: sin 440\n"); len(ms) != 1 || !strings.Contains(ms[0].Text, "no chain called nothing") {
		t.Errorf("a bounce of a chain that is not there: %+v", ms)
	}
	e := engine.New() // no input is connected
	s := New(e, testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnNow)
	code := "// bpm 120\n// record \\riff 2 beats from lead\nlead: seq 60 64 67 72 >> sawsynth 0.01 0.2 >> mul 0.3\nplay: seq 60 _ _ _ >> sp \\riff >> mul 1\n"
	if tk := glicoltest.Set(code).Takes; len(tk) != 1 || tk[0].From != "lead" || tk[0].Beats != 2 {
		t.Fatalf("read: %+v", tk)
	}
	s.Run(code, 1)
	play(s, 0.8)
	if l := levels(s)["play"]; l > 1e-3 {
		t.Errorf("the bounce plays %v before it is recorded", l)
	}
	play(s, 1.6)
	for _, n := range s.Notes() {
		if n.Kind == "err" || n.Warn {
			t.Fatalf("said: %+v", n) // and nothing of Audio input being off
		}
	}
	// the chain it came from is taken out: the sample plays its sound on
	s.Run("// bpm 120\n// record \\riff 2 beats from lead\nlead: seq 60 64 67 72 >> sawsynth 0.01 0.2 >> mul 0.0\nplay: seq 60 _ _ _ >> sp \\riff >> mul 1\n", 2)
	play(s, 2.2)
	if l := levels(s)["play"]; l < 0.01 {
		t.Errorf("the bounce plays at %v", l)
	}
}

// An export has the bounce too: a render records it as it goes, and the
// sample plays what the chain played two bars before.
func TestARenderBouncesAsItGoes(t *testing.T) {
	code := "// bpm 120\n// record \\riff 2 beats from lead\n" +
		"lead: speed 0.25 >> seq 60 67 _ _ _ _ _ _ _ _ _ _ _ _ _ _ >> sawsynth 0.01 0.3 >> mul 0.3\n" +
		"play: speed 0.25 >> seq _ _ _ _ _ _ _ _ 60 _ _ _ _ _ _ _ >> sp \\riff >> mul 1\n"
	out, notes, _ := render(t, code, 6)
	for _, n := range notes {
		if n.Kind == "err" || n.Warn {
			t.Fatalf("%+v", n)
		}
	}
	peak := func(from, to float64) float64 {
		m := 0.0
		for i := int(from * 48000); i < int(to*48000) && 2*i < len(out); i++ {
			m = max(m, float64(max(out[2*i], -out[2*i])))
		}
		return m
	}
	if p := peak(0, 1); p < 0.05 {
		t.Fatalf("the lead is not heard in its first beats: %v", p)
	}
	if p := peak(2.5, 3.9); p > 0.01 {
		t.Errorf("something is heard between the lead and the bounce: %v", p)
	}
	if p := peak(4, 5); p < 0.05 { // beat 8: the sample plays the lead's two notes
		t.Errorf("the bounce is not heard in the render: %v", p)
	}
}

// A bounce is the chain's sound to the sample: played back on a bar line,
// its first note starts as far into that bar as the chain's did.
func TestABounceIsOnTheBeat(t *testing.T) {
	code := "// bpm 120\n// record \\riff 2 beats from lead\n" +
		"lead: speed 0.25 >> seq _ 60 _ _ _ _ _ _ _ _ _ _ _ _ _ _ >> sawsynth 0.001 0.2 >> mul 0.3\n" +
		"play: speed 0.25 >> seq _ _ _ _ _ _ _ _ 60 _ _ _ _ _ _ _ >> sp \\riff >> mul 1\n"
	out, notes, _ := render(t, code, 5)
	for _, n := range notes {
		if n.Kind == "err" || n.Warn {
			t.Fatalf("%+v", n)
		}
	}
	onset := func(from float64) int {
		start := int(from * 48000)
		for i := start; 2*i < len(out); i++ {
			if max(out[2*i], -out[2*i]) > 0.02 {
				return i - start
			}
		}
		return -1
	}
	// the lead's note is half a beat (0.25 s) into its bar; the bounce plays from beat 8 (4 s)
	lead, back := onset(0), onset(4)
	if lead < 0 || back < 0 || back-lead > 2 || lead-back > 2 {
		t.Errorf("the lead starts %d frames into its bar, the bounce %d into its", lead, back)
	}
}

// A recording is moved to the grid and cut in slices once it is made, and
// a chain plays them as notes.
func TestRetimeAndSliceABounce(t *testing.T) {
	for line, want := range map[string]string{
		"// fit \\test_string to 16ths":               "say how many beats",
		"// fit \\test_string 4 beats to 5ths":        "a fit line is",
		"// a plays 99 slices of \\test_string":       "up to 64 slices",
		"// fit \\test_string 2 beats to 8ths at 50%": "",
		"// a plays slices of \\test_string":          "",
	} {
		ms := glicoltest.Mistakes(line + "\na: seq 60 >> sp \\test_string")
		if (want == "") != (len(ms) == 0) || want != "" && !strings.Contains(ms[0].Text, want) {
			t.Errorf("%s: %+v", line, ms)
		}
	}
	e := engine.New()
	s := New(e, testCache)
	defer s.Close()
	<-s.Ready()
	s.SetChangeOn(OnNow)
	s.Run("// bpm 120\n// record \\hit 2 beats from lead\n// fit \\hit to 8ths\n// chop plays slices of \\hit\nlead: seq 60 _ 67 72 >> sawsynth 0.001 0.08 >> mul 0.3\nchop: seq 60 61 >> sp \\test_kick >> mul 1\n", 1)
	play(s, 2.2)
	said := ""
	for _, n := range s.Notes() {
		if n.Kind == "err" || n.Warn {
			t.Fatalf("%+v", n)
		}
		if strings.Contains(n.Text, "slices") {
			said = n.Text
		}
	}
	if !strings.Contains(said, "\\hit in ") || !strings.Contains(said, "begin at beats 0") {
		t.Errorf("said %q", said)
	}
	if n := s.Check("// a plays slices of \\nosuch\na: seq 60 >> sp \\test_kick"); len(n) == 0 || !strings.Contains(n[0].Text, "no sample") {
		t.Errorf("slices of a sample not there: %+v", n)
	}
}

// A take that is whole just as a section ends: the section after it still
// silences the chains it leaves out, though the code runs again.
func TestATakeDoneAsASectionEnds(t *testing.T) {
	e := engine.New()
	s := New(e, testCache)
	defer s.Close()
	<-s.Ready()
	code := "// bpm 120\n// section a 1 bar: lead\n// section b 3 bars: loop\n// record \\r 4 beats from lead\nlead: seq 60 60 >> sawsynth 0.01 0.1 >> mul 0.3\nloop: seq 60 >> sp \\r >> mul 0.1\n"
	s.Run(code, 1)
	play(s, 3.8)
	if l := levels(s)["lead"]; l > 1e-3 {
		t.Errorf("lead plays on in the section without it, at %v", l)
	}
}
