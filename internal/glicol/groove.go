package glicol

import (
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// A set says how its notes are played, beyond what Glicol's seq can say,
// in comments:
//
//	// swing 58                   every seq: the off-beat eighths come late
//	// swing 62 16                the off-beat sixteenths
//	// hat swing 66               one chain's seq (50: straight, though the set swings)
//	// humanise 8                 each note up to 8 ms early or late
//	// humanise 8 level 20        and up to 20% quieter
//	// keys humanise 12           one chain
//	// lead vel 127 80 100 60     how hard each note of the chain is played, 1 to 127
//	// lead len 0.5 0.25 1        how long each is held, in beats
//
// Swing is the share of each pair of eighths (or sixteenths) its first has:
// 50 is straight, 67 a triplet's shuffle, 75 a dotted note. A humanised
// note is off by the same little each time round, as a played part
// repeats, not by chance each time. vel and len name the chain's notes in
// order, rests left out, and go round again when there are more notes
// than numbers; a - leaves a note as it is.
//
// On glicol.org these are only comments: the set plays straight, every
// note at one level. Here the timing is given to Glicol in the seq itself
// (Grooved), and the levels and lengths go with each note (SeqStepsAt).
var (
	swingLine    = regexp.MustCompile(`^\s*//\s*(?:(~?[a-z][a-z0-9_]*)\s+)?swing\s+([0-9]+(?:\.[0-9]+)?)%?(?:\s+(8|16)(?:ths?)?)?\s*$`)
	humaniseLine = regexp.MustCompile(`^\s*//\s*(?:(~?[a-z][a-z0-9_]*)\s+)?humani[sz]e\s+([0-9]+(?:\.[0-9]+)?)(?:\s*ms)?(?:\s+level\s+([0-9]+(?:\.[0-9]+)?)%?)?\s*$`)
	velLine      = regexp.MustCompile(`^\s*//\s*(~?[a-z][a-z0-9_]*)\s+vel\s+((?:[0-9]+|-)(?:\s+(?:[0-9]+|-))*)\s*$`)
	lenLine      = regexp.MustCompile(`^\s*//\s*(~?[a-z][a-z0-9_]*)\s+len\s+((?:[0-9]*\.?[0-9]+|-)(?:\s+(?:[0-9]*\.?[0-9]+|-))*)\s*$`)
)

// What a set may ask for.
const (
	MinSwing, MaxSwing = 50, 75 // percent
	MaxHumanise        = 50     // milliseconds
	MaxHumaniseLevel   = 50     // percent
	MaxVel             = 127
	MinLen, MaxLen     = 1.0 / 64, 64 // beats
)

// Groove is how a chain's notes are moved from where its seq writes them.
type Groove struct {
	Swing      float64 // percent, 50 for straight
	Unit       int     // the note swung: 8 or 16
	Human      float64 // milliseconds a note may be early or late
	HumanLevel float64 // percent a note may be quieter
}

// Straight reports whether the groove moves nothing in time.
func (g Groove) Straight() bool { return g.Swing <= MinSwing && g.Human == 0 }

const (
	howSwing    = "swing reads // swing 58 (50 straight to 75, the off-beat eighths late; // swing 58 16 for sixteenths), or // CHAIN swing 58 for one chain"
	howHumanise = "humanise reads // humanise 8 (each note up to that many ms off, to 50; level 20 after it, up to that many percent quieter), or // CHAIN humanise 8"
	howVel      = "a chain's levels read // CHAIN vel 127 80 100 (1 to 127 for each note in turn, - to leave one)"
	howLen      = "a chain's lengths read // CHAIN len 0.5 1 0.25 (beats for each note in turn, - to leave one)"
)

// readGroove reads the swing, humanise, vel and len comments.
func (s *Set) readGroove() {
	s.grooves = map[string]Groove{}
	set := func(chain string, change func(*Groove)) {
		g, ok := s.grooves[chain]
		if !ok {
			g = Groove{Swing: MinSwing, Unit: 8}
			if chain != "" {
				g.Swing, g.Unit, g.Human, g.HumanLevel = -1, 0, -1, -1 // not said for the chain: the set's
			}
		}
		change(&g)
		s.grooves[chain] = g
	}
	for _, c := range s.Said(KindSwing) {
		if v, unit, ok := readSwing(c); ok {
			set(c.m[1], func(g *Groove) { g.Swing, g.Unit = v, unit })
		}
	}
	for _, c := range s.Said(KindHumanise) {
		if ms, level, ok := readHumanise(c); ok {
			set(c.m[1], func(g *Groove) { g.Human, g.HumanLevel = ms, level })
		}
	}
	s.Vels, s.Lens = map[string][]float64{}, map[string][]float64{}
	for _, c := range s.Said(KindVel) {
		if v, ok := readPattern(c.m[2], 1, MaxVel); ok {
			for i := range v {
				v[i] /= MaxVel
			}
			s.Vels[c.m[1]] = v
		}
	}
	for _, c := range s.Said(KindLen) {
		if v, ok := readPattern(c.m[2], MinLen, MaxLen); ok {
			s.Lens[c.m[1]] = v
		}
	}
}

func readSwing(c Comment) (swing float64, unit int, ok bool) {
	swing, _ = strconv.ParseFloat(c.m[2], 64)
	unit = 8
	if c.m[3] == "16" {
		unit = 16
	}
	return swing, unit, swing >= MinSwing && swing <= MaxSwing
}

func readHumanise(c Comment) (ms, level float64, ok bool) {
	ms, _ = strconv.ParseFloat(c.m[2], 64)
	if c.m[3] != "" {
		level, _ = strconv.ParseFloat(c.m[3], 64)
	}
	return ms, level, ms <= MaxHumanise && level <= MaxHumaniseLevel
}

// readPattern reads numbers from lo to hi; a - is 0, a note left as it is.
func readPattern(text string, lo, hi float64) ([]float64, bool) {
	var out []float64
	for _, w := range strings.Fields(text) {
		if w == "-" {
			out = append(out, 0)
			continue
		}
		v, err := Number(w)
		if err != nil || v < lo || v > hi {
			return nil, false
		}
		out = append(out, v)
	}
	return out, len(out) > 0
}

// GrooveOf is how the notes of the chain called name are moved: what the
// set says for every chain, but for what it says of this one.
func (s *Set) GrooveOf(name string) (out Groove) {
	if isOld(name) { // a set going out: its own groove is in its seqs already (MixOut)
		return Groove{Swing: MinSwing, Unit: 8}
	}
	g, ok := s.grooves[""]
	if !ok {
		g = Groove{Swing: MinSwing, Unit: 8}
	}
	defer func() {
		if slidName.MatchString(name) {
			out.Human = 0 // its seqs move together
		}
	}()
	if c, ok := s.grooves[scoredFor(name)]; ok && name != "" {
		if c.Swing >= 0 {
			g.Swing, g.Unit = c.Swing, c.Unit
		}
		if c.Human >= 0 {
			g.Human, g.HumanLevel = c.Human, c.HumanLevel
		}
	}
	return g
}

func (s *Set) grooveMistakes() []Mistake {
	var out []Mistake
	chain := func(c Comment, what string) bool {
		if name := c.m[1]; name != "" && !s.has(name) {
			out = append(out, Mistake{c.Line, what + ": the code has no chain called " + name})
			return false
		}
		return true
	}
	for _, c := range s.Said(KindSwing) {
		if _, _, ok := readSwing(c); !ok {
			out = append(out, Mistake{c.Line, fmt.Sprintf("// %s: swing is from %d (straight) to %d", c.Text, MinSwing, MaxSwing)})
		} else {
			chain(c, "swing")
		}
	}
	for _, c := range s.Said(KindHumanise) {
		if _, _, ok := readHumanise(c); !ok {
			out = append(out, Mistake{c.Line, fmt.Sprintf("// %s: a note may be up to %d ms off, and up to %d%% quieter", c.Text, MaxHumanise, MaxHumaniseLevel)})
		} else {
			chain(c, "humanise")
		}
	}
	steps := s.steps(0)
	one := func(c Comment, what string) {
		name := c.m[1]
		switch st, heard := steps[name]; {
		case strings.HasPrefix(name, "~"):
			out = append(out, Mistake{c.Line, what + " is said of a chain that is heard, as it is its sound that is turned up and down: " + name + " is not heard by itself"})
		case !heard:
			out = append(out, Mistake{c.Line, what + ": the code has no chain called " + name})
		case len(st.Steps) == 0:
			out = append(out, Mistake{c.Line, what + ": " + name + " has no one seq whose notes these could be (none, or more than one)"})
		}
	}
	for _, c := range s.Said(KindVel) {
		if _, ok := readPattern(c.m[2], 1, MaxVel); !ok {
			out = append(out, Mistake{c.Line, fmt.Sprintf("// %s: a level is from 1 to %d", c.Text, MaxVel)})
		} else {
			one(c, "vel")
		}
	}
	for _, c := range s.Said(KindLen) {
		if _, ok := readPattern(c.m[2], MinLen, MaxLen); !ok {
			out = append(out, Mistake{c.Line, fmt.Sprintf("// %s: a length is from 1/64 of a beat to %d beats", c.Text, MaxLen)})
		} else {
			one(c, "len")
		}
	}
	// a swing a seq cannot be given: its bar does not come round on the beat swung
	for _, q := range s.seqs() {
		if g := s.GrooveOf(q.chain); g.Swing > MinSwing && !q.swings(g, s.Bar()) {
			line := q.line
			for _, c := range s.Said(KindSwing) {
				if c.m[1] == q.chain {
					line = c.Line
				}
			}
			out = append(out, Mistake{line, "swing: the seq of " + q.chain + " " + q.why(g) + ", so it plays straight"})
		}
	}
	return out
}

// seqNode is one seq of the code: where its words are, and how fast it
// goes round.
type seqNode struct {
	chain    string
	line     int
	from, to int     // its words, in bytes of the line
	words    []word  // of the line without its comment
	speed    float64 // of the chain, 0 when it is not a number
	steps    []Step
	whole    bool // every part of every word is a note, a ~chain or a rest
}

// swings reports whether the seq can be swung by g: it goes round in a
// whole number of the pairs of notes swung.
func (q seqNode) swings(g Groove, bar float64) bool {
	if q.speed <= 0 || !q.whole || len(q.words) == 0 {
		return false
	}
	pairs := float64(g.Unit) / 2 * bar / 4 / q.speed // in one time round
	return pairs >= 1-1e-9 && math.Abs(pairs-math.Round(pairs)) < 1e-9
}

func (q seqNode) why(g Groove) string {
	switch {
	case q.speed <= 0:
		return "goes at a speed that is not a number"
	case !q.whole:
		return "has a word that is not notes and rests"
	}
	return fmt.Sprintf("goes round %s times a bar, which does not hold a whole number of pairs of %dths", strconv.FormatFloat(q.speed, 'g', 4, 64), g.Unit)
}

// seqs finds every seq of the code.
func (s *Set) seqs() []seqNode {
	var out []seqNode
	for _, c := range s.Chains {
		speed := 1.0
		for ln := c.First; ln <= c.Last; ln++ {
			line := stripComment(s.Lines[ln-1])
			start := 0
			if ln == c.First {
				start = strings.Index(line, ":") + 1
			}
			for _, node := range splitNodes(line, start) {
				words := fieldsAt(line, node.from, node.to)
				if len(words) == 0 {
					continue
				}
				switch words[0].text {
				case "speed":
					speed = 0
					if len(words) > 1 {
						if v, err := Number(words[1].text); err == nil && v > 0 {
							speed = v
						}
					}
				case "seq":
					if len(words) < 2 {
						continue
					}
					q := seqNode{chain: c.Name, line: ln, from: words[1].from, to: words[len(words)-1].to, words: words[1:], speed: speed, whole: true}
					q.steps = seqSteps(line, ln, q.words)
					notes := 0
					for _, w := range q.words {
						for _, p := range splitCompound(w.text) {
							if p.text != "_" {
								notes++
							}
						}
					}
					q.whole = notes == len(q.steps)
					out = append(out, q)
				}
			}
		}
	}
	return out
}

// chance is a number from 0 up to 1 that is always the same for the same
// chain, note and purpose: what "by chance" is, for a part that repeats.
func chance(chain string, note int, purpose string) float64 {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%s/%d/%s", chain, note, purpose) // a hash takes every write
	return float64(h.Sum64()>>11) / (1 << 53)
}

// moved is where each step of a seq is played, from 0 up to 1 of its time
// round, under the chain's groove at a tempo: swung, then humanised.
func (s *Set) moved(q seqNode, bpm float64) []float64 {
	g := s.GrooveOf(q.chain)
	out := make([]float64, len(q.steps))
	swing := g.Swing > MinSwing && q.swings(g, s.Bar())
	for i, st := range q.steps {
		t := st.At
		if swing {
			pair := 2 / float64(g.Unit) * 4 / s.Bar() * q.speed // of the time round
			x := t / pair
			n := math.Floor(x)
			f, share := x-n, g.Swing/100
			if f < 0.5 {
				f = f * share / 0.5
			} else {
				f = share + (f-0.5)*(1-share)/0.5
			}
			t = (n + f) * pair
		}
		if g.Human > 0 && bpm > 0 && q.speed > 0 && q.whole {
			round := 240 / bpm / q.speed // seconds
			t += (2*chance(q.chain, i, "time") - 1) * g.Human / 1000 / round
		}
		t -= math.Floor(t)
		out[i] = t
	}
	return out
}

// played is a seq as it is given to Glicol under the chain's groove at a
// tempo: its words written anew, and where each of its steps is then
// played, from 0 up to 1 of its time round. Not moved: the seq is left as
// it is written, and its steps are where it writes them.
func (s *Set) played(q seqNode, bpm float64) (words []string, at []float64, moved bool) {
	at = make([]float64, len(q.steps))
	for i, st := range q.steps {
		at[i] = st.At
	}
	if !q.whole || q.speed <= 0 || s.GrooveOf(q.chain).Straight() {
		return nil, at, false
	}
	want := s.moved(q, bpm)
	for i := range want {
		if math.Abs(want[i]-at[i]) > 1e-12 {
			moved = true
		}
	}
	if !moved {
		return nil, at, false
	}
	words, at = seqWords(q.steps, want, len(q.words))
	return words, at, true
}

// Grooved is code as it is given to Glicol to play with the set's swing
// and humanise, at a tempo: each seq that is moved is written anew, its
// notes where they are to be played (a note a third of the way through its
// step is _60_), and the comments that asked for it are left empty, so
// that what is given is moved no further if it is given again. Every line
// keeps its number, and a set that moves nothing is given as it is.
func Grooved(code string, bpm float64) string {
	s := Parse(code)
	if len(s.Said(KindSwing))+len(s.Said(KindHumanise)) == 0 {
		return code
	}
	r := s.Rewrite()
	for _, q := range s.seqs() {
		if !q.whole || q.speed <= 0 || s.GrooveOf(q.chain).Straight() {
			continue
		}
		words, _, moved := s.played(q, bpm)
		if !moved {
			continue
		}
		line := s.Lines[q.line-1]
		r.SetSpan(q.line, runeCol(line, q.from), runeCol(line, q.to), strings.Join(words, " "))
	}
	if !r.Changed() {
		return code
	}
	// what was asked is done: the comments that asked are taken out, so
	// that code given twice is not moved twice
	for _, c := range s.Comments {
		if c.Kind == KindSwing || c.Kind == KindHumanise {
			r.SetLine(c.Line, "//")
		}
	}
	return r.Text()
}

// The finest a step is cut to place a note in it, and how near its place a
// note must be to be put on a coarser cut.
const (
	maxCut   = 96
	cutSlack = 1.0 / 256
)

// seqWords writes a seq of n words whose notes are played at at, from 0 up
// to 1 of its time round, and says where each then is: a word with notes
// off its start is cut into as many parts as place them (60 a third of the
// way in is _60_), and a note is on the part nearest its place.
func seqWords(steps []Step, at []float64, n int) (words []string, placed []float64) {
	type note struct {
		f    float64 // from 0 up to 1 of its word
		text string
		step int
	}
	placed = make([]float64, len(steps))
	in := make([][]note, n)
	for i, st := range steps {
		x := at[i] * float64(n)
		w := int(math.Floor(x + 1e-9))
		if w >= n {
			w = n - 1
		}
		in[w] = append(in[w], note{math.Max(0, x-float64(w)), st.Span.Text, i})
	}
	out := make([]string, n)
	for w, notes := range in {
		if len(notes) == 0 {
			out[w] = "_"
			continue
		}
		// the coarsest cut that has every note near its place, each on a part of its own
		cut, parts := maxCut, []int(nil)
		for q := 1; q <= maxCut; q++ {
			at, used, fits := make([]int, len(notes)), map[int]bool{}, true
			for i, nt := range notes {
				p := int(math.Round(nt.f * float64(q)))
				if p >= q || used[p] || (q < maxCut && math.Abs(float64(p)/float64(q)-nt.f) > cutSlack) {
					fits = false
					break
				}
				at[i], used[p] = p, true
			}
			if fits {
				cut, parts = q, at
				break
			}
		}
		if parts == nil { // too many notes too close: each on the next part free
			used := map[int]bool{}
			for _, nt := range notes {
				p := min(cut-1, int(nt.f*float64(cut)))
				for used[p] && p < cut-1 {
					p++
				}
				for used[p] && p > 0 {
					p--
				}
				parts, used[p] = append(parts, p), true
			}
		}
		cells := make([]string, cut)
		for i := range cells {
			cells[i] = "_"
		}
		for i, nt := range notes {
			cells[parts[i]] = nt.text
		}
		var b strings.Builder
		for i, c := range cells {
			// two numbers side by side would read as one: 60 then 62 is 60_62 only with a rest between
			if i > 0 && c != "_" && cells[i-1] != "_" && !(strings.HasPrefix(c, "~") && strings.HasPrefix(cells[i-1], "~")) {
				cells = nil
				break
			}
			b.WriteString(c)
		}
		for i, nt := range notes {
			placed[nt.step] = (float64(w) + float64(parts[i])/float64(cut)) / float64(n)
		}
		if cells == nil { // cut twice as fine, so a rest lies between them
			fine := make([]string, 2*cut)
			for i := range fine {
				fine[i] = "_"
			}
			for i, nt := range notes {
				fine[2*parts[i]] = nt.text
			}
			b.Reset()
			for _, c := range fine {
				b.WriteString(c)
			}
		}
		out[w] = b.String()
	}
	return out, placed
}
