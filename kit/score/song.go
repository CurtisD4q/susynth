package score

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/CurtisD4q/susynth/kit/music"
)

// Song is a whole song as notes: what a MIDI file holds, and what a set
// plays.
type Song struct {
	BPM      float64
	Num, Den int // its time signature
	Tempos   []Tempo
	Parts    []SongPart
}

// Tempo is a tempo and the beat it begins on.
type Tempo struct{ At, BPM float64 }

// SongPart is one instrument's notes, in beats from the song's start.
type SongPart struct {
	Name    string
	Program int    // General MIDI's instrument, from 0; -1: not said
	Drum    string // a drum's role (Roles), for a part that is one
	Notes   []Note
}

// BarBeats is how many beats (quarter notes) a bar of num/den has.
func BarBeats(num, den int) float64 { return float64(num) * 4 / float64(den) }

// Doc is a song written down: the standard form a .score file has, which
// belongs to no language. A set in any language is made from one, and one
// from any set.
//
//	score 1
//	bpm 142
//	time 4/4
//	part bass: instrument 34
//	part kick: drum 36
//	section a 8 bars: bass kick
//	pattern bass_1 2 bars: 36 _ _ 36 _ 48 _ _
//	pattern bass_1 vel 100 80
//	bass in a: bass_1
//
// Its lines from section on are those a set has as comments, and mean what
// they mean there; # begins a comment.
type Doc struct {
	BPM   float64   `json:"bpm"`
	Num   int       `json:"num"`
	Den   int       `json:"den"`
	Parts []DocPart `json:"parts"`
	Lines []string  `json:"lines"`
}

// DocPart is a part a Doc names.
type DocPart struct {
	Name    string `json:"name"`
	Program int    `json:"program"` // from 0; -1: not said
	Drum    int    `json:"drum"`    // the General MIDI note of the drum it is; 0: none
}

// Ext ends the name of a file with a Doc in it.
const Ext = ".score"

// Text is the Doc as its file has it.
func (d Doc) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "score 1\nbpm %s\ntime %d/%d\n", trim(d.BPM), d.Num, d.Den)
	for _, p := range d.Parts {
		switch {
		case p.Drum > 0:
			fmt.Fprintf(&b, "part %s: drum %d\n", p.Name, p.Drum)
		case p.Program >= 0:
			fmt.Fprintf(&b, "part %s: instrument %d\n", p.Name, p.Program+1)
		default:
			fmt.Fprintf(&b, "part %s\n", p.Name)
		}
	}
	for _, l := range d.Lines {
		b.WriteString(l + "\n")
	}
	return b.String()
}

func trim(v float64) string { return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64) }

var (
	docPart    = regexp.MustCompile(`^part\s+([a-z][a-z0-9_]*)\s*(?::\s*(instrument|drum)\s+([0-9]+))?$`)
	docTime    = regexp.MustCompile(`^time\s+([0-9]+)/([0-9]+)$`)
	docSection = regexp.MustCompile(`^section\s+([a-z][a-z0-9_]*)\s+([0-9]+)\s+bars?\s*:\s*(.*)$`)
	docTempo   = regexp.MustCompile(`^([a-z][a-z0-9_]*)\s+tempo\s+([0-9.]+)$`)
)

// MostBars is the longest song a Doc is read or written with.
const MostBars = 4096

// MostNotes is the most notes a song is read with, and MostParts the most
// parts: a part of a MIDI file is each track's and channel's.
const (
	MostNotes = 500_000
	MostParts = 1024
)

// mostRules is how many times the lines of a Doc may be gone through for
// its parts in its sections, lines and all.
const mostRules = 1 << 29

// ReadDoc reads a .score file. It is from anywhere, so a line it does not
// know is an error with its number.
func ReadDoc(text string) (Doc, error) {
	d := Doc{BPM: 120, Num: 4, Den: 4}
	begun := false
	for i, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		bad := func(format string, a ...any) (Doc, error) {
			return d, fmt.Errorf("line %d: %s", i+1, fmt.Sprintf(format, a...))
		}
		switch {
		case l == "" || strings.HasPrefix(l, "#"):
		case !begun:
			if l != "score 1" {
				return bad("a score file begins with the line score 1")
			}
			begun = true
		case strings.HasPrefix(l, "bpm "):
			v, err := strconv.ParseFloat(strings.TrimSpace(l[4:]), 64)
			if err != nil || !(v >= 20 && v <= 999) {
				return bad("a tempo is from 20 to 999")
			}
			d.BPM = v
		case docTime.MatchString(l):
			m := docTime.FindStringSubmatch(l)
			d.Num, _ = strconv.Atoi(m[1])
			d.Den, _ = strconv.Atoi(m[2])
			if err := GoodTime(d.Num, d.Den); err != nil {
				return bad("%v", err)
			}
		case docPart.MatchString(l):
			m := docPart.FindStringSubmatch(l)
			p := DocPart{Name: m[1], Program: -1}
			n, _ := strconv.Atoi(m[3])
			if m[2] != "" && (n < 1 || n > 128 || m[2] == "drum" && n > 127) {
				return bad("%d is no %s of General MIDI", n, m[2])
			}
			if m[2] == "drum" {
				p.Drum = n
			} else if m[2] != "" {
				p.Program = n - 1
			}
			if slices.ContainsFunc(d.Parts, func(o DocPart) bool { return o.Name == p.Name }) {
				return bad("there is a part called %s already", p.Name)
			}
			if len(d.Parts) >= 128 {
				return bad("a score has 128 parts at most")
			}
			d.Parts = append(d.Parts, p)
		case docSection.MatchString(l), docTempo.MatchString(l), l == "song repeat":
			d.Lines = append(d.Lines, l)
		default:
			r, ok := ReadLine(Line{i + 1, l})
			if !ok {
				return bad("%q is not a line of a score", l)
			}
			if r.Err != "" {
				return bad("%s", r.Err)
			}
			d.Lines = append(d.Lines, l)
		}
	}
	if !begun {
		return d, fmt.Errorf("it is empty: a score file begins with the line score 1")
	}
	return d, nil
}

// GoodTime is an error for a time signature no song has here.
func GoodTime(num, den int) error {
	if num < 1 || num > 16 || !slices.Contains([]int{2, 4, 8, 16}, den) || BarBeats(num, den) > 8 {
		return fmt.Errorf("%d/%d is not a time signature this plays: 1 to 16 over 2, 4, 8 or 16, and 8 beats a bar at most", num, den)
	}
	return nil
}

// Section is a section of a Doc.
type Section struct {
	Name  string
	Bars  int
	Parts []string
	All   bool
	Tempo float64
}

// Sections are the Doc's, in order.
func (d Doc) Sections() []Section {
	var out []Section
	for _, l := range d.Lines {
		if m := docSection.FindStringSubmatch(l); m != nil {
			n, _ := strconv.Atoi(m[2])
			s := Section{Name: m[1], Bars: n, Parts: strings.Fields(m[3])}
			s.All = slices.Contains(s.Parts, "all")
			out = append(out, s)
		}
	}
	for _, l := range d.Lines {
		if m := docTempo.FindStringSubmatch(l); m != nil {
			for i := range out {
				if out[i].Name == m[1] {
					out[i].Tempo, _ = strconv.ParseFloat(m[2], 64)
				}
			}
		}
	}
	return out
}

// Song is the Doc's notes, played out.
func (d Doc) Song() (Song, error) {
	out := Song{BPM: d.BPM, Num: d.Num, Den: d.Den}
	var lines []Line
	for i, l := range d.Lines {
		lines = append(lines, Line{i + 1, l})
	}
	sc := Score{Rules: Read(lines), Num: d.Num, Den: d.Den}
	secs := d.Sections()
	if len(secs) == 0 {
		return out, fmt.Errorf("it has no sections: section a 8 bars: all")
	}
	bar := BarBeats(d.Num, d.Den)
	total := 0
	sc.Bars = map[string]int{}
	for _, s := range secs {
		sc.Bars[s.Name] = s.Bars
		total += s.Bars
	}
	if total > MostBars {
		return out, fmt.Errorf("it is %d bars long; %d at most", total, MostBars)
	}
	if len(secs)*len(d.Parts)*len(d.Lines) > mostRules {
		return out, fmt.Errorf("it has more lines, parts and sections than any song: %d, %d and %d", len(d.Lines), len(d.Parts), len(secs))
	}
	notes := 0
	for _, p := range d.Parts {
		sp := SongPart{Name: p.Name, Program: p.Program}
		if p.Drum > 0 {
			sp.Drum = roleOfGM(p.Drum)
		}
		at := 0.0
		for _, s := range secs {
			long, had := float64(s.Bars)*bar, len(sp.Notes)
			if s.All || slices.Contains(s.Parts, p.Name) {
				own := Part{Beats: bar}
				play, err := sc.Play(p.Name, own, s.Name, d.BPM)
				if err == nil && play.Beats > 0 && len(play.Notes) > 0 {
					if float64(notes)+float64(len(play.Notes))*math.Floor(long/play.Beats) > MostNotes {
						return out, fmt.Errorf("it has more than %d notes", MostNotes)
					}
					for _, n := range play.Over(long).Notes {
						n.At += at
						sp.Notes = append(sp.Notes, n)
					}
				}
			}
			notes += len(sp.Notes) - had
			at += long
		}
		out.Parts = append(out.Parts, sp)
	}
	at := 0.0
	for _, s := range secs {
		bpm := d.BPM
		if s.Tempo > 0 {
			bpm = s.Tempo
		}
		out.Tempos = append(out.Tempos, Tempo{at, bpm})
		at += float64(s.Bars) * bar
	}
	return out, nil
}

// roleOfGM is the drum a General MIDI drum note is.
func roleOfGM(n int) string {
	switch n {
	case 35, 36:
		return "kick"
	case 37, 38, 39, 40:
		return "snare"
	case 42, 44:
		return "hat"
	case 46:
		return "open"
	case 49, 51, 52, 53, 55, 57, 59:
		return "ride"
	}
	return "perc"
}

// SplitDrums gives a kit's drums a part each, by what they are.
func (s Song) SplitDrums() Song {
	out := s
	out.Parts = nil
	byRole := map[string]*SongPart{}
	order := []string{"kick", "snare", "hat", "open", "ride", "perc"}
	for _, p := range s.Parts {
		if p.Drum == "" {
			out.Parts = append(out.Parts, p)
			continue
		}
		for _, n := range p.Notes {
			r := roleOfGM(n.Pitch)
			if byRole[r] == nil {
				nm := r
				if r == "open" {
					nm = "openhat"
				}
				byRole[r] = &SongPart{Name: nm, Program: -1, Drum: r}
			}
			n.Len = 0
			byRole[r].Notes = append(byRole[r].Notes, n)
		}
	}
	for _, r := range order {
		if p := byRole[r]; p != nil {
			sort.SliceStable(p.Notes, func(i, j int) bool { return p.Notes[i].At < p.Notes[j].At })
			out.Parts = append(out.Parts, *p)
		}
	}
	return out
}

// grid is how many steps a beat the notes are on: the coarsest that has
// nearly all of them near a step, and how far the furthest is then moved.
func (s Song) grid() (steps int, moved float64) {
	var at []float64
	for _, p := range s.Parts {
		for _, n := range p.Notes {
			at = append(at, n.At)
		}
	}
	off := func(q int) (mean, far, share float64) {
		in := 0
		for _, a := range at {
			d := math.Abs(a*float64(q)-math.Round(a*float64(q))) / float64(q)
			mean += d
			far = max(far, d)
			if d < 0.07 {
				in++
			}
		}
		return mean / float64(len(at)), far, float64(in) / float64(len(at))
	}
	if len(at) == 0 {
		return 4, 0
	}
	// meant reports whether the few notes q leaves far from a step are
	// where the finest grid has a step (three notes in a beat, once in the
	// song), and not only played loosely
	meant := func(q int) bool {
		n, sum := 0, 0.0
		for _, a := range at {
			if math.Abs(a*float64(q)-math.Round(a*float64(q)))/float64(q) >= 0.06 {
				n++
				sum += math.Abs(a*12-math.Round(a*12)) / 12
			}
		}
		return n > 0 && sum/float64(n) < 0.008
	}
	for _, q := range []int{1, 2, 3, 4, 6, 8, 12} {
		mean, far, share := off(q)
		if share >= 0.97 && mean < 0.025 && !meant(q) {
			return q, far
		}
	}
	_, far, _ := off(12)
	return 12, far
}

// block is how many bars are compared at a time to find what repeats.
const block = 4

// Tidy writes the song down with what repeats said once: each part's
// repeats are a pattern, and bars that go the same way are a section. said
// is what it changed to do so.
func (s Song) Tidy() (d Doc, said []string, err error) {
	d = Doc{BPM: s.BPM, Num: s.Num, Den: s.Den}
	bar := BarBeats(s.Num, s.Den)
	q, moved := s.grid()
	if moved > 0.002 {
		said = append(said, fmt.Sprintf("notes are put on a grid of %d steps a beat; the furthest moved %.0f ms", q, moved*60/s.BPM*1000))
	}
	end := 0.0
	for _, p := range s.Parts {
		for _, n := range p.Notes {
			end = max(end, n.At)
		}
	}
	bars := int(end/bar+1e-6) + 1
	if bars > MostBars {
		return d, said, fmt.Errorf("it is %d bars long; %d at most", bars, MostBars)
	}
	step := 1 / float64(q)
	type pat struct {
		name string
		part Part
	}
	pats := make([][]pat, len(s.Parts))
	var tuples [][]int // by block: each part's pattern, from 1; 0 is silence
	var sizes []int
	notes := make([][]Note, len(s.Parts))
	for i, p := range s.Parts {
		ns := slices.Clone(p.Notes)
		for j := range ns {
			ns[j].At = math.Round(ns[j].At*float64(q)) * step
			if ns[j].Len > 0 {
				ns[j].Len = min(MaxBars*BeatsPerBar, max(step/2, math.Round(ns[j].Len*8)/8))
			}
		}
		notes[i] = ns
		d.Parts = append(d.Parts, DocPart{Name: p.Name, Program: p.Program, Drum: drumOf(p)})
	}
	for b := 0; b < bars; b += block {
		n := min(block, bars-b)
		from, long := float64(b)*bar, float64(n)*bar
		row := make([]int, len(s.Parts))
		for i := range s.Parts {
			p := chunk(notes[i], from, long)
			if len(p.Notes) == 0 {
				continue
			}
			p = shortest(p, bar, same)
			k := slices.IndexFunc(pats[i], func(o pat) bool { return same(o.part, p) })
			if k < 0 {
				k = len(pats[i])
				pats[i] = append(pats[i], pat{s.Parts[i].Name + "_" + strconv.Itoa(k+1), p})
			}
			row[i] = k + 1
		}
		tuples, sizes = append(tuples, row), append(sizes, n)
	}
	// sections: blocks alike, one after another, are one; and one gone
	// back to later is the same music under a name of its own
	type sec struct {
		row  []int
		bars int
		name string
		at   float64
	}
	var secs []sec
	at := 0.0
	for i, row := range tuples {
		if k := len(secs) - 1; k >= 0 && slices.Equal(secs[k].row, row) && s.tempoAt(at) == s.tempoAt(secs[k].at) {
			secs[k].bars += sizes[i]
		} else {
			secs = append(secs, sec{row: row, bars: sizes[i], at: at})
		}
		at += float64(sizes[i]) * bar
	}
	letters := map[string]int{}
	used := map[string]int{}
	for i := range secs {
		key := fmt.Sprint(secs[i].row)
		k, had := letters[key]
		if !had {
			k = len(letters)
			letters[key] = k
		}
		nm := "s" + strconv.Itoa(k+1)
		if k < 26 {
			nm = string(rune('a' + k))
		}
		used[nm]++
		if used[nm] > 1 {
			nm += "_" + strconv.Itoa(used[nm])
		}
		secs[i].name = nm
	}
	for _, x := range secs {
		var in []string
		for i, k := range x.row {
			if k > 0 {
				in = append(in, s.Parts[i].Name)
			}
		}
		if len(in) == 0 { // a rest: a section names a part, which then has nothing to play
			in = []string{s.Parts[0].Name}
		}
		d.Lines = append(d.Lines, fmt.Sprintf("section %s %d bars: %s", x.name, x.bars, strings.Join(in, " ")))
	}
	for _, x := range secs {
		if t := s.tempoAt(x.at); math.Abs(t-s.BPM) > 0.05 {
			d.Lines = append(d.Lines, fmt.Sprintf("%s tempo %s", x.name, trim(t)))
		}
	}
	for _, x := range secs {
		if c := s.chordsOf(notes, x.at, float64(x.bars)*bar, bar); c != "" {
			d.Lines = append(d.Lines, x.name+" chords "+c)
		}
	}
	for i, p := range s.Parts {
		for k, pt := range pats[i] {
			d.Lines = append(d.Lines, written(pt.name, pt.part, bar, q)...)
			var in []string
			for _, x := range secs {
				if x.row[i] == k+1 {
					in = append(in, x.name)
				}
			}
			where := strings.Join(in, " ")
			if len(pats[i]) == 1 {
				where = "all"
			}
			d.Lines = append(d.Lines, fmt.Sprintf("%s in %s: %s", p.Name, where, pt.name))
		}
		if len(pats[i]) == 0 {
			said = append(said, p.Name+" has no notes")
		}
	}
	for _, x := range secs { // a section of rests: the part it names plays none
		if !slices.ContainsFunc(x.row, func(k int) bool { return k > 0 }) {
			d.Lines = append(d.Lines, fmt.Sprintf("%s in %s: _", s.Parts[0].Name, x.name))
		}
	}
	return d, said, nil
}

func drumOf(p SongPart) int {
	if p.Drum == "" || len(p.Notes) == 0 {
		return 0
	}
	count := map[int]int{}
	best := p.Notes[0].Pitch
	for _, n := range p.Notes {
		count[n.Pitch]++
		if count[n.Pitch] > count[best] {
			best = n.Pitch
		}
	}
	return best
}

func (s Song) tempoAt(at float64) float64 {
	bpm := s.BPM
	for _, t := range s.Tempos {
		if t.At <= at+1e-6 {
			bpm = t.BPM
		}
	}
	return bpm
}

// chunk is the notes that begin in long beats from from, once each, the
// notes that begin together one hit.
func chunk(notes []Note, from, long float64) Part {
	p := Part{Beats: long}
	seen := map[string]bool{}
	for _, n := range notes {
		if n.At < from-1e-6 || n.At >= from+long-1e-6 {
			continue
		}
		n.At = math.Round((n.At-from)*1e6) / 1e6
		k := fmt.Sprint(n.At, n.Pitch)
		if seen[k] {
			continue
		}
		seen[k] = true
		p.Notes = append(p.Notes, n)
	}
	sort.SliceStable(p.Notes, func(i, j int) bool {
		a, b := p.Notes[i], p.Notes[j]
		return a.At < b.At || a.At == b.At && a.Pitch < b.Pitch
	})
	h := -1
	for i := range p.Notes {
		if i == 0 || p.Notes[i].At > p.Notes[i-1].At {
			h++
		}
		p.Notes[i].Hit = h
	}
	return p
}

// shortest is p cut to the fewest bars that go round to make it.
func shortest(p Part, bar float64, same func(a, b Part) bool) Part {
	n := int(math.Round(p.Beats / bar))
	for k := 1; k < n; k++ {
		if n%k != 0 {
			continue
		}
		one := chunk(p.Notes, 0, float64(k)*bar)
		if len(one.Notes) > 0 && same(chunk(one.Over(p.Beats).Notes, 0, p.Beats), p) {
			return one
		}
	}
	return p
}

// same reports whether two parts are the same notes, played about as hard
// and held about as long.
func same(a, b Part) bool {
	if math.Abs(a.Beats-b.Beats) > 1e-6 || len(a.Notes) != len(b.Notes) {
		return false
	}
	hard, long := 0.0, 0.0
	for i, x := range a.Notes {
		y := b.Notes[i]
		if x.Pitch != y.Pitch || math.Abs(x.At-y.At) > 1e-4 {
			return false
		}
		hard += math.Abs(x.Level - y.Level)
		long += math.Abs(x.Len - y.Len)
	}
	n := float64(max(1, len(a.Notes)))
	return hard/n < 0.1 && long/n < 0.26
}

// written is a pattern's lines: its steps, and how hard and how long each
// is played where they are not all alike.
func written(name string, p Part, bar float64, q int) []string {
	bars := int(math.Round(p.Beats / bar))
	words := int(math.Round(p.Beats * float64(q)))
	at := map[int][]string{}
	var vel, long []float64
	last := -1
	for _, n := range p.Notes {
		k := int(math.Round(n.At * float64(q)))
		at[k] = append(at[k], strconv.Itoa(n.Pitch))
		if n.Hit != last {
			vel, long, last = append(vel, 0), append(long, 0), n.Hit
		}
		vel[len(vel)-1] = max(vel[len(vel)-1], n.Level)
		long[len(long)-1] = max(long[len(long)-1], n.Len)
	}
	// the fewest words that have every note at the start of its own
	by := words
	for k := range at {
		by = gcd(by, k)
	}
	steps := make([]string, words/by)
	for i := range steps {
		steps[i] = "_"
		if n := at[i*by]; n != nil {
			steps[i] = strings.Join(n, "+")
		}
	}
	head := name
	if bars > 1 {
		head += fmt.Sprintf(" %d bars", bars)
	}
	out := []string{"pattern " + head + ": " + strings.Join(steps, " ")}
	each := func(what string, v []float64, by float64) {
		var w []string
		for _, x := range v {
			if x <= 0 {
				w = append(w, "-")
			} else {
				w = append(w, trim(x*by))
			}
		}
		// said once for as many as go round
		for n := 1; n <= len(w); n++ {
			if round := func() bool {
				for i := range w {
					if w[i] != w[i%n] {
						return false
					}
				}
				return true
			}(); round {
				w = w[:n]
				break
			}
		}
		if len(w) > 0 && !(len(w) == 1 && w[0] == "-") {
			out = append(out, "pattern "+name+" "+what+" "+strings.Join(w, " "))
		}
	}
	for i := range vel {
		vel[i] = math.Round(vel[i]*127) / 127
	}
	each("vel", vel, 127)
	each("len", long, 1)
	return out
}

// Written is p as a pattern called name: its lines, cut to the fewest bars
// that go round to make exactly it.
func Written(name string, p Part, bar float64) ([]string, error) {
	p = chunk(p.Notes, 0, p.Beats)
	p = shortest(p, bar, func(a, b Part) bool {
		return math.Abs(a.Beats-b.Beats) < 1e-6 && slices.EqualFunc(a.Notes, b.Notes, func(x, y Note) bool {
			return x.Pitch == y.Pitch && math.Abs(x.At-y.At) < 1e-4 && math.Abs(x.Level-y.Level) < 1e-3 && math.Abs(x.Len-y.Len) < 1e-3
		})
	})
	if n := p.Beats / bar; n > MaxBars {
		return nil, fmt.Errorf("it goes %g bars without repeating, and a pattern has %d at most", n, MaxBars)
	}
	// the fewest steps a beat that every note is on
	for q := 1; q <= 960; q++ {
		on := func(v float64) bool { return math.Abs(v*float64(q)-math.Round(v*float64(q))) < 1e-3 }
		if on(p.Beats) && on(bar) && !slices.ContainsFunc(p.Notes, func(n Note) bool { return !on(n.At) }) {
			return written(name, p, bar, q), nil
		}
	}
	return nil, fmt.Errorf("its notes are on no grid of 960 steps a beat")
}

func gcd(a, b int) int {
	for b > 0 {
		a, b = b, a%b
	}
	return a
}

// chordsOf names the chord of each bar of a stretch, where the notes that
// sound in it are plainly one; "" where they are not in most of its bars.
func (s Song) chordsOf(notes [][]Note, from, long, bar float64) string {
	names := []string{"", "m", "7", "maj7", "m7", "sus4", "dim"}
	n := int(math.Round(long / bar))
	var out []string
	sure := 0
	for b := range n {
		var w [12]float64
		low, total := 128, 0.0
		for i, p := range s.Parts {
			if p.Drum != "" {
				continue
			}
			for _, x := range notes[i] {
				a, z := max(x.At, from+float64(b)*bar), min(x.At+max(x.Len, 0.25), from+float64(b+1)*bar)
				if z <= a+1e-6 {
					continue
				}
				w[x.Pitch%12] += z - a
				total += z - a
				low = min(low, x.Pitch)
			}
		}
		best, name := 0.0, ""
		if total > 0 {
			for pc := range 12 {
				for k, q := range names {
					c, _ := music.ParseChord(music.Name(pc, false)+q, music.ChordOctave)
					in, had := 0.0, 0
					for _, x := range c.Notes {
						in += w[x%12]
						if w[x%12] > 0.05*total {
							had++
						}
					}
					fit := in/total - 0.04*float64(k)
					if had < len(c.Notes) {
						fit -= 0.3
					}
					if low%12 == pc {
						fit += 0.15
					}
					if fit > best {
						best, name = fit, music.Name(pc, false)+q
					}
				}
			}
		}
		if best >= 0.8 {
			sure++
		} else if len(out) > 0 {
			name = out[len(out)-1] // the one before goes on
		}
		if name == "" {
			return ""
		}
		out = append(out, name)
	}
	if n == 0 || sure*4 < n*3 {
		return ""
	}
	for k := 1; k < len(out); k++ { // said once for as many bars as go round
		if len(out)%k == 0 && slices.Equal(out[k:], out[:len(out)-k]) {
			out = out[:k]
			break
		}
	}
	if len(out) > MaxBars {
		return ""
	}
	return strings.Join(out, " ")
}
