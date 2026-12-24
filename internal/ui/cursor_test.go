package ui

import (
	"slices"
	"strings"
	"testing"

	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/susynth/internal/presets"
)

// Sounds, Settings and Perform are screens with one pane. These draw them
// as Mint does and check that what susynth does follows the cursor.

// typed presses one key in the Mint program and draws a frame.
func typed(a *App, draw func() string, r string) {
	a.grab(nil, &mint.Key{Name: r})
	draw()
}

// shownApp is page p drawn once, with the cursor down rows below the top.
func shownApp(t *testing.T, p page, setlist ...string) (*App, func() string) {
	t.Helper()
	a := layoutApp(t, "default", pagePlay)
	a.setlist, a.live = setlist, -1
	a.gotoPage(p)
	s := a.screen(p)
	draw := func() string { return strings.Join(gridText(s.FrameText(32, 110), 32, 110), "\n") }
	draw()
	return a, draw
}

func down(a *App, draw func() string, n int) {
	a.scr.MoveCursor(n)
	draw()
}

// downTo moves the cursor down to the sound called name, past the presets
// and the groups above it.
func downTo(t *testing.T, a *App, draw func() string, name string) {
	t.Helper()
	for range 400 {
		if it, ok := a.selectedSound(a.scr); ok && it.name == name {
			return
		}
		down(a, draw, 1)
	}
	t.Fatalf("the cursor does not reach %s", name)
}

// The presets are the first rows of the Sounds page, and what is said
// under the list is about the one under the cursor.
func TestSoundsBeginWithThePresets(t *testing.T) {
	a, draw := shownApp(t, pageSounds)
	down(a, draw, 2)
	it, ok := a.selectedSound(a.scr)
	if !ok || !it.preset || it.group != groupPresets {
		t.Fatalf("selected %+v, %v", it, ok)
	}
	if got := draw(); !strings.Contains(got, it.desc+" · ") || !strings.Contains(got, "i puts it at the end of your set") {
		t.Fatalf("the preset is not described:\n%s", got)
	}
	a.grab(nil, &mint.Key{Name: "i"})
	if !strings.Contains(a.ed.Text(), "// "+it.desc+"\n") {
		t.Fatalf("i did not insert the preset:\n%s", a.ed.Text())
	}
}

func TestSoundsDescriptionFollowsTheCursor(t *testing.T) {
	a, draw := shownApp(t, pageSounds)
	downTo(t, a, draw, "saw")
	it, ok := a.selectedSound(a.scr)
	if !ok || it.name != "saw" {
		t.Fatalf("selected %q, %v", it.name, ok)
	}
	if got := draw(); !strings.Contains(got, "buzz: saw 110") {
		t.Fatalf("the description is not about saw:\n%s", got)
	}
}

func TestSoundsGroupHeadingIsDescribed(t *testing.T) {
	a, draw := shownApp(t, pageSounds)
	synths := 0
	for _, it := range a.sounds() {
		if it.group == "Oscillators" {
			synths++
		}
	}
	downTo(t, a, draw, "sin")
	down(a, draw, synths) // past the group's sounds, onto the next heading
	if got := draw(); !strings.Contains(got, a.blurbOf("Sequences")) {
		t.Fatalf("the Sequences heading is not described:\n%s", got)
	}
}

func TestSoundsInsertUsesTheRowUnderTheCursor(t *testing.T) {
	a, draw := shownApp(t, pageSounds)
	downTo(t, a, draw, "saw")
	a.grab(nil, &mint.Key{Name: "i"})
	if !strings.Contains(a.ed.Text(), "buzz: saw 110") {
		t.Fatalf("i did not insert the saw example:\n%s", a.ed.Text())
	}
}

func TestSettingsHintFollowsTheCursor(t *testing.T) {
	a, draw := shownApp(t, pageSettings)
	for _, i := range shownSettings() {
		got := draw()
		if want := strings.Fields(a.w(settingRows[i].hint))[0:3]; !strings.Contains(got, strings.Join(want, " ")) {
			t.Fatalf("row %d (%s) shows another hint:\n%s", i, settingRows[i].label, got)
		}
		down(a, draw, 1)
	}
}

func TestPerformKeysActOnTheSetUnderTheCursor(t *testing.T) {
	// Now and Next come first, then the three sets.
	a, draw := shownApp(t, pagePerform, "one", "two", "three")
	for _, key := range []string{"d", "[", "]"} {
		typed(a, draw, key)
		if !slices.Equal(a.setlist, []string{"one", "two", "three"}) {
			t.Fatalf("%s on Now changed the set list: %v", key, a.setlist)
		}
	}
	down(a, draw, 4)
	typed(a, draw, "d")
	if !slices.Equal(a.setlist, []string{"one", "two"}) {
		t.Fatalf("d on the third set left %v", a.setlist)
	}

	// A moved set keeps the cursor, so the key can be pressed again.
	a, draw = shownApp(t, pagePerform, "one", "two", "three")
	down(a, draw, 4)
	typed(a, draw, "[")
	typed(a, draw, "[")
	if !slices.Equal(a.setlist, []string{"three", "one", "two"}) {
		t.Fatalf("[ [ on the third set left %v", a.setlist)
	}
	typed(a, draw, "[") // already at the top
	typed(a, draw, "]")
	if !slices.Equal(a.setlist, []string{"one", "three", "two"}) {
		t.Fatalf("[ ] at the top left %v", a.setlist)
	}
}

// On the Plug-ins page the keys go to the row under Mint's cursor: → on a
// plug-in of the set opens its controls, and the hint line follows it.
func TestPluginsKeysFollowTheCursor(t *testing.T) {
	a := layoutApp(t, "default", pagePlay)
	a.plugs = &fakePlugs{}
	a.gotoPage(pagePlugins)
	s := a.screen(pagePlugins)
	draw := func() string { return strings.Join(gridText(s.FrameText(32, 110), 32, 110), "\n") }
	draw()
	down(a, draw, 1) // the second plug-in of the set: sfizz
	if got := draw(); !strings.Contains(got, "too slow") {
		t.Fatalf("the hint is not about sfizz, which was late:\n%s", got)
	}
	a.grab(nil, &mint.Key{Name: "right", Special: true})
	if a.ps.plug != "sfizz" {
		t.Fatalf("→ opened %q, want sfizz's controls", a.ps.plug)
	}
}

// testShelf is the shelf the tests' editor keeps its presets on.
var testShelf = presets.Of(builtIn.Describe())

// x on a preset of one's own deletes it, asked first; one that comes with
// the program stays.
func TestSoundsXDeletesAPresetOfOnesOwn(t *testing.T) {
	dir := t.TempDir()
	old := presetsDir
	presetsDir = func() string { return dir }
	t.Cleanup(func() { presetsDir = old })
	if _, err := testShelf.Save(dir, presets.Preset{Name: "mine", Code: "mine: sin 440 >> mul 0.1"}, false); err != nil {
		t.Fatal(err)
	}
	a, draw := shownApp(t, pageSounds)
	down(a, draw, 2)
	a.grab(nil, &mint.Key{Name: "x"})
	if !said(a, "comes with the program and stays") {
		t.Fatalf("x on a built-in preset: %q", lastSaid(a))
	}
	downTo(t, a, draw, "mine")
	a.grab(nil, &mint.Key{Name: "x"})
	if len(testShelf.Own(dir)) != 1 || !said(a, "x again deletes your preset mine") {
		t.Fatalf("deleted at once: %q", lastSaid(a))
	}
	a.grab(nil, &mint.Key{Name: "x"})
	if len(testShelf.Own(dir)) != 0 || !said(a, "deleted your preset mine") {
		t.Fatalf("not deleted: %q", lastSaid(a))
	}
}
