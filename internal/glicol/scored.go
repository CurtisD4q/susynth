package glicol

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
	"github.com/susynth/susynth-glicol/internal/synth"
)

// What package score needs of a language, for Glicol: the notes a chain is
// written with, as a Part (part); a Part written as a seq (writeSeq); and
// a set with the parts its score lines shape written in their place, for
// Glicol to play (ScoreFor). Only Glicol is given that: the set keeps its
// lines, and each line of the code keeps its number.
//
//	// chords Am F
//	// pad follows chords
//	pad: seq 60 >> sawsynth 0.1 1 >> lpf 900 1
//
// is given as
//
//	pad: ~pad__s0v0 >> add ~pad__s0v1 >> add ~pad__s0v2 >> mul 0.577 >> lpf 900 1
//	~pad__s0v0: speed 0.5 >> seq 57 57 >> sawsynth 0.1 1
//	…
//
// A chain has the same voices all through a song, as many as its fullest
// chord in any section, so that Glicol's seqs go on from the start and stay
// on its clock to the sample: a section gives them other notes, turned so
// that their first is on the section's bar. The number after __s goes up
// when the set is run again with other voices: those are new to Glicol,
// and a seq new to it begins where it is taken in.

// written is a chain's notes, the synth they start, and what is after it.
// A ~chain that is a seq alone, for others to be struck by (~kt: seq 60 _),
// has no synth: a lower note of it strikes them softer.
type written struct {
	part  score.Part
	synth string
	after []string
}

// part reads the notes of the chain called name: one written seq … >>
// synth …, with speed before it or not. It is the one way a chain's notes
// are read to be worked on.
func (s *Set) part(name string) (written, error) {
	const how = "its line should start seq … >> sawsynth … (or another synth, a drum or sp), with speed before it or not"
	c, ok := s.Chain(name)
	if !ok {
		return written{}, fmt.Errorf("there is no chain called %s", name)
	}
	var body []string
	for _, l := range s.Lines[c.First-1 : c.Last] {
		body = append(body, stripComment(l))
	}
	_, nodes, _ := strings.Cut(strings.Join(body, " "), ":")
	speed, w := 1.0, written{}
	var steps []string
	for _, n := range strings.Split(nodes, ">>") {
		n = strings.Join(strings.Fields(strings.NewReplacer("|", " ", ";", " ").Replace(n)), " ")
		f := strings.Fields(n)
		switch {
		case len(f) == 0:
		case w.synth != "":
			w.after = append(w.after, n)
		case len(f) == 2 && f[0] == "speed" && steps == nil:
			v, err := Number(f[1])
			if err != nil || v <= 0 {
				return w, fmt.Errorf("its speed (%s) is not a number", f[1])
			}
			speed = v
		case len(f) > 1 && f[0] == "seq" && steps == nil:
			steps = f[1:]
		case steps != nil && playable[f[0]]:
			w.synth = n
		default:
			return w, fmt.Errorf("%s (%q is neither)", how, n)
		}
	}
	if w.synth == "" && (steps == nil || !strings.HasPrefix(name, "~")) {
		return w, fmt.Errorf("%s", how)
	}
	p, err := score.Steps(steps, s.Bar()/speed)
	if err != nil {
		return w, err
	}
	w.part = p
	return w, nil
}

// seqTidy is the most words a bar of a seq is written with before its
// notes are placed inside words instead.
const seqTidy = 32

// writeSeq is p as the nodes that play it: speed, if it is not a bar long,
// and a seq. It is the one way notes become Glicol. A seq plays one note
// at a time, so p is one voice. bar is a bar's beats.
func writeSeq(p score.Part, bar float64) string {
	head := ""
	if p.Beats != bar {
		sp := strconv.FormatFloat(bar/p.Beats, 'f', -1, 64)
		if !strings.Contains(sp, ".") {
			sp += ".0"
		}
		head = "speed " + sp + " >> "
	}
	if len(p.Notes) == 0 {
		return head + "seq _"
	}
	bars := p.Beats / bar
	steps, at := make([]Step, len(p.Notes)), make([]float64, len(p.Notes))
	for i, n := range p.Notes {
		text := n.Ref
		if text == "" {
			text = strconv.Itoa(n.Pitch)
		}
		steps[i] = Step{At: n.At / p.Beats, Note: n.Pitch, Span: Span{Text: text}}
		at[i] = steps[i].At
	}
	// the fewest words that have every note at the start of its own, or
	// sixteenths with the notes placed in them
	words := max(1, int(math.Round(4*p.Beats)))
	for n := 1; n <= int(seqTidy*max(1, bars)); n++ {
		used := map[int]bool{}
		if !slices.ContainsFunc(at, func(a float64) bool {
			x := a * float64(n)
			k := int(math.Round(x))
			off := math.Abs(x-float64(k)) > 1e-6*float64(n) || used[k] || k >= n
			used[k] = true
			return off
		}) {
			words = n
			break
		}
	}
	ws, _ := seqWords(steps, at, words)
	return head + "seq " + strings.Join(ws, " ")
}

// writeSped is writeSeq with its speed said even when it is 1: a seq that
// had another keeps it in Glicol when the speed node before it goes.
func writeSped(p score.Part, bar float64) string {
	if p.Beats == bar {
		return "speed 1.0 >> " + writeSeq(p, bar)
	}
	return writeSeq(p, bar)
}

var scoredName = regexp.MustCompile(`^~([a-z][a-z0-9_]*?)__s[0-9]+v[0-9]+$`)

// scoredFor is the chain that name plays a voice of, where the score made
// it, or name.
func scoredFor(name string) string {
	if m := scoredName.FindStringSubmatch(name); m != nil {
		return m[1]
	}
	return name
}

// ShapedChains are the chains the set's score lines shape, in the order of
// the code.
func (s *Set) ShapedChains() []string {
	var out []string
	if len(s.Score.Rules) == 0 {
		return nil
	}
	for _, c := range s.Chains {
		if about := s.Score.About(c.Name); len(about) > 0 && !s.standsAside(c.Name, about) {
			out = append(out, c.Name)
		}
	}
	return out
}

// standsAside reports whether the chain called name is only a drummer's by
// its name, and is not one he can play: its sound is made some other way
// (~kick is mixed from others), or it is called drums and is no kit.
func (s *Set) standsAside(name string, about []score.Rule) bool {
	kit := false
	for _, r := range about {
		role, said := r.Drum(name)
		if role == "" || said {
			return false
		}
		kit = role == "kit"
	}
	if _, err := s.part(name); err != nil {
		return true
	}
	return kit && !slices.ContainsFunc(s.Plugs, func(u PlugUse) bool { return u.Chain == name && !u.Effect && !u.Voice })
}

// struck is p for a chain with no synth: how hard each note is played is
// how high it is, an octave for half.
func struck(p score.Part) score.Part {
	out := score.Part{Beats: p.Beats}
	for _, n := range p.Notes {
		if n.Level > 0 && n.Ref == "" {
			n.Pitch = max(1, n.Pitch+int(math.Round(12*math.Log2(n.Level))))
		}
		out.Notes = append(out.Notes, n)
	}
	return out
}

// playIn is what the chain called name, written as w, plays in section.
func (s *Set) playIn(name string, w written, section string, bpm float64) (score.Part, error) {
	p, err := s.Score.Play(name, w.part, section, bpm)
	if err != nil {
		return w.part, err
	}
	for _, n := range p.Notes {
		if n.Voice > 0 && n.Ref != "" {
			return w.part, fmt.Errorf("a chord's notes are numbers")
		}
	}
	if w.synth == "" {
		if p.Voices() > 1 {
			return w.part, fmt.Errorf("it has no synth of its own, so it plays one note at a time")
		}
		p = struck(p)
	}
	// Glicol's own drums have no pitch, and a low note strikes them softly:
	// they are struck by the note the chain is written with
	if node, _, _ := strings.Cut(w.synth, " "); node == "bd" || node == "sn" || node == "hh" {
		p.Notes = slices.Clone(p.Notes)
		for i := range p.Notes {
			if len(w.part.Notes) > 0 && w.part.Notes[0].Ref == "" {
				p.Notes[i].Pitch = w.part.Notes[0].Pitch
			}
		}
	}
	// drums stay as they are in a section's key: moved back by what Keyed
	// will move them, where it will
	if i := s.Song.Index(section); i >= 0 && s.Song.Sections[i].Key != 0 && s.drummers(name, section) {
		if !keyless(w.synth) {
			if back, err := p.Moved(-s.Song.Sections[i].Key); err == nil {
				p = back
			}
		}
	}
	return p, nil
}

// keyless reports whether a section's key leaves what synth plays as it is.
func keyless(synth string) bool {
	node, _, _ := strings.Cut(synth, " ")
	return node == "bd" || node == "sn" || node == "hh" || node == "sp"
}

// drummers reports whether a drummer plays the chain called name in section.
func (s *Set) drummers(name, section string) bool {
	return slices.ContainsFunc(s.Score.About(name), func(r score.Rule) bool {
		role, _ := r.Drum(name)
		return role != "" && (len(r.Sections) == 0 || slices.Contains(r.Sections, section))
	})
}

// Scored is a set as Glicol plays it in a section.
type Scored struct {
	Code    string
	Section string
	// At is the beat the section begins on, for its parts to begin there.
	At float64
	// Key is how many semitones the section moves the notes, once they are
	// Glicol's (Keyed).
	Key    int
	chains map[string]scoredChain
}

type scoredChain struct {
	fresh int      // the number its voices are named with
	born  float64  // the beat its seqs began on
	names []string // the chain each voice is on, in order
	still bool     // what plays it has no key: a drum of Glicol's, or a sample
	part  score.Part
}

// ScoreFor is code with every chain its score lines shape written as it
// plays in section ("": the set has none, or none plays) from beat at, at
// bpm. was is what Glicol plays now, whose seqs go on (nil: they all begin
// on beat at). now is the beat from which a chain with other voices than
// it had begins.
func ScoreFor(code, section string, bpm, at float64, was *Scored, now float64) *Scored {
	s := Parse(code)
	out := &Scored{Code: code, Section: section, At: at}
	shaped := s.ShapedChains()
	if len(shaped) == 0 {
		return out
	}
	out.chains = map[string]scoredChain{}
	r := s.Rewrite()
	var added []string
	for _, name := range shaped {
		w, err := s.part(name)
		if err != nil {
			continue // said by scoreMistakes; it plays as it is written
		}
		play := func(sec string) score.Part {
			p, _ := s.playIn(name, w, sec, bpm)
			return p
		}
		p, n := play(section), 1
		for _, sec := range s.sectionNames() {
			n = max(n, play(sec).Voices())
		}
		sc := scoredChain{born: at, still: keyless(w.synth)}
		stem := "~" + strings.TrimPrefix(name, "~") + "__s"
		nameThem := func() {
			sc.names = nil
			for v := range n {
				sc.names = append(sc.names, stem+strconv.Itoa(sc.fresh)+"v"+strconv.Itoa(v))
			}
			if n == 1 {
				sc.names = []string{name} // the chain itself
			}
		}
		if was != nil {
			sc.born = now
			b, had := was.chains[name]
			if had {
				sc.fresh = b.fresh
			}
			nameThem()
			switch {
			case had && slices.Equal(b.names, sc.names):
				sc.born = b.born
			case had:
				sc.fresh++
			}
		}
		nameThem()
		sc.part = p.Turned(at - sc.born)
		line := name + ": "
		if n == 1 {
			line += writeSped(sc.part.Voice(0), s.Bar())
			if w.synth != "" {
				line += " >> " + w.synth
			}
		} else {
			for v, nm := range sc.names {
				added = append(added, nm+": "+writeSped(sc.part.Voice(v), s.Bar())+" >> "+w.synth)
				if v > 0 {
					line += " >> add "
				}
				line += nm
			}
			// a chord as loud as a note
			line += " >> mul " + strconv.FormatFloat(1/math.Sqrt(float64(max(1, p.Voices()))), 'f', 3, 64)
		}
		for _, a := range w.after {
			line += " >> " + a
		}
		c, _ := s.Chain(name)
		r.SetLine(c.First, line)
		for l := c.First + 1; l <= c.Last; l++ {
			r.SetLine(l, "")
		}
		out.chains[name] = sc
	}
	for _, c := range s.Said(KindScore) {
		r.SetLine(c.Line, "//") // done: not to be done again
	}
	if len(added) > 0 {
		r.Append(false, strings.Join(added, "\n"))
	}
	out.Code = r.Text()
	return out
}

// Begun is the scored set with the beat everything of it began on, for one
// made before that was known. It is a copy: what plays may be reading c.
func (c *Scored) Begun(beat float64) *Scored {
	out := *c
	out.At, out.chains = beat, maps.Clone(c.chains)
	for name, sc := range out.chains {
		sc.born = beat
		out.chains[name] = sc
	}
	return &out
}

// Fresh reports whether the scored set has chains with other voices than
// was gives them, so that Glicol should take it in on a bar line for them
// to begin there.
func (c *Scored) Fresh(was *Scored) bool {
	for name, sc := range c.chains {
		if b, had := was.chains[name]; !had && len(sc.names) > 1 || had && !slices.Equal(b.names, sc.names) {
			return true
		}
	}
	return false
}

// Steps are the steps of the set's chains as SeqStepsAt gives them, and
// for a chain the score shapes the notes of all its voices, each with what
// the set says of its hit: the notes of a chord are one note to vel and
// len. They light the chain's name, as no one place is where they are
// written.
func (c *Scored) Steps(bpm float64) map[string]Steps {
	s := Parse(c.Code)
	all := s.steps(bpm)
	if c.Key != 0 {
		// the notes as the section's key has them, where they are written
		if keyed, why := Keyed(c.Code, c.Key); why == "" {
			moved := Parse(keyed).steps(bpm)
			for name, st := range all {
				to := moved[name].Steps
				if len(to) != len(st.Steps) {
					continue
				}
				st.Steps = slices.Clone(st.Steps)
				for i := range to {
					st.Steps[i].Note = to[i].Note
				}
				all[name] = st
			}
		}
	}
	if len(c.chains) == 0 {
		return all
	}
	seqs := map[string]seqNode{}
	for _, q := range s.seqs() {
		seqs[q.chain] = q
	}
	note := func(n score.Note, still bool) int {
		if n.Pitch == 0 || still {
			return n.Pitch // 0: picked as it plays
		}
		return n.Pitch + c.Key
	}
	for name, sc := range c.chains {
		if strings.HasPrefix(name, "~") {
			continue // not heard by itself: what it strikes has its steps
		}
		st := Steps{Name: all[name].Name, Speed: s.Bar() / sc.part.Beats, Fresh: sc.fresh + 1}
		vel, length, g := s.Vels[name], s.Lens[name], s.GrooveOf(name)
		for v, on := range sc.names {
			q, ok := seqs[on]
			notes := sc.part.Voice(v).Notes
			if !ok || len(q.steps) != len(notes) {
				continue
			}
			_, at, _ := s.played(q, bpm)
			for i, n := range notes {
				x := Step{At: at[i], Note: note(n, sc.still), Span: st.Name, Beats: n.Len, Level: n.Level, Word: n.Word}
				if len(vel) > 0 {
					x.Level = vel[n.Hit%len(vel)]
				}
				if g.HumanLevel > 0 {
					if x.Level == 0 {
						x.Level = 1
					}
					x.Level *= 1 - g.HumanLevel/100*chance(name, n.Hit, "level")
				}
				if len(length) > 0 {
					x.Beats = length[n.Hit%len(length)]
				}
				st.Steps = append(st.Steps, x)
			}
		}
		sort.SliceStable(st.Steps, func(i, j int) bool { return st.Steps[i].At < st.Steps[j].At })
		all[name] = st
	}
	return all
}

// Pitches are the notes chain name plays in any section of code, each
// once: those it is written with, or those the score gives it.
func Pitches(code, name string) []int {
	s := Parse(code)
	w, err := s.part(name)
	if err != nil || len(s.Score.About(name)) == 0 {
		return SeqNotes(code, name)
	}
	var out []int
	for _, sec := range s.sectionNames() {
		p, _ := s.playIn(name, w, sec, 120)
		for _, n := range p.Notes {
			if n.Pitch > 0 && !slices.Contains(out, n.Pitch) {
				out = append(out, n.Pitch)
			}
		}
	}
	return out
}

// sectionNames are the song's sections, or one of no name for a set with
// none.
func (s *Set) sectionNames() []string {
	if len(s.Song.Sections) == 0 {
		return []string{""}
	}
	var out []string
	for _, sec := range s.Song.Sections {
		out = append(out, sec.Name)
	}
	return out
}

// Sings are the words the set gives chain to sing, one a note, or none.
func Sings(code, chain string) []string {
	var out []string
	for _, r := range Parse(code).Score.About(chain) {
		if r.Kind == score.KindSings {
			out = score.Sung(r.Words)
		}
	}
	return out
}

// scoreMistakes are the score lines that cannot be done: only those about
// chains the set has, as the rest may be someone's own words.
func (s *Set) scoreMistakes() []Mistake {
	var out []Mistake
	say := func(line int, format string, a ...any) {
		out = append(out, Mistake{line, fmt.Sprintf(format, a...)})
	}
	used := false
	for _, r := range s.Score.Rules {
		known := 0
		for _, n := range r.Names {
			if s.has(n) {
				known++
			}
		}
		about := r.Kind == score.KindPattern || r.Kind == score.KindAbout || r.Kind == score.KindChords || r.Kind == score.KindDrummer || known > 0
		if !about || r.Kind == score.KindSings && !s.sings(r.Names[0]) {
			continue
		}
		if (r.Kind == score.KindChords || r.Kind == score.KindDrummer) && len(r.Sections) > 0 && r.Err != "" && s.Song.Index(r.Sections[0]) < 0 {
			continue // // the chords come in late
		}
		if r.Err != "" {
			say(r.Line, "// %s is not read: %s", r.Text, r.Err)
			continue
		}
		if r.Kind == score.KindAbout {
			if _, ok := s.Score.Pattern(r.Names[0]); !ok {
				say(r.Line, "// %s: there is no pattern called %s", r.Text, r.Names[0])
			}
			continue
		}
		if r.Kind != score.KindPattern && r.Kind != score.KindChords {
			used = true
			for _, n := range r.Names {
				if !s.has(n) {
					say(r.Line, "// %s: there is no chain called %s", r.Text, n)
				}
			}
		}
		for _, sec := range r.Sections {
			if s.Song.Index(sec) < 0 {
				say(r.Line, "// %s: the song has no section called %s", r.Text, sec)
			}
		}
		if r.Kind == score.KindDrummer {
			none := true
			for _, name := range s.ShapedChains() {
				if role, _ := r.Drum(name); role != "" {
					none = false
				}
			}
			for name := range r.Drums {
				if !s.has(name) {
					say(r.Line, "// %s: there is no chain called %s", r.Text, name)
				}
			}
			if none {
				say(r.Line, "// %s: the drummer finds no drums: a chain is one by its name (kick, snare, clap, hat, openhat, perc, or drums for a kit an instrument plays) and starts seq … >> a synth, a drum or sp; or name its seq, as in kick ~kt", r.Text)
			}
		}
		if r.Kind == score.KindSings {
			for _, w := range r.Words {
				if w != "-" && !synth.IsVowel(w) {
					say(r.Line, "// %s: %s is not a vowel the voice sings (ah eh ee oh oo, or - to hold the one before)", r.Text, w)
				}
			}
		}
	}
	if !used {
		return out
	}
	for _, name := range s.ShapedChains() {
		if len(s.Score.About(name)) == 0 {
			continue
		}
		line := s.Score.About(name)[0].Line
		w, err := s.part(name)
		if err != nil {
			say(line, "%s cannot be shaped by the score, so it plays as it is written: %v", name, err)
			continue
		}
		said := map[string]bool{}
		for _, sec := range s.sectionNames() {
			if _, err := s.playIn(name, w, sec, 120); err != nil && !said[err.Error()] {
				said[err.Error()] = true
				in := ""
				if sec != "" {
					in = " in " + sec
				}
				say(line, "%s plays as it is written%s: %v", name, in, err)
			}
		}
	}
	return out
}

// sings reports whether chain plays the built-in voice.
func (s *Set) sings(chain string) bool {
	return slices.ContainsFunc(s.Plugs, func(u PlugUse) bool { return u.Voice && u.Chain == chain })
}
