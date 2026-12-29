package plan

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/CurtisD4q/susynth/kit/music"
	"github.com/CurtisD4q/susynth/kit/score"
)

// How hard a step is played, by how it is written.
const (
	hard   = 1.0
	medium = 0.8
	gentle = 0.5
)

// Drummed reports whether part name leaves section s to a drummer: it says
// no rhythm of its own there.
func (p *Plan) Drummed(s *Section, name string) bool {
	o, _ := p.For(s, name)
	return o != nil && o.Drum() && o.Rhythm == nil
}

// DrummerOf is the drummer a section has: its own, or the song's.
func (p *Plan) DrummerOf(s *Section) string {
	if s.Drummer != "" {
		return s.Drummer
	}
	return p.Drummer
}

// Cut is the bar part name comes in at in section s (0: the first), and how
// many beats before the section's end it stops.
func (s *Section) Cut(name string) (from int, early float64) {
	for _, o := range s.Out {
		if slices.Contains(o.Parts, name) {
			early = max(early, o.Beats)
		}
	}
	return s.Enter[name], early
}

// Notes is every note part name plays in section s, as it comes in and
// stops: what is heard.
func (p *Plan) Notes(s *Section, name string) (score.Part, error) {
	all, err := p.Uncut(s, name)
	from, early := s.Cut(name)
	if err != nil || from < 2 && early == 0 {
		return all, err
	}
	return all.Within(float64(max(0, from-1))*score.BarBeats(p.Num, p.Den), early), nil
}

// Uncut is every note part name would play in section s were it there from
// its first bar to its last, just as the plan has it: the same plan is the same notes. How
// long a note is held is 0 where its sound says how it dies away.
func (p *Plan) Uncut(s *Section, name string) (score.Part, error) {
	bar := score.BarBeats(p.Num, p.Den)
	out := score.Part{Beats: float64(s.Bars) * bar}
	o, problems := p.For(s, name)
	if o == nil || Failed(problems) {
		return out, fmt.Errorf("part %s is not whole in section %s", name, s.Name)
	}
	var steps []step
	switch motif, tune := strings.CutPrefix(o.Notes, "motif "); {
	case o.Drum() && o.Rhythm == nil:
		drums, err := p.drummed(s, name)
		if err != nil {
			return out, err
		}
		out.Notes = drums.Over(out.Beats).Notes
	case tune:
		steps = laid(p.Motifs[motif].Bars, s.Bars, bar)
	default:
		steps = laid(o.Rhythm, s.Bars, bar)
	}
	var pick func(step) []int
	if o.Drum() {
		pick = func(step) []int { return []int{o.hits()} }
	} else {
		var err error
		if pick, err = p.picker(s, o, bar); err != nil {
			return out, err
		}
	}
	for i, st := range steps {
		n := score.Note{At: st.at, Level: map[string]float64{"X": hard, "o": gentle}[st.cell], Hit: i}
		if n.Level == 0 {
			n.Level = medium
		}
		next := out.Beats
		if i+1 < len(steps) {
			next = steps[i+1].at
		}
		switch {
		case (o.Sound.Source == "sample" || o.Sound.Source == "drum") && o.Sound.Set["decay"] > 0: // a recording is as long as it is let be
			n.Len = p.beats(o.Sound.Set["decay"])
		case st.held > 0: // written out: as long as it is held on the grid
			n.Len = st.held
			if m := percent.FindStringSubmatch(o.Length); m != nil {
				v, _ := number(m[1])
				n.Len *= v / 100
			}
		case o.Length != "":
			if m := percent.FindStringSubmatch(o.Length); m != nil {
				v, _ := number(m[1])
				n.Len = (next - st.at) * v / 100
			} else {
				n.Len, _ = number(inBeats.FindStringSubmatch(o.Length)[1])
			}
		}
		for v, pitch := range pick(st) {
			n.Pitch, n.Voice = pitch, v
			out.Notes = append(out.Notes, n)
		}
	}
	sort.SliceStable(out.Notes, func(i, j int) bool { return out.Notes[i].At < out.Notes[j].At })
	return out, nil
}

// beats is a time in ms at the plan's tempo.
func (p *Plan) beats(ms float64) float64 { return ms / 60000 * p.BPM }

// step is one step of a grid that begins a note.
type step struct {
	cell string
	at   float64 // beats from the section's start
	held float64 // beats it is held by the - after it; 0: none
}

// laid is a grid's bars played round and round over a section.
func laid(bars [][]string, n int, bar float64) []step {
	var out []step
	for b := range n {
		cells := bars[b%len(bars)]
		each := bar / float64(len(cells))
		for i, c := range cells {
			switch c {
			case "_":
			case "-":
				if k := len(out) - 1; k >= 0 {
					out[k].held = float64(b)*bar + float64(i+1)*each - out[k].at
				}
			default:
				out = append(out, step{cell: c, at: float64(b)*bar + float64(i)*each})
			}
		}
	}
	return out
}

// hits is the note a drum is struck with: General MIDI's for a kit that has
// a drum on each key, else middle C, where a recording is at its own speed.
func (o *Part) hits() int {
	if o.Sound.Source == "instrument" || o.Sound.Source == "plugin" {
		if n := map[string]int{"kick": 36, "rim": 37, "snare": 38, "clap": 39, "hat": 42, "tom": 45, "openhat": 46, "crash": 49, "ride": 51, "cowbell": 56, "shaker": 70}[o.Job]; n > 0 {
			return n
		}
	}
	return 60
}

// drummed is what the section's drummer plays for part name.
func (p *Plan) drummed(s *Section, name string) (score.Part, error) {
	rule, _ := score.ReadLine(score.Line{Text: "drummer " + p.DrummerOf(s)})
	sc := score.Score{Rules: []score.Rule{rule}, Num: p.Num, Den: p.Den, Bars: map[string]int{s.Name: s.Bars}}
	o := p.part(name)
	own := score.Part{Beats: score.BarBeats(p.Num, p.Den), Notes: []score.Note{{Pitch: o.hits()}}}
	if role, _ := rule.Drum(name); role == "" {
		return own, fmt.Errorf("the drummer does not know what drum %s is: name it kick, snare, clap, hat, openhat or perc, or give it a rhythm", name)
	}
	return sc.Play(name, own, s.Name, p.BPM)
}

// span is a chord and when it sounds, in beats from the section's start.
type span struct {
	from, to float64
	chord    music.Chord
	root     int // its root, 0 to 11
}

// spans are the section's chords, round and round to its end.
func (p *Plan) spans(s *Section, bar float64) ([]span, error) {
	if len(s.Chords) == 0 {
		return nil, nil
	}
	rule, ok := score.ReadLine(score.Line{Text: "chords " + strings.Join(s.Chords, " ")})
	if !ok || rule.Err != "" || len(rule.Chords) == 0 {
		return nil, fmt.Errorf("section %s: its chords are not read: %s", s.Name, rule.Err)
	}
	var out []span
	end := float64(s.Bars) * bar
	for at := 0.0; at < end-1e-9; {
		for _, c := range rule.Chords {
			root := c.Chord.Notes[0]
			if strings.Contains(c.Chord.Name, "/") && len(c.Chord.Notes) > 1 {
				root = c.Chord.Notes[1]
			}
			out = append(out, span{at, at + c.Beats*bar, c.Chord, root % 12})
			at += c.Beats * bar
		}
	}
	return out, nil
}

// picker gives the notes of each step of a part, in order.
func (p *Plan) picker(s *Section, o *Part, bar float64) (func(step) []int, error) {
	if strings.HasPrefix(o.Notes, "motif ") {
		return func(st step) []int { n, _ := pitch(st.cell); return []int{n} }, nil
	}
	chords, err := p.spans(s, bar)
	if err != nil {
		return nil, err
	}
	at := func(beat float64) (span, int) {
		for i, c := range chords {
			if beat < c.to-1e-6 {
				return c, i
			}
		}
		return chords[len(chords)-1], len(chords) - 1
	}
	switch {
	case o.Notes == "roots" || o.Notes == "":
		// each root the nearest to the one before, from the lowest there is;
		// low enough for the octave above it where the part plays one
		top := o.High
		for _, b := range o.Rhythm {
			if slices.Contains(b, "8") {
				top = o.High - 12
			}
		}
		roots := make([]int, len(chords))
		last := o.Low
		for i, c := range chords {
			roots[i] = nearest(last, []int{c.root}, o.Low, top)
			last = roots[i]
		}
		return func(st step) []int {
			c, i := at(st.at)
			n := roots[i]
			switch t := tones[st.cell]; {
			case st.cell == "8":
				n += 12
			case t != nil && st.cell != "R":
				for _, up := range t {
					if slices.ContainsFunc(c.chord.Notes, func(x int) bool { return (x-c.root-up)%12 == 0 }) {
						n += up
						break
					}
				}
				if n > o.High {
					n -= 12
				}
			}
			return []int{n}
		}, nil
	case o.Notes == "tones":
		last := (o.Low + o.High) / 2
		return func(st step) []int {
			c, _ := at(st.at)
			last = nearest(last, c.chord.Notes, o.Low, o.High)
			return []int{last}
		}, nil
	case o.Notes == "chords":
		voiced := make([][]int, len(chords))
		var last []int
		for i, c := range chords {
			if voiced[i] = voicing(c.chord.Notes, last, o.Low, o.High); voiced[i] == nil {
				return nil, fmt.Errorf("part %s has no room for %s between %s and %s: widen its range", o.Name, c.chord.Name, noteName(o.Low), noteName(o.High))
			}
			last = voiced[i]
		}
		return func(st step) []int { _, i := at(st.at); return voiced[i] }, nil
	}
	// an arpeggio: the chord's notes in the range, begun again at each chord
	how := strings.TrimPrefix(o.Notes, "arp ")
	k, was := 0, -1
	return func(st step) []int {
		c, i := at(st.at)
		if i != was {
			k, was = 0, i
		}
		var all []int
		for n := o.Low; n <= o.High; n++ {
			if slices.ContainsFunc(c.chord.Notes, func(x int) bool { return (x-n)%12 == 0 }) {
				all = append(all, n)
			}
		}
		if how == "down" {
			slices.Reverse(all)
		}
		if how == "updown" && len(all) > 2 {
			for j := len(all) - 2; j > 0; j-- {
				all = append(all, all[j])
			}
		}
		n := all[k%len(all)]
		k++
		return []int{n}
	}, nil
}

// nearest is the note from low to high nearest to n that is one of pitches
// in some octave; the lower of two as near.
func nearest(n int, pitches []int, low, high int) int {
	best, bd := low, 1<<30
	for x := low; x <= high; x++ {
		if slices.ContainsFunc(pitches, func(q int) bool { return (q-x)%12 == 0 }) {
			if d := max(x-n, n-x); d < bd {
				best, bd = x, d
			}
		}
	}
	return best
}

// voicing is a chord from low to high, in the inversion that moves least
// from the one before (the first: the nearest to the middle). nil: it does
// not fit.
func voicing(chord, last []int, low, high int) []int {
	var best []int
	bd := math.Inf(1)
	turn := slices.Clone(chord)
	for range chord {
		for up := -120; up <= 120; up += 12 {
			v := make([]int, len(turn))
			for i, n := range turn {
				v[i] = n + up
			}
			if v[0] < low || slices.Max(v) > high {
				continue
			}
			d := 0.0
			if last == nil {
				d = math.Abs(float64(v[0]+slices.Max(v)-low-high)) / 2
			} else {
				for i := range v { // the nearest note of the chord before
					near := 1 << 30
					for _, l := range last {
						near = min(near, max(l-v[i], v[i]-l))
					}
					d += float64(near)
				}
				// and the whole of it staying where it was
				d += math.Abs(mean(v)-mean(last)) * 0.5
			}
			if d < bd {
				best, bd = v, d
			}
		}
		// the lowest goes to the top, over the rest
		first := turn[0]
		turn = turn[1:]
		for first < slices.Max(turn) {
			first += 12
		}
		turn = append(turn, first)
	}
	slices.Sort(best)
	return best
}

func mean(v []int) float64 {
	t := 0
	for _, n := range v {
		t += n
	}
	return float64(t) / float64(len(v))
}
