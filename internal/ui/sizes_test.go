package ui

import (
	"strings"
	"testing"
	"time"
)

// toolText draws one of the four tools into w by h cells, as its pane,
// page or window would, and returns the rows.
func toolText(a *App, tool string, w, h int) []string {
	f := newFrame(w, h+1, a.th.Base)
	v := a.eng.Snapshot()
	switch tool {
	case "tracks":
		a.drawTracks(f, 0, 0, w, h, v, a.sidePlace())
	case "roll":
		a.drawRoll(f, 0, 0, w, h, v)
	case "mixer":
		a.drawMixer(f, w, h)
	case "log":
		a.drawLog(f, 0, 0, w, h)
	}
	var out []string
	for y := 1; y <= h; y++ {
		var b strings.Builder
		for x := 0; x < w; x++ {
			b.WriteRune(f.cells[y*w+x].r)
		}
		out = append(out, b.String())
	}
	return out
}

// toolSizes are a size in each layout, for each tool.
var toolSizes = map[string]map[viewSize][2]int{
	"tracks": {sizeFull: {60, 20}, sizeNarrow: {20, 20}, sizeShort: {60, 5}, sizeTiny: {20, 4}},
	"roll":   {sizeFull: {60, 20}, sizeNarrow: {24, 20}, sizeShort: {60, 7}, sizeTiny: {20, 4}},
	"mixer":  {sizeFull: {110, 20}, sizeNarrow: {30, 16}, sizeShort: {70, 7}, sizeTiny: {22, 5}},
	"log":    {sizeFull: {60, 20}, sizeNarrow: {24, 20}, sizeShort: {60, 4}, sizeTiny: {20, 3}},
}

func sizesApp(t *testing.T) *App {
	t.Helper()
	a := layoutApp(t, "default", pagePlay)
	busyDesk(a)
	at := time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC)
	say := func(kind, text string) {
		a.log = append(a.log, logLine{At: at, Kind: kind, Text: text})
		at = at.Add(time.Second)
	}
	say("info", "set loaded")
	say("err", "line 12: undefined method `plya' for main: did you mean play?")
	say("puts", "bar 1")
	for i := 0; i < 5; i++ {
		say("puts", "tick")
	}
	return a
}

// Every tool has a layout for each of the four sizes, and nothing is
// drawn outside the room it is given. The snapshots are what each looks
// like.
func TestToolsAtTheFourSizes(t *testing.T) {
	for tool, sizes := range toolSizes {
		for size, wh := range sizes {
			name := "tool-" + tool + "-" + size.String()
			t.Run(name, func(t *testing.T) {
				a := sizesApp(t)
				rows := toolText(a, tool, wh[0], wh[1])
				text := strings.Join(rows, "\n")
				if strings.TrimSpace(text) == "" || strings.Contains(text, "too small") {
					t.Fatalf("%s draws nothing at %dx%d:\n%s", name, wh[0], wh[1], text)
				}
				if tool == "mixer" {
					if got := mixerLayout(wh[0], wh[1]).size(); got != size {
						t.Fatalf("the Mixer at %dx%d is %s, want %s", wh[0], wh[1], got, size)
					}
				}
				for i := range rows {
					rows[i] = strings.TrimRight(rows[i], " ")
				}
				checkSnapshot(t, name, strings.Join(rows, "\n")+"\n")
			})
		}
	}
}

func TestSizeFor(t *testing.T) {
	for _, c := range []struct {
		w, h int
		want viewSize
	}{{40, 12, sizeFull}, {29, 12, sizeNarrow}, {40, 8, sizeShort}, {29, 8, sizeTiny}, {30, 9, sizeFull}} {
		if got := sizeFor(c.w, c.h, 30, 9); got != c.want {
			t.Errorf("%dx%d is %s, want %s", c.w, c.h, got, c.want)
		}
	}
}

// Tracks: short and tiny are a row a track, with no steps; when there are
// more tracks than rows the last row says how many more.
func TestTracksShortAndTiny(t *testing.T) {
	a := sizesApp(t)
	short := toolText(a, "tracks", 60, 6)
	for i, name := range []string{":drums", ":bass", ":hats", ":keys", ":lead", ":pad"} {
		if !strings.Contains(short[i], name) {
			t.Fatalf("row %d is not %s:\n%s", i+1, name, strings.Join(short, "\n"))
		}
	}
	if !strings.Contains(short[1], "%") {
		t.Errorf("the short layout dropped the level:\n%s", strings.Join(short, "\n"))
	}
	tiny := toolText(a, "tracks", 20, 4)
	if !strings.Contains(tiny[3], "+3 more") || !strings.Contains(tiny[0], ":drum") || strings.Contains(tiny[0], "%") {
		t.Errorf("tiny:\n%s", strings.Join(tiny, "\n"))
	}
	narrow := strings.Join(toolText(a, "tracks", 20, 20), "\n")
	if !strings.Contains(narrow, "·") || strings.Contains(narrow, "%") {
		t.Errorf("narrow keeps the steps and drops the level:\n%s", narrow)
	}
}

// The log: narrow wraps a long message and drops the time, short folds a
// message said again and again, tiny is the newest over the errors above.
func TestLogAtTheFourSizes(t *testing.T) {
	a := sizesApp(t)
	full := strings.Join(toolText(a, "log", 60, 20), "\n")
	if !strings.Contains(full, "17:00:01") || strings.Count(full, "tick") != 5 {
		t.Errorf("full:\n%s", full)
	}
	narrow := strings.Join(toolText(a, "log", 24, 20), "\n")
	if strings.Contains(narrow, "17:00") || !strings.Contains(narrow, "did you mean play?") {
		t.Errorf("narrow should wrap the error and drop the time:\n%s", narrow)
	}
	short := strings.Join(toolText(a, "log", 60, 4), "\n")
	if !strings.Contains(short, "tick ×5") || !strings.Contains(short, "bar 1") {
		t.Errorf("short should fold the ticks:\n%s", short)
	}
	tiny := toolText(a, "log", 20, 3)
	if !strings.Contains(tiny[0], "1 error above") || !strings.Contains(strings.Join(tiny, "\n"), "tick ×5") {
		t.Errorf("tiny:\n%s", strings.Join(tiny, "\n"))
	}
}

// The Mixer with no room for a desk: a line a strip, the master last, and
// the rows layout's keys; past the strips the master's line shows one of
// its controls.
func TestMixerTiny(t *testing.T) {
	a := sizesApp(t)
	a.gotoPage(pageMixer)
	rows := toolText(a, "mixer", 22, 8)
	if a.ps.wide {
		t.Fatal("the tiny Mixer says it is upright: its keys would be the desk's")
	}
	text := strings.Join(rows, "\n")
	if !strings.Contains(rows[0], "1 drums") || !strings.Contains(rows[7], "MASTER") || !strings.Contains(rows[2], "M") {
		t.Fatalf("tiny:\n%s", text)
	}
	lvl := a.eng.Snapshot().Tracks[0].Level
	press(a, key{kind: kLeft})
	if got := a.eng.Snapshot().Tracks[0].Level; got >= lvl {
		t.Errorf("← did not lower the first strip: %v then %v", lvl, got)
	}
	for i := 0; i < 6; i++ {
		press(a, key{kind: kDown})
	}
	rows = toolText(a, "mixer", 22, 8)
	if !strings.Contains(rows[7], "Volume") {
		t.Errorf("past the strips the last line is not a master control:\n%s", strings.Join(rows, "\n"))
	}
}

// The roll: tiny is a row a loop; short has no legend and the drums on
// one row.
func TestRollTinyIsARowALoop(t *testing.T) {
	a := sizesApp(t)
	tiny := toolText(a, "roll", 20, 4)
	for i, want := range []string{"1dr", "2ba", "3ha", "4ke"} {
		if !strings.HasPrefix(tiny[i], want) {
			t.Fatalf("row %d does not start %q:\n%s", i+1, want, strings.Join(tiny, "\n"))
		}
	}
	short := strings.Join(toolText(a, "roll", 60, 7), "\n")
	if strings.Contains(short, ":drums") {
		t.Errorf("the short roll has a legend:\n%s", short)
	}
	narrow := toolText(a, "roll", 24, 20)
	if last := narrow[len(narrow)-1]; !strings.Contains(last, "■ 1") || strings.Contains(last, ":") {
		t.Errorf("the narrow roll's legend should be numbers: %q", last)
	}
}

// Code only: Alt+r 0 takes the pane off the Play page and Alt+r 1 brings
// it back; the choice is kept.
func TestCodeOnly(t *testing.T) {
	a := chooseApp(t)
	wide := func() bool {
		for _, r := range a.drawRows(110) {
			if strings.Contains(r, "Tracks ·") {
				return false
			}
		}
		return true
	}
	if wide() {
		t.Fatal("no Tracks pane to begin with")
	}
	press(a, altKey('r'), rk('0'))
	if !a.cfg.CodeOnly || !wide() {
		t.Fatalf("Alt+r 0 left the pane:\n%s", strings.Join(a.drawRows(110), "\n"))
	}
	if !strings.Contains(strings.Join(a.drawRows(110), "\n"), "code only") {
		t.Error("the trail does not say how to bring a tool back")
	}
	press(a, altKey('c'))
	if a.tp.focus {
		t.Error("Alt+c gave the keys to a pane that is not shown")
	}
	press(a, altKey('r'), rk('2'))
	if a.cfg.CodeOnly || a.side != sideRoll || !strings.Contains(strings.Join(a.drawRows(110), "\n"), "Piano roll ·") {
		t.Fatal("Alt+r 2 did not bring the piano roll back")
	}
	a.changeSetting(setPlayPage, 1, false)
	if !a.cfg.CodeOnly || a.settingValue(setPlayPage) != "code only" {
		t.Errorf("the Play page setting: %q", a.settingValue(setPlayPage))
	}
}
