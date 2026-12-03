package mint

import (
	"fmt"
	"image"
	"math"
	"strings"
)

// Pictures and charts, in characters.
//
// Everything here is drawn with ordinary characters and the 256 colours,
// so it shows in any terminal Mint runs in, over ssh and inside tmux:
//
//   - Sparkline is one line of bars for a row of numbers, to put in a
//     label or beside a value.
//   - Paint.Plot is a line chart in braille dots, eight to a cell.
//   - Paint.Bars is a bar chart with eighth-of-a-cell steps.
//   - Paint.Image is a picture in half-cell blocks, two pixels to a cell.
//
// The pixel protocols some terminals have (kitty, sixel) are not used.

var sparks = []rune("▁▂▃▄▅▆▇█")

// Sparkline is values as one line of bars, the lowest value the shortest
// bar and the highest the tallest. Values that are all the same give a
// level line; NaN gives a gap.
func Sparkline(values []float64) string {
	lo, hi, ok := span(values)
	if !ok {
		return strings.Repeat(" ", len(values))
	}
	var b strings.Builder
	for _, v := range values {
		switch {
		case math.IsNaN(v) || math.IsInf(v, 0):
			b.WriteRune(' ')
		case hi == lo:
			b.WriteRune(sparks[3])
		default:
			b.WriteRune(sparks[clampInt(int((v-lo)/(hi-lo)*float64(len(sparks)-1)+0.5), 0, len(sparks)-1)])
		}
	}
	return b.String()
}

// span is the lowest and highest of the values that are numbers.
func span(values []float64) (lo, hi float64, ok bool) {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		if !ok {
			lo, hi, ok = v, v, true
			continue
		}
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	return
}

// Plot draws values as a line chart in the w by h cells from x0, y0, in
// braille dots: two across and four down in each cell. The values are
// spread across the width, the lowest at the bottom and the highest at
// the top, and joined up. It returns the lowest and highest, for labels.
func (p *Paint) Plot(x0, y0, w, h int, values []float64, role Role) (lo, hi float64) {
	lo, hi, ok := span(values)
	if !ok || w < 1 || h < 1 {
		return lo, hi
	}
	dw, dh := w*2, h*4
	dots := make([]bool, dw*dh)
	at := func(i int) (int, int, bool) {
		v := values[i]
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, 0, false
		}
		x := 0
		if len(values) > 1 {
			x = i * (dw - 1) / (len(values) - 1)
		}
		y := dh / 2
		if hi > lo {
			y = int((hi-v)/(hi-lo)*float64(dh-1) + 0.5)
		}
		return x, y, true
	}
	px, py, have := 0, 0, false
	for i := range values {
		x, y, ok := at(i)
		if !ok {
			have = false
			continue
		}
		if have {
			// join the last point to this one
			steps := max(abs(x-px), abs(y-py), 1)
			for s := 0; s <= steps; s++ {
				dots[(py+(y-py)*s/steps)*dw+px+(x-px)*s/steps] = true
			}
		} else {
			dots[y*dw+x] = true
		}
		px, py, have = x, y, true
	}
	// braille: dots 1-3 and 7 down the left, 4-6 and 8 down the right
	bit := [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}
	for cy := 0; cy < h; cy++ {
		for cx := 0; cx < w; cx++ {
			var r rune
			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 2; dx++ {
					if dots[(cy*4+dy)*dw+cx*2+dx] {
						r |= bit[dy][dx]
					}
				}
			}
			if r != 0 {
				p.Set(x0+cx, y0+cy, 0x2800+r, role)
			}
		}
	}
	return lo, hi
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Bars draws values as bars standing on the bottom of the w by h cells
// from x0, y0, the tallest the full height, in steps of an eighth of a
// cell. Each bar is as wide as the room allows, with a gap between bars
// where there is room for one. Values below zero count as zero.
func (p *Paint) Bars(x0, y0, w, h int, values []float64, role Role) {
	n := len(values)
	if n == 0 || w < 1 || h < 1 {
		return
	}
	_, hi, ok := span(values)
	if !ok || hi <= 0 {
		return
	}
	bw, gap := max(1, w/n), 0
	if bw >= 3 {
		bw, gap = bw-1, 1
	}
	for i, v := range values {
		x := x0 + i*(bw+gap)
		if x+bw > x0+w || math.IsNaN(v) || v <= 0 {
			continue
		}
		eighths := clampInt(int(v/hi*float64(h*8)+0.5), 1, h*8)
		for row := 0; row < h; row++ {
			fill := clampInt(eighths-row*8, 0, 8)
			if fill == 0 {
				break
			}
			for c := 0; c < bw; c++ {
				p.Set(x+c, y0+h-1-row, sparks[fill-1], role)
			}
		}
	}
}

// Image draws img in the w by h cells from x0, y0 in half-cell blocks: two
// pixels, one above the other, to a cell, in the nearest of the 256
// colours. The picture keeps its shape and is centred in the room; a cell
// is about twice as tall as it is wide, so its two pixels are near
// enough square. Without colour it is drawn in shades of grey characters.
func (p *Paint) Image(x0, y0, w, h int, img image.Image) {
	if img == nil || w < 1 || h < 1 {
		return
	}
	b := img.Bounds()
	if b.Dx() < 1 || b.Dy() < 1 {
		return
	}
	// Fit the picture into w by 2h pixels.
	pw, ph := w, h*2
	if b.Dx()*ph > b.Dy()*pw {
		ph = max(1, b.Dy()*pw/b.Dx())
	} else {
		pw = max(1, b.Dx()*ph/b.Dy())
	}
	ph += ph % 2
	ox, oy := x0+(w-pw)/2, y0+(h-ph/2)/2
	// Each pixel is the average of the part of the picture under it.
	pix := func(x, y int) (r, g, bl uint32) {
		sx0, sx1 := b.Min.X+x*b.Dx()/pw, b.Min.X+(x+1)*b.Dx()/pw
		sy0, sy1 := b.Min.Y+y*b.Dy()/ph, b.Min.Y+(y+1)*b.Dy()/ph
		sx1, sy1 = max(sx1, sx0+1), max(sy1, sy0+1)
		var n uint32
		for sy := sy0; sy < sy1 && sy < b.Max.Y; sy++ {
			for sx := sx0; sx < sx1 && sx < b.Max.X; sx++ {
				cr, cg, cb, ca := img.At(sx, sy).RGBA()
				// over black: a see-through pixel is dark
				r += cr * ca / 0xffff >> 8
				g += cg * ca / 0xffff >> 8
				bl += cb * ca / 0xffff >> 8
				n++
			}
		}
		if n == 0 {
			return 0, 0, 0
		}
		return r / n, g / n, bl / n
	}
	plain := colourMode() == modeNone
	for cy := 0; cy < ph/2; cy++ {
		for cx := 0; cx < pw; cx++ {
			tr, tg, tb := pix(cx, cy*2)
			br, bg, bb := pix(cx, cy*2+1)
			if plain {
				lum := (299*(tr+br) + 587*(tg+bg) + 114*(tb+bb)) / 2000
				p.Set(ox+cx, oy+cy, []rune(" ░▒▓█")[clampInt(int(lum)*5/256, 0, 4)], RoleText)
				continue
			}
			p.SetInk(ox+cx, oy+cy, '▀', Ink{Fg: xtermOf(tr, tg, tb), Bg: xtermOf(br, bg, bb)})
		}
	}
}

// xtermOf is the nearest of the 256 colours to r, g, b (0-255 each): one
// of the 6x6x6 cube, or one of the 24 greys when the colour is near grey.
func xtermOf(r, g, b uint32) Colour {
	level := func(v uint32) int { // the cube's steps are 0, 95, 135, 175, 215, 255
		if v < 48 {
			return 0
		}
		if v < 115 {
			return 1
		}
		return clampInt(int(v-35)/40, 1, 5)
	}
	if mx, mn := max(r, g, b), min(r, g, b); mx-mn < 12 {
		avg := (r + g + b) / 3
		switch {
		case avg < 4:
			return Xterm(16)
		case avg > 246:
			return Xterm(231)
		}
		return Xterm(232 + clampInt(int(avg-8)/10, 0, 23))
	}
	return Xterm(16 + 36*level(r) + 6*level(g) + level(b))
}

// PlotPane is a pane that draws what get returns as a line chart, with its
// lowest and highest values named down the left in the unit given ("s",
// "MB", "" for none), and how many values there are. get is called on
// every draw; keep it cheap.
func PlotPane(title, unit string, get func() []float64) *Pane {
	return &Pane{Title: title, Draw: func(p *Paint, _ bool) {
		w, h := p.Size()
		var values []float64
		protect(func() { values = get() })
		lo, hi, ok := span(values)
		if !ok || w < 12 || h < 2 {
			p.Text(1, 0, "Nothing to plot yet.", RoleMuted)
			return
		}
		top, bottom := trimNumber(hi)+unit, trimNumber(lo)+unit
		gutter := max(VLen(top), VLen(bottom)) + 2
		p.Text(1, 0, top, RoleMuted)
		p.Text(1, h-1, bottom, RoleMuted)
		p.Plot(gutter, 0, w-gutter, h, values, RoleAccent)
	}}
}

// trimNumber is v as a person writes it: no trailing zeros, and at most
// one decimal place once it is 100 or more.
func trimNumber(v float64) string {
	prec := 2
	if math.Abs(v) >= 100 {
		prec = 1
	}
	s := fmt.Sprintf("%.*f", prec, v)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}
