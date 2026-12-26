package export

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/min-media/flac"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/loudness"
)

// in blocks, as an engine gives it
func rendering(s []float32) func(func([]float32) error) error {
	return func(write func([]float32) error) error {
		for len(s) > 0 {
			n := min(960, len(s))
			if err := write(s[:n]); err != nil {
				return err
			}
			s = s[n:]
		}
		return nil
	}
}

// a quiet bed with a loud, short hit twice a second: sound whose peaks
// stand far above the rest
func drums(seconds int) []float32 {
	s := make([]float32, 2*seconds*engine.SampleRate)
	for i := 0; i < len(s); i += 2 {
		n := i / 2
		t := float64(n) / engine.SampleRate
		v := 0.08 * math.Sin(2*math.Pi*220*t)
		if since := n % (engine.SampleRate / 2); since < 2400 {
			v += 0.9 * math.Sin(2*math.Pi*60*float64(since)/engine.SampleRate) * math.Exp(-float64(since)/600)
		}
		s[i], s[i+1] = float32(v), float32(v*0.8)
	}
	return s
}

// readBack measures the file written as any reader would find it.
func readBack(t *testing.T, path string) (*loudness.Meter, int) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	st, err := flac.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	s := make([]float32, 0, 2*len(st.Samples[0]))
	for i := range st.Samples[0] {
		s = append(s, float32(st.Samples[0][i])/(1<<23), float32(st.Samples[1][i])/(1<<23))
	}
	m := loudness.New(true)
	m.Write(s)
	return m, len(st.Samples[0])
}

// A song is brought to the loudness asked for, with its peaks under the
// peak asked for, and is as long as it was.
func TestASongIsMasteredToItsTarget(t *testing.T) {
	quiet := make([]float32, 2*6*engine.SampleRate)
	loud := make([]float32, len(quiet))
	for i := 0; i < len(quiet); i += 2 {
		v := math.Sin(2*math.Pi*440*float64(i/2)/engine.SampleRate) + 0.5*math.Sin(2*math.Pi*1210*float64(i/2)/engine.SampleRate)
		quiet[i], quiet[i+1] = float32(0.03*v), float32(0.03*v)
		loud[i], loud[i+1] = float32(0.6*v), float32(0.6*v)
	}
	for name, c := range map[string]struct {
		sound   []float32
		target  Target
		limited bool
		up      bool
	}{
		"quiet, turned up":                   {quiet, Target{-14, -1}, false, true},
		"loud, turned down":                  {loud, Target{-23, -1}, false, false},
		"quiet, to a loud master":            {quiet, Target{-9, -1}, false, true},
		"drums, louder than their peaks let": {drums(6), Target{-18, -1}, true, true},
		"drums, under a lower ceiling":       {drums(6), Target{-20, -3}, true, true},
	} {
		path := filepath.Join(t.TempDir(), "x.flac")
		rep, err := WriteTagged(context.Background(), path, &c.target, Tags{}, rendering(c.sound))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		m, frames := readBack(t, path)
		if frames != len(c.sound)/2 {
			t.Errorf("%s: %d frames written of %d", name, frames, len(c.sound)/2)
		}
		if got := m.Integrated(); math.Abs(got-c.target.LUFS) > 0.2 || math.Abs(got-rep.LUFS) > 0.1 || !rep.Reached {
			t.Errorf("%s: the file is at %.2f LUFS (reported %.2f), asked for %v", name, got, rep.LUFS, c.target.LUFS)
		}
		if got := m.TruePeak(); got > c.target.PeakDB+0.1 {
			t.Errorf("%s: the file's true peak is %.2f dBTP, over %v", name, got, c.target.PeakDB)
		}
		if !rep.Mastered || rep.Limited != c.limited || (rep.GainDB > 0) != c.up {
			t.Errorf("%s: %+v", name, rep)
		}
		if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".master-*")); len(left) != 0 {
			t.Errorf("%s: %v was left behind", name, left)
		}
		t.Logf("%s: %s", name, rep)
	}
}

// What cannot be made as loud as asked without squashing it keeps its
// peaks under the ceiling, and says it fell short.
func TestThePeakHoldsWhenTheLoudnessCannotBeReached(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.flac")
	click := make([]float32, 2*5*engine.SampleRate) // one sample at full scale, ten times a second
	for i := 0; i < len(click); i += 2 * 4800 {
		click[i], click[i+1] = 1, -1
	}
	rep, err := WriteTagged(context.Background(), path, &Target{-6, -1}, Tags{}, rendering(click))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := readBack(t, path)
	if got := m.TruePeak(); got > -0.9 {
		t.Errorf("true peak %.2f dBTP, over -1", got)
	}
	if rep.Reached || rep.GainDB > MaxLimitDB+1.5 || !strings.Contains(rep.String(), "quieter than the -6 LUFS asked for") {
		t.Errorf("%+v: %s", rep, rep)
	}
	t.Logf("clicks asked to be at -6: %s, reached %v", rep, rep.Reached)
}

// With no target the file is the render, untouched, and the report says
// how loud it is; silence is written as silence.
func TestWithoutATargetNothingIsChanged(t *testing.T) {
	dir := t.TempDir()
	s := drums(3)
	rep, err := WriteTagged(context.Background(), filepath.Join(dir, "a.flac"), nil, Tags{}, rendering(s))
	if err != nil || rep.Mastered || rep.LUFS > -10 || rep.LUFS < -40 || rep.TruePeak > 0.5 {
		t.Fatalf("%+v %v", rep, err)
	}
	w, _ := Create(filepath.Join(dir, "b.flac"))
	w.Write(s)
	w.Close()
	a, _ := os.ReadFile(filepath.Join(dir, "a.flac"))
	b, _ := os.ReadFile(filepath.Join(dir, "b.flac"))
	if string(a) != string(b) {
		t.Error("the file is not the render as it was")
	}
	if !strings.Contains(rep.String(), "LUFS, true peak") || strings.Contains(rep.String(), "mastered") {
		t.Errorf("%s", rep)
	}
	rep, err = WriteTagged(context.Background(), filepath.Join(dir, "c.flac"), &Target{-14, -1}, Tags{}, rendering(make([]float32, 2*engine.SampleRate)))
	if err != nil || rep.String() != "silence" || rep.GainDB != 0 {
		t.Errorf("silence: %+v %v", rep, err)
	}
	if _, err := WriteTagged(context.Background(), filepath.Join(dir, "d.ogg"), nil, Tags{}, rendering(s)); err == nil {
		t.Error("an .ogg was written")
	}
}
