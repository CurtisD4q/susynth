package ui

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/plugin"
)

// A plug-in's panel: its controls as laid out by buildModelBy, or its
// presets (s). The Plug-ins page shows it, and so do the pane beside the
// code and a plug-in's own window (`susynth view plugin:NAME`). Each
// control is drawn as what it is: a slider, [x] for on and off, ‹ Saw ›
// for one of a list.

// plugModelEntry is a plug-in's layout, and what it was made from.
type plugModelEntry struct {
	m      *plugModel
	at     time.Time
	gen, n int
	desc   bool
}

// plugModel is plug-in name's controls laid out, made again when its
// controls, what it says of itself, or the person's choices change.
func (a *App) plugModel(name string) *plugModel {
	e := a.plugModels[name]
	if e != nil && e.gen == a.plugGen && time.Since(e.at) < 300*time.Millisecond {
		return e.m
	}
	params := a.plugs.Params(name)
	desc, ok := a.plugs.Describe(name)
	if e != nil && e.gen == a.plugGen && e.n == len(params) && e.desc == ok {
		e.at = time.Now()
		return e.m
	}
	base := plughost.BaseName(name)
	instrument := !a.plugIsEffect(name)
	maker := ""
	if info, err := plughost.Resolve(a.plugs.Found(), base); err == nil {
		maker = info.Vendor + " " + info.ID
	}
	m := buildModelBy(base, maker, instrument, params, desc, func(c string) bool { return a.isFav(name, c) }, a.plugOverrides()[base])
	if a.plugModels == nil {
		a.plugModels = map[string]*plugModelEntry{}
	}
	a.plugModels[name] = &plugModelEntry{m: m, at: time.Now(), gen: a.plugGen, n: len(params), desc: ok}
	return m
}

// ---- the person's changes to a layout ------------------------------------------

func plugOverFile() string { return filepath.Join(paths.ConfigDir(), "plugins.json") }

func (a *App) plugOverrides() map[string]plugOverride {
	if a.plugOver == nil {
		a.plugOver = map[string]plugOverride{}
		if b, err := os.ReadFile(plugOverFile()); err == nil {
			_ = json.Unmarshal(b, &a.plugOver)
		}
	}
	return a.plugOver
}

func (a *App) setPlugOverride(base string, o plugOverride) {
	a.plugOver = nil // read again: another susynth may have written its own
	a.plugOverrides()[base] = o
	if o.Kind == "" && len(o.Play) == 0 && len(o.Unplay) == 0 {
		delete(a.plugOver, base)
	}
	a.plugGen++
	b, err := json.MarshalIndent(a.plugOver, "", " ")
	if err == nil {
		if _, err = paths.Ensure(paths.ConfigDir()); err == nil {
			err = safefile.WriteString(plugOverFile(), string(b)+"\n", 0o644)
		}
	}
	if err != nil {
		a.say("that was not kept for next time: "+withoutPath(err), true)
	}
}

// ---- the lines of a panel -------------------------------------------------------

type lineKind int

const (
	lnNote     lineKind = iota // words, or a blank line
	lnHead                     // the Play strip's heading
	lnCtl                      // a control, or two side by side
	lnGroup                    // a group's heading: Enter folds it
	lnGridHead                 // a grid's column names
	lnGridRow                  // a row of a grid
)

type pline struct {
	kind  lineKind
	ctls  []int // lnCtl: one or two controls; lnGridRow: the row's, -1 for none
	group int   // the group it is of or in; -1 in the Play strip
	text  string
	per   int // lnCtl: how many controls share a row here (0: one)
}

func (l pline) selectable() bool { return l.kind == lnCtl || l.kind == lnGroup || l.kind == lnGridRow }

// plugOpen reports whether a group is unfolded. Unless the person has
// said, groups start folded, but for the first when nothing is over it,
// and an EQ's bands.
func (a *App) plugOpen(name string, m *plugModel, gi int) bool {
	g := m.groups[gi]
	if open, set := a.plugFold[name][g.name]; set {
		return open
	}
	if g.screen {
		return false
	}
	first := gi == 0 && len(m.pages) == 0
	return first || (m.kind == "EQ" && g.grid())
}

func (a *App) setPlugOpen(name, group string, open bool) {
	if a.plugFold == nil {
		a.plugFold = map[string]map[string]bool{}
	}
	if a.plugFold[name] == nil {
		a.plugFold[name] = map[string]bool{}
	}
	a.plugFold[name][group] = open
}

// twoUpMin is the least width at which the Play strip is two controls wide.
const twoUpMin = 96

// plugLines is what a panel w wide and h tall shows of plug-in name, top
// to bottom; more than fit are scrolled.
func (a *App) plugLines(name string, m *plugModel, w, h int) []pline {
	var out []pline
	if find := strings.ToLower(a.ps.find); find != "" {
		for i, p := range m.params {
			if strings.Contains(strings.ToLower(p.Name), find) || strings.Contains(strings.ToLower(p.Group), find) {
				out = append(out, pline{kind: lnCtl, ctls: []int{i}, group: -1})
			}
		}
		if len(out) == 0 {
			out = append(out, pline{kind: lnNote, text: "no control has “" + a.ps.find + "” in its name · / searches again", group: -1})
		}
		return out
	}
	groups := func() {
		for gi, g := range m.groups {
			if g.name == "" { // a small plug-in's one list
				for _, i := range g.ctls {
					out = append(out, pline{kind: lnCtl, ctls: []int{i}, group: gi})
				}
				continue
			}
			out = append(out, pline{kind: lnGroup, group: gi})
			if !a.plugOpen(name, m, gi) {
				continue
			}
			if g.grid() {
				out = append(out, pline{kind: lnGridHead, group: gi})
				for r := range g.rows {
					out = append(out, pline{kind: lnGridRow, ctls: g.cells[r], group: gi, text: g.rows[r]})
				}
				continue
			}
			for _, i := range g.ctls {
				out = append(out, pline{kind: lnCtl, ctls: []int{i}, group: gi})
			}
		}
	}
	// A plug-in whose every control fits is just the list: favourites
	// first, then the plug-in's own order.
	if m.flat && len(m.pages) <= 1 {
		var all []int
		extra := 0
		for _, g := range m.groups {
			if g.screen {
				extra = 1
			}
		}
		if len(m.pages) == 1 {
			all = append(all, m.pages[0].ctls...)
		}
		for _, g := range m.groups {
			if g.name == "" {
				all = append(all, g.ctls...)
			}
		}
		if len(all)+extra <= h {
			sort.SliceStable(all, func(i, j int) bool {
				fi, fj := a.isFav(name, m.params[all[i]].Name), a.isFav(name, m.params[all[j]].Name)
				if fi != fj {
					return fi
				}
				return all[i] < all[j]
			})
			for _, i := range all {
				out = append(out, pline{kind: lnCtl, ctls: []int{i}, group: -1})
			}
			for gi, g := range m.groups {
				if !g.screen {
					continue
				}
				out = append(out, pline{kind: lnGroup, group: gi})
				if a.plugOpen(name, m, gi) {
					for _, i := range g.ctls {
						out = append(out, pline{kind: lnCtl, ctls: []int{i}, group: gi})
					}
				}
			}
			return out
		}
	}
	if len(m.pages) > 0 {
		a.ps.spage = max(0, min(a.ps.spage, len(m.pages)-1))
		pg := m.pages[a.ps.spage]
		head := "PLAY"
		if len(m.pages) > 1 || pg.name != "Play" {
			head = fmt.Sprintf("PLAY  ‹ %s ›", pg.name)
		}
		if len(m.pages) > 1 {
			head += fmt.Sprintf("  %d of %d · Tab the next", a.ps.spage+1, len(m.pages))
		}
		out = append(out, pline{kind: lnHead, text: head, group: -1})
		per := 1
		if w >= twoUpMin {
			per = 2
		}
		for i := 0; i < len(pg.ctls); i += per {
			out = append(out, pline{kind: lnCtl, ctls: pg.ctls[i:min(len(pg.ctls), i+per)], group: -1, per: per})
		}
		if len(m.groups) > 0 {
			out = append(out, pline{kind: lnNote, group: -1})
		}
	}
	groups()
	return out
}

// plugLinesNow is the lines as they were last drawn (or, not drawn yet,
// as a page would show them).
func (a *App) plugLinesNow(name string, m *plugModel) []pline {
	if a.ps.ph == 0 {
		return a.plugLines(name, m, 100, 40)
	}
	return a.plugLines(name, m, a.ps.pw, a.ps.ph)
}

// plugSel puts the cursor on a line that can have it, and is its place.
func (a *App) plugSel(lines []pline) int {
	if len(lines) == 0 {
		return -1
	}
	a.ps.sel = max(0, min(a.ps.sel, len(lines)-1))
	for d := 0; d < len(lines); d++ {
		for _, i := range []int{a.ps.sel + d, a.ps.sel - d} {
			if i >= 0 && i < len(lines) && lines[i].selectable() {
				a.ps.sel = i
				l := lines[i]
				if l.kind != lnGroup {
					a.ps.col = max(0, min(a.ps.col, len(l.ctls)-1))
				}
				return i
			}
		}
	}
	return -1
}

// plugCurrent is the control under the cursor.
func (a *App) plugCurrent() (m *plugModel, idx int, ok bool) {
	if a.plugs == nil || a.ps.plug == "" || a.ps.presets {
		return nil, 0, false
	}
	m = a.plugModel(a.ps.plug)
	lines := a.plugLinesNow(a.ps.plug, m)
	i := a.plugSel(lines)
	if i < 0 || lines[i].kind == lnGroup {
		return m, 0, false
	}
	l := lines[i]
	idx = l.ctls[max(0, min(a.ps.col, len(l.ctls)-1))]
	return m, idx, idx >= 0
}

// plugGoto puts the cursor on the control called name, opening its group.
func (a *App) plugGoto(control string) bool {
	if a.plugs == nil || a.ps.plug == "" {
		return false
	}
	m := a.plugModel(a.ps.plug)
	find := func() bool {
		for li, l := range a.plugLinesNow(a.ps.plug, m) {
			if l.kind != lnCtl && l.kind != lnGridRow {
				continue
			}
			for c, i := range l.ctls {
				if i >= 0 && m.params[i].Name == control {
					a.ps.sel, a.ps.col = li, c
					return true
				}
			}
		}
		return false
	}
	if find() {
		return true
	}
	for gi, g := range m.groups {
		in := false
		for _, i := range g.ctls {
			in = in || m.params[i].Name == control
		}
		for _, r := range g.cells {
			for _, i := range r {
				in = in || (i >= 0 && m.params[i].Name == control)
			}
		}
		if in && g.name != "" && !a.plugOpen(a.ps.plug, m, gi) {
			a.setPlugOpen(a.ps.plug, g.name, true)
			return find()
		}
	}
	return false
}

// ---- values ---------------------------------------------------------------------

// prettyText tidies a plug-in's words for a value: "0.2000000" is 0.2.
func prettyText(s string) string {
	s = strings.TrimSpace(s)
	if f, err := strconv.ParseFloat(s, 64); err == nil && strings.ContainsAny(s, ".eE") {
		return num(f)
	}
	return s
}

// valueWords is a control's value as the plug-in says it, or as a number
// until it has.
func (a *App) valueWords(name string, m *plugModel, p plugin.Param, v float64) string {
	if m.tune != nil && m.tune.words != nil { // words found out by hand, where the plug-in has none
		if t, ok := m.tune.words(name, p, v); ok {
			return t
		}
	}
	if sh := m.shapes[p.ID]; len(sh.Options) > 0 {
		return sh.Options[sh.Nearest(v)].Label
	}
	if t, ok := a.plugs.Text(name, p.ID, v); ok && strings.TrimSpace(t) != "" {
		return prettyText(t)
	}
	return num(v)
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
	was := a.controlValue(plug, c)
	_, worded := a.plugs.Text(plug, c.ID, was) // it has words for its values
	a.setPlug(plug, c.Name, v)
	a.plugTouched, a.dirty = true, true
	words := "is " + num(v)
	if sh := a.plugModel(plug).shapes[c.ID]; len(sh.Options) > 0 {
		words = "is " + sh.Options[sh.Nearest(v)].Label
	} else if t, ok := a.plugs.Text(plug, c.ID, v); ok {
		words = "is " + prettyText(t)
	} else if worded {
		words = "changed" // its own words for the new value are on their way: not 0.16129 for "5"
	}
	if a.unkept == nil {
		a.unkept = map[string]float64{}
	}
	if v == was { // at the end of its range: nothing was turned
		a.say(fmt.Sprintf("%s: %s %s, the end of its range", plug, c.Name, words), false)
		return
	}
	a.unkept[unkeptKey(plug, c.Name)] = v
	a.say(fmt.Sprintf("%s: %s %s — k keeps it in the sound file", plug, c.Name, words), false)
}

// nudgeCtl moves a control a step: dir is +1 or -1, big a larger step.
func (a *App) nudgeCtl(plug string, m *plugModel, c plugin.Param, dir int, big bool) {
	v := a.controlValue(plug, c)
	span := c.Max - c.Min
	wrap := c.Flags&plugin.FlagPeriodic != 0
	sh := m.shapes[c.ID]
	switch {
	case sh.Kind == plugin.Toggle && len(sh.Options) == 2:
		a.setControl(plug, c, sh.Options[1-sh.Nearest(v)].Value)
	case len(sh.Options) > 0:
		n := len(sh.Options)
		k := sh.Nearest(v) + dir
		if wrap {
			k = (k + n) % n
		}
		a.setControl(plug, c, sh.Options[max(0, min(n-1, k))].Value)
	case sh.Kind == plugin.Steps && sh.N > 0:
		step := 1
		if big {
			step = max(1, sh.N/10)
		}
		k := int(math.Round((v-c.Min)/span*float64(sh.N))) + dir*step
		if wrap {
			k = (k + sh.N + 1) % (sh.N + 1)
		}
		a.setControl(plug, c, c.Min+span*float64(max(0, min(sh.N, k)))/float64(sh.N))
	default:
		part := ctlStep
		if big {
			part = ctlBigStep
		}
		v += float64(dir) * part * span
		if wrap && v > c.Max {
			v -= span
		} else if wrap && v < c.Min {
			v += span
		}
		a.setControl(plug, c, v)
	}
}

// ---- drawing --------------------------------------------------------------------

// drawPlugPanel draws plug-in a.ps.plug's controls, or its presets, in
// rows y0 to y0+h-1 of f, w wide. focus shows the cursor.
func (a *App) drawPlugPanel(f *frame, y0, w, h int, focus bool) {
	th := a.th
	name := a.ps.plug
	line := func(y int, s string, st style) { f.text(0, y0+y, s, st, w) }
	a.wantPlug(name)
	switch st := a.plugs.Status(name); {
	case st == plugin.Pending:
		line(1, name+" is loading…", th.Muted)
		return
	case st == plugin.Failed:
		line(1, name+" would not load: "+fmt.Sprint(a.plugs.Err(name)), th.Muted)
		return
	}
	if a.ps.presets {
		ps, ok := a.plugPresets()
		switch {
		case !ok:
			line(0, "listing its presets…", th.Muted)
		case len(ps) == 0:
			line(0, "it lists no presets: shape its sound on the controls (s)", th.Muted)
		}
		a.ps.sel = max(0, min(a.ps.sel, len(ps)-1))
		a.ps.top = trackWindow(a.ps.top, a.ps.sel, len(ps), h)
		for r := 0; r < h && a.ps.top+r < len(ps); r++ {
			i, y := a.ps.top+r, y0+r
			bg := th.Base.bg
			if i == a.ps.sel && focus {
				bg = th.CursorRow.bg
				f.fill(0, y, w, 1, th.CursorRow)
			}
			f.text(0, y, ps[i].Name, style{fg: th.Text.fg, bg: bg}, w)
		}
		return
	}
	m := a.plugModel(name)
	head := m.header(name)
	if _, ok := a.plugs.Describe(name); !ok {
		head += " · reading them…"
	}
	if a.ps.find != "" {
		head += " · with “" + a.ps.find + "”"
	}
	if _, off := a.bypassed(name); off {
		head += " · bypassed (b)"
	}
	if st := a.ab[strings.ToLower(name)]; st != nil {
		head += " · on " + abName(st.onB) + " (a flips)"
	}
	if n := a.unkeptOf(name); n > 0 {
		head += " · " + countOf(n, "turn") + " not kept (k keeps)"
	}
	line(0, head, th.Muted)
	if len(m.params) == 0 {
		line(2, "it has no controls to set", th.Muted)
		return
	}
	y0, h = y0+1, h-1
	faceY := -1
	if !a.ps.noFace && a.ps.find == "" && faceRoom(w, h) {
		faceY = y0
		y0, h = y0+faceH, h-faceH
	}
	if a.ps.ph != 0 && (a.ps.pw != w || a.ps.ph != h) {
		// a new size lays the lines out afresh: the cursor stays on its control
		if _, i, ok := a.plugCurrent(); ok {
			a.ps.pw, a.ps.ph = w, h
			a.plugGoto(m.params[i].Name)
		}
	}
	a.ps.pw, a.ps.ph = w, h
	lines := a.plugLines(name, m, w, h)
	sel := a.plugSel(lines)
	a.ps.top = trackWindow(a.ps.top, sel, len(lines), h)
	if sel >= 0 && lines[sel].kind == lnGridRow && a.ps.top > 0 && lines[a.ps.top].kind == lnGridRow {
		// keep a grid's column names in view over its rows
		for k := a.ps.top; k >= 0; k-- {
			if lines[k].kind == lnGridHead {
				if sel-k < h {
					a.ps.top = k
				}
				break
			}
		}
	}
	if sel >= 0 && lines[sel].kind == lnGridRow { // the cursor's column stays in view
		_, _, shown := gridGeom(w, len(lines[sel].ctls))
		a.ps.gcol = max(a.ps.col-shown+1, min(a.ps.gcol, a.ps.col))
	}
	vals, now := a.plugs.Values(name), a.plugs.Now(name)
	val := func(i int) (float64, bool) {
		if v, ok := vals[m.params[i].ID]; ok {
			return v, true
		}
		if v, ok := now[m.params[i].ID]; ok {
			return v, false // what a preset, or the plug-in itself, left it at
		}
		return m.params[i].Default, false
	}
	coded := a.codedSets(name)
	isCoded := func(i int) bool { _, ok := coded[strings.ToLower(m.params[i].Name)]; return ok }
	d := &plugDraw{a: a, f: f, m: m, name: name, val: val, coded: isCoded}
	if faceY >= 0 {
		cur := -1
		if sel >= 0 && lines[sel].kind != lnGroup && len(lines[sel].ctls) > 0 {
			cur = lines[sel].ctls[max(0, min(a.ps.col, len(lines[sel].ctls)-1))]
		}
		if !focus {
			cur = -1
		}
		a.drawFace(f, faceY, w, m, a.faceOf(name, m, val), cur, isCoded)
	}
	for r := 0; r < h && a.ps.top+r < len(lines); r++ {
		li, y := a.ps.top+r, y0+r
		l := lines[li]
		on := li == sel && focus
		switch l.kind {
		case lnNote:
			f.text(1, y, l.text, th.Muted, w-1)
		case lnHead:
			f.text(1, y, l.text, style{fg: th.Pane.fg, bg: th.Base.bg, bold: true}, w-1)
		case lnGroup:
			g := m.groups[l.group]
			bg := th.Base.bg
			if on {
				bg = th.CursorRow.bg
				f.fill(0, y, w, 1, th.CursorRow)
			}
			fold := "▸"
			if a.plugOpen(name, m, l.group) {
				fold = "▾"
			}
			x := f.text(1, y, fold+" "+g.name, style{fg: th.Pane.fg, bg: bg, bold: true}, w-1)
			note := fmt.Sprintf("(%d)", g.count())
			if g.screen {
				note += "  they change the plug-in's own display, not the sound"
			}
			f.text(x+1, y, note, style{fg: th.Muted.fg, bg: bg}, w-x-1)
		case lnCtl:
			indent := 1
			if l.group >= 0 && m.groups[l.group].name != "" {
				indent = 3
			}
			cw := (w - indent) / max(1, l.per) // the Play strip keeps its columns, a last odd control too
			for c, i := range l.ctls {
				d.control(indent+c*cw, y, cw-1, i, on && (len(l.ctls) == 1 || c == a.ps.col))
			}
		case lnGridHead, lnGridRow:
			d.gridLine(y, w, l, on)
		}
	}
}

// plugDraw draws a panel's rows.
type plugDraw struct {
	a     *App
	f     *frame
	m     *plugModel
	name  string
	val   func(i int) (float64, bool)
	coded func(i int) bool // a // set line in the set sets it
}

// control draws one control in w cells at x: its name, what it is, its
// value.
func (d *plugDraw) control(x, y, w, i int, on bool) {
	a, f, th := d.a, d.f, d.a.th
	p := d.m.params[i]
	v, set := d.val(i)
	bg := th.Base.bg
	if on {
		bg = th.CursorRow.bg
		f.fill(x-1, y, w+1, 1, th.CursorRow)
	}
	nw := max(8, min(30, w*4/10))
	const vw = 11
	sw := max(4, min(22, w-nw-vw-2))
	label := p.Name
	ls := style{fg: th.Text.fg, bg: bg}
	if a.isFav(d.name, p.Name) {
		label, ls.bold = "★ "+label, true
	}
	if cc := a.learnt("plugin:" + d.name + "\x1f" + p.Name); cc != "" {
		label += " (" + cc + ")"
	}
	// what the code says of it: it sets it (k rewrites that line with a
	// turn), moves it later (by how much, at which beat), has it move by
	// itself. As much of that as there is room for, the last first to go.
	var marks []string
	if d.coded != nil && d.coded(i) {
		marks = append(marks, a.mark())
	}
	if lm := a.lfoMark(d.name, p.Name); lm != "" {
		marks = append(marks, lm)
	}
	if mv := a.moveMark(d.name, p, v); mv != "" {
		marks = append(marks, mv)
	}
	mark := ""
	for n := len(marks); n > 0 && mark == ""; n-- {
		if m := " " + strings.Join(marks[:n], " "); len([]rune(label))+len([]rune(m)) <= nw {
			mark = m
		}
	}
	if mark == "" && len(marks) > 0 && nw > 6 {
		mark = " " + strings.Fields(marks[0])[0] // its sign at least: // or ~sine
	}
	if mw := len([]rune(mark)); mark != "" {
		lx := f.text(x, y, label, ls, nw-mw)
		f.text(lx, y, mark, style{fg: th.Comment.fg, bg: bg}, mw)
	} else {
		f.text(x, y, label, ls, nw)
	}
	ws := style{fg: th.Muted.fg, bg: bg}
	if set {
		ws = style{fg: th.Pane.fg, bg: bg} // the set has changed this one
	}
	vs := style{fg: ws.fg, bg: bg, bold: set}
	wx := x + nw + 1
	sh := d.m.shapes[p.ID]
	switch {
	case sh.Kind == plugin.Toggle && len(sh.Options) == 2:
		box := "[ ]"
		if sh.Nearest(v) == 1 {
			box = "[x]"
		}
		f.text(wx, y, box, vs, sw)
	case len(sh.Options) > 0:
		cur := sh.Nearest(v)
		room := sw + 1 + vw
		if segments(sh, room) {
			sx := wx
			for k, o := range sh.Options {
				st := style{fg: th.Muted.fg, bg: bg}
				t := " " + o.Label + " "
				if k == cur {
					st, t = style{fg: vs.fg, bg: bg, bold: true}, "["+o.Label+"]"
				}
				sx = f.text(sx, y, t, st, room-(sx-wx))
			}
		} else {
			f.text(wx, y, "‹ "+sh.Options[cur].Label+" ›", vs, room)
		}
	default:
		f.text(wx, y, slider(v, p.Min, p.Max, sw), ws, sw)
		t := []rune(a.valueWords(d.name, d.m, p, v))
		if len(t) > vw {
			t = t[:vw]
		}
		f.text(wx+sw+1+vw-len(t), y, string(t), vs, vw)
	}
}

// segments reports whether a list's values all fit side by side in room
// cells: "-2 -1 [0] +1 +2".
func segments(sh plugin.Shape, room int) bool {
	if len(sh.Options) > 7 {
		return false
	}
	n := 0
	for _, o := range sh.Options {
		n += len([]rune(o.Label)) + 2
	}
	return n <= room
}

// gridGeom is how a grid is laid out in w cells: the width of the row
// names, of a column (its gap included: 8 cells, more when there is
// room), and how many columns show.
func gridGeom(w, cols int) (nameW, colW, shown int) {
	nameW = max(8, min(20, w/4))
	room := w - 4 - nameW
	colW = max(8, min(12, room/max(1, cols)))
	shown = max(1, min(cols, room/colW))
	return nameW, colW, shown
}

// gridLine draws a grid's column names, or one of its rows.
func (d *plugDraw) gridLine(y, w int, l pline, on bool) {
	a, f, th := d.a, d.f, d.a.th
	g := d.m.groups[l.group]
	nameW, gridColW, shown := gridGeom(w, len(g.cols))
	gcol := max(0, min(a.ps.gcol, len(g.cols)-shown))
	bg := th.Base.bg
	if on {
		bg = th.CursorRow.bg
		f.fill(0, y, w, 1, th.CursorRow)
	}
	x0 := 3 + nameW
	if l.kind == lnGridHead {
		for c := 0; c < shown; c++ {
			f.text(x0+c*gridColW, y, fmt.Sprintf("%*s", gridColW-1, g.cols[gcol+c]), style{fg: th.Pane.fg, bg: bg}, gridColW-1)
		}
		if gcol > 0 {
			f.text(x0-2, y, "‹", th.Muted, 1)
		}
		if gcol+shown < len(g.cols) {
			f.text(x0+shown*gridColW, y, "›", th.Muted, 1)
		}
		return
	}
	f.text(3, y, l.text, style{fg: th.Text.fg, bg: bg}, nameW)
	for c := 0; c < shown; c++ {
		col := gcol + c
		i := l.ctls[col]
		if i < 0 {
			continue
		}
		p := d.m.params[i]
		v, set := d.val(i)
		var t string
		if sh := d.m.shapes[p.ID]; sh.Kind == plugin.Toggle && len(sh.Options) == 2 {
			t = "[ ]"
			if sh.Nearest(v) == 1 {
				t = "[x]"
			}
		} else {
			t = a.valueWords(d.name, d.m, p, v)
		}
		r := []rune(t)
		if len(r) > gridColW-1 {
			r = r[:gridColW-1]
		}
		st := style{fg: th.Muted.fg, bg: bg}
		if set {
			st = style{fg: th.Pane.fg, bg: bg}
		}
		if a.isFav(d.name, p.Name) {
			st.bold = true
		}
		if on && col == a.ps.col {
			st = style{fg: th.Title.fg, bg: bg, bold: true, rev: true}
		}
		f.text(x0+c*gridColW, y, fmt.Sprintf("%*s", gridColW-1, string(r)), st, gridColW-1)
	}
}

// ---- keys -----------------------------------------------------------------------

// plugPanelKey is a key on a plug-in's panel, other than Enter on a
// control to type its value (which is asked where the panel is) and
// going back.
func (a *App) plugPanelKey(k key) {
	isRune := func(r rune) bool { return k.kind == kRune && !k.alt && k.r == r }
	name := a.ps.plug
	if isRune('s') {
		a.ps.presets, a.ps.sel, a.ps.top = !a.ps.presets, 0, 0
		return
	}
	if isRune('v') {
		a.ps.noFace = !a.ps.noFace
		return
	}
	if a.ps.presets {
		ps, _ := a.plugPresets()
		switch {
		case k.kind == kUp, k.kind == kDown, k.kind == kPgUp, k.kind == kPgDn, k.kind == kHome, k.kind == kEnd:
			a.ps.sel = moveSel(a.ps.sel, len(ps), k)
		case isRune('p'):
			if p, ok := a.selectedPreset(); ok {
				a.plugs.Preset(name, p.Name)
				a.plugTouched, a.dirty = true, true
				a.auditionPlug(name)
			}
		case isRune('i'), k.kind == kEnter:
			a.insertPreset()
		case isRune('k'):
			a.keepPreset(name)
		}
		return
	}
	if k.alt {
		return
	}
	m := a.plugModel(name)
	if a.ps.curve && a.curveKey(name, m, k) {
		return
	}
	switch {
	case isRune('c'):
		if a.ps.noFace || !faceRoom(a.ps.pw, a.ps.ph+faceH) {
			a.say("no curve is drawn here to take hold of (v shows the face, on a panel 20 rows tall or more)", false)
		} else {
			a.ps.curve, a.ps.handle = true, 0
			a.curveKey(name, m, key{}) // lets go again if this plug-in has no curve
			if !a.ps.curve {
				a.say(name+" has no curve to take hold of", false)
			}
		}
		return
	case isRune('b'):
		a.toggleBypass(name)
		return
	case isRune('a'):
		a.flipAB(name, m)
		return
	}
	lines := a.plugLinesNow(name, m)
	sel := a.plugSel(lines)
	if sel < 0 {
		return
	}
	l := lines[sel]
	step := func(d, n int) { // to the nth line that can have the cursor, in direction d
		at := sel
		for i := sel + d; i >= 0 && i < len(lines) && n > 0; i += d {
			if lines[i].selectable() {
				at = i
				n--
			}
		}
		a.ps.sel = at
	}
	switch {
	case k.kind == kUp:
		step(-1, 1)
	case k.kind == kDown:
		step(1, 1)
	case k.kind == kPgUp:
		step(-1, 10)
	case k.kind == kPgDn:
		step(1, 10)
	case k.kind == kHome:
		step(-1, len(lines))
	case k.kind == kEnd:
		step(1, len(lines))
	case isRune('p'):
		a.auditionPlug(name)
	case isRune('k'):
		a.keepPlugControls(name)
	case isRune('K'):
		a.keepPlugState(name)
	case isRune('t'):
		a.choosePlugKind(name, m)
	case isRune('z'), isRune('Z'):
		for _, g := range m.groups {
			if g.name != "" {
				a.setPlugOpen(name, g.name, isRune('Z'))
			}
		}
		a.ps.sel, a.ps.top = 0, 0
	case k.kind == kTab:
		a.plugTab(m, lines, sel, k.shift)
	case isRune('['), isRune(']'):
		if l.kind == lnGroup {
			return
		}
		d := 1
		if isRune('[') {
			d = -1
		}
		for c := a.ps.col + d; c >= 0 && c < len(l.ctls); c += d {
			if l.ctls[c] >= 0 {
				a.ps.col = c
				break
			}
		}
	case l.kind == lnGroup:
		g := m.groups[l.group]
		open := a.plugOpen(name, m, l.group)
		switch {
		case k.kind == kEnter, isRune(' '):
			a.setPlugOpen(name, g.name, !open)
		case k.kind == kRight:
			a.setPlugOpen(name, g.name, true)
		case k.kind == kLeft:
			a.setPlugOpen(name, g.name, false)
		}
	default:
		i := l.ctls[max(0, min(a.ps.col, len(l.ctls)-1))]
		if i < 0 {
			return
		}
		c := m.params[i]
		switch {
		case k.kind == kRight, isRune('+'), isRune('='):
			a.nudgeCtl(name, m, c, 1, k.shift)
		case k.kind == kLeft, isRune('-'), isRune('_'):
			a.nudgeCtl(name, m, c, -1, k.shift)
		case isRune(' '):
			if sh := m.shapes[c.ID]; len(sh.Options) > 0 {
				a.nudgeCtl(name, m, c, 1, false)
			}
		case isRune('o'), isRune(','), isRune('.'), isRune('<'), isRune('>'):
			a.lfoKey(name, c, k.r)
		case isRune('f'):
			a.toggleFav(name, c)
			a.plugGoto(c.Name)
		case isRune('h'):
			a.togglePlay(name, m, i)
		case isRune('i'):
			a.insertControlOf(name, c)
		case isRune('l'):
			a.learn("plugin:" + name + "\x1f" + c.Name)
		case isRune('L'):
			a.forget("plugin:" + name + "\x1f" + c.Name)
		}
	}
}

// plugEnter is Enter on a panel's line: it folds a group, flips a
// switch, offers a list's values. For a control whose value is typed it
// says which, for the asking to be done where the panel is.
func (a *App) plugEnter() (c plugin.Param, ask bool) {
	name := a.ps.plug
	m := a.plugModel(name)
	lines := a.plugLinesNow(name, m)
	sel := a.plugSel(lines)
	if sel < 0 {
		return c, false
	}
	l := lines[sel]
	if l.kind == lnGroup {
		a.setPlugOpen(name, m.groups[l.group].name, !a.plugOpen(name, m, l.group))
		return c, false
	}
	i := l.ctls[max(0, min(a.ps.col, len(l.ctls)-1))]
	if i < 0 {
		return c, false
	}
	c = m.params[i]
	sh := m.shapes[c.ID]
	switch {
	case sh.Kind == plugin.Toggle && len(sh.Options) == 2:
		a.nudgeCtl(name, m, c, 1, false)
	case len(sh.Options) > 0:
		if a.ctx == nil || !a.inMint { // nowhere to show a list: the next value
			v := a.controlValue(name, c)
			a.setControl(name, c, sh.Options[(sh.Nearest(v)+1)%len(sh.Options)].Value)
			return c, false
		}
		labels := make([]string, len(sh.Options))
		for k, o := range sh.Options {
			labels[k] = o.Label
		}
		if got, ok := a.ctx.Choose(c.Name, labels, name); ok {
			for _, o := range sh.Options {
				if o.Label == got {
					a.setControl(name, c, o.Value)
					break
				}
			}
		}
	default:
		return c, true
	}
	return c, false
}

// plugTab moves to the next page of the Play strip when the cursor is in
// it, else to the next group's heading (back, the previous).
func (a *App) plugTab(m *plugModel, lines []pline, sel int, back bool) {
	d := 1
	if back {
		d = -1
	}
	if lines[sel].group == -1 && len(m.pages) > 1 && a.ps.find == "" {
		a.ps.spage = (a.ps.spage + d + len(m.pages)) % len(m.pages)
		return
	}
	for i := sel + d; i >= 0 && i < len(lines); i += d {
		if lines[i].kind == lnGroup {
			a.ps.sel = i
			return
		}
	}
	if back {
		a.ps.sel = 0 // past the first group: the Play strip
	}
}

// choosePlugKind is t: the person says what kind of plug-in this is.
func (a *App) choosePlugKind(name string, m *plugModel) {
	base := plughost.BaseName(name)
	o := a.plugOverrides()[base]
	const auto = "let susynth decide"
	names := []string{auto}
	for _, k := range archetypes {
		names = append(names, k.name)
	}
	got := ""
	if a.ctx != nil && a.inMint {
		var ok bool
		if got, ok = a.ctx.Choose("What kind of plug-in is "+base+"?", names, "it is shown as: "+m.kind+" · its kind chooses the controls in the Play strip"); !ok {
			return
		}
	} else { // nowhere to show a list: the next kind
		for i, n := range names {
			if n == m.kind {
				got = names[(i+1)%len(names)]
			}
		}
	}
	o.Kind = got
	if got == auto {
		o.Kind = ""
	}
	a.setPlugOverride(base, o)
	a.say(base+" is shown as: "+a.plugModel(name).kind, false)
}

// togglePlay is h: a control goes into the Play strip, or comes out.
func (a *App) togglePlay(name string, m *plugModel, i int) {
	base := plughost.BaseName(name)
	o := a.plugOverrides()[base]
	c := m.params[i].Name
	drop := func(list []string) []string {
		var out []string
		for _, n := range list {
			if n != c {
				out = append(out, n)
			}
		}
		return out
	}
	in := false
	if len(m.pages) > 0 && m.pages[0].name == "Play" {
		for _, k := range m.pages[0].ctls {
			in = in || k == i
		}
	}
	switch {
	case in && a.isFav(name, c):
		a.say(c+" is in the Play strip as a favourite: f takes it out", false)
		return
	case in:
		o.Play = drop(o.Play)
		o.Unplay = append(drop(o.Unplay), c)
		a.say(c+" is out of the Play strip", false)
	default:
		o.Unplay = drop(o.Unplay)
		o.Play = append(drop(o.Play), c)
		a.say(c+" is in the Play strip, for every set", false)
	}
	a.setPlugOverride(base, o)
}

// plugPanelHints is the key line of a plug-in's panel.
func plugPanelHints(presets bool, back string) string {
	if presets {
		return "↑↓ select  p play  ⏎ insert  k keep  s controls  " + back
	}
	return "←→ change  ⏎ type  Tab group  f fav  k keep  a A/B  b bypass  c curve  s presets  " + back
}
