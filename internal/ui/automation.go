package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
)

// The automation editor is a control's moves (// move …) as a curve and a
// list of points in the pane beside the code. Every change is written
// into the move's own line (glicol/automate.go).

// autoPane is the cursor in the automation editor.
type autoPane struct {
	target string // the control shown
	sel    int    // the point
}

const autoHints = "↑↓ point  ←→ value  [ ] beat  o O glide  ⏎ type  n new  x delete  Tab control  a add  Esc back"

// showAutomation (Alt+W) puts the automation editor in the pane and gives
// it the keys.
func (a *App) showAutomation() {
	if a.page != pagePlay {
		a.gotoPage(pagePlay)
	}
	a.setCodeOnly(false)
	a.side, a.tp.focus = sideAutomation, true
	if len(glicol.Parse(a.ed.Text()).Moves) == 0 {
		a.say("automation: this set has no moves yet · a adds a control (level drums) · Alt+w writes the moves you made by hand", false)
		return
	}
	a.say("automation has the keys: ←→ change a point's value, [ ] its beat · Tab the next control · Esc gives them back", false)
}

// autoNow is the set, the control shown and its points, with the cursor
// kept on one of them.
func (a *App) autoNow() (*glicol.Set, []string, []glicol.Move) {
	set := glicol.Parse(a.ed.Text())
	targets := set.Targets()
	p := &a.auto
	if len(targets) == 0 {
		p.target, p.sel = "", 0
		return set, nil, nil
	}
	if !contains(targets, p.target) {
		p.target, p.sel = targets[0], 0
	}
	pts := set.MovesOn(p.target)
	p.sel = max(0, min(p.sel, len(pts)-1))
	return set, targets, pts
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func moveValue(m glicol.Move) string {
	switch m.Kind {
	case "mute":
		if m.Value != 0 {
			return "on"
		}
		return "off"
	case "filter":
		return strconv.FormatFloat(m.Value, 'f', -1, 64) + " Hz"
	}
	return strconv.FormatFloat(m.Value, 'f', -1, 64)
}

var sparks = []rune("▁▂▃▄▅▆▇█")

// autoTitle is what the pane's title bar says beside "Automation": the
// control shown, and which of how many.
func (a *App) autoTitle() string {
	_, targets, _ := a.autoNow()
	if len(targets) == 0 {
		return "no moves yet · a adds a control"
	}
	at := 1
	for i, t := range targets {
		if t == a.auto.target {
			at = i + 1
		}
	}
	return fmt.Sprintf("%s · %d of %d", a.auto.target, at, len(targets))
}

func (a *App) drawAutomation(f *frame, w, h int) {
	th := a.th
	head := style{fg: th.Pane.fg, bg: th.Base.bg, bold: true}
	// the first row is under the pane's title bar, which says the same
	f.text(0, 0, "AUTOMATION · "+a.autoTitle(), head, w)
	_, targets, pts := a.autoNow()
	if len(targets) == 0 {
		f.text(0, 2, "This set has no moves.", th.Muted, w)
		f.text(0, 3, "Alt+W, then a, adds a control: level drums, filter bass,", th.Muted, w)
		f.text(0, 4, "mute keys, mixer volume. Alt+w writes moves made by hand.", th.Muted, w)
		return
	}
	p := &a.auto
	// the curve: the control's value from the first beat to past the last move
	last := 4.0
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, m := range pts {
		last = math.Max(last, m.Beat+m.Over)
		lo, hi = math.Min(lo, m.Value), math.Max(hi, m.Value)
	}
	last = math.Ceil(last/4)*4 + 4
	// as tall as the pane has room for, up to four rows, each in eighths
	tall := max(1, min(4, (h-8)/3))
	top := 2 // the curve's first row; below it the beats, then the list
	if h > top+tall && w > 4 {
		a.autoCurveHit(top, w, tall, last, pts)
		eighths := tall * 8
		for x := 0; x < w; x++ {
			beat := last * float64(x) / float64(w)
			v, ok := glicol.ValueAt(pts, beat)
			if !ok {
				f.put(x, top+tall-1, '·', th.Muted)
				continue
			}
			n := eighths / 2
			if hi > lo {
				n = 1 + int(math.Round((v-lo)/(hi-lo)*float64(eighths-1)))
			}
			for r := 0; r < tall; r++ { // from the bottom row up
				in := min(8, n-8*r)
				if in <= 0 {
					break
				}
				g := '█'
				if in < 8 {
					g = sparks[in-1]
				}
				f.put(x, top+tall-1-r, g, style{fg: th.Pane.fg, bg: th.Base.bg})
			}
		}
		f.text(0, top+tall, fmt.Sprintf("beat 0 … %v (bar %v)", last, last/4+1), th.Muted, w)
	}
	list := top + tall + 2 // the list's heading
	f.text(0, list, "  beat      value          glide", th.Muted, w)
	vis := h - list - 1
	first := trackWindow(0, p.sel, len(pts), vis)
	for r := 0; r < vis && first+r < len(pts); r++ {
		i, y := first+r, list+1+r
		a.autoRowHit(y, w, i)
		m := pts[i]
		st := style{fg: th.Text.fg, bg: th.Base.bg}
		if i == p.sel && a.tp.focus {
			st = th.CursorRow
			f.fill(0, y, w, 1, st)
		}
		glide := "at once"
		if m.Over > 0 {
			glide = "over " + strconv.FormatFloat(m.Over, 'f', -1, 64)
		}
		bar := int(m.Beat/4) + 1
		f.text(0, y, fmt.Sprintf("  %-9s %-14s %-10s bar %d", strconv.FormatFloat(m.Beat, 'f', -1, 64), moveValue(m), glide, bar), st, w)
	}
}

// automated writes a change to a move and, while the set plays, runs it.
func (a *App) automated(r *glicol.Rewrite, err error, said string) bool {
	if err != nil {
		a.say(err.Error(), true)
		return false
	}
	if !r.Changed() {
		return false
	}
	a.rewrite("", r)
	if a.seq != nil && a.seq.Running() {
		a.eval(false)
		said += " · the moves play again from the next bar"
	}
	a.say(said, false)
	return true
}

// nudge is a point's value a step up or down, as its kind goes.
func nudge(m glicol.Move, d int) float64 {
	switch m.Kind {
	case "mute":
		if m.Value != 0 {
			return 0
		}
		return 1
	case "filter": // a quarter of an octave
		return math.Max(20, math.Min(20000, math.Round(m.Value*math.Pow(2, float64(d)/4))))
	case "level":
		return math.Max(0, math.Min(1.5, math.Round((m.Value+0.05*float64(d))*100)/100))
	}
	return math.Round((m.Value+0.05*float64(d))*100) / 100
}

// autoKey is a key while the automation editor has the keys.
func (a *App) autoKey(k key) {
	armed := a.ps.armed
	a.ps.armed = ""
	switch {
	case k.kind == kEsc:
		a.tp.focus = false
		a.say("keys back to the editor", false)
		return
	case k.kind == kCtrl:
		a.ctrlKey(k.r)
		return
	}
	isRune := func(rs string) bool { return k.kind == kRune && !k.alt && strings.ContainsRune(rs, k.r) }
	set, targets, pts := a.autoNow()
	p := &a.auto
	if isRune("a") {
		a.startPrompt("autoadd", "a control to automate (level CHAIN · filter CHAIN · mute CHAIN · mixer volume): ", "level ")
		return
	}
	if len(targets) == 0 {
		return
	}
	m := pts[p.sel]
	set1 := func(m glicol.Move, said string) {
		r, err := set.SetMove(m)
		a.automated(r, err, said)
	}
	switch {
	case k.kind == kUp:
		p.sel = max(p.sel-1, 0)
	case k.kind == kDown:
		p.sel = min(p.sel+1, len(pts)-1)
	case k.kind == kTab:
		i := 0
		for j, t := range targets {
			if t == p.target {
				i = j
			}
		}
		step := 1
		if k.shift {
			step = len(targets) - 1
		}
		p.target, p.sel = targets[(i+step)%len(targets)], 0
		a.say(p.target+": "+strconv.Itoa(len(set.MovesOn(p.target)))+" points", false)
	case k.kind == kLeft || k.kind == kRight:
		d := 1
		if k.kind == kLeft {
			d = -1
		}
		m.Value = nudge(m, d)
		set1(m, p.target+" at beat "+strconv.FormatFloat(m.Beat, 'f', -1, 64)+": "+moveValue(m))
	case isRune("[]{}"):
		d := map[rune]float64{'[': -1, ']': 1, '{': -0.25, '}': 0.25}[k.r]
		m.Beat = math.Max(0, m.Beat+d)
		set1(m, p.target+": the point is at beat "+strconv.FormatFloat(m.Beat, 'f', -1, 64))
		// the cursor stays on the point as it changes place among the others
		for i, o := range glicol.Parse(a.ed.Text()).MovesOn(p.target) {
			if o.Line == m.Line {
				p.sel = i
			}
		}
	case isRune("oO"):
		if m.Kind == "mute" {
			a.say("a mute is on or off at once: it has no glide", false)
			return
		}
		d := 1.0
		if k.r == 'O' {
			d = -1
		}
		m.Over = math.Max(0, m.Over+d)
		said := p.target + ": there at once"
		if m.Over > 0 {
			said = p.target + ": glides there over " + strconv.FormatFloat(m.Over, 'f', -1, 64) + " beats"
		}
		set1(m, said)
	case k.kind == kEnter:
		a.autoLine = m.Line
		was := strconv.FormatFloat(m.Beat, 'f', -1, 64) + " " + strings.TrimSuffix(moveValue(m), " Hz")
		if m.Over > 0 {
			was += " " + strconv.FormatFloat(m.Over, 'f', -1, 64)
		}
		a.startPrompt("autopoint", p.target+": beat, value, and beats to glide: ", was)
	case isRune("n"):
		n := m
		n.Beat, n.Line = m.Beat+4, 0
		r, err := set.AddMove(n)
		if a.automated(r, err, p.target+": a point at beat "+strconv.FormatFloat(n.Beat, 'f', -1, 64)) {
			for i, o := range glicol.Parse(a.ed.Text()).MovesOn(p.target) {
				if o.Beat == n.Beat {
					p.sel = i
				}
			}
		}
	case isRune("x"):
		if a.sure(armed, "move:"+strconv.Itoa(m.Line), "Delete this point?", "x again deletes the point at beat "+strconv.FormatFloat(m.Beat, 'f', -1, 64)+" (^Z brings it back)") {
			r, err := set.DeleteMove(m.Line)
			a.automated(r, err, p.target+": the point is deleted")
		}
	}
}

// autoTyped takes what was typed for a new control, or for a point.
func (a *App) autoTyped(kind, typed string) {
	set := glicol.Parse(a.ed.Text())
	switch kind {
	case "autoadd":
		if strings.TrimSpace(typed) == "" || strings.TrimSpace(typed) == "level" {
			a.say("cancelled", false)
			return
		}
		m, err := glicol.ReadTarget(typed)
		if err != nil {
			a.say(err.Error(), true)
			return
		}
		if (m.Kind == "level" || m.Kind == "filter" || m.Kind == "mute") && !set.Hears(m.Name) {
			a.say("the code has no chain called "+m.Name+" that is heard", true)
			return
		}
		if contains(set.Targets(), m.Target()) {
			a.auto.target, a.auto.sel = m.Target(), 0
			a.say(m.Target()+" has its points already: they are shown", false)
			return
		}
		m.Value = map[string]float64{"level": 1, "filter": 20000, "mute": 0, "mixer": 1, "set": 0.5}[m.Kind]
		r, err := set.AddMove(m)
		if a.automated(r, err, m.Target()+": its first point, at beat 0 · n adds the next") {
			a.auto.target, a.auto.sel = m.Target(), 0
		}
	case "autopoint":
		var m glicol.Move
		found := false
		for _, o := range set.Moves {
			if o.Line == a.autoLine {
				m, found = o, true
			}
		}
		if !found {
			a.say("that point is no longer in the code", true)
			return
		}
		f := strings.Fields(typed)
		if len(f) < 2 || len(f) > 3 {
			a.say("a point is its beat and its value, and beats to glide if it glides: 8 0.5 2", true)
			return
		}
		beat, err := strconv.ParseFloat(f[0], 64)
		if err != nil {
			a.say("a beat is a number: 8, 2.5", true)
			return
		}
		m.Beat, m.Over = beat, 0
		switch {
		case m.Kind == "mute" && (f[1] == "on" || f[1] == "off"):
			m.Value = 0
			if f[1] == "on" {
				m.Value = 1
			}
		case m.Kind == "mute":
			a.say("a mute is on or off", true)
			return
		default:
			v, err := strconv.ParseFloat(f[1], 64)
			if err != nil {
				a.say("a value is a number: 0.5", true)
				return
			}
			m.Value = v
		}
		if len(f) == 3 && m.Kind != "mute" {
			if m.Over, err = strconv.ParseFloat(f[2], 64); err != nil {
				a.say("a glide is a number of beats: 2", true)
				return
			}
		}
		r, err := set.SetMove(m)
		if a.automated(r, err, m.Target()+" at beat "+f[0]+": "+moveValue(m)) {
			for i, o := range glicol.Parse(a.ed.Text()).MovesOn(m.Target()) {
				if o.Line == m.Line { // the cursor stays on the point
					a.auto.sel = i
				}
			}
		}
	}
}
