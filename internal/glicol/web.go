package glicol

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
	"github.com/susynth/susynth-glicol/internal/songmodel"
	"github.com/susynth/susynth-glicol/internal/synth"
)

// A set as glicol.org can play it. Most of what a set's comments say is
// heard only here; two things can be said in Glicol's own nodes, and Web
// says them so: the tempo, and the built-in singer. A chain that plays a
// voice becomes, for each vowel, a saw at that vowel's notes through three
// resonant low-passes, one a formant:
//
//	// lead plays voice ah ee
//	lead: seq 62 _ 65 _ >> sawsynth 0.05 0.6 >> mul 0.3
//
// is
//
//	~lead_ah_t: seq 62 _ _ _
//	~lead_ah_e: ~lead_ah_t >> envperc 0.05 0.6
//	~lead_ah_p: ~lead_ah_t >> mul 261.626
//	~lead_ah: saw ~lead_ah_p >> mul ~lead_ah_e
//	~lead_ah_1: ~lead_ah >> lpf 660.0 8.2 >> mul 0.13
//	...
//	lead: ~lead_ah_1 >> add ~lead_ah_2 >> ... >> mul 0.784
//
// It is a saw and not a sawsynth because Glicol's synths are made for a
// rate of 44.1 kHz, and play a semitone and a half sharp at 48 kHz.

// middleC is note 60 in Hz: a seq gives each note as a ratio to it.
const middleC = 261.626

// Web is the set with its tempo and its voice chains in Glicol's own
// words, and what of it glicol.org will not play, by line of code.
func Web(code string) (string, []Mistake) {
	asWritten := code
	song := len(Parse(code).Song.Sections) > 0
	bpm, hasBPM := BPM(code)
	if !hasBPM {
		bpm = 120
	}
	// what the score says, as its notes (sections are not heard there, so
	// a song's are those of its first)
	first := Parse(code).sectionNames()[0]
	if len(Parse(code).ShapedChains()) > 0 {
		code = strings.ReplaceAll(ScoreFor(code, first, bpm, 0, nil, 0).Code, "speed 1.0 >> seq ", "seq ")
	}
	s := Parse(code)
	var notes []Mistake
	say := func(line int, format string, args ...any) {
		notes = append(notes, Mistake{line, fmt.Sprintf(format, args...)})
	}
	put := map[int]string{} // by line: what stands there in its place
	gone := map[int]bool{}
	voiced := map[string]bool{}
	for _, u := range s.Plugs {
		if !u.Voice {
			continue
		}
		c, ok := s.Chain(u.Part)
		if !ok {
			continue
		}
		text, why := s.webVoice(u, c, Sings(asWritten, u.Part))
		if why != "" {
			say(u.Line, "%s is not written in Glicol's nodes: %s", u.Part, why)
			continue
		}
		voiced[u.Part] = true
		put[c.First] = text
		for l := c.First + 1; l <= c.Last; l++ {
			gone[l] = true
		}
	}
	lost := map[int]bool{}
	for _, c := range s.Comments {
		switch c.Kind {
		case "", KindTag, KindMidi, KindMidiPlay, KindMaster, KindBPMLink, KindLinkBPM, KindSecKey:
			continue // not the set's sound, or not much of it
		case KindBPM:
			put[c.Line] = "##setBPM(" + strconv.FormatFloat(GlicolBPM(asWritten, bpm), 'f', -1, 64) + ")#"
			continue
		case KindTime:
			gone[c.Line] = true
			if !hasBPM {
				put[c.Line] = "##setBPM(" + strconv.FormatFloat(GlicolBPM(asWritten, bpm), 'f', -1, 64) + ")#"
			}
			say(c.Line, "// %s is said by the tempo: Glicol's bars have four beats, so it is given one that makes them this long", c.Text)
			continue
		case KindEngine:
			gone[c.Line] = true
			say(c.Line, "// %s is taken out: glicol.org plays the release as it is, with hpf letting the bass through and its synths sharp at 48 kHz", c.Text)
			continue
		case KindPlug, KindGain, KindLevel, KindVel:
			if len(c.Fields) > 1 && voiced[c.Fields[1]] && (c.Kind != KindPlug || c.Fields[2] == "plays") {
				gone[c.Line] = true // it is in the chain now
				continue
			}
		}
		if !lost[c.Line] {
			lost[c.Line] = true
			say(c.Line, "// %s is only a comment on glicol.org", c.Text)
		}
	}
	// a line that names several chains goes only if every one was written
	for l := range lost {
		if _, tempo := put[l]; !tempo {
			delete(gone, l)
		}
	}
	for _, c := range Parse(asWritten).Said(KindScore) {
		gone[c.Line] = true // its notes are in the chains now
	}
	var out []string
	for i, line := range s.Lines {
		if t, ok := put[i+1]; ok {
			out = append(out, t)
		} else if !gone[i+1] {
			out = append(out, line)
		}
	}
	if song && len(Parse(asWritten).ShapedChains()) > 0 {
		say(0, "sections are not heard on glicol.org: chords and patterns are written as they are in %s", first)
	}
	sortMistakes(notes)
	return strings.Join(out, "\n"), notes
}

// webVoice is chain c, which plays the voice u names, in Glicol's nodes,
// or why it cannot be. words are what the set gives it to sing, one a note.
func (s *Set) webVoice(u PlugUse, c Chain, words []string) (text, why string) {
	f := strings.Fields(u.Name)
	spec, err := synth.ParseVoice(strings.Join(f[1:], " "))
	if err != nil {
		return "", err.Error()
	}
	w, err := s.part(c.Name)
	if err != nil {
		return "", err.Error()
	}
	env := strings.Join(strings.Fields(w.synth)[1:], " ")
	if !synthNode.MatchString(w.synth) || len(strings.Fields(env)) != 2 {
		return "", "its line should start seq … >> sawsynth A D, with speed before it or not"
	}
	if len(w.part.Notes) == 0 {
		return "", "its seq has no notes"
	}
	vowels := spec.Vowels
	if len(words) > 0 {
		vowels = nil
		for _, w := range words {
			vowels = append(vowels, synth.Vowel(w))
		}
	}
	// vowels go in turn, one a note, so notes that do not fill the turns
	// are written as many times over as it takes, that much slower
	times := 1
	for len(w.part.Notes)*times%len(vowels) != 0 {
		times++
	}
	all := w.part.Over(w.part.Beats * float64(times))
	var known []int
	for _, n := range all.Notes {
		if n.Ref == "" {
			known = append(known, n.Pitch)
		}
	}
	middle := 60
	if len(known) > 0 {
		slices.Sort(known)
		middle = known[len(known)/2]
	}
	// each vowel's notes; one voice sings them all, the one whose range the
	// middle note is in, so the chains stay few enough to work on by hand
	var parts []int
	seqs := map[int]*score.Part{}
	sung := map[int][]int{}
	for i, n := range all.Notes {
		v := vowels[i%len(vowels)]
		if seqs[v] == nil {
			parts = append(parts, v)
			seqs[v] = &score.Part{Beats: all.Beats}
		}
		seqs[v].Notes = append(seqs[v].Notes, n)
		if n.Ref != "" {
			n.Pitch = middle
		}
		sung[v] = append(sung[v], n.Pitch)
	}
	kind := synth.VoiceKind(spec.Kind, middle)
	level := s.webLevel(u.Part)
	base := "~" + strings.TrimPrefix(u.Part, "~")
	name := func(vowel int) string {
		nm := base + "_" + synth.VowelName(vowel)
		for s.has(nm) || s.has(strings.TrimPrefix(nm, "~")) {
			nm += "x"
		}
		return nm
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// %s: a saw for each vowel's notes, through three low-passes, one a formant\n", strings.TrimSpace(u.Part+" sings "+strings.Join(f[1:], " ")))
	var sum []string
	for _, p := range parts {
		nm := name(p)
		fmt.Fprintf(&b, "%s_t: %s\n%s_e: %s_t >> envperc %s\n", nm, writeSeq(*seqs[p], s.Bar()), nm, nm, env)
		if spec.Choir {
			var four []string
			for i, cents := range synth.ChoirCents() {
				fmt.Fprintf(&b, "%s_p%d: %s_t >> mul %.3f\n%s_v%d: saw %s_p%d\n", nm, i+1, nm, middleC*math.Pow(2, cents/1200), nm, i+1, nm, i+1)
				four = append(four, fmt.Sprintf("%s_v%d", nm, i+1))
			}
			fmt.Fprintf(&b, "%s: %s >> mul %s_e >> mul 0.5\n", nm, strings.Join(four, " >> add "), nm)
		} else {
			fmt.Fprintf(&b, "%s_p: %s_t >> mul %.3f\n%s: saw %s_p >> mul %s_e\n", nm, nm, middleC, nm, nm, nm)
		}
		for i, fm := range synth.VoiceFormants(p, kind, sung[p]) {
			fmt.Fprintf(&b, "%s_%d: %s >> lpf %.1f %.1f >> mul %.4f\n", nm, i+1, nm, fm.Hz, fm.Q, fm.Mul)
			sum = append(sum, fmt.Sprintf("%s_%d", nm, i+1))
		}
	}
	fmt.Fprintf(&b, "%s: %s >> mul %.3f", u.Part, strings.Join(sum, " >> add "), level)
	return b.String(), ""
}

// webLevel is how loud chain is by its gain, level and first vel lines.
func (s *Set) webLevel(chain string) float64 {
	g, level, vel := 1.0, 1.0, 0.8
	for _, x := range s.Gains() {
		if x.Part == chain {
			g = math.Pow(10, x.DB/20)
		}
	}
	for _, c := range s.Said(KindLevel) {
		if name, v, ok := songmodel.ReadLevel(score.Line{No: c.Line, Text: c.Text}); ok && name == chain {
			level = math.Min(v, maxLevel)
		}
	}
	for _, c := range s.Said(KindVel) {
		if v, err := strconv.ParseFloat(strings.Fields(c.Fields[2])[0], 64); err == nil && c.Fields[1] == chain {
			vel = math.Min(v, 127) / 127
		}
	}
	return g * level * (0.4 + 0.6*vel*vel)
}
