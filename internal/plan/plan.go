// Package plan reads the plan of a song: what a person asked for, said in
// words that have one meaning each, so that it can be turned into a set and
// the set checked against it. It belongs to no language.
//
//	tempo: 92
//	key: F minor
//
//	section verse 8 bars
//	  chords: Fm9 Dbmaj7 Abadd9 Eb
//	  parts: bass keys
//
//	part bass
//	  sound: sine, high cut 400 Hz, drive 20%
//	  range: C1 to C2
//	  rhythm: R _ _ _ _ _ 5 _
//	  length: 80%          (guess: "deep")
//
// # Who decides
//
// The reader decides nothing, nor does what makes a set of a plan. What a plan does not say is not in the song,
// and what a part cannot play without is a Problem that names what is
// missing. Whoever writes the plan from someone's words (an agent, mostly)
// fills in what was vague, and marks each such line with a guess, so that
// what was asked for and what was made up can always be told apart.
package plan

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/susynth/susynth-glicol/internal/music"
	"github.com/susynth/susynth-glicol/internal/score"
)

// Plan is a song as it is meant to be.
type Plan struct {
	Title    string            `json:"title,omitempty"`
	Idea     string            `json:"idea,omitempty"` // the person's own words, kept and not acted on
	BPM      float64           `json:"tempo"`
	Swing    float64           `json:"swing,omitempty"` // 50 (straight) to 75; 0: not said
	SwingOf  int               `json:"swing_of,omitempty"`
	Num      int               `json:"beats"`
	Den      int               `json:"beat_unit"`
	Key      string            `json:"key"`
	Loudness float64           `json:"loudness,omitempty"` // LUFS; 0: not said
	Drummer  string            `json:"drummer,omitempty"`
	Order    []string          `json:"order,omitempty"` // the sections as they play
	Avoid    []Avoid           `json:"avoid,omitempty"`
	Sections []*Section        `json:"sections"`
	Parts    []*Part           `json:"parts"`
	Motifs   map[string]*Motif `json:"motifs,omitempty"`
	Guesses  []Guess           `json:"guesses,omitempty"`
	Rolled   []Guess           `json:"rolled,omitempty"` // the lines roll made
	Style    string            `json:"style,omitempty"`  // one of the dictionary's, or a person's own word for it
	Song     int               `json:"song,omitempty"`   // the number it was rolled with
	Rolls    int               `json:"rolls,omitempty"`  // how many lines that made
	scale    map[int]bool      // the key's notes, 0 to 11
}

// Guess is a line its writer made up, and from what.
type Guess struct {
	Line int    `json:"line"`
	Said string `json:"said"` // the line without its mark
	Why  string `json:"why"`  // the words it was guessed from
}

// Avoid is something the song must not have.
type Avoid struct {
	Text  string `json:"text"`
	Most  int    `json:"most,omitempty"` // more than so many parts at once
	Above int    `json:"above,omitempty"`
	Below int    `json:"below,omitempty"`
	Name  string `json:"name,omitempty"` // a part, a sound or a word
}

// Section is a stretch of the song.
type Section struct {
	Name    string                      `json:"name"`
	Line    int                         `json:"line"`
	Bars    int                         `json:"bars"`
	Like    string                      `json:"like,omitempty"`
	Chords  []string                    `json:"chords,omitempty"` // as score's chords line has them
	Parts   []string                    `json:"parts"`
	Level   *float64                    `json:"level,omitempty"` // dB, against a section that does not say
	Drummer string                      `json:"drummer,omitempty"`
	Enter   map[string]int              `json:"enter,omitempty"` // the bar a part comes in at, from 1
	Out     []Out                       `json:"out,omitempty"`
	Change  map[string]map[string]entry `json:"-"` // what a part does differently here
	set     map[string]bool
}

// Out is a rest before the next section.
type Out struct {
	Parts []string `json:"parts"`
	Beats float64  `json:"beats"`
}

// Part is one instrument.
type Part struct {
	Name   string           `json:"name"`
	Line   int              `json:"line"`
	Job    string           `json:"job"`
	Sound  Sound            `json:"sound"`
	Low    int              `json:"low,omitempty"` // MIDI notes, for a part with a pitch
	High   int              `json:"high,omitempty"`
	Rhythm [][]string       `json:"rhythm,omitempty"` // a grid for each bar
	Notes  string           `json:"notes,omitempty"`  // roots, chords, tones, arp up, or motif NAME
	Length string           `json:"length,omitempty"` // 80% of the gap to the next note, or beats
	Slide  float64          `json:"slide,omitempty"`  // beats
	Level  float64          `json:"level,omitempty"`  // dB, against its job's
	said   map[string]entry // its lines, by key
	done   bool             // its own lines are read, and what is wrong with them is in wrong
	wrong  []Problem
}

// Motif is a tune with a name.
type Motif struct {
	Name string     `json:"name"`
	Line int        `json:"line"`
	Bars [][]string `json:"bars"`
}

type entry struct {
	text string
	line int
}

// Problem is something wrong with a plan, and what would put it right.
type Problem struct {
	Line int    `json:"line"` // 0: the plan as a whole
	Kind string `json:"kind"` // error: it cannot be made; note: it can, but look at this
	What string `json:"what"`
	Fix  string `json:"fix,omitempty"`
	Part string `json:"part,omitempty"` // the part it is about, and no other
}

func bad(fix, what string, a ...any) *Problem {
	return &Problem{Kind: "error", What: fmt.Sprintf(what, a...), Fix: fix}
}

func (p Problem) String() string {
	s := p.What
	if p.Fix != "" {
		s += ". Fix: " + p.Fix
	}
	return s
}

// Limits on what is read: a plan can be from anywhere.
const (
	maxText     = 256 << 10
	maxBars     = 512 // in one section
	maxParts    = 64
	maxSections = 128
	maxAvoid    = 32
	maxCells    = 64 // in one bar
)

const id = `[a-z][a-z0-9_]*`

var (
	rolledMark  = regexp.MustCompile(`\s*\(rolled(?:\s*:\s*(.*?))?\s*\)$`)
	songNumber  = regexp.MustCompile(`^([0-9]{1,9})\s*,\s*([0-9]{1,2})\s+rolled$`)
	guessMark   = regexp.MustCompile(`\s*\(guess(?:\s*:\s*(.*?))?\s*\)$`)
	sectionHead = regexp.MustCompile(`^section\s+(` + id + `)\s+([0-9]{1,4})\s+bars?(?:\s+like\s+(` + id + `))?$`)
	partHead    = regexp.MustCompile(`^part\s+(` + id + `)$`)
	motifHead   = regexp.MustCompile(`^motif\s+(` + id + `)\s*:\s*(.*)$`)
	pitchWord   = regexp.MustCompile(`^([A-Ga-g])([#b]?)(-?[0-9])$`)
	percent     = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)\s*%$`)
	swingWords  = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)\s*%?(?:\s+(?:of\s+)?(8|16)ths)?$`)
	decibels    = regexp.MustCompile(`^([+-]?[0-9]+(?:\.[0-9]+)?)\s*dB$`)
	inBeats     = regexp.MustCompile(`^([0-9./]+)\s*beats?$`)
	outLine     = regexp.MustCompile(`^(.+?)\s+for\s+the\s+last\s+([0-9./]+\s*)?beats?$`)
	enterItem   = regexp.MustCompile(`^(` + id + `)\s+(?:at\s+)?bar\s+([0-9]{1,4})$`)
)

var (
	songKeys    = []string{"title", "idea", "tempo", "swing", "time", "key", "loudness", "drummer", "order", "avoid", "style", "song"}
	sectionKeys = []string{"chords", "parts", "level", "drummer", "enter", "out"}
	partKeys    = []string{"job", "sound", "range", "rhythm", "notes", "length", "slide", "level"}
)

// Jobs are what a part can be in a song; those that are true are drums,
// which have no pitch to give.
var Jobs = map[string]bool{
	"bass": false, "sub": false, "lead": false, "melody": false, "counter": false, "keys": false, "chords": false,
	"pad": false, "arp": false, "pluck": false, "stab": false, "bell": false, "organ": false, "strings": false,
	"voice": false, "drone": false,
	"kick": true, "snare": true, "clap": true, "rim": true, "hat": true, "openhat": true, "ride": true, "crash": true,
	"shaker": true, "tom": true, "perc": true, "cowbell": true, "riser": true, "noise": true, "drums": true,
}

type reader struct {
	p        *Plan
	problems []Problem
	seen     map[string]int
}

func (r *reader) say(line int, p *Problem) {
	if p != nil {
		p.Line = line
		r.problems = append(r.problems, *p)
	}
}

func (r *reader) note(line int, fix, what string, a ...any) {
	r.problems = append(r.problems, Problem{Line: line, Kind: "note", What: fmt.Sprintf(what, a...), Fix: fix})
}

// Read reads a plan and says everything wrong with it at once, in the order
// of its lines. A plan with an error in it is not to be made.
func Read(text string) (*Plan, []Problem) {
	r := &reader{p: &Plan{Num: 4, Den: 4, Motifs: map[string]*Motif{}}, seen: map[string]int{}}
	if len(text) > maxText {
		r.say(0, bad("", "the plan is over %d kB", maxText>>10))
		return r.p, r.problems
	}
	var sec *Section
	var part *Part
	for i, l := range strings.Split(text, "\n") {
		no := i + 1
		l = strings.TrimSpace(l)
		if l == "" || l[0] == '#' {
			continue
		}
		if m := rolledMark.FindStringSubmatch(l); m != nil {
			l = strings.TrimSpace(l[:len(l)-len(m[0])])
			r.p.Rolled = append(r.p.Rolled, Guess{no, l, m[1]})
		} else if m := guessMark.FindStringSubmatch(l); m != nil {
			l = strings.TrimSpace(l[:len(l)-len(m[0])])
			if m[1] == "" {
				r.say(no, bad(`(guess: "glassy"), with the words it was guessed from, or (guess: not given)`, "the guess does not say what it was guessed from"))
			}
			r.p.Guesses = append(r.p.Guesses, Guess{no, l, strings.Trim(m[1], `"`)})
		}
		word, _, _ := strings.Cut(l, " ")
		key, val, colon := strings.Cut(l, ":")
		key, val = strings.Join(strings.Fields(key), " "), strings.TrimSpace(val)
		switch {
		case word == "section":
			sec, part = r.section(no, strings.TrimSuffix(l, ":")), nil
			continue
		case word == "part":
			sec, part = nil, r.part(no, strings.TrimSuffix(l, ":"))
			continue
		case word == "motif":
			r.motif(no, l)
			continue
		case !colon:
			r.say(no, bad("write key: value, or begin section NAME 8 bars, part NAME or motif NAME: notes", "%q is not a line of a plan", l))
			continue
		case val == "":
			r.say(no, bad("say it, or leave the line out: what a plan does not say is not in the song", "%s says nothing", key))
			continue
		}
		switch {
		case part != nil:
			r.partLine(no, part, key, val)
		case sec != nil:
			r.sectionLine(no, sec, key, val)
		default:
			r.songLine(no, key, val)
		}
	}
	r.finish()
	sort.SliceStable(r.problems, func(i, j int) bool { return r.problems[i].Line < r.problems[j].Line })
	// the same thing is found wrong once, however many sections have it
	seen := map[Problem]bool{}
	r.problems = slices.DeleteFunc(r.problems, func(p Problem) bool {
		again := seen[p]
		seen[p] = true
		return again
	})
	return r.p, r.problems
}

// Failed says whether any problem keeps the plan from being made.
func Failed(problems []Problem) bool {
	return slices.ContainsFunc(problems, func(p Problem) bool { return p.Kind == "error" })
}

// FailedFor says whether any problem keeps one part from being made: one of
// its own, or of the song. The other parts may be unfinished.
func FailedFor(problems []Problem, part string) bool {
	return Failed(ProblemsOf(problems, part))
}

// ProblemsOf are the problems but those of other parts than part.
func ProblemsOf(problems []Problem, part string) []Problem {
	return slices.DeleteFunc(slices.Clone(problems), func(p Problem) bool { return p.Part != "" && p.Part != part })
}

// once says whether what is said for the first time; a second is a mistake.
func (r *reader) once(no int, what string) bool {
	if first, ok := r.seen[what]; ok {
		r.say(no, bad("keep one of them", "%s is said already, on line %d", what, first))
		return false
	}
	r.seen[what] = no
	return true
}

func unknownKey(key string, keys []string, where string) *Problem {
	fix := where + " has: " + strings.Join(keys, ", ")
	if n := closest(key, slices.Clone(keys)); n != "" {
		fix = "did you mean " + n + "?"
	}
	return bad(fix, "%s has no line called %q", where, key)
}

func (r *reader) songLine(no int, key, val string) {
	p := r.p
	if !slices.Contains(songKeys, key) {
		if slices.Contains(sectionKeys, key) || slices.Contains(partKeys, key) {
			r.say(no, bad("put it under a section NAME 8 bars line, or a part NAME line", "%s is about a section or a part", key))
			return
		}
		r.say(no, unknownKey(key, songKeys, "the song"))
		return
	}
	if key != "avoid" && !r.once(no, key) {
		return
	}
	switch key {
	case "title":
		p.Title = val
	case "idea":
		p.Idea = val
	case "style":
		p.Style = strings.ToLower(val)
	case "song":
		m := songNumber.FindStringSubmatch(val)
		if m == nil {
			r.say(no, bad("leave it as susynth-glicol roll wrote it: song: 4821, 3 rolled", "%q is not a song's number and how much was rolled", val))
			return
		}
		fmt.Sscan(m[1], &p.Song)
		fmt.Sscan(m[2], &p.Rolls)
	case "tempo":
		v, ok := number(strings.TrimSpace(strings.TrimSuffix(strings.ToLower(val), "bpm")))
		if !ok || v < 20 || v > 999 {
			r.say(no, bad("tempo: 92", "the tempo is one number of beats a minute, from 20 to 999, not %q", val))
			return
		}
		p.BPM = v
	case "swing":
		m := swingWords.FindStringSubmatch(val)
		v := 0.0
		if m != nil {
			v, _ = number(m[1])
		}
		if v < 50 || v > 75 {
			r.say(no, bad("swing: 58%, or swing: 58% of 16ths", "swing goes from 50%% (straight) to 75%%, not %q", val))
			return
		}
		p.Swing, p.SwingOf = v, 8
		if m[2] == "16" {
			p.SwingOf = 16
		}
	case "time":
		var num, den int
		if n, err := fmt.Sscanf(val, "%d/%d", &num, &den); n != 2 || err != nil || score.GoodTime(num, den) != nil {
			r.say(no, bad("time: 4/4, 3/4, 6/8 or 7/8", "%q is not a time signature a set can have", val))
			return
		}
		p.Num, p.Den = num, den
	case "key":
		w, err := music.Parse(val)
		if err != nil || w.Scale == nil {
			r.say(no, bad("key: F minor; the scales are "+strings.Join(music.ScaleNames(), ", "), "%q is not a key", val))
			return
		}
		p.Key, p.scale = w.Scale.Name, map[int]bool{}
		for _, n := range w.Scale.Notes {
			p.scale[n%12] = true
		}
	case "loudness":
		v, ok := number(strings.TrimSpace(strings.TrimSuffix(strings.ToLower(val), "lufs")))
		if !ok || v < -30 || v > -6 {
			r.say(no, bad("loudness: -14 LUFS", "loudness goes from -30 to -6 LUFS, not %q", val))
			return
		}
		p.Loudness = v
	case "drummer":
		p.Drummer = r.drummerLine(no, val)
	case "order":
		p.Order = strings.Fields(strings.ReplaceAll(val, ",", " "))
	case "avoid":
		for _, a := range splitItems(val) {
			r.avoid(no, a)
		}
	}
}

// drummerLine reads "drill, busy 60%, fill every 8", as a set's line has it
// but for the busy, which a plan has in %, as it has all shares.
func (r *reader) drummerLine(no int, val string) string {
	items := splitItems(val)
	for i, it := range items {
		if f := strings.Fields(it); len(f) == 2 && f[0] == "busy" {
			m := percent.FindStringSubmatch(f[1])
			if m == nil {
				r.say(no, bad("busy 60%", "busy is a share from 0%% to 100%%"))
				return ""
			}
			v, _ := number(m[1])
			items[i] = fmt.Sprintf("busy %g", v/100)
		}
	}
	line := strings.Join(items, ", ")
	rule, ok := score.ReadLine(score.Line{No: no, Text: "drummer " + line})
	if !ok || rule.Err != "" {
		fix := "drummer: drill, busy 60%, fill every 8; the styles are " + strings.Join(score.Styles(), ", ")
		if len(items) > 0 {
			if n := closest(items[0], score.Styles()); n != "" && n != items[0] {
				fix = "did you mean " + n + "?"
			}
		}
		r.say(no, bad(fix, "%q is not a drummer", val))
		return ""
	}
	return line
}

func (r *reader) avoid(no int, a string) {
	out := Avoid{Text: a}
	f := strings.Fields(strings.ToLower(a))
	switch {
	case len(f) >= 4 && f[0] == "more" && f[1] == "than" && strings.HasPrefix(f[3], "part"):
		v, ok := number(f[2])
		if !ok || v < 1 || v > maxParts || v != float64(int(v)) {
			r.say(no, bad("avoid: more than 5 parts", "%q has no number of parts", a))
			return
		}
		out.Most = int(v)
	case len(f) == 3 && f[0] == "notes" && (f[1] == "above" || f[1] == "below"):
		n, ok := pitch(f[2])
		if !ok {
			r.say(no, bad("avoid: notes above C6", "%s is not a note with its octave", f[2]))
			return
		}
		if f[1] == "above" {
			out.Above = n
		} else {
			out.Below = n
		}
	default:
		out.Name = strings.ToLower(a)
		_, sound := find("sound", out.Name)
		_, word := find("word", out.Name)
		if _, job := Jobs[out.Name]; !job && !sound && !word {
			r.say(no, bad("a part's job (hat), a sound (saw), a word for one (bright), more than 5 parts, notes above C6, or notes below C1", "%q cannot be checked, so it cannot be avoided", a))
			return
		}
	}
	if len(r.p.Avoid) >= maxAvoid {
		r.say(no, bad("", "a plan avoids at most %d things", maxAvoid))
		return
	}
	r.p.Avoid = append(r.p.Avoid, out)
}

func (r *reader) section(no int, l string) *Section {
	m := sectionHead.FindStringSubmatch(l)
	s := &Section{Line: no, Change: map[string]map[string]entry{}, Enter: map[string]int{}, set: map[string]bool{}}
	if m == nil {
		r.say(no, bad("section verse 8 bars, or section chorus 8 bars like verse; a name is small letters, numbers and _", "%q does not say a section's name and its bars", l))
		return s
	}
	s.Name, s.Like = m[1], m[3]
	fmt.Sscan(m[2], &s.Bars)
	if s.Bars < 1 || s.Bars > maxBars {
		r.say(no, bad("", "a section is 1 to %d bars", maxBars))
		s.Bars = 1
	}
	if !r.once(no, "section "+s.Name) {
		return s
	}
	if s.Like != "" {
		from := r.p.section(s.Like)
		if from == nil {
			r.say(no, bad("name a section written above it", "there is no section %s above this one to be like", s.Like))
		} else {
			s.Chords, s.Parts, s.Level, s.Drummer = slices.Clone(from.Chords), slices.Clone(from.Parts), from.Level, from.Drummer
			for part, keys := range from.Change {
				s.Change[part] = map[string]entry{}
				for k, e := range keys {
					s.Change[part][k] = e
				}
			}
		}
	}
	if len(r.p.Sections) >= maxSections {
		r.say(no, bad("play a section more than once with order:", "a song has at most %d sections", maxSections))
		return s
	}
	r.p.Sections = append(r.p.Sections, s)
	return s
}

func (p *Plan) section(name string) *Section {
	for _, s := range p.Sections {
		if s.Name == name {
			return s
		}
	}
	return nil
}

func (p *Plan) part(name string) *Part {
	for _, s := range p.Parts {
		if s.Name == name {
			return s
		}
	}
	return nil
}

func (r *reader) sectionLine(no int, s *Section, key, val string) {
	if part, k, ok := strings.Cut(key, " "); ok {
		if !slices.Contains(partKeys, k) || k == "job" {
			r.say(no, unknownKey(k, partKeys[1:], "a part"))
			return
		}
		if !r.once(no, "section "+s.Name+" "+key) {
			return
		}
		if s.Change[part] == nil {
			s.Change[part] = map[string]entry{}
		}
		s.Change[part][k] = entry{val, no}
		return
	}
	if !slices.Contains(sectionKeys, key) {
		p := unknownKey(key, sectionKeys, "a section")
		if slices.Contains(partKeys, key) {
			p = bad(fmt.Sprintf("bass %s: %s, with the part's name first", key, val), "%s is a part's line, and this does not say whose", key)
		}
		r.say(no, p)
		return
	}
	if !r.once(no, "section "+s.Name+" "+key) {
		return
	}
	switch key {
	case "chords":
		s.Chords = r.chords(no, val)
	case "parts":
		s.Parts = nil
		for _, n := range strings.Fields(strings.ReplaceAll(val, ",", " ")) {
			if slices.Contains(s.Parts, n) {
				r.say(no, bad("name it once", "%s is named twice", n))
				continue
			}
			s.Parts = append(s.Parts, n)
		}
	case "level":
		m := decibels.FindStringSubmatch(val)
		v := 99.0
		if m != nil {
			v, _ = number(strings.TrimPrefix(m[1], "+"))
		}
		if v < -24 || v > 6 {
			r.say(no, bad("level: -6 dB", "a section's level goes from -24 dB to +6 dB, against one that does not say, not %q", val))
			return
		}
		s.Level = &v
	case "drummer":
		s.Drummer = r.drummerLine(no, val)
	case "enter":
		for _, it := range splitItems(val) {
			m := enterItem.FindStringSubmatch(it)
			bar := 0
			if m != nil {
				fmt.Sscan(m[2], &bar)
			}
			if bar < 2 || bar > s.Bars || s.Bars > score.MaxBars {
				r.say(no, bad(fmt.Sprintf("enter: hat bar 5 (from 2 to %d here; a part is there from bar 1 if it does not say)", s.Bars), "%q does not say which part comes in at which bar", it))
				continue
			}
			s.Enter[m[1]] = bar
		}
	case "out":
		m := outLine.FindStringSubmatch(val)
		o := Out{Beats: 1}
		if m != nil && strings.TrimSpace(m[2]) != "" {
			o.Beats, _ = number(strings.TrimSpace(m[2]))
		}
		if m == nil || o.Beats <= 0 || o.Beats > score.BarBeats(r.p.Num, r.p.Den)*float64(s.Bars) {
			r.say(no, bad("out: kick snare hat for the last beat, or for the last 2 beats", "%q does not say who stops, and for how long", val))
			return
		}
		o.Parts = strings.Fields(strings.ReplaceAll(m[1], ",", " "))
		s.Out = append(s.Out, o)
	}
}

// chords reads a line of chords as a set's has them: one a bar, [Gm F]
// sharing one, Gm*2 lasting two.
func (r *reader) chords(no int, val string) []string {
	words := strings.Fields(val)
	open := false
	for _, w := range words {
		name := w
		if rest, ok := strings.CutPrefix(name, "["); ok {
			if open {
				r.say(no, bad("[Gm F] Cm", "a [ is opened inside another"))
				return nil
			}
			open, name = true, rest
		}
		if rest, ok := strings.CutSuffix(name, "]"); ok {
			if !open {
				r.say(no, bad("[Gm F] Cm", "a ] has no [ before it"))
				return nil
			}
			open, name = false, rest
		}
		name, times, many := strings.Cut(name, "*")
		if v, ok := number(times); many && (!ok || v < 1 || v > maxBars || v != float64(int(v)) || open) {
			r.say(no, bad(name+"*2, for two bars of it", "%s does not say how many bars", w))
			return nil
		}
		if _, err := music.ParseChord(name, 3); err != nil {
			r.say(no, bad("a chord is a root and a kind: Cm, Bb, F#m7, Dbmaj7, Abadd9, Esus4, C/E", "%q is not a chord", name))
			return nil
		}
	}
	if open {
		r.say(no, bad("[Gm F] Cm", "a [ is never closed"))
		return nil
	}
	return words
}

func (r *reader) part(no int, l string) *Part {
	m := partHead.FindStringSubmatch(l)
	p := &Part{Line: no, said: map[string]entry{}}
	if m == nil {
		r.say(no, bad("part bass, then its lines under it; a name is small letters, numbers and _", "%q does not name a part", l))
		return p
	}
	p.Name = m[1]
	if !r.once(no, "part "+p.Name) {
		return p
	}
	if len(r.p.Parts) >= maxParts {
		r.say(no, bad("", "a song has at most %d parts", maxParts))
		return p
	}
	r.p.Parts = append(r.p.Parts, p)
	return p
}

func (r *reader) partLine(no int, p *Part, key, val string) {
	if !slices.Contains(partKeys, key) {
		r.say(no, unknownKey(key, partKeys, "a part"))
		return
	}
	if r.once(no, "part "+p.Name+" "+key) {
		p.said[key] = entry{val, no}
	}
}

func (r *reader) motif(no int, l string) {
	m := motifHead.FindStringSubmatch(l)
	if m == nil {
		r.say(no, bad("motif hook: C5 _ Eb5 F5 | _ _ Eb5 _", "%q does not say a motif's name and its notes", l))
		return
	}
	if !r.once(no, "motif "+m[1]) {
		return
	}
	bars, p := grid(m[2], func(c string) *Problem {
		if _, ok := pitch(c); !ok {
			return bad("a note and its octave (C5, Eb4, F#3), _ for a rest or - to hold", "%q is not a note", c)
		}
		return nil
	})
	if p != nil {
		r.say(no, p)
		return
	}
	r.p.Motifs[m[1]] = &Motif{m[1], no, bars}
}

// grid reads bars of steps, with | between them; each bar is cut into as
// many equal steps as it has.
func grid(text string, cell func(string) *Problem) ([][]string, *Problem) {
	var out [][]string
	heard := false
	for _, bar := range strings.Split(strings.Trim(strings.TrimSpace(text), "|"), "|") {
		cells := strings.Fields(bar)
		if len(cells) == 0 || len(cells) > maxCells {
			return nil, bad("x _ _ x | x _ x _ ; a silent bar is a single _", "a bar has 1 to %d steps", maxCells)
		}
		for i, c := range cells {
			switch c {
			case "_":
			case "-":
				if i == 0 && len(out) == 0 || !heard {
					return nil, bad("put a note before it", "there is nothing for a - to hold")
				}
			default:
				if p := cell(c); p != nil {
					return nil, p
				}
				heard = true
			}
		}
		out = append(out, cells)
		if len(out) > maxBars {
			return nil, bad("", "it has over %d bars", maxBars)
		}
	}
	if !heard {
		return nil, bad("leave the part out of the section instead", "every step is a rest")
	}
	return out, nil
}

// pitch is the MIDI note of a name with its octave, where C4 is 60.
func pitch(s string) (int, bool) {
	m := pitchWord.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n := map[byte]int{'c': 0, 'd': 2, 'e': 4, 'f': 5, 'g': 7, 'a': 9, 'b': 11}[m[1][0]|0x20]
	switch m[2] {
	case "#":
		n++
	case "b":
		n--
	}
	oct := 0
	fmt.Sscan(m[3], &oct)
	n += 12 * (oct + 1)
	return n, n >= 0 && n <= 127
}
