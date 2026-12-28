package ui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/score"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// The sample panel is the set's samples in the pane beside the code
// (Alt+E) or a window of its own: each one the set plays, records, fits
// or slices, with the picture of the one chosen and where its hits are.
// Its keys write the lines that fit a sample to the tempo, move its hits
// to the beat, slice it for a chain and record a new one; Enter plays it
// and a number plays that slice. It keeps nothing: the lines are the set's.

type samplePane struct {
	row  int
	name string // the sample chosen
	wave smpWave
}

// smpWave is a sample's picture: worked out once for a sample at a width,
// and not each frame (a whole song's stem is millions of samples).
type smpWave struct {
	of    *synth.Sample
	n, w  int
	cols  []rune
	hits  []float64
	hitsN int // the length the hits were found at
}

// picture is snd's picture, w cells wide, and where its hits are.
func (p *smpWave) picture(snd *synth.Sample, w int) ([]rune, []float64) {
	n := len(snd.Data)
	if p.of != snd || p.hitsN != n {
		p.hits, p.hitsN, p.cols = synth.Hits(snd), n, nil
	}
	if p.of != snd || p.n != n || p.w != w || p.cols == nil {
		p.cols = make([]rune, w)
		for c := range p.cols {
			from, to := c*n/w, max((c+1)*n/w, c*n/w+1)
			var peak float32
			for _, v := range snd.Data[from:min(to, n)] {
				peak = max(peak, v, -v)
			}
			p.cols[c] = waveBlocks[int(math.Round(math.Sqrt(float64(min(peak, 1)))*8))]
		}
	}
	p.of, p.n, p.w = snd, n, w
	return p.cols, p.hits
}

// smpRow is one sample the set has to do with.
type smpRow struct {
	name   string
	take   *songmodel.Take
	fit    *score.Fit
	sliced []string // the chains that play its slices
	played bool     // an sp names it
}

const sampleHints = "↑↓ sample  ⏎ hear  1-9 a slice  f fit  + - beats  g grid  t tones  s slice  r record  x unfit  Esc"

var sampleGrids = []struct {
	name  string
	beats float64
}{{"", 0}, {"4ths", 1}, {"8ths", 0.5}, {"16ths", 0.25}}

// showSamples (Alt+E) puts the sample panel in the pane and gives it the keys.
func (a *App) showSamples() {
	if a.page != pagePlay {
		a.gotoPage(pagePlay)
	}
	a.setCodeOnly(false)
	a.side, a.tp.focus = sideSample, true
	a.say("the sample panel has the keys: Enter hears one · f fits it to the tempo · s slices it · Esc gives them back", false)
}

func sampleRows(set *songmodel.Set) []smpRow {
	var rows []smpRow
	at := func(name string) *smpRow {
		for i := range rows {
			if rows[i].name == name {
				return &rows[i]
			}
		}
		rows = append(rows, smpRow{name: name})
		return &rows[len(rows)-1]
	}
	for _, name := range set.SampleNames {
		at(name).played = true
	}
	for i := range set.Takes {
		at(set.Takes[i].Name).take = &set.Takes[i]
	}
	for i := range set.Fits {
		at(set.Fits[i].Name).fit = &set.Fits[i]
	}
	for _, u := range set.Plugs {
		if u.Slices != nil {
			r := at(u.Slices.Of)
			r.sliced = append(r.sliced, u.Part)
		}
	}
	return rows
}

func (a *App) sampleLine() string {
	n := len(sampleRows(a.song()))
	if n == 0 {
		return "the set plays no samples yet"
	}
	return fmt.Sprintf("%d in the set", n)
}

func gridSaid(beats float64) string {
	for _, g := range sampleGrids {
		if g.beats == beats {
			return g.name
		}
	}
	if math.Abs(beats-1.0/3) < 1e-6 {
		return "triplets"
	}
	return "32nds"
}

func fitText(f score.Fit) string {
	text := "fit \\" + f.Name
	if f.Beats > 0 {
		text += " " + num(f.Beats) + " beats"
	}
	if f.Tones {
		text += " tones"
	}
	if f.Grid > 0 {
		text += " to " + gridSaid(f.Grid)
		if f.Pull > 0 && f.Pull < 1 {
			text += fmt.Sprintf(" at %d%%", int(math.Round(f.Pull*100)))
		}
	}
	return text
}

// sampleSound is the sample as it is found: nil for one the set records,
// or that is not there.
func (a *App) sampleSound(r smpRow) *synth.Sample {
	if r.take != nil {
		return nil
	}
	s, err := a.sampleCalled(r.name)
	if err != nil || s == nil || len(s.Data) == 0 {
		return nil
	}
	return s
}

var waveBlocks = []rune(" ▁▂▃▄▅▆▇█")

// aSample is the name of a sample there is, for a line that shows how one
// is played, or a made-up one where there is none yet.
func (a *App) aSample() string {
	if banks := synth.Banks(); len(banks) > 0 {
		return banks[0].Name
	}
	if own := a.ownSamples(); len(own) > 0 {
		return own[0]
	}
	return "mysample"
}

func (a *App) drawSamples(f *frame, w, h int) {
	th := a.th
	set := a.song()
	rows := sampleRows(set)
	accent := style{fg: th.Pane.fg, bg: th.Base.bg, bold: true}
	if len(rows) == 0 {
		f.text(0, 1, "SAMPLES", accent, w)
		line := a.example(lang.ExampleSample, a.aSample())
		if line == "" {
			f.text(0, 3, "The set plays no samples yet.", th.Muted, w)
			f.text(0, 4, "r here records one as the set plays.", th.Muted, w)
			return
		}
		f.text(0, 3, "The set plays no samples yet. A line like", th.Muted, w)
		f.text(0, 4, "  "+line, th.Text, w)
		f.text(0, 5, "plays one, and r here records one as the set plays.", th.Muted, w)
		return
	}
	p := &a.smp
	if i := slices.IndexFunc(rows, func(r smpRow) bool { return r.name == p.name }); i >= 0 && rows[min(p.row, len(rows)-1)].name != p.name {
		p.row = i // it moved in the list: stay on it
	}
	p.row = max(0, min(p.row, len(rows)-1))
	r := rows[p.row]
	p.name = r.name
	bpm := a.baseTempo(set)
	x := f.text(0, 1, "◼ \\"+r.name, accent, w)
	snd := a.sampleSound(r)
	switch {
	case snd != nil:
		f.text(x, 1, fmt.Sprintf("  %.2f s · %s beats at %s bpm", snd.Seconds(), num(math.Round(snd.Seconds()*bpm/60*100)/100), num(bpm)), th.Muted, max(0, w-x))
	case r.take != nil:
		from := "live input"
		if r.take.From != "" {
			from = a.w("the {part} ") + r.take.From
		}
		f.text(x, 1, fmt.Sprintf("  recorded as the set plays: %s beats of %s", num(r.take.Beats), from), th.Muted, max(0, w-x))
	default:
		f.text(x, 1, "  not found: put it in your samples folder", th.MuteTag, max(0, w-x))
	}
	// its picture, and a mark under each hit with the slice's number
	if snd != nil && w > 8 && h > 6 {
		cols, hits := p.wave.picture(snd, w)
		f.text(0, 2, string(cols), style{fg: th.Pane.fg, bg: th.Base.bg}, w)
		last := -3
		for i, at := range hits {
			c := int(at * float64(w))
			if c >= w || c < last+2 {
				continue
			}
			label := "╵"
			if i < 9 {
				label = strconv.Itoa(i + 1)
			}
			f.text(c, 3, label, th.Muted, 1)
			last = c
		}
	}
	y := 5
	f.text(0, y-1, "IN THE SET", style{fg: th.Muted.fg, bg: th.Base.bg, bold: true}, w)
	f.text(11, y-1, strings.Repeat("─", max(0, w-11)), th.Muted, w)
	top := 0
	if room := h - y - 1; room > 0 && p.row >= room {
		top = p.row - room + 1
	}
	for i := top; i < len(rows) && y < h-1; i, y = i+1, y+1 {
		row := rows[i]
		ls := style{fg: th.Text.fg, bg: th.Base.bg}
		if i == p.row && a.tp.focus {
			ls = style{fg: th.Pane.fg, bg: th.Base.bg, bold: true, rev: true}
			f.fill(1, y, 15, 1, ls)
		} else if i == p.row {
			ls.fg = th.Pane.fg
		}
		f.text(2, y, "\\"+row.name, ls, 13)
		var said []string
		if row.take != nil {
			said = append(said, "recorded "+num(row.take.Beats)+" beats")
		}
		if row.fit != nil {
			said = append(said, strings.TrimPrefix(fitText(*row.fit), "fit \\"+row.name+" "))
		}
		if len(row.sliced) > 0 {
			said = append(said, "sliced for "+strings.Join(row.sliced, ", "))
		}
		vs := style{fg: th.Text.fg, bg: th.Base.bg}
		if len(said) == 0 {
			said, vs = []string{"as it is"}, th.Muted
		}
		f.text(17, y, strings.Join(said, " · "), vs, w-17)
		a.smpRowHit(0, y, w, i)
	}
	if h > 6 {
		f.text(0, h-1, "⏎ hear · 1-9 a slice · f fit · + - beats · g grid · s slice · r record", th.Muted, w)
	}
}

// smpFit writes a sample's fit line: nil takes it out.
func (a *App) smpFit(r smpRow, f *score.Fit, said string) {
	have, text := 0, ""
	for _, now := range a.song().Fits { // its line as the set stands now
		if now.Name == r.name {
			have = now.Line
		}
	}
	if f != nil {
		text = fitText(*f)
	}
	rw := a.rewriting()
	rw.PutTop(have, text)
	a.arranged(rw, nil, "\\"+r.name+": "+said)
}

// sampleKey is a key while the sample panel has the keys.
func (a *App) sampleKey(k key) {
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
	rows := sampleRows(set)
	isRune := func(rs string) bool { return k.kind == kRune && !k.alt && strings.ContainsRune(rs, k.r) }
	if isRune("r") {
		a.cpAsk(a.w("record: a name, beats, and from {PART} for a {part}'s own sound (take 4 · riff 8 from lead): "), "take 4", func(s string) {
			f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(s), "\\"))
			if len(f) < 2 || (len(f) != 2 && (len(f) != 4 || f[2] != "from")) {
				a.say("a recording is a name and its beats: take 4, or riff 8 from lead", true)
				return
			}
			text := "record \\" + f[0] + " " + f[1] + " beats"
			if len(f) == 4 {
				text += " from " + f[3]
			}
			rw := a.rewriting()
			rw.PutTop(0, text)
			if ms := a.mistakesOf(rw.Text()); len(ms) > len(a.mistakesOf(a.ed.Text())) {
				a.say(ms[len(ms)-1].Text, true)
				return
			}
			a.smp.name = f[0]
			said := "\\" + f[0] + " is recorded from the next bar"
			if word := a.example(lang.ExampleSampleWord, f[0]); word != "" {
				said += ", and plays with " + word
			}
			a.arranged(rw, nil, said)
		})
		return
	}
	if len(rows) == 0 {
		return
	}
	p := &a.smp
	p.row = max(0, min(p.row, len(rows)-1))
	r := rows[p.row]
	bpm := a.baseTempo(set)
	snd := a.sampleSound(r)
	// the fit it has, or the one it would begin with: its own length,
	// to the nearest beat
	fit := score.Fit{Name: r.name, Pull: 1}
	switch {
	case r.fit != nil:
		fit = *r.fit
	case r.take != nil:
	case snd != nil:
		fit.Beats = math.Max(1, math.Round(snd.Seconds()*bpm/60))
	default:
		fit.Beats = 4
	}
	switch {
	case k.kind == kUp:
		p.row = max(0, p.row-1)
		p.name = rows[p.row].name
	case k.kind == kDown:
		p.row = min(len(rows)-1, p.row+1)
		p.name = rows[p.row].name
	case k.kind == kEnter:
		a.hearSample(r, snd, -1)
	case k.kind == kRune && !k.alt && k.r >= '1' && k.r <= '9':
		a.hearSample(r, snd, int(k.r-'1'))
	case isRune("f"):
		if r.fit != nil {
			a.smpFit(r, nil, "as it is, not fitted")
			return
		}
		if fit.Beats == 0 {
			fit.Grid = 0.25 // a recording's beats are known: its hits go to the beat
		}
		a.smpFit(r, &fit, strings.TrimPrefix(fitText(fit), "fit \\"+r.name+" "))
	case isRune("+=-_"):
		if fit.Beats == 0 {
			a.say("\\"+r.name+" is as long as it is recorded: change the beats on its record line", false)
			return
		}
		fit.Beats = math.Max(1, math.Min(64, fit.Beats+map[bool]float64{true: 1, false: -1}[isRune("+=")]))
		a.smpFit(r, &fit, num(fit.Beats)+" beats")
	case isRune("g"):
		names := make([]float64, len(sampleGrids))
		for i, g := range sampleGrids {
			names[i] = g.beats
		}
		fit.Grid = cycle(names, fit.Grid, 1)
		if fit.Grid == 0 && fit.Beats == 0 {
			a.smpFit(r, nil, "its hits as they were played")
			return
		}
		said := "its hits as they were played"
		if fit.Grid > 0 {
			said = "its hits moved to the nearest of the " + gridSaid(fit.Grid)
		}
		a.smpFit(r, &fit, said)
	case isRune("t"):
		if fit.Beats == 0 && fit.Grid == 0 && r.take != nil {
			fit.Beats = r.take.Beats // a line has to say what it is fitted to
		}
		fit.Tones = !fit.Tones
		a.smpFit(r, &fit, map[bool]string{true: "stretched as a melody", false: "cut at its hits"}[fit.Tones])
	case isRune("x"):
		if r.fit != nil {
			a.smpFit(r, nil, "as it is, not fitted")
		}
	case isRune("s"):
		var chains []string
		for _, c := range set.HeardParts() {
			if !slices.Contains(r.sliced, c) {
				chains = append(chains, c)
			}
		}
		if len(chains) == 0 {
			said := "there is no " + a.partWord() + " to play its slices: write one"
			if line := a.example(lang.ExampleSlices, r.name); line != "" {
				said += ", such as  " + line
			}
			a.say(said, false)
			return
		}
		a.cpPick(a.w("Which {part} plays the slices of \\")+r.name, "its notes play them: 60 the first, 61 the next · Esc cancels", chains, "", func(c string) string { return c },
			func(c string) {
				if c = strings.TrimSpace(c); !a.song().Hears(c) {
					a.say(a.w("there is no {part} called ")+c, true)
					return
				}
				a.sliceFor(c, r.name)
			})
	}
}

// sliceFor has a chain play a sample's slices, in place of what it plays.
func (a *App) sliceFor(chain, name string) {
	l := a.look(chain)
	have := lineOf(l.Plays, func(u *songmodel.PlugUse) int { return u.Line })
	a.cpPut(l, have, chain+" plays slices of \\"+name, fmt.Sprintf("plays the slices of \\%s: note %d is the first", name, score.SliceBase))
}

// hearSample plays a sample, or one of its slices (from 0), beside the set.
func (a *App) hearSample(r smpRow, snd *synth.Sample, slice int) {
	if snd == nil {
		a.say("\\"+r.name+" has no sound to hear yet", false)
		return
	}
	from, to := 0, len(snd.Data)
	if slice >= 0 {
		_, hits := a.smp.wave.picture(snd, max(1, a.smp.wave.w))
		if slice >= len(hits) {
			a.say(fmt.Sprintf("\\%s has %d slices", r.name, len(hits)), false)
			return
		}
		from = int(hits[slice] * float64(len(snd.Data)))
		if slice+1 < len(hits) {
			to = int(hits[slice+1] * float64(len(snd.Data)))
		}
	}
	if snd.Rate != engine.SampleRate {
		a.say("\\"+r.name+" is not at the engine's rate, so it is not heard from here: play it with sp", false)
		return
	}
	l := snd.Data[from:to]
	right := l
	if snd.Right != nil {
		right = snd.Right[from:to]
	}
	a.eng.PlayPreview(slices.Clone(l), slices.Clone(right))
	if slice >= 0 {
		a.say(fmt.Sprintf("▶ slice %d of \\%s (note %d)", slice+1, r.name, score.SliceBase+slice), false)
	} else {
		a.say("▶ \\"+r.name, false)
	}
}

func (a *App) smpRowHit(x, y, w, row int) {
	a.onHit(x, y, w, 1, func(e mouseEv) bool {
		if e.btn != mLeft && e.btn != mRight {
			return false
		}
		a.smp.row, a.smp.name = row, ""
		if e.btn == mLeft && e.clicks == 2 {
			a.sampleKey(kk(kEnter))
		}
		return true
	})
}
