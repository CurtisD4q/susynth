package ui

import (
	"errors"
	"strings"

	txt "github.com/CurtisD4q/min-base/text"
	"github.com/CurtisD4q/susynth/internal/presets"
)

// The Sounds page's two groups of presets: those that come with the
// program, and the person's own.
const (
	groupPresets    = "Presets"
	groupOwnPresets = "Your presets"
)

// presetsDir is where the person's presets are; a test gives its own.
var presetsDir = presets.Dir

// presetItems are the presets as sounds of the Sounds page.
func (a *App) presetItems() []soundItem {
	var out []soundItem
	for _, p := range a.builtinPresets() {
		out = append(out, soundItem{name: p.Name, group: groupPresets, desc: p.Desc, example: p.Example, preset: true})
	}
	shelf := a.shelf()
	for _, p := range shelf.Own(presetsDir()) {
		desc := p.About
		if desc == "" {
			desc = firstChain(p.Code, shelf.Mark)
		}
		out = append(out, soundItem{name: p.Name, group: groupOwnPresets, desc: desc, example: shelf.Text(p), preset: true, own: true})
	}
	return out
}

// firstChain is a preset's first line of code, to say what it is when it
// does not say so itself.
func firstChain(code, mark string) string {
	for _, l := range strings.Split(code, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, mark) {
			return l
		}
	}
	return ""
}

// browsePresets (Alt+z) opens the Sounds page, whose first groups are the
// presets.
func (a *App) browsePresets() {
	a.gotoPage(pageSounds)
	if a.ctx == nil {
		a.ps.sel = 0
	}
	a.say("presets are at the top: Enter plays one · i puts it in your set · Alt+Z in the code saves the cursor's "+a.partWord()+" as one", false)
}

// askPreset (Alt+Z) asks what to call the cursor's chain as a preset.
func (a *App) askPreset() {
	set := a.song()
	c, ok := set.PartAt(a.ed.row + 1)
	if !ok {
		a.say("put the cursor on a "+a.partWord()+": it is saved, with the "+a.partWord()+"s it uses, as a preset", true)
		return
	}
	a.presetChain = c.Name
	a.startPrompt("preset", "save "+c.Name+" as a preset called: ", strings.ReplaceAll(strings.TrimPrefix(c.Name, "~"), "_", "-"))
}

// savePreset writes the chain Alt+Z was pressed on, and the chains it
// uses, into the presets folder. A name with ! after it writes over the
// preset of that name.
func (a *App) savePreset(typed string) {
	name, replace := strings.CutSuffix(strings.TrimSpace(typed), "!")
	name = strings.TrimSpace(name)
	if name == "" {
		a.say("cancelled", false)
		return
	}
	mover, has := a.partMover()
	if !has {
		a.cannot("save a " + a.partWord() + " as a preset")
		return
	}
	code, ok := mover.Lift(a.ed.Text(), a.presetChain)
	if !ok {
		a.say("the code has no "+a.partWord()+" called "+a.presetChain+" now", true)
		return
	}
	for _, p := range a.builtinPresets() {
		if p.Name == name {
			a.say(name+" is one of the presets that come with the program: give yours another name", true)
			return
		}
	}
	file, err := a.shelf().Save(presetsDir(), presets.Preset{Name: name, Code: code}, replace)
	switch {
	case errors.Is(err, presets.ErrExists):
		a.say("you have a preset called "+name+" already: Alt+Z and "+name+"! writes over it", true)
	case err != nil:
		a.say("preset: "+withoutPath(err), true)
	default:
		with := ""
		if n := len(mover.Uses(a.ed.Text(), a.presetChain)); n > 0 {
			with = " with the " + txt.Count(n, a.partWord()) + " it uses"
		}
		a.say("saved "+a.presetChain+with+" as the preset "+name+" · Alt+z lists your presets · "+shortPath(file), false)
	}
}

// deletePreset takes one of the person's presets away (x on the Sounds
// page), asked first.
func (a *App) deletePreset(it soundItem, armed string) {
	if !it.own {
		if it.preset {
			a.say(it.name+" comes with the program and stays; x deletes a preset of yours", true)
		}
		return
	}
	if !a.sure(armed, "preset:"+it.name, "Delete your preset "+it.name+"?", "x again deletes your preset "+it.name) {
		return
	}
	if err := a.shelf().Delete(presetsDir(), it.name); err != nil {
		a.say("preset: "+withoutPath(err), true)
		return
	}
	a.say("deleted your preset "+it.name, false)
}

// insertSound puts a preset at the end of the set, its chains given free
// names where the set has those names already.
func (a *App) insertSound(it soundItem) {
	text := a.ed.Text()
	code := it.example
	if mover, ok := a.partMover(); ok {
		code = mover.FitIn(it.example, text)
	}
	r := a.rewriting()
	r.Append(true, code)
	a.rewrite("", r)
	said := it.name + " is at the end of the set — Alt+Enter plays it"
	if code != it.example {
		said = it.name + " is at the end of the set, its " + a.partWord() + "s renamed beside yours — Alt+Enter plays it"
	}
	a.say(said, false)
	a.gotoPage(pagePlay)
}
