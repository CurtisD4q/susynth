package mint

import (
	"math"
	"strings"

	"github.com/CurtisD4q/pmin-kit/term"
)

// Drawing in dots.
//
// A Braille is a drawing made of dots, two across and four down in every
// cell, so a line or a curve is far finer than whole characters allow. Put
// dots, lines and filled columns on it, each in a role, then draw it into
// a Paint. A cell has one colour: where two series meet in a cell, the
// one drawn last gives it.
//
// On top of it: PlotSeries draws several lines to one scale, PlotLevels
// colours a line by how high it is (fine, to notice, wrong), and Area is
// a filled chart in eighths of a cell.

// Braille is a drawing of w by h cells, 2w by 4h dots.
type Braille struct {
	w, h int
	dots []bool
	role []Role
}

// NewBraille is an empty drawing of w by h cells.
func NewBraille(w, h int) *Braille {
	w, h = max(0, w), max(0, h)
	return &Braille{w: w, h: h, dots: make([]bool, w*2*h*4), role: make([]Role, w*h)}
}

// Dots is the drawing's size in dots: across and down.
func (b *Braille) Dots() (across, down int) { return b.w * 2, b.h * 4 }

// Dot puts a dot at x, y (0, 0 is the top left). Off the drawing it does
// nothing.
func (b *Braille) Dot(x, y int, role Role) {
	if x < 0 || y < 0 || x >= b.w*2 || y >= b.h*4 {
		return
	}
	b.dots[y*b.w*2+x] = true
	b.role[(y/4)*b.w+x/2] = role
}

// Line joins x0, y0 to x1, y1.
func (b *Braille) Line(x0, y0, x1, y1 int, role Role) {
	steps := max(abs(x1-x0), abs(y1-y0), 1)
	if steps > 4*(b.w*2+b.h*4) { // far off the drawing: nothing worth walking
		return
	}
	for s := 0; s <= steps; s++ {
		b.Dot(x0+(x1-x0)*s/steps, y0+(y1-y0)*s/steps, role)
	}
}

// Fill puts dots from x, y down to the bottom: one column of a filled
// shape.
func (b *Braille) Fill(x, y int, role Role) {
	for ; y < b.h*4; y++ {
		b.Dot(x, max(0, y), role)
	}
}

// Braille draws b with its top left cell at x0, y0.
func (p *Paint) Braille(x0, y0 int, b *Braille) {
	if b == nil {
		return
	}
	// dots 1-3 and 7 down the left of a cell, 4-6 and 8 down the right
	bit := [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}
	dw := b.w * 2
	for cy := 0; cy < b.h; cy++ {
		for cx := 0; cx < b.w; cx++ {
			var r rune
			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 2; dx++ {
					if b.dots[(cy*4+dy)*dw+cx*2+dx] {
						r |= bit[dy][dx]
					}
				}
			}
			if r != 0 {
				p.Set(x0+cx, y0+cy, 0x2800+r, b.role[cy*b.w+cx])
			}
		}
	}
}

// Series is one line of a chart: its values, oldest first, and its role.
type Series struct {
	Values []float64
	Role   Role
}

// Levels says where a value starts to matter: at Warn it is something to
// notice and at Bad it is wrong. Below Warn it is fine. Leave Bad at zero
// for no such line.
type Levels struct {
	Warn, Bad float64
}

// Role is the role v is drawn in: RoleAdded (fine), RoleWarn or RoleError.
func (l Levels) Role(v float64) Role {
	switch {
	case l.Bad != 0 && v >= l.Bad:
		return RoleError
	case v >= l.Warn:
		return RoleWarn
	}
	return RoleAdded
}

// plotLines draws each series into the w by h cells at x0, y0 to one
// scale and returns it. roleAt, when set, colours each stretch of line by
// its value in place of the series' role.
func (p *Paint) plotLines(x0, y0, w, h int, series []Series, roleAt func(float64) Role) (lo, hi float64) {
	var all []float64
	for _, s := range series {
		all = append(all, s.Values...)
	}
	lo, hi, ok := span(all)
	if !ok || w < 1 || h < 1 {
		return lo, hi
	}
	b := NewBraille(w, h)
	dw, dh := b.Dots()
	for _, s := range series {
		px, py, have := 0, 0, false
		for i, v := range s.Values {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				have = false
				continue
			}
			x := 0
			if len(s.Values) > 1 {
				x = i * (dw - 1) / (len(s.Values) - 1)
			}
			y := dh / 2
			if hi > lo {
				y = int((hi-v)/(hi-lo)*float64(dh-1) + 0.5)
			}
			role := s.Role
			if roleAt != nil {
				role = roleAt(v)
				if have && i > 0 {
					// the worse of the two ends: a climb into amber is amber
					if r := roleAt(s.Values[i-1]); r > role {
						role = r
					}
				}
			}
			if have {
				b.Line(px, py, x, y, role)
			} else {
				b.Dot(x, y, role)
			}
			px, py, have = x, y, true
		}
	}
	p.Braille(x0, y0, b)
	return lo, hi
}

// PlotSeries draws several lines in the w by h cells from x0, y0, all to
// the one scale, each in its own role, and returns the lowest and highest
// value. Later series are drawn over earlier ones.
func (p *Paint) PlotSeries(x0, y0, w, h int, series []Series) (lo, hi float64) {
	return p.plotLines(x0, y0, w, h, series, nil)
}

// PlotLevels draws values as a line coloured by how high it is: fine
// below lv.Warn, to notice from there, wrong from lv.Bad.
func (p *Paint) PlotLevels(x0, y0, w, h int, values []float64, lv Levels) (lo, hi float64) {
	return p.plotLines(x0, y0, w, h, []Series{{Values: values}}, lv.Role)
}

// Area draws values as a filled shape standing on the bottom of the w by
// h cells from x0, y0: a cell across for each column, its top in eighths
// of a cell. With more values than columns, each column is the highest of
// its share; the scale runs from zero (or the lowest value, if below) to
// the highest. roleAt, when not nil, colours each column by its value.
func (p *Paint) Area(x0, y0, w, h int, values []float64, role Role, roleAt func(float64) Role) {
	lo, hi, ok := span(values)
	if !ok || w < 1 || h < 1 {
		return
	}
	lo = math.Min(lo, 0)
	if hi <= lo {
		return
	}
	for cx := 0; cx < w; cx++ {
		// the values this column stands for
		from, to := cx*len(values)/w, (cx+1)*len(values)/w
		if len(values) < w {
			from = cx * (len(values) - 1) / max(1, w-1)
			to = from + 1
		}
		top, any := lo, false
		for i := from; i < max(to, from+1) && i < len(values); i++ {
			if v := values[i]; !math.IsNaN(v) && !math.IsInf(v, 0) {
				top, any = math.Max(top, v), true
			}
		}
		if !any {
			continue
		}
		r := role
		if roleAt != nil {
			r = roleAt(top)
		}
		eighths := clampInt(int((top-lo)/(hi-lo)*float64(h*8)+0.5), 0, h*8)
		for row := 0; row < h; row++ {
			fill := clampInt(eighths-row*8, 0, 8)
			if fill == 0 {
				break
			}
			p.Set(x0+cx, y0+h-1-row, sparks[fill-1], r)
		}
	}
}

// BarsLevels is Bars with each bar coloured by its value.
func (p *Paint) BarsLevels(x0, y0, w, h int, values []float64, lv Levels) {
	p.bars(x0, y0, w, h, values, RoleText, lv.Role)
}

// SparklineLevels is Sparkline in colour: each block green, amber or red
// by its value. Without colour it is the same blocks.
func SparklineLevels(values []float64, lv Levels) string {
	plain := []rune(Sparkline(values))
	if C.Text == "" || len(plain) != len(values) {
		return string(plain)
	}
	var b strings.Builder
	last := ""
	for i, r := range plain {
		col := C.On
		switch lv.Role(values[i]) {
		case RoleWarn:
			col = C.Amber
		case RoleError:
			col = errColour()
		}
		if col != last {
			b.WriteString(col)
			last = col
		}
		b.WriteRune(r)
	}
	b.WriteString(term.Reset)
	return b.String()
}

// PlotLevelsPane is PlotPane with the line coloured by lv, which is given
// in the values' own unit.
func PlotLevelsPane(title, unit string, lv Levels, get func() []float64) *Pane {
	return plotPane(title, unit, get, &lv)
}
