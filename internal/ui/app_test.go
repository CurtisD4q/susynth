package ui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/susynth/internal/engine"
)

func testApp() *App {
	a := &App{
		eng:   engine.New(),
		ed:    newEditor("// bpm 120\nbass: saw 55\n  >> lpf 300.0 1.0\n\n  >> mul 0.3\n// the end\n"),
		th:    themeByName("default"),
		marks: map[int]bool{},
		page:  pagePlay,
		ps:    pageState{closed: map[string]bool{}},
	}
	a.scripts.wait = time.Minute // what a test's set writes is known, however slow the computer is
	a.lineSnap = a.ed.Lines()
	a.eng.Play()
	a.eng.ThreadStarted("drums", true)
	a.eng.ThreadStarted("bass", true)
	return a
}

func frameText(a *App) string {
	return strings.Join(a.drawRows(110), "\n")
}

func TestEscDoesNotClearOrMute(t *testing.T) {
	a := testApp()
	a.say("line 3: nope", true)
	before := a.ed.Text()
	a.handleKey(key{kind: kEsc})
	if a.status != "line 3: nope" || !a.statusErr {
		t.Fatalf("Esc cleared the error: %q", a.status)
	}
	// Esc is not half of a shortcut: no "Esc…" waits for a second key.
	if strings.Contains(frameText(a), "Esc…") {
		t.Fatal("the transport waits for a key after Esc")
	}
	// Alt with a digit changes nothing; it says how the track keys work.
	a.handleKey(key{kind: kRune, r: '9', alt: true})
	for _, tr := range a.eng.Snapshot().Tracks {
		if tr.Mute {
			t.Fatalf("Alt with a digit muted track %d", tr.ID)
		}
	}
	if a.ed.Text() != before {
		t.Fatalf("the digit was typed into the buffer: %q", a.ed.Text())
	}
	if a.page != pagePlay {
		t.Fatalf("digit 9 changed page to %d", a.page)
	}
	if !strings.Contains(a.status, "Alt+u") {
		t.Fatalf("status %q", a.status)
	}
	// The log kept the original error.
	found := false
	for _, e := range a.log {
		if e.Kind == "err" && strings.Contains(e.Text, "nope") {
			found = true
		}
	}
	if !found {
		t.Fatal("error left the log")
	}
}

// With ten tracks or more a first digit may be the whole number: that Enter
// takes it is shown.
func TestATrackNumberHalfTyped(t *testing.T) {
	a := testApp()
	for _, w := range []string{"mute", "solo", "stop"} {
		a.awaiting, a.awaitBuf = w, "1"
		if got, want := a.pendingLabel(), w+" 1… (Enter: that one)"; got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestMuteAndStopNeedAShownPrefix(t *testing.T) {
	a := testApp()
	a.handleKey(key{kind: kRune, r: 'u', alt: true})
	if a.awaiting != "mute" || a.pendingLabel() != "mute…" {
		t.Fatalf("awaiting %q label %q", a.awaiting, a.pendingLabel())
	}
	a.handleKey(key{kind: kRune, r: '1'})
	muted := false
	for _, tr := range a.eng.Snapshot().Tracks {
		if tr.ID == 1 && tr.Mute && tr.Name == "drums" {
			muted = true
		}
	}
	if !muted {
		t.Fatal("Esc u then 1 did not mute drums")
	}
}

func TestDeletedLoopIsMarkedNotInCode(t *testing.T) {
	a := testApp()
	got := strings.Join(a.drawText(140, 32), "\n")
	if !strings.Contains(got, "not in code") {
		t.Fatal("drums was removed from the text but is not marked")
	}
	// bass is still in the buffer, so only one track is marked.
	if strings.Count(got, "not in code") != 1 {
		t.Fatalf("marked %d tracks", strings.Count(got, "not in code"))
	}
}

func TestLogPaneKeepsErrorsAndMessages(t *testing.T) {
	a := testApp()
	at := time.Date(2026, 1, 2, 15, 4, 5, 0, time.Local)
	a.log = []logLine{
		{At: at, Kind: "err", Text: "line 4: expected [EOI, reference]"},
		{At: at.Add(time.Second), Kind: "log", Text: "hello"},
		{At: at.Add(2 * time.Second), Kind: "info", Text: "saved night-swim"},
	}
	a.side = sideLog
	got := frameText(a)
	for _, want := range []string{"04:05 ! line 4: expected [EOI, reference]", "hello", "saved night-swim"} {
		if !strings.Contains(got, want) {
			t.Errorf("log pane missing %q", want)
		}
	}
	a.scrollLog(key{kind: kUp}, 8)
	if a.logOff != 1 {
		t.Fatalf("scroll off %d", a.logOff)
	}
}

func TestAltArrowsScrollOnlyTheLog(t *testing.T) {
	a := testApp()
	a.ed.row = 2
	a.handleKey(key{kind: kUp, alt: true})
	if a.ed.row != 1 {
		t.Fatalf("Alt+Up should move the cursor when the log is closed, row %d", a.ed.row)
	}
	a.log = []logLine{{At: time.Now(), Kind: "log", Text: "one"}, {At: time.Now(), Kind: "log", Text: "two"}}
	a.side = sideLog
	a.ed.row = 2
	a.handleKey(key{kind: kUp, alt: true})
	if a.logOff != 1 || a.ed.row != 2 {
		t.Fatalf("log off %d row %d", a.logOff, a.ed.row)
	}
}

func TestPageKeysSkipTheEditor(t *testing.T) {
	a := testApp()
	before := a.ed.Text()

	// A bare digit, letter or Tab is code, never a page change.
	a.handleKey(key{kind: kRune, r: '4'})
	a.handleKey(key{kind: kRune, r: 'f'})
	a.handleKey(key{kind: kRune, r: 'b'})
	a.handleKey(key{kind: kTab})
	if a.page != pagePlay {
		t.Fatalf("typing changed page to %d", a.page)
	}
	if a.ed.Text() == before {
		t.Fatal("typed keys did not reach the editor")
	}
	got := a.ed.Text()
	if !strings.HasPrefix(got, "4fb  ") {
		t.Fatalf("editor received %q", got)
	}

	// Alt with a digit is no page shortcut, and inserts nothing.
	for r := '0'; r <= '9'; r++ {
		a.handleKey(key{kind: kRune, r: r, alt: true})
		if a.page != pagePlay {
			t.Fatalf("Alt+%c changed page to %d", r, a.page)
		}
	}
	if a.ed.Text() != got {
		t.Fatalf("Alt with a digit typed into the editor: %q", a.ed.Text())
	}
	a.gotoPage(pageSettings)

	// Alt+f / Alt+b cycle through the pages, wrapping; Esc goes to Play.
	a.handleKey(key{kind: kRune, r: 'f', alt: true})
	if a.page != pageHelp {
		t.Fatalf("Alt+f from Settings -> page %d, want Help", a.page)
	}
	a.handleKey(key{kind: kRune, r: 'b', alt: true})
	if a.page != pageSettings {
		t.Fatalf("Alt+b -> page %d, want Settings", a.page)
	}
	a.page = pagePlay
	a.handleKey(key{kind: kRune, r: 'b', alt: true})
	if a.page != pageMidi {
		t.Fatalf("Alt+b from Play -> page %d, want MIDI, the last page", a.page)
	}
	a.handleKey(key{kind: kRune, r: 'f', alt: true})
	if a.page != pagePlay {
		t.Fatalf("Alt+f from Plug-ins -> page %d, want Play", a.page)
	}

	// Older cycle keys still move, and never insert.
	text := a.ed.Text()
	a.handleKey(key{kind: kRune, r: ']', alt: true})
	if a.page != pageSets {
		t.Fatalf("Alt+] -> page %d, want Sets", a.page)
	}
	a.handleKey(key{kind: kRune, r: '[', alt: true})
	if a.page != pagePlay {
		t.Fatalf("Alt+[ -> page %d, want Play", a.page)
	}
	// Function keys do nothing: they are not read at all.
	for i := 1; i <= 12; i++ {
		name := fmt.Sprintf("f%d", i)
		if k, ok := keyFrom(&mint.Key{Name: name, Special: true}); ok {
			t.Fatalf("%s was read as %+v", name, k)
		}
	}
	if a.ed.Text() != text {
		t.Fatal("a page key changed the editor")
	}
}

func TestPageKeysLeaveTransportAndTrackShortcuts(t *testing.T) {
	a := testApp()
	a.errs = []codeErr{{Line: 1, Text: "nope"}}
	a.handleKey(key{kind: kCtrl, r: 'l'})
	if a.page != pagePlay || a.errs != nil {
		t.Fatalf("page %d errs %v", a.page, a.errs)
	}

	a.handleKey(key{kind: kRune, r: 'l', alt: true})
	if a.page != pagePlay || a.side != sideLog {
		t.Fatalf("Esc l page %d side %d", a.page, a.side)
	}
	a.handleKey(key{kind: kRune, r: 'k', alt: true})
	if a.awaiting != "stop" || a.page != pagePlay {
		t.Fatalf("awaiting %q page %d", a.awaiting, a.page)
	}
	// The digit completes "stop", it does not open Sounds.
	a.handleKey(key{kind: kRune, r: '4'})
	if a.page != pagePlay || strings.Contains(a.ed.Text(), "4") {
		t.Fatalf("page %d text %q", a.page, a.ed.Text())
	}
	// Esc while a number is pending cancels that command. It does not arm
	// the next key, so solo starts with a fresh Esc.
	a.handleKey(key{kind: kEsc})
	a.handleKey(key{kind: kRune, r: 's', alt: true})
	if a.awaiting != "solo" || a.page != pagePlay {
		t.Fatalf("awaiting %q page %d", a.awaiting, a.page)
	}

	a = testApp()
	a.handleKey(key{kind: kRune, r: 'u', alt: true})
	a.handleKey(key{kind: kRune, r: '1'})
	muted := false
	for _, tr := range a.eng.Snapshot().Tracks {
		if tr.ID == 1 && tr.Mute {
			muted = true
		}
	}
	if !muted || a.page != pagePlay {
		t.Fatal("Esc u 1 did not mute, or it changed page")
	}
	a.handleKey(key{kind: kCtrl, r: 'q'})
	if !a.quit || a.page != pagePlay {
		t.Fatalf("quit %v page %d", a.quit, a.page)
	}

	// A prompt owns the keyboard; a page chord must not switch away under it.
	a = testApp()
	a.startPrompt("save", "save set as: ", "kit")
	a.handleKey(key{kind: kRune, r: '4', alt: true})
	if a.prompt == nil || a.page != pagePlay || string(a.prompt.buf) != "kit" {
		t.Fatalf("prompt %v page %d", a.prompt, a.page)
	}
}

func TestTheTrailAndThePageIcons(t *testing.T) {
	a := testApp()
	rows := a.drawRows(110)
	screen := strings.Join(rows, "\n")
	if strings.Contains(screen, "F6") {
		t.Fatalf("the screen advertises a function key:\n%s", screen)
	}
	// No hint line under the code: each page's keys are on the Help page.
	if strings.Contains(screen, "Shift+arrows select") {
		t.Fatalf("the hint line is still drawn:\n%s", screen)
	}
	// The banded frame: nothing is above the page, whose first row is its
	// panes' bands. There are no page icons down the left: the page has
	// every column, and Esc m opens the pages as Mint's pop-up from the
	// editor.
	if !strings.Contains(rows[0], " code  Alt+Enter run") || !strings.Contains(rows[0], " tracks ") {
		t.Errorf("the first row is not the panes' bands: %q", rows[0])
	}
	// The bottom band says the page, the set and the transport, over a
	// row for messages.
	if band := rows[len(rows)-2]; !strings.Contains(band, " play ") || !strings.Contains(band, "bpm") || !strings.Contains(band, "rec off") {
		t.Errorf("the bottom band: %q", band)
	}
	for _, icon := range pageIcons[1:numPages] {
		if strings.Contains(strings.Join(rows[3:], "\n"), "  "+icon+"  ") {
			t.Errorf("the %s icon is drawn down the left:\n%s", icon, screen)
		}
	}
	if x := strings.Index(rows[0], "code"); x < 0 || len([]rune(rows[0][:x])) > 3 {
		t.Errorf("the editor does not start at the left edge: %q", rows[0])
	}
	if strings.Contains(screen, "Recordings") {
		t.Errorf("the shut pages show their names:\n%s", screen)
	}
	// The footer names no keys: they are on the Help page.
	if strings.Contains(screen, "Alt+m pages") || strings.Contains(screen, "^Q quit") {
		t.Errorf("the footer still names keys:\n%s", screen)
	}

	a.gotoPage(pageSounds)
	if footer := strings.Join(a.drawRows(110), "\n"); strings.Contains(footer, " m pages") || strings.Contains(footer, "⏎ preview") {
		t.Errorf("off the editor the footer still names keys:\n%s", footer)
	}
	if rows := a.drawRows(110); !strings.Contains(rows[0], " sounds") || !strings.Contains(rows[len(rows)-2], " sounds ") {
		t.Fatalf("the Sounds page is not named on its band and the bottom band: %q, %q", rows[0], rows[len(rows)-2])
	}

	a.gotoPage(pageHelp)
	help := strings.Join(a.drawRows(110), "\n")
	for _, want := range []string{"the pages pop-up", "Alt+f  /  Alt+b"} {
		if !strings.Contains(help, want) {
			t.Errorf("help page missing %q", want)
		}
	}
	if strings.Contains(help, "F1 … F7") {
		t.Fatal("help still leads with function keys")
	}
	var all strings.Builder
	for _, l := range testApp().helpPage() { // the page as a Glicol set has it
		all.WriteString(l.key)
		all.WriteByte('\n')
		all.WriteString(l.text)
		all.WriteByte('\n')
	}
	body := all.String()
	for _, want := range []string{"press Alt+m there", "the Sounds page", "the Settings page", "Alt+f  /  Alt+b",
		"Enter show the path", "i puts the example", "←→ change", "bpm 140"} {
		if !strings.Contains(body, want) {
			t.Errorf("help text missing %q", want)
		}
	}
	if regexp.MustCompile(`(Esc|Alt\+) ?[0-9]`).MatchString(body) {
		t.Fatalf("help text still documents Esc and a number:\n%s", body)
	}
	if regexp.MustCompile(`\bF[0-9]`).MatchString(body) {
		t.Fatalf("help text still documents function keys:\n%s", body)
	}
}

// drawRows is the page as Mint shows it, w columns by 32 rows, as text.
func (a *App) drawRows(w int) []string { return a.drawText(w, 32) }

func (a *App) drawText(w, h int) []string {
	return gridText(a.app().FrameText(int(a.page)+1, h, w), h, w)
}

// gridText lays a frame out on an h × w grid of plain text.
func gridText(frame string, h, w int) []string {
	grid := make([][]rune, h)
	for i := range grid {
		grid[i] = []rune(strings.Repeat(" ", w))
	}
	row, col := 0, 0
	for i := 0; i < len(frame); {
		if frame[i] == 0x1b && i+1 < len(frame) && frame[i+1] == '[' {
			j := i + 2
			for j < len(frame) && (frame[j] < 0x40 || frame[j] > 0x7e) {
				j++
			}
			if j < len(frame) && frame[j] == 'H' {
				r, c, _ := strings.Cut(frame[i+2:j], ";")
				row, col = atoi(r)-1, atoi(c)-1
			}
			i = j + 1
			continue
		}
		r, n := utf8.DecodeRuneInString(frame[i:])
		i += n
		if r < ' ' {
			continue
		}
		if row >= 0 && row < h && col >= 0 && col < w {
			grid[row][col] = r
		}
		col++
	}
	out := make([]string, h)
	for i, g := range grid {
		out[i] = string(g)
	}
	return out
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 1
		}
		n = n*10 + int(c-'0')
	}
	if n == 0 {
		return 1
	}
	return n
}

func TestRunBlockIsHighlighted(t *testing.T) {
	a := testApp()
	a.ed.row = 3 // blank line inside :bass
	got := frameText(a)
	if strings.Count(got, "┊") < 3 {
		t.Fatal("the live_loop ^E would run is not highlighted")
	}
}

// TestMixerPage: the Mixer page shows the master mixer and changes it.
func TestMixerPage(t *testing.T) {
	a := testApp()
	a.changeMixer(mixVolume, -1, false)
	if m := a.eng.Mixer(); m.Amp < 0.94 || m.Amp > 0.96 {
		t.Fatalf("volume after one step down: %v", m.Amp)
	}
	if v := a.mixerValue(mixVolume); v != "95%" {
		t.Fatalf("volume shows %q", v)
	}
	a.changeMixer(mixMono, 1, false)
	a.changeMixer(mixLimiter, 1, false)
	m := a.eng.Mixer()
	if !m.ForceMono || !m.LimiterBypass {
		t.Fatalf("toggles: %+v", m)
	}
	a.changeMixer(mixHPF, 1, false)
	if v := a.mixerValue(mixHPF); v != "30 Hz" {
		t.Fatalf("high-pass %q", v)
	}
	a.changeMixer(mixHPF, -1, false)
	if v := a.mixerValue(mixHPF); v != "off" {
		t.Fatalf("high-pass back %q", v)
	}
	a.changeMixer(mixReset, 1, true)
	if a.eng.Mixer() != engine.DefaultMixer {
		t.Fatalf("reset: %+v", a.eng.Mixer())
	}
}

// The keys that were Sonic Pi's song sections do nothing now: the page
// stays where it was, and nothing is typed into the code.
func TestOldSectionKeysDoNothing(t *testing.T) {
	for _, r := range []rune{'j', 'J', '}', '{', 'g', 'h'} {
		a := testApp()
		text := a.ed.Text()
		a.handleKey(key{kind: kRune, r: r, alt: true})
		if a.page != pagePlay || a.ed.Text() != text || a.prompt != nil {
			t.Errorf("Alt+%c: page %v, prompt %v, code changed %v", r, a.page, a.prompt != nil, a.ed.Text() != text)
		}
	}
}

// With no song playing, the section keys say how to make one.
func TestSectionKeysWithoutASong(t *testing.T) {
	a := testApp()
	for _, r := range "jJ}{gh" {
		a.status = ""
		a.handleKey(key{kind: kRune, r: r, alt: true})
		if !strings.Contains(a.status, "// section NAME 8 bars") {
			t.Errorf("Alt+%c: %q", r, a.status)
		}
	}
}
