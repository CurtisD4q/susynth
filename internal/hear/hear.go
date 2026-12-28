// Package hear says what a song sounds like, in facts: which notes clash,
// which parts share a place and hide each other, how full each section is
// against the next, and what goes round and round unchanged. It is the ears
// of whoever cannot listen (an agent building a song), and belongs to no
// language: it is given notes and measurements.
//
// It says what is there and not what is good. A clash can be the point of a
// song; what matters is that whoever wrote it knows it is there.
package hear

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/music"
)

// Song is what was heard.
type Song struct {
	BPM, Bar float64 // beats a minute, and in a bar
	Sections []Section
	Parts    []Part
	Bin      float64 // how long each measurement is, in seconds
}

// Section is a stretch of it, in beats.
type Section struct {
	Name     string
	From, To float64
	Start    float64 // and in seconds, where a section can have its own tempo
	End      float64
	Chords   []Chord
}

// Chord is a chord and when it sounds.
type Chord struct {
	From, To float64
	Name     string
	Notes    []int
}

// Part is one part as it was heard.
type Part struct {
	Name  string
	Bus   bool // an effect the parts share, not a part
	Drum  bool // its notes have no pitch that counts
	Ducks []string
	Notes []Note
	// Bands is how loud it is in each band (a mean square), by measurement.
	Bands [][synth.BandCount]float64
	Line  int            // where it is written
	Lines map[string]int // where what it plays in a section is written
}

// Note is one note, in beats.
type Note struct {
	At, Len float64
	Pitch   int
}

// Kinds of Finding.
const (
	Clash   = "clash"   // two parts a semitone apart, or that and an octave
	Low     = "low"     // notes too close together, low down
	Lows    = "lows"    // two parts in the same lows
	Crowded = "crowded" // many parts in the low middle
	Hidden  = "hidden"  // a part under the others where it is loudest
	Silent  = "silent"  // a part that is there and not heard
	Felt    = "felt"    // a bass with nothing a small speaker can play
	Same    = "same"    // two sections alike
	Loop    = "loop"    // a part that never changes
)

// Finding is one fact worth knowing.
type Finding struct {
	Kind    string   `json:"kind"`
	Section string   `json:"section,omitempty"`
	Parts   []string `json:"parts,omitempty"`
	Line    int      `json:"line,omitempty"` // where the first of them is written
	What    string   `json:"what"`
	weight  float64
}

// Key is what a finding is about, whatever its numbers are now.
func (f Finding) Key() string { return f.Kind + "|" + f.Section + "|" + strings.Join(f.Parts, " ") }

// View is a section measured.
type View struct {
	Name  string                   `json:"name"`
	Bars  float64                  `json:"bars"`
	Parts []string                 `json:"parts"`
	Notes float64                  `json:"notes_a_bar"`
	DB    float64                  `json:"db"`
	Bands [synth.BandCount]float64 `json:"bands"` // the share of each, 0 to 1
}

// Report is all of it.
type Report struct {
	Sections []View    `json:"sections"`
	Findings []Finding `json:"findings"`
}

// Listen measures a song.
func Listen(s Song) Report {
	r := Report{Sections: []View{}, Findings: []Finding{}}
	for _, sec := range s.Sections {
		r.Sections = append(r.Sections, s.view(sec))
		r.Findings = append(r.Findings, s.notesOf(sec)...)
		r.Findings = append(r.Findings, s.placesOf(sec)...)
	}
	r.Findings = append(r.Findings, together(s.alike(r.Sections))...)
	r.Findings = append(r.Findings, s.loops()...)
	r.Findings = together(r.Findings)
	sort.SliceStable(r.Findings, func(i, j int) bool { return r.Findings[i].weight > r.Findings[j].weight })
	return r
}

// together has a thing that is the same in several sections said once.
func together(in []Finding) []Finding {
	var out []Finding
	for _, f := range in {
		i := slices.IndexFunc(out, func(o Finding) bool {
			return o.Kind == f.Kind && o.What == f.What && slices.Equal(o.Parts, f.Parts) && o.Line == f.Line
		})
		if i >= 0 && f.Section != "" {
			if !slices.Contains(strings.Fields(out[i].Section), f.Section) {
				out[i].Section += " " + f.Section
			}
			out[i].weight = max(out[i].weight, f.weight)
			continue
		}
		out = append(out, f)
	}
	return out
}

func (p Part) in(sec Section) []Note {
	var out []Note
	for _, n := range p.Notes {
		if n.At >= sec.From-1e-3 && n.At < sec.To-1e-3 {
			n.Len = min(n.Len, sec.To-n.At)
			out = append(out, n)
		}
	}
	return out
}

func (p Part) line(sec string) int {
	if l := p.Lines[sec]; l > 0 {
		return l
	}
	return p.Line
}

// bins are the measurements inside a section, but its first, which hold what
// rings on from the one before.
func (s Song) bins(p Part, sec Section) [][synth.BandCount]float64 {
	if s.Bin <= 0 {
		return nil
	}
	a := int(math.Ceil(sec.Start/s.Bin-1e-6)) + 2
	b := min(int(sec.End/s.Bin+1e-6), len(p.Bands))
	if a >= b {
		return nil
	}
	return p.Bands[a:b]
}

func power(b [synth.BandCount]float64) float64 {
	t := 0.0
	for _, v := range b {
		t += v
	}
	return t
}

func db(v float64) float64 { return 10 * math.Log10(max(v, 1e-12)) }

const quiet = -60.0 // dB: a part under this is not heard

func (s Song) view(sec Section) View {
	v := View{Name: sec.Name, Bars: math.Round((sec.To-sec.From)/s.Bar*100) / 100, Parts: []string{}}
	total, n := 0.0, 0
	var sum [synth.BandCount]float64
	for _, p := range s.Parts {
		notes := p.in(sec)
		if !p.Bus && len(notes) > 0 {
			v.Parts = append(v.Parts, p.Name)
			at := math.Inf(-1)
			for _, x := range notes { // a chord is one
				if x.At > at+1e-3 {
					v.Notes++
					at = x.At
				}
			}
		}
		bins, own := s.bins(p, sec), 0.0
		n = max(n, len(bins))
		for _, b := range bins {
			for k := range b {
				sum[k] += b[k]
				own += b[k]
			}
		}
		total += own
		// noise, or a tone that is only there, has no notes and is heard
		if !p.Bus && len(p.Notes) == 0 && db(own/float64(max(len(bins), 1))) > quiet {
			v.Parts = append(v.Parts, p.Name)
		}
	}
	if v.Bars > 0 {
		v.Notes = math.Round(v.Notes/v.Bars*10) / 10
	}
	v.DB = math.Round(db(total/float64(max(n, 1)))*10) / 10
	if total > 0 {
		for k := range sum {
			v.Bands[k] = math.Round(sum[k]/total*100) / 100
		}
	}
	return v
}

// noteName is a note as a plan writes it.
func noteName(n int, flat bool) string { return fmt.Sprintf("%s%d", music.Name(n, flat), n/12-1) }

func (sec Section) flat() bool {
	return slices.ContainsFunc(sec.Chords, func(c Chord) bool { return len(c.Name) > 1 && c.Name[1] == 'b' })
}

// known reports whether two pitches are both of the chord that sounds.
func (sec Section) known(beat float64, a, b int) bool {
	for _, c := range sec.Chords {
		if beat >= c.From-1e-3 && beat < c.To-1e-3 {
			has := func(n int) bool {
				return slices.ContainsFunc(c.Notes, func(x int) bool { return (x-n)%12 == 0 })
			}
			return has(a) && has(b)
		}
	}
	return false
}

// notesOf finds the notes that fight: a semitone apart while both sound,
// where the chord does not have them both, and close together low down.
func (s Song) notesOf(sec Section) []Finding {
	var out []Finding
	where := func(beat float64) string {
		b := beat - sec.From + 1e-3
		return fmt.Sprintf("bar %d beat %s", int(b/s.Bar)+1, trim(math.Floor(math.Mod(b, s.Bar)*4)/4+1))
	}
	for i, p := range s.Parts {
		if p.Bus || p.Drum {
			continue
		}
		mine := p.in(sec)
		for _, q := range s.Parts[i+1:] {
			if q.Bus || q.Drum {
				continue
			}
			type hit struct{ a, b int }
			clash, low := map[hit]int{}, map[hit]int{}
			first := map[hit]float64{}
			long := map[hit]float64{}
			theirs := q.in(sec)
			from := 0
			for _, x := range mine {
				for from < len(theirs) && theirs[from].At < x.At-64 {
					from++
				}
				for _, y := range theirs[from:] {
					if y.At >= x.At+x.Len {
						break
					}
					over := min(x.At+x.Len, y.At+y.Len) - max(x.At, y.At)
					if over < 0.24 {
						continue
					}
					d := max(x.Pitch-y.Pitch, y.Pitch-x.Pitch)
					h := hit{x.Pitch, y.Pitch}
					at := max(x.At, y.At)
					switch {
					case d%12 == 1 && d < 26 && !sec.known(at, x.Pitch, y.Pitch):
						clash[h]++
					case d > 0 && d < 5 && x.Pitch < 48 && y.Pitch < 48:
						low[h]++
					default:
						continue
					}
					if long[h] == 0 {
						first[h] = at
					}
					long[h] = max(long[h], over)
				}
			}
			say := func(kind string, m map[hit]int, how string) {
				if len(m) == 0 {
					return
				}
				var hs []hit
				n, most := 0, 0.0
				for h, k := range m {
					hs = append(hs, h)
					n += k
					most = max(most, long[h])
				}
				sort.Slice(hs, func(a, b int) bool {
					return m[hs[a]] > m[hs[b]] || m[hs[a]] == m[hs[b]] && first[hs[a]] < first[hs[b]]
				})
				h := hs[0]
				what := fmt.Sprintf("%s %s and %s %s %s, %s, first at %s", p.Name, noteName(h.a, sec.flat()), q.Name, noteName(h.b, sec.flat()), how, times(n), where(first[h]))
				if len(hs) > 1 {
					what += fmt.Sprintf(" (%d pairs of notes in all)", len(hs))
				}
				out = append(out, Finding{kind, sec.Name, []string{p.Name, q.Name}, p.line(sec.Name), fmt.Sprintf("%s; the longest is %s", what, beats(most)), 60 + min(most*float64(n), 30)})
			}
			say(Clash, clash, "sound together and rub, a semitone apart or that and an octave")
			say(Low, low, "sound together, close and low, which blurs")
		}
	}
	return out
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

func beats(v float64) string {
	if v == 1 {
		return "1 beat"
	}
	return trim(math.Round(v*100)/100) + " beats"
}

func trim(v float64) string { return fmt.Sprintf("%g", v) }

// bassTop is the pitch a bass keeps under, on average (C3), and feltOnly
// how far under its lows, in dB, the rest of it is when small speakers have
// nothing of it to play: a sine's is past -40 and a saw's about -20.
const bassTop, feltOnly = 48, -30.0

// placesOf finds the parts that share a place in the range, and a bass that
// is only felt.
func (s Song) placesOf(sec Section) []Finding {
	var out []Finding
	type loud struct {
		p    Part
		bins [][synth.BandCount]float64
		mean [synth.BandCount]float64
	}
	var ps []loud
	for _, p := range s.Parts {
		if p.Bus {
			continue
		}
		notes := p.in(sec)
		l := loud{p: p, bins: s.bins(p, sec)}
		for _, b := range l.bins {
			for k := range b {
				l.mean[k] += b[k] / float64(len(l.bins))
			}
		}
		if len(notes) == 0 {
			continue
		}
		if db(power(l.mean)) < quiet && len(l.bins) > 0 {
			out = append(out, Finding{Silent, sec.Name, []string{p.Name}, p.line(sec.Name), fmt.Sprintf("%s plays %d notes and is not heard (%.0f dB)", p.Name, len(notes), db(power(l.mean))), 95})
			continue
		}
		ps = append(ps, l)
	}
	// a bass is heard on a phone by what it has above its lows; a second
	// part of the same group can be what it has
	of := func(p, top Part) bool { // bass_top is of bass
		return group(p.Name) == group(top.Name) || strings.HasPrefix(p.Name, group(top.Name)+"_")
	}
	for i, a := range ps {
		if a.p.Drum || slices.ContainsFunc(ps, func(b loud) bool { return b.p.Name != a.p.Name && strings.HasPrefix(a.p.Name, group(b.p.Name)+"_") }) ||
			slices.ContainsFunc(ps[:i], func(b loud) bool { return of(b.p, a.p) }) {
			continue
		}
		low, high, pitch, notes := 0.0, 0.0, 0, 0
		for _, b := range ps {
			if of(b.p, a.p) {
				low, high = low+b.mean[0]+b.mean[1], high+power(b.mean)-b.mean[0]-b.mean[1]
				for _, n := range b.p.in(sec) {
					pitch, notes = pitch+n.Pitch, notes+1
				}
			}
		}
		if pitch < notes*bassTop && db(high)-db(low) < feltOnly {
			out = append(out, Finding{Felt, sec.Name, []string{a.p.Name}, a.p.line(sec.Name), fmt.Sprintf("%s has almost nothing above its lowest octaves: it is felt on big speakers, and a phone or a laptop plays next to none of it (a saw or a square has more, or a quiet second part, %s_top, with its lows cut)", a.p.Name, group(a.p.Name)), 60})
		}
	}
	for i, a := range ps {
		for _, b := range ps[i+1:] {
			if group(a.p.Name) == group(b.p.Name) {
				continue
			}
			if slices.Contains(a.p.Ducks, b.p.Name) || slices.Contains(b.p.Ducks, a.p.Name) {
				continue // one makes room for the other
			}
			both, either := 0, 0
			for k := range min(len(a.bins), len(b.bins)) {
				x, y := db(a.bins[k][0]), db(b.bins[k][0])
				if max(x, y) < -38 {
					continue
				}
				either++
				if math.Abs(x-y) < 9 {
					both++
				}
			}
			if either >= 8 && both*4 >= either {
				share := 100 * both / either
				out = append(out, Finding{Lows, sec.Name, []string{a.p.Name, b.p.Name}, a.p.line(sec.Name), fmt.Sprintf("%s and %s are both strong below %g Hz, about as loud as each other, %d%% of the time", a.p.Name, b.p.Name, synth.BandEdges[0], share/10*10), 50 + float64(share)/5})
			}
		}
	}
	top := 0.0
	for _, a := range ps {
		top = max(top, a.mean[1])
	}
	var in []string
	groups := map[string]bool{} // the voices of a chord (c1 c2 c3) are one part
	for _, a := range ps {
		if db(a.mean[1]) > db(top)-8 && db(a.mean[1]) > -42 {
			in = append(in, a.p.Name)
			groups[group(a.p.Name)] = true
		}
	}
	if len(groups) >= 3 {
		out = append(out, Finding{Crowded, sec.Name, in, 0, fmt.Sprintf("%s all sit between %g and %g Hz, within 8 dB of each other", join(in), synth.BandEdges[0], synth.BandEdges[1]), 45 + 3*float64(len(groups))})
	}
	for i, a := range ps {
		best := 0
		for k := range a.mean {
			if a.mean[k] > a.mean[best] {
				best = k
			}
		}
		rest, by, most := 0.0, "", 0.0
		for j, b := range ps {
			if j != i {
				rest += b.mean[best]
				if b.mean[best] > most {
					by, most = b.p.Name, b.mean[best]
				}
			}
		}
		if under := db(rest) - db(a.mean[best]); under > 14 && by != "" {
			out = append(out, Finding{Hidden, sec.Name, []string{a.p.Name, by}, a.p.line(sec.Name), fmt.Sprintf("%s is %.0f dB under the rest where it is loudest (%s), under %s mostly", a.p.Name, under, bandName(best), by), 40 + min(under, 30)/2})
		}
	}
	return out
}

// group is a part's name without the number that says which voice it is.
func group(name string) string { return strings.TrimRight(strings.TrimRight(name, "0123456789"), "_") }

func bandName(k int) string {
	e := synth.BandEdges
	switch k {
	case 0:
		return fmt.Sprintf("below %g Hz", e[0])
	case synth.BandCount - 1:
		return fmt.Sprintf("above %g Hz", e[k-1])
	}
	return fmt.Sprintf("%g to %g Hz", e[k-1], e[k])
}

func join(s []string) string {
	if len(s) < 2 {
		return strings.Join(s, "")
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}

// alike finds a section next to one it cannot be told from.
func (s Song) alike(v []View) []Finding {
	var out []Finding
	for i := 1; i < len(v); i++ {
		a, b := v[i-1], v[i]
		if slices.Equal(a.Parts, b.Parts) && math.Abs(a.DB-b.DB) < 1.5 && math.Abs(a.Notes-b.Notes) < 0.15*max(a.Notes, b.Notes, 1) && a.Name != b.Name {
			out = append(out, Finding{Same, a.Name + " " + b.Name, nil, 0, fmt.Sprintf("%s and %s have the same parts, as loud and as busy: nothing marks where one ends and the other begins but their notes", a.Name, b.Name), 30})
		}
	}
	return out
}

// loops finds the parts that play one thing over and over.
func (s Song) loops() []Finding {
	var out []Finding
	for _, p := range s.Parts {
		if p.Bus || len(p.Notes) == 0 {
			continue
		}
		var bars []string
		for _, sec := range s.Sections {
			byBar := map[int][]string{}
			for _, n := range p.in(sec) {
				b := int((n.At - sec.From + 1e-3) / s.Bar)
				byBar[b] = append(byBar[b], fmt.Sprintf("%.2f:%d", math.Mod(n.At-sec.From+1e-3, s.Bar), n.Pitch))
			}
			if len(byBar) == 0 {
				continue
			}
			for b := range int(math.Round((sec.To - sec.From) / s.Bar)) {
				slices.Sort(byBar[b])
				bars = append(bars, strings.Join(byBar[b], " "))
			}
		}
		if len(bars) < 8 {
			continue
		}
		for n := 1; n <= 4; n *= 2 {
			odd := 0
			for i := n; i < len(bars); i++ {
				if bars[i] != bars[i-n] {
					odd++
				}
			}
			if times := len(bars) / n; odd == 0 && times >= 8 {
				unit := "bar"
				if n > 1 {
					unit = fmt.Sprintf("%d bars", n)
				}
				out = append(out, Finding{Loop, "", []string{p.Name}, p.Line, fmt.Sprintf("%s plays the same %s %d times and never changes", p.Name, unit, times), 10 + min(float64(times), 15)})
				break
			}
		}
	}
	return out
}
