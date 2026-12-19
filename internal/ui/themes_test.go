package ui

import (
	"math"
	"testing"

	"github.com/CurtisD4q/min-kit/palettetest"
	"github.com/CurtisD4q/min-kit/theme"
)

// susynth-glicol has its own three themes and every preset Mint has, each with
// the preset's exact colours.
func TestSharedThemes(t *testing.T) {
	for _, name := range []string{"default-dark", "large", "contrast", "nord", "gruvbox", "catppuccin", "tokyo-night", "solarized-light", "high-contrast"} {
		if th := themeByName(name); th.Name != name {
			t.Errorf("no theme %q (got %q)", name, th.Name)
		}
	}
	if themeByName("nonesuch").Name != "default-dark" {
		t.Fatal("an unknown name is the default")
	}
	// An older config says "default" for what is now default-dark, and the
	// theme Mint shares is not listed twice.
	if themeByName("default").Name != "default-dark" {
		t.Fatal("default is default-dark")
	}
	listed := map[string]int{}
	for _, th := range themes {
		listed[th.Name]++
	}
	if listed["default-dark"] != 1 || listed["default"] != 0 || listed["default-light"] != 1 {
		t.Fatalf("themes listed: %v", listed)
	}
	spec, _ := theme.RGB("catppuccin")
	th := themeByName("catppuccin")
	if th.Keyword.fg != rgb(spec["accent"]) || th.CursorRow.bg != rgb(spec["selbg"]) || th.GutterErr.fg != rgb(spec["err"]) || th.Base.bg != -1 {
		t.Fatalf("%+v", th)
	}
	if rgbOf(rgb([3]int{203, 166, 247})) != [3]int{203, 166, 247} || rgbOf(110) != [3]int{135, 175, 215} {
		t.Fatalf("%v %v", rgbOf(rgb([3]int{203, 166, 247})), rgbOf(110))
	}
	if colourOf(-1) != 0 || colourOf(5) == colourOf(rgb([3]int{0, 0, 5})) {
		t.Fatal("none, an xterm colour and an exact one are three things")
	}
	// Stepping through Settings reaches every theme and comes back round.
	seen := map[string]bool{}
	cur := themes[0]
	for range themes {
		seen[cur.Name] = true
		cur = nextTheme(cur)
	}
	if len(seen) != len(themes) || cur != themes[0] || len(themes) < 15 {
		t.Fatalf("%d of %d", len(seen), len(themes))
	}
}

// Colours come from the theme, not from escape codes written here.
func TestPalette(t *testing.T) { palettetest.Check(t, "../..") }

// The two default themes colour code as a code editor does: each kind of
// code its own colour, readable on the theme's page and on the cursor row
// (comments, which may be skipped, at 3 to 1 on the cursor row).
func TestDefaultCodeColours(t *testing.T) {
	ratio := contrastOf
	for _, name := range []string{"default-dark", "default-light"} {
		th := themeByName(name)
		spec, _ := theme.RGB(name)
		page, row := rgb(spec["bg"]), th.CursorRow.bg
		roles := map[string]style{"keyword": th.Keyword, "call": th.Call, "symbol": th.Symbol, "string": th.String,
			"number": th.Number, "label": th.Label, "comment": th.Comment}
		seen := map[int32]string{}
		for role, s := range roles {
			if s.fg < rgbBit {
				t.Errorf("%s %s is not an exact colour", name, role)
				continue
			}
			if other, dup := seen[s.fg]; dup {
				t.Errorf("%s: %s and %s share a colour", name, role, other)
			}
			seen[s.fg] = role
			want := 4.5
			if c := ratio(s.fg, page); c < want {
				t.Errorf("%s %s is %.2f to 1 on the page", name, role, c)
			}
			if role == "comment" {
				want = 3
			}
			if c := ratio(s.fg, row); c < want {
				t.Errorf("%s %s is %.2f to 1 on the cursor row", name, role, c)
			}
		}
	}
}

// On a light page every loop's colour reads at 4.5 to 1.
func TestLoopColoursOnLightPages(t *testing.T) {
	for _, name := range []string{"default-light", "solarized-light", "high-contrast-light"} {
		th := themeByName(name)
		spec, _ := theme.RGB(name)
		if !th.LightPage {
			t.Fatalf("%s is not marked light", name)
		}
		for i := 1; i <= 8; i++ {
			if c := contrastOf(th.loopColour(i), rgb(spec["bg"])); c < 4.5 {
				t.Errorf("%s loop %d is %.2f to 1", name, i, c)
			}
		}
	}
	if themeByName("default-dark").LightPage {
		t.Error("default-dark is marked light")
	}
}

// contrastOf is the WCAG contrast of two exact colours.
func contrastOf(a, b int32) float64 {
	lum := func(n int32) float64 {
		ch := func(v int32) float64 {
			x := float64(v&255) / 255
			if x <= 0.03928 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(n>>16) + 0.7152*ch(n>>8) + 0.0722*ch(n)
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// susynth-glicol's own themes are handed to Mint whole, so its bands and
// pop-ups look like the screen they are over: default-dark as Mint's own,
// and contrast on its black page.
func TestOwnThemesGiveMintTheirColours(t *testing.T) {
	dark := theme.FromColours(paletteColours(themeByName("default-dark")))
	if want := theme.Load("default-dark"); dark.Accent != want.Accent || dark.Band != want.Band || dark.BandKey != want.BandKey || dark.Page != "" {
		t.Errorf("default-dark: %q %q %q, page %q", dark.Accent, dark.Band, dark.BandKey, dark.Page)
	}
	for _, name := range []string{"large", "contrast"} {
		p := theme.FromColours(paletteColours(themeByName(name)))
		if !p.Complete() || p.Band == "" || p.BandKey == "" || p.Shadow == "" {
			t.Errorf("%s: not a whole palette: %+v", name, p)
		}
		if (p.Page != "") != (name == "contrast") {
			t.Errorf("%s: page %q", name, p.Page)
		}
	}
	c := paletteColours(themeByName("contrast"))
	if c["amber"] != rgbOf(11) || c["page"] != rgbOf(0) {
		t.Errorf("contrast: amber %v, page %v", c["amber"], c["page"])
	}
}
