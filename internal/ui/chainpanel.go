package ui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/instruments"
	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/score"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// The chain panel is everything about one chain in the pane beside the
// code (Alt+C), or a window of its own (Alt+v): what plays it, its level,
// its effects in order, what it sends and ducks under, and how its notes
// are played, with its meter as it plays. It keeps nothing: each row is a
// line of the set, read from the code as it stands, and changing a row
// rewrites that line (songmodel.PartLook), as one edit that ^Z takes back.

// chainPane is the panel's place: the chain it shows, and the row.
type chainPane struct {
	chain string
	under string // the chain the editor's cursor was last seen in
	row   int
	ask   func(string) // what a typed answer is for
	// window is set while a key comes from the panel's own window, where
	// nothing can be asked: Enter steps on where it would open a menu
	window bool
}

type cpKind int

const (
	cpHead cpKind = iota
	cpSound
	cpLevel
	cpFX
	cpAddFX
	cpSend
	cpDuck
	cpArp
	cpArpRate
	cpStrum
	cpFollow
	cpSlide
)

// cpRow is one row of the panel.
type cpRow struct {
	kind  cpKind
	i     int    // the effect, from 0
	bus   string // the bus sent to
	label string
}

const chainHints = "↑↓ row  ←→ change  ⏎ choose or type  ␣ bypass  x take out  < > order  [ ] {part}  u mute  s solo  Esc back"

var (
	arpWays  = []string{"", "up", "down", "updown"}
	arpRates = []struct {
		name string
		step float64
	}{{"", 0}, {"4ths", 1}, {"8ths", 0.5}, {"16ths", 0.25}, {"32nds", 0.125}, {"triplets", 1.0 / 3}}
	followWays = []string{"", "roots", "chords", "tones"}
)

// showChain (Alt+C) puts the chain panel in the pane and gives it the keys.
func (a *App) showChain() {
	if a.page != pagePlay {
		a.gotoPage(pagePlay)
	}
	a.setCodeOnly(false)
	a.side, a.tp.focus, a.cp.under = sideChain, false, ""
	set := a.song()
	name := a.cpChain(set) // the cursor's, before the panel has the keys
	a.tp.focus = true
	if name == "" {
		a.say(a.w("the {part} panel: this set has no {part} that is heard yet"), false)
		return
	}
	a.say(a.w("the {part} panel has the keys: ")+name+a.w(" · [ ] another {part} · Esc gives them back"), false)
}

// cpChain is the chain the panel shows: the one the cursor went into
// last, until the panel has the keys or is given another.
func (a *App) cpChain(set *songmodel.Set) string {
	p := &a.cp
	if !a.tp.focus || a.side != sideChain {
		// it follows the cursor from chain to chain, and is otherwise left
		// where [ and ] put it, from the panel's own window too
		if c, ok := set.PartAt(a.ed.row + 1); ok && set.Hears(c.Name) && c.Name != p.under {
			p.chain, p.under = c.Name, c.Name
		}
	}
	if !set.Hears(p.chain) {
		p.chain = ""
		if len(set.HeardParts()) > 0 {
			p.chain = set.HeardParts()[0]
		}
	}
	return p.chain
}

// chainRows are the panel's rows for a chain.
func chainRows(l songmodel.PartLook) []cpRow {
	rows := []cpRow{{kind: cpSound, label: "Sound"}, {kind: cpLevel, label: "Level"}, {kind: cpHead, label: "EFFECTS"}}
	for i := range l.FX {
		rows = append(rows, cpRow{kind: cpFX, i: i, label: strconv.Itoa(i + 1)})
	}
	rows = append(rows, cpRow{kind: cpAddFX, label: "+"}, cpRow{kind: cpHead, label: "MIX"})
	for _, b := range l.Buses {
		rows = append(rows, cpRow{kind: cpSend, bus: b, label: "Send " + b})
	}
	rows = append(rows, cpRow{kind: cpDuck, label: "Ducks under"}, cpRow{kind: cpHead, label: "NOTES"}, cpRow{kind: cpArp, label: "Arp"})
	if l.Arp != nil {
		rows = append(rows, cpRow{kind: cpArpRate, label: "Arp rate"})
	}
	return append(rows, cpRow{kind: cpStrum, label: "Strum"}, cpRow{kind: cpFollow, label: "Follows"}, cpRow{kind: cpSlide, label: "Slide"})
}

// chainLine is what the pane's title bar says beside "Chain".
func (a *App) chainLine() string {
	set := a.song()
	name := a.cpChain(set)
	if name == "" {
		return a.w("no {part} is heard yet")
	}
	return fmt.Sprintf("%s · %d of %d", name, slices.Index(set.HeardParts(), name)+1, len(set.HeardParts()))
}

func trackNamed(v engine.View, name string) (engine.TrackView, bool) {
	for _, t := range v.Tracks {
		if t.Name == name {
			return t, true
		}
	}
	return engine.TrackView{}, false
}

// soundSaid is what plays a chain, in a few words.
func soundSaid(l songmodel.PartLook) string {
	if l.Plays == nil {
		return "Glicol's own"
	}
	said := l.Plays.Name
	if l.Plays.SFZ && !l.Plays.Voice && !l.Plays.Tone && l.Plays.Slices == nil {
		said = "sfz " + said
	}
	if l.Plays.Preset != "" {
		said += " · " + l.Plays.Preset
	}
	return said
}

func rateName(step float64) string {
	for _, r := range arpRates {
		if math.Abs(r.step-step) < 1e-6 {
			return r.name
		}
	}
	return ""
}

func (a *App) drawChain(f *frame, w, h int, v engine.View) {
	th := a.th
	set := a.song()
	name := a.cpChain(set)
	head := style{fg: th.Pane.fg, bg: th.Base.bg, bold: true}
	if name == "" {
		f.text(0, 0, "CHAIN", head, w)
		line := a.example(lang.ExamplePart, "")
		if line == "" {
			f.text(0, 2, "No "+a.partWord()+" is heard yet.", th.Muted, w)
			f.text(0, 3, "This panel shows one when there is.", th.Muted, w)
			return
		}
		f.text(0, 2, "No "+a.partWord()+" is heard yet: a line like", th.Muted, w)
		f.text(0, 3, "  "+line, th.Text, w)
		f.text(0, 4, "makes one, and this panel then shows it.", th.Muted, w)
		return
	}
	l := set.Look(name)
	rows := chainRows(l)
	p := &a.cp
	p.row = max(0, min(p.row, len(rows)-1))
	for rows[p.row].kind == cpHead {
		p.row++
	}
	// its name in its own colour, and its meter as it plays
	col := style{fg: th.Pane.fg, bg: th.Base.bg, bold: true}
	t, playing := trackNamed(v, name)
	if playing {
		col.fg = th.loopColour(t.ID)
	}
	// the first row is under the pane's title bar, which names the chain
	x := f.text(0, 1, "● ", col, w)
	x += f.text(x, 1, name, col, w-x)
	x += f.text(x, 1, fmt.Sprintf("  %d of %d", slices.Index(set.HeardParts(), name)+1, len(set.HeardParts())), th.Muted, max(w-x, 0))
	if playing {
		mw := min(16, w-x-12)
		if mw >= 6 {
			db := peakDB(t.Meter.Peak)
			lit := int(math.Round((db - meterBottom) / -meterBottom * float64(mw)))
			lit = max(0, min(mw, lit))
			mx := w - mw - 8
			f.text(mx, 1, strings.Repeat("▮", lit), style{fg: a.meterStyle(db).fg, bg: th.Base.bg}, mw)
			f.text(mx+lit, 1, strings.Repeat("▯", mw-lit), th.Muted, mw-lit)
			tag, ts := "", th.Muted
			switch {
			case t.Mute:
				tag, ts = " MUTED", th.MuteTag
			case t.Solo:
				tag, ts = " SOLO", th.SoloTag
			}
			f.text(mx+mw, 1, tag, ts, 8)
		}
	}
	if h > 2 {
		f.text(2, 2, l.Own, th.Muted, w-2)
	}
	const lab = 15
	sw := max(6, min(16, w-lab-12)) // a slider's width
	value := func(r cpRow) (text string, at, n float64, dim bool) {
		switch r.kind {
		case cpSound:
			return soundSaid(l), -1, 0, l.Plays == nil
		case cpLevel:
			db := 0.0
			if l.Gain != nil {
				db = l.Gain.DB
			}
			return fmt.Sprintf("%+g dB", db), db + songmodel.GainLimit, 2 * songmodel.GainLimit, l.Gain == nil
		case cpFX:
			u := l.FX[r.i]
			text = u.Name
			if _, opts, ok := strings.Cut(strings.TrimSpace(set.Lines[u.Line-1]), " through "+u.Name); ok {
				text += strings.TrimSuffix(" "+strings.TrimSpace(opts), " off")
			}
			if u.Off {
				return strings.TrimSpace(text) + "  (bypassed)", -1, 0, true
			}
			return strings.TrimSpace(text), -1, 0, false
		case cpAddFX:
			return "add an effect", -1, 0, true
		case cpSend:
			sd, ok := l.Sends[r.bus]
			return num(sd.Level), sd.Level, 1, !ok
		case cpDuck:
			if l.Duck == nil {
				return "nothing", -1, 0, true
			}
			return l.Duck.Key + "  " + num(l.Duck.Amount), l.Duck.Amount, 1, false
		case cpArp:
			if l.Arp == nil {
				return "off", -1, 0, true
			}
			return l.Arp.How, -1, 0, false
		case cpArpRate:
			if n := rateName(l.Arp.Step); n != "" {
				return n, -1, 0, false
			}
			return "its own rhythm", -1, 0, true
		case cpStrum:
			if l.Strum == nil {
				return "off", 0, 200, true
			}
			return fmt.Sprintf("%g ms %s", l.Strum.Millis, l.Strum.How), l.Strum.Millis, 200, false
		case cpFollow:
			if l.Follow == nil {
				return "off", -1, 0, true
			}
			return "the " + l.Follow.How + " of the chords", -1, 0, false
		case cpSlide:
			if l.Slide == nil {
				return "off", 0, 1, true
			}
			return num(l.Slide.Glide) + " beats", l.Slide.Glide, 1, false
		}
		return "", -1, 0, false
	}
	y := 4
	// the rows that fit, with the cursor's among them
	top := 0
	if room := h - y - 1; room > 0 && p.row >= room {
		top = p.row - room + 1
	}
	for i := top; i < len(rows) && y < h-1; i, y = i+1, y+1 {
		r := rows[i]
		if r.kind == cpHead {
			f.text(0, y, r.label, style{fg: th.Muted.fg, bg: th.Base.bg, bold: true}, w)
			f.text(len(r.label)+1, y, strings.Repeat("─", max(0, w-len(r.label)-1)), th.Muted, w)
			continue
		}
		sel := i == p.row
		ls := style{fg: th.Text.fg, bg: th.Base.bg}
		if sel && a.tp.focus {
			ls = style{fg: th.Pane.fg, bg: th.Base.bg, bold: true, rev: true}
			f.fill(1, y, lab-1, 1, ls)
		} else if sel {
			ls.fg = th.Pane.fg
		}
		f.text(2, y, r.label, ls, lab-3)
		text, at, n, dim := value(r)
		vs := style{fg: th.Text.fg, bg: th.Base.bg}
		if dim {
			vs = th.Muted
		}
		vx := lab + 1
		if at >= 0 && n > 0 {
			ss := style{fg: col.fg, bg: th.Base.bg}
			if dim {
				ss = th.Muted
			}
			f.text(vx, y, slider(at, 0, n, sw), ss, sw)
			vx += sw + 1
		}
		f.text(vx, y, text, vs, w-vx)
		a.cpRowHit(0, y, w, i)
	}
	if h > 4 {
		f.text(0, h-1, a.cpHint(rows[p.row], l), th.Muted, w)
	}
}

// cpHint says what the keys do on a row.
func (a *App) cpHint(r cpRow, l songmodel.PartLook) string {
	switch r.kind {
	case cpSound:
		return "⏎ choose what plays it · ←→ step"
	case cpLevel:
		return "←→ 1 dB · Shift 6 · ⏎ type · x 0"
	case cpFX:
		return "␣ bypass · < > order · ⏎ options · x out"
	case cpAddFX:
		return "⏎ choose an effect to add"
	case cpSend:
		return "←→ how much goes to " + r.bus + " · x none"
	case cpDuck:
		if l.Duck == nil {
			return a.w("⏎ choose the {part} it makes room for")
		}
		return a.w("←→ how far down · ⏎ {part} · x stop")
	case cpArp:
		return "←→ up, down, updown or off"
	case cpArpRate:
		return "←→ how fast the arpeggio goes"
	case cpStrum:
		return "←→ 5 ms · ⏎ up, down, alternate · x off"
	case cpFollow:
		return a.w("←→ roots, chords or tones of {//} chords")
	case cpSlide:
		return "←→ how long each note glides · x off"
	}
	return ""
}

// cpPut writes a row's line and says so; a line about other chains too is
// left where it is.
func (a *App) cpPut(l songmodel.PartLook, have int, text, said string) {
	if have > 0 && l.Shared[have] {
		a.say(fmt.Sprintf(a.w("line %d says that of other {parts} too: change it there, or give %s a line of its own"), have, l.Name), true)
		return
	}
	r := a.rewriting()
	r.PutLine(have, l.Name, text)
	a.arranged(r, nil, l.Name+": "+said)
}

// look is what the set says of a chain as it stands now: a question may
// have been open while something else changed the set, and the lines
// counted before it are then not the lines they were.
func (a *App) look(name string) songmodel.PartLook { return a.song().Look(name) }

func lineOf[T any](p *T, line func(*T) int) int {
	if p == nil {
		return 0
	}
	return line(p)
}

func ruleLine(r *score.Rule) int { return lineOf(r, func(r *score.Rule) int { return r.Line }) }

// soundChoices are what can play a chain here: Glicol's own sound (""),
// the voice, the instruments installed and the plug-ins found.
func (a *App) soundChoices(l songmodel.PartLook) []string {
	out := []string{"", "voice ah", "voice choir oo ah", "tone sine", "tone bell decay 1200", "tone saw detune 12"}
	for _, i := range instruments.Catalogue {
		if _, ok := i.Path(); ok {
			out = append(out, "sfz "+i.Name)
		}
	}
	if a.plugs != nil {
		for _, p := range a.plugs.Found() {
			if p.Kind != plugin.Effect {
				out = append(out, p.Name)
			}
		}
	}
	if now := playsText(l); !slices.Contains(out, now) {
		out = append(out, now)
	}
	return out
}

// playsText is what follows "plays" on a chain's line.
func playsText(l songmodel.PartLook) string {
	if l.Plays == nil {
		return ""
	}
	text := l.Plays.Name
	if l.Plays.SFZ && !l.Plays.Voice && !l.Plays.Tone && l.Plays.Slices == nil {
		text = "sfz " + text
	}
	if l.Plays.Preset != "" {
		text += " preset " + l.Plays.Preset
	}
	return text
}

func (a *App) cpSetSound(l songmodel.PartLook, what string) {
	l = a.look(l.Name)
	text, said := "", a.w("{Lang}'s own sound")
	if what != "" {
		text, said = l.Name+" plays "+what, "plays "+what
	}
	a.cpPut(l, lineOf(l.Plays, func(u *songmodel.PlugUse) int { return u.Line }), text, said)
}

// fxChoices are the effects a chain can go through here.
func (a *App) fxChoices() []string {
	var out []string
	if fx, ok := lang.As[lang.FXNamer](a.language()); ok {
		out = fx.FXNames()
	}
	if a.plugs != nil {
		for _, p := range a.plugs.Found() {
			if p.Kind == plugin.Effect {
				out = append(out, p.Name)
			}
		}
	}
	return out
}

func cycle[T comparable](all []T, now T, d int) T {
	i := max(slices.Index(all, now), 0)
	return all[((i+d)%len(all)+len(all))%len(all)]
}

func stepped(v, by, lo, hi float64) float64 {
	to := math.Round((v+by)/math.Abs(by)) * math.Abs(by)
	return math.Max(lo, math.Min(hi, math.Round(to*1000)/1000))
}

// cpChange is ←→ on a row: d is -1 or 1, big with Shift.
func (a *App) cpChange(l songmodel.PartLook, r cpRow, d int, big bool) {
	f := float64(d)
	switch r.kind {
	case cpSound:
		a.cpSetSound(l, cycle(a.soundChoices(l), playsText(l), d))
	case cpLevel:
		db := 0.0
		if l.Gain != nil {
			db = l.Gain.DB
		}
		if big {
			f *= 6
		}
		a.cpSetLevel(l, math.Max(-songmodel.GainLimit, math.Min(songmodel.GainLimit, math.Round(db+f))))
	case cpSend:
		a.cpSetSend(l, r.bus, stepped(l.Sends[r.bus].Level, 0.05*f, 0, 1))
	case cpDuck:
		if l.Duck == nil {
			a.say(a.w("Enter chooses the {part} ")+l.Name+" makes room for", false)
			return
		}
		a.cpSetDuck(l, l.Duck.Key, stepped(l.Duck.Amount, 0.05*f, 0.05, 1))
	case cpArp:
		how := ""
		if l.Arp != nil {
			how = l.Arp.How
		}
		step := 0.0
		if l.Arp != nil {
			step = l.Arp.Step
		}
		a.cpSetArp(l, cycle(arpWays, how, d), step)
	case cpArpRate:
		names := make([]string, len(arpRates))
		for i, x := range arpRates {
			names[i] = x.name
		}
		next := cycle(names, rateName(l.Arp.Step), d)
		for _, x := range arpRates {
			if x.name == next {
				a.cpSetArp(l, l.Arp.How, x.step)
			}
		}
	case cpStrum:
		ms, how := 0.0, "up"
		if l.Strum != nil {
			ms, how = l.Strum.Millis, l.Strum.How
		}
		a.cpSetStrum(l, stepped(ms, 5*f, 0, 200), how)
	case cpFollow:
		how := ""
		if l.Follow != nil {
			how = l.Follow.How
		}
		how = cycle(followWays, how, d)
		text, said := "", "its notes as they are written"
		if how != "" {
			text, said = l.Name+" follows "+how, "follows the "+how+" of the chords"
		}
		a.cpPut(l, ruleLine(l.Follow), text, said)
	case cpSlide:
		g := 0.0
		if l.Slide != nil {
			g = l.Slide.Glide
		}
		a.cpSetSlide(l, stepped(g, 0.05*f, 0, 4))
	default:
		a.say(a.cpHint(r, l), false)
	}
}

func (a *App) cpSetLevel(l songmodel.PartLook, db float64) {
	l = a.look(l.Name)
	text := ""
	if db != 0 {
		text = fmt.Sprintf("%s gain %+g dB", l.Name, db)
	}
	a.cpPut(l, lineOf(l.Gain, func(g *songmodel.Gain) int { return g.Line }), text, fmt.Sprintf("%+g dB", db))
}

func (a *App) cpSetSend(l songmodel.PartLook, bus string, level float64) {
	l = a.look(l.Name)
	text, said := "", "nothing to "+bus
	if level > 0 {
		text, said = fmt.Sprintf("%s sends %s to %s", l.Name, num(level), bus), num(level)+" of it to "+bus
	}
	have := 0
	if sd, ok := l.Sends[bus]; ok {
		have = sd.Line
	}
	a.cpPut(l, have, text, said)
}

func (a *App) cpSetDuck(l songmodel.PartLook, key string, amount float64) {
	l = a.look(l.Name)
	text, said := "", "ducks under nothing"
	if key != "" {
		text = fmt.Sprintf("%s ducks under %s %s", l.Name, key, num(amount))
		if l.Duck != nil && l.Duck.Release > 0 {
			text += " release " + num(l.Duck.Release)
		}
		said = "ducks under " + key + " by " + num(amount)
	}
	a.cpPut(l, lineOf(l.Duck, func(d *songmodel.Duck) int { return d.Line }), text, said)
}

func (a *App) cpSetArp(l songmodel.PartLook, how string, beats float64) {
	l = a.look(l.Name)
	text, said := "", "no arpeggio"
	if how != "" {
		text = l.Name + " arp " + how
		if n := rateName(beats); n != "" {
			text += " " + n
		}
		if l.Arp != nil && l.Arp.Octaves > 1 {
			text += fmt.Sprintf(" %d octaves", l.Arp.Octaves)
		}
		said = strings.TrimPrefix(text, l.Name+" ")
	}
	a.cpPut(l, ruleLine(l.Arp), text, said)
}

func (a *App) cpSetStrum(l songmodel.PartLook, ms float64, how string) {
	l = a.look(l.Name)
	text, said := "", "no strum"
	if ms > 0 {
		text = fmt.Sprintf("%s strum %gms", l.Name, ms)
		if how != "" && how != "up" {
			text += " " + how
		}
		said = strings.TrimPrefix(text, l.Name+" ")
	}
	a.cpPut(l, ruleLine(l.Strum), text, said)
}

func (a *App) cpSetSlide(l songmodel.PartLook, beats float64) {
	l = a.look(l.Name)
	text, said := "", "no slide"
	if beats > 0 {
		text = l.Name + " slide " + num(beats)
		said = "each note slides for " + num(beats) + " beats"
	}
	a.cpPut(l, ruleLine(l.Slide), text, said)
}

// cpAsk asks for a row's value typed.
func (a *App) cpAsk(label, initial string, then func(string)) {
	if a.cp.window {
		a.say("that is typed in the main window (Alt+C)", false)
		return
	}
	a.cp.ask = then
	a.startPrompt("chainpanel", label, initial)
}

// cpPick asks which of several, in a menu; in the panel's own window,
// where nothing can be asked, it steps to the next.
func (a *App) cpPick(title, hint string, all []string, now string, said func(string) string, then func(string)) {
	if a.cp.window {
		then(cycle(all, now, 1))
		return
	}
	items := make([]keyChoice, 0, len(all))
	for _, c := range all {
		items = append(items, keyChoice{label: said(c), now: c == now, bare: len(all) > 9, do: func() { then(c) }})
	}
	a.openPick(title, hint, items, func() {
		a.cp.ask = then
		a.startPrompt("chainpanel", strings.ToLower(title)+": ", now)
	})
}

// cpEnter is Enter on a row.
func (a *App) cpEnter(set *songmodel.Set, l songmodel.PartLook, r cpRow) {
	number := func(label string, now float64, then func(float64)) {
		a.cpAsk(label, num(now), func(s string) {
			v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "dB")), 64)
			if err != nil || math.IsNaN(v) {
				a.say("a number, like "+num(now), true)
				return
			}
			then(v)
		})
	}
	switch r.kind {
	case cpSound:
		a.cpPick("What plays "+l.Name, "↑↓ and Enter · Esc cancels", a.soundChoices(l), playsText(l), func(c string) string {
			if c == "" {
				return a.w("{Lang}'s own sound: ") + l.Own
			}
			return c
		}, func(c string) { a.cpSetSound(l, c) })
	case cpLevel:
		db := 0.0
		if l.Gain != nil {
			db = l.Gain.DB
		}
		number(l.Name+"'s gain in dB (-24 to 24): ", db, func(v float64) {
			a.cpSetLevel(l, math.Max(-songmodel.GainLimit, math.Min(songmodel.GainLimit, v)))
		})
	case cpFX:
		u := l.FX[r.i]
		_, opts, _ := strings.Cut(strings.TrimSpace(set.Lines[u.Line-1]), " through ")
		a.cpAsk(l.Name+" through: ", opts, func(s string) {
			now := a.look(l.Name)
			switch s = strings.TrimSpace(s); {
			case s == "":
			case r.i >= len(now.FX) || now.FX[r.i].Name != u.Name:
				a.say("that effect is no longer there", true)
			default:
				a.cpPut(now, now.FX[r.i].Line, l.Name+" through "+s, "through "+s)
			}
		})
	case cpAddFX:
		if a.cp.window {
			a.say("an effect is added in the main window (Alt+C)", false)
			return
		}
		a.cpPick("An effect for "+l.Name, "↑↓ and Enter, or type to filter · Esc cancels", a.fxChoices(), "", func(c string) string { return c },
			func(c string) {
				if c = strings.TrimSpace(c); c != "" {
					a.cpPut(l, 0, l.Name+" through "+c, "through "+c)
				}
			})
	case cpSend:
		number("how much of "+l.Name+" goes to "+r.bus+" (0 to 1): ", l.Sends[r.bus].Level, func(v float64) {
			a.cpSetSend(l, r.bus, math.Max(0, math.Min(1, v)))
		})
	case cpDuck:
		others := []string{""}
		for _, c := range set.HeardParts() {
			if c != l.Name {
				others = append(others, c)
			}
		}
		now, amount := "", 0.5
		if l.Duck != nil {
			now, amount = l.Duck.Key, l.Duck.Amount
		}
		a.cpPick(l.Name+" ducks under", a.w("the {part} it makes room for · Esc cancels"), others, now, func(c string) string {
			if c == "" {
				return "nothing"
			}
			return c
		}, func(c string) { a.cpSetDuck(l, strings.TrimSpace(c), amount) })
	case cpStrum:
		ms, how := 20.0, "up"
		if l.Strum != nil {
			ms, how = l.Strum.Millis, l.Strum.How
		}
		a.cpSetStrum(l, ms, cycle([]string{"up", "down", "alternate"}, how, 1))
	case cpSlide:
		g := 0.1
		if l.Slide != nil {
			g = l.Slide.Glide
		}
		number("beats each note of "+l.Name+" slides for (0 to 4): ", g, func(v float64) { a.cpSetSlide(l, math.Max(0, math.Min(4, v))) })
	default:
		a.cpChange(l, r, 1, false)
	}
}

// cpBypass has an effect go by, or come back.
func (a *App) cpBypass(l songmodel.PartLook, u songmodel.PlugUse) {
	if l.Shared[u.Line] {
		a.cpPut(l, u.Line, "", "") // says why not
		return
	}
	rw := a.rewriting()
	rw.BypassFX(u)
	a.arranged(rw, nil, l.Name+": "+u.Name+map[bool]string{true: " is back", false: " is bypassed"}[u.Off])
}

// cpClear is x on a row: its line is taken out.
func (a *App) cpClear(l songmodel.PartLook, r cpRow) {
	switch r.kind {
	case cpSound:
		a.cpSetSound(l, "")
	case cpLevel:
		a.cpSetLevel(l, 0)
	case cpFX:
		a.cpPut(l, l.FX[r.i].Line, "", "no longer through "+l.FX[r.i].Name)
	case cpSend:
		a.cpSetSend(l, r.bus, 0)
	case cpDuck:
		a.cpSetDuck(l, "", 0)
	case cpArp, cpArpRate:
		a.cpSetArp(l, "", 0)
	case cpStrum:
		a.cpSetStrum(l, 0, "")
	case cpFollow:
		a.cpPut(l, ruleLine(l.Follow), "", "its notes as they are written")
	case cpSlide:
		a.cpSetSlide(l, 0)
	}
}

// chainKey is a key while the chain panel has the keys.
func (a *App) chainKey(k key) {
	switch {
	case k.kind == kEsc:
		a.tp.focus = false
		a.say("keys back to the editor", false)
		return
	case k.kind == kCtrl:
		a.ctrlKey(k.r)
		return
	}
	set := a.song()
	name := a.cpChain(set)
	if name == "" {
		return
	}
	l := set.Look(name)
	rows := chainRows(l)
	p := &a.cp
	p.row = max(0, min(p.row, len(rows)-1))
	isRune := func(rs string) bool { return k.kind == kRune && !k.alt && strings.ContainsRune(rs, k.r) }
	move := func(d int) {
		for i := p.row + d; i >= 0 && i < len(rows); i += d {
			if rows[i].kind != cpHead {
				p.row = i
				return
			}
		}
	}
	r := rows[p.row]
	switch {
	case k.kind == kUp:
		move(-1)
	case k.kind == kDown:
		move(1)
	case k.kind == kLeft:
		a.cpChange(l, r, -1, k.shift)
	case k.kind == kRight:
		a.cpChange(l, r, 1, k.shift)
	case k.kind == kEnter:
		a.cpEnter(set, l, r)
	case isRune("[]"):
		p.chain = cycle(set.HeardParts(), name, upDown(int(k.r)-'\\', 1, -1))
		p.row = 0
		if !p.window {
			a.gotoLoop(p.chain) // the code follows
		}
	case isRune("x"):
		a.cpClear(l, r)
	case isRune(" ") && r.kind == cpFX:
		a.cpBypass(l, l.FX[r.i])
	case isRune("<>") && r.kind == cpFX:
		j := r.i + upDown(int(k.r)-'=', 1, -1)
		if j < 0 || j >= len(l.FX) {
			return
		}
		for _, line := range []int{l.FX[r.i].Line, l.FX[j].Line} {
			if l.Shared[line] { // moved, it would move for the other chains too
				a.cpPut(l, line, "", "")
				return
			}
		}
		rw := a.rewriting()
		rw.SwapLines(l.FX[r.i].Line, l.FX[j].Line)
		if a.arranged(rw, nil, fmt.Sprintf("%s: %s is effect %d", name, l.FX[r.i].Name, j+1)) {
			move(j - r.i)
		}
	case isRune("us"):
		t, ok := trackNamed(a.eng.Snapshot(), name)
		switch {
		case !ok:
			a.say(name+" is not playing: run the set (^E) to mute or solo it", false)
		case k.r == 'u':
			a.eng.ToggleMute(t.ID)
		case t.Solo:
			a.eng.SetSolo(0)
		default:
			a.eng.SetSolo(t.ID)
		}
	}
}

// cpRowHit makes a row clickable: a click chooses it and gives the panel
// the keys, a double click is Enter, and the wheel is ←→.
func (a *App) cpRowHit(x, y, w, row int) {
	a.onHit(x, y, w, 1, func(e mouseEv) bool {
		d := e.wheel()
		if d == 0 && e.btn != mLeft && e.btn != mRight {
			return false
		}
		a.cp.row = row
		switch {
		case d != 0:
			a.chainKey(kk(upDown(d, kRight, kLeft)))
		case e.btn == mLeft && e.clicks == 2:
			a.chainKey(kk(kEnter))
		}
		return true
	})
}
