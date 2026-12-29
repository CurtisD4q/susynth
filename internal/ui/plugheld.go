package ui

import (
	"maps"
	"strings"
)

// The plug-ins that are not to be let go though the code no longer names
// them (plughost's Use): one whose controls are shown, in a window of its
// own or here, and one that was changed by hand since the set was saved,
// since the change is nowhere else.

// touchPlug says that plug-in name's sound was changed by hand.
func (a *App) touchPlug(name string) {
	a.plugTouched, a.dirty = true, true
	if a.plugByHand == nil {
		a.plugByHand = map[string]bool{}
	}
	a.plugByHand[strings.ToLower(name)] = true
	a.holdPlugs()
}

// plugsUntouched says that the plug-ins sound as the set and its state
// have them: it was saved, or opened.
func (a *App) plugsUntouched() {
	a.plugTouched, a.plugByHand = false, nil
	a.holdPlugs()
}

// holdPlugs notes which plug-ins are held now. It is run each frame, on the
// drawing goroutine; plugIsHeld is asked on others.
func (a *App) holdPlugs() {
	held := maps.Clone(a.plugByHand)
	hold := func(name string) {
		if name == "" {
			return
		}
		if held == nil {
			held = map[string]bool{}
		}
		held[strings.ToLower(name)] = true
	}
	if a.page == pagePlugins {
		hold(a.ps.plug)
	}
	if a.side == sidePlugins {
		hold(a.sideps.plug)
	}
	if a.views != nil {
		a.views.mu.Lock()
		for _, v := range a.views.viewers {
			if v.plug != nil && !v.closed.Load() {
				hold(v.plug.ps.plug)
			}
		}
		a.views.mu.Unlock()
	}
	if was := a.plugHeld.Load(); was == nil || !maps.Equal(*was, held) {
		a.plugHeld.Store(&held)
	}
}

// plugIsHeld reports whether a plug-in is not to be let go.
func (a *App) plugIsHeld(name string) bool {
	held := a.plugHeld.Load()
	return held != nil && (*held)[strings.ToLower(strings.TrimSpace(name))]
}
