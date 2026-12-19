// Package theme holds the colour roles for the terminal UI.
//
// Derived from Terminal Settings Manager (Curtis, Apache-2.0):
// https://github.com/CurtisD4q/Terminal-Settings-Manager
//
// Foreground colours are painted on the terminal's own background.
//
//	default-dark  light pastel blue, for a dark terminal (the default)
//	default-light dark pastel blue, for a light terminal
//	terminal    the terminal's ANSI palette
//	nord / gruvbox / dracula / catppuccin
//	custom      RGB from ~/.config/min-interfaces/theme.conf
package theme

import (
	"bufio"
	"fmt"
	"github.com/CurtisD4q/min-base/util"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// Palette is a complete set of colour roles, each a ready-made SGR sequence.
type Palette struct {
	Accent, Bright, Text, Muted, On, Amber, SelBg, Bold, Dim string
	// Err colours error badges and toasts. It is optional: when empty,
	// Amber is used.
	Err string

	// The backgrounds of footer chips, by what the chip says (a faint tint
	// of that state's colour), and of the shadow under a pop-up. All are
	// optional: a chip without one is drawn on SelBg, and a pop-up without
	// Shadow has none.
	ChipInfo, ChipOK, ChipWarn, ChipErr, ChipIdle, Shadow string

	// Stripe is the faint background of every other row of a striped
	// table. Optional: without it tables are not striped.
	Stripe string

	// The banded frame's colours (App.Banded): Band is the background of a
	// heading's band, BandKey the background of its keyword and BandInk
	// the keyword's own colour. All optional: without Band the band is on
	// SelBg, and without BandKey the keyword is the accent, reversed.
	Band, BandKey, BandInk string

	// Page is the background of a theme that paints its own instead of
	// leaving the terminal's, with the text colour that goes on it (SGR):
	// a high-contrast theme that must be black on any terminal, or a
	// light page that must be light on a dark one. Every screen and pop-up
	// is painted on it, so nothing shows the terminal's own colours.
	// Optional: without it the terminal's own background shows.
	Page string
}

// Complete reports whether every required role is set (Err is optional).
func (p Palette) Complete() bool {
	for _, s := range []string{p.Accent, p.Bright, p.Text, p.Muted, p.On, p.Amber, p.SelBg, p.Bold, p.Dim} {
		if s == "" {
			return false
		}
	}
	return true
}

func sgr(codes ...int) string {
	parts := make([]string, len(codes))
	for i, c := range codes {
		parts[i] = strconv.Itoa(c)
	}
	return "\x1b[" + strings.Join(parts, ";") + "m"
}

var (
	bold = sgr(1)
	dim  = sgr(2)
)

func idxFg(n int) string { return sgr(38, 5, n) }
func idxBg(n int) string { return sgr(48, 5, n) }

// hasTrueColor reports whether the terminal environment explicitly advertises
// 24-bit colour via $COLORTERM ("truecolor" or "24bit").
func hasTrueColor() bool {
	ct := strings.ToLower(strings.TrimSpace(os.Getenv("COLORTERM")))
	return ct == "truecolor" || ct == "24bit"
}

var cubeLevels = [6]int{0, 95, 135, 175, 215, 255}

// rgbTo256 returns the nearest xterm 256-colour index (16..255) for an RGB
// triplet using Euclidean distance across the 6x6x6 colour cube and 24-step
// greyscale ramp.
func rgbTo256(r, g, b int) int {
	bestIdx := 16
	bestDist := 1 << 30
	for ri, rv := range cubeLevels {
		dr := r - rv
		for gi, gv := range cubeLevels {
			dg := g - gv
			for bi, bv := range cubeLevels {
				db := b - bv
				d := dr*dr + dg*dg + db*db
				if d < bestDist {
					bestDist = d
					bestIdx = 16 + 36*ri + 6*gi + bi
				}
			}
		}
	}
	for i := 0; i < 24; i++ {
		gv := 8 + 10*i
		dr, dg, db := r-gv, g-gv, b-gv
		d := dr*dr + dg*dg + db*db
		if d < bestDist {
			bestDist = d
			bestIdx = 232 + i
		}
	}
	return bestIdx
}

func rgbFg(c [3]int) string {
	if !hasTrueColor() {
		return idxFg(rgbTo256(c[0], c[1], c[2]))
	}
	return sgr(38, 2, c[0], c[1], c[2])
}

func rgbBg(c [3]int) string {
	if !hasTrueColor() {
		return idxBg(rgbTo256(c[0], c[1], c[2]))
	}
	return sgr(48, 2, c[0], c[1], c[2])
}

// themeDefault is the theme used when none is chosen: default-dark.
func themeDefault() Palette { return fromRGB(presets["default-dark"]) }

func themeTerminal() Palette {
	return Palette{
		Accent: sgr(95),
		Bright: sgr(97),
		Text:   sgr(37),
		Muted:  sgr(90),
		On:     sgr(92),
		Amber:  sgr(93),
		SelBg:  sgr(100),
		Bold:   bold,
		Dim:    dim,
		Err:    sgr(91),
	}
}

type rgbSpec map[string][3]int

func fromRGB(s rgbSpec) Palette {
	bg, has := s["bg"]
	if !has {
		bg = [3]int{20, 22, 26}
	}
	// A chip is the state's colour laid thinly over the background; the
	// shadow is the background, darker. On a light theme both are fainter.
	tint, shade := 0.24, 0.55
	if bg[0]+bg[1]+bg[2] > 384 {
		tint, shade = 0.22, 0.2
	}
	return Palette{
		Accent: rgbFg(s["accent"]),
		Bright: rgbFg(s["bright"]),
		Text:   rgbFg(s["text"]),
		Muted:  rgbFg(s["muted"]),
		On:     rgbFg(s["on"]),
		Amber:  rgbFg(s["amber"]),
		SelBg:  rgbBg(s["selbg"]),
		Bold:   bold,
		Dim:    dim,
		Err:    rgbFg(s["err"]),

		ChipInfo: rgbBg(mix(s["accent"], bg, tint)), ChipOK: rgbBg(mix(s["on"], bg, tint)),
		ChipWarn: rgbBg(mix(s["amber"], bg, tint)), ChipErr: rgbBg(mix(s["err"], bg, tint)),
		ChipIdle: rgbBg(s["selbg"]),
		Shadow:   rgbBg(mix([3]int{0, 0, 0}, bg, shade)),
		Stripe:   rgbBg(mix(s["text"], bg, 0.055)),
		Band:     rgbBg(mix(s["text"], bg, 0.13)),
		BandKey:  rgbBg(mix(s["accent"], bg, 0.62)),
		BandInk:  rgbFg(bg),
		Page:     pageOf(s),
	}
}

// pageOf is the background a theme paints itself ("page"), or none. It
// comes with the theme's text colour: what is written with no colour of
// its own would otherwise be in the terminal's, which may not show on
// this page (a dark terminal's light grey on a light page).
func pageOf(s rgbSpec) string {
	if page, ok := s["page"]; ok {
		return rgbBg(page) + rgbFg(s["text"])
	}
	return ""
}

// FromColours is a whole palette from a theme's colours by role, as RGB
// gives them ("accent", "bright", "text", "muted", "on", "amber", "selbg",
// "err" and "bg", the background it is made for): the chips, stripe,
// shadow and bands are worked out from them as for Mint's own themes. A
// program with themes of its own hands them to Mint this way, so Mint's
// parts (bands, footer, pop-ups) look like the rest of its screen. With
// "page" too the theme paints that background itself (Palette.Page).
func FromColours(c map[string][3]int) Palette {
	return fromRGB(rgbSpec(c))
}

// mix is a of the way from b to c: 0 is b, 1 is c.
func mix(c, b [3]int, a float64) [3]int {
	var out [3]int
	for i := range out {
		out[i] = int(float64(b[i]) + (float64(c[i])-float64(b[i]))*a + 0.5)
	}
	return out
}

// RGB is the colours of a named preset theme, by role ("accent", "bright",
// "text", "muted", "on", "amber", "selbg", "err"), each as red, green and
// blue, with "bg": the background the theme is made for. Mint does not
// paint the background (the terminal's own shows); "bg" is what the
// theme's colours are checked against, and what a program that does paint
// one would use. ok is false for a name with no fixed colours ("default",
// "terminal", "custom").
func RGB(name string) (roles map[string][3]int, ok bool) {
	spec, ok := presets[name]
	if !ok {
		return nil, false
	}
	roles = make(map[string][3]int, len(spec))
	for k, v := range spec {
		roles[k] = v
	}
	return roles, true
}

var presets = map[string]rgbSpec{
	// Mint's own: a light pastel blue for a dark terminal (the default
	// theme), and a dark pastel blue for a light one.
	"default-dark": {
		"bg":     {20, 22, 26},
		"accent": {137, 180, 250},
		"bright": {180, 208, 255},
		"text":   {218, 218, 218},
		"muted":  {138, 138, 138},
		"on":     {135, 215, 135},
		"amber":  {255, 175, 0},
		"selbg":  {44, 54, 72},
		"err":    {255, 95, 95},
	},
	"default-light": {
		"bg":     {250, 250, 252},
		"accent": {56, 98, 150},
		"bright": {38, 84, 138},
		"text":   {40, 40, 48},
		"muted":  {100, 100, 112},
		"on":     {20, 110, 50},
		"amber":  {150, 85, 0},
		"selbg":  {218, 229, 244},
		"err":    {185, 30, 40},
	},
	"nord": {
		"bg":     {46, 52, 64},
		"accent": {136, 192, 208},
		"bright": {143, 188, 187},
		"text":   {216, 222, 233},
		"muted":  {118, 128, 144},
		"on":     {163, 190, 140},
		"amber":  {235, 203, 139},
		"selbg":  {59, 66, 82},
		"err":    {208, 138, 145},
	},
	"gruvbox": {
		"bg":     {40, 40, 40},
		"accent": {250, 189, 47},
		"bright": {254, 128, 25},
		"text":   {235, 219, 178},
		"muted":  {168, 153, 132},
		"on":     {184, 187, 38},
		"amber":  {250, 189, 47},
		"selbg":  {60, 56, 54},
		"err":    {251, 88, 68},
	},
	"dracula": {
		"bg":     {40, 42, 54},
		"accent": {189, 147, 249},
		"bright": {255, 121, 198},
		"text":   {248, 248, 242},
		"muted":  {98, 114, 164},
		"on":     {80, 250, 123},
		"amber":  {241, 250, 140},
		"selbg":  {68, 71, 90},
		"err":    {255, 85, 85},
	},
	"catppuccin": {
		"bg":     {30, 30, 46},
		"accent": {203, 166, 247},
		"bright": {245, 194, 231},
		"text":   {205, 214, 244},
		"muted":  {127, 132, 156},
		"on":     {166, 227, 161},
		"amber":  {249, 226, 175},
		"selbg":  {49, 50, 68},
		"err":    {243, 139, 168},
	},
	"solarized-dark": {
		"bg":     {0, 43, 54},
		"accent": {42, 161, 152},
		"bright": {108, 196, 235},
		"text":   {147, 161, 161},
		"muted":  {115, 140, 148},
		"on":     {133, 153, 0},
		"amber":  {181, 137, 0},
		"selbg":  {7, 54, 66},
		"err":    {240, 90, 85},
	},
	"solarized-light": {
		"bg":     {253, 246, 227},
		"accent": {20, 115, 108},
		"bright": {25, 100, 170},
		"text":   {74, 96, 103},
		"muted":  {101, 123, 131},
		"on":     {90, 105, 0},
		"amber":  {140, 100, 0},
		"selbg":  {238, 232, 213},
		"err":    {190, 35, 33},
	},
	"tokyo-night": {
		"bg":     {26, 27, 38},
		"accent": {122, 162, 247},
		"bright": {187, 154, 247},
		"text":   {192, 202, 245},
		"muted":  {115, 125, 170},
		"on":     {158, 206, 106},
		"amber":  {224, 175, 104},
		"selbg":  {41, 46, 66},
		"err":    {247, 118, 142},
	},
	"rose-pine": {
		"bg":     {25, 23, 36},
		"accent": {196, 167, 231},
		"bright": {235, 188, 186},
		"text":   {224, 222, 244},
		"muted":  {144, 140, 170},
		"on":     {156, 207, 216},
		"amber":  {246, 193, 119},
		"selbg":  {38, 35, 58},
		"err":    {235, 111, 146},
	},
	"everforest": {
		"bg":     {45, 53, 59},
		"accent": {167, 192, 128},
		"bright": {131, 192, 146},
		"text":   {211, 198, 170},
		"muted":  {150, 162, 155},
		"on":     {167, 192, 128},
		"amber":  {219, 188, 127},
		"selbg":  {61, 72, 77},
		"err":    {230, 126, 128},
	},
	"one-dark": {
		"bg":     {40, 44, 52},
		"accent": {97, 175, 239},
		"bright": {198, 120, 221},
		"text":   {171, 178, 191},
		"muted":  {128, 138, 155},
		"on":     {152, 195, 121},
		"amber":  {229, 192, 123},
		"selbg":  {62, 68, 81},
		"err":    {225, 114, 123},
	},
	"high-contrast": {
		"bg":     {0, 0, 0},
		"accent": {95, 215, 255},
		"bright": {255, 255, 255},
		"text":   {255, 255, 255},
		"muted":  {190, 190, 190},
		"on":     {0, 255, 0},
		"amber":  {255, 255, 0},
		"selbg":  {0, 70, 120},
		"err":    {255, 110, 110},
	},
	// Three light pages that are painted, not left to the terminal, so they
	// are the same on a dark one: a pale grey, a golden sand and a light
	// blue.
	"silver": {
		"bg":     {232, 232, 228},
		"page":   {232, 232, 228},
		"accent": {44, 82, 136},
		"bright": {28, 64, 118},
		"text":   {34, 36, 40},
		"muted":  {96, 98, 104},
		"on":     {24, 102, 44},
		"amber":  {138, 78, 0},
		"selbg":  {208, 212, 220},
		"err":    {172, 28, 34},
	},
	"sand": {
		"bg":     {242, 228, 192},
		"page":   {242, 228, 192},
		"accent": {122, 66, 12},
		"bright": {92, 50, 8},
		"text":   {56, 44, 26},
		"muted":  {112, 96, 70},
		"on":     {58, 98, 16},
		"amber":  {132, 72, 0},
		"selbg":  {226, 206, 158},
		"err":    {164, 34, 26},
	},
	"sky": {
		"bg":     {206, 226, 245},
		"page":   {206, 226, 245},
		"accent": {18, 74, 140},
		"bright": {10, 56, 112},
		"text":   {20, 34, 54},
		"muted":  {70, 90, 116},
		"on":     {18, 94, 46},
		"amber":  {126, 68, 0},
		"selbg":  {172, 202, 234},
		"err":    {160, 22, 36},
	},
	// Very light pages: cream (paler than sand), orange, green and purple.
	"cream": {
		"bg":     {253, 249, 232},
		"page":   {253, 249, 232},
		"accent": {126, 86, 8},
		"bright": {94, 62, 4},
		"text":   {52, 46, 30},
		"muted":  {112, 104, 80},
		"on":     {50, 98, 22},
		"amber":  {140, 78, 0},
		"selbg":  {242, 233, 196},
		"err":    {168, 32, 28},
	},
	"peach": {
		"bg":     {255, 240, 228},
		"page":   {255, 240, 228},
		"accent": {158, 62, 14},
		"bright": {118, 44, 8},
		"text":   {60, 36, 24},
		"muted":  {118, 90, 74},
		"on":     {38, 98, 38},
		"amber":  {124, 70, 0},
		"selbg":  {252, 220, 196},
		"err":    {166, 22, 40},
	},
	"meadow": {
		"bg":     {236, 247, 236},
		"page":   {236, 247, 236},
		"accent": {26, 104, 56},
		"bright": {18, 80, 40},
		"text":   {24, 44, 30},
		"muted":  {80, 104, 86},
		"on":     {30, 94, 20},
		"amber":  {126, 70, 0},
		"selbg":  {208, 234, 210},
		"err":    {164, 24, 36},
	},
	"lavender": {
		"bg":     {245, 239, 252},
		"page":   {245, 239, 252},
		"accent": {100, 48, 156},
		"bright": {74, 30, 124},
		"text":   {40, 30, 56},
		"muted":  {98, 86, 118},
		"on":     {24, 96, 46},
		"amber":  {124, 68, 0},
		"selbg":  {228, 214, 246},
		"err":    {164, 22, 48},
	},
	"ice": {
		"bg":     {232, 242, 252},
		"page":   {232, 242, 252},
		"accent": {22, 78, 146},
		"bright": {12, 58, 116},
		"text":   {22, 36, 56},
		"muted":  {74, 94, 120},
		"on":     {18, 94, 46},
		"amber":  {126, 68, 0},
		"selbg":  {204, 224, 246},
		"err":    {160, 22, 36},
	},
	// Dark pages lighter than the usual near-black: purple, blue and green.
	"plum": {
		"bg":     {58, 44, 74},
		"page":   {58, 44, 74},
		"accent": {214, 172, 250},
		"bright": {242, 214, 255},
		"text":   {238, 230, 246},
		"muted":  {172, 158, 192},
		"on":     {142, 222, 152},
		"amber":  {242, 202, 112},
		"selbg":  {90, 70, 116},
		"err":    {255, 144, 154},
	},
	"denim": {
		"bg":     {38, 52, 80},
		"page":   {38, 52, 80},
		"accent": {142, 192, 250},
		"bright": {192, 222, 255},
		"text":   {230, 236, 246},
		"muted":  {152, 167, 192},
		"on":     {132, 217, 162},
		"amber":  {242, 202, 112},
		"selbg":  {62, 82, 120},
		"err":    {255, 144, 144},
	},
	"moss": {
		"bg":     {40, 62, 48},
		"page":   {40, 62, 48},
		"accent": {152, 217, 162},
		"bright": {204, 242, 204},
		"text":   {230, 242, 232},
		"muted":  {154, 178, 160},
		"on":     {176, 232, 142},
		"amber":  {242, 207, 112},
		"selbg":  {64, 94, 74},
		"err":    {255, 150, 144},
	},
	"high-contrast-light": {
		"bg":     {255, 255, 255},
		"accent": {0, 0, 170},
		"bright": {0, 0, 0},
		"text":   {0, 0, 0},
		"muted":  {70, 70, 70},
		"on":     {0, 100, 0},
		"amber":  {120, 70, 0},
		"selbg":  {200, 220, 255},
		"err":    {170, 0, 0},
	},
	"calm": {
		"bg":     {32, 34, 37},
		"accent": {150, 175, 190},
		"bright": {170, 190, 175},
		"text":   {205, 208, 210},
		"muted":  {140, 146, 152},
		"on":     {140, 180, 150},
		"amber":  {200, 180, 130},
		"selbg":  {50, 54, 58},
		"err":    {210, 140, 140},
	},
	"amber": {
		"bg":     {20, 14, 0},
		"accent": {255, 176, 0},
		"bright": {255, 204, 85},
		"text":   {240, 170, 20},
		"muted":  {190, 135, 20},
		"on":     {255, 200, 80},
		"amber":  {255, 230, 150},
		"selbg":  {70, 45, 0},
		"err":    {255, 120, 60},
	},
}

// ConfigPath is where the selected theme (and custom RGB roles) are stored.
var ConfigPath = filepath.Join(util.ConfigDir(), "theme.conf")

// defaultConfigPath is ConfigPath as it starts; a caller (or a test) that
// sets ConfigPath itself is always read from there.
var defaultConfigPath = ConfigPath

// ReadPath is the file the theme is read from. It is ConfigPath, except
// when Mint runs as root through sudo and root has no theme file of its
// own: then it is the theme file of the user who ran sudo, so a sudo run
// keeps that user's colours. That file is only read, never written (Set
// writes ConfigPath), and only when it is a regular file, not a link,
// owned by that user or by root.
func ReadPath() string {
	if ConfigPath != defaultConfigPath {
		return ConfigPath
	}
	if _, err := os.Stat(ConfigPath); err == nil {
		return ConfigPath
	}
	if p := sudoUserConfigPath(); p != "" {
		return p
	}
	return ConfigPath
}

// lookupUser finds a user's home; tests replace it.
var lookupUser = user.Lookup

// sudoUserConfigPath is the theme file of the user who ran sudo, or "".
func sudoUserConfigPath() string {
	if os.Geteuid() != 0 {
		return ""
	}
	name := os.Getenv("SUDO_USER")
	if name == "" || name == "root" {
		return ""
	}
	u, err := lookupUser(name)
	if err != nil || u.HomeDir == "" || !filepath.IsAbs(u.HomeDir) {
		return ""
	}
	// The folder made before the rename to min is read while it is the only one.
	p := util.PreferNew(filepath.Join(u.HomeDir, ".config", "min-interfaces", "theme.conf"),
		filepath.Join(u.HomeDir, ".config", "mint-interfaces", "theme.conf"))
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		uid, err := strconv.ParseUint(u.Uid, 10, 32)
		if err != nil || (uint64(st.Uid) != uid && st.Uid != 0) {
			return ""
		}
	}
	return p
}

// Names lists the selectable themes.
var Names = []string{"default-dark", "default-light", "terminal", "nord", "gruvbox", "dracula", "catppuccin",
	"solarized-dark", "solarized-light", "tokyo-night", "rose-pine", "everforest", "one-dark",
	"high-contrast", "high-contrast-light", "silver", "sand", "sky", "cream", "peach", "meadow", "lavender", "ice", "plum", "denim", "moss", "calm", "amber", "custom"}

const sp = `[ \t\n\v\f\r]`

var (
	// "accent = 1 2 3"; any case, = or :.
	roleLine = regexp.MustCompile(`^` + sp + `*([A-Za-z]+)` + sp + `*[=:]` + sp + `*(\d+)` + sp + `+(\d+)` + sp + `+(\d+)`)
	// "theme = nord", and the ways people also write it: Theme = Nord,
	// theme: nord, theme = "nord". The name is read up to the first
	// character that cannot be in one.
	themeLine = regexp.MustCompile(`(?i)^` + sp + `*theme` + sp + `*[=:]` + sp + `*["']?` + sp + `*([A-Za-z0-9_-]*)`)
	// "look = square", written the same ways as a theme line.
	lookLine = regexp.MustCompile(`(?i)^` + sp + `*look` + sp + `*[=:]` + sp + `*["']?` + sp + `*([A-Za-z0-9_-]*)`)
	// A line that is only a theme's name ("nord").
	bareLine = regexp.MustCompile(`^` + sp + `*["']?([A-Za-z-]+)["']?` + sp + `*$`)
)

func readLines(path string) ([]string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	var out []string
	// A theme file is a few lines; read no more than 64 KiB of it.
	sc := bufio.NewScanner(io.LimitReader(f, 64<<10))
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	return out, true
}

func clamp255(s string) int {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return int(v)
}

func themeCustom() (Palette, bool) {
	lines, ok := readLines(ReadPath())
	if !ok {
		return Palette{}, false
	}
	spec := rgbSpec{}
	for _, line := range lines {
		if m := roleLine.FindStringSubmatch(line); m != nil {
			spec[strings.ToLower(m[1])] = [3]int{clamp255(m[2]), clamp255(m[3]), clamp255(m[4])}
		}
	}
	fallback := rgbSpec{
		"accent": {141, 120, 210},
		"bright": {183, 160, 230},
		"text":   {220, 220, 220},
		"muted":  {150, 150, 150},
		"on":     {120, 200, 140},
		"amber":  {220, 180, 90},
		"selbg":  {60, 60, 70},
		"err":    {220, 90, 90},
	}
	for role, rgb := range fallback {
		if _, ok := spec[role]; !ok {
			spec[role] = rgb
		}
	}
	return fromRGB(spec), true
}

// readSelected is the theme the file names (lower case, the last one if
// several), or "" when it names none. A line that is only a theme's name
// counts when no theme = line does.
func readSelected() string {
	lines, ok := readLines(ReadPath())
	if !ok {
		return ""
	}
	name, bare := "", ""
	for _, line := range lines {
		if m := themeLine.FindStringSubmatch(line); m != nil {
			name = strings.ToLower(m[1])
		} else if m := bareLine.FindStringSubmatch(line); m != nil && known(strings.ToLower(m[1])) {
			bare = strings.ToLower(m[1])
		}
	}
	if name == "" {
		name = bare
	}
	return Canonical(name)
}

func readSelectedName() string {
	if name := readSelected(); known(name) {
		return name
	}
	return "default-dark"
}

// Canonical is the name a theme goes by now. "default" was Mint's theme
// before there were two: it is default-dark, and a file or flag that says
// "default" still works.
func Canonical(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "default" {
		return "default-dark"
	}
	return name
}

func known(name string) bool {
	name = Canonical(name)
	for _, n := range Names {
		if n == name {
			return true
		}
	}
	return false
}

// Problem says what is wrong with the theme ConfigPath names, or "" when
// it names a theme (or nothing, which is the default).
func Problem() string {
	name := readSelected()
	if name == "" || known(name) {
		return ""
	}
	return fmt.Sprintf("%s names the theme %q, which Mint does not have, so it uses default-dark. Themes: %s.",
		ReadPath(), name, strings.Join(Names, ", "))
}

// Load returns the palette for a theme name. An empty name means the theme
// selected in ConfigPath. Unknown names fall back to default-dark.
func Load(name string) Palette {
	name = Canonical(name)
	if name == "" {
		name = readSelectedName()
	}
	switch name {
	case "terminal":
		return themeTerminal()
	case "custom":
		if p, ok := themeCustom(); ok {
			return p
		}
		return themeDefault()
	}
	if spec, ok := presets[name]; ok {
		return fromRGB(spec)
	}
	return themeDefault()
}

// Current returns the theme name selected in ConfigPath.
func Current() string { return readSelectedName() }

// Set writes the selected theme to ConfigPath, keeping any custom RGB lines
// and the selected look.
func Set(name string) error {
	return write(name, LookName(), BadgeStyle())
}

// BadgeStyle is how ConfigPath says footer badges are drawn ("badges =
// chips"): "chips", or "dots", which is also what no line means.
func BadgeStyle() string {
	lines, _ := readLines(ReadPath())
	style := "dots"
	for _, line := range lines {
		if m := badgeLine.FindStringSubmatch(line); m != nil {
			if strings.EqualFold(m[1], "chips") {
				style = "chips"
			} else {
				style = "dots"
			}
		}
	}
	return style
}

// SetBadgeStyle writes "chips" or "dots" to ConfigPath, keeping the rest.
func SetBadgeStyle(style string) error {
	return write(readSelectedName(), LookName(), style)
}

var badgeLine = regexp.MustCompile(`(?i)^[ \t]*badges[ \t]*[=:][ \t]*["']?[ \t]*([A-Za-z]*)`)

// LookName is the look ConfigPath selects ("look = square"), lower case,
// or "" when it names none. Mint checks the name; this only reads it.
func LookName() string {
	lines, _ := readLines(ReadPath())
	name := ""
	for _, line := range lines {
		if m := lookLine.FindStringSubmatch(line); m != nil {
			name = strings.ToLower(m[1])
		}
	}
	return name
}

// SetLook writes the selected look to ConfigPath, keeping the theme and
// any custom RGB lines. An empty name removes the look line.
func SetLook(name string) error {
	return write(readSelectedName(), name, BadgeStyle())
}

// write saves the theme file: the theme, the look (when set) and the custom
// RGB lines already in it.
func write(themeName, lookName, badges string) error {
	var roles []string
	if lines, ok := readLines(ReadPath()); ok {
		for _, l := range lines {
			if roleLine.MatchString(l) && !lookLine.MatchString(l) {
				roles = append(roles, l)
			}
		}
	}
	_ = os.MkdirAll(filepath.Dir(ConfigPath), 0o755)
	var b strings.Builder
	b.WriteString("# min-interfaces theme\n")
	b.WriteString("theme = " + themeName + "\n")
	if lookName != "" {
		b.WriteString("look = " + lookName + "\n")
	}
	if badges == "chips" {
		b.WriteString("badges = chips\n")
	}
	if len(roles) > 0 {
		b.WriteString("\n# custom RGB (used when theme = custom); role = R G B (0-255)\n")
		for _, l := range roles {
			b.WriteString(l + "\n")
		}
	} else if themeName == "custom" {
		b.WriteString("\n# custom RGB (theme = custom); role = R G B (0-255)\n")
		b.WriteString("accent = 124 58 237\n")
		b.WriteString("bright = 167 139 250\n")
		b.WriteString("text = 229 229 229\n")
		b.WriteString("muted = 150 150 150\n")
		b.WriteString("on = 52 211 153\n")
		b.WriteString("amber = 251 191 36\n")
		b.WriteString("selbg = 55 48 107\n")
	}
	// By way of a temporary file, so a write that is cut short cannot
	// leave half a theme file (and lose the custom colours in it).
	tmp, err := os.CreateTemp(filepath.Dir(ConfigPath), ".theme-*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(b.String())
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), ConfigPath)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// FromSpec overrides roles of base from a spec such as
// "accent=#af87ff,text=253,selbg=#3a3a3a". Each value is a #rrggbb colour
// (24-bit) or a 256-colour index. Roles: accent, bright, text, muted, on,
// amber, selbg, err, and page (the background a theme paints itself,
// Palette.Page). Unknown roles and bad values are reported, and base
// is returned unchanged.
func FromSpec(base Palette, spec string) (Palette, error) {
	p := base
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		role, val, ok := strings.Cut(part, "=")
		if !ok {
			return base, fmt.Errorf("theme: %q is not role=colour", part)
		}
		role, val = strings.ToLower(strings.TrimSpace(role)), strings.TrimSpace(val)
		fg, bg, err := colourSGR(val)
		if err != nil {
			return base, fmt.Errorf("theme: %s: %v", role, err)
		}
		switch role {
		case "accent":
			p.Accent = fg
		case "bright":
			p.Bright = fg
		case "text":
			p.Text = fg
		case "muted":
			p.Muted = fg
		case "on":
			p.On = fg
		case "amber":
			p.Amber = fg
		case "err":
			p.Err = fg
		case "selbg":
			p.SelBg = bg
		case "page":
			p.Page = bg
		default:
			return base, fmt.Errorf("theme: unknown role %q", role)
		}
	}
	return p, nil
}

// colourSGR turns "#rrggbb" or "0".."255" into foreground and background
// SGR sequences.
func colourSGR(v string) (fg, bg string, err error) {
	if strings.HasPrefix(v, "#") && len(v) == 7 {
		n, perr := strconv.ParseUint(v[1:], 16, 32)
		if perr != nil {
			return "", "", fmt.Errorf("bad colour %q", v)
		}
		c := [3]int{int(n >> 16), int(n >> 8 & 0xff), int(n & 0xff)}
		return rgbFg(c), rgbBg(c), nil
	}
	if i, perr := strconv.Atoi(v); perr == nil && i >= 0 && i <= 255 {
		return idxFg(i), idxBg(i), nil
	}
	return "", "", fmt.Errorf("bad colour %q (use #rrggbb or 0-255)", v)
}
