package mint

// Level meters.
//
// A meter shows a level that moves (a sound's loudness, a load, a rate)
// as a bar: filled to the level in eighths of a cell, in the colour of
// what the level means (fine, something to notice, wrong: Levels), with
// dim dots for the rest so its whole length shows. Meter lies on its
// side in a row; MeterUp stands in a column, for meters side by side.

var meterUp = []rune(" ▁▂▃▄▅▆▇█")
var meterAcross = []rune(" ▏▎▍▌▋▊▉█")

// Meter draws a level meter w cells wide from x, y, filled to frac (0 to
// 1) and coloured by lv.Role(frac).
func (p *Paint) Meter(x, y, w int, frac float64, lv Levels) {
	if w < 1 {
		return
	}
	frac = max(0, min(1, frac))
	role := lv.Role(frac)
	e := int(frac*float64(w)*8 + 0.5)
	for i := 0; i < w; i++ {
		switch fill := clampInt(e-i*8, 0, 8); {
		case fill == 0:
			p.Set(x+i, y, '·', RoleMuted)
		case look.Name == "ascii":
			p.Set(x+i, y, '#', role)
		default:
			p.Set(x+i, y, meterAcross[fill], role)
		}
	}
}

// MeterUp draws a level meter h cells tall and w cells wide, its top
// left at x, y, filled from the bottom to frac (0 to 1) and coloured by
// lv.Role(frac).
func (p *Paint) MeterUp(x, y, w, h int, frac float64, lv Levels) {
	if w < 1 || h < 1 {
		return
	}
	frac = max(0, min(1, frac))
	role := lv.Role(frac)
	e := int(frac*float64(h)*8 + 0.5)
	for row := 0; row < h; row++ { // row 0 is the bottom
		fill := clampInt(e-row*8, 0, 8)
		for c := 0; c < w; c++ {
			switch {
			case fill == 0:
				p.Set(x+c, y+h-1-row, '·', RoleMuted)
			case look.Name == "ascii":
				p.Set(x+c, y+h-1-row, '#', role)
			default:
				p.Set(x+c, y+h-1-row, meterUp[fill], role)
			}
		}
	}
}

// CellInk returns what is shown at x, y with its own colours: the ink it
// was drawn in, and whether it had one (without, role says how it is
// drawn). For a program that sends its drawing somewhere other than the
// screen, such as to another window of its own.
func (p *Paint) CellInk(x, y int) (r rune, k Ink, role Role, inked bool) {
	r, role = p.Cell(x, y)
	if !p.in(x, y) || p.inked == nil {
		return r, Ink{}, role, false
	}
	i := y*p.w + x
	return r, p.ink[i], role, p.inked[i]
}
