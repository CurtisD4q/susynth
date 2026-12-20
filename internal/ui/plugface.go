package ui

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/CurtisD4q/min-kit/term"
)

// A plug-in's face: over its list of controls, the Play strip as knobs and
// a curve or two drawn from its controls (an envelope, a filter, an EQ, a
// compressor's transfer, a reverb's tail, a delay's echoes), in braille in
// the theme's colours. A plug-in can't hand over its own drawings, so the
// curves are sketches: standard shapes put through the values its controls
// show. v hides the face, and shows it again.

// faceH is the rows a face takes, a blank row under it included.
const faceH = 6

// faceRoom says whether a panel w wide and h tall has room for a face and
// still shows a useful list under it, on a terminal that draws braille.
func faceRoom(w, h int) bool { return w >= 40 && h >= 20 && !term.Profile().ASCIIOnly } // braille needs Unicode

// ---- dots ---------------------------------------------------------------

// dots is a braille drawing w cells wide and h tall: 2w by 4h dots, in two
// layers, lit (drawn in the accent) and dim (drawn where nothing is lit).
type dots struct {
	w, h     int
	lit, dim []uint8 // a cell's braille bits
}

func newDots(w, h int) *dots {
	return &dots{w: w, h: h, lit: make([]uint8, w*h), dim: make([]uint8, w*h)}
}

// brailleBit is the bit of dot (dx, dy) in a cell: dx 0-1, dy 0-3.
var brailleBit = [4][2]uint8{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// set puts dot (x, y) on, y down from the top; off the drawing it is not.
func (d *dots) set(x, y int, lit bool) {
	if x < 0 || y < 0 || x >= 2*d.w || y >= 4*d.h {
		return
	}
	c := y/4*d.w + x/2
	if lit {
		d.lit[c] |= brailleBit[y%4][x%2]
	} else {
		d.dim[c] |= brailleBit[y%4][x%2]
	}
}

// line draws from (x0, y0) to (x1, y1) in dots.
func (d *dots) line(x0, y0, x1, y1 float64, lit bool) {
	n := int(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))) + 1
	for k := 0; k <= n; k++ {
		t := float64(k) / float64(n)
		d.set(int(math.Round(x0+(x1-x0)*t)), int(math.Round(y0+(y1-y0)*t)), lit)
	}
}

// plot draws a sketch: points from 0 to 1 across and up, joined, or as
// bars from the bottom.
func (d *dots) plot(s sketch) {
	W, H := float64(2*d.w-1), float64(4*d.h-1)
	at := func(p [2]float64) (float64, float64) {
		return p[0] * W, H - math.Max(0, math.Min(1, p[1]))*H
	}
	if s.ref >= 0 { // a dotted line for 0 dB and the like
		y := int(math.Round(H - s.ref*H))
		for x := 0; x < 2*d.w; x += 2 {
			d.set(x, y, false)
		}
	}
	for x, h := range s.under { // the sound itself, faint, under the curve
		if h > 0 {
			d.set(x, int(math.Round(H-math.Min(1, h)*H)), false)
		}
	}
	for i, p := range s.pts {
		x, y := at(p)
		if s.bars {
			d.line(x, H, x, y, true)
			continue
		}
		if i > 0 {
			x0, y0 := at(s.pts[i-1])
			d.line(x0, y0, x, y, true)
		}
	}
}

// draw puts the drawing in f at (x, y).
func (d *dots) draw(f *frame, x, y int, lit, dim style) {
	for r := 0; r < d.h; r++ {
		for c := 0; c < d.w; c++ {
			i := r*d.w + c
			switch {
			case d.lit[i] != 0:
				f.put(x+c, y+r, rune(0x2800+int(d.lit[i])), lit)
			case d.dim[i] != 0:
				f.put(x+c, y+r, rune(0x2800+int(d.dim[i])), dim)
			}
		}
	}
}

// knob is a dial 4 cells wide and 2 tall, turned frac of the way (0 to 1)
// from bottom left, over the top, to bottom right.
func knob(frac float64) *dots {
	d := newDots(4, 2)
	frac = math.Max(0, math.Min(1, frac))
	const cx, cy, r = 3.5, 3.5, 3.4
	at := func(deg, rr float64) (float64, float64) {
		a := deg * math.Pi / 180
		return cx + rr*math.Cos(a), cy - rr*math.Sin(a)
	}
	turn := 225 - 270*frac
	for deg := 225.0; deg >= -45; deg -= 5 {
		x, y := at(deg, r)
		d.set(int(math.Round(x)), int(math.Round(y)), deg >= turn)
	}
	x, y := at(turn, r)
	d.line(cx, cy, x, y, true)
	return d
}

// ---- reading controls ---------------------------------------------------

var quantityRe = regexp.MustCompile(`^([-+]?(?:\d+\.?\d*|\.\d+)(?:e[-+]?\d+)?)\s*(?:(ms|msec|seconds?|sec|s|hz|khz|db|x)\b|(%|:\s*1))?`)

// quantity reads a control's value as the plug-in words it ("12.5 ms",
// "2.1 kHz", "-6 dB", "4:1", "35 %") into seconds, hertz, decibels, a
// ratio or a fraction, with that unit: "s", "hz", "db", "ratio", "frac",
// or "" for a bare number.
func quantity(text string) (v float64, unit string, ok bool) {
	t := strings.ToLower(strings.TrimSpace(text))
	m := quantityRe.FindStringSubmatch(t)
	if m == nil {
		return 0, "", false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, "", false
	}
	switch u := strings.ReplaceAll(m[2]+m[3], " ", ""); u {
	case "ms", "msec":
		return v / 1000, "s", true
	case "s", "sec", "second", "seconds":
		return v, "s", true
	case "hz":
		return v, "hz", true
	case "khz":
		return v * 1000, "hz", true
	case "db":
		return v, "db", true
	case "%":
		return v / 100, "frac", true
	case ":1", "x":
		return v, "ratio", true
	}
	return v, "", true
}

// faceCtx reads a plug-in's controls for its face.
type faceCtx struct {
	m    *plugModel
	val  func(i int) float64
	text func(i int, v float64) (string, bool) // the plug-in's words for a value
	bpm  float64                               // the tempo, for times that follow it (0: not known)
}

// role is the control whose name has one of words, in the order given,
// preferring one whose name also has a word of prefer; -1 for none.
func (c faceCtx) role(prefer []string, words ...string) int {
	for _, w := range words {
		best := -1
		for i, p := range c.m.params {
			n := strings.ToLower(p.Name)
			if !hasWord(n, w) {
				continue
			}
			if best < 0 {
				best = i
			}
			for _, pw := range prefer {
				if hasWord(n, pw) {
					return i
				}
			}
		}
		if best >= 0 {
			return best
		}
	}
	return -1
}

// frac is how far along its range control i is, 0 to 1.
func (c faceCtx) frac(i int) float64 {
	p := c.m.params[i]
	if p.Max <= p.Min {
		return 0
	}
	return math.Max(0, math.Min(1, (c.val(i)-p.Min)/(p.Max-p.Min)))
}

// in is control i in unit (as quantity names them), or else from its place
// in its range through guess.
func (c faceCtx) in(i int, unit string, guess func(frac float64) float64) float64 {
	if i < 0 {
		return guess(0.5)
	}
	if t, ok := c.text(i, c.val(i)); ok {
		if v, u, ok := quantity(t); ok && u == unit {
			return v
		}
	}
	return guess(c.frac(i))
}

// level is control i as a level from 0 to 1: decibels, a percentage, or a
// place in its range.
func (c faceCtx) level(i int) float64 {
	if i < 0 {
		return 0.7
	}
	if t, ok := c.text(i, c.val(i)); ok {
		if v, u, ok := quantity(t); ok {
			switch u {
			case "db":
				return math.Min(1, math.Pow(10, v/20))
			case "frac":
				return math.Max(0, math.Min(1, v))
			}
		}
	}
	return c.frac(i)
}

// ---- sketches -----------------------------------------------------------

// sketch is a curve to draw: points from 0 to 1 across and up.
type sketch struct {
	title   string
	pts     [][2]float64
	bars    bool    // each point a bar from the bottom
	ref     float64 // a dotted line at this height, or -1
	handles []handle
	// spectrum says the curve is drawn across 20 Hz to 20 kHz: the sound's
	// own spectrum can be drawn under it
	spectrum bool
	under    []float64 // heights from 0 to 1, a dot column each
}

// handle is a point of a sketch that can be taken hold of: moving it
// across turns control cx, and up and down control cy (-1: none; down
// raises it when inv). x and y are where it is drawn, 0 to 1.
type handle struct {
	name   string
	x, y   float64
	cx, cy int
	inv    bool // down raises cy
	invX   bool // left raises cx (a rate: the higher, the shorter)
}

// expGuess maps a place in a range to lo..hi on a log scale.
func expGuess(lo, hi float64) func(float64) float64 {
	return func(f float64) float64 { return lo * math.Pow(hi/lo, f) }
}

// linGuess maps a place in a range to lo..hi.
func linGuess(lo, hi float64) func(float64) float64 {
	return func(f float64) float64 { return lo + (hi-lo)*f }
}

// sketches are the curves a plug-in's face draws, most telling first.
func (c faceCtx) sketches() []sketch {
	if t := c.m.tune; t != nil && t.curves != nil { // curves chosen by hand for this plug-in
		if out := t.curves(c); len(out) > 0 {
			return out
		}
	}
	var out []sketch
	add := func(s sketch, ok bool) {
		if ok {
			out = append(out, s)
		}
	}
	switch c.m.kind {
	case "synth", "sampler", "FM synth", "drum machine":
		add(c.envelope())
		add(c.filter())
		add(c.wave())
	case "filter":
		add(c.filter())
	case "EQ":
		if s, ok := c.eq(); ok {
			out = append(out, s)
		} else {
			add(c.filter()) // one band, with no number to its name
		}
	case "dynamics":
		add(c.dynamics())
	case "gate":
		add(c.gate())
	case "expander":
		add(c.expander())
	case "limiter":
		add(c.limiter())
	case "reverb":
		add(c.reverb())
	case "delay":
		add(c.delay())
	case "distortion":
		add(c.distortion())
	case "modulation effect":
		add(c.modulation())
	case "pitch shifter":
		add(c.pitch())
	case "stereo":
		add(c.pan())
	default:
		add(c.envelope())
		add(c.wave())
	}
	return out
}

var ampWords = []string{"amp", "amplitude", "vca", "volume", "env1", "eg1"}

// envelope is attack, decay, sustain and release, on a scale that keeps
// a short attack in sight.
func (c faceCtx) envelope() (sketch, bool) { return c.envelopeOf(ampWords, "env") }

// envelopeOf is the envelope whose controls' names have a word of prefer,
// titled label.
func (c faceCtx) envelopeOf(prefer []string, label string) (sketch, bool) {
	ia, id, is, ir := c.role(prefer, "attack"), c.role(prefer, "decay"), c.role(prefer, "sustain"), c.role(prefer, "release")
	if ia < 0 || ir < 0 {
		return sketch{}, false
	}
	secs := expGuess(0.001, 5)
	a, r := c.in(ia, "s", secs), c.in(ir, "s", secs)
	d, s := 0.0, 1.0
	if id >= 0 {
		d = c.in(id, "s", secs)
	}
	if is >= 0 {
		s = c.level(is)
	}
	wa, wd, wr := 0.04+math.Sqrt(a), 0.04+math.Sqrt(d), 0.04+math.Sqrt(r)
	hold := 0.35 * (wa + wd + wr)
	all := wa + wd + hold + wr
	var pts [][2]float64
	pts = append(pts, [2]float64{0, 0}, [2]float64{wa / all, 1})
	for k := 1; k <= 12; k++ { // decay to the sustain
		u := float64(k) / 12
		pts = append(pts, [2]float64{(wa + wd*u) / all, s + (1-s)*math.Exp(-5*u)*(1-u)})
	}
	pts = append(pts, [2]float64{(wa + wd + hold) / all, s})
	for k := 1; k <= 12; k++ { // and on to silence
		u := float64(k) / 12
		pts = append(pts, [2]float64{(wa + wd + hold + wr*u) / all, s * math.Exp(-5*u) * (1 - u)})
	}
	hs := []handle{{name: "attack", x: wa / all, y: 1, cx: ia, cy: -1}}
	if id >= 0 || is >= 0 {
		hs = append(hs, handle{name: "decay and sustain", x: (wa + wd) / all, y: s, cx: id, cy: is})
	}
	hs = append(hs, handle{name: "release", x: (wa + wd + hold + wr*0.4) / all, y: s * 0.15, cx: ir, cy: -1})
	return sketch{title: fmt.Sprintf("%s · A%s D%s S%d%% R%s", label, secsWords(a), secsWords(d), int(math.Round(s*100)), secsWords(r)),
		pts: pts, ref: -1, handles: hs}, true
}

// secsWords is a time in a few characters: 12ms, 1.2s.
func secsWords(s float64) string {
	if s < 1 {
		return fmt.Sprintf("%.0fms", s*1000)
	}
	return fmt.Sprintf("%.3gs", s)
}

// hzWords is a frequency in a few characters: 440Hz, 2.1k.
func hzWords(f float64) string {
	if f < 1000 {
		return fmt.Sprintf("%.0fHz", f)
	}
	return fmt.Sprintf("%.3gk", f/1000)
}

// xHz is the frequency at x across 20 Hz to 20 kHz.
func xHz(x float64) float64 { return 20 * math.Pow(1000, x) }

// filter is a two-pole filter's response at its cutoff and resonance,
// low-pass unless its type says high or band.
func (c faceCtx) filter() (sketch, bool) {
	ic := c.role([]string{"filter", "vcf", "filter1", "f1"}, "cutoff", "frequency", "freq")
	if ic < 0 {
		return sketch{}, false
	}
	fc := c.in(ic, "hz", expGuess(20, 20000))
	q := 0.707
	ir := c.role([]string{"filter", "vcf"}, "resonance", "reso", "res", "q", "emphasis")
	if ir >= 0 {
		q = 0.707 + 8*c.frac(ir)
	}
	kind := "low-pass"
	if it := c.role([]string{"filter", "vcf"}, "type", "mode"); it >= 0 {
		if sh := c.m.shapes[c.m.params[it].ID]; len(sh.Options) > 0 {
			l := strings.ToLower(sh.Options[sh.Nearest(c.val(it))].Label)
			// a shelf, a bell or a notch: drawn as an EQ's band is
			if shape, ok := bandShape(l); ok && (shape == bandLowShelf || shape == bandHighShelf || shape == bandBell || shape == bandNotch) {
				return c.shelf(shape, ic, ir, fc), true
			}
			switch {
			case strings.Contains(l, "high") || strings.Contains(l, "hp") || strings.Contains(l, "hi-pass"):
				kind = "high-pass"
			case strings.Contains(l, "band") || strings.Contains(l, "bp"):
				kind = "band-pass"
			}
		}
	}
	const top, bottom = 24.0, -36.0
	var pts [][2]float64
	for k := 0; k <= 60; k++ {
		x := float64(k) / 60
		r := xHz(x) / fc
		den := math.Sqrt((1-r*r)*(1-r*r) + (r/q)*(r/q))
		mag := 1 / den
		switch kind {
		case "high-pass":
			mag = r * r / den
		case "band-pass":
			mag = (r / q) / den
		}
		db := 20 * math.Log10(math.Max(mag, 1e-6))
		pts = append(pts, [2]float64{x, (db - bottom) / (top - bottom)})
	}
	hx := math.Max(0, math.Min(1, math.Log(math.Max(fc, 20)/20)/math.Log(1000)))
	hy := (20*math.Log10(q) - bottom) / (top - bottom)
	if kind == "band-pass" {
		hy = -bottom / (top - bottom)
	}
	return sketch{title: fmt.Sprintf("%s · %s · Q %.1f", kind, hzWords(fc), q), pts: pts, ref: -bottom / (top - bottom), spectrum: true,
		handles: []handle{{name: "cutoff and resonance", x: hx, y: hy, cx: ic, cy: ir}}}, true
}

// shelf is a filter that is a shelf, a bell or a notch at fc: its gain is
// the control named gain, and its handle moves both.
func (c faceCtx) shelf(shape string, ic, ir int, fc float64) sketch {
	const span = 18.0
	ig := c.role([]string{"filter"}, "gain", "boost")
	g := 0.0
	if ig >= 0 && shape != bandNotch {
		g = math.Max(-2*span, math.Min(2*span, c.db(ig, -span, span)))
	}
	q := 1.0
	if ir >= 0 {
		q = 0.4 + 4*c.frac(ir)
	}
	var pts [][2]float64
	for k := 0; k <= 60; k++ {
		x := float64(k) / 60
		pts = append(pts, [2]float64{x, (bandGain(shape, xHz(x), fc, g, q) + span) / (2 * span)})
	}
	h := handle{name: "frequency and gain", x: hzX(fc), y: (g + span) / (2 * span), cx: ic, cy: ig}
	title := fmt.Sprintf("%s · %s · %+.3gdB", shape, hzWords(fc), g)
	if shape == bandNotch {
		h = handle{name: "frequency and width", x: hzX(fc), y: 0.5, cx: ic, cy: ir}
		title = fmt.Sprintf("%s · %s", shape, hzWords(fc))
	}
	return sketch{title: title, pts: pts, ref: 0.5, handles: []handle{h}}
}

// hzX is where a frequency falls across 20 Hz to 20 kHz.
func hzX(f float64) float64 {
	return math.Max(0, math.Min(1, math.Log(math.Max(f, 20)/20)/math.Log(1000)))
}

// eq is the sum of an EQ's bands: the controls whose names share a
// band's number, each band a bell at its frequency, gain and width, or
// the shelf, cut or notch its type or its name says it is.
func (c faceCtx) eq() (sketch, bool) {
	type band struct {
		f, g, q, t int
		shape      string
	}
	bands := map[string]*band{}
	var order []string
	for i, p := range c.m.params {
		n := strings.ToLower(p.Name)
		key, shape, ok := bandKey(n)
		if !ok {
			continue
		}
		b := bands[key]
		if b == nil {
			b = &band{f: -1, g: -1, q: -1, t: -1, shape: shape}
			bands[key] = b
			order = append(order, key)
		}
		switch {
		case hasWord(n, "type"):
			b.t = i
		case strings.Contains(n, "freq"):
			b.f = i
		case strings.Contains(n, "gain") || strings.Contains(n, "boost"):
			b.g = i
		case hasWord(n, "q") || strings.Contains(n, "width") || strings.Contains(n, "bandwidth") || strings.Contains(n, "quality"):
			b.q = i
		case (shape == bandLowCut || shape == bandHighCut) && b.f < 0:
			b.f = i // "Low Cut" alone is its frequency
		}
	}
	const span = 18.0
	sum := make([]float64, 61)
	used := 0
	var hs []handle
	var others []string
	for _, key := range order {
		b := bands[key]
		shape := b.shape
		if shape == "" {
			shape = bandBell
		}
		if b.t >= 0 {
			if t, ok := c.text(b.t, c.val(b.t)); ok {
				if s, ok := bandShape(t); ok {
					shape = s
				}
			}
		}
		cut := shape == bandLowCut || shape == bandHighCut || shape == bandNotch || shape == bandPass
		if shape == bandOff || b.f < 0 || (b.g < 0 && !cut) {
			continue
		}
		used++
		f0 := c.in(b.f, "hz", expGuess(20, 20000))
		if p := c.m.params[b.f]; p.Min >= 10 && p.Max > 1000 {
			if _, ok := c.text(b.f, c.val(b.f)); !ok {
				f0 = c.val(b.f) // its own number is the frequency
			}
		}
		g := 0.0
		if b.g >= 0 {
			g = c.db(b.g, -span, span)
		}
		q := 1.0
		if b.q >= 0 {
			q = 0.4 + 4*c.frac(b.q)
		}
		h := handle{name: "band " + key, x: hzX(f0), y: math.Max(0, math.Min(1, (g+span)/(2*span))), cx: b.f, cy: b.g}
		if shape != bandBell {
			h.name = shape
			others = append(others, shape)
		}
		if cut {
			h.y, h.cy = 0.5, b.q
		}
		hs = append(hs, h)
		for k := range sum {
			sum[k] += bandGain(shape, xHz(float64(k)/60), f0, g, q)
		}
	}
	if used == 0 {
		if s, ok := c.graphic(); ok {
			return s, true
		}
		// bands, and every one switched off: a flat line, not some other curve
		n := 0
		for _, key := range order {
			if bands[key].f >= 0 {
				n++
			}
		}
		if n < 2 {
			return sketch{}, false
		}
		return sketch{title: fmt.Sprintf("EQ · %d bands, all off", n), pts: [][2]float64{{0, 0.5}, {1, 0.5}}, ref: 0.5, spectrum: true}, true
	}
	pts := make([][2]float64, len(sum))
	for k, db := range sum {
		pts[k] = [2]float64{float64(k) / 60, (db + span) / (2 * span)}
	}
	title := fmt.Sprintf("EQ · %d bands · ±%gdB", used, span)
	if len(others) > 0 && len(others) <= 2 {
		title = fmt.Sprintf("EQ · %d bands · %s · ±%gdB", used, strings.Join(others, ", "), span)
	}
	return sketch{title: title, pts: pts, ref: 0.5, handles: hs, spectrum: true}, true
}

// dynamics is a compressor's transfer: level in, from -60 dB to 0, to
// level out.
func (c faceCtx) dynamics() (sketch, bool) {
	it := c.role(nil, "threshold", "thresh")
	if it < 0 {
		return sketch{}, false
	}
	thr := c.db(it, -60, 0)
	ir := c.role(nil, "ratio")
	ratio := math.Max(1, c.ratio(ir, 20))
	knee := 0.0
	if ik := c.role(nil, "knee"); ik >= 0 {
		knee = math.Max(0, c.in(ik, "db", linGuess(0, 24)))
	}
	var pts [][2]float64
	for k := 0; k <= 60; k++ {
		in := -60 + float64(k)
		out := in
		switch over := in - thr; {
		case knee > 0 && math.Abs(over) <= knee/2:
			out = in + (1/ratio-1)*(over+knee/2)*(over+knee/2)/(2*knee)
		case over > 0:
			out = thr + over/ratio
		}
		pts = append(pts, [2]float64{float64(k) / 60, (out + 60) / 60})
	}
	ht := math.Max(0, math.Min(1, (thr+60)/60))
	return sketch{title: fmt.Sprintf("compressor · %gdB · %.3g:1", math.Round(thr*10)/10, ratio), pts: pts, ref: -1,
		handles: []handle{{name: "threshold and ratio", x: ht, y: ht, cx: it, cy: ir, inv: true}}}, true
}

// reverb is its tail: silence for the pre-delay, then a fall over the
// decay time.
func (c faceCtx) reverb() (sketch, bool) {
	id := c.role(nil, "decay", "time", "size", "length", "rt60")
	if id < 0 {
		return sketch{}, false
	}
	t := c.in(id, "s", linGuess(0.3, 8))
	pre := 0.0
	if ip := c.role(nil, "predelay", "pre-delay", "pre"); ip >= 0 {
		pre = c.in(ip, "s", linGuess(0, 0.25))
	}
	all := pre + 1.2*t
	var pts [][2]float64
	for k := 0; k <= 40; k++ {
		x := float64(k) / 40
		at := x * all
		y := 0.0
		if at >= pre {
			y = math.Exp(-6.9 * (at - pre) / t)
		}
		pts = append(pts, [2]float64{x, y})
	}
	return sketch{title: fmt.Sprintf("reverb tail · %s · pre %s", secsWords(t), secsWords(pre)), pts: pts, bars: true, ref: -1,
		handles: []handle{{name: "decay", x: (pre + 0.5*t) / all, y: 0.4, cx: id, cy: -1}}}, true
}

// delay is its echoes: one a delay time apart, each quieter by the
// feedback.
func (c faceCtx) delay() (sketch, bool) {
	it := c.role(nil, "time", "delay", "length")
	if it < 0 {
		return sketch{}, false
	}
	t := math.Max(0.01, c.in(it, "s", linGuess(0.05, 1.5)))
	// in time with the tempo: its time is a note's length, and the handle
	// moves the control that says which
	every := "every " + secsWords(t)
	if ctl, beats, named, on := c.synced(); on {
		every = "in time with the tempo"
		if named && c.bpm > 0 {
			t = beats * 60 / c.bpm
			w, _ := c.text(ctl, c.val(ctl))
			every = fmt.Sprintf("%s · %s at %.0f bpm", strings.TrimSpace(w), secsWords(t), c.bpm)
		} else if named {
			w, _ := c.text(ctl, c.val(ctl))
			every = strings.TrimSpace(w) + " of the tempo"
		}
		if ctl >= 0 {
			it = ctl
		}
	}
	fb := 0.4
	ifb := c.role(nil, "feedback", "fb", "repeats")
	if ifb >= 0 {
		fb = math.Min(0.98, c.level(ifb))
	}
	n := 8
	pts := [][2]float64{{0, 1}}
	for k := 1; k <= n; k++ {
		pts = append(pts, [2]float64{float64(k) / float64(n+1), 0.85 * math.Pow(fb, float64(k-1))})
	}
	return sketch{title: fmt.Sprintf("echoes · %s · feedback %d%%", every, int(math.Round(fb*100))), pts: pts, bars: true, ref: -1,
		handles: []handle{{name: "time and feedback", x: 2 / float64(n+1), y: 0.85 * fb, cx: it, cy: ifb}}}, true
}

// distortion is its curve: level in to level out, through a tanh as hard
// as its drive.
func (c faceCtx) distortion() (sketch, bool) {
	id := c.role(nil, "drive", "gain", "amount", "threshold")
	if id < 0 {
		return sketch{}, false
	}
	g := 1 + 19*c.frac(id)
	var pts [][2]float64
	for k := 0; k <= 40; k++ {
		x := -1 + 2*float64(k)/40
		pts = append(pts, [2]float64{float64(k) / 40, 0.5 + 0.5*math.Tanh(g*x)/math.Tanh(g)})
	}
	return sketch{title: fmt.Sprintf("drive curve · ×%.1f", g), pts: pts, ref: 0.5,
		handles: []handle{{name: "drive", x: 0.75, y: 0.5 + 0.5*math.Tanh(g*0.5)/math.Tanh(g), cx: -1, cy: id}}}, true
}

// modulation is its LFO: a sine as deep as its depth, as quick as its rate.
func (c faceCtx) modulation() (sketch, bool) {
	ir, id := c.role(nil, "rate", "speed", "frequency"), c.role(nil, "depth", "amount", "intensity")
	if ir < 0 && id < 0 {
		return sketch{}, false
	}
	cycles, depth := 2.0, 0.7
	if ir >= 0 {
		cycles = 1 + 3*c.frac(ir)
	}
	if id >= 0 {
		depth = c.level(id)
	}
	var pts [][2]float64
	for k := 0; k <= 60; k++ {
		x := float64(k) / 60
		pts = append(pts, [2]float64{x, 0.5 + 0.48*depth*math.Sin(2*math.Pi*cycles*x)})
	}
	return sketch{title: fmt.Sprintf("LFO · depth %d%%", int(math.Round(depth*100))), pts: pts, ref: 0.5,
		handles: []handle{{name: "rate and depth", x: 0.25 / cycles, y: 0.5 + 0.48*depth, cx: ir, cy: id}}}, true
}

// ---- drawing ------------------------------------------------------------

// faceKnobs is the controls the face shows as knobs: the Play strip's page.
func (a *App) faceKnobs(m *plugModel) []int {
	if len(m.pages) == 0 {
		return nil
	}
	pg := m.pages[max(0, min(a.ps.spage, len(m.pages)-1))]
	return pg.ctls
}

// drawFace draws a plug-in's face in rows y to y+faceH-2 of f, w wide:
// its curves on the left, its Play strip's knobs on the right. cur is the
// control the cursor is on, or -1; coded says which controls a set line
// sets.
func (a *App) drawFace(f *frame, y, w int, m *plugModel, c faceCtx, cur int, coded func(i int) bool) {
	th := a.th
	bg := th.Base.bg
	lit := style{fg: th.Pane.fg, bg: bg}
	dim := style{fg: th.Muted.fg, bg: bg}
	knobs := a.faceKnobs(m)
	const kw = 9 // a knob's column, its gap included
	sk := c.sketches()
	kn := min(len(knobs), 8)
	// the sound as it plays: its meters at the left, where there is room
	// for them beside a curve, and an instrument's keys under the face
	x0 := 0
	if live, ok := a.plugs.Live(a.ps.plug); ok {
		if mw := metersW(live, m.kind); w-mw >= 50 {
			x0 = a.drawMeters(f, 0, y, a.ps.plug, c, live)
		}
		if !live.Effect {
			a.drawKeys(f, 0, y+faceH-1, w, live.Keys)
		}
	}
	w -= x0
	curveW := w
	if kn > 0 {
		curveW = w - kn*kw - 2
	}
	// a curve at 24 cells or more, and on a wide panel two of them when
	// there are two to draw: knobs give way first (the list has them all)
	room := 24
	if len(sk) > 1 && w >= 100 {
		room = 2*26 + 2
	}
	for kn > 0 && len(sk) > 0 && curveW < room {
		kn--
		curveW = w - kn*kw - 2
		if kn == 0 {
			curveW = w
		}
	}
	nc := 0
	if len(sk) > 0 {
		nc = max(1, min(len(sk), curveW/26))
	}
	x := x0
	if nc > 0 {
		cw := min(40, (curveW-(nc-1)*2)/nc)
		for k := 0; k < nc; k++ {
			d := newDots(cw, 4)
			if sk[k].spectrum {
				sk[k].under = a.spectrumOf(a.ps.plug, 2*cw)
			}
			d.plot(sk[k])
			d.draw(f, x, y, lit, dim)
			title := sk[k].title
			for hi, h := range sk[k].handles {
				hx, hy := x+handleCell(h.x, cw), y+3-handleCell(h.y, 4)
				n := a.handleNo(sk, k, hi)
				switch {
				case a.ps.curve && n == a.ps.handle:
					f.put(hx, hy, '◆', style{fg: th.Toast.fg, bg: bg, bold: true})
					title = "◆ " + h.name + " · ←→ ↑↓ move it · Tab the next · c done"
				case a.ps.curve:
					f.put(hx, hy, '◇', lit)
				}
			}
			f.text(x, y+4, title, dim, cw)
			a.curveHit(x, y, cw, m, c, sk, k)
			x += cw + 2
		}
	}
	if kn == 0 {
		return
	}
	if nc == 0 {
		x = x0
	} else {
		x = max(x, x0+w-kn*kw)
	}
	for k := 0; k < kn; k++ {
		i := knobs[k]
		p := m.params[i]
		kx := x + k*kw
		kl := lit
		if coded(i) {
			kl = style{fg: th.Comment.fg, bg: bg} // a set line sets it: in the code's colour
		}
		knob(c.frac(i)).draw(f, kx+2, y, kl, dim)
		ns := style{fg: th.Text.fg, bg: bg}
		if i == cur {
			ns = style{fg: th.Pane.fg, bg: bg, bold: true} // not the cursor row's colours: the row would be taken for the cursor's
		}
		label := []rune(knobName(p.Name, kw-1))
		lx := kx + (kw-1-len(label))/2
		f.text(lx, y+2, string(label), ns, kw-1)
		vw := []rune(a.valueWords(a.ps.plug, m, p, c.val(i)))
		if len(vw) > kw-1 {
			vw = vw[:kw-1]
		}
		f.text(kx+(kw-1-len(vw))/2, y+3, string(vw), dim, kw-1)
	}
}

// faceOf is what a face reads a plug-in's controls through.
func (a *App) faceOf(name string, m *plugModel, val func(i int) (float64, bool)) faceCtx {
	return faceCtx{m: m, bpm: a.eng.BPM(),
		val: func(i int) float64 { v, _ := val(i); return v },
		text: func(i int, v float64) (string, bool) {
			p := m.params[i]
			if m.tune != nil && m.tune.words != nil {
				if t, ok := m.tune.words(name, p, v); ok {
					return t, true
				}
			}
			if sh := m.shapes[p.ID]; len(sh.Options) > 0 {
				return sh.Options[sh.Nearest(v)].Label, true
			}
			return a.plugs.Text(name, p.ID, v)
		}}
}

// knobName is a control's name in n cells, under its knob: its last words
// when the first make it too long ("Amp Attack" is "Attack"), cut short
// when one word still is.
func knobName(name string, n int) string {
	fits := func(w []string) bool { return len([]rune(strings.Join(w, " "))) <= n }
	all := strings.Fields(name)
	if len(all) == 0 || fits(all) {
		return strings.Join(all, " ")
	}
	// a number at its end says which of several it is: it stays
	if last := all[len(all)-1]; len(all) > 1 && strings.Trim(last, "0123456789") == "" && len(last)+2 <= n {
		return knobName(strings.Join(all[:len(all)-1], " "), n-len(last)-1) + " " + last
	}
	w := append([]string(nil), all...)
	for i, word := range w { // In gain and Out gain, not gain twice
		switch strings.ToLower(word) {
		case "input":
			w[i] = "In"
		case "output":
			w[i] = "Out"
		}
	}
	if fits(w) {
		return strings.Join(w, " ")
	}
	short := append([]string(nil), w...)
	for i := range short[:len(short)-1] { // Att time and Rel time, not time twice
		if r := []rune(short[i]); len(r) > 3 {
			short[i] = string(r[:3])
		}
	}
	if fits(short) {
		return strings.Join(short, " ")
	}
	// a last word that says little by itself keeps the one before it, and
	// is cut: Dry Leve and Lat Leve, not Level twice
	if r, head := []rune(strings.Join(short, " ")), len([]rune(strings.Join(short[:len(short)-1], " "))); plainWord[strings.ToLower(short[len(short)-1])] && n-head-1 >= 4 {
		return string(r[:n])
	}
	for len(w) > 1 && !fits(w) {
		w = w[1:]
	}
	// what is left should start with what it is, not a number or "EG" cut
	// off from the words before ("A Filter 1 Cutoff" is "Cutoff")
	for len(w) > 1 && (w[0] == "EG" || strings.Trim(w[0], "0123456789") == "") {
		w = w[1:]
	}
	r := []rune(strings.Join(w, " "))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// ---- taking hold of a curve ---------------------------------------------

// A curve can be changed where it is drawn: c puts the cursor on its
// first handle (Tab the next), the arrows move the controls behind it,
// and the mouse drags a handle. A handle moves the controls a share of
// their range, as far as the pointer moves across the drawing; the curve
// then follows the controls, so the handle and the pointer need not stay
// together.

// handleCell is the cell, of n, that a place from 0 to 1 falls in.
func handleCell(v float64, n int) int {
	return max(0, min(n-1, int(math.Round(v*float64(n-1)))))
}

// handleNo is the place of sketch k's handle hi among all the handles
// shown, and handleAt the other way round.
func (a *App) handleNo(sk []sketch, k, hi int) int {
	n := 0
	for i := 0; i < k; i++ {
		n += len(sk[i].handles)
	}
	return n + hi
}

func handleAt(sk []sketch, n int) (handle, bool) {
	for _, s := range sk {
		if n < len(s.handles) {
			return s.handles[n], true
		}
		n -= len(s.handles)
	}
	return handle{}, false
}

func handleCount(sk []sketch) int {
	n := 0
	for _, s := range sk {
		n += len(s.handles)
	}
	return n
}

// curveKey is a key while a curve is held (a.ps.curve). It reports
// whether the key was the curve's.
func (a *App) curveKey(name string, m *plugModel, k key) bool {
	c := a.faceOf(name, m, func(i int) (float64, bool) { return a.controlValue(name, m.params[i]), true })
	sk := c.sketches()
	n := handleCount(sk)
	isRune := func(r rune) bool { return k.kind == kRune && !k.alt && k.r == r }
	if n == 0 || isRune('c') || k.kind == kEsc {
		a.ps.curve = false
		return true
	}
	a.ps.handle = max(0, min(n-1, a.ps.handle))
	h, _ := handleAt(sk, a.ps.handle)
	turn := func(i, dir int) {
		if i >= 0 {
			a.nudgeCtl(name, m, m.params[i], dir, k.shift)
		}
	}
	up, across := 1, 1
	if h.inv {
		up = -1
	}
	if h.invX {
		across = -1
	}
	switch {
	case k.kind == kTab && k.shift:
		a.ps.handle = (a.ps.handle + n - 1) % n
	case k.kind == kTab:
		a.ps.handle = (a.ps.handle + 1) % n
	case k.kind == kLeft:
		turn(h.cx, -across)
	case k.kind == kRight:
		turn(h.cx, across)
	case k.kind == kUp:
		turn(h.cy, up)
	case k.kind == kDown:
		turn(h.cy, -up)
	default:
		return false
	}
	return true
}

// curveHit makes sketch k, drawn cw cells wide at x, y, take the mouse: a
// press takes hold of its nearest handle, and a drag moves it.
func (a *App) curveHit(x, y, cw int, m *plugModel, c faceCtx, sk []sketch, k int) {
	hs := sk[k].handles
	if len(hs) == 0 {
		return
	}
	name := a.ps.plug
	first := a.handleNo(sk, k, 0)
	a.onHit(x, y, cw, 4, func(e mouseEv) bool {
		if e.btn != mLeft {
			return false
		}
		best, far := 0, math.MaxFloat64
		for hi, h := range hs {
			dx, dy := float64(e.x-(x+handleCell(h.x, cw))), float64(e.y-(y+3-handleCell(h.y, 4)))*2
			if d := dx*dx + dy*dy; d < far {
				best, far = hi, d
			}
		}
		h := hs[best]
		a.ps.curve, a.ps.handle = true, first+best
		start := func(i int) float64 {
			if i < 0 {
				return 0
			}
			return c.frac(i)
		}
		fx, fy, x0, y0 := start(h.cx), start(h.cy), e.x, e.y
		set := func(i int, frac float64) {
			if i < 0 {
				return
			}
			p := m.params[i]
			if v := p.Min + math.Max(0, math.Min(1, frac))*(p.Max-p.Min); v != a.controlValue(name, p) {
				a.setControl(name, p, v)
			}
		}
		// where the handle would be with control i at frac, the other
		// controls as they are now: across (0) or up (1)
		where := func(i int, frac float64, axis int) float64 {
			now := func(j int) (float64, bool) { return a.controlValue(name, m.params[j]), true }
			over := a.faceOf(name, m, func(j int) (float64, bool) {
				if j == i {
					return m.params[i].Min + frac*(m.params[i].Max-m.params[i].Min), true
				}
				return now(j)
			})
			if s := over.sketches(); k < len(s) && best < len(s[k].handles) {
				hh := s[k].handles[best]
				return [2]float64{hh.x, hh.y}[axis]
			}
			return math.NaN()
		}
		a.startDrag(func(px, py int, _ bool) {
			// the handle follows the pointer where its place can be worked
			// out from its control; else it moves as far as the pointer has
			tx := float64(px-x) / float64(max(1, cw-1))
			if f, ok := solve(func(f float64) float64 { return where(h.cx, f, 0) }, tx); h.cx >= 0 && ok {
				set(h.cx, f)
			} else {
				dx := float64(px-x0) / float64(cw)
				if h.invX {
					dx = -dx
				}
				set(h.cx, fx+dx)
			}
			ty := float64(y+3-py) / 3
			if f, ok := solve(func(f float64) float64 { return where(h.cy, f, 1) }, ty); h.cy >= 0 && ok {
				set(h.cy, f)
			} else {
				dy := float64(y0-py) / 4
				if h.inv {
					dy = -dy
				}
				set(h.cy, fy+dy)
			}
		})
		return true
	})
}

// solve finds the place from 0 to 1 at which at is nearest to want: 33
// places tried, then the best one's neighbourhood again. ok is false when
// at does not move with its place (the handle does not follow that
// control), or is not a number.
func solve(at func(frac float64) float64, want float64) (frac float64, ok bool) {
	lo, hi := math.Inf(1), math.Inf(-1)
	best, far := 0.0, math.Inf(1)
	try := func(f float64) {
		v := at(f)
		if v != v {
			return
		}
		lo, hi = math.Min(lo, v), math.Max(hi, v)
		if d := math.Abs(v - want); d < far {
			best, far = f, d
		}
	}
	for k := 0; k <= 32; k++ {
		try(float64(k) / 32)
	}
	if !(hi-lo > 0.02) {
		return 0, false
	}
	for k, mid := -8, best; k <= 8; k++ {
		if f := mid + float64(k)/(32*8); f >= 0 && f <= 1 {
			try(f)
		}
	}
	return best, true
}

// plainWord are the words many of a plug-in's controls end in.
var plainWord = map[string]bool{"level": true, "gain": true, "time": true, "mix": true, "type": true, "mode": true, "rate": true,
	"depth": true, "amount": true, "frequency": true, "threshold": true, "send": true, "cut": true, "cross": true, "mult": true}
