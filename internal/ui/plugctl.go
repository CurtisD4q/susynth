package ui

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/susynth/susynth/internal/plughost"
	"github.com/susynth/susynth/internal/plugin"
)

// A plug-in's controls, as the Plug-ins page, the pane beside the code and
// a plug-in's own window show them: favourites first, each with a slider.
// ←→ move a slider a small step and Shift+←→ a big one, Enter asks for a
// value to type, f makes a control a favourite (kept with the set), i puts
// it in the set as plugin_set, and l learns a knob for it.

const (
	ctlStep    = 1.0 / 50 // ←→: a fiftieth of the control's range
	ctlBigStep = 1.0 / 10 // Shift+←→: a tenth
)

// controlsOf is plug-in plug's controls whose names have find in them,
// favourites first, each lot in the plug-in's own order.
func (a *App) controlsOf(plug, find string) []plugin.Param {
	if a.plugs == nil || plug == "" {
		return nil
	}
	want := strings.ToLower(find)
	var out []plugin.Param
	for _, p := range a.plugs.Params(plug) {
		if want == "" || strings.Contains(strings.ToLower(p.Name), want) {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return a.isFav(plug, out[i].Name) && !a.isFav(plug, out[j].Name) })
	return out
}

func (a *App) isFav(plug, control string) bool { return a.plugFavs[plug][control] }

// toggleFav makes a control a favourite, or not. Favourites are kept
// with the set, beside the plug-ins' sounds.
func (a *App) toggleFav(plug string, c plugin.Param) {
	if a.plugFavs == nil {
		a.plugFavs = map[string]map[string]bool{}
	}
	if a.plugFavs[plug] == nil {
		a.plugFavs[plug] = map[string]bool{}
	}
	if a.plugFavs[plug][c.Name] {
		delete(a.plugFavs[plug], c.Name)
		a.say(c.Name+" is no longer a favourite", false)
	} else {
		a.plugFavs[plug][c.Name] = true
		a.say("★ "+c.Name+" is a favourite: it stays at the top · save the set to keep it", false)
	}
	a.plugTouched, a.dirty = true, true
}

// followControl keeps the cursor on control c when favourites move it.
func (a *App) followControl(plug string, c plugin.Param) {
	for i, p := range a.controlsOf(plug, a.ps.find) {
		if p.ID == c.ID {
			if a.page == pagePlugins && a.ps.plug == plug && a.scr != nil {
				a.scr.MoveCursor(i - a.ps.sel) // Mint's cursor, on the page
			}
			a.ps.sel = i
			return
		}
	}
}

// favList is the favourites as they are saved: names, in order.
func (a *App) favList() map[string][]string {
	out := map[string][]string{}
	for plug, set := range a.plugFavs {
		for name := range set {
			out[plug] = append(out[plug], name)
		}
		sort.Strings(out[plug])
	}
	return out
}

func (a *App) setFavs(saved map[string][]string) {
	a.plugFavs = map[string]map[string]bool{}
	for plug, names := range saved {
		a.plugFavs[plug] = map[string]bool{}
		for _, n := range names {
			a.plugFavs[plug][n] = true
		}
	}
}

// controlValue is a control's value now, and whether the set has changed
// it from where the plug-in starts it.
func (a *App) controlValue(plug string, c plugin.Param) (float64, bool) {
	if v, ok := a.plugs.Values(plug)[c.ID]; ok {
		return v, true
	}
	return c.Default, false
}

// slider is a control's value as a bar w cells wide: ━ up to the knob ●,
// then ·.
func slider(v, lo, hi float64, w int) string {
	if w < 2 {
		return ""
	}
	at := 0
	if hi > lo {
		at = int(math.Round((v - lo) / (hi - lo) * float64(w-1)))
	}
	at = max(0, min(w-1, at))
	return strings.Repeat("━", at) + "●" + strings.Repeat("·", w-1-at)
}

// setControl sets a control now. It is not code: the plug-in's sound is
// kept with the set when the set is saved.
func (a *App) setControl(plug string, c plugin.Param, v float64) {
	if a.plugs.Status(plug) != plugin.Ready {
		a.say(plug+" is not ready yet", false)
		return
	}
	v = math.Max(c.Min, math.Min(c.Max, v))
	// 0.42, not 0.42000000000000004 after a step
	v, _ = strconv.ParseFloat(strconv.FormatFloat(v, 'g', 10, 64), 64)
	a.setPlug(plug, c.Name, v)
	a.ps.ctl = nil
	a.plugTouched, a.dirty = true, true
	a.say(fmt.Sprintf("%s: %s is %s — save the set to keep it", plug, c.Name, num(v)), false)
}

// stepControl moves a control by part of its range.
func (a *App) stepControl(plug string, c plugin.Param, part float64) {
	v, _ := a.controlValue(plug, c)
	a.setControl(plug, c, v+part*(c.Max-c.Min))
}

// plugAsk is the control a typed value is for, while it is asked.
type plugAsk struct {
	plug string
	ctl  plugin.Param
}

// askControl asks for a value to type for a control.
func (a *App) askControl(plug string, c plugin.Param) {
	if a.plugs.Status(plug) != plugin.Ready {
		a.say(plug+" is not ready yet", false)
		return
	}
	v, _ := a.controlValue(plug, c)
	a.asking = &plugAsk{plug, c}
	a.startPrompt("plugval", fmt.Sprintf("%s (%s to %s): ", c.Name, num(c.Min), num(c.Max)), num(v))
}

// typedControl is the answer to askControl.
func (a *App) typedControl(s string) {
	ask := a.asking
	a.asking = nil
	if ask == nil || s == "" {
		return
	}
	v, ok := parseControl(s, ask.ctl)
	if !ok {
		a.say(fmt.Sprintf("%q is not a number from %s to %s", s, num(ask.ctl.Min), num(ask.ctl.Max)), true)
		return
	}
	a.setControl(ask.plug, ask.ctl, v)
}

// parseControl reads a typed value: a number, or a percentage of the
// control's range ("50%").
func parseControl(s string, c plugin.Param) (float64, bool) {
	s = strings.TrimSpace(s)
	if p, ok := strings.CutSuffix(s, "%"); ok {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return 0, false
		}
		return c.Min + f/100*(c.Max-c.Min), true
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

// controlKey is a key on control c of plug, wherever it is shown. It
// reports whether the key was one of a control's.
func (a *App) controlKey(plug string, c plugin.Param, k key) bool {
	if k.alt {
		return false
	}
	isRune := func(rs ...rune) bool {
		for _, r := range rs {
			if k.kind == kRune && k.r == r {
				return true
			}
		}
		return false
	}
	step := ctlStep
	if k.shift {
		step = ctlBigStep
	}
	switch {
	case k.kind == kRight, isRune('+', '='):
		a.stepControl(plug, c, step)
	case k.kind == kLeft, isRune('-', '_'):
		a.stepControl(plug, c, -step)
	case isRune('f'):
		a.toggleFav(plug, c)
		a.followControl(plug, c)
	case isRune('i'):
		a.insertControlOf(plug, c)
	case isRune('l'):
		a.learn("plugin:" + plug + "\x1f" + c.Name)
	case isRune('L'):
		a.forget("plugin:" + plug + "\x1f" + c.Name)
	default:
		return false
	}
	return true
}

// insertControlOf puts a plugin_set line for a control at the end of the
// set.
func (a *App) insertControlOf(plug string, c plugin.Param) {
	v, _ := a.controlValue(plug, c)
	a.insertExample(soundItem{example: fmt.Sprintf("plugin_set %q, %q, %s   # from %s to %s", plug, c.Name, num(v), num(c.Min), num(c.Max))})
}

// plugStatus is how a plug-in in the set is doing, in plain words. Late
// blocks and crashes are only told of when there have been some.
func plugStatus(p plughost.PlugView) string {
	var s string
	switch p.State {
	case "ready":
		s = "ready"
	case "loading":
		s = "loading…"
	case "restarting":
		s = "crashed, starting again…"
	case "stand-in":
		return "couldn't load: :prophet plays instead"
	default:
		s = p.State
	}
	switch {
	case p.Crashes == 1:
		s += " · crashed once"
	case p.Crashes > 1:
		s += fmt.Sprintf(" · crashed %d times", p.Crashes)
	}
	if p.Late > 0 {
		s += " · " + lateWords(p.Late)
	}
	return s
}

// lateWords says how often a plug-in was too slow to be heard.
func lateWords(n int64) string {
	if n == 1 {
		return "a gap once"
	}
	return fmt.Sprintf("gaps %d times", n)
}

// kindWord is "Instrument" or "Effect".
func kindWord(k plugin.Kind) string {
	if k == plugin.Effect {
		return "Effect"
	}
	return "Instrument"
}
