package ui

import (
	"testing"

	"github.com/CurtisD4q/pmin-kit/palettetest"
	"github.com/CurtisD4q/pmin-kit/theme"
)

// susynth has its own three themes and every preset Mint has, each with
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
	if hexOf(rgb([3]int{203, 166, 247})) != "#cba6f7" || hexOf(110) != "#87afd7" {
		t.Fatalf("%s %s", hexOf(rgb([3]int{203, 166, 247})), hexOf(110))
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
