package synth

import (
	"math"
	"testing"
)

func zeroCrossings(x []float32) int {
	n := 0
	for i := 1; i < len(x); i++ {
		if (x[i] > 0) != (x[i-1] > 0) {
			n++
		}
	}
	return n
}

// A held note stretched or squeezed keeps its pitch and its level, with no
// dips where the windows join.
func TestStretchTonesKeepsPitch(t *testing.T) {
	const sr = 48000
	src := make([]float32, sr)
	for i := range src {
		src[i] = float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/sr))
	}
	for _, secs := range []float64{0.5, 0.8, 1.5, 2.5} {
		out := wsola([][]float32{src}, int(secs*sr), sr/25)[0]
		if len(out) != int(secs*sr) {
			t.Fatalf("%v s: %d frames", secs, len(out))
		}
		if hz := float64(zeroCrossings(out)) / 2 / secs; math.Abs(hz-440) > 3 {
			t.Errorf("stretched to %v s the note is %.1f Hz, want 440", secs, hz)
		}
		// level in 10 ms pieces: none far from 0.5/√2
		for i := 0; i+480 <= len(out); i += 480 {
			var e float64
			for _, v := range out[i : i+480] {
				e += float64(v) * float64(v)
			}
			if rms := math.Sqrt(e / 480); rms < 0.30 || rms > 0.40 {
				t.Errorf("stretched to %v s, at %d ms the level is %.3f, want about 0.354", secs, i/48, rms)
				break
			}
		}
	}
}

// drumLoop is four hits a quarter of a second apart: a burst of noise
// that dies away, each a little different.
func drumLoop(sr int) []float32 {
	x := make([]float32, sr)
	seed := uint32(1)
	for hit := 0; hit < 4; hit++ {
		for i := 0; i < sr/5; i++ {
			seed = seed*1664525 + 1013904223
			n := float64(int32(seed)) / (1 << 31)
			x[hit*sr/4+i] = float32(0.8 * n * math.Exp(-float64(i)/float64(sr)*30))
		}
	}
	return x
}

// Drums stretched as beats: every hit is found, lands at its new time, and
// its attack is the recorded one, sample for sample.
func TestStretchBeatsKeepsAttacks(t *testing.T) {
	const sr = 48000
	src := drumLoop(sr)
	cuts := onsets(src, sr)
	if len(cuts) != 4 {
		t.Fatalf("found hits at %v, want four", cuts)
	}
	for i, c := range cuts {
		if d := c - i*sr/4; d < -sr/200 || d > sr/200 {
			t.Errorf("hit %d found at %d, want %d", i, c, i*sr/4)
		}
	}
	for _, secs := range []float64{0.6, 2} {
		out := stretchBeats([][]float32{src, src}, int(secs*sr), sr)
		if len(out) != 2 || len(out[0]) != int(secs*sr) {
			t.Fatalf("%v s: shape", secs)
		}
		for i, c := range cuts {
			at := int(math.Round(float64(c) * secs))
			for k := 0; k < sr/100; k++ { // the first 10 ms
				if out[0][at+k] != src[c+k] || out[1][at+k] != src[c+k] {
					t.Fatalf("stretched to %v s, hit %d's attack is not as recorded (frame %d)", secs, i, k)
				}
			}
		}
		// and it rings on between the hits, rather than leaving holes
		if secs > 1 {
			var e float64
			for _, v := range out[0][sr/4 : sr/4+sr/20] { // 250-300 ms: in the first hit's ring
				e += float64(v) * float64(v)
			}
			if math.Sqrt(e/float64(sr/20)) < 0.005 {
				t.Error("the ring after the first hit was not stretched to fill the time")
			}
		}
	}
}

// Stretched makes a copy to play in place of the sample, keeps it, and
// makes a recording's again each time, since a recording changes.
func TestStretchedCopies(t *testing.T) {
	b := RegisterBuffer(9100, 1)
	copy(b.Data, drumLoop(PlayRate))
	copy(b.Right, b.Data)
	w, err := Stretched("@rec9100", 0.5, StretchBeats)
	if err != nil {
		t.Fatal(err)
	}
	s := lookupSample(w, 0)
	if s == nil || len(s.Data) != 2*PlayRate || s.Right == nil {
		t.Fatalf("the copy %q: %v", w, s)
	}
	clear(b.Data)
	w2, _ := Stretched("@rec9100", 0.5, StretchBeats)
	if s2 := lookupSample(w2, 0); w2 != w || s2.Data[10] != 0 {
		t.Errorf("a recording that changed should be stretched again, in the same place (%q, %q)", w, w2)
	}
	if same, _ := Stretched("@rec9100", 1, StretchTones); same != "@rec9100" {
		t.Errorf("at its own speed a sample needs no copy: %q", same)
	}
	if _, err := Stretched("no_such_sample", 2, StretchTones); err == nil {
		t.Error("a sample that is not there was stretched")
	}
}
