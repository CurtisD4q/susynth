package live

import (
	"math"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/engine"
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
}

// A fitted sample is the sample made as long as the beats it is fitted to,
// at the tempo, and made again when the tempo changes.
func TestFitASample(t *testing.T) {
	s := New(engine.New(), testCache)
	defer s.Close()
	<-s.Ready()
	code := "// fit \\guitar 2 beats\nb: seq 60 >> sp \\guitar"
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
	if n := s.Check("// fit \\nosuch 2 beats\nb: seq 60 >> sp \\nosuch"); len(n) == 0 || !strings.Contains(n[0].Text, "no sample") {
		t.Errorf("check of a sample not there: %+v", n)
	}
}
