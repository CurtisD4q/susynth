package ui

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/susynth/susynth-sonicpi/internal/plughost"
	"github.com/susynth/susynth-sonicpi/internal/plugin"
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
	a.plugGen++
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
	a.plugGen++
	a.plugFavs = map[string]map[string]bool{}
	for plug, names := range saved {
		a.plugFavs[plug] = map[string]bool{}
		for _, n := range names {
			a.plugFavs[plug][n] = true
		}
	}
}

// controlValue is a control's value now: what the set has set it to, else
// what a preset or the plug-in itself left it at.
func (a *App) controlValue(plug string, c plugin.Param) float64 {
	if v, ok := a.plugs.Values(plug)[c.ID]; ok {
		return v
	}
	if v, ok := a.plugs.Now(plug)[c.ID]; ok {
		return v
	}
	return c.Default
}

// The slider, as every page draws it: a line ━ up to the knob ●, then ·
// for the rest. Upright (the Mixer's faders on a wide screen) the line is
// ┃ below the knob and · above it.
const (
	sliderLine  = '━'
	sliderUp    = '┃'
	sliderKnob  = '●'
	sliderSpace = '·'
)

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
	return sliderAt(at, w)
}

// sliderAt is a slider w cells wide with its knob in cell at (0 is the
// left end), for scales that are not straight lines, such as the Mixer's
// decibels.
func sliderAt(at, w int) string {
	if w < 1 {
		return ""
	}
	at = max(0, min(w-1, at))
	return strings.Repeat(string(sliderLine), at) + string(sliderKnob) + strings.Repeat(string(sliderSpace), w-1-at)
}

// plugAsk is the control a typed value is for, while it is asked.
type plugAsk struct {
	plug string
	ctl  plugin.Param
}

// askControl asks for a value to type for a control, in the plug-in's
// own terms: Hz where it shows Hz.
func (a *App) askControl(plug string, c plugin.Param) {
	if a.plugs.Status(plug) != plugin.Ready {
		a.say(plug+" is not ready yet", false)
		return
	}
	label, now := a.askWords(plug, c)
	a.asking = &plugAsk{plug, c}
	a.startPrompt("plugval", label, now)
}

// askWords is the question a typed value answers, and the value now to
// start from.
func (a *App) askWords(plug string, c plugin.Param) (label, now string) {
	m := a.plugModel(plug)
	v := a.controlValue(plug, c)
	now = a.valueWords(plug, m, c, v)
	if n := leadingNum(now); n != "" {
		now = n
	} else if _, ok := a.plugs.Text(plug, c.ID, v); ok {
		now = "" // words with no number in them ("-inf dB"): nothing to edit
	}
	return fmt.Sprintf("%s (%s to %s): ", c.Name, a.valueWords(plug, m, c, c.Min), a.valueWords(plug, m, c, c.Max)), now
}

// leadingNum is the number s starts with, or "".
func leadingNum(s string) string {
	s = strings.TrimSpace(s)
	i := 0
	for i < len(s) && strings.ContainsRune("+-.0123456789", rune(s[i])) {
		i++
	}
	if _, err := strconv.ParseFloat(s[:i], 64); err != nil {
		return ""
	}
	return s[:i]
}

// typedControl is the answer to askControl.
func (a *App) typedControl(s string) {
	ask := a.asking
	a.asking = nil
	if ask == nil || s == "" {
		return
	}
	a.setTyped(ask.plug, ask.ctl, s)
}

// setTyped sets a control from what was typed: a part of its range
// ("50%"), else a value as the plug-in shows it ("440" where it shows
// Hz), else, for a plug-in with no words for its values, the number.
func (a *App) setTyped(plug string, c plugin.Param, s string) {
	if strings.HasSuffix(strings.TrimSpace(s), "%") {
		if v, ok := parseControl(s, c); ok {
			a.setControl(plug, c, v)
			return
		}
	}
	if v, ok := a.plugs.ValueOf(plug, c.ID, s); ok {
		a.setControl(plug, c, v)
		return
	}
	v := a.controlValue(plug, c)
	if _, words := a.plugs.Text(plug, c.ID, v); !words {
		if v, ok := parseControl(s, c); ok {
			a.setControl(plug, c, v)
			return
		}
	}
	m := a.plugModel(plug)
	a.say(fmt.Sprintf("%q is not a value of %s: it goes from %s to %s", s, c.Name, a.valueWords(plug, m, c, c.Min), a.valueWords(plug, m, c, c.Max)), true)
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

// insertControlOf puts a plugin_set line for a control at the end of the
// set.
func (a *App) insertControlOf(plug string, c plugin.Param) {
	v := a.controlValue(plug, c)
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
