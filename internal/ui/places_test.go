package ui

import (
	"strings"
	"testing"
)

func placeText(a *App, v *viewer, w, h int) []string {
	m := a.drawView(v, w, h)
	var out []string
	for y := 0; y < h; y++ {
		var b strings.Builder
		for x := 0; x < w; x++ {
			b.WriteRune(m.Cells[y*w+x].R)
		}
		out = append(out, b.String())
	}
	return out
}

// A Mixer window is its own place: drawing it small does not change the
// Mixer page's layout, the line under its desk, or where its cursor is.
func TestAMixerWindowLeavesThePageAlone(t *testing.T) {
	a := sizesApp(t)
	a.gotoPage(pageMixer)
	a.drawText(140, 40)
	before := a.mixerHint()
	v := &viewer{page: viewPage{"mixer", "Mixer"}}
	placeText(a, v, 30, 16)                // slim
	a.viewKeyPressed(v, key{kind: kRight}) // the window's cursor moves
	if got := a.mixerHint(); got != before {
		t.Errorf("the page's hint changed with the window:\n%s\nwas\n%s", got, before)
	}
	if a.ps.slim || !a.ps.wide || a.ps.strip != 0 {
		t.Errorf("the page's desk: slim %v, upright %v, strip %d", a.ps.slim, a.ps.wide, a.ps.strip)
	}
}

// A Tracks window scrolled to its chosen track does not scroll the pane
// beside the code, and the pane shows no cursor it has no keys for.
func TestATracksWindowLeavesThePaneAlone(t *testing.T) {
	a := sizesApp(t)
	alone := toolText(a, "tracks", 40, 4)
	v := &viewer{page: viewPage{"tracks", "Tracks"}}
	for i := 0; i < 5; i++ {
		a.viewKeyPressed(v, key{kind: kDown})
	}
	win := placeText(a, v, 40, 3)
	if !strings.Contains(strings.Join(win, "\n"), "6 pad") {
		t.Fatalf("the window did not follow its chosen track:\n%s", strings.Join(win, "\n"))
	}
	a.views = &viewServer{viewers: []*viewer{v}}
	if got := toolText(a, "tracks", 40, 4); strings.Join(got, "\n") != strings.Join(alone, "\n") {
		t.Errorf("the pane changed with the window:\n%s\nwas\n%s", strings.Join(got, "\n"), strings.Join(alone, "\n"))
	}
}

// A Tracks window looks the same whatever page the main window is on.
func TestATracksWindowDoesNotDependOnThePage(t *testing.T) {
	a := sizesApp(t)
	v := &viewer{page: viewPage{"tracks", "Tracks"}}
	onPlay := strings.Join(placeText(a, v, 110, 20), "\n")
	a.gotoPage(pageTracks)
	if onTracks := strings.Join(placeText(a, v, 110, 20), "\n"); onTracks != onPlay {
		t.Errorf("on the Tracks page:\n%s\non Play:\n%s", onTracks, onPlay)
	}
}

// A drum whose name is not ASCII is cut at a letter, not inside one.
func TestRollLabelsCutAtALetter(t *testing.T) {
	for _, l := range laneLabels([]string{"@sp.ñandú", "@sp.ñandú", "tom:4"}) {
		if strings.ContainsRune(cutRunes(l, 2), '�') || strings.ContainsRune(l, '�') {
			t.Errorf("label %q is cut inside a letter", l)
		}
	}
}
