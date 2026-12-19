package mint

import (
	"regexp"
	"strconv"

	"github.com/CurtisD4q/min-kit/term"
)

// pageSGR finds the background a theme's Page sets: 24-bit, or one of the
// 256 colours.
var pageSGR = regexp.MustCompile(`\x1b\[48;(?:2;(\d+);(\d+);(\d+)|5;(\d+))m`)

// pageRGB is the colour a Page paints, as the terminal shows it: the
// same red, green and blue for a 24-bit colour, and for one of the 256
// the colour xterm gives that number. ok is false for a theme with no
// page.
func pageRGB(page string) (rgb [3]int, ok bool) {
	m := pageSGR.FindStringSubmatch(page)
	if m == nil {
		return rgb, false
	}
	if m[4] == "" {
		for i := range rgb {
			rgb[i], _ = strconv.Atoi(m[1+i])
		}
		return rgb, true
	}
	n, _ := strconv.Atoi(m[4])
	switch {
	case n < 16:
		base := [16][3]int{{0, 0, 0}, {205, 0, 0}, {0, 205, 0}, {205, 205, 0}, {0, 0, 238}, {205, 0, 205}, {0, 205, 205}, {229, 229, 229},
			{127, 127, 127}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {92, 92, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255}}
		return base[n], true
	case n < 232:
		steps := [6]int{0, 95, 135, 175, 215, 255}
		n -= 16
		return [3]int{steps[n/36], steps[(n/6)%6], steps[n%6]}, true
	case n < 256:
		v := 8 + (n-232)*10
		return [3]int{v, v, v}, true
	}
	return rgb, false
}

// syncPage tells the terminal layer what page the theme in use paints,
// so the terminal's own background (the strip round the window's edge
// that no cell covers) is the page's too.
func syncPage() {
	if rgb, ok := pageRGB(C.Page); ok {
		term.SetPageColour(&rgb)
		return
	}
	term.SetPageColour(nil)
}
