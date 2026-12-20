package ui

import (
	txt "github.com/CurtisD4q/min-base/text"
	"strconv"

	mint "github.com/CurtisD4q/min-kit"
	"github.com/susynth/susynth-glicol/internal/glicol"
)

// The MIDI page (Alt+m, then MIDI) and the MIDI window (Alt+v).
//
// Beside the code a MIDI device has a third of the screen, so it is one
// device at a time. With a page or a window to itself it is all three at
// once, each as in its own window: the keyboard, the pads and the faders
// side by side. Every key of the device works there as it does beside
// the code, but m, which opens the pages as on every page.
//
// The page has the MIDI settings beside the device, the ones Settings
// has (the output, clock, the input, what is learnt) and which chain the
// keys play. Tab goes to them and back.

// midiSettings are the Settings rows the MIDI page shows too.
var midiSettings = []int{setMidiDev, setMidiClock, setMidiIn, setMidiLearn}

// drawDeviceFull draws the three devices side by side, where there is
// room for each; in less, the small device that has all three.
func (a *App) drawDeviceFull(f *frame, w, h int) {
	a.vdInit()
	const need = 34 // what the widest of them (the pads, the faders) wants at its least
	was := a.vd.view
	defer func() { a.vd.view = was }()
	if w < 3*need {
		a.vd.view = vdAll
		a.drawDeviceAll(f, w, h)
		return
	}
	if a.vd.help {
		a.vd.view = vdAll
		a.vdHeader(f, w)
		a.drawHelp(f, w, h, vdTop)
		return
	}
	cw := w / 3
	a.vd.shared = true
	for i, d := range []struct {
		view vdView
		draw func(*frame, int, int)
	}{{vdKeyboard, a.drawKeyboard}, {vdPadGrid, a.drawPadGrid}, {vdFaderBank, a.drawFaderBank}} {
		a.vd.view = d.view
		sub := newFrame(cw, f.h, a.th.Base)
		a.shifted(i*cw, 0, func() { d.draw(sub, cw-2, h-3) })
		f.blit(sub, i*cw)
	}
	a.vd.shared = false
	// what is true of all three is said once, across them: the header
	// above, the takes and the keys below
	a.vd.view = vdAll
	f.fill(0, 0, w, vdTop, a.th.Base)
	a.vdHeader(f, w)
	a.vdRule(f, h-3, w, "")
	a.drawTakes(f, h-2, w, a.heard().set)
	f.text(0, h-1, " ? keys · z x octave · c v velocity · b n length · m plays · r record · , . takes · Enter what it does", style{fg: a.th.Muted.fg, bg: a.th.Base.bg, dim: true}, w)
}

// withDeviceKeys draws with the device's cursor shown: a page or a window
// of its own always has the keys.
func (a *App) withDeviceKeys(draw func()) {
	was := a.tp.focus
	a.tp.focus = true
	defer func() { a.tp.focus = was }()
	draw()
}

// midiScreen is the MIDI page: the device, and the MIDI settings beside
// it.
func (a *App) midiScreen(s *mint.Screen) {
	s.TopTitle = "MIDI device"
	s.TopInfo = func() string { return a.deviceLine() + " · Tab: settings" }
	s.TopWidth = 0.74
	s.Draw = a.clickable("page", a.paneDraw(func(f *frame, w, h int) (int, int) {
		a.withDeviceKeys(func() { a.drawDeviceFull(f, w, h) })
		return -1, -1
	}))
	rows := []mint.Row{mint.Picker(mint.PickerOpts{
		ID:    "midi:plays",
		Label: "Keys play",
		Get: func() string {
			if set := a.heardSet(); len(set.MidiPlays) > 0 {
				return a.vdPlays(set)
			}
			return "nothing yet"
		},
		Step: func(int) { // Enter, or ←→: which chain
			set := glicol.Parse(a.ed.Text())
			was := ""
			if plays := a.heardSet().MidiPlays; len(plays) > 0 {
				was = plays[0].Chain
			}
			a.askPlays(set, was)
		},
	})}
	for _, i := range midiSettings {
		rows = append(rows, mint.Picker(mint.PickerOpts{
			ID:    "midi:set:" + strconv.Itoa(i),
			Label: settingRows[i].label,
			Get:   func() string { return a.settingValue(i) },
			Step: func(d int) {
				// as on Settings: ←→ change it, Enter (d is 0) edits it
				if d == 0 {
					a.changeSetting(i, 1, true)
					return
				}
				a.changeSetting(i, d, false)
			},
		}))
	}
	rows = append(rows, mint.Picker(mint.PickerOpts{
		ID:    "midi:keep",
		Label: "Keep global",
		Get: func() string {
			n := 0
			for _, m := range a.heardMaps() {
				if lineTarget(m) != "" {
					n++
				}
			}
			if n == 0 {
				return "none"
			}
			return txt.Count(n, "knob")
		},
		Step: func(int) { a.keepLearnt() },
	}), mint.Spacer(),
		mint.Note("←→ change · Enter edits"),
		mint.Note("Tab: back to the device"),
		mint.Note("The rest are on Settings."))
	s.Panes = []*mint.Pane{{
		Title: "MIDI settings", Beside: true, Width: 1 - s.TopWidth, MinWidth: 24,
		Sections: []mint.Section{{Rows: rows}},
		Info:     func() string { return "Tab comes here" },
	}}
}

// midiPageOwn reports whether key k on the MIDI page is the device's:
// every key but m while the device has the keys, and not Tab, which Mint
// takes between the device and the settings.
func (a *App) midiPageOwn(k key) bool {
	if k.kind == kRune && k.r == 'm' && !k.alt {
		return false
	}
	return a.scr == nil || a.scr.Focused() == 0
}
