package ui

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/CurtisD4q/min-base/clean"
	txt "github.com/CurtisD4q/min-base/text"
	mint "github.com/CurtisD4q/min-kit"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/plugin"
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
	Describe(name string) (plugin.Desc, bool)
	Text(name string, id uint32, v float64) (string, bool)
	ValueOf(name string, id uint32, words string) (float64, bool)
	Now(name string) map[uint32]float64
	Live(name string) (plughost.Live, bool)
	Wave(name string) []float32
	Save() map[string]plughost.Saved
	Keep(saved map[string]plughost.Saved)
	Kept(saved map[string]plughost.Saved)
	Away() map[string]plughost.Saved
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

// loopsPlaying names the chains that play a plug-in now, or that go
// through it (an effect).
func loopsPlaying(v engine.View, name string) string {
	var out []string
	for _, t := range v.Tracks {
		through := slices.ContainsFunc(t.FX, func(fx string) bool { return strings.EqualFold(fx, name) })
		if strings.EqualFold(t.Plugin, name) || through {
			out = append(out, t.Name)
		}
	}
	if len(out) == 0 {
		return "—"
	}
	return strings.Join(out, " ")
}

// plugScreen fills s with the Plug-ins page: the lists, or one plug-in's
// controls.
func (a *App) plugScreen(s *mint.Screen) {
	s.TopInfo = a.pageInfo // on the page's band: the bottom band keeps the set
	if a.plugs == nil {
		why := a.plugWhy
		if why == "" {
			why = "plug-ins have not been started"
		}
		s.Sections = []mint.Section{{Rows: []mint.Row{
			mint.Note("Plug-ins cannot run here: " + why + "."),
			mint.Note(a.w("A set that names one still plays: {Lang}'s own sound stands in.")),
		}}}
		return
	}
	if a.ps.plug != "" {
		a.plugControlsScreen(s)
		return
	}
	set := mint.Table(mint.TableOpts{
		ID:      "plugset",
		Headers: []string{"Plug-in", "Chains", "Status", "Preset"},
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
		Empty: a.w("the set plays no plug-in yet — Enter on one below puts it on a {part}"),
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
		line := a.w("Enter puts it on a {part} · → its controls · p plays a note · / searches · r looks for plug-ins again")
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
				line = fmt.Sprintf(a.w("%s %s, %s, in %s · Enter puts it on a {part} · → its controls · p plays a note"),
					strings.ToUpper(i.Format), strings.ToLower(kindWord(i.Kind)), i.Vendor, filepath.Dir(i.Path))
			}
		}
		s.Dock = []mint.Section{{Rows: []mint.Row{mint.Note(line)}}}
	}
}

// plugControlsScreen is one plug-in's controls: its panel, the page wide.
func (a *App) plugControlsScreen(s *mint.Screen) {
	if a.ps.presets {
		a.plugPresetsScreen(s)
		return
	}
	name := a.ps.plug
	a.wantPlug(name) // its controls can only be read once it is loaded
	s.Draw = a.clickable("page", a.paneDrawIn(1, func(f *frame, w, h int) (int, int) {
		// the panel, then three lines on the control under the cursor and the keys
		a.drawPlugPanel(f, 1, w, h-4, true)
		for i, l := range wrapWords(a.plugHelp(name), w-1, 3) {
			f.text(0, h-2+i, l, a.th.Muted, w-1)
		}
		return -1, -1
	}))
}

// plugHelp is the lines under a plug-in's controls: the control under the
// cursor, then the keys.
func (a *App) plugHelp(name string) string {
	switch st := a.plugs.Status(name); {
	case st == plugin.Pending:
		return name + " is loading: its controls appear when it is ready · Esc goes back"
	case st == plugin.Failed:
		return name + " would not load, so its controls cannot be read: " + fmt.Sprint(a.plugs.Err(name)) + " · Esc goes back"
	}
	keys := "←→ change (Shift: more) · Enter type a value · Tab next group · f favourite · h Play strip · t kind · i into your set · k keep turns (K its whole sound) · o make it move · a A/B · b bypass · c take hold of a curve · s presets · v face · w window · / search · Esc back"
	m, i, ok := a.plugCurrent()
	if !ok {
		return "Enter or ←→ folds and opens the group · z folds them all, Z opens them · " + keys
	}
	c := m.params[i]
	what := fmt.Sprintf("from %s to %s", a.valueWords(name, m, c, c.Min), a.valueWords(name, m, c, c.Max))
	if sh := m.shapes[c.ID]; len(sh.Options) > 0 {
		what = txt.Count(len(sh.Options), "value")
	}
	return fmt.Sprintf("%s: %s, starts at %s · ", c.Name, what, a.valueWords(name, m, c, c.Default)) + keys
}

// wrapWords breaks s into at most n lines of w cells, at spaces; what
// does not fit is cut with an ellipsis.
func wrapWords(s string, w, n int) []string {
	var lines []string
	cur := ""
	for _, word := range strings.Fields(s) {
		switch {
		case cur == "":
			cur = word
		case len([]rune(cur))+1+len([]rune(word)) <= w:
			cur += " " + word
		default:
			lines = append(lines, cur)
			cur = word
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	if len(lines) > n {
		last := []rune(lines[n-1])
		if len(last) > w-2 {
			last = last[:max(0, w-2)]
		}
		lines = append(lines[:n-1], string(last)+" …")
	}
	return lines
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
		line := "p loads it and plays a note · Enter or i puts it in your set · k keeps it in the sound file · s shows the controls · / searches · ← goes back"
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
			line = name + " lists no presets: shape its sound on the controls (s), then k keeps your turns and K its whole sound · ← goes back"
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

// insertPreset puts a chain that plays the plug-in, with the preset under
// the cursor, at the end of the set.
func (a *App) insertPreset() {
	if p, ok := a.selectedPreset(); ok {
		a.insertExample(soundItem{example: a.plugExample(a.plugChainName(a.ps.plug), a.plugIsEffect(a.ps.plug), a.ps.plug, p.Name)})
	}
}

// plugChainName is a name for a new chain that plays plug-in name.
func (a *App) plugChainName(name string) string {
	base := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(name), "_"), "_")
	if base == "" || base[0] >= '0' && base[0] <= '9' {
		base = "plug_" + base
	}
	out, taken := base, map[string]bool{}
	for _, n := range a.loopNames() {
		taken[n] = true
	}
	for i := 2; taken[out]; i++ {
		out = fmt.Sprintf("%s%d", base, i)
	}
	return out
}

// keepPlugSounds gives the plug-ins the song's saved sounds and favourite
// controls (those of its state, as it was opened or last saved).
func (a *App) keepPlugSounds() {
	if a.plugs == nil {
		return
	}
	a.setFavs(a.songFavs)
	a.plugs.Keep(a.songPlugs)
	a.plugsUntouched()
}

// reopen builds the page shown again, when what it lists has changed shape.
func (a *App) reopen() {
	if a.ctx != nil {
		a.ctx.Page(int(a.page))
	}
}

// openPlug shows one plug-in's controls.
func (a *App) openPlug(c *mint.Ctx, name string) {
	a.ps.plug, a.ps.find, a.ps.sel, a.ps.presets = name, "", 0, false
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
		a.say(name+a.w(" is an effect: it makes no sound of its own — Enter puts a {part} through it"), false)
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
		if a.ps.curve && k.kind == kEsc && !a.ps.presets { // lets go of a curve, and stays
			a.ps.curve = false
			return
		}
		switch {
		case k.kind == kEsc, k.kind == kBackspace, a.ps.presets && k.kind == kLeft:
			if a.ps.presets {
				a.ps.presets, a.ps.find, a.ps.sel = false, "", 0
			} else {
				a.ps.plug, a.ps.find, a.ps.sel = "", "", 0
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
				a.touchPlug(a.ps.plug)
				a.auditionPlug(a.ps.plug)
			}
		case a.ps.presets && isRune('k'):
			a.keepPreset(a.ps.plug)
		case a.ps.presets:
		case isRune('p'):
			a.auditionPlug(a.ps.plug)
		case k.kind == kEnter:
			if c, ask := a.plugEnter(); ask {
				a.askControl(a.ps.plug, c)
			}
		default:
			a.plugPanelKey(k)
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
		a.say(a.w("w opens a plug-in the set plays (the list above): Enter puts this one on a {part} first"), false)
	case isRune('p'):
		a.auditionPlug(name)
	case isRune('i'):
		a.insertExample(soundItem{example: a.plugExample(a.plugChainName(name), a.plugIsEffect(name), name, "")})
	case isRune('x') && inSet:
		a.plugs.Restart(name)
		a.say("starting "+name+" afresh", false)
	case isRune('l') && inSet:
		if a.plugs.ReloadPreset(name) {
			a.say("loading "+name+"'s preset again", false)
		} else {
			a.say(name+a.w(" has no preset: a comment such as {//} lead plays ")+name+" preset file.vstpreset gives it one", false)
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
