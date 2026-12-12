package ui

import (
	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/min-kit/theme"
)

// Theme holds every colour the UI uses, so a projector theme is one struct.
type Theme struct {
	Name string

	Base      style // background for the whole screen
	Frame     style // the rounded border around the window
	Rule      style // dividing lines inside the frame
	Title     style
	Text      style
	Muted     style
	Pane      style // pane header
	CursorRow style
	Select    style // selected text in the editor
	Gutter    style
	GutterOK  style
	GutterErr style
	Comment   style
	Keyword   style
	String    style
	Modifier  style
	ErrRow    style
	Toast     style
	ToastErr  style
	Pending   style
	StepOn    style
	StepOff   style
	Playhead  style
	MuteTag   style
	SoloTag   style
	LevelOn   style
	LevelOff  style
	Lit       style // code whose sound has just started

	// The code's other colours, as a code editor has them: sound calls
	// (play, sample, sleep…), :symbols, numbers and name: labels.
	Call   style
	Symbol style
	Number style
	Label  style

	LightPage bool // made for a light terminal: loops get deeper colours

	CellW int // width of one step cell
}

func st(fg, bg int32) style { return style{fg: fg, bg: bg} }

var themes = allThemes()

// allThemes are susynth-sonicpi's own three (default-dark, which is also Mint's
// default, then large and contrast), then the other themes every Mint app
// has (default-light, nord, gruvbox, catppuccin and the rest), in Mint's
// order.
func allThemes() []*Theme {
	list := []*Theme{themeDefault(), themeLarge(), themeContrast()}
	for _, name := range theme.Names {
		if spec, ok := theme.RGB(name); ok && name != "default-dark" {
			t := themeFromPreset(name, spec)
			if name == "default-light" {
				lightCode(t)
			}
			list = append(list, t)
		}
	}
	return list
}

// rgbBit marks an exact colour made by rgb, as against an xterm number.
const rgbBit = 1 << 24

func rgb(c [3]int) int32 { return rgbBit | int32(c[0])<<16 | int32(c[1])<<8 | int32(c[2]) }

// colourOf is a style's colour as Mint draws it.
func colourOf(n int32) mint.Colour {
	switch {
	case n < 0:
		return 0
	case n >= rgbBit:
		return mint.RGB(int(n>>16)&255, int(n>>8)&255, int(n)&255)
	}
	return mint.Xterm(int(n))
}

// themeFromPreset is one of Mint's themes as susynth-sonicpi's: the same eight
// colours, given to the editor, the tracks and the meters by what they
// mean. Like every Mint theme it leaves the background to the terminal.
func themeFromPreset(name string, c map[string][3]int) *Theme {
	accent, bright, text, muted := rgb(c["accent"]), rgb(c["bright"]), rgb(c["text"]), rgb(c["muted"])
	on, amber, sel, bad, bg := rgb(c["on"]), rgb(c["amber"]), rgb(c["selbg"]), rgb(c["err"]), rgb(c["bg"])
	t := themeBase()
	t.Name = name
	t.Base, t.Text, t.Toast = st(text, -1), st(text, -1), st(text, -1)
	t.Frame, t.Rule = st(accent, -1), st(accent, -1)
	t.Title = style{fg: accent, bg: -1, bold: true}
	t.Pane = style{fg: accent, bg: -1, bold: true}
	t.Keyword = style{fg: accent, bg: -1, bold: true}
	t.Muted, t.Gutter, t.Comment, t.StepOff, t.LevelOff = st(muted, -1), st(muted, -1), st(muted, -1), st(muted, -1), st(muted, -1)
	t.CursorRow = st(text, sel)
	t.Select = st(bg, accent)
	t.GutterOK, t.String, t.LevelOn = st(on, -1), st(on, -1), st(on, -1)
	t.GutterErr, t.ErrRow = st(bad, -1), st(bad, -1)
	t.ToastErr = style{fg: bad, bg: -1, bold: true}
	t.MuteTag = style{fg: bad, bg: -1, bold: true}
	t.Modifier = st(amber, -1)
	t.Pending = style{fg: amber, bg: -1, bold: true}
	t.SoloTag = style{fg: amber, bg: -1, bold: true}
	t.StepOn = style{fg: bright, bg: -1, bold: true}
	t.Playhead = style{fg: text, bg: -1, bold: true}
	t.Lit = style{fg: bg, bg: amber, bold: true}
	t.LightPage = c["bg"][0]+c["bg"][1]+c["bg"][2] > 384
	plainCode(t)
	return t
}

// plainCode colours the code with the theme's own few colours, as every
// shared theme but the two defaults does: symbols as strings, numbers and
// labels as modifiers, sound calls in bold.
func plainCode(t *Theme) {
	t.Call = style{fg: t.Text.fg, bg: t.Text.bg, bold: true}
	t.Symbol, t.Number, t.Label = t.String, t.Modifier, t.Modifier
}

// darkCode is default-dark's code: a dark code editor's scheme. Every
// colour reads at 4.5 to 1 on the dark page, and on the cursor row.
func darkCode(t *Theme) {
	t.Keyword = style{fg: rgb([3]int{206, 146, 200}), bg: -1, bold: true}
	t.Call = st(rgb([3]int{220, 220, 170}), -1)
	t.Symbol = st(rgb([3]int{78, 201, 176}), -1)
	t.String = st(rgb([3]int{206, 145, 120}), -1)
	t.Number = st(rgb([3]int{181, 206, 168}), -1)
	t.Label = st(rgb([3]int{156, 220, 254}), -1)
	t.Comment = st(rgb([3]int{106, 153, 85}), -1)
	t.Modifier = t.Number
}

// lightCode is default-light's code: the same scheme for a light page.
func lightCode(t *Theme) {
	t.Keyword = style{fg: rgb([3]int{160, 0, 200}), bg: -1, bold: true}
	t.Call = st(rgb([3]int{110, 85, 30}), -1)
	t.Symbol = st(rgb([3]int{25, 110, 135}), -1)
	t.String = st(rgb([3]int{163, 21, 21}), -1)
	t.Number = st(rgb([3]int{10, 115, 75}), -1)
	t.Label = st(rgb([3]int{0, 16, 128}), -1)
	t.Comment = st(rgb([3]int{0, 115, 0}), -1)
	t.Modifier = t.Number
}

func themeByName(n string) *Theme {
	n = theme.Canonical(n) // "default", as an older config says it
	for _, t := range themes {
		if t.Name == n {
			return t
		}
	}
	return themes[0]
}

func nextTheme(cur *Theme) *Theme {
	for i, t := range themes {
		if t == cur {
			return themes[(i+1)%len(themes)]
		}
	}
	return themes[0]
}

// themeDefault is default-dark, Mint's theme of that name (pale blue), with
// a dark code editor's colours for the code.
func themeDefault() *Theme {
	spec, _ := theme.RGB("default-dark")
	t := themeFromPreset("default-dark", spec)
	darkCode(t)
	return t
}

// themeBase is the 256-colour starting point the other themes change.
func themeBase() *Theme {
	accent, bright, slate := int32(110), int32(116), int32(237)
	return &Theme{
		Name:      "base",
		Base:      st(253, -1),
		Frame:     st(109, -1),
		Rule:      st(109, -1),
		Title:     style{fg: accent, bg: -1, bold: true},
		Text:      st(253, -1),
		Muted:     st(245, -1),
		Pane:      style{fg: accent, bg: -1, bold: true},
		CursorRow: st(255, slate),
		Select:    st(255, 24),
		Gutter:    st(245, -1),
		GutterOK:  st(114, -1),
		GutterErr: st(203, -1),
		Comment:   st(245, -1),
		Keyword:   style{fg: accent, bg: -1, bold: true},
		String:    st(114, -1),
		Modifier:  st(214, -1),
		ErrRow:    st(203, -1),
		Toast:     st(253, -1),
		ToastErr:  style{fg: 203, bg: -1, bold: true},
		Pending:   style{fg: 214, bg: -1, bold: true},
		StepOn:    style{fg: bright, bg: -1, bold: true},
		StepOff:   st(240, -1),
		Playhead:  style{fg: 231, bg: -1, bold: true},
		MuteTag:   style{fg: 203, bg: -1, bold: true},
		SoloTag:   style{fg: 220, bg: -1, bold: true},
		LevelOn:   st(accent, -1),
		LevelOff:  st(240, -1),
		Lit:       style{fg: 16, bg: 180, bold: true},
		CellW:     2,
	}
}

// themeLarge widens every step and bolds all text: readable from the back of a room.
func themeLarge() *Theme {
	t := themeDefault()
	t.Name = "large"
	t.CellW = 3
	t.Muted = style{fg: 248, bg: -1}
	t.Text = style{fg: 255, bg: -1, bold: true}
	t.Base = style{fg: 255, bg: -1, bold: true}
	return t
}

// themeContrast is black/white/yellow for washed-out projectors.
func themeContrast() *Theme {
	t := themeDefault()
	t.Name = "contrast"
	t.CellW = 3
	t.Base = style{fg: 15, bg: 0, bold: true}
	t.Frame = style{fg: 15, bg: 0, bold: true}
	t.Rule = st(15, 0)
	t.Title = style{fg: 11, bg: 0, bold: true}
	t.Text = style{fg: 15, bg: 0, bold: true}
	t.Muted = st(250, 0)
	t.Pane = style{fg: 11, bg: 0, bold: true}
	t.CursorRow = style{fg: 15, bg: 19, bold: true}
	t.Select = style{fg: 0, bg: 14, bold: true}
	t.Gutter = st(250, 0)
	t.GutterOK = style{fg: 10, bg: 0, bold: true}
	t.GutterErr = style{fg: 9, bg: 0, bold: true}
	t.Comment = st(250, 0)
	t.Keyword = style{fg: 11, bg: 0, bold: true}
	t.String = style{fg: 14, bg: 0, bold: true}
	t.Modifier = style{fg: 13, bg: 0, bold: true}
	t.ErrRow = style{fg: 15, bg: 1, bold: true}
	t.Toast = style{fg: 0, bg: 15, bold: true}
	t.ToastErr = style{fg: 15, bg: 1, bold: true}
	t.Pending = style{fg: 0, bg: 11, bold: true}
	t.StepOn = style{fg: 10, bg: 0, bold: true}
	t.StepOff = st(244, 0)
	t.Playhead = style{fg: 0, bg: 11, bold: true}
	t.MuteTag = style{fg: 15, bg: 1, bold: true}
	t.SoloTag = style{fg: 0, bg: 11, bold: true}
	t.LevelOn = style{fg: 10, bg: 0, bold: true}
	t.LevelOff = st(244, 0)
	t.Lit = style{fg: 0, bg: 11, bold: true}
	plainCode(t)
	return t
}
