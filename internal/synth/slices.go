package synth

import (
	"fmt"
	"sync/atomic"
)

// Slices of a sample, a note each: a loop or a take cut at its hits, or
// in so many equal parts, for any part's notes to play in any order.

var slicedNo atomic.Int64

// SliceSFZ is an instrument whose notes play src's slices: n equal ones,
// or one for each of its hits (n 0). The note base plays the first, each
// semitone up the next, and past the last they come round again. at is
// where each begins, as a fraction of the sample. DropSlices lets it go.
func SliceSFZ(src *Sample, n, base int) (z *SFZ, at []float64) {
	ch := [][]float32{src.Data}
	if src.Right != nil {
		ch = append(ch, src.Right)
	}
	length := len(src.Data)
	var cuts []int
	if n > 0 {
		for i := range n {
			cuts = append(cuts, i*length/n)
		}
	} else {
		cuts = hits(mixed(ch), src.Rate)
	}
	z = &SFZ{Path: "slices of " + src.Name, bank: fmt.Sprintf("@slices%d", slicedNo.Add(1)), seq: map[[5]int]int{}}
	b := &Bank{Name: z.bank}
	fade := src.Rate * 3 / 1000
	for i, from := range cuts {
		to := length
		if i+1 < len(cuts) {
			to = cuts[i+1]
		}
		part := func(in []float32) []float32 {
			if in == nil {
				return nil
			}
			out := append(make([]float32, 0, to-from+2), in[from:to]...)
			if to < length { // cut in the middle of a sound: no click
				for k := 0; k < fade && k < len(out); k++ {
					out[len(out)-1-k] *= float32(k) / float32(fade)
				}
			}
			return append(out, 0, 0)
		}
		s := &Sample{Name: fmt.Sprintf("%s:%d", z.bank, i), frames: int64(to - from + 2), fileRate: src.Rate}
		s.gen = func() *Sample {
			return &Sample{Name: s.Name, Rate: src.Rate, Data: part(src.Data), Right: part(src.Right)}
		}
		b.Samples = append(b.Samples, s)
		at = append(at, float64(from)/float64(length))
	}
	for key := range 128 {
		i := ((key-base)%len(cuts) + len(cuts)) % len(cuts)
		z.regions = append(z.regions, sfzRegion{index: i, lokey: key, hikey: key, lovel: 1, hivel: 127, center: key, keytrack: 100,
			oneShot: true, release: 0.005, hirand: 1, seqLen: 1, seqPos: 1, frames: b.Samples[i].frames})
	}
	reg.Lock()
	if reg.banks == nil {
		reg.banks = map[string]*Bank{}
	}
	reg.banks[z.bank] = b
	reg.Unlock()
	for i := range cuts { // at hand for the first note
		PreloadSample(fmt.Sprintf("%s:%d", z.bank, i))
	}
	return z, at
}

// DropSlices lets go of an instrument SliceSFZ made.
func DropSlices(z *SFZ) {
	reg.Lock()
	delete(reg.banks, z.bank)
	reg.Unlock()
}

// Hits are where the hits of a sample begin, as fractions of it, the
// first at 0 when it begins with one: where SliceSFZ cuts it.
func Hits(src *Sample) []float64 {
	if src == nil || len(src.Data) == 0 {
		return nil
	}
	ch := [][]float32{src.Data}
	if src.Right != nil {
		ch = append(ch, src.Right)
	}
	var out []float64
	for _, h := range hits(mixed(ch), src.Rate) {
		out = append(out, float64(h)/float64(len(src.Data)))
	}
	return out
}
