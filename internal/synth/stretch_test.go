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
		out := wsola([][]float32{src}, int(secs*sr), sr/25, nil)[0]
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
		out := func() [][]float32 {
			cuts, outs := moves(onsets(src, sr), len(src), int(secs*sr), 0, 0)
			return stretchBeats([][]float32{src, src}, cuts, outs, sr)
		}()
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

// StretchTo makes a copy as long as asked, at the same pitch, in both
// ways, and leaves the sample as it was.
func TestStretchTo(t *testing.T) {
	loop := drumLoop(PlayRate)
	src := &Sample{Name: "loop", Rate: PlayRate, Data: append([]float32(nil), loop...), Right: append([]float32(nil), loop...)}
	for _, beats := range []bool{true, false} {
		s, err := StretchTo(src, Retime{Frames: 2 * PlayRate, Tones: !beats})
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Data) != 2*PlayRate || len(s.Right) != 2*PlayRate {
			t.Errorf("beats %v: %d frames, want %d", beats, len(s.Data), 2*PlayRate)
		}
	}
	if src.Data[100] != loop[100] || len(src.Data) != len(loop) {
		t.Error("the sample itself changed")
	}
	if _, err := StretchTo(&Sample{Rate: PlayRate}, Retime{Frames: 10}); err == nil {
		t.Error("an empty sample was stretched")
	}
}

// clicks is a sound a second long with a hit (a decaying ring of its own
// pitch) at each of the times.
func clicks(times ...float64) *Sample {
	s := &Sample{Name: "clicks", Rate: PlayRate, Data: make([]float32, PlayRate)}
	for k, at := range times {
		from := int(at * PlayRate)
		for i := from; i < len(s.Data); i++ {
			t := float64(i-from) / PlayRate
			s.Data[i] += float32(0.6 * math.Exp(-t*40) * math.Sin(2*math.Pi*float64(300+100*k)*t))
		}
	}
	return s
}

// Hits played early and late are moved to the grid, or part of the way.
func TestHitsGoToTheGrid(t *testing.T) {
	src := clicks(0.02, 0.27, 0.47, 0.79)
	for _, c := range []struct {
		tones bool
		pull  float64
		want  []float64
	}{
		{false, 1, []float64{0, 0.25, 0.5, 0.75}},
		{false, 0.5, []float64{0.01, 0.26, 0.485, 0.77}},
		{true, 1, []float64{0, 0.25, 0.5, 0.75}},
	} {
		out, err := StretchTo(src, Retime{Frames: PlayRate, Tones: c.tones, Grid: PlayRate / 8, Pull: c.pull})
		if err != nil {
			t.Fatal(err)
		}
		at := hits(out.Data, PlayRate)
		if len(at) != len(c.want) {
			t.Errorf("%+v: hits at %v", c, at)
			continue
		}
		for i, a := range at {
			if got := float64(a) / PlayRate; math.Abs(got-c.want[i]) > 0.012 {
				t.Errorf("%+v: hit %d at %.3f", c, i, got)
			}
		}
	}
}

// A sample's slices, played one after another, are the sample again; a
// note past the last comes round to the first.
func TestSlices(t *testing.T) {
	src := clicks(0.02, 0.27, 0.47, 0.79)
	z, at := SliceSFZ(src, 0, 60)
	defer DropSlices(z)
	if len(at) != 4 || math.Abs(at[1]-0.27) > 0.006 {
		t.Fatalf("hits at %v", at)
	}
	if a, b := z.Play(61, 1, 0)[0], z.Play(65, 1, 0)[0]; a.Word != b.Word || !a.OneShot || a.Speed != 1 {
		t.Errorf("%+v and %+v", a, b)
	}
	eq, at := SliceSFZ(src, 8, 60)
	defer DropSlices(eq)
	if len(at) != 8 || at[3] != 0.375 {
		t.Fatalf("equal: %v", at)
	}
	var again []float32
	for i := range 8 {
		n := eq.Play(float64(60+i), 1, 0)[0]
		PreloadSample(n.Word)
		v, err := New(n.Word, PlayRate, 0, 0, Params{Gain: 1, Speed: n.Speed, Start: n.Start, Finish: n.Finish}, 0)
		if err != nil {
			t.Fatal(err)
		}
		for range PlayRate / 8 {
			l, _ := v.Next()
			again = append(again, l)
		}
	}
	scale := again[1500] / src.Data[1500]
	for i := 0; i < PlayRate; i += 7 { // away from the seams, which fade
		k := i % (PlayRate / 8)
		if k > 100 && k < PlayRate/8-200 && math.Abs(float64(again[i]-scale*src.Data[i])) > 1e-3 {
			t.Fatalf("frame %d: %v, want %v", i, again[i], scale*src.Data[i])
		}
	}
}
