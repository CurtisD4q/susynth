package ui

import (
	"strings"
	"testing"
	"time"

	mint "github.com/CurtisD4q/min-kit"
)

// A line of the log that is longer than the pane is wide is all there to
// read: it goes on in the rows under it, which have no time and no mark.
func TestALongLineOfTheLogGoesOn(t *testing.T) {
	a := testApp()
	at := time.Date(2026, 1, 2, 15, 4, 5, 0, time.Local)
	long := "one two three four five six seven eight nine ten eleven twelve thirteen fourteen the end"
	a.log = []logLine{
		{At: at, Kind: "log", Text: "first"},
		{At: at, Kind: "err", Text: long},
		{At: at, Kind: "info", Text: "last"},
	}
	draw := func(w, h int) []string {
		p := mint.NewPaint(w, h)
		a.paintLog(p)
		f := newFrame(w, h, a.th.Text)
		a.copyPaint(f, p, 0, 0)
		var out []string
		for y := range h {
			out = append(out, strings.TrimRight(row(f, y), " "))
		}
		return out
	}
	got := draw(50, 8)
	want := []string{
		"04:05   first",
		"04:05 ! one two three four five six seven eight",
		"          nine ten eleven twelve thirteen fourteen",
		"          the end",
		"04:05 · last", "", "", "",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("at 50 columns:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := draw(110, 8); got[1] != "15:04:05 ! "+long || got[2] != "15:04:05 · last" {
		t.Errorf("with room for it:\n%s", strings.Join(got, "\n"))
	}
	draw(50, 8)
	a.scrollLog(key{kind: kUp}, 8) // back a row: the long one is the last
	if got := draw(50, 8); got[3] != "          the end" || got[4] != "" {
		t.Errorf("one back:\n%s", strings.Join(got, "\n"))
	}
	// with less room than the log needs, its end is seen
	a.logOff = 0
	a.log = append(a.log, a.log...)
	if got := draw(50, 7); got[6] != "04:05 · last" || got[5] != "          the end" || got[0] != "          the end" {
		t.Errorf("its end:\n%s", strings.Join(got, "\n"))
	}
}

// drawnLog is the log in a pane of w by h, a row a string.
func drawnLog(a *App, w, h int) []string {
	p := mint.NewPaint(w, h)
	a.paintLog(p)
	f := newFrame(w, h, a.th.Text)
	a.copyPaint(f, p, 0, 0)
	var out []string
	for y := range h {
		out = append(out, strings.TrimRight(row(f, y), " "))
	}
	return out
}

// A message with more rows than the pane has can be read from its start to
// its end, a row at a time.
func TestAMessageTallerThanThePaneIsReadToItsStart(t *testing.T) {
	a := testApp()
	at := time.Date(2026, 1, 2, 15, 4, 5, 0, time.Local)
	a.log = []logLine{{At: at, Kind: "err", Text: "START " + strings.Repeat("nine chars ", 40) + "END"}}
	seen := strings.Join(drawnLog(a, 40, 8), "\n")
	if strings.Contains(seen, "START") || !strings.Contains(seen, "END") {
		t.Fatalf("at first:\n%s", seen)
	}
	for range 40 {
		a.scrollLog(key{kind: kUp}, 8)
		if got := drawnLog(a, 40, 8); got[7] != "" && strings.Contains(got[0], "START") {
			seen = got[0]
		}
	}
	if !strings.HasPrefix(seen, "04:05 ! START ") {
		t.Errorf("its start is not reached with the pane full: %q", seen)
	}
	a.scrollLog(key{kind: kHome}, 8)
	if got := drawnLog(a, 40, 8); !strings.Contains(got[0], "START") || got[7] == "" {
		t.Errorf("Home:\n%s", strings.Join(got, "\n"))
	}
	a.scrollLog(key{kind: kEnd}, 8)
	if got := drawnLog(a, 40, 8); !strings.Contains(strings.Join(got, "\n"), "END") {
		t.Errorf("End:\n%s", strings.Join(got, "\n"))
	}
}

// Letters that are two columns wide are counted so.
func TestWideLettersOfTheLogAreNotCut(t *testing.T) {
	a := testApp()
	text := strings.Repeat("音楽を作る", 12)
	a.log = []logLine{{At: time.Now(), Kind: "log", Text: text}}
	got := strings.Join(drawnLog(a, 50, 8), "")
	if n := strings.Count(got, "る"); n != 12 || strings.Contains(got, "…") {
		t.Errorf("%d of 12 are seen: %s", n, got)
	}
	for _, r := range wrapWhole("ab 音楽を作る音楽を作る cd", 9, 2) {
		if mint.VLen(r) > 9 {
			t.Errorf("a row of %d columns: %q", mint.VLen(r), r)
		}
	}
}
