package loudness

import (
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func tone(hz, amp, seconds float64) []float32 {
	s := make([]float32, 2*int(seconds*Rate))
	for i := 0; i < len(s); i += 2 {
		v := float32(amp * math.Sin(2*math.Pi*hz*float64(i/2)/Rate))
		s[i], s[i+1] = v, v
	}
	return s
}

func measure(s []float32) *Meter {
	m := New(true)
	for len(s) > 0 { // in blocks, as it comes from an engine
		n := min(960, len(s))
		m.Write(s[:n])
		s = s[n:]
	}
	return m
}

// The standard's own check: a 1 kHz tone on both sides whose peak is 23
// dB under full scale reads -23 LUFS; and one 6 dB louder, 6 LU more.
func TestAToneReadsWhatTheStandardSays(t *testing.T) {
	for _, db := range []float64{-23, -17, -40, -3} {
		m := measure(tone(1000, Gain(db), 5))
		if got := m.Integrated(); math.Abs(got-db) > 0.1 {
			t.Errorf("a 1 kHz tone at %v dBFS reads %.2f LUFS", db, got)
		}
		if got := m.ShortTerm(); math.Abs(got-db) > 0.1 {
			t.Errorf("short-term: %.2f LUFS, want %v", got, db)
		}
		if got := m.TruePeak(); math.Abs(got-db) > 0.1 {
			t.Errorf("its true peak reads %.2f dBTP, want %v", got, db)
		}
	}
	// the ear's weighting: the same level deep in the bass is far quieter, in the highs louder
	if low, high := measure(tone(40, 0.1, 5)).Integrated(), measure(tone(4000, 0.1, 5)).Integrated(); low > -26 || high < -19.5 {
		t.Errorf("40 Hz reads %.1f and 4 kHz %.1f, where 1 kHz reads -20", low, high)
	}
}

// Silence does not count: a song with a long pause in it reads as loud as
// its sound is, and silence alone reads as silence.
func TestSilenceIsLeftOut(t *testing.T) {
	loud := tone(1000, 0.1, 4)
	paused := append(append(append([]float32{}, loud...), make([]float32, 2*8*Rate)...), loud...)
	a, b := measure(loud).Integrated(), measure(paused).Integrated()
	if math.Abs(a-b) > 0.2 {
		t.Errorf("with a pause it reads %.2f, without %.2f", b, a)
	}
	// a quiet passage more than 10 LU under the rest is left out too
	quiet := append(append([]float32{}, loud...), tone(1000, 0.1*Gain(-25), 8)...)
	if got := measure(quiet).Integrated(); math.Abs(got-a) > 0.3 {
		t.Errorf("with a quiet passage it reads %.2f, without %.2f", got, a)
	}
	for _, m := range []*Meter{measure(nil), measure(make([]float32, 2*Rate)), measure(tone(1000, 0.5, 0.2))} {
		if m.Integrated() != Silence || m.TruePeak() > 0 {
			t.Errorf("silence, or too little to tell: %v LUFS", m.Integrated())
		}
	}
}

// The true peak is what lies between the samples: a tone at a quarter of
// the rate, sampled at 45 degrees, has samples at 0.707 of its height.
func TestTheTruePeakIsBetweenTheSamples(t *testing.T) {
	s := make([]float32, 2*Rate)
	for i := 0; i < len(s); i += 2 {
		v := float32(math.Sin(math.Pi/2*float64(i/2) + math.Pi/4))
		s[i], s[i+1] = v, v
	}
	m := measure(s)
	if got := m.TruePeak(); got < -0.3 || got > 0.3 {
		t.Errorf("true peak %.2f dBTP, want about 0 (its samples are at -3)", got)
	}
	// the meter that shows loudness as it goes keeps only what it shows
	live := New(false)
	for range 600 {
		live.Write(tone(1000, 0.1, 0.1))
	}
	if len(live.steps) > 2*inShort || math.Abs(live.ShortTerm()+20) > 0.2 || live.TruePeak() != -120 {
		t.Errorf("a minute as it goes: %d steps kept, %.2f LUFS", len(live.steps), live.ShortTerm())
	}
}

// ffmpeg's meter, where it is installed, reads the same of sound that is
// not a tone: noise that swells and falls on one side and a chord on the
// other.
func TestFFmpegReadsTheSame(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	s := make([]float32, 2*12*Rate)
	seed := uint32(1)
	for i := 0; i < len(s); i += 2 {
		x := float64(i/2) / Rate
		seed = seed*1664525 + 1013904223
		s[i] = float32((float64(seed>>8)/(1<<23) - 1) * 0.2 * (0.2 + math.Abs(math.Sin(x*0.9))))
		s[i+1] = float32(0.15*math.Sin(2*math.Pi*220*x) + 0.1*math.Sin(2*math.Pi*277*x) + 0.1*math.Sin(2*math.Pi*3300*x))
	}
	raw := make([]byte, 4*len(s))
	for i, v := range s {
		binary.LittleEndian.PutUint32(raw[4*i:], math.Float32bits(v))
	}
	file := filepath.Join(t.TempDir(), "x.f32")
	os.WriteFile(file, raw, 0o644)
	out, _ := exec.Command(ffmpeg, "-hide_banner", "-nostats", "-f", "f32le", "-ar", "48000", "-ac", "2", "-i", file, "-af", "ebur128=peak=true", "-f", "null", "-").CombinedOutput()
	find := func(re string) float64 {
		all := regexp.MustCompile(re).FindAllSubmatch(out, -1)
		if all == nil {
			t.Fatalf("ffmpeg said nothing of %s:\n%s", re, out)
		}
		v, _ := strconv.ParseFloat(string(all[len(all)-1][1]), 64)
		return v
	}
	m := measure(s)
	if want := find(`I:\s+(-?[0-9.]+) LUFS`); math.Abs(m.Integrated()-want) > 0.1 {
		t.Errorf("loudness %.2f LUFS, ffmpeg reads %.2f", m.Integrated(), want)
	}
	if want := find(`Peak:\s+(-?[0-9.]+) dBFS`); math.Abs(m.TruePeak()-want) > 0.3 {
		t.Errorf("true peak %.2f dBTP, ffmpeg reads %.2f", m.TruePeak(), want)
	}
}
