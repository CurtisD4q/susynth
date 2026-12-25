package synth

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	cm "github.com/CurtisD4q/min-contracts/media"
)

// plainResample is the conversion as it is defined, all of the sound at
// hand: what the one that takes pieces must give, to the bit.
func plainResample(x []float32, in, out int) []float32 {
	y := make([]float32, int(int64(len(x))*int64(out)/int64(in)))
	fc := passband * math.Min(1, float64(out)/float64(in))
	taps := int(math.Ceil(float64(sincZeros) / fc))
	g := gcd(in, out)
	l, m := out/g, in/g
	for j := range y {
		var acc float64
		if l > 4096 {
			t := float64(j) * (float64(in) / float64(out))
			for k := max(int(t)-taps+1, 0); k <= min(int(t)+taps, len(x)-1); k++ {
				acc += float64(x[k]) * kernel(fc*(t-float64(k)))
			}
			y[j] = float32(acc * fc)
			continue
		}
		base, frac := j*m/l, float64(j*m%l)/float64(l)
		for q := range 2 * taps {
			if k := base - taps + 1 + q; k >= 0 && k < len(x) {
				c := fc * kernel(fc*(frac+float64(taps-1-q)))
				acc += float64(x[k]) * c
			}
		}
		y[j] = float32(acc)
	}
	return y
}

// However a sound is cut into pieces, it is laid out and brought to its
// rate as if it had come whole.
func TestASoundInPiecesIsTheSound(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for _, rate := range []int{1000, 8000, 44100, 48000, 96000, 192000, 384000, 44101, 47999, 383999} {
		for _, frames := range []int{0, 1, 2, 63, 500, 20000} {
			for ch := 1; ch <= 8; ch++ {
				if frames > 500 && (ch > 3 || rate > 192000) {
					continue
				}
				alike := []int{0, frames / 2, frames}[r.IntN(3)] // stereo that is mono as far as here
				in := make([]float32, frames*ch)
				for i := range in {
					in[i] = r.Float32()*2 - 1
					if ch == 2 && i%2 == 1 && i/2 < alike {
						in[i] = in[i-1]
					}
				}
				var want [2][]float32
				for c := range min(ch, 2) {
					one := make([]float32, frames)
					for i := range one {
						one[i] = in[i*ch+c]
						if ch > 2 {
							var sum float32
							for _, v := range in[i*ch : (i+1)*ch] {
								sum += v
							}
							one[i] = sum / float32(ch)
						}
					}
					if want[c] = one; rate != PlayRate {
						want[c] = plainResample(one, rate, PlayRate)
					}
				}
				f := cm.Format{Rate: rate, Channels: ch}
				l := layer{rate: PlayRate}
				for rest := in; len(rest) > 0; {
					n := min(1+r.IntN(1+r.IntN(5000)), len(rest)/ch) * ch
					if err := l.add(f, slices.Clone(rest[:n])); err != nil {
						t.Fatal(err)
					}
					rest = rest[n:]
				}
				s, err := l.sample(f)
				if err != nil {
					t.Fatal(err)
				}
				if s.Stereo() != (ch == 2 && alike < frames) || s.Rate != PlayRate {
					t.Fatalf("%v, %d frames: stereo %v at %d Hz", f, frames, s.Stereo(), s.Rate)
				}
				if !slices.Equal(s.Data, want[0]) || s.Stereo() && !slices.Equal(s.Right, want[1]) {
					t.Fatalf("%v, %d frames: not the same as whole", f, frames)
				}
			}
		}
	}
}
