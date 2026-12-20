package ui

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/plugin"
)

// How a plug-in's controls are laid out. One layout serves every plug-in:
// a Play strip of up to eight controls, then groups that fold, and a
// group whose parts repeat (operators, bands, oscillators) as a grid, a
// column for each part. What fills it comes from what the plug-in says of
// itself: its kind (an archetype) chooses the Play strip, and its own
// groups, or failing those its controls' names, make the groups.

// archetype is a kind of plug-in: how it is recognised, and the controls
// that matter most in it, each a list of names to look for, best first.
type archetype struct {
	name   string
	feats  []string // the plug-in's features or sub-categories, lower case
	words  []string // words in the plug-in's own name
	heroes [][]string
}

// archetypes, most particular first: the first that fits is taken.
var archetypes = []archetype{
	{"FM synth", []string{"fm"}, []string{"dexed", "fm"},
		[][]string{{"algorithm"}, {"feedback"}, {"cutoff"}, {"resonance"}, {"transpose"}, {"output", "volume", "level"}}},
	{"drum machine", []string{"drum", "drum-machine"}, []string{"drum"},
		[][]string{{"volume", "master", "level"}, {"tune", "pitch"}, {"decay"}, {"pan"}}},
	{"sampler", []string{"sampler"}, []string{"sampler", "sfz", "sfizz"},
		[][]string{{"volume", "gain", "level"}, {"pan"}, {"attack"}, {"release"}, {"tune", "transpose"}}},
	{"synth", []string{"synthesizer", "synth", "virtual analog", "instrument"}, []string{"synth"},
		[][]string{{"cutoff", "filter1 frequency", "filter 1 frequency", "filter frequency"}, {"resonance"}, {"attack"}, {"decay"},
			{"sustain"}, {"release"}, {"glide", "portamento"}, {"master", "volume", "output", "level"}}},
	{"reverb", []string{"reverb"}, []string{"reverb", "verb"},
		[][]string{{"mix", "dry level", "dry"}, {"wet", "late level"}, {"size"}, {"decay", "time"}, {"predelay", "pre-delay", "delay"},
			{"damp", "high cut"}, {"width"}, {"early level"}}},
	{"delay", []string{"delay"}, []string{"delay", "echo"},
		[][]string{{"time", "delay"}, {"feedback"}, {"mix", "wet"}, {"dry"}, {"cutoff", "filter", "low cut"}, {"tempo", "sync"}}},
	{"EQ", []string{"equalizer", "eq"}, []string{"equalizer", " eq"},
		[][]string{{"output gain", "output"}, {"input gain"}}},
	{"gate", []string{"gate"}, []string{"gate"},
		[][]string{{"curve threshold", "threshold"}, {"max gate close", "reduction", "range", "depth"}, {"attack time", "attack"}, {"hold"},
			{"release time", "release"}, {"hysteresis"}, {"makeup"}}},
	{"expander", []string{"expander"}, []string{"expander"},
		[][]string{{"attack threshold", "threshold"}, {"ratio"}, {"attack time", "attack"}, {"release time", "release"}, {"knee"}, {"makeup"}, {"mode"}}},
	{"limiter", []string{"limiter"}, []string{"limiter", "maxim"},
		[][]string{{"threshold"}, {"ceiling"}, {"release time", "release"}, {"attack time", "attack"}, {"lookahead"}, {"knee"}, {"input gain"}, {"output gain"}}},
	{"dynamics", []string{"compressor", "dynamics", "transient-shaper", "de-esser"},
		[]string{"compressor"},
		[][]string{{"attack threshold", "threshold"}, {"ratio"}, {"attack time", "attack"}, {"release time", "release"}, {"makeup"}, {"knee"}, {"mode"}}},
	{"distortion", []string{"distortion"}, []string{"clip", "distort", "satur", "drive"},
		[][]string{{"drive", "threshold"}, {"shape", "type", "function", "mode"}, {"tone"}, {"mix"}, {"output gain", "output"}}},
	{"modulation effect", []string{"chorus", "flanger", "phaser", "tremolo", "modulation"}, []string{"chorus", "flanger", "phaser", "tremolo"},
		[][]string{{"rate"}, {"depth"}, {"feedback"}, {"mix", "wet"}}},
	{"filter", []string{"filter"}, []string{"filter"},
		[][]string{{"cutoff", "frequency"}, {"resonance", "q"}, {"type", "mode"}, {"mix"}}},
	{"pitch shifter", []string{"pitch-shifter", "pitch shifter", "pitch-correction"}, []string{"pitch"},
		[][]string{{"ratio", "pitch", "semitones", "shift"}, {"window", "grain"}, {"blur"}, {"mix", "xfade"}}},
	{"stereo", []string{"panner", "auto-pan", "stereo-imager"}, []string{" pan", "panner", "imager", "widener"},
		[][]string{{"width"}, {"frequency", "rate", "speed"}, {"pan", "balance"}, {"mix"}}},
	{"utility", []string{"utility", "mixing", "tools"}, nil, nil},
	{"plug-in", nil, nil, nil}, // nothing fits: favourites, then the first controls
}

func archetypeNamed(name string) archetype {
	for _, a := range archetypes {
		if a.name == name {
			return a
		}
	}
	return archetypes[len(archetypes)-1]
}

// classify is the archetype a plug-in fits: by what it says it is, then by
// its name, then by what it does.
func classify(name string, instrument bool, feats []string, params []plugin.Param) string {
	has := map[string]bool{}
	for _, f := range feats {
		has[strings.ToLower(strings.TrimSpace(f))] = true
	}
	lname := " " + strings.ToLower(name)
	// operators and an algorithm: FM, whatever it calls itself
	ops, alg := map[string]bool{}, false
	for _, p := range params {
		l := strings.ToLower(p.Name)
		if m := opRe.FindString(l); m != "" {
			ops[m] = true
		}
		alg = alg || strings.Contains(l, "algorithm")
	}
	if alg && len(ops) >= 4 {
		return archetypes[0].name
	}
	// What it says it is; then its name; and only then "a synth", which
	// samplers and drum machines say they are too.
	for pass := 0; pass < 3; pass++ {
		for _, a := range archetypes {
			general := a.name == "synth"
			switch {
			case pass == 1:
				for _, w := range a.words {
					if strings.Contains(lname, w) {
						return a.name
					}
				}
			case general == (pass == 2):
				for _, f := range a.feats {
					if has[f] && f != "instrument" {
						return a.name
					}
				}
			}
		}
	}
	switch {
	case instrument || has["instrument"]:
		return "synth"
	case len(params) <= 8:
		return "utility"
	}
	return "plug-in"
}

var opRe = regexp.MustCompile(`^op ?[1-9]\b`)

// plugGroup is a group of controls: a list, or a grid when it has cols.
type plugGroup struct {
	name   string
	ctls   []int    // a list: the controls, by their place in the model
	cols   []string // a grid: its parts' names
	rows   []string // and the controls each part has
	cells  [][]int  // [row][col]: the control there, -1 for none
	screen bool     // controls that only change the plug-in's own display
}

func (g *plugGroup) grid() bool { return len(g.cols) > 0 }

func (g *plugGroup) count() int {
	if !g.grid() {
		return len(g.ctls)
	}
	n := 0
	for _, r := range g.cells {
		for _, c := range r {
			if c >= 0 {
				n++
			}
		}
	}
	return n
}

// plugPage is a page of the Play strip.
type plugPage struct {
	name string
	ctls []int
}

// plugModel is a plug-in's controls, laid out.
type plugModel struct {
	kind   string // its archetype
	src    string // where the layout came from, for the header
	params []plugin.Param
	shapes map[uint32]plugin.Shape
	pages  []plugPage
	groups []plugGroup
	flat   bool    // few controls: no groups, one list
	tune   *tuning // what is known of it by hand, or nil
}

// plugOverride is what the person has changed of a plug-in's layout.
type plugOverride struct {
	Kind   string   `json:"type,omitempty"`
	Play   []string `json:"play,omitempty"`   // controls put in the Play strip
	Unplay []string `json:"unplay,omitempty"` // and taken out of it
}

// flatMax is the most controls a plug-in has with no groups.
const flatMax = 20

var screenRe = regexp.MustCompile(`(?i)\b(visibility|graph|analysis|inspect\w*|zoom|fft|meter\w*)\b`)

// buildModel lays out a plug-in's controls.
func buildModel(name string, instrument bool, params []plugin.Param, desc plugin.Desc, fav func(string) bool, over plugOverride) *plugModel {
	return buildModelBy(name, "", instrument, params, desc, fav, over)
}

// buildModelBy lays out the controls of a plug-in by maker (its vendor
// and identifier, which tell whose it is when its name does not).
func buildModelBy(name, maker string, instrument bool, params []plugin.Param, desc plugin.Desc, fav func(string) bool, over plugOverride) *plugModel {
	m := &plugModel{shapes: desc.Shapes, tune: tuningOf(name, maker)}
	for _, p := range params {
		if p.Flags&(plugin.FlagHidden|plugin.FlagReadOnly) == 0 {
			m.params = append(m.params, p)
		}
	}
	m.kind = classify(name, instrument, desc.Features, m.params)
	if m.tune != nil && m.tune.kind != "" {
		m.kind = m.tune.kind
	}
	if over.Kind != "" {
		m.kind = archetypeNamed(over.Kind).name
	}
	byID := map[uint32]int{}
	var screen, rest []int
	for i, p := range m.params {
		byID[p.ID] = i
		if screenRe.MatchString(p.Name) {
			screen = append(screen, i)
		} else {
			rest = append(rest, i)
		}
	}
	// The Play strip: the person's own choices, then the archetype's
	// controls where the plug-in gives no pages of its own.
	var play []int
	in := map[int]bool{}
	add := func(i int) {
		if !in[i] && len(play) < 8 {
			in[i] = true
			play = append(play, i)
		}
	}
	for _, i := range rest {
		if fav(m.params[i].Name) {
			add(i)
		}
	}
	for _, n := range over.Play {
		for _, i := range rest {
			if m.params[i].Name == n {
				add(i)
			}
		}
	}
	out := map[string]bool{}
	for _, n := range over.Unplay {
		out[n] = true
	}
	if m.tune != nil { // a strip tuned by hand comes before the kind's, and before the plug-in's own pages
		for _, n := range m.tune.play {
			for _, i := range rest {
				if strings.ToLower(m.params[i].Name) == n && !out[m.params[i].Name] {
					add(i)
				}
			}
		}
	}
	if len(desc.Pages) == 0 {
		a := archetypeNamed(m.kind)
		if a.name == "utility" || len(rest) <= 8 {
			for _, i := range rest {
				if !out[m.params[i].Name] {
					add(i)
				}
			}
		}
		for _, i := range pickHeroes(m.params, rest, a.heroes) {
			if !out[m.params[i].Name] {
				add(i)
			}
		}
	}
	if len(play) > 0 {
		m.pages = append(m.pages, plugPage{"Play", play})
	}
	for _, pg := range desc.Pages {
		p := plugPage{name: pg.Name}
		if pg.Name == "" {
			p.name = pg.Section
		}
		for _, id := range pg.Params {
			if i, ok := byID[id]; ok {
				p.ctls = append(p.ctls, i)
			}
		}
		if len(p.ctls) > 0 {
			m.pages = append(m.pages, p)
		}
	}
	m.flat = len(rest) <= flatMax
	switch {
	case len(desc.Pages) > 0:
		m.src = "pages from the plug-in"
	case m.flat:
	default:
		m.src = "groups from names"
	}
	if m.flat {
		shown := map[int]bool{} // on the Play strip's first page, the person's or the plug-in's
		if len(m.pages) > 0 {
			for _, i := range m.pages[0].ctls {
				shown[i] = true
			}
		}
		var list []int
		for _, i := range rest {
			if !shown[i] {
				list = append(list, i)
			}
		}
		if len(list) > 0 {
			m.groups = append(m.groups, plugGroup{ctls: list})
		}
	} else {
		var own bool
		m.groups, own = groupControls(m.params, rest, m.kind == "EQ")
		if own && len(desc.Pages) == 0 {
			m.src = "groups from the plug-in"
		}
	}
	if len(screen) > 0 {
		m.groups = append(m.groups, plugGroup{name: "Screen only", ctls: screen, screen: true})
	}
	return m
}

// header is the line over a plug-in's controls: what it was taken to be.
func (m *plugModel) header(name string) string {
	s := name + " · " + m.kind
	if m.src != "" {
		s += " · " + m.src
	}
	if m.tune != nil {
		s += " · tuned by hand"
	}
	return fmt.Sprintf("%s · %d controls", s, len(m.params))
}

// pickHeroes finds an archetype's controls among idx by name: for each,
// the first name to look for that any control has; of those, the shortest.
func pickHeroes(params []plugin.Param, idx []int, heroes [][]string) []int {
	used := map[int]bool{}
	var out []int
	for _, wants := range heroes {
		best := -1
		for _, w := range wants {
			for _, i := range idx {
				n := strings.ToLower(params[i].Name)
				if used[i] || !hasWord(n, w) {
					continue
				}
				if best < 0 || len(n) < len(params[best].Name) {
					best = i
				}
			}
			if best >= 0 {
				break
			}
		}
		if best >= 0 {
			used[best] = true
			out = append(out, best)
		}
	}
	return out
}

// hasWord reports whether s has w starting at the start of a word.
func hasWord(s, w string) bool {
	for at := 0; ; {
		k := strings.Index(s[at:], w)
		if k < 0 {
			return false
		}
		k += at
		if k == 0 || !isLetter(s[k-1]) {
			return true
		}
		at = k + 1
	}
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }

var firstNum = regexp.MustCompile(`^(.*?)(\d+)(.*)$`)

// splitNum cuts s at its first number: "Osc2 Sync" is "Osc", 2, "Sync".
func splitNum(s string) (pre string, n int, post string, ok bool) {
	m := firstNum.FindStringSubmatch(s)
	if m == nil {
		return "", 0, "", false
	}
	n, err := strconv.Atoi(m[2])
	if err != nil {
		return "", 0, "", false
	}
	return strings.TrimSpace(m[1]), n, strings.TrimSpace(m[3]), true
}

// family is controls that repeat for each of some numbered parts.
type family struct {
	label string
	first int            // the first control's place, for the order
	parts map[int]bool   // the parts' numbers
	rows  []string       // the controls' names with the part taken out, as first met
	at    map[string]int // a row's place in rows, by its lower-case name
	cells map[[2]int]int // (row, part) → control
	col   string         // what a column is called, before its number
}

func newFamily(label, col string, first int) *family {
	return &family{label: label, col: col, first: first, parts: map[int]bool{}, at: map[string]int{}, cells: map[[2]int]int{}}
}

func (f *family) add(row string, part, ctl int) {
	k := strings.ToLower(row)
	r, ok := f.at[k]
	if !ok {
		r = len(f.rows)
		f.at[k] = r
		f.rows = append(f.rows, row)
	}
	if _, taken := f.cells[[2]int{r, part}]; taken {
		return // two controls of one name: the second stays out of the grid
	}
	f.parts[part] = true
	f.cells[[2]int{r, part}] = ctl
}

// shared is how many rows more than one part has.
func (f *family) shared() int {
	n := 0
	for r := range f.rows {
		c := 0
		for p := range f.parts {
			if _, ok := f.cells[[2]int{r, p}]; ok {
				c++
			}
		}
		if c >= 2 {
			n++
		}
	}
	return n
}

func (f *family) group() plugGroup {
	var parts []int
	for p := range f.parts {
		parts = append(parts, p)
	}
	sort.Ints(parts)
	g := plugGroup{rows: f.rows}
	named := len(f.col)+len(strconv.Itoa(parts[len(parts)-1])) <= 7 // "Filter3", not "Step16" beside "Step1"
	for _, p := range parts {
		c := strconv.Itoa(p)
		if named {
			c = f.col + c
		}
		g.cols = append(g.cols, c)
	}
	for r := range f.rows {
		row := make([]int, len(parts))
		for i, p := range parts {
			row[i] = -1
			if c, ok := f.cells[[2]int{r, p}]; ok {
				row[i] = c
			}
		}
		g.cells = append(g.cells, row)
	}
	g.name = strings.TrimSpace(strings.Replace(f.label, "#", fmt.Sprintf("%d–%d", parts[0], parts[len(parts)-1]), 1))
	return g
}

// groupControls sorts the controls idx into groups and grids. own says
// the plug-in's own groups were used.
func groupControls(params []plugin.Param, idx []int, eq bool) (groups []plugGroup, own bool) {
	// Are the plug-in's own groups worth using? Most controls must have
	// one, and a group must hold a few controls, not one each.
	with, names := 0, map[string]int{}
	for _, i := range idx {
		if g := params[i].Group; g != "" {
			with++
			names[g]++
		}
	}
	own = with*2 >= len(idx) && len(names)*2 <= with
	bucket := func(i int) string {
		if own {
			return strings.ReplaceAll(params[i].Group, "/", " › ")
		}
		return ""
	}
	type placed struct {
		first int
		g     plugGroup
	}
	var out []placed
	done := map[int]bool{}
	take := func(f *family) {
		if len(f.parts) < 2 || f.shared() < 2 {
			return
		}
		for _, c := range f.cells {
			done[c] = true
		}
		out = append(out, placed{f.first, f.group()})
	}
	// 1. The plug-in's groups that are themselves numbered parts: Op1 to
	// Op6, "Op 1 Source" to "Op 6 Source".
	if own {
		fams := map[string]*family{}
		var order []string
		for _, i := range idx {
			b := bucket(i)
			pre, n, post, ok := splitNum(b)
			if !ok {
				continue
			}
			key := strings.ToLower(pre + "#" + post)
			f := fams[key]
			if f == nil {
				f = newFamily(strings.TrimSpace(pre+" # "+post), pre, i)
				fams[key] = f
				order = append(order, key)
			}
			f.add(localName(params[i].Name, b, pre, n), n, i)
		}
		for _, k := range order {
			take(fams[k])
		}
	}
	// 2. Within a group, names that repeat for numbered parts: "Osc1
	// Octave", "Osc2 Octave"; or with the number last: "Frequency 0",
	// "Frequency 1" beside "Gain 0", "Gain 1".
	lead := map[string]*family{}
	var leadOrder []string
	type tail struct {
		row   string
		parts map[int]int
		first int
	}
	tails := map[string]*tail{}
	var tailOrder []string
	for _, i := range idx {
		if done[i] {
			continue
		}
		pre, n, post, ok := splitNum(params[i].Name)
		if !ok || pre == "" {
			continue
		}
		b := bucket(i)
		if post != "" {
			key := b + "\x00" + strings.ToLower(pre)
			f := lead[key]
			if f == nil {
				f = newFamily(pre+" #", shortCol(pre), i)
				lead[key] = f
				leadOrder = append(leadOrder, key)
			}
			f.add(post, n, i)
			continue
		}
		key := b + "\x00" + strings.ToLower(pre)
		t := tails[key]
		if t == nil {
			t = &tail{row: pre, parts: map[int]int{}, first: i}
			tails[key] = t
			tailOrder = append(tailOrder, key)
		}
		if _, dup := t.parts[n]; !dup {
			t.parts[n] = i
		}
	}
	for _, k := range leadOrder {
		take(lead[k])
	}
	// rows numbered last go together when they have the same parts
	bySig := map[string]*family{}
	var sigOrder []string
	for _, k := range tailOrder {
		t := tails[k]
		var ps []int
		for p := range t.parts {
			ps = append(ps, p)
		}
		sort.Ints(ps)
		b, _, _ := strings.Cut(k, "\x00")
		sig := b + "\x00" + fmt.Sprint(ps)
		f := bySig[sig]
		if f == nil {
			label := b
			switch {
			case label != "":
				label += " #"
			case eq:
				label = "Bands #"
			default:
				label = "Parts #"
			}
			f = newFamily(label, "", t.first)
			bySig[sig] = f
			sigOrder = append(sigOrder, sig)
		}
		for p, c := range t.parts {
			f.add(t.row, p, c)
		}
	}
	for _, k := range sigOrder {
		f := bySig[k]
		// rows that all start alike give the grid its name: "Pitch Eg
		// Rate" and "Pitch Eg Level" are Rate and Level of Pitch Eg
		if pre := commonWords(f.rows); pre != "" && (strings.HasPrefix(f.label, "Parts") || strings.HasPrefix(f.label, "Bands")) {
			f.label = pre + " #"
			at := map[string]int{}
			for i, r := range f.rows {
				f.rows[i] = strings.TrimSpace(r[len(pre):])
				at[strings.ToLower(f.rows[i])] = i
			}
			f.at = at
		}
		take(f)
	}
	// 3. What is left: the plug-in's group, or the first word of the name
	// where three or more share it; the rest is More.
	lists := map[string]*placed{}
	var listOrder []string
	put := func(name string, i int) {
		p := lists[name]
		if p == nil {
			p = &placed{first: i, g: plugGroup{name: name}}
			lists[name] = p
			listOrder = append(listOrder, name)
		}
		p.g.ctls = append(p.g.ctls, i)
	}
	words := map[string]int{}
	for _, i := range idx {
		if !done[i] && bucket(i) == "" {
			words[firstWord(params[i].Name)]++
		}
	}
	const more = "More"
	for _, i := range idx {
		switch b := bucket(i); {
		case done[i]:
		case b != "":
			put(b, i)
		default:
			if w := firstWord(params[i].Name); w != "" && words[w] >= 3 {
				put(titleWord(params[i].Name), i)
			} else {
				put(more, i)
			}
		}
	}
	for _, n := range listOrder {
		if n != more {
			out = append(out, *lists[n])
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].first < out[j].first })
	seen := map[string]bool{}
	for _, p := range out {
		if seen[p.g.name] { // two grids called alike: say where the second is from
			if b := bucket(p.first); b != "" {
				p.g.name += " · " + b
			}
		}
		seen[p.g.name] = true
		groups = append(groups, p.g)
	}
	if p := lists[more]; p != nil {
		groups = append(groups, p.g)
	}
	return groups, own
}

// localName is a control's name inside its numbered group: "OP1 Eg Rate1"
// in Op1 is "Eg Rate1".
func localName(name, group, pre string, n int) string {
	if len(name) > len(group) && strings.EqualFold(name[:len(group)], group) {
		return strings.TrimSpace(name[len(group):])
	}
	if p, k, post, ok := splitNum(name); ok && k == n && strings.EqualFold(p, pre) && post != "" {
		return post
	}
	return name
}

// commonWords is the words every one of rows starts with, when each has
// more after them.
func commonWords(rows []string) string {
	if len(rows) < 2 {
		return ""
	}
	first := strings.Fields(rows[0])
	n := len(first) - 1
	for _, r := range rows[1:] {
		f := strings.Fields(r)
		n = min(n, len(f)-1)
		for i := 0; i < n; i++ {
			if !strings.EqualFold(f[i], first[i]) {
				n = i
			}
		}
	}
	if n <= 0 {
		return ""
	}
	pre := strings.Join(first[:n], " ")
	for _, r := range rows {
		if len(r) <= len(pre) || !strings.EqualFold(r[:len(pre)], pre) {
			return "" // spaced differently: leave the names be
		}
	}
	return pre
}

// firstWord is the first word of a name, lower case, without numbers:
// what names are grouped by.
func firstWord(s string) string {
	w, _, _ := strings.Cut(strings.TrimSpace(s), " ")
	return strings.ToLower(strings.TrimRight(w, "0123456789:"))
}

func titleWord(s string) string {
	w, _, _ := strings.Cut(strings.TrimSpace(s), " ")
	return strings.TrimRight(w, "0123456789:")
}

// shortCol is what a grid's columns are called before their numbers: the
// last word, when it is short ("Osc" of "A Osc").
func shortCol(pre string) string {
	f := strings.Fields(pre)
	if len(f) == 0 {
		return ""
	}
	return f[len(f)-1]
}
