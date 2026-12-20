package ui

import (
	"fmt"
)

// The MIDI devices: a window for each kind.
//
// Alt+K lists them: a keyboard, pads, faders, or all three together as
// one small device. Each is the same device shown its own way, with room
// for it: the keys as a piano, the pads as a grid, the faders standing
// up. Whichever is shown, every key of the device still works (the
// letters play, 1-8 hit the pads, ↑↓ move the fader chosen), so a window
// is what is looked at, not what can be played.

// vdView is which of the MIDI devices is shown.
type vdView int

const (
	vdAll vdView = iota // the three together, small
	vdKeyboard
	vdPadGrid
	vdFaderBank
)

// vdViews are the devices in the order Alt+K lists them.
var vdViews = []struct {
	view  vdView
	title string
	does  string
}{
	{vdKeyboard, "Keyboard", "the letters as a piano"},
	{vdPadGrid, "Pads", "eight pads: sections, holds, mutes"},
	{vdFaderBank, "Faders", "eight faders: levels, filters, numbers in the code"},
	{vdAll, "All together", "keys, pads and faders in one small device"},
}

// vdTitle is the name of the device shown.
func (a *App) vdTitle() string {
	for _, d := range vdViews {
		if d.view == a.vd.view {
			return d.title
		}
	}
	return "MIDI device"
}

// vdHeading is what heads the device's window: the small device is the
// MIDI device, the others are named.
func (a *App) vdHeading() string {
	if a.vd.view == vdAll {
		return "MIDI device"
	}
	return a.vdTitle()
}

// chooseDevice is Alt+K: the next key, a number, is the MIDI device to
// show beside the code. Alt+K again shows the one last shown.
func (a *App) chooseDevice() {
	a.awaiting, a.awaitBuf = "device", ""
	items := make([]keyChoice, 0, len(vdViews))
	plain := "MIDI device:"
	shown := a.side == sideDevice && !a.cfg.CodeOnly && a.page == pagePlay
	for i, d := range vdViews {
		items = append(items, keyChoice{key: fmt.Sprint(i + 1), label: d.title + " · " + d.does, now: shown && a.vd.view == d.view})
		plain += fmt.Sprintf(" %d %s ·", i+1, d.title)
	}
	a.openKeyMenu("MIDI devices", "its number shows it · K the last one · Esc cancels", items, plain+" Esc cancels")
}

// deviceMenuKey is the key after Alt+K.
func (a *App) deviceMenuKey(k key) {
	a.awaiting, a.awaitBuf = "", ""
	a.closeKeyMenu()
	switch {
	case k.kind == kRune && k.r >= '1' && int(k.r-'1') < len(vdViews):
		a.vdInit()
		a.vd.view = vdViews[k.r-'1'].view
		// the cursor goes to what the window shows: a pad on the pads, a
		// fader on the faders
		switch v := &a.vd; {
		case v.view == vdPadGrid && v.sel >= vdPads:
			v.sel -= vdPads
		case v.view == vdFaderBank && v.sel < vdPads:
			v.sel += vdPads
		}
		a.showDevice()
	case k.kind == kRune && (k.r == 'K' || k.r == 'k'):
		a.showDevice()
	case k.kind != kEsc:
		a.say("no MIDI device shown: Alt+K then 1 Keyboard · 2 Pads · 3 Faders · 4 All together", false)
	}
}
