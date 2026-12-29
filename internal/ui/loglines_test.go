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

// The rows are kept while nothing is said, and are those of the log as it is.
func TestTheLogsRowsAreKept(t *testing.T) {
	a := testApp()
	say := func(text string) { a.log = append(a.log, logLine{At: time.Now(), Kind: "log", Text: text}) }
	for range 400 {
		say("before " + strings.Repeat("nine chars ", 10))
	}
	drawnLog(a, 60, 10)
	first := &a.log[200].rows[49][0]
	say("one more")
	if drawnLog(a, 60, 10); &a.log[200].rows[49][0] != first {
		t.Error("broken into rows again for something said after it")
	}
	say("newest")
	a.log = a.log[1:] // as many as there were
	if got := drawnLog(a, 60, 10); !strings.HasSuffix(got[9], "newest") {
		t.Errorf("what is said is not seen: %q", got[9])
	}
	if got := drawnLog(a, 100, 10); !strings.Contains(got[7], "nine chars") || strings.Contains(got[7], "…") {
		t.Errorf("in a wider pane: %q", got[8])
	}
}

// Something is said before each drawing, as a set that prints does.
func BenchmarkTheLog(b *testing.B) {
	long := strings.Repeat("nine chars ", 40)
	for name, text := range map[string]func(i int) string{
		"short":     func(int) string { return "ran lines 1-20" },
		"long1in4":  func(i int) string { return map[bool]string{true: long, false: "ran lines 1-20"}[i%4 == 0] },
		"long":      func(int) string { return long },
		"very long": func(int) string { return strings.Repeat(long, 10) },
	} {
		b.Run(name, func(b *testing.B) {
			a := testApp()
			n := 0
			say := func() { a.addLog("log", text(n), 0); n++ }
			for range 400 {
				say()
			}
			p := mint.NewPaint(60, 30)
			a.paintLog(p)
			for b.Loop() {
				say()
				a.paintLog(p)
			}
		})
	}
}

// Voices that are late say so several times a second. That is one row, which counts, and what else is
// said stays in view. After ten seconds without it, it is said anew.
func TestVoicesThatAreLateAreOneRow(t *testing.T) {
	a := testApp()
	at := time.Date(2026, 1, 2, 15, 4, 5, 0, time.Local)
	const late = "the voices were late, and some of their sound is missing"
	told := 0
	for i := range 40 { // for ten seconds
		if a.saidAgain(late, at.Add(time.Duration(i)*250*time.Millisecond)) {
			told++
		}
		if i == 20 {
			a.log = append(a.log, logLine{At: at, Kind: "info", Text: "something else"})
		}
		drawnLog(a, 80, 8)
	}
	last := at.Add(39 * 250 * time.Millisecond)
	if got := strings.Join(drawnLog(a, 80, 8), "\n"); len(a.log) != 2 || told != 1 || !strings.Contains(got, late+" (40 times)") || !strings.Contains(got, "something else") {
		t.Errorf("told %d times:\n%s", told, got)
	}
	if a.saidAgain(late, last.Add(9900*time.Millisecond)) || !a.saidAgain(late, last.Add(20*time.Second)) || len(a.log) != 3 || a.log[2].Text != late {
		t.Errorf("after a while: %+v", a.log)
	}
}
