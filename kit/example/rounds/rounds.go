// Package rounds is a small language that gives its notes ahead of time,
// as an example of how one is written: a lang.Reader that is also a
// lang.NotePlayer. kit/example/rounds/module makes it a module.
//
// A set is rounds, each a name and lines that play over and over:
//
//	# a comment
//	tempo 96
//
//	lead:
//	  play 60 for 0.5 level 0.8
//	  rest 1
//	  pick 64 67 71 on piano cutoff 80
//	  rest 0.5
//
//	kick:
//	  hit bd
//	  rest 1
//
//	answer:
//	  hear go
//	  play it
//	  say you called
//
// play is a note, by its MIDI number; pick is one of several, by chance,
// and the same ones each time the set is played; hit is a sample. After any
// of them: for (beats), level (above 0, to 1), on (a voice), and any other
// word with a number, which goes with the note to the voice. rest waits so
// many beats. hear waits until something of that name comes in: a cue, a
// key (hear key) or a knob (hear knob); play it is then the number it came
// with. say writes a line.
//
// through opens an effect, by its name and with options as a note has them, that
// what the round plays from there on plays into; dry ends it, and so does another
// through. turn changes the round's last note as it sounds, and turn it all the
// effect: turn level 0.2 level_slide 1.
//
// Each round has a time of its own, which rest moves on, and the round
// furthest behind always goes next. Nothing here looks at a clock.
package rounds

import (
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// Player is the language: it reads any set, and plays one.
type Player struct {
	taken  bool    // some code has been
	asked  float64 // the furthest time asked for
	told   []told  // what is to happen, by its time
	tempo  float64
	it     float64 // the number that last came in
	rounds []*round
	out    []lang.Event
	given  int64 // the last number given to a note or an effect
}

// told is something that happens at a time.
type told struct {
	at float64
	do func(at float64)
}

// round is a round as it plays: the time it has got to, the line it plays
// next, and its place among the numbers it picks by.
type round struct {
	name    string
	lines   []line
	at      float64
	next    int
	chance  uint64
	waiting bool  // at a hear
	last    int64 // the number of its last note
	effect  int64 // and of the effect it plays into (0: none)
}

// New is a language with nothing played yet.
func New() *Player { return &Player{} }

// Describe is what the language says of itself.
func (*Player) Describe() lang.Description {
	return lang.Description{
		Name: "rounds", Kind: lang.Notes, Version: "1", Extensions: []string{".rounds"},
		CommentMark: "#", PartWord: "round", MinTempo: 30, MaxTempo: 300,
		Words: []lang.Word{
			{Text: "play", Group: "notes", About: "play 60 for 0.5 level 0.8: a note"},
			{Text: "pick", Group: "notes", About: "pick 60 64 67: one of these, by chance"},
			{Text: "hit", Group: "notes", About: "hit bd: a sample"},
			{Text: "rest", Group: "time", About: "rest 1: wait a beat"},
			{Text: "hear", Group: "time", About: "hear go: wait until go comes in"},
			{Text: "say", Group: "time", About: "say hello: write a line"},
			{Text: "through", Group: "sound", About: "through tremble depth 0.5: an effect, from here on"},
			{Text: "dry", Group: "sound", About: "dry: no effect, from here on"},
			{Text: "turn", Group: "sound", About: "turn level 0.2 level_slide 1: change the last note (turn it all: the effect)"},
			{Text: "tempo", Group: "time", About: "tempo 96: beats a minute"},
		},
		Cannot: []string{"make sound of its own: its notes play the program's voices"},
	}
}

// line is a line of a round.
type line struct {
	n       int    // its number
	word    string // play, pick, hit, rest, hear, say, through, dry, turn
	text    string // what hit, hear, say and through are of
	pitches []float64
	it      bool // play it
	beats   float64
	voice   string
	level   float64
	options []lang.Option
}

// set is a text read.
type set struct {
	tempo   float64
	names   []string
	lines   map[string][]line
	reading lang.Reading
}

// number is a word as a number from lo to hi.
func number(w string, lo, hi float64) (float64, bool) {
	v, err := strconv.ParseFloat(w, 64)
	return v, err == nil && v >= lo && v <= hi
}

// The bounds of what a line may say.
const (
	shortest = 0.0001 // a rest, in beats
	longest  = 1000   // a rest or a note, in beats
	maxPitch = 127
)

// readLine reads a line of a round, as its words.
func readLine(n int, words []string) (l line, wrong string) {
	l = line{n: n, word: words[0]}
	rest := words[1:]
	switch l.word {
	case "rest":
		if len(rest) == 1 {
			var ok bool
			if l.beats, ok = number(rest[0], shortest, longest); ok {
				return l, ""
			}
		}
		return l, fmt.Sprintf("rest is a number of beats, from %v to %v", shortest, longest)
	case "say":
		l.text = strings.Join(rest, " ")
		return l, ""
	case "hear":
		if len(rest) != 1 {
			return l, "hear is one name: hear go"
		}
		l.text = rest[0]
		return l, ""
	case "hit":
		if len(rest) == 0 {
			return l, "hit is a sample's name: hit bd"
		}
		l.text, rest = rest[0], rest[1:]
	case "through":
		if len(rest) == 0 {
			return l, "through is an effect's name: through tremble"
		}
		l.text, rest = rest[0], rest[1:]
	case "dry":
	case "turn":
		if len(rest) > 1 && rest[0] == "it" && rest[1] == "all" {
			l.it, rest = true, rest[2:]
		}
		if len(rest) == 0 {
			return l, "turn is what to change and to what: turn level 0.2"
		}
	case "play", "pick":
		if l.word == "play" && len(rest) > 0 && rest[0] == "it" {
			l.it, rest = true, rest[1:]
			break
		}
		for len(rest) > 0 && (l.word == "pick" || len(l.pitches) == 0) {
			v, ok := number(rest[0], 0, maxPitch)
			if !ok {
				break
			}
			l.pitches, rest = append(l.pitches, v), rest[1:]
		}
		if len(l.pitches) == 0 {
			return l, fmt.Sprintf("%s is a note's number, from 0 to %d: %s 60", l.word, maxPitch, l.word)
		}
	default:
		return l, l.word + " is not a word of rounds (play, pick, hit, rest, hear, say, through, dry, turn)"
	}
	for ; len(rest) >= 2; rest = rest[2:] {
		var ok bool
		w := rest[0]
		if l.word == "through" || l.word == "turn" {
			w = "" // each is an option there
		}
		switch w {
		case "for":
			if l.beats, ok = number(rest[1], shortest, longest); !ok {
				return l, fmt.Sprintf("for is a number of beats, from %v to %v", shortest, longest)
			}
		case "level":
			if l.level, ok = number(rest[1], 0, 1); !ok || l.level == 0 {
				return l, "level is a number above 0 and up to 1"
			}
		case "on":
			l.voice = rest[1]
		default:
			v, ok := number(rest[1], -math.MaxFloat64, math.MaxFloat64)
			if !ok {
				return l, rest[0] + " is to have a number after it"
			}
			l.options = append(l.options, lang.Option{Name: rest[0], Value: v})
		}
	}
	if len(rest) > 0 {
		return l, rest[0] + " is to have a number after it"
	}
	return l, ""
}

// read reads a set.
func read(code string) set {
	s := set{lines: map[string][]line{}}
	r := &s.reading
	name := ""
	spoilt := map[string]bool{} // the rounds with a line that is not read
	wrong := func(n int, text string) {
		r.Mistakes = append(r.Mistakes, lang.Mistake{Line: n, Text: text})
	}
	for i, text := range strings.Split(code, "\n") {
		n, body := i+1, strings.TrimSpace(text)
		words := strings.Fields(body)
		if len(words) == 0 {
			continue
		}
		if c, ok := strings.CutPrefix(body, "#"); ok {
			r.Comments = append(r.Comments, lang.Comment{Line: n, Text: strings.TrimSpace(c)})
			continue
		}
		if words[0] == "tempo" {
			if len(words) == 2 {
				if v, ok := number(words[1], 30, 300); ok {
					s.tempo, r.Tempo = v, v
					continue
				}
			}
			wrong(n, "tempo is a number from 30 to 300")
			continue
		}
		if head, ok := strings.CutSuffix(body, ":"); ok && len(words) == 1 && head != "" {
			if name = head; s.lines[name] != nil {
				wrong(n, "there is a round called "+name+" already")
				name = ""
				continue
			}
			s.names = append(s.names, name)
			s.lines[name] = []line{}
			r.Parts = append(r.Parts, lang.Part{Name: name, First: n, Last: n, Heard: true})
			continue
		}
		l, bad := readLine(n, words)
		if bad != "" {
			wrong(n, bad)
			spoilt[name] = true
		}
		if name == "" {
			if bad == "" {
				wrong(n, "this is in no round: a round starts with its name and a colon")
			}
			continue
		}
		r.Parts[len(r.Parts)-1].Last = n
		if bad == "" {
			s.lines[name] = append(s.lines[name], l)
			if l.word == "hit" && !slices.Contains(r.Samples, l.text) {
				r.Samples = append(r.Samples, l.text)
			}
		}
	}
	for _, p := range r.Parts {
		if !spoilt[p.Name] && !slices.ContainsFunc(s.lines[p.Name], func(l line) bool { return l.word == "rest" || l.word == "hear" }) {
			wrong(p.First, p.Name+" has no rest and nothing to hear: it would play for ever at once")
		}
	}
	return s
}

// Read reads a set's text.
func (*Player) Read(code string) lang.Reading { return read(code).reading }

// Run has code play from a time on.
func (p *Player) Run(r lang.Run) ([]lang.Mistake, error) {
	s := read(r.Code)
	if m := s.reading.Mistakes; len(m) > 0 { // each is one the set does not play with
		return m, nil
	}
	if s.tempo == 0 {
		if s.tempo = r.Tempo; !(s.tempo > 0) {
			s.tempo = 120
		}
	}
	p.taken = true
	p.tell(r.At, func(at float64) {
		// a round that is new begins on a beat of susynth's bars, which are at r.Beat at r.At.
		// That is not r.At by the tempo, where the tempo has changed since the start
		first := at
		if !r.Afresh {
			beat := r.Beat + (at-r.At)*s.tempo/60
			if next := math.Ceil(beat - 1e-6); next > beat {
				first += (next - beat) * 60 / s.tempo
			}
		}
		p.take(s, r.Afresh, at, first)
	})
	// what it names and is not there: it plays, and that is not heard
	var warn []lang.Mistake
	for _, name := range s.names {
		for _, l := range s.lines[name] {
			switch {
			case l.word == "hit" && len(r.Samples) > 0 && !slices.Contains(r.Samples, l.text):
				warn = append(warn, lang.Mistake{Line: l.n, Text: "there is no sample called " + l.text, Warning: true})
			case l.voice != "" && len(r.Voices) > 0 && !slices.Contains(r.Voices, l.voice):
				warn = append(warn, lang.Mistake{Line: l.n, Text: "there is no voice called " + l.voice, Warning: true})
			}
		}
	}
	return warn, nil
}

// tell keeps what is to happen until its time, after what was told of the
// same time before it. What is asked for already is settled: it happens at
// the furthest time asked for instead.
func (p *Player) tell(at float64, do func(float64)) {
	at = max(at, p.asked)
	i, _ := slices.BinarySearchFunc(p.told, at, func(t told, at float64) int {
		if t.at <= at {
			return -1
		}
		return 1
	})
	p.told = slices.Insert(p.told, i, told{at, do})
}

// take has s play from now on. A round in both goes on: at the line it was
// at, counted from its top, as the new text has it, and with its place
// among the numbers it picks by. One that is new begins at first.
func (p *Player) take(s set, afresh bool, now, first float64) {
	if afresh {
		p.rounds, p.it, p.tempo, p.given = nil, 0, 0, 0
	}
	if p.tempo != s.tempo {
		p.tempo = s.tempo
		p.out = append(p.out, lang.Event{At: now, Kind: lang.EventTempo, Tempo: s.tempo})
	}
	was := p.rounds
	p.rounds = nil
	for _, name := range s.names {
		r := &round{name: name, at: first, chance: seed(name)}
		if i := slices.IndexFunc(was, func(r *round) bool { return r.name == name }); i >= 0 {
			if r = was[i]; r.waiting {
				r.waiting, r.at = false, now // hear is read again: it may be for something else now
			}
		}
		if r.lines = s.lines[name]; r.next >= len(r.lines) {
			r.next = 0
		}
		p.rounds = append(p.rounds, r)
	}
	for _, r := range was {
		if !slices.Contains(p.rounds, r) {
			p.dry(r, now, 0)
		}
	}
}

// dry ends the effect a round plays into, if it does.
func (p *Player) dry(r *round, at float64, line int) {
	if r.effect != 0 {
		p.out = append(p.out, lang.Event{At: at, Kind: lang.EventEffectEnd, Part: r.name, Line: line, ID: r.effect})
		r.effect = 0
	}
}

// number is one that nothing has had.
func (p *Player) number() int64 {
	p.given++
	return p.given
}

// seed is where a round's numbers start: from its name, so that a set
// plays the same each time.
func seed(name string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(name))
	return h.Sum64()
}

// pick is the round's next number from 0 to n-1 (splitmix64).
func (r *round) pick(n int) int {
	r.chance += 0x9e3779b97f4a7c15
	z := r.chance
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return int((z ^ z>>31) % uint64(n))
}

// Came tells of something that came in.
func (p *Player) Came(c lang.Came) error {
	name, it := c.Name, 0.0
	switch c.Kind {
	case lang.CameCue:
		if len(c.Values) > 0 {
			it = c.Values[0].Number
		}
	case lang.CameNote:
		if name, it = "key", float64(c.Number); c.Level == 0 {
			return nil // let go
		}
	case lang.CameControl:
		name, it = "knob", math.Round(c.Level*maxPitch)
	default:
		return nil
	}
	p.tell(c.At, func(at float64) {
		p.it = it
		for _, r := range p.rounds {
			if r.waiting && r.lines[r.next].text == name {
				r.waiting, r.at = false, at
				r.goOn()
			}
		}
	})
	return nil
}

// goOn goes on to the next line, or from the last to the first.
func (r *round) goOn() { r.next = (r.next + 1) % len(r.lines) }

// Stop ends a round, or all of them.
func (p *Player) Stop(at float64, part string) error {
	p.tell(at, func(at float64) {
		p.rounds = slices.DeleteFunc(p.rounds, func(r *round) bool {
			gone := part == "" || r.name == part
			if gone {
				p.dry(r, at, 0)
			}
			return gone
		})
	})
	return nil
}

// How much is worked out for one answer: past either it stops short, and
// goes on when it is asked again.
const (
	maxEvents = 5000
	maxLines  = 50000
)

// Until gives the notes before a time. It plays a line of the round that
// is furthest behind, again and again, until none is before to.
func (p *Player) Until(to float64, most int) (lang.Given, error) {
	if !p.taken {
		return lang.Given{}, errors.New("no set has been run")
	}
	if most <= 0 || most > maxEvents {
		most = maxEvents
	}
	p.asked = max(p.asked, to)
	give := func(upTo float64) (lang.Given, error) {
		g := lang.Given{Events: p.out, UpTo: upTo}
		p.out = nil
		// a line may have two things happen: what is one too many is kept
		for i, e := range g.Events {
			if i == most || e.At >= to {
				g.Events, p.out, g.UpTo = g.Events[:i], g.Events[i:], min(e.At, to)
				break
			}
		}
		return g, nil
	}
	if len(p.out) >= most || len(p.out) > 0 && p.out[0].At >= to {
		return give(p.out[len(p.out)-1].At)
	}
	from := 0.0 // where this answer starts
	for played := 0; ; played++ {
		var r *round // the furthest behind; of two, the first in the set
		now := math.Inf(1)
		for _, x := range p.rounds {
			if !x.waiting && x.at < now {
				r, now = x, x.at
			}
		}
		if len(p.told) > 0 && p.told[0].at <= now {
			r, now = nil, p.told[0].at
		}
		if now >= to {
			return give(to)
		}
		if played == 0 {
			from = now
		} else if len(p.out) >= most || played >= maxLines && now > from {
			return give(now)
		}
		if r == nil {
			t := p.told[0]
			p.told = p.told[1:]
			t.do(t.at)
			continue
		}
		p.play(r)
	}
}

// play plays a round's next line.
func (p *Player) play(r *round) {
	l := r.lines[r.next]
	e := lang.Event{At: r.at, Kind: lang.EventNote, Part: r.name, Line: l.n, Voice: l.voice, Level: l.level, Length: l.beats * 60 / p.tempo, Options: l.options}
	if e.Voice == "" {
		e.Voice = "bell"
	}
	switch l.word {
	case "rest":
		r.at += l.beats * 60 / p.tempo
		r.goOn()
		return
	case "hear":
		r.waiting = true
		return
	case "through":
		p.dry(r, r.at, l.n)
		r.effect = p.number()
		e = lang.Event{At: r.at, Kind: lang.EventEffect, Part: r.name, Line: l.n, Voice: l.text, ID: r.effect, Options: l.options}
	case "dry":
		p.dry(r, r.at, l.n)
		r.goOn()
		return
	case "turn":
		e = lang.Event{At: r.at, Kind: lang.EventChange, Part: r.name, Line: l.n, ID: r.last, Options: l.options}
		if l.it {
			e.ID = r.effect
		}
		if e.ID == 0 { // nothing has played yet
			r.goOn()
			return
		}
	case "say":
		e = lang.Event{At: r.at, Kind: lang.EventSaid, Part: r.name, Line: l.n, Text: l.text}
	case "hit":
		e.Voice, e.Drum = l.text, l.text
	default:
		if e.Pitch = p.it; !l.it {
			e.Pitch = l.pitches[0]
			if len(l.pitches) > 1 {
				e.Pitch = l.pitches[r.pick(len(l.pitches))]
			}
		} else if !(p.it >= 0 && p.it <= maxPitch) {
			e = lang.Event{At: r.at, Kind: lang.EventMistake, Part: r.name, Line: l.n, Text: fmt.Sprintf("%v is no note's number", p.it)}
		}
	}
	if e.Kind == lang.EventNote {
		if e.Into = r.effect; slices.ContainsFunc(r.lines, func(l line) bool { return l.word == "turn" }) {
			r.last = p.number() // only what may be changed needs a number
			e.ID = r.last
		}
	}
	p.out = append(p.out, e)
	r.goOn()
}
