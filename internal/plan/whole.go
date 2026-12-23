package plan

import (
	"fmt"
	"slices"
	"strings"

	"github.com/susynth/susynth-glicol/internal/music"
	"github.com/susynth/susynth-glicol/internal/score"
)

// What a rhythm's steps can be: hits by how hard they are, and notes of the
// chord by where they are above its root.
var (
	hits  = map[string]bool{"x": true, "X": true, "o": true}
	tones = map[string][]int{"R": {0}, "3": {3, 4}, "5": {6, 7, 8}, "7": {9, 10, 11}, "8": {0}}
)

const sources = "roots (each chord's root), chords (the whole chord), tones (the nearest note of it), arp up, arp down, arp updown, or motif NAME"

// taken is a drummer playing it a song's own way.
func taken(drummer string, song int) string {
	if drummer == "" || strings.Contains(drummer, "take ") {
		return drummer
	}
	return fmt.Sprintf("%s, take %d", drummer, song)
}

// For is a part as it is in a section: its own lines, with what the section
// changes in their place.
func (p *Plan) For(s *Section, name string) (*Part, []Problem) {
	base := p.part(name)
	if base == nil {
		return nil, nil
	}
	if base.done && (s == nil || len(s.Change[name]) == 0) {
		return base, base.wrong
	}
	said := map[string]entry{}
	for k, e := range base.said {
		said[k] = e
	}
	if s != nil {
		for k, e := range s.Change[name] {
			said[k] = e
			// a new tune needs no rhythm, and a new rhythm no tune
			if k == "notes" && strings.HasPrefix(e.text, "motif ") {
				if _, own := s.Change[name]["rhythm"]; !own {
					delete(said, "rhythm")
				}
			}
			if k == "rhythm" && strings.HasPrefix(said["notes"].text, "motif ") {
				if _, own := s.Change[name]["notes"]; !own {
					delete(said, "notes")
				}
			}
		}
	}
	out := &Part{Name: name, Line: base.Line, said: said}
	var problems []Problem
	say := func(k string, pr *Problem) {
		pr.Line, pr.Part = said[k].line, name
		problems = append(problems, *pr)
	}
	for _, k := range partKeys { // in their order, so what is said is too
		e, ok := said[k]
		if !ok {
			continue
		}
		if pr := out.read(p, k, e.text); pr != nil {
			say(k, pr)
		}
	}
	if out.Job == "" {
		out.Job = jobOf(name)
	}
	if s == nil {
		out.done, out.wrong = true, problems
	}
	return out, problems
}

// jobOf is the job a part's name says it has: keys2, deep_bass.
func jobOf(name string) string {
	plain := strings.TrimRight(name, "0123456789")
	if _, ok := Jobs[plain]; ok {
		return plain
	}
	for _, w := range strings.Split(name, "_") {
		if w = strings.TrimRight(w, "0123456789"); w != "" {
			if _, ok := Jobs[w]; ok {
				return w
			}
		}
	}
	return ""
}

func (o *Part) read(p *Plan, key, val string) *Problem {
	switch key {
	case "job":
		if _, ok := Jobs[val]; !ok {
			return bad("one of: "+jobNames(), "%q is not a job a part can have", val)
		}
		o.Job = val
	case "sound":
		s, pr := readSound(val)
		o.Sound = s
		return pr
	case "range":
		lo, hi, _ := strings.Cut(val, " to ")
		l, ok1 := pitch(strings.TrimSpace(lo))
		h, ok2 := pitch(strings.TrimSpace(hi))
		if !ok1 || !ok2 || l > h {
			return bad("range: C2 to C3, the lowest note first (C4 is middle C)", "%q is not a lowest and a highest note", val)
		}
		o.Low, o.High = l, h
	case "rhythm":
		g, pr := grid(val, func(c string) *Problem {
			if !hits[c] && tones[c] == nil {
				return bad("x a hit, X a hard one, o a soft one; or R 3 5 7 8 for that note of the chord; _ a rest, - holds", "%q is not a step", c)
			}
			return nil
		})
		o.Rhythm = g
		return pr
	case "notes":
		f := strings.Fields(val)
		switch {
		case val == "roots" || val == "chords" || val == "tones":
		case len(f) == 2 && f[0] == "arp" && slices.Contains([]string{"up", "down", "updown"}, f[1]):
		case len(f) == 2 && f[0] == "motif":
			if p.Motifs[f[1]] == nil {
				return bad("write it: motif "+f[1]+": C5 _ Eb5 F5", "there is no motif called %s", f[1])
			}
		default:
			return bad(sources, "%q does not say where the notes come from", val)
		}
		o.Notes = strings.Join(f, " ")
	case "length":
		if m := percent.FindStringSubmatch(val); m != nil {
			if v, _ := number(m[1]); v < 5 || v > 100 {
				return bad("length: 80%", "a length is 5%% to 100%% of the time to the next note")
			}
		} else if m := inBeats.FindStringSubmatch(val); m == nil {
			return bad("length: 80% (of the time to the next note), or length: 1/2 beats", "%q is not a length", val)
		} else if v, ok := number(m[1]); !ok || v <= 0 || v > 64 {
			return bad("length: 1/2 beats", "a length in beats is up to 64")
		}
		o.Length = val
	case "slide":
		m := inBeats.FindStringSubmatch(val)
		v := 0.0
		if m != nil {
			v, _ = number(m[1])
		}
		if v <= 0 || v > 4 {
			return bad("slide: 0.1 beats", "a slide is up to 4 beats, not %q", val)
		}
		o.Slide = v
	case "level":
		m := decibels.FindStringSubmatch(val)
		v := 99.0
		if m != nil {
			v, _ = number(strings.TrimPrefix(m[1], "+"))
		}
		if v < -24 || v > 12 {
			return bad("level: -3 dB", "a part's level goes from -24 dB to +12 dB, against where its job sits in a mix, not %q", val)
		}
		o.Level = v
	}
	return nil
}

func jobNames() string {
	var out []string
	for n := range Jobs {
		out = append(out, n)
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

// Drum says whether a part has no pitch of its own to give.
func (o *Part) Drum() bool { return Jobs[o.Job] }

// finish looks at the plan as a whole: what it cannot be made without, and
// what in it does not agree.
func (r *reader) finish() {
	p := r.p
	if _, tried := r.seen["tempo"]; !tried {
		r.say(0, bad("tempo: 92", "the plan does not say its tempo"))
	}
	if _, tried := r.seen["key"]; !tried {
		r.say(0, bad("key: F minor", "the plan does not say its key"))
	}
	if len(p.Sections) == 0 {
		r.say(0, bad("section main 8 bars", "the plan has no section, so it has no length"))
	}
	if len(p.Parts) == 0 {
		r.say(0, bad("part bass", "the plan has no part, so there is nothing to hear"))
	}
	for i, o := range p.Parts { // each part's own lines, read once
		full, problems := p.For(nil, o.Name)
		p.Parts[i] = full
		r.problems = append(r.problems, problems...)
		if full.Job == "" {
			r.say(o.Line, bad("job: lead, or a name that says it (lead, lead2, soft_lead)", "part %s does not say what its job is", o.Name))
			r.problems[len(r.problems)-1].Part = o.Name
		}
	}
	if len(p.Rolled) < p.Rolls {
		r.say(r.seen["song"], bad("put back what roll wrote: susynth-glicol roll -song "+fmt.Sprint(p.Song)+" says it again for the plan as it was", "%d lines were rolled for this song and %d are here: what is rolled is played", p.Rolls, len(p.Rolled)))
	}
	if p.Song > 0 { // the same beat, with other small things added to it in every song
		p.Drummer = taken(p.Drummer, p.Song)
		for _, s := range p.Sections {
			s.Drummer = taken(s.Drummer, p.Song)
		}
	}
	r.order()
	used := map[string]bool{}
	missing := map[string]bool{}
	for _, s := range p.Sections {
		r.oneSection(s, used, missing)
	}
	for _, o := range p.Parts {
		if !used[o.Name] {
			r.note(o.Line, "name it in a section's parts, or leave it out", "part %s is in no section, so it is not heard", o.Name)
		}
	}
	tunes := map[string]bool{}
	for _, s := range p.Sections {
		for _, n := range s.Parts {
			if o, _ := p.For(s, n); o != nil {
				tunes[strings.TrimPrefix(o.Notes, "motif ")] = true
			}
		}
	}
	for _, m := range p.Motifs {
		if !tunes[m.Name] {
			r.note(m.Line, "notes: motif "+m.Name+", in the part that plays it", "no part plays motif %s", m.Name)
		}
		for _, bar := range m.Bars {
			for _, c := range bar {
				if n, ok := pitch(c); ok && p.scale != nil && !p.scale[n%12] {
					r.note(m.Line, "leave it if it is meant", "%s, in motif %s, is not in %s", c, m.Name, p.Key)
				}
			}
		}
	}
}

func (r *reader) order() {
	p := r.p
	if len(p.Order) == 0 {
		for _, s := range p.Sections {
			p.Order = append(p.Order, s.Name)
		}
		return
	}
	no := r.seen["order"]
	bars := 0
	for _, n := range p.Order {
		s := p.section(n)
		if s == nil {
			r.say(no, bad("name the plan's sections, as many times as each is played", "order has %s, which is not a section", n))
			return
		}
		if bars += s.Bars; bars > score.MostBars {
			r.say(no, bad("", "the song is over %d bars", score.MostBars))
			return
		}
	}
	for _, s := range p.Sections {
		if !slices.Contains(p.Order, s.Name) {
			r.note(s.Line, "put it in order:, or leave it out", "section %s is never played", s.Name)
		}
	}
}

func (r *reader) oneSection(s *Section, used, missing map[string]bool) {
	p := r.p
	if len(s.Parts) == 0 {
		r.say(s.Line, bad("parts: bass keys", "section %s does not say which parts play", s.Name))
	}
	for _, n := range s.Parts {
		used[n] = true
		if p.part(n) == nil {
			var all []string
			for _, o := range p.Parts {
				all = append(all, o.Name)
			}
			fix := "write it: part " + n
			if c := closest(n, all); c != "" {
				fix = "did you mean " + c + "?"
			}
			r.say(s.Line, bad(fix, "section %s has %s, and there is no such part", s.Name, n))
		}
	}
	away := func(n, what string) {
		if !slices.Contains(s.Parts, n) {
			r.say(s.Line, bad("add it to the section's parts, or take the line out", "section %s says %s %s, and %s is not one of its parts", s.Name, n, what, n))
		}
	}
	for n := range s.Enter {
		away(n, "enters")
	}
	for _, o := range s.Out {
		for _, n := range o.Parts {
			away(n, "stops")
		}
	}
	for n, keys := range s.Change {
		for k := range keys {
			if s.Like == "" {
				away(n, k)
			}
		}
	}
	if len(s.Chords) > 0 {
		if n := chordBars(s.Chords); n > 0 && s.Bars%n != 0 {
			r.note(s.Line, "leave it if it is meant", "the chords of section %s last %d bars, and it has %d: they are cut short at its end", s.Name, n, s.Bars)
		}
	}
	drummer := s.Drummer
	if drummer == "" {
		drummer = p.Drummer
	}
	for _, n := range s.Parts {
		o, problems := p.For(s, n)
		if o == nil {
			continue
		}
		if len(s.Change[n]) > 0 {
			for _, pr := range problems {
				for _, e := range s.Change[n] {
					if e.line == pr.Line { // its own lines have been said already
						r.problems = append(r.problems, pr)
						break
					}
				}
			}
		}
		if len(problems) == 0 {
			r.onePart(s, o, drummer, missing)
		}
	}
	r.avoided(s)
}

// onePart says what a part cannot play without, once for each part.
func (r *reader) onePart(s *Section, o *Part, drummer string, missing map[string]bool) {
	p := r.p
	from := len(r.problems)
	defer func() {
		for i := from; i < len(r.problems); i++ {
			if r.problems[i].Line != s.Line {
				r.problems[i].Part = o.Name
			}
		}
	}()
	if len(o.said) == 0 && len(s.Change[o.Name]) == 0 && !o.Drum() {
		if k := o.Name + " all"; !missing[k] {
			missing[k] = true
			r.say(o.Line, bad("give it a sound, a range, a rhythm and notes (or a motif), and how long they last", "part %s is only a name yet", o.Name))
		}
		return
	}
	lacks := func(what, fix string) {
		if k := o.Name + " " + what; !missing[k] {
			missing[k] = true
			r.say(o.Line, bad(fix, "part %s does not say %s", o.Name, what))
		}
	}
	if o.Sound.Source == "" {
		fix := "sound: saw, warm"
		if o.Drum() {
			fix = "sound: 808 kick (or clap, closed hat, ride...)"
		}
		lacks("what it sounds like", fix)
	}
	degrees, plain := false, false
	for _, bar := range o.Rhythm {
		for _, c := range bar {
			degrees = degrees || tones[c] != nil
			plain = plain || hits[c]
		}
	}
	r.unheard(o)
	if o.Drum() {
		if o.Rhythm == nil && drummer == "" {
			lacks("when it plays", "rhythm: x _ _ _ x _ _ _, or a drummer for the song or the section")
		}
		if o.Rhythm == nil && drummer != "" {
			if _, err := p.drummed(s, o.Name); err != nil {
				r.say(o.Line, bad("rhythm: x _ _ _ x _ _ _, or another name", "%v", err))
			}
		}
		if o.Sound.Source == "synth" && o.Sound.Name != "noise" || o.Sound.Source == "voice" {
			r.say(o.said["sound"].line, bad("a sample (808 kick, clap, closed hat...) or noise", "part %s is a %s, which has no pitch, and a %s needs one", o.Name, o.Job, strings.TrimSpace(o.Sound.Source+" "+o.Sound.Name)))
		}
		if degrees || o.Notes != "" {
			r.say(o.Line, bad("rhythm: x _ X _, and no notes line", "part %s is a %s, which has no notes to choose", o.Name, o.Job))
		}
		return
	}
	motif := strings.TrimPrefix(o.Notes, "motif ")
	tune := motif != o.Notes
	switch {
	case tune && o.Rhythm != nil:
		r.say(o.said["rhythm"].line, bad("take one of the two out", "part %s has a motif, which has its own rhythm, and a rhythm as well", o.Name))
	case tune:
	case o.Rhythm == nil:
		lacks("when it plays", "rhythm: x _ _ x _ _ x _, or notes: motif NAME")
	case degrees && plain:
		r.say(o.said["rhythm"].line, bad("use R 3 5 7 8 for all of its notes, or x for all of them and a notes line", "part %s mixes x with notes of the chord, so the x has no note", o.Name))
	case degrees && o.Notes != "":
		r.say(o.said["notes"].line, bad("take the notes line out", "part %s has its notes in its rhythm already", o.Name))
	case !degrees && o.Notes == "":
		lacks("which notes it plays", "notes: "+sources)
	}
	if o.High == 0 {
		lacks("how high it plays", "range: C2 to C4")
	}
	if _, rings := o.Sound.Set["decay"]; o.Length == "" && !rings && o.Sound.Source != "sample" {
		lacks("how long its notes last", "length: 80%, or a decay in its sound (decay 300 ms)")
	}
	if o.High == 0 {
		return
	}
	if tune {
		for _, bar := range p.Motifs[motif].Bars {
			for _, c := range bar {
				if n, ok := pitch(c); ok && (n < o.Low || n > o.High) {
					r.say(p.Motifs[motif].Line, bad("move the note, or widen the range", "%s, in motif %s, is outside part %s's range", c, motif, o.Name))
					return
				}
			}
		}
		return
	}
	if len(s.Chords) == 0 {
		r.say(s.Line, bad("chords: Fm Db Ab Eb", "part %s takes its notes from the chords, and section %s has none", o.Name, s.Name))
		return
	}
	r.reach(s, o)
	if !Failed(r.problems) && o.Notes == "chords" {
		if _, err := p.picker(s, o, score.BarBeats(p.Num, p.Den)); err != nil {
			r.say(o.said["range"].line, bad("an octave and a half holds any chord of four notes, two octaves any of five", "%v", err))
		}
	}
}

// unheard says which of a sound's settings what makes it cannot take.
func (r *reader) unheard(o *Part) {
	if o.Sound.Source == "synth" || o.Sound.Source == "" {
		return
	}
	for _, set := range []string{"attack", "detune"} {
		if v := o.Sound.Set[set]; v > 5 {
			r.note(o.said["sound"].line, "leave it out, or use a synth's sound (sine, saw, bell...)", "part %s asks for a %s of %s, and its %s has its own", o.Name, set, said(set, v), o.Sound.Source)
		}
	}
}

// reach checks that a part's range has the notes the chords ask of it.
func (r *reader) reach(s *Section, o *Part) {
	for _, w := range s.Chords {
		name, _, _ := strings.Cut(strings.Trim(w, "[]"), "*")
		c, err := music.ParseChord(strings.Trim(name, "[]"), 3)
		if err != nil {
			continue
		}
		root := c.Notes[0]
		if strings.Contains(name, "/") && len(c.Notes) > 1 {
			root = c.Notes[1]
		}
		want := map[int]string{}
		need := func(steps []int, what string) {
			for _, st := range steps {
				for _, n := range c.Notes {
					if (n-root-st)%12 == 0 {
						want[(root+st)%12] = what
						return
					}
				}
			}
			if what != "root" { // a 7 asked of a chord with none
				want[-1] = what
			}
		}
		switch {
		case o.Notes == "roots":
			need([]int{0}, "root")
		case o.Notes == "chords" || strings.HasPrefix(o.Notes, "arp"):
			for _, n := range c.Notes {
				want[n%12] = "chord"
			}
		case o.Notes == "":
			for _, bar := range o.Rhythm {
				for _, st := range bar {
					if t := tones[st]; t != nil {
						what := st
						if st == "R" || st == "8" {
							what = "root"
						}
						need(t, what)
					}
				}
			}
		}
		for pc, what := range want {
			if pc < 0 {
				r.say(o.said["rhythm"].line, bad("use a note the chord has, or a chord that has it", "part %s asks for the %s of %s, which has none", o.Name, what, name))
				return
			}
			top := o.High
			if what == "root" && slices.ContainsFunc(o.Rhythm, func(b []string) bool { return slices.Contains(b, "8") }) {
				top -= 12 // the octave above it is played too
			}
			if first := o.Low + ((pc-o.Low)%12+12)%12; first > top {
				r.say(o.said["range"].line, bad("widen the range: an octave has every note, and two have them with the 8 above", "part %s has no %s between %s and %s, which %s (section %s) asks for", o.Name, music.Name(pc, strings.Contains(name, "b")), noteName(o.Low), noteName(top), name, s.Name))
				return
			}
		}
	}
}

func noteName(n int) string { return fmt.Sprintf("%s%d", music.Name(n, false), n/12-1) }

// ChordBars is how many bars the section's chords last, once through.
func (s *Section) ChordBars() int { return chordBars(s.Chords) }

// chordBars is how many bars a line of chords lasts.
func chordBars(words []string) int {
	n, open := 0, false
	for _, w := range words {
		open = open || strings.HasPrefix(w, "[")
		if strings.HasSuffix(w, "]") || !open {
			times := 1
			if _, t, ok := strings.Cut(w, "*"); ok {
				fmt.Sscan(t, &times)
			}
			n += times
			open = false
		}
	}
	return n
}

// avoided says what a section has that the song was to be without.
func (r *reader) avoided(s *Section) {
	p := r.p
	for _, a := range p.Avoid {
		clash := func(line int, what string, args ...any) {
			r.say(line, bad("change it, or take \""+a.Text+"\" out of avoid", what, args...))
		}
		if a.Most > 0 && len(s.Parts) > a.Most {
			clash(s.Line, "section %s has %d parts, and the plan avoids more than %d", s.Name, len(s.Parts), a.Most)
		}
		for _, n := range s.Parts {
			o, _ := p.For(s, n)
			if o == nil {
				continue
			}
			src, isSound := find("sound", a.Name)
			switch {
			case a.Name != "" && o.Job == a.Name:
				clash(o.Line, "part %s is a %s, which the plan avoids", n, a.Name)
			case isSound && strings.TrimSpace(o.Sound.Source+" "+o.Sound.Name) == src.Means, slices.Contains(o.Sound.Words, a.Name) && a.Name != "":
				clash(o.said["sound"].line, "part %s sounds %s, which the plan avoids", n, a.Name)
			case a.Above > 0 && o.High > a.Above:
				clash(o.said["range"].line, "part %s goes up to %s, and the plan avoids notes above %s", n, noteName(o.High), noteName(a.Above))
			case a.Below > 0 && o.High > 0 && o.Low < a.Below:
				clash(o.said["range"].line, "part %s goes down to %s, and the plan avoids notes below %s", n, noteName(o.Low), noteName(a.Below))
			}
		}
	}
}

// Seconds is how long the song lasts.
func (p *Plan) Seconds() float64 {
	if p.BPM == 0 {
		return 0
	}
	return float64(p.Bars()) * score.BarBeats(p.Num, p.Den) * 60 / p.BPM
}

// Bars is how many bars it has, as it is played.
func (p *Plan) Bars() int {
	n := 0
	for _, name := range p.Order {
		if s := p.section(name); s != nil {
			n += s.Bars
		}
	}
	return n
}
