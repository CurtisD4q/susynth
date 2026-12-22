package synth

// Bands splits a sound by where it sits, to measure: the lows a kick and a
// bass share, the low middle that turns to mud, the middle, the highs that
// make words and edges plain, and the air over them.

// BandCount is how many bands there are, and BandEdges, in Hz, what divides
// them.
const BandCount = 5

// BandEdges divide the bands.
var BandEdges = [BandCount - 1]float64{120, 500, 2000, 8000}

// Bands is one sound's filters.
type Bands struct {
	low, high [BandCount][2]biquad
}

// NewBands is a splitter for a sound at rate sr.
func NewBands(sr float64) *Bands {
	b := &Bands{}
	for i := range BandCount {
		if i > 0 {
			b.low[i][0].set(true, BandEdges[i-1], bwQ1, sr)
			b.low[i][1].set(true, BandEdges[i-1], bwQ2, sr)
		}
		if i < BandCount-1 {
			b.high[i][0].set(false, BandEdges[i], bwQ1, sr)
			b.high[i][1].set(false, BandEdges[i], bwQ2, sr)
		}
	}
	return b
}

// Split is one sample's share of each band.
func (b *Bands) Split(x float64) (out [BandCount]float64) {
	for i := range BandCount {
		y := x
		if i > 0 {
			y = b.low[i][1].one(b.low[i][0].one(y))
		}
		if i < BandCount-1 {
			y = b.high[i][1].one(b.high[i][0].one(y))
		}
		out[i] = y
	}
	return out
}

// one is run for a sound of one side, with nothing checked: what is measured
// has been made safe already.
func (b *biquad) one(x float64) float64 {
	y := b.b0*x + b.b1*b.x1[0] + b.b2*b.x2[0] - b.a1*b.y1[0] - b.a2*b.y2[0]
	b.x2[0], b.x1[0], b.y2[0], b.y1[0] = b.x1[0], x, b.y1[0], y
	return y
}
