package engine

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/susynth/susynth-glicol/internal/synth"
)

// The engine plays samples (an SFZ instrument's notes, a plug-in's stand
// in), so its tests play some: a sine for each note the tests name ("60",
// "a4"), a short kick (bd) and a hat (hh), loaded as a samples folder.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "engine-samples")
	if err != nil {
		panic(err)
	}
	tone := func(hz, secs, decay float64) func(i int) float64 {
		return func(i int) float64 {
			t := float64(i) / SampleRate
			return 0.5 * math.Sin(2*math.Pi*hz*t) * math.Exp(-t*decay)
		}
	}
	for _, n := range []int{40, 60, 62, 64, 67, 72} {
		writeTestWAV(dir, itoa(n), 6, tone(440*math.Pow(2, float64(n-69)/12), 6, 0))
	}
	writeTestWAV(dir, "a4", 6, tone(440, 6, 0))
	writeTestWAV(dir, "quiet", 3, tone(440*math.Pow(2, (81.3-69)/12), 3, 0))
	// the drums start at full strength, as a hit does
	drum := func(hz, decay float64) func(i int) float64 {
		return func(i int) float64 {
			t := float64(i) / SampleRate
			return 0.9 * math.Cos(2*math.Pi*hz*t) * math.Exp(-t*decay)
		}
	}
	writeTestWAV(dir, "bd", 0.4, drum(60, 8))
	writeTestWAV(dir, "sn", 0.3, drum(185, 12))
	rng := uint32(1)
	writeTestWAV(dir, "hh", 0.1, func(i int) float64 {
		rng = rng*1664525 + 1013904223
		return (0.5 + float64(rng>>16)/65536*0.4) * math.Exp(-float64(i)/SampleRate*40)
	})
	if _, _, err := synth.LoadSamples(dir); err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func itoa(n int) string { return string(rune('0'+n/10)) + string(rune('0'+n%10)) }

// writeTestWAV writes a 48 kHz mono 32-bit float WAV of secs seconds.
func writeTestWAV(dir, name string, secs float64, at func(i int) float64) {
	n := int(secs * SampleRate)
	b := make([]byte, 44+n*4)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+n*4))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 3)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], SampleRate)
	binary.LittleEndian.PutUint32(b[28:], SampleRate*4)
	binary.LittleEndian.PutUint16(b[32:], 4)
	binary.LittleEndian.PutUint16(b[34:], 32)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(n*4))
	for i := 0; i < n; i++ {
		binary.LittleEndian.PutUint32(b[44+i*4:], math.Float32bits(float32(at(i))))
	}
	if err := os.WriteFile(filepath.Join(dir, name+".wav"), b, 0o644); err != nil {
		panic(err)
	}
}

func rmsOf(x []float32) float64 {
	var s float64
	for _, v := range x {
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(x)+1))
}

func renderSecs(e *Engine, secs float64) []float32 {
	var out []float32
	for i := 0; i < int(secs*SampleRate/480); i++ {
		out = append(out, e.Render(480)...)
	}
	return out
}
