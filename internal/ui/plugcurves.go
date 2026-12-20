package ui

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/engine"
)

// More of what a plug-in's face sketches: the transfer curves of a gate,
// an expander and a limiter, an oscillator's waveform, the shelves and
// cuts of an EQ or a filter, and a delay that keeps time with the tempo.
// As in plugface.go, each is a sketch from the controls' values with
// handles to take hold of it by.

// db is control i in decibels: as its words say, or its own number when
// its range is one decibels could have, or else a place in lo..hi.
func (c faceCtx) db(i int, lo, hi float64) float64 {
	if i < 0 {
		return (lo + hi) / 2
	}
	if t, ok := c.text(i, c.val(i)); ok {
		if v, u, ok := quantity(t); ok && u == "db" {
			return v
		}
	}
	if p := c.m.params[i]; p.Min < 0 && p.Min >= -150 && p.Max <= 80 {
		return c.val(i)
	}
	return lo + (hi-lo)*c.frac(i)
}

// ratio is control i as a ratio of n to 1, from 1.
func (c faceCtx) ratio(i int, most float64) float64 {
	if i < 0 {
		return 4
	}
	if t, ok := c.text(i, c.val(i)); ok {
		if v, u, ok := quantity(t); ok && (u == "ratio" || u == "") && v >= 1 && v <= 100 {
			return v
		}
	}
	if p := c.m.params[i]; p.Min >= 1 && p.Max <= 100 {
		return c.val(i) // its own number is the ratio
	}
	return 1 + (most-1)*c.frac(i)
}

// transfer is level in, from -60 dB to 0, to level out through f.
func transfer(f func(in float64) float64) [][2]float64 {
	pts := make([][2]float64, 0, 121)
	for k := 0; k <= 120; k++ {
		in := -60 + float64(k)/2
		pts = append(pts, [2]float64{float64(k) / 120, (f(in) + 60) / 60})
	}
	return pts
}

// dbX is where a level from -60 dB to 0 falls across or up a transfer.
func dbX(db float64) float64 { return math.Max(0, math.Min(1, (db+60)/60)) }

func dbWords(db float64) string { return fmt.Sprintf("%gdB", math.Round(db*10)/10) }

// gate is a gate's transfer: sound under its threshold is turned down by
// its range, and sound over it passes.
func (c faceCtx) gate() (sketch, bool) {
	it := c.role([]string{"curve"}, "threshold", "thresh")
	if it < 0 {
		return sketch{}, false
	}
	thr := c.db(it, -60, 0)
	ir := c.role(nil, "close", "range", "floor", "reduction", "depth")
	depth := -60.0
	if ir >= 0 {
		depth = math.Min(0, c.db(ir, -60, 0))
	}
	pts := transfer(func(in float64) float64 {
		if in < thr {
			return in + depth
		}
		return in
	})
	return sketch{title: fmt.Sprintf("gate · opens at %s · shut %s", dbWords(thr), dbWords(depth)), pts: pts, ref: -1,
		handles: []handle{{name: "threshold and range", x: dbX(thr), y: dbX(thr + depth), cx: it, cy: ir}}}, true
}

// expander is an expander's transfer: under its threshold the level
// falls by its ratio (over it, when its mode is upward).
func (c faceCtx) expander() (sketch, bool) {
	it := c.role([]string{"attack"}, "threshold", "thresh")
	if it < 0 {
		return sketch{}, false
	}
	thr := c.db(it, -60, 0)
	ir := c.role(nil, "ratio")
	ratio := c.ratio(ir, 10)
	up := false
	if im := c.role([]string{"expander"}, "mode", "direction"); im >= 0 {
		if t, ok := c.text(im, c.val(im)); ok {
			up = strings.Contains(strings.ToLower(t), "up")
		}
	}
	pts := transfer(func(in float64) float64 {
		if (in < thr) != up {
			return thr + (in-thr)*ratio
		}
		return in
	})
	way, hy := "downward", dbX(thr-12*ratio)
	if up {
		way, hy = "upward", dbX(thr+6*ratio)
	}
	hx := dbX(thr - 12)
	if up {
		hx = dbX(thr + 6)
	}
	return sketch{title: fmt.Sprintf("expander · %s · %s · 1:%.3g", way, dbWords(thr), ratio), pts: pts, ref: -1,
		handles: []handle{{name: "threshold", x: dbX(thr), y: dbX(thr), cx: it, cy: -1},
			{name: "ratio", x: hx, y: hy, cx: -1, cy: ir, inv: !up}}}, true
}

// limiter is a limiter's transfer: nothing passes its threshold, and what
// comes out is brought up to its ceiling when it has one.
func (c faceCtx) limiter() (sketch, bool) {
	it := c.role(nil, "threshold", "thresh", "limit")
	if it < 0 {
		return sketch{}, false
	}
	thr := c.db(it, -30, 0)
	ic := c.role([]string{"output"}, "ceiling")
	top, title := thr, "limiter · "+dbWords(thr)
	if ic >= 0 {
		top = c.db(ic, -30, 0)
		title += " · ceiling " + dbWords(top)
	}
	pts := transfer(func(in float64) float64 { return math.Min(in, thr) - thr + top })
	return sketch{title: title, pts: pts, ref: dbX(top),
		handles: []handle{{name: "threshold and ceiling", x: dbX(thr), y: dbX(top), cx: it, cy: ic}}}, true
}

// ---- an oscillator's waveform -------------------------------------------

// waveOf is the wave a control's words name, and whether they name one.
func waveOf(label string) (string, bool) {
	l := strings.ToLower(label)
	for _, w := range []struct{ word, wave string }{
		{"noise", "noise"}, {"saw", "saw"}, {"ramp", "saw"}, {"tri", "triangle"}, {"trapez", "trapezoid"},
		{"parabol", "parabola"}, {"squared", "sine²"}, {"square", "square"}, {"sq", "square"}, {"pulse", "square"},
		{"rect", "square"}, {"cos", "sine"}, {"sin", "sine"},
	} {
		if strings.Contains(l, w.word) {
			return w.wave, true
		}
	}
	return "", false
}

// waveAt is a wave's height, -1 to 1, at ph of its cycle; width is a
// square's time up.
func waveAt(wave string, ph, width float64) float64 {
	switch wave {
	case "saw":
		return 2*ph - 1
	case "triangle":
		return 1 - 4*math.Abs(ph-0.5)
	case "trapezoid":
		return math.Max(-1, math.Min(1, 2*(1-4*math.Abs(ph-0.5))))
	case "parabola":
		return 1 - 8*(ph-0.5)*(ph-0.5)
	case "sine²":
		s := math.Sin(math.Pi * ph)
		return 2*s*s - 1
	case "square":
		if ph < width {
			return 1
		}
		return -1
	case "noise":
		return 2*math.Mod(math.Abs(math.Sin(ph*91.7+ph*ph*457.3))*43758.5, 1) - 1
	}
	return math.Sin(2 * math.Pi * ph)
}

// wave is the oscillator's waveform, two cycles of it: the control that
// names it, and for a square its width.
func (c faceCtx) wave() (sketch, bool) {
	iw, name := -1, ""
	for _, word := range []string{"waveform", "wave", "function", "shape"} {
		for i, p := range c.m.params {
			n := strings.ToLower(p.Name)
			if !hasWord(n, word) || hasWord(n, "lfo") || hasWord(n, "mod") {
				continue
			}
			if t, ok := c.text(i, c.val(i)); ok {
				if w, ok := waveOf(t); ok {
					iw, name = i, w
					break
				}
			}
		}
		if iw >= 0 {
			break
		}
	}
	if iw < 0 {
		return sketch{}, false
	}
	width, ipw := 0.5, -1
	if name == "square" {
		if ipw = c.role([]string{"pulse", "osc"}, "pw", "pulsewidth", "duty", "width"); ipw >= 0 {
			width = 0.05 + 0.9*c.frac(ipw)
		}
	}
	var pts [][2]float64
	for k := 0; k <= 96; k++ {
		x := float64(k) / 96
		pts = append(pts, [2]float64{x, 0.5 + 0.46*waveAt(name, math.Mod(2*x, 1), width)})
		if name == "square" || name == "saw" { // the jump, upright
			if nx := float64(k+1) / 96; k < 96 {
				a, b := waveAt(name, math.Mod(2*x, 1), width), waveAt(name, math.Mod(2*nx, 1), width)
				if math.Abs(a-b) > 1 {
					pts = append(pts, [2]float64{x, 0.5 + 0.46*b})
				}
			}
		}
	}
	title := "wave · " + name
	if ipw >= 0 {
		title += fmt.Sprintf(" · %d%% up", int(math.Round(width*100)))
	}
	return sketch{title: title, pts: pts, ref: 0.5,
		handles: []handle{{name: "waveform", x: 0.25, y: 0.5 + 0.46*waveAt(name, 0.5, width+0.01), cx: iw, cy: ipw}}}, true
}

// ---- shelves and cuts ---------------------------------------------------

// The shapes a band of an EQ, or a filter, can have beside a bell.
const (
	bandBell      = "bell"
	bandLowShelf  = "low shelf"
	bandHighShelf = "high shelf"
	bandLowCut    = "low cut"  // a high-pass
	bandHighCut   = "high cut" // a low-pass
	bandNotch     = "notch"
	bandPass      = "band-pass"
	bandOff       = "off"
)

// bandShape is the shape a band's type names ("Lo-shelf", "HPF 12",
// "Bell"), and whether it names one.
func bandShape(label string) (string, bool) {
	l := strings.ToLower(label)
	high := strings.Contains(l, "hi") || strings.HasPrefix(l, "hs")
	switch {
	case l == "off" || l == "none" || l == "bypass":
		return bandOff, true
	case strings.Contains(l, "shelf") || strings.HasPrefix(l, "ls") || strings.HasPrefix(l, "hs"):
		if high && !strings.Contains(l, "lo") {
			return bandHighShelf, true
		}
		return bandLowShelf, true
	case strings.Contains(l, "notch") || strings.Contains(l, "rej") || strings.Contains(l, "stop"):
		return bandNotch, true
	case strings.Contains(l, "bandpass") || strings.Contains(l, "band-pass") || strings.Contains(l, "band pass") || l == "bp" || l == "bpf":
		return bandPass, true
	case strings.Contains(l, "hi-pass") || strings.Contains(l, "highpass") || strings.Contains(l, "high-pass") || strings.Contains(l, "high pass") ||
		strings.Contains(l, "hipass") || strings.HasPrefix(l, "hp") || strings.Contains(l, "low cut") || strings.Contains(l, "lo-cut") || strings.Contains(l, "lowcut"):
		return bandLowCut, true
	case strings.Contains(l, "lo-pass") || strings.Contains(l, "lowpass") || strings.Contains(l, "low-pass") || strings.Contains(l, "low pass") ||
		strings.Contains(l, "lopass") || strings.HasPrefix(l, "lp") || strings.Contains(l, "high cut") || strings.Contains(l, "hi-cut") || strings.Contains(l, "highcut"):
		return bandHighCut, true
	case strings.Contains(l, "bell") || strings.Contains(l, "peak") || strings.Contains(l, "param"):
		return bandBell, true
	}
	return "", false
}

// bandGain is what a band of shape, at f0 with gain g (dB) and width q,
// does at frequency f, in dB.
func bandGain(shape string, f, f0, g, q float64) float64 {
	o := math.Log2(f / f0)
	switch shape {
	case bandLowShelf:
		return g / (1 + math.Exp(3*o))
	case bandHighShelf:
		return g / (1 + math.Exp(-3*o))
	case bandLowCut:
		return -10 * math.Log10(1+math.Pow(f0/f, 4))
	case bandHighCut:
		return -10 * math.Log10(1+math.Pow(f/f0, 4))
	case bandNotch:
		return -48 * math.Exp(-o*o*q*q*12)
	case bandPass:
		return -6 * math.Abs(o) * (0.5 + q)
	case bandOff:
		return 0
	}
	return g * math.Exp(-o*o*q*q*1.5)
}

// bandKey is the band a control of an EQ belongs to, and the shape its
// name gives the band, if it gives one: a number ("Gain 3"), a letter for
// a shelf ("Frequency L", "Boost/Cut H"), or the words themselves ("Low
// Shelf Gain", "High Cut").
func bandKey(name string) (key, shape string, ok bool) {
	n := strings.ToLower(name)
	switch {
	case strings.Contains(n, "low shelf") || strings.Contains(n, "lowshelf") || strings.Contains(n, "lo shelf") || strings.Contains(n, "low-shelf"):
		return "ls", bandLowShelf, true
	case strings.Contains(n, "high shelf") || strings.Contains(n, "highshelf") || strings.Contains(n, "hi shelf") || strings.Contains(n, "high-shelf"):
		return "hs", bandHighShelf, true
	case strings.Contains(n, "low cut") || strings.Contains(n, "lowcut") || strings.Contains(n, "high pass") || strings.Contains(n, "high-pass") ||
		strings.Contains(n, "highpass") || hasWord(n, "hpf"):
		return "lc", bandLowCut, true
	case strings.Contains(n, "high cut") || strings.Contains(n, "highcut") || strings.Contains(n, "low pass") || strings.Contains(n, "low-pass") ||
		strings.Contains(n, "lowpass") || hasWord(n, "lpf"):
		return "hc", bandHighCut, true
	}
	if _, num, _, ok := splitNum(n); ok {
		return strconv.Itoa(num), "", true
	}
	if w := strings.Fields(n); len(w) > 1 {
		switch w[len(w)-1] {
		case "l", "lo", "low":
			return "ls", bandLowShelf, true
		case "h", "hi", "high":
			return "hs", bandHighShelf, true
		}
	}
	return "", "", false
}

// graphic is a graphic EQ: controls named for their frequencies ("32Hz",
// "1.2 kHz"), each the gain of its band, joined into one line. Every band
// is a handle that moves its gain.
func (c faceCtx) graphic() (sketch, bool) {
	const span = 18.0
	var pts [][2]float64
	var hs []handle
	for i, p := range c.m.params {
		f, u, ok := quantity(strings.ToLower(strings.TrimSpace(p.Name)))
		if !ok || u != "hz" || f < 10 {
			continue
		}
		y := math.Max(0, math.Min(1, (c.db(i, -span, span)+span)/(2*span)))
		pts = append(pts, [2]float64{hzX(f), y})
		hs = append(hs, handle{name: hzWords(f), x: hzX(f), y: y, cx: -1, cy: i})
	}
	if len(pts) < 5 {
		return sketch{}, false
	}
	return sketch{title: fmt.Sprintf("graphic EQ · %d bands · ±%gdB", len(pts), span), pts: pts, ref: 0.5, handles: hs, spectrum: true}, true
}

// ---- a delay in time with the tempo -------------------------------------

var noteRe = regexp.MustCompile(`^\s*(\d+)\s*/\s*(\d+)\s*(t|d|\.|trip\w*|dot\w*)?`)

// noteBeats is how many beats a note's name is long: "1/8" half a beat,
// "1/4T" two thirds, "1/8." three quarters.
func noteBeats(label string) (float64, bool) {
	m := noteRe.FindStringSubmatch(strings.ToLower(label))
	if m == nil {
		return 0, false
	}
	a, _ := strconv.ParseFloat(m[1], 64)
	b, _ := strconv.ParseFloat(m[2], 64)
	if a <= 0 || b <= 0 {
		return 0, false
	}
	beats := 4 * a / b
	switch {
	case strings.HasPrefix(m[3], "t"):
		beats *= 2.0 / 3
	case m[3] != "":
		beats *= 1.5
	}
	return beats, true
}

// synced is a delay's time when it follows the tempo: the control that
// says how long (a note's length), that length in beats when its words
// name a note, and whether the delay is following the tempo at all.
func (c faceCtx) synced() (ctl int, beats float64, named, on bool) {
	is := c.role(nil, "sync", "tempo sync", "bpm sync", "tempo")
	if is < 0 {
		return -1, 0, false, false
	}
	p := c.m.params[is]
	if sh := c.m.shapes[p.ID]; len(sh.Options) != 2 && p.Max-p.Min != 1 {
		return -1, 0, false, false // not a switch: a tempo of its own, say
	}
	if c.frac(is) < 0.5 {
		return -1, 0, false, false
	}
	ctl = c.role(nil, "divisor", "division", "denominator", "note", "subdivision", "beats", "fraction")
	if ctl >= 0 {
		if t, ok := c.text(ctl, c.val(ctl)); ok {
			beats, named = noteBeats(t)
		}
	}
	return ctl, beats, named, true
}

// ---- pitch, and left to right -------------------------------------------

// pitch is a pitch shifter's shift: a line as far above or below the
// middle (the sound as it came) as the pitch goes, two octaves either
// way. Its control is a ratio (2 is an octave up) or a number of semitones.
func (c faceCtx) pitch() (sketch, bool) {
	i := c.role(nil, "ratio", "semitones", "semi", "pitch", "shift", "transpose")
	if i < 0 {
		return sketch{}, false
	}
	p := c.m.params[i]
	semis := c.val(i)
	if l := strings.ToLower(p.Name); strings.Contains(l, "ratio") || (p.Min > 0 && p.Max <= 16) {
		semis = 12 * math.Log2(math.Max(c.val(i), 1e-6))
	} else if p.Max-p.Min <= 1.001 { // a place from 0 to 1: an octave either way
		semis = 24*c.frac(i) - 12
	}
	y := math.Max(0, math.Min(1, 0.5+semis/48))
	pts := [][2]float64{{0, 0.5}, {0.3, 0.5}, {0.5, y}, {1, y}}
	return sketch{title: fmt.Sprintf("pitch · %+.1f semitones · ×%.3g", semis, math.Pow(2, semis/12)), pts: pts, ref: 0.5,
		handles: []handle{{name: "the shift", x: 0.75, y: y, cx: -1, cy: i}}}, true
}

// pan is where the sound goes between left (the bottom) and right (the
// top) as time passes: as wide as its width, as quick as its rate.
func (c faceCtx) pan() (sketch, bool) {
	iw, ir := c.role(nil, "width", "depth", "amount"), c.role(nil, "frequency", "rate", "speed")
	if iw < 0 && ir < 0 {
		return sketch{}, false
	}
	width, cycles := 1.0, 2.0
	if iw >= 0 {
		width = c.frac(iw)
	}
	if ir >= 0 {
		cycles = 1 + 4*c.frac(ir)
	}
	var pts [][2]float64
	for k := 0; k <= 80; k++ {
		x := float64(k) / 80
		pts = append(pts, [2]float64{x, 0.5 + 0.48*width*math.Sin(2*math.Pi*cycles*x)})
	}
	return sketch{title: fmt.Sprintf("left ↕ right · width %d%%", int(math.Round(width*100))), pts: pts, ref: 0.5,
		handles: []handle{{name: "rate and width", x: 0.25 / cycles, y: 0.5 + 0.48*width, cx: ir, cy: iw, invX: true}}}, true
}

// ---- the sound's own spectrum -------------------------------------------

// spectrumOf is the spectrum of what plug-in name last gave out, as n
// heights from 0 to 1 across 20 Hz to 20 kHz (0 is 72 dB down), or nil
// when it gives out nothing.
func (a *App) spectrumOf(name string, n int) []float64 {
	w := a.plugs.Wave(name)
	if len(w) < 64 || n <= 0 {
		return nil
	}
	size := 1
	for size*2 <= len(w) {
		size *= 2
	}
	re, im := make([]float64, size), make([]float64, size)
	loud := false
	for i := range re {
		v := float64(w[len(w)-size+i])
		loud = loud || v > 1e-4 || v < -1e-4
		re[i] = v * (0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(size-1))) // a Hann window
	}
	if !loud {
		return nil
	}
	fft(re, im)
	const rate = float64(engine.SampleRate)
	out := make([]float64, n)
	for x := range out {
		// the loudest bin between this column's frequency and the next's
		lo, hi := xHz(float64(x)/float64(n)), xHz(float64(x+1)/float64(n))
		b0, b1 := int(lo*float64(size)/rate), int(hi*float64(size)/rate)
		peak := 0.0
		for b := max(1, b0); b <= min(size/2-1, max(b0, b1)); b++ {
			peak = math.Max(peak, math.Hypot(re[b], im[b]))
		}
		db := 20 * math.Log10(math.Max(peak/float64(size/4), 1e-9))
		out[x] = math.Max(0, math.Min(1, (db+72)/72))
	}
	return out
}

// fft is the Fourier transform of re and im in place: their length is a
// power of two.
func fft(re, im []float64) {
	n := len(re)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		ang := -2 * math.Pi / float64(size)
		for start := 0; start < n; start += size {
			for k := 0; k < size/2; k++ {
				wr, wi := math.Cos(ang*float64(k)), math.Sin(ang*float64(k))
				a, b := start+k, start+k+size/2
				tr, ti := re[b]*wr-im[b]*wi, re[b]*wi+im[b]*wr
				re[b], im[b] = re[a]-tr, im[a]-ti
				re[a], im[a] = re[a]+tr, im[a]+ti
			}
		}
	}
}
