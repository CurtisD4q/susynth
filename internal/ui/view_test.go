package ui

import (
	"strings"
	"testing"
	"time"
)

// viewerFor joins a's viewer socket as a viewer of page at w × h.
func viewerFor(t *testing.T, a *App, page string, w, h int) *viewConn {
	t.Helper()
	c, err := dialView(viewDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.c.Close() })
	if err := c.send(viewMsg{Kind: "hello", Page: page}); err != nil {
		t.Fatal(err)
	}
	if err := c.send(viewMsg{Kind: "size", W: w, H: h}); err != nil {
		t.Fatal(err)
	}
	return c
}

// nextFrame polls a (as each frame does) until c is sent a frame.
func nextFrame(t *testing.T, a *App, c *viewConn) viewMsg {
	t.Helper()
	got := make(chan viewMsg, 1)
	go func() {
		for {
			m, err := c.recv()
			if err != nil {
				close(got)
				return
			}
			if m.Kind == "frame" || m.Kind == "bye" {
				got <- m
				return
			}
		}
	}()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		a.pollViews()
		select {
		case m, ok := <-got:
			if !ok {
				t.Fatal("the connection closed")
			}
			return m
		case <-time.After(20 * time.Millisecond):
		}
	}
	t.Fatal("no frame")
	return viewMsg{}
}

func viewText(m viewMsg) string {
	var b strings.Builder
	for y := 0; y < m.H; y++ {
		for x := 0; x < m.W; x++ {
			b.WriteRune(m.Cells[y*m.W+x].R)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func viewApp(t *testing.T) *App {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	a := chooseApp(t)
	if err := a.startViews(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.views.stop)
	return a
}

// A viewer is sent its page at its own size, and the page's keys pressed
// in it act on the susynth being played.
func TestViewerShowsTracksAndTakesTheirKeys(t *testing.T) {
	a := viewApp(t)
	c := viewerFor(t, a, "tracks", 70, 20)
	m := nextFrame(t, a, c)
	if m.W != 70 || m.H != 20 || len(m.Cells) != 70*20 || m.Title != "Tracks" {
		t.Fatalf("frame %dx%d with %d cells, title %q", m.W, m.H, len(m.Cells), m.Title)
	}
	if txt := viewText(m); !strings.Contains(txt, ":drums") || !strings.Contains(txt, "▸1") {
		t.Errorf("the tracks, with the first chosen:\n%s", txt)
	}
	if m.Info != "6 playing" || !strings.Contains(m.Hints, "q close") {
		t.Errorf("info %q, hints %q", m.Info, m.Hints)
	}
	// ↓ chooses the second track, u mutes it: here, in the main susynth
	for _, k := range []key{{kind: kDown}, rk('u')} {
		c.send(viewMsg{Kind: "key", Key: toViewKey(k)})
	}
	for deadline := time.Now().Add(3 * time.Second); !track(a, "bass").Mute && time.Now().Before(deadline); {
		a.pollViews()
		time.Sleep(10 * time.Millisecond)
	}
	if !track(a, "bass").Mute || track(a, "drums").Mute {
		t.Error("↓ u in the viewer should mute the second track, :bass")
	}
	if a.tp.focus {
		t.Error("keys in a viewer should leave the main window's keys where they were")
	}
}

// A viewer can play, stop and record, but not quit, save or type code:
// those stay in the main window.
func TestViewerKeysStayOutOfTheEditor(t *testing.T) {
	a := viewApp(t)
	text := a.ed.Text()
	v := &viewer{page: viewPage{"roll", "Piano roll"}}
	for _, k := range []key{{kind: kCtrl, r: 'q'}, {kind: kCtrl, r: 's'}, {kind: kCtrl, r: 'e'}, rk('x'), {kind: kEnter}, {kind: kPaste, text: "hi"}} {
		a.viewKeyPressed(v, k)
	}
	if a.quit || a.prompt != nil || a.ed.Text() != text {
		t.Errorf("quit %v, prompt %v, code changed %v", a.quit, a.prompt != nil, a.ed.Text() != text)
	}
}

// Asking for a page there is none of gets a reason, and the names a
// viewer takes are forgiving.
func TestViewerPages(t *testing.T) {
	a := viewApp(t)
	c := viewerFor(t, a, "sets", 60, 10)
	if m := nextFrame(t, a, c); m.Kind != "bye" || !strings.Contains(m.Text, "tracks, roll, mixer, log") {
		t.Errorf("a page with no viewer: %+v", m)
	}
	for in, want := range map[string]string{"Tracks": "tracks", "piano-roll": "roll", "Piano roll": "roll", "MIXER": "mixer", "log": "log"} {
		if p, ok := viewPageNamed(in); !ok || p.name != want {
			t.Errorf("%q is %q %v, want %q", in, p.name, ok, want)
		}
	}
	if _, ok := viewPageNamed("editor"); ok {
		t.Error("the editor is not a viewer's page")
	}
}

// The Mixer in a viewer keeps its own layout: a narrow viewer doesn't
// change how the arrows work on a wide Mixer page.
func TestViewerMixerKeepsItsOwnLayout(t *testing.T) {
	a := viewApp(t)
	a.ps.wide = true
	c := viewerFor(t, a, "mixer", 30, 12)
	nextFrame(t, a, c)
	if !a.ps.wide {
		t.Error("drawing a narrow Mixer viewer changed the main Mixer's layout")
	}
}

// When susynth stops, its socket goes; a viewer can't join a susynth
// that isn't there.
func TestViewerSocketGoesWithSusynth(t *testing.T) {
	a := viewApp(t)
	a.views.stop()
	if _, err := dialView(viewDir(), 0); err == nil {
		t.Error("joined a susynth that has stopped")
	}
}
