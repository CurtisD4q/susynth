package score

import (
	"fmt"
	"math"
	"slices"
	"sort"
)

// Score is a set's lines for the score.
type Score struct {
	Rules []Rule
	// Num and Den are the time signature; 0: 4/4.
	Num, Den int
	// Bars is how many bars each section has, for a line that counts them.
	Bars map[string]int
}

// bar is a bar's beats.
func (s Score) bar() float64 {
	if s.Num <= 0 || s.Den <= 0 {
		return BeatsPerBar
	}
	return BarBeats(s.Num, s.Den)
}

// About are the rules that shape the part called name (its follows, arp,
// strum, in and sings lines, and a drummer's for a drum), whatever the
// section.
func (s Score) About(name string) []Rule {
	var out []Rule
	for _, r := range s.Rules {
		if r.Kind != KindPattern && r.Kind != KindAbout && r.Kind != KindChords && r.Err == "" {
			if role, _ := r.Drum(name); slices.Contains(r.Names, name) || role != "" {
				out = append(out, r)
			}
		}
	}
	return out
}

// last is the rule of kind about part that holds in section: one that
// names the section before one for everywhere, and of two such the later.
func (s Score) last(kind Kind, part, section string) *Rule {
	var all, here *Rule
	for i := range s.Rules {
		r := &s.Rules[i]
		if r.Kind != kind || r.Err != "" || (kind != KindChords && kind != KindDrummer && !slices.Contains(r.Names, part)) {
			continue
		}
		switch {
		case len(r.Sections) == 0:
			all = r
		case section != "" && slices.Contains(r.Sections, section):
			here = r
		}
	}
	if here != nil {
		return here
	}
	return all
}

// Pattern is the pattern called name.
func (s Score) Pattern(name string) (Part, bool) {
	for i := len(s.Rules) - 1; i >= 0; i-- {
		if r := s.Rules[i]; r.Kind == KindPattern && r.Err == "" && r.Names[0] == name {
			p, err := Steps(r.Steps, float64(r.Bars)*s.bar())
			for _, a := range s.Rules {
				if a.Kind == KindAbout && a.Err == "" && a.Names[0] == name {
					for j := range p.Notes {
						v := a.Each[p.Notes[j].Hit%len(a.Each)]
						if a.How == "vel" {
							p.Notes[j].Level = v
						} else {
							p.Notes[j].Len = v
						}
					}
				}
			}
			return p.spread(), err == nil
		}
	}
	return Part{}, false
}

// Play is what the part called name, written as own, plays in section (""
// for a set with none) at bpm.
func (s Score) Play(name string, own Part, section string, bpm float64) (Part, error) {
	p := own
	if d := s.last(KindDrummer, "", section); d != nil {
		if role, _ := d.Drum(name); role != "" {
			p = d.drummed(own, role, s)
		}
	}
	if in := s.last(KindIn, name, section); in != nil {
		if in.Use != "" {
			var ok bool
			if p, ok = s.Pattern(in.Use); !ok {
				return own, fmt.Errorf("there is no pattern called %s", in.Use)
			}
		} else if in.Steps != nil {
			p, _ = Steps(in.Steps, s.bar())
		}
		p = p.Faster(in.Speed)
		var err error
		if p, err = p.Moved(in.Up); err != nil {
			return own, err
		}
	}
	follow, arp, strum := s.last(KindFollow, name, section), s.last(KindArp, name, section), s.last(KindStrum, name, section)
	if follow != nil || arp != nil || strum != nil {
		line := s.last(KindChords, "", section)
		if line == nil {
			return own, fmt.Errorf("there are no chords to follow: a chords line names them (%s)", HowChords)
		}
		chords := slices.Clone(line.Chords)
		for i := range chords {
			chords[i].Beats *= s.bar()
		}
		how := "chords"
		if follow != nil {
			how = follow.How
		}
		var err error
		switch {
		case arp != nil:
			p, err = arpeggio(p, chords, *arp)
		case how == "chords":
			p, err = whole(p, chords)
		default:
			p, err = nearest(p, chords, how == "roots")
		}
		if err != nil {
			return own, err
		}
		if strum != nil {
			p = strummed(p, *strum, bpm)
		}
	}
	var err error
	if p, err = s.slides(p, name, section); err != nil {
		return own, err
	}
	if w := s.last(KindSings, name, section); w != nil {
		words := Sung(w.Words)
		for i := range p.Notes {
			p.Notes[i].Word = words[p.Notes[i].Hit%len(words)]
		}
	}
	if in := s.last(KindIn, name, section); in != nil && (in.FromBar > 1 || in.Early > 0) && s.Bars[section] > 0 {
		if n := s.Bars[section]; n > MaxBars {
			return own, fmt.Errorf("section %s is %d bars, and a part comes in or stops partway in %d at most", section, n, MaxBars)
		}
		p = p.Over(float64(s.Bars[section])*s.bar()).Within(float64(max(0, in.FromBar-1))*s.bar(), in.Early)
	}
	return p, nil
}

// Sung is words with each - given the word before it, which it holds.
func Sung(words []string) []string {
	out := slices.Clone(words)
	for i, w := range out {
		if w == "-" && i > 0 {
			out[i] = out[i-1]
		}
	}
	return out
}

func length(chords []Change) float64 {
	t := 0.0
	for _, c := range chords {
		t += c.Beats
	}
	return t
}

// changeAt is which of chords sounds at beat at, and when it began.
func changeAt(chords []Change, at float64) (i int, began float64) {
	whole := length(chords)
	round := math.Floor(at/whole+1e-9) * whole
	at -= round
	t := 0.0
	for i, c := range chords {
		if at < t+c.Beats-1e-9 {
			return i, round + t
		}
		t += c.Beats
	}
	return len(chords) - 1, round + t
}

// overChords is p gone round until it and the chords begin together.
func overChords(p Part, chords []Change) (Part, error) {
	for _, n := range p.Notes {
		if n.Ref != "" {
			return p, fmt.Errorf("its notes are picked as it plays (%s), so they cannot follow the chords: write a note's number", n.Ref)
		}
	}
	beats, err := together(p.Beats, length(chords))
	if err != nil {
		return p, err
	}
	return p.Over(beats), nil
}

// near is the note of pitch class pc nearest to pitch, the lower of two as
// near, from 1 to 127.
func near(pitch, pc int) int {
	d := ((pc-pitch)%12 + 12) % 12
	if d > 5 {
		d -= 12
	}
	n := pitch + d
	for n < 1 {
		n += 12
	}
	for n > 127 {
		n -= 12
	}
	return n
}

// nearest is p with each note on the nearest root (or, not roots, the
// nearest of any of the chord's notes): its rhythm, and its octaves.
func nearest(p Part, chords []Change, roots bool) (Part, error) {
	p, err := overChords(p, chords)
	if err != nil {
		return p, err
	}
	for i := range p.Notes {
		n := &p.Notes[i]
		k, _ := changeAt(chords, n.At)
		notes := chords[k].Chord.Notes
		if roots {
			n.Pitch = near(n.Pitch, notes[0]) // the note under a slash is the bass
			continue
		}
		best := near(n.Pitch, notes[0])
		for _, c := range notes[1:] {
			if to := near(n.Pitch, c); abs(to-n.Pitch) < abs(best-n.Pitch) {
				best = to
			}
		}
		n.Pitch = best
	}
	return p, nil
}

func abs(n int) int { return max(n, -n) }

// voicing is chord c in close position about the note centre, in whichever
// inversion moves least from the chord before it (last; none at first).
func voicing(c Change, centre int, last []int) []int {
	notes := c.Chord.Notes
	if slashed(c) {
		notes = notes[1:] // the bass note is the bass's
	}
	var pcs []int
	for _, n := range notes {
		if pc := n % 12; !slices.Contains(pcs, pc) {
			pcs = append(pcs, pc)
		}
	}
	sort.Ints(pcs)
	var best []int
	score := math.Inf(1)
	for inv := range pcs {
		for _, oct := range []int{-12, 0, 12} {
			v := make([]int, 0, len(pcs))
			at := near(centre, pcs[inv]) + oct
			for k := range pcs {
				pc := pcs[(inv+k)%len(pcs)]
				if k > 0 {
					at += ((pc-at)%12 + 12) % 12
				}
				v = append(v, at)
			}
			if v[0] < 1 || v[len(v)-1] > 127 {
				continue
			}
			mean := 0.0
			for _, n := range v {
				mean += float64(n)
			}
			mean /= float64(len(v))
			// near the note written, and near the chord before
			far := math.Abs(mean - float64(centre))
			if len(last) > 0 {
				for _, n := range v {
					d := 99
					for _, l := range last {
						d = min(d, abs(n-l))
					}
					far += float64(d)
				}
			}
			if far < score-1e-9 {
				best, score = v, far
			}
		}
	}
	return best
}

func slashed(c Change) bool {
	for _, r := range c.Chord.Name {
		if r == '/' {
			return true
		}
	}
	return false
}

// whole is p with the whole chord where each of its notes was.
func whole(p Part, chords []Change) (Part, error) {
	p, err := overChords(p, chords)
	if err != nil {
		return p, err
	}
	out := Part{Beats: p.Beats}
	var last []int
	was, centre := -1, 0
	for _, n := range p.Notes {
		k, _ := changeAt(chords, n.At)
		if k != was || n.Pitch != centre {
			if n.Pitch != centre {
				last = nil // it is written elsewhere now: the chord goes there
			}
			last = voicing(chords[k], n.Pitch, last)
			was, centre = k, n.Pitch
		}
		for v, pitch := range last {
			m := n
			m.Pitch, m.Voice = pitch, v
			out.Notes = append(out.Notes, m)
		}
	}
	return out, nil
}

// arpeggio plays the chords a note at a time: in the part's own rhythm, or
// evenly, about the note the part begins with. It begins again with each
// chord.
func arpeggio(p Part, chords []Change, r Rule) (Part, error) {
	if len(p.Notes) == 0 {
		return p, fmt.Errorf("it has no note to say how high the arpeggio is")
	}
	centre := p.Notes[0].Pitch
	if r.Step > 0 {
		even := Part{Beats: length(chords)}
		n := int(math.Round(even.Beats / r.Step))
		for i := range n {
			even.Notes = append(even.Notes, Note{At: float64(i) * even.Beats / float64(n), Len: r.Step, Pitch: centre, Hit: i})
		}
		p = even
	}
	p, err := overChords(p, chords)
	if err != nil {
		return p, err
	}
	var last, order []int
	was, began := -1, -1.0
	i := 0
	for j := range p.Notes {
		n := &p.Notes[j]
		k, from := changeAt(chords, n.At)
		if k != was || from != began {
			last = voicing(chords[k], centre, last)
			order, i = climb(last, r), 0
			was, began = k, from
		}
		n.Pitch = order[i%len(order)]
		i++
	}
	return p, nil
}

// climb is the order an arpeggio takes a chord's notes in.
func climb(chord []int, r Rule) []int {
	var up []int
	for o := range r.Octaves {
		for _, n := range chord {
			if n+12*o <= 127 {
				up = append(up, n+12*o)
			}
		}
	}
	switch r.How {
	case "down":
		slices.Reverse(up)
	case "updown":
		for k := len(up) - 2; k > 0; k-- {
			up = append(up, up[k])
		}
	}
	return up
}

// ringsFor is how many beats before a part stops a note is taken to be still
// ringing, where nothing says how long it is.
const ringsFor = 16

// Within is p from beat from on, and stopped early beats before its end:
// the notes outside are not played, and none that would go on past the stop
// does.
func (p Part) Within(from, early float64) Part {
	to := p.Beats - early
	out := Part{Beats: p.Beats}
	for _, n := range p.Notes {
		if n.At < from-1e-6 || n.At >= to-1e-6 {
			continue
		}
		if early > 0 && (n.Len == 0 && n.At+ringsFor > to || n.At+n.Len > to) {
			n.Len = to - n.At
		}
		out.Notes = append(out.Notes, n)
	}
	return out
}

// strummed starts each chord's notes one after another: up from the lowest,
// down from the highest, or each in turn.
func strummed(p Part, r Rule, bpm float64) Part {
	gap := r.Millis / 1000 * bpm / 60
	size := map[int]int{}
	for _, n := range p.Notes {
		size[n.Hit] = max(size[n.Hit], n.Voice+1)
	}
	out := Part{Beats: p.Beats, Notes: slices.Clone(p.Notes)}
	for i := range out.Notes {
		n := &out.Notes[i]
		k := n.Voice
		if r.How == "down" || r.How == "alternate" && n.Hit%2 == 1 {
			k = size[n.Hit] - 1 - n.Voice
		}
		n.At = math.Mod(n.At+float64(k)*gap, p.Beats)
	}
	return out
}

// Slid are the slide lines about the part called name.
func (s Score) Slid(name string) bool {
	return slices.ContainsFunc(s.About(name), func(r Rule) bool { return r.Kind == KindSlide })
}

// slides has p's notes glide from the ones before them, where its slide
// lines say: every line that holds in section, the later over the earlier.
// A note of a chord glides from the note of the chord before in its voice.
func (s Score) slides(p Part, name, section string) (Part, error) {
	var rules []Rule
	for _, r := range s.About(name) {
		if r.Kind == KindSlide && (len(r.Sections) == 0 || section != "" && slices.Contains(r.Sections, section)) {
			rules = append(rules, r)
		}
	}
	if len(rules) == 0 || len(p.Notes) == 0 {
		return p, nil
	}
	hits := p.hits()
	// bars are counted through the section: the part is played out to it
	most := 0
	for _, r := range rules {
		most = max(most, r.ToBar)
	}
	if long := float64(most) * s.bar(); most > 0 {
		if n := s.Bars[section]; n > 0 {
			long = float64(n) * s.bar()
		}
		if long > p.Beats {
			whole := p.Beats
			for whole < long-1e-9 {
				whole += p.Beats
			}
			if whole > MaxBars*s.bar() {
				return p, fmt.Errorf("bars %d is past the %d bars a part is played out to", most, MaxBars)
			}
			p = p.Over(whole)
		}
	}
	p.Notes = slices.Clone(p.Notes)
	before := map[int]int{} // by voice, the pitch before
	order := make([]int, len(p.Notes))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return p.Notes[order[i]].At < p.Notes[order[j]].At })
	for _, i := range order { // the part goes round: its first comes after its last
		before[p.Notes[i].Voice] = p.Notes[i].Pitch
	}
	for _, i := range order {
		n := &p.Notes[i]
		from := before[n.Voice]
		before[n.Voice] = n.Pitch
		for _, r := range rules {
			bar := int(n.At/s.bar()+1e-6) + 1
			if len(r.Notes) > 0 && !slices.Contains(r.Notes, n.Hit%hits+1) || r.ToBar > 0 && (bar < r.FromBar || bar > r.ToBar) {
				continue
			}
			if n.Ref == "" && from > 0 && from != n.Pitch {
				n.From, n.Glide = from, r.Glide
			}
		}
	}
	return p, nil
}
