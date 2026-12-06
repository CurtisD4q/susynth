package ui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/CurtisD4q/min-base/clean"
	txt "github.com/CurtisD4q/min-base/text"
	mint "github.com/CurtisD4q/min-kit"

	"github.com/susynth/susynth/internal/engine"
	"github.com/susynth/susynth/internal/plughost"
	"github.com/susynth/susynth/internal/plugin"
)

// The Plug-ins page is everything about third-party instruments in one
// place: the ones the set is playing and how each is doing, every one
// installed, and, opened, a plug-in's controls with the values the set has
// given them. It is where a plug-in is tried out, put into the set, looked
// for again, and started afresh when it has been given up on.

// plugSession is the plug-ins as the pages need them: a plughost.Session.
type plugSession interface {
	plugin.Host
	Plugs() []plughost.PlugView
	Found() []plugin.Info
	Scan() ([]plugin.Info, error)
	Params(name string) []plugin.Param
	Values(name string) map[uint32]float64
	Err(name string) error
	Restart(name string)
	ReloadPreset(name string) bool
	WantFX(name string)
	Presets(name string) ([]plugin.Preset, bool)
	Save() map[string]plughost.Saved
	Keep(saved map[string]plughost.Saved)
	Close()
}

// plugSetRows is the plug-ins the set has asked for.
func (a *App) plugSetRows() []plughost.PlugView {
	if a.plugs == nil {
		return nil
	}
	return a.plugs.Plugs()
}

func (a *App) plugMatches(fields ...string) bool {
	if a.ps.find == "" {
		return true
	}
	want := strings.ToLower(a.ps.find)
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), want) {
			return true
		}
	}
	return false
}

// plugInstalled is the instruments found on this computer that fit the
// search.
func (a *App) plugInstalled() []plugin.Info {
	if a.plugs == nil {
		return nil
	}
	var out []plugin.Info
	for _, i := range a.plugs.Found() {
		if a.plugMatches(i.Name, i.Vendor, i.Format, string(i.Kind)) {
			out = append(out, i)
		}
	}
	return out
}

// plugControls is the open plug-in's controls that fit the search.
func (a *App) plugControls() []plugin.Param {
	return a.controlsOf(a.ps.plug, a.ps.find)
}

// loopsPlaying names the loops that play a plug-in now.
func loopsPlaying(v engine.View, name string) string {
	var out []string
	for _, t := range v.Tracks {
		if strings.EqualFold(t.Plugin, name) {
			out = append(out, ":"+t.Name)
		}
	}
	if len(out) == 0 {
		return "—"
	}
	return strings.Join(out, " ")
}

func num(v float64) string { return strconv.FormatFloat(v, 'g', 5, 64) }

// plugScreen fills s with the Plug-ins page: the lists, or one plug-in's
// controls.
func (a *App) plugScreen(s *mint.Screen) {
	s.Context = a.pageInfo
	if a.plugs == nil {
		why := a.plugWhy
		if why == "" {
			why = "plug-ins have not been started"
		}
		s.Sections = []mint.Section{{Rows: []mint.Row{
			mint.Note("Plug-ins cannot run here: " + why + "."),
			mint.Note("A set that names one still plays: the built-in :prophet takes its notes."),
		}}}
		return
	}
	if a.ps.plug != "" {
		a.plugControlsScreen(s)
		return
	}
	set := mint.Table(mint.TableOpts{
		ID:      "plugset",
		Headers: []string{"Plug-in", "Played by", "Status", "Preset"},
		Columns: []mint.Column{{}, {}, {}, {Dim: true}},
		Get: func() [][]string {
			v := a.eng.Snapshot()
			var rows [][]string
			for _, p := range a.plugSetRows() {
				name := p.Name
				if p.Info.Name != "" {
					name = p.Info.Name
				}
				preset := "—"
				if p.Preset != "" {
					preset = filepath.Base(p.Preset)
				}
				rows = append(rows, []string{name, loopsPlaying(v, p.Name), plugStatus(p), preset})
			}
			return rows
		},
		Mark: func(i int, _ []string) mint.Mark {
			ps := a.plugSetRows()
			if i >= len(ps) {
				return mint.Mark{}
			}
			switch {
			case ps[i].State == "stand-in":
				return mint.Mark{Glyph: "!", Kind: mint.BadgeError}
			case ps[i].State == "ready" && ps[i].Crashes == 0 && ps[i].Late == 0:
				return mint.Mark{Glyph: "◆", Kind: mint.BadgeOK}
			case ps[i].State == "ready":
				return mint.Mark{Glyph: "◆", Kind: mint.BadgeWarn}
			}
			return mint.Mark{Glyph: "◌", Kind: mint.BadgeWarn}
		},
		OnSelect: func(c *mint.Ctx, i int, _ []string) {
			if ps := a.plugSetRows(); i < len(ps) {
				a.openPlug(c, ps[i].Name)
			}
		},
		Empty: "the set plays no plug-in yet — Enter on one below adds it to a loop",
	})
	installed := mint.Table(mint.TableOpts{
		ID:      "pluginst",
		Headers: []string{"Name", "Type", "Maker"},
		Columns: []mint.Column{{}, {Dim: true}, {Dim: true}},
		Get: func() [][]string {
			var rows [][]string
			for _, i := range a.plugInstalled() {
				rows = append(rows, []string{i.Name, kindWord(i.Kind), i.Vendor})
			}
			return rows
		},
		OnSelect: func(c *mint.Ctx, i int, _ []string) {
			if list := a.plugInstalled(); i < len(list) {
				a.ctx = c
				defer func() { a.ctx = nil }()
				a.addToLoop(list[i])
			}
		},
		Empty: "none found — CLAP goes in ~/.clap, VST3 in ~/.vst3; r looks again, Settings adds folders",
	})
	found := "Installed"
	if a.ps.find != "" {
		found = "Installed, with “" + a.ps.find + "”"
	}
	s.Sections = []mint.Section{
		{Name: "In this set", Rows: []mint.Row{set}},
		{Name: found, Rows: []mint.Row{installed}},
	}
	s.Refresh = func(s *mint.Screen) {
		a.syncSel(s)
		line := "Enter adds it to a loop · → its controls · p plays a note · / searches · r looks for plug-ins again"
		switch a.ps.table {
		case "plugset":
			if ps := a.plugSetRows(); a.ps.sel >= 0 && a.ps.sel < len(ps) {
				p := ps[a.ps.sel]
				switch {
				case p.State == "stand-in":
					line = p.Name + " couldn't load: " + p.Why + " · x tries it again"
				case p.Late > 0:
					line = fmt.Sprintf("%s was too slow %s, a moment of silence each time · x starts it afresh · l loads its preset again", p.Name, txt.Count(int(p.Late), "time"))
				default:
					line = "Enter opens its controls · w opens it in a window of its own · p plays a note · x starts it afresh"
				}
			}
		case "pluginst":
			if list := a.plugInstalled(); a.ps.sel >= 0 && a.ps.sel < len(list) {
				i := list[a.ps.sel]
				line = fmt.Sprintf("%s %s, %s, in %s · Enter adds it to a loop · → its controls · p plays a note",
					strings.ToUpper(i.Format), strings.ToLower(kindWord(i.Kind)), i.Vendor, filepath.Dir(i.Path))
			}
		}
		s.Dock = []mint.Section{{Rows: []mint.Row{mint.Note(line)}}}
	}
}

// plugControlsScreen is one plug-in's controls.
func (a *App) plugControlsScreen(s *mint.Screen) {
	if a.ps.presets {
		a.plugPresetsScreen(s)
		return
	}
	name := a.ps.plug
	a.wantPlug(name) // its controls can only be read once it is loaded
	title := "Controls of " + name
	if a.ps.find != "" {
		title += ", with “" + a.ps.find + "”"
	}
	table := mint.Table(mint.TableOpts{
		ID:      "plugctl",
		Headers: []string{"Control", "", "Value"},
		Columns: []mint.Column{{}, {}, {Right: true}},
		Get: func() [][]string {
			// thousands of rows are not made again for every frame
			if time.Since(a.ps.ctlAt) < 500*time.Millisecond && a.ps.ctlFor == name+"\x00"+a.ps.find && a.ps.ctl != nil {
				return a.ps.ctl
			}
			var rows [][]string
			for _, p := range a.plugControls() {
				v, _ := a.controlValue(name, p)
				now := num(v)
				if cc := a.learnt("plugin:" + name + "\x1f" + p.Name); cc != "" {
					now += " " + cc
				}
				label := p.Name
				if a.isFav(name, p.Name) {
					label = "★ " + label
				}
				rows = append(rows, []string{label, slider(v, p.Min, p.Max, 20), now})
			}
			a.ps.ctl, a.ps.ctlAt, a.ps.ctlFor = rows, time.Now(), name+"\x00"+a.ps.find
			return rows
		},
		Mark: func(i int, _ []string) mint.Mark {
			if cs := a.plugControls(); i < len(cs) {
				if _, set := a.controlValue(name, cs[i]); set {
					return mint.Mark{Glyph: "●", Kind: mint.BadgeInfo} // the set has changed this one
				}
			}
			return mint.Mark{}
		},
		OnSelect: func(c *mint.Ctx, i int, _ []string) {
			if cs := a.plugControls(); i < len(cs) {
				a.ctx = c
				defer func() { a.ctx = nil }()
				a.ps.sel = i
				a.askControl(name, cs[i])
			}
		},
		Empty: "",
	})
	s.Sections = []mint.Section{{Name: title, Rows: []mint.Row{table}}}
	s.Refresh = func(s *mint.Screen) {
		a.syncSel(s)
		line := "←→ change it (Shift: bigger steps) · Enter types a value · f favourite · i puts it in your set · s presets · w its own window · / search · Esc back"
		cs := a.plugControls()
		switch st := a.plugs.Status(name); {
		case st == plugin.Pending:
			line = name + " is loading: its controls appear when it is ready · Esc goes back"
		case st == plugin.Failed:
			line = name + " would not load, so its controls cannot be read: " + fmt.Sprint(a.plugs.Err(name)) + " · Esc goes back"
		case len(cs) == 0 && a.ps.find != "":
			line = "no control of " + name + " has “" + a.ps.find + "” in its name · / searches again (empty shows them all)"
		case len(cs) == 0:
			line = name + " has no controls to set · Esc goes back"
		case a.ps.sel >= 0 && a.ps.sel < len(cs):
			c := cs[a.ps.sel]
			line = fmt.Sprintf("%s: from %s to %s, starts at %s · ", c.Name, num(c.Min), num(c.Max), num(c.Default)) + line
		}
		s.Dock = []mint.Section{{Rows: []mint.Row{mint.Note(line)}}}
	}
}

// plugPresets is the presets of the plug-in shown, less those the search
// leaves out; ok is false while they are still being listed.
func (a *App) plugPresets() ([]plugin.Preset, bool) {
	if a.plugs == nil || a.ps.plug == "" {
		return nil, true
	}
	all, ok := a.plugs.Presets(a.ps.plug)
	var out []plugin.Preset
	for _, p := range all {
		if a.plugMatches(p.Name) {
			out = append(out, p)
		}
	}
	return out, ok
}

// plugPresetsScreen lists one plug-in's presets.
func (a *App) plugPresetsScreen(s *mint.Screen) {
	name := a.ps.plug
	a.wantPlug(name)
	title := "Presets of " + name
	if a.ps.find != "" {
		title += ", with “" + a.ps.find + "”"
	}
	table := mint.Table(mint.TableOpts{
		ID:      "plugpre",
		Headers: []string{"Preset", "In"},
		Columns: []mint.Column{{}, {Dim: true}},
		Get: func() [][]string {
			list, _ := a.plugPresets()
			rows := make([][]string, 0, len(list))
			for _, p := range list {
				where := "in the plug-in"
				if !p.Internal {
					where = clean.Line(filepath.Base(filepath.Dir(p.Location)))
				}
				rows = append(rows, []string{clean.Line(p.Name), where})
			}
			return rows
		},
		OnSelect: func(c *mint.Ctx, i int, _ []string) {
			a.ctx = c
			defer func() { a.ctx = nil }()
			a.ps.sel = i
			a.insertPreset()
		},
		Empty: "",
	})
	s.Sections = []mint.Section{{Name: title, Rows: []mint.Row{table}}}
	s.Refresh = func(s *mint.Screen) {
		a.syncSel(s)
		list, ok := a.plugPresets()
		line := "p loads it and plays a note · Enter or i puts it in your set · s shows the controls · / searches · ← goes back"
		switch st := a.plugs.Status(name); {
		case st == plugin.Pending:
			line = name + " is loading: its presets appear when it is ready · ← goes back"
		case st == plugin.Failed:
			line = name + " would not load: " + fmt.Sprint(a.plugs.Err(name)) + " · ← goes back"
		case !ok:
			line = "listing " + name + "'s presets…"
		case len(list) == 0 && a.ps.find != "":
			line = "no preset of " + name + " has “" + a.ps.find + "” in its name · / searches again (empty shows them all)"
		case len(list) == 0:
			line = name + " lists no presets: shape its sound on the controls (s) and save the set to keep it · ← goes back"
		}
		s.Dock = []mint.Section{{Rows: []mint.Row{mint.Note(line)}}}
	}
}

// selectedPreset is the preset under the cursor.
func (a *App) selectedPreset() (plugin.Preset, bool) {
	list, _ := a.plugPresets()
	if a.ps.sel < 0 || a.ps.sel >= len(list) {
		return plugin.Preset{}, false
	}
	return list[a.ps.sel], true
}

// insertPreset puts use_plugin with the preset under the cursor at the end
// of the set.
func (a *App) insertPreset() {
	if p, ok := a.selectedPreset(); ok && a.plugIsEffect(a.ps.plug) {
		a.insertExample(soundItem{example: fmt.Sprintf("with_plugin_fx %q, preset: %q do\n  sample :drum_snare_hard\nend", a.ps.plug, p.Name)})
	} else if ok {
		a.insertExample(soundItem{example: fmt.Sprintf("use_plugin %q, preset: %q\nplay :e3, sustain: 1", a.ps.plug, p.Name)})
	}
}

// savePlugSounds keeps the plug-ins' sounds beside the set at path.
func (a *App) savePlugSounds(path string) {
	if a.plugs == nil {
		return
	}
	saved := a.plugs.Save()
	if len(saved) == 0 && !a.plugTouched {
		// nothing is playing: what was kept before stays, rather than be
		// lost because the set was saved before its plug-ins had loaded
		return
	}
	if err := plughost.WriteSet(path, saved, a.favList()); err != nil {
		a.say("the plug-ins' sounds were not saved: "+err.Error(), true)
	}
}

// keepPlugSounds gives the plug-ins the sounds kept beside the set at path.
func (a *App) keepPlugSounds(path string) {
	if a.plugs == nil {
		return
	}
	saved, err := plughost.ReadSaved(path)
	if err != nil {
		a.say("the plug-ins' saved sounds could not be read: "+err.Error(), true)
	}
	favs, _ := plughost.ReadFavourites(path)
	a.setFavs(favs)
	a.plugs.Keep(saved)
	a.plugTouched = false
}

// reopen builds the page shown again, when what it lists has changed shape.
func (a *App) reopen() {
	if a.ctx != nil {
		a.ctx.Page(int(a.page))
	}
}

// openPlug shows one plug-in's controls.
func (a *App) openPlug(c *mint.Ctx, name string) {
	a.ps.plug, a.ps.find, a.ps.sel, a.ps.ctl, a.ps.presets = name, "", 0, nil, false
	if c != nil {
		c.Page(int(pagePlugins))
	}
}

// plugIsEffect reports whether a name means an effect among the plug-ins
// found: sound goes through it, it plays no notes.
func (a *App) plugIsEffect(name string) bool {
	if a.plugs == nil {
		return false
	}
	info, err := plughost.Resolve(a.plugs.Found(), plughost.BaseName(name))
	return err == nil && info.Kind == plugin.Effect
}

// wantPlug loads a plug-in as what it is: an instrument or an effect.
func (a *App) wantPlug(name string) {
	if a.plugIsEffect(name) {
		a.plugs.WantFX(name)
		return
	}
	a.plugs.Want(name)
}

// selectedPlug is the plug-in under the cursor on the lists.
func (a *App) selectedPlug() (name string, inSet bool, ok bool) {
	switch a.ps.table {
	case "plugset":
		if ps := a.plugSetRows(); a.ps.sel >= 0 && a.ps.sel < len(ps) {
			return ps[a.ps.sel].Name, true, true
		}
	case "pluginst":
		if list := a.plugInstalled(); a.ps.sel >= 0 && a.ps.sel < len(list) {
			return list[a.ps.sel].Name, false, true
		}
	}
	return "", false, false
}

// auditionPlug plays a note on a plug-in, loading it first if need be.
func (a *App) auditionPlug(name string) {
	if a.plugIsEffect(name) {
		a.say(name+" is an effect: it makes no sound of its own — i puts with_plugin_fx in your set", false)
		return
	}
	a.wantPlug(name)
	switch a.plugs.Status(name) {
	case plugin.Ready:
		a.eng.AuditionPlugin(name, 60, 0.8, engine.SampleRate/2)
	case plugin.Pending:
		a.say(name+" is loading — p again in a moment plays it", false)
	default:
		a.say(fmt.Sprintf("%s would not load: %v", name, a.plugs.Err(name)), true)
	}
}

// rescanPlugins looks through the plug-in folders again.
func (a *App) rescanPlugins() {
	if a.plugs == nil {
		a.say("plug-ins cannot run here: "+a.plugWhy, true)
		return
	}
	s := a.plugs
	a.say("looking for plug-ins…", false)
	go func() {
		found, err := s.Scan()
		n, fx := 0, 0
		for _, i := range found {
			if i.Kind == plugin.Instrument {
				n++
			} else {
				fx++
			}
		}
		if err != nil {
			a.later("looking for plug-ins: "+err.Error(), true)
			return
		}
		a.later("found "+txt.Count(n, "instrument")+" and "+txt.Count(fx, "effect"), false)
	}()
}

// plugKey is a key on the Plug-ins page.
func (a *App) plugKey(k key) {
	isRune := func(r rune) bool { return k.kind == kRune && !k.alt && k.r == r }
	if a.plugs == nil {
		return
	}
	if isRune('/') {
		a.startPrompt("plugfind", "search for: ", a.ps.find)
		return
	}
	if a.ps.plug != "" { // one plug-in's controls, or its presets
		switch {
		case k.kind == kEsc, k.kind == kBackspace, a.ps.presets && k.kind == kLeft:
			if a.ps.presets {
				a.ps.presets, a.ps.find, a.ps.sel = false, "", 0
			} else {
				a.ps.plug, a.ps.find, a.ps.sel, a.ps.ctl = "", "", 0, nil
			}
			a.reopen()
		case isRune('s'):
			a.ps.presets, a.ps.find, a.ps.sel = !a.ps.presets, "", 0
			a.reopen()
		case isRune('w'):
			a.openPlugView(a.ps.plug)
		case a.ps.presets && (isRune('i') || k.kind == kEnter):
			a.insertPreset()
		case a.ps.presets && isRune('p'):
			if p, ok := a.selectedPreset(); ok {
				a.plugs.Preset(a.ps.plug, p.Name)
				a.plugTouched, a.dirty = true, true
				a.auditionPlug(a.ps.plug)
			}
		case a.ps.presets:
		case isRune('p'):
			a.auditionPlug(a.ps.plug)
		default:
			if cs := a.plugControls(); a.ps.sel >= 0 && a.ps.sel < len(cs) {
				a.controlKey(a.ps.plug, cs[a.ps.sel], k)
			}
		}
		return
	}
	if isRune('r') {
		a.rescanPlugins()
		return
	}
	name, inSet, ok := a.selectedPlug()
	if !ok {
		return
	}
	switch {
	case k.kind == kEnter && inSet, k.kind == kRight:
		a.openPlug(a.ctx, name)
	case k.kind == kEnter:
		if list := a.plugInstalled(); a.ps.sel < len(list) {
			a.addToLoop(list[a.ps.sel])
		}
	case isRune('w') && inSet:
		a.openPlugView(name)
	case isRune('w'):
		a.say("w opens a plug-in the set plays (the list above): Enter adds this one to a loop first", false)
	case isRune('p'):
		a.auditionPlug(name)
	case isRune('i'):
		if a.plugIsEffect(name) {
			a.insertExample(soundItem{example: fmt.Sprintf("with_plugin_fx %q, mix: 0.5 do\n  sample :drum_snare_hard\nend", name)})
			return
		}
		a.insertExample(soundItem{example: fmt.Sprintf("use_plugin %q\nplay :e3, sustain: 1", name)})
	case isRune('x') && inSet:
		a.plugs.Restart(name)
		a.say("starting "+name+" afresh", false)
	case isRune('l') && inSet:
		if a.plugs.ReloadPreset(name) {
			a.say("loading "+name+"'s preset again", false)
		} else {
			a.say(name+" has no preset: use_plugin \""+name+"\", preset: \"file.vstpreset\" gives it one", false)
		}
	case isRune('x'), isRune('l'):
		a.say("that is for a plug-in the set is playing (the list above)", false)
	}
}

// plugCount says how many plug-ins were found, instruments and effects
// apart: "17 instruments and 176 effects".
func plugCount(found []plugin.Info) string {
	n, fx := 0, 0
	for _, i := range found {
		if i.Kind == plugin.Effect {
			fx++
		} else {
			n++
		}
	}
	if fx == 0 {
		return txt.Count(n, "instrument")
	}
	return txt.Count(n, "instrument") + " and " + txt.Count(fx, "effect")
}
