package ui

import (
	"flag"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/plugin"
	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// Layout snapshots: every page drawn as plain text at three sizes, kept in
// testdata/layout. A change to the layout shows as a diff of these files.
// After a change that is meant, rewrite them with:
//
//	go test ./internal/ui -run TestLayout -update
var update = flag.Bool("update", false, "rewrite the layout snapshots")

var layoutSizes = [][2]int{{80, 24}, {110, 32}, {160, 45}}

func layoutApp(t *testing.T, theme string, p page) *App {
	t.Helper()
	// Empty folders, so the snapshots do not depend on this machine. The
	// folder's name is shown on some pages, so it is fixed rather than a
	// random temporary one.
	dir := "/tmp/susynth-sonicpi-layout"
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("SUSYNTH_SONICPI_DATA", filepath.Join(dir, "data"))
	t.Setenv("SUSYNTH_SONICPI_CONFIG", filepath.Join(dir, "config"))
	t.Setenv("SUSYNTH_SONICPI_CACHE", filepath.Join(dir, "cache"))
	seedLayoutData(t, filepath.Join(dir, "data"))
	a := testApp()
	a.th = themeByName(theme)
	a.setName, a.dirty = "night-drive", true
	a.setlist, a.live = []string{"night-drive", "opener", "gone-missing"}, 0
	if p != pagePlay {
		a.gotoPage(p)
	}
	return a
}

// seedLayoutData writes three sets and two recordings, with fixed times.
func seedLayoutData(t *testing.T, data string) {
	t.Helper()
	at := time.Date(2026, 11, 20, 21, 30, 0, 0, time.UTC)
	write := func(path string, body []byte, size int64, age time.Duration) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0o644); err != nil {
			t.Fatal(err)
		}
		if size > 0 {
			if err := os.Truncate(path, size); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(path, at.Add(-age), at.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	loop := func(name string) string { return "live_loop :" + name + " do\n  sample :bd_haus\n  sleep 1\nend\n" }
	write(filepath.Join(data, "sets", "night-drive.rb"), []byte("use_bpm 96\n"+loop("drums")+loop("hats")+loop("bass")), 0, 0)
	write(filepath.Join(data, "sets", "opener.rb"), []byte(loop("pad")), 0, time.Hour)
	write(filepath.Join(data, "sets", "a-very-long-set-name-that-will-not-fit-the-column.rb"), []byte(loop("a")+loop("b")), 0, 48*time.Hour)
	// 44-byte header, then 4 bytes a frame: 3 minutes 25 seconds.
	write(filepath.Join(data, "recordings", "set-20261120-2100.wav"), nil, 44+205*engine.SampleRate*4, 30*time.Minute)
	write(filepath.Join(data, "recordings", "set-20261119-2200.mid"), []byte("MThd"), 0, 24*time.Hour)
}

func checkLayout(t *testing.T, name string, a *App, w, h int) {
	t.Helper()
	got := strings.Join(a.drawText(w, h), "\n")
	lines := strings.Split(got, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	checkSnapshot(t, name, strings.Join(lines, "\n")+"\n")
}

// checkSnapshot compares got with testdata/layout/name.txt, or writes it
// with -update.
func checkSnapshot(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "layout", name+".txt")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no snapshot %s: run go test ./internal/ui -run 'TestLayout|TestTools' -update", path)
	}
	if string(want) != got {
		t.Errorf("%s changed. If that is meant, run go test ./internal/ui -run 'TestLayout|TestTools' -update\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}

func TestLayout(t *testing.T) {
	for p := page(0); p < numPages; p++ {
		for _, sz := range layoutSizes {
			name := strings.ReplaceAll(strings.ToLower(pageNames[p]), " ", "-") + "-" + itoa(sz[0]) + "x" + itoa(sz[1])
			t.Run(name, func(t *testing.T) {
				checkLayout(t, name, layoutApp(t, "default", p), sz[0], sz[1])
			})
		}
	}
	// The side pane's other views, and an error under the code.
	// the desk with music on it: a loud loop, a muted one, one through
	// effects with its filter half closed, and three playing plug-ins that
	// are ready, loading and missing
	for _, sz := range layoutSizes {
		name := "mixer-busy-" + itoa(sz[0]) + "x" + itoa(sz[1])
		t.Run(name, func(t *testing.T) {
			a := layoutApp(t, "default", pageMixer)
			busyDesk(a)
			a.ps.strip = 2
			checkLayout(t, name, a, sz[0], sz[1])
		})
	}
	// The Play page where room is short: the tool beside the code in its
	// narrow, short and tiny layouts, and the code alone.
	for _, c := range []struct {
		tool string
		side sidePane
	}{{"tracks", sideTracks}, {"roll", sideRoll}, {"mixer", sideMixer}, {"log", sideLog}} {
		for _, sz := range [][2]int{{48, 12}, {60, 30}, {100, 14}} {
			name := "play-" + c.tool + "-" + itoa(sz[0]) + "x" + itoa(sz[1])
			t.Run(name, func(t *testing.T) {
				a := sizesApp(t)
				a.side = c.side
				checkLayout(t, name, a, sz[0], sz[1])
			})
		}
	}
	t.Run("play-code-only-80x24", func(t *testing.T) {
		a := layoutApp(t, "default", pagePlay)
		a.cfg.CodeOnly = true
		checkLayout(t, "play-code-only-80x24", a, 80, 24)
	})
	for _, sz := range layoutSizes {
		name := "plug-ins-busy-" + itoa(sz[0]) + "x" + itoa(sz[1])
		t.Run(name, func(t *testing.T) {
			a, _ := plugApp(t)
			checkLayout(t, name, a, sz[0], sz[1])
		})
	}
	t.Run("plug-ins-controls-110x32", func(t *testing.T) {
		a, _ := plugApp(t)
		a.openPlug(nil, "Dexed")
		checkLayout(t, "plug-ins-controls-110x32", a, 110, 32)
	})
	t.Run("play-log-110x32", func(t *testing.T) {
		a := layoutApp(t, "default", pagePlay)
		a.side = sideLog
		a.log = append(a.log, logLine{Kind: "puts", Text: "hello from the drums loop"}, logLine{Kind: "err", Text: "undefined method 'sampel' for main", Line: 3})
		checkLayout(t, "play-log-110x32", a, 110, 32)
	})
	t.Run("play-roll-110x32", func(t *testing.T) {
		a := layoutApp(t, "default", pagePlay)
		a.side = sideRoll
		checkLayout(t, "play-roll-110x32", a, 110, 32)
	})
	// The Mixer, Sounds and Plug-ins in the pane beside the code (Alt+r),
	// with the keys (Alt+c).
	t.Run("play-mixer-110x32", func(t *testing.T) {
		a := layoutApp(t, "default", pagePlay)
		busyDesk(a)
		press(a, altKey('r'), rk('3'), altKey('c'), key{kind: kDown})
		checkLayout(t, "play-mixer-110x32", a, 110, 32)
	})
	t.Run("play-sounds-110x32", func(t *testing.T) {
		a := layoutApp(t, "default", pagePlay)
		press(a, altKey('r'), rk('5'), altKey('c'), key{kind: kDown})
		checkLayout(t, "play-sounds-110x32", a, 110, 32)
	})
	t.Run("play-plug-ins-110x32", func(t *testing.T) {
		a, _ := plugApp(t)
		a.gotoPage(pagePlay)
		press(a, altKey('r'), rk('6'), altKey('c'))
		checkLayout(t, "play-plug-ins-110x32", a, 110, 32)
	})
	// A question on the Play page is the line under the code. (Off it, a
	// question is Mint's pop-up.)
	t.Run("prompt-play-save-110x32", func(t *testing.T) {
		a := layoutApp(t, "default", pagePlay)
		a.startPrompt("save", "save set as: ", "night-drive")
		checkLayout(t, "prompt-play-save-110x32", a, 110, 32)
	})
	// The projector themes widen the step display, so the Play page moves.
	for _, theme := range []string{"large", "contrast"} {
		name := "play-" + theme + "-110x32"
		t.Run(name, func(t *testing.T) {
			checkLayout(t, name, layoutApp(t, theme, pagePlay), 110, 32)
		})
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// deskHost is a plug-in host for pictures of the desk: each plug-in is in
// the state its name says, and a ready one hums.
type deskHost struct{ out []float32 }

func (d *deskHost) Want(string)           {}
func (d *deskHost) Preset(string, string) {}
func (d *deskHost) Status(name string) plugin.Status {
	switch name {
	case "Dexed":
		return plugin.Ready
	case "Surge XT":
		return plugin.Pending
	}
	return plugin.Failed
}
func (d *deskHost) Note(string, bool, int, float64, int) {}
func (d *deskHost) Set(string, string, float64, int)     {}
func (d *deskHost) Quiet()                               {}
func (d *deskHost) Tick(n int) {
	d.out = make([]float32, 2*n)
	for i := range d.out {
		d.out[i] = 0.3 * float32(math.Sin(float64(i/2)*0.05))
	}
}
func (d *deskHost) Out(name string) []float32 {
	if name == "Dexed" {
		return d.out
	}
	return nil
}

// busyDesk puts a set on a's engine that shows every part of the Mixer.
func busyDesk(a *App) {
	e := a.eng
	e.SetPlugins(&deskHost{})
	for _, n := range []string{"hats", "keys", "lead", "pad"} {
		e.ThreadStarted(n, true)
	}
	tone := func(track string, note, gain float64) engine.Hit {
		return engine.Hit{At: 0, Track: track, Word: "a4", Gate: engine.SampleRate * 8,
			Params: synth.Params{Wave: "saw", Note: note, Gain: gain, Attack: 0.01}}
	}
	plug := func(track, name string) engine.Hit {
		h := tone(track, 60, 1)
		h.Plugin = &engine.PluginNote{Name: name, Velocity: 0.8}
		return h
	}
	var hs []engine.Hit
	for i := 0; i < 6; i++ { // loud enough together to light the clip light and work the limiter
		hs = append(hs, tone("drums", 45+float64(i), 4))
	}
	hs = append(hs, tone("bass", 33, 1.5), tone("hats", 80, 0.3), plug("keys", "Dexed"), plug("lead", "Surge XT"), plug("pad", "Vital"))
	e.Schedule(hs...)
	e.Render(480)
	ids := map[string]int{}
	for _, t := range e.Snapshot().Tracks {
		ids[t.Name] = t.ID
	}
	e.ToggleMute(ids["hats"])
	e.SetSolo(0)
	e.AdjustLevel(ids["bass"], -0.35)
	e.AdjustLevel(ids["keys"], 0.3)
	e.AdjustFilter(ids["bass"], -6)
	for i := 0; i < 150; i++ {
		e.Render(480)
	}
}

// Times are shown in local time: the tests draw them in UTC, so the
// snapshots are the same in every time zone. Set once, before any test
// runs: set and put back by each test, it changed under the timers other
// tests had left running.
func init() { time.Local = time.UTC }
