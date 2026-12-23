package ui

import (
	"github.com/susynth/susynth-glicol/internal/soundfile"
	"slices"
	"strings"
	"testing"

	"github.com/susynth/susynth-glicol/internal/audio"
	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
)

// Alt+K shows the virtual MIDI device, and its keys write the set's
// // midi lines: what the letters play, what a pad does, what a fader moves.
func TestAltKTheMidiDeviceWritesTheMidiLines(t *testing.T) {
	a := testApp()
	a.ed = newEditor("// section a 4 bars: all\n// section b 4 bars: all\n\nlead: seq 60 >> sawsynth 0.01 0.1\nbass: seq 36 >> sawsynth 0.01 0.1\n")
	a.lineSnap = a.ed.Lines()
	a.ed.row = 3
	a.handleKey(key{kind: kRune, r: 'K', alt: true})
	a.handleKey(rk('4')) // all together: the small device
	if a.side != sideDevice || !a.tp.focus {
		t.Fatalf("the pane: %v %v", a.side, a.tp.focus)
	}
	got := paneText(a, 60, 27)
	for _, want := range []string{"MIDI DEVICE · keys play nothing yet (m)", "OCT 4 ", "VEL 100 ", "LEN 0.5 ", "○ keys", "a ▏s ▏d ▏f ▏g ▏h ▏j ▏k ▏l ▏;", "w  e", "▀▀", "C4", "C5", "PADS", "FADERS", " 1 ━━━━━━━━━█── 100  —", "takes m says which chain the keys play", "? keys"} {
		if !strings.Contains(got, want) {
			t.Fatalf("no %q in\n%s", want, got)
		}
	}
	has := func(what, line string) {
		t.Helper()
		if !strings.Contains(a.ed.Text(), line+"\n") {
			t.Fatalf("%s: no line %q in\n%s\n(said %q)", what, line, a.ed.Text(), lastSaid(a))
		}
	}
	// a key before anything plays it
	hit(a, 'a')
	if !said(a, "C4 plays nothing yet") {
		t.Errorf("a key with no chain: %q", lastSaid(a))
	}
	// m: the keys play the cursor's chain, offered
	hit(a, 'm')
	if a.prompt == nil || string(a.prompt.buf) != "lead" {
		t.Fatalf("the chain offered: %+v", a.prompt)
	}
	typeIn(a, "lead")
	has("the keys play", "// midi notes play lead\nlead: seq 60 >> sawsynth 0.01 0.1")
	hit(a, 'm')
	typeIn(a, "bass")
	has("the keys play another", "// midi notes play bass\nbass: seq 36 >> sawsynth 0.01 0.1")
	if strings.Contains(a.ed.Text(), "play lead") {
		t.Error("lead still plays the keys")
	}
	hit(a, 'm')
	typeIn(a, "nothing here")
	if !said(a, "no chain called") {
		t.Errorf("a chain that is not there: %q", lastSaid(a))
	}
	hit(a, 'w')
	if !said(a, "C#4: the set is not playing") {
		t.Errorf("a key while nothing runs: %q", lastSaid(a))
	}
	// octave, velocity, length
	hit(a, 'x', 'x', 'x', 'x', 'x', 'x', 'v', 'v', 'v', 'c', 'n', 'n', 'n', 'n', 'b')
	if a.vd.octave != 8 || a.vd.velocity != 117 || vdLengths[a.vd.length] != 2 {
		t.Errorf("octave %d, velocity %d, length %v", a.vd.octave, a.vd.velocity, vdLengths[a.vd.length])
	}
	hit(a, ';') // the top key of the top octave
	if !said(a, "E9") {
		t.Errorf("the top key: %q", lastSaid(a))
	}
	hit(a, 'z', 'z', 'z', 'z')
	// pad 2: Enter says what it does
	hit(a, '2')
	if a.vd.sel != 1 || !said(a, "pad 2 does nothing yet") {
		t.Fatalf("pad 2: sel %d, %q", a.vd.sel, lastSaid(a))
	}
	hit(a, kEnter)
	typeIn(a, "section b")
	has("a pad", "// midi note 37 section b")
	if pane := paneText(a, 60, 27); !strings.Contains(pane, "section b") || !strings.Contains(pane, "set") {
		t.Errorf("the pad does not say what it does:\n%s", paneText(a, 60, 27))
	}
	hit(a, kEnter)
	typeIn(a, "section z")
	if !said(a, "no section called z") {
		t.Errorf("a section that is not there: %q", lastSaid(a))
	}
	// fader 1: Enter says what it moves, and moving it says so
	for a.vd.sel < vdPads {
		hit(a, kRight)
	}
	hit(a, kEnter)
	typeIn(a, "level lead")
	has("a fader", "// midi cc 20 level lead")
	hit(a, kDown, kDown, kPgDn)
	if a.vd.faders[0] != 76 || !said(a, "fader 1 at 76 · level lead") {
		t.Errorf("fader 1: %d, %q", a.vd.faders[0], lastSaid(a))
	}
	hit(a, kRight, kUp)
	if a.vd.faders[1] != 104 || !said(a, "moves nothing yet") {
		t.Errorf("fader 2: %d, %q", a.vd.faders[1], lastSaid(a))
	}
	hit(a, kLeft, kEnter)
	typeIn(a, "nothing")
	if strings.Contains(a.ed.Text(), "cc 20") {
		t.Errorf("the fader still moves something:\n%s", a.ed.Text())
	}
	if ms := glicol.Mistakes(a.ed.Text()); len(ms) != 0 {
		t.Errorf("mistakes: %+v", ms)
	}
	hit(a, kEsc)
	if a.tp.focus {
		t.Error("Esc did not give the keys back")
	}
}

// A fader of the device is learnt as a controller's is: l on a strip, then
// the fader moved, and from then on it moves the strip.
func TestAFaderOfTheDeviceIsLearnt(t *testing.T) {
	a := testApp()
	a.learn("track:drums")
	if a.learning != "track:drums" {
		t.Fatalf("not learning with no controller plugged in: %q", lastSaid(a))
	}
	a.handleKey(key{kind: kRune, r: 'K', alt: true})
	a.handleKey(rk('4')) // all together: the small device
	// no MIDI input is open, as when the program starts: the device's own fader is learnt all the same
	hit(a, kRight, kRight, kUp)
	if a.learning != "" || a.vdLearnt(a.vd.sel-vdPads) != "drums' level" && a.vdLearnt(a.vd.sel-vdPads) == "" {
		t.Fatalf("not learnt: %q, %q", a.learning, lastSaid(a))
	}
	if !said(a, "(fader 3, MIDI device) now moves drums's fader") {
		t.Errorf("learning should say what the fader was tied to, not where the fader is: %q", lastSaid(a))
	}
	if !strings.Contains(paneText(a, 60, 27), "(learnt)") {
		t.Errorf("the fader does not say what it learnt:\n%s", paneText(a, 60, 27))
	}
}

type quickSink struct{ audio.Sink }

func (quickSink) Name() string { return "lowlatency" }

// The device says how late a key is heard; goes to the output with the
// least delay, with a small buffer of its choosing; takes the buffer up
// when the sound drops out twice; and / says what it knows of the delay.
func TestTheDeviceKeepsTheDelayLeast(t *testing.T) {
	oldQ, oldS, oldB := quickest, serverQuantum, audio.LowLatencyBuffer()
	t.Cleanup(func() { quickest, serverQuantum = oldQ, oldS; audio.SetLowLatencyBuffer(oldB) })
	serverQuantum = func() (audio.Quantum, bool) { return audio.Quantum{Frames: 1024, Rate: 48000}, true }
	quickest = func() (string, bool) { return "lowlatency", false }
	a := testApp()
	a.handleKey(key{kind: kRune, r: 'K', alt: true})
	a.handleKey(rk('4')) // all together: the small device
	if !said(a, "a key is heard about 100 ms on, and the sound server's chunk of 21 ms after that: this computer has no quicker output") {
		t.Errorf("with no quick output: %q", lastSaid(a))
	}
	hit(a, '/')
	if !said(a, "the click is heard about 100 ms after the key") || !said(a, "pw-metadata -n settings 0 clock.force-quantum 128 makes them 3 ms") || !said(a, "q goes to the quick output") {
		t.Errorf("/: %q", lastSaid(a))
	}
	// q: an output that opens here, and is not the quick one
	quickest = func() (string, bool) { return "none", true }
	hit(a, 'q')
	if a.cfg.Sink != "none" || a.cfg.LowBuffer != vdFirstBuffer || !a.vd.auto || !said(a, "the quick output would not open") {
		t.Errorf("q: output %q, buffer %d, auto %v, %q", a.cfg.Sink, a.cfg.LowBuffer, a.vd.auto, lastSaid(a))
	}
	// on the quick output: one dropout is let be, a second takes the buffer up
	a.sink = quickSink{a.sink}
	a.eng.SetLowLatency(true)
	a.deviceDropped(engine.DropOutput)
	if a.cfg.LowBuffer != 10 {
		t.Fatalf("one dropout changed the buffer to %d", a.cfg.LowBuffer)
	}
	a.deviceDropped(engine.DropBusy) // too much to play: a buffer does not mend that
	a.deviceDropped(engine.DropOutput)
	if a.cfg.LowBuffer != 15 || !said(a, "dropped out with a buffer of 10 ms: it is 15 ms now") {
		t.Fatalf("two dropouts: buffer %d, %q", a.cfg.LowBuffer, lastSaid(a))
	}
	// q on the quick output takes it down a step, to the smallest and no further
	for _, want := range []int{10, 5, 3, 3} {
		a.sink = quickSink{a.sink}
		hit(a, 'q')
		if a.cfg.LowBuffer != want {
			t.Fatalf("q: buffer %d, want %d (%q)", a.cfg.LowBuffer, want, lastSaid(a))
		}
	}
	if !said(a, "the buffer is the smallest there is") {
		t.Errorf("at the smallest: %q", lastSaid(a))
	}
	// a buffer set in Settings is the person's: dropouts leave it
	a.vd.auto = false
	a.sink = quickSink{a.sink}
	a.deviceDropped(engine.DropOutput)
	a.deviceDropped(engine.DropOutput)
	if a.cfg.LowBuffer != 3 {
		t.Errorf("a buffer the person set was changed to %d", a.cfg.LowBuffer)
	}
}

// What is played while r records is written, at Space, as a take the
// chain plays; a second take is kept beside the first; , and . go between
// them and the notes the chain had.
func TestTheDeviceRecordsWhatIsPlayedAsATake(t *testing.T) {
	a := testApp()
	a.ed = newEditor("// bpm 120\n// midi notes play lead\nlead: seq 60 _ 62 _ >> sawsynth 0.01 0.2 >> mul 0.3\n")
	a.lineSnap = a.ed.Lines()
	a.handleKey(key{kind: kRune, r: 'K', alt: true})
	a.handleKey(rk('4')) // all together: the small device
	beat := 0.0
	a.vdBeat = func() float64 { return beat }
	hit(a, 'r')
	if a.vd.rec || !said(a, "Alt+Enter runs it, then r records") {
		t.Fatalf("recording with nothing playing: %q", lastSaid(a))
	}
	hit(a, ' ')
	if !said(a, "nothing is being recorded") {
		t.Errorf("Space with no take: %q", lastSaid(a))
	}
	// a take from the bar that began on beat 8: four notes over a bar and a half
	a.vd.rec, a.vd.recFrom = true, 8
	for _, n := range []struct {
		beat float64
		note int
	}{{8.02, 60}, {9.01, 64}, {10.49, 67}, {12.98, 72}} {
		beat = n.beat
		a.recNote(n.note, 90)
	}
	if !strings.Contains(paneText(a, 70, 6), "● REC bar 2 · 4 notes · keys play lead") {
		t.Errorf("the pane while recording:\n%s", paneText(a, 70, 6))
	}
	beat = 13.9
	hit(a, ' ')
	text := a.ed.Text()
	notes := "speed 0.5 >> seq 60 _ _ _ 64 _ _ _ _ _ 67 _ _ _ _ _ _ _ _ _ 72 _ _ _ _ _ _ _ _ _ _ _"
	want := "// lead take 0: seq 60 _ 62 _\n// lead take 1: " + notes + "\n// lead take 1 vel 90 90 90 90\n// lead vel 90 90 90 90\nlead: " + notes + " >> sawsynth 0.01 0.2 >> mul 0.3\n"
	if a.vd.rec || !strings.Contains(text, want) || !said(a, "take 1: 2 bars, 4 notes on sixteenths, is what lead plays") {
		t.Fatalf("the take:\n%s\n(said %q)", text, lastSaid(a))
	}
	if ms := glicol.Mistakes(text); len(ms) != 0 {
		t.Errorf("mistakes: %+v", ms)
	}
	// a second: one bar, two notes on one step
	a.vd.rec, a.vd.recFrom, beat = true, 16, 16.1
	a.recNote(48, 100)
	a.recNote(50, 110)
	beat = 17
	hit(a, 'r') // r again stops, as Space does
	if text := a.ed.Text(); !strings.Contains(text, "// lead take 2 vel 100\n") || !strings.Contains(text, "// lead vel 100\n") ||
		!strings.Contains(text, "\nlead: seq 48 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ >> sawsynth 0.01 0.2 >> add ~leadv2 >> mul 0.3\n~leadv2: seq 50 _ _ _ _ _ _ _ _ _ _ _ _ _ _ _ >> sawsynth 0.01 0.2\n") ||
		!said(a, "take 2: 1 bar, 2 notes on sixteenths") || !said(a, "its chords are in 1 ~chain") || len(glicol.Mistakes(text)) != 0 {
		t.Fatalf("the second take:\n%s\n(said %q)", a.ed.Text(), lastSaid(a))
	}
	// between the takes
	hit(a, ',')
	if !strings.Contains(a.ed.Text(), "\nlead: "+notes+" >> sawsynth") || !strings.Contains(a.ed.Text(), "// lead vel 90 90 90 90\n") || !said(a, "lead plays take 1 (2 of 3)") {
		t.Errorf(",: %q", lastSaid(a))
	}
	hit(a, ',')
	if !strings.Contains(a.ed.Text(), "\nlead: seq 60 _ 62 _ >> sawsynth 0.01 0.2 >> mul 0.3\n") || strings.Contains(a.ed.Text(), "// lead vel") || strings.Contains(a.ed.Text(), "~leadv") || !said(a, "the notes it had before the takes (1 of 3)") {
		t.Errorf(", again: %q", lastSaid(a))
	}
	hit(a, ',')
	if !strings.Contains(a.ed.Text(), "\nlead: seq 48 _ _ _") || !strings.Contains(a.ed.Text(), ">> add ~leadv2 >> mul 0.3\n~leadv2: seq 50 _ ") {
		t.Errorf("round to the last, and its chord:\n%s", a.ed.Text())
	}
	hit(a, '.')
	if !strings.Contains(a.ed.Text(), "\nlead: seq 60 _ 62 _ >> sawsynth") {
		t.Errorf(". round to the first:\n%s", a.ed.Text())
	}
	// a take with no notes writes nothing; one that runs to eight bars ends itself
	before := a.ed.Text()
	a.vd.rec, a.vd.recFrom, beat = true, 32, 33
	hit(a, ' ')
	if a.ed.Text() != before || !said(a, "the take has no notes") {
		t.Errorf("an empty take: %q", lastSaid(a))
	}
	a.vd.rec, a.vd.recFrom, beat = true, 32, 33
	a.recNote(60, 100)
	beat = 32 + 32
	a.recNote(62, 100)
	if a.vd.rec || !strings.Contains(a.ed.Text(), "// lead take 3: speed 0.125 >> seq") {
		t.Errorf("a take of eight bars did not end itself:\n%s", a.ed.Text())
	}
	a.ed.Undo()
	if strings.Contains(a.ed.Text(), "take 3") {
		t.Error("one undo does not take the take back")
	}
}

// Alt+K lists the MIDI devices; a number shows that one's window, and K
// again the one last shown. Whichever is shown, every key still plays.
func TestAltKChoosesAMidiDevice(t *testing.T) {
	a := testApp()
	a.ed = newEditor("// midi notes play lead\nlead: seq 60 >> sawsynth 0.01 0.1\n")
	altK := key{kind: kRune, r: 'K', alt: true}
	for i, want := range []vdView{vdKeyboard, vdPadGrid, vdFaderBank, vdAll} {
		a.handleKey(altK)
		if a.awaiting != "device" {
			t.Fatalf("Alt+K asks %q", a.awaiting)
		}
		a.handleKey(rk(rune('1' + i)))
		if a.vd.view != want || a.side != sideDevice || !a.tp.focus || a.awaiting != "" {
			t.Fatalf("%d: view %d, side %d, focus %v, awaiting %q", i+1, a.vd.view, a.side, a.tp.focus, a.awaiting)
		}
		grid := strings.Join(a.drawText(120, 34), "\n")
		if name := map[bool]string{true: "midi device", false: strings.ToLower(vdViews[i].title)}[want == vdAll]; !strings.Contains(strings.ToLower(grid), name) {
			t.Errorf("%s is not named on its window:\n%s", vdViews[i].title, grid)
		}
		a.handleKey(rk('d')) // a letter plays in every window
		if a.vd.lastKey != 'd' {
			t.Errorf("%s: d played %q", vdViews[i].title, a.vd.lastKey)
		}
	}
	a.vd.view = vdPadGrid
	a.side = sideTracks
	a.handleKey(altK)
	a.handleKey(altK) // again: the one last shown
	if a.side != sideDevice || a.vd.view != vdPadGrid {
		t.Fatalf("Alt+K twice: side %d view %d", a.side, a.vd.view)
	}
	a.handleKey(altK)
	a.handleKey(key{kind: kEsc})
	if a.awaiting != "" {
		t.Fatal("Esc left the question open")
	}
}

// Each device's window takes the mouse: a piano key plays, a pad in the
// grid is hit, a standing fader is set where it is clicked.
func TestTheDeviceWindowsTakeClicks(t *testing.T) {
	a := mouseApp(t, "lead: saw 55 >> mul 0.3\n")
	a.vd.view = vdKeyboard
	a.showDevice()
	row, col := pianoKey(t, a, mouseW, mouseH, 'a')
	mpress(a, 0, row, col)
	if a.vd.lastKey != 'a' {
		t.Fatalf("a click on the first white key played %q", a.vd.lastKey)
	}
	a.vd.view = vdPadGrid
	row, col = screenAt(t, a, " 3 ")
	a.vd.sel = 0
	mpress(a, 0, row, col)
	if a.vd.sel != 2 {
		t.Fatalf("a click on pad 3 chose %d", a.vd.sel+1)
	}
	a.vd.view = vdFaderBank
	row, col = 0, 0
	for r, line := range a.drawText(mouseW, mouseH) { // the caps, each with its value: fader 1's is the first, at 100
		if strings.Count(line, "100") >= 3 && r > 3 {
			row, col = r+1, len([]rune(line[:strings.Index(line, "100")]))+2
			break
		}
	}
	if row == 0 {
		t.Fatalf("no faders standing:\n%s", strings.Join(a.drawText(mouseW, mouseH), "\n"))
	}
	mpress(a, 0, row+3, col)
	release(a, row+3, col)
	if got := a.vd.faders[0]; got >= 100 || got < 40 {
		t.Fatalf("a click three rows under the knob set fader 1 to %d", got)
	}
}

// Alt+v and Alt+r take the same keys as before; with a screen up they list
// their choices in a pop-up, and not along the bottom row.
func TestChoicesAreAPopUp(t *testing.T) {
	a := mouseApp(t, "lead: saw 55\n")
	a.drawText(mouseW, mouseH) // a screen is up
	a.handleKey(key{kind: kRune, r: 'r', alt: true})
	if !a.menu.on || a.scr.Floating() == nil {
		t.Fatal("Alt+r opened no pop-up")
	}
	if !a.menuMoves(key{kind: kDown}) || a.menuMoves(rk('3')) {
		t.Error("↓ is Mint's on an open menu, and 3 is not")
	}
	a.handleKey(rk('3'))
	if a.side != sideTools[2].side || a.menu.on || a.scr.Floating() != nil {
		t.Fatalf("3 after Alt+r: side %d, menu %v", a.side, a.menu.on)
	}
	a.handleKey(key{kind: kRune, r: 'v', alt: true})
	if !a.menu.on {
		t.Fatal("Alt+v opened no pop-up")
	}
	a.handleKey(key{kind: kEsc})
	if a.menu.on || a.awaiting != "" {
		t.Fatal("Esc left the pop-up open")
	}
}

// The questions with known answers are menus: a number chooses, anything
// else lets the question go, and "type it" asks along the bottom row.
func TestKnownAnswersAreMenus(t *testing.T) {
	a := mouseApp(t, "// section intro 4 bars: lead\n// section verse 4 bars: lead\n// midi notes play lead\nlead: seq 60 >> sawsynth 0.01 0.1\nbass: seq 40 >> sawsynth 0.01 0.1\n")
	a.drawText(mouseW, mouseH) // a screen is up
	a.vdInit()
	set := glicol.Parse(a.ed.Text())

	a.askPlays(&set.Set, "lead")
	if a.awaiting != "pick" || !a.menu.on || a.scr.Floating() == nil {
		t.Fatalf("no menu: awaiting %q", a.awaiting)
	}
	var labels []string
	for _, it := range a.menu.items {
		labels = append(labels, it.key+" "+it.label)
	}
	if got := strings.Join(labels, "|"); !strings.Contains(got, "1 lead") || !strings.Contains(got, "2 bass") || !strings.Contains(got, "0 nothing") || !strings.Contains(got, "t type it") {
		t.Fatalf("the menu offers %q", got)
	}
	a.handleKey(rk('2'))
	if a.menu.on || a.awaiting != "" || !strings.Contains(a.ed.Text(), "// midi notes play bass") {
		t.Fatalf("2 chose: menu %v\n%s", a.menu.on, a.ed.Text())
	}

	a.vd.sel = 0 // pad 1
	a.askMap(&glicol.Parse(a.ed.Text()).Set, -1, "")
	a.handleKey(rk('t'))
	if a.prompt == nil || a.prompt.kind != "vdmap" || a.menu.on {
		t.Fatalf("t did not ask along the row: %+v", a.prompt)
	}
	a.handleKey(key{kind: kEsc})

	a.askMap(&glicol.Parse(a.ed.Text()).Set, -1, "")
	a.handleKey(rk('x')) // not a key of it: the question goes
	if a.menu.on || a.awaiting != "" || a.prompt != nil {
		t.Fatal("a stray key left the menu up")
	}
}

// Alt+u lists the tracks playing; a track's number still mutes it.
func TestMuteListsTheTracks(t *testing.T) {
	a := testApp()
	busyDesk(a)
	a.drawText(mouseW, mouseH)
	a.handleKey(key{kind: kRune, r: 'u', alt: true})
	if !a.menu.on || len(a.menu.items) != len(a.eng.Snapshot().Tracks) {
		t.Fatalf("Alt+u lists %d of %d tracks", len(a.menu.items), len(a.eng.Snapshot().Tracks))
	}
	tr := a.eng.Snapshot().Tracks[0]
	a.chooseItem(a.menu.items[0]) // Enter or a click on its row
	a.pollKeyMenu()
	if a.menu.on || a.awaiting != "" {
		t.Fatalf("after choosing: menu %v awaiting %q", a.menu.on, a.awaiting)
	}
	for _, now := range a.eng.Snapshot().Tracks {
		if now.ID == tr.ID && now.Mute == tr.Mute {
			t.Fatalf("track %d was not muted", tr.ID)
		}
	}
}

// The MIDI page has the three devices side by side and the MIDI settings
// beside them; its keys are the device's, but m (the pages) and Tab.
func TestTheMidiPage(t *testing.T) {
	a := mouseApp(t, "// midi notes play lead\nlead: seq 60 >> sawsynth 0.01 0.1\n")
	a.gotoPage(pageMidi)
	grid := strings.Join(a.drawText(160, 45), "\n")
	for _, want := range []string{"▀▀", "C4", " 3 ", "OCT", "VEL", "LEN", "takes ", "midi settings", "Keys play", "MIDI output", "MIDI input", "MIDI clock"} {
		if !strings.Contains(grid, want) {
			t.Errorf("the page lacks %q:\n%s", want, grid)
		}
	}
	a.handleKey(rk('d'))
	if a.vd.lastKey != 'd' {
		t.Fatalf("d on the page played %q", a.vd.lastKey)
	}
	if !a.midiPageOwn(key{kind: kDown}) || a.midiPageOwn(rk('m')) {
		t.Error("↓ is the device's on its page, and m is the pages'")
	}
	// narrow: the small device, all of it
	small := strings.Join(a.drawText(80, 24), "\n")
	if !strings.Contains(small, "PADS") || !strings.Contains(small, "C4") {
		t.Errorf("at 80 columns:\n%s", small)
	}
	// a click on the piano plays, on the page as beside the code
	a.vd.lastKey = 0
	row, col := pianoKey(t, a, 160, 45, 'a')
	mpress(a, 0, row, col)
	if a.vd.lastKey != 'a' {
		t.Fatalf("a click on the first white key played %q", a.vd.lastKey)
	}
}

// Alt+v offers the MIDI device a window of its own, where its keys play.
func TestTheMidiDeviceHasAWindow(t *testing.T) {
	p, ok := viewPageNamed("midi")
	if !ok || p.title != "MIDI device" || viewPages[4] != p {
		t.Fatalf("the midi view: %+v %v", p, ok)
	}
	a := mouseApp(t, "lead: saw 55\n")
	v := &viewer{page: p}
	m := a.drawView(v, 150, 40)
	var b strings.Builder
	for _, c := range m.Cells {
		b.WriteRune(c.R)
	}
	if text := b.String(); !strings.Contains(text, "▀▀") || !strings.Contains(text, " 3 ") {
		t.Fatal("the window does not draw the devices")
	}
	a.tp.focus = false
	a.viewKeyPressed(v, rk('d'))
	if a.vd.lastKey != 'd' || a.tp.focus {
		t.Fatalf("d in the window: played %q, main focus %v", a.vd.lastKey, a.tp.focus)
	}
}

// A set asking to fetch from a host is never answered yes by one key: y
// lets the question go, Enter is No, and only choosing the Yes row allows
// the host. While another question is open it is asked along the row.
func TestFetchIsNotAllowedByAStrayKey(t *testing.T) {
	a := mouseApp(t, "lead: saw 55\n")
	a.drawText(mouseW, mouseH)
	host := "samples.example"
	allowed := func() bool { return slices.Contains(a.cfg.FetchHosts, host) }
	for _, k := range []key{rk('y'), rk('1'), rk('2'), {kind: kEsc}} {
		a.askHost = host
		a.askFetch(host)
		if !a.menu.on || a.awaiting != "pick" {
			t.Fatal("the question is not a menu")
		}
		a.handleKey(k)
		if allowed() || a.menu.on {
			t.Fatalf("key %+v: allowed %v, menu still up %v", k, allowed(), a.menu.on)
		}
	}
	a.askHost = host
	a.askFetch(host)
	if !a.menuMoves(key{kind: kEnter}) {
		t.Fatal("Enter is not Mint's on this menu")
	}
	a.chooseItem(a.menu.items[0]) // Enter where it opens: No
	if allowed() {
		t.Fatal("Enter on the first row allowed the host")
	}
	a.askHost = host
	a.askFetch(host)
	a.chooseItem(a.menu.items[1]) // ↓ Enter, or a click on Yes
	if !allowed() {
		t.Fatal("choosing Yes did not allow the host")
	}
	// another question is open: asked along the row, and that question stays
	a.cfg.FetchHosts = nil
	a.handleKey(key{kind: kRune, r: 'r', alt: true})
	a.askHost = host
	a.askFetch(host)
	if a.prompt == nil || a.prompt.kind != "fetch" {
		t.Fatalf("with a menu open it was not asked along the row: %+v", a.prompt)
	}
}

// Enter keeps what it meant for the track keys until the arrows move:
// Alt+k Enter stops the cursor's chain, and Enter ends a typed number.
func TestEnterOnATrackMenuMeansWhatItDid(t *testing.T) {
	a := testApp()
	busyDesk(a)
	a.drawText(mouseW, mouseH)
	enter := key{kind: kEnter}
	a.handleKey(key{kind: kRune, r: 'k', alt: true})
	if !a.menu.on || a.menuMoves(enter) {
		t.Fatal("Alt+k Enter is taken for the first row, not the cursor's chain")
	}
	if !a.menuMoves(key{kind: kDown}) || !a.menuMoves(enter) {
		t.Fatal("after ↓, Enter does not take the row")
	}
	a.handleKey(key{kind: kEsc})
	a.pollKeyMenu()
	a.handleKey(key{kind: kRune, r: 'u', alt: true})
	a.awaitBuf = "1" // a number being typed
	a.menuMoves(key{kind: kDown})
	if a.menuMoves(enter) {
		t.Fatal("Enter after a typed number is taken for a row")
	}
}

// The device reads the song's wiring from the sound file as well as the
// set: which chain the keys play, and what a pad or fader does. A take
// is still written into the set, which is where the music is.
func TestTheDeviceReadsTheSoundFile(t *testing.T) {
	a := testApp()
	a.ed = newEditor("// bpm 120\nlead: seq 60 _ 62 _ >> sawsynth 0.01 0.2 >> mul 0.3\ndrums: seq 60 >> bd 0.1\n")
	a.lineSnap = a.ed.Lines()
	sf, err := soundfile.Parse(strings.NewReader("midi notes play lead\nmidi note 36 toggles drums  # pad 1, MIDI device\nmidi cc 20 level drums\n"))
	if err != nil {
		t.Fatal(err)
	}
	a.sound = sf
	a.handleKey(key{kind: kRune, r: 'K', alt: true})
	a.handleKey(rk('4')) // all together: the small device
	if !strings.Contains(a.deviceLine(), "keys play lead") {
		t.Errorf("the device should say the keys play lead: %q", a.deviceLine())
	}
	pane := paneText(a, 70, 27)
	if !strings.Contains(pane, "toggles drums") || !strings.Contains(pane, "level drums") {
		t.Errorf("the pads and faders should say what the sound file has them do:\n%s", pane)
	}
	// a take is recorded on the sound file's chain, and written into the set
	beat := 8.0
	a.vdBeat = func() float64 { return beat }
	a.vd.rec, a.vd.recFrom = true, 8
	a.recNote(64, 90)
	beat = 11.9
	hit(a, ' ')
	if text := a.ed.Text(); !strings.Contains(text, "lead: seq 64") || strings.Contains(text, "midi notes play") {
		t.Errorf("the take should be lead's notes in the set, and the sound file's line stay there: %q\n%s", lastSaid(a), text)
	}
}
