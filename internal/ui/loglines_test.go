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
	a.logOff = 1 // back one: the long one is the last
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
