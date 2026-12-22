package glicol

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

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

// webStep is a note, a rest or a ~reference in a seq's step.
var webStep = regexp.MustCompile(`~[a-z]|[-+]?[0-9]+|_`)

// Web is the set with its tempo and its voice chains in Glicol's own
// words, and what of it glicol.org will not play, by line of code.
func Web(code string) (string, []Mistake) {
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
		c, ok := s.Chain(u.Chain)
		if !ok {
			continue
		}
		text, why := s.webVoice(u, c)
		if why != "" {
			say(u.Line, "%s is not written in Glicol's nodes: %s", u.Chain, why)
			continue
		}
		voiced[u.Chain] = true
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
			put[c.Line] = "##setBPM(" + c.m[1] + ")#"
			continue
		case KindEngine:
			gone[c.Line] = true
			say(c.Line, "// %s is taken out: glicol.org plays the release as it is, with hpf letting the bass through and its synths sharp at 48 kHz", c.Text)
			continue
		case KindPlug, KindGain, KindLevel, KindVel:
			if len(c.m) > 1 && voiced[c.m[1]] && (c.Kind != KindPlug || c.m[2] == "plays") {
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
	var out []string
	for i, line := range s.Lines {
		if t, ok := put[i+1]; ok {
			out = append(out, t)
		} else if !gone[i+1] {
			out = append(out, line)
		}
	}
	sortMistakes(notes)
	return strings.Join(out, "\n"), notes
}

// webVoice is chain c, which plays the voice u names, in Glicol's nodes,
// or why it cannot be.
func (s *Set) webVoice(u PlugUse, c Chain) (text, why string) {
	f := strings.Fields(u.Name)
	spec, err := synth.ParseVoice(strings.Join(f[1:], " "))
	if err != nil {
		return "", err.Error()
	}
	var body []string
	for _, l := range s.Lines[c.First-1 : c.Last] {
		body = append(body, stripComment(l))
	}
	_, nodes, _ := strings.Cut(strings.Join(body, " "), ":")
	speed, steps, env := "", []string(nil), ""
	for _, n := range strings.Split(nodes, ">>") {
		w := strings.Fields(strings.NewReplacer("|", " ", ";", " ").Replace(n))
		switch {
		case len(w) == 2 && w[0] == "speed" && steps == nil:
			speed = w[1]
		case len(w) > 1 && w[0] == "seq" && steps == nil:
			steps = w[1:]
		case len(w) == 3 && steps != nil && env == "" && synthNode.MatchString(w[0]):
			env = w[1] + " " + w[2]
		case steps == nil || env == "":
			return "", fmt.Sprintf("its line should start seq … >> sawsynth A D, with speed before it or not (%q is neither)", strings.TrimSpace(n))
		}
	}
	if steps == nil || env == "" {
		return "", "its line should start seq … >> sawsynth A D, with speed before it or not"
	}
	// vowels go in turn, one a note, so a seq whose notes do not fill the
	// turns is written as many times over as it takes, that much slower
	n := 0
	var known []int
	for _, st := range steps {
		for _, t := range webStep.FindAllString(st, -1) {
			if t != "_" {
				n++
			}
			if v, err := strconv.Atoi(t); err == nil {
				known = append(known, v)
			}
		}
	}
	if n == 0 {
		return "", "its seq has no notes"
	}
	middle := 60
	if len(known) > 0 {
		slices.Sort(known)
		middle = known[len(known)/2]
	}
	times := 1
	for n*times%len(spec.Vowels) != 0 {
		times++
	}
	if times > 1 {
		by := 1.0
		if speed != "" {
			if by, err = strconv.ParseFloat(speed, 64); err != nil {
				return "", fmt.Sprintf("its %d notes do not fill %d vowels' turns, and its speed (%s) is not a number to slow down", n, len(spec.Vowels), speed)
			}
		}
		speed = strconv.FormatFloat(by/float64(times), 'f', -1, 64)
	}
	// each vowel's notes; one voice sings them all, the one whose range the
	// middle note is in, so the chains stay few enough to work on by hand
	var parts []int
	seqs := map[int][]string{}
	sung := map[int][]int{}
	turn, at := 0, 0
	for range times {
		for _, st := range steps {
			is := webStep.FindAllString(st, -1)
			mine := map[int][]string{} // by vowel: the step with its notes in their places
			for i, t := range is {
				if t == "_" {
					continue
				}
				note, err := strconv.Atoi(t)
				if err != nil {
					note = middle
				}
				p := spec.Vowels[turn%len(spec.Vowels)]
				turn++
				if seqs[p] == nil {
					parts = append(parts, p)
					seqs[p] = slices.Repeat([]string{"_"}, times*len(steps))
				}
				if mine[p] == nil {
					mine[p] = slices.Repeat([]string{"_"}, len(is))
				}
				mine[p][i] = t
				sung[p] = append(sung[p], note)
			}
			for p, t := range mine {
				seqs[p][at] = strings.Join(t, "")
			}
			at++
		}
	}
	kind := synth.VoiceKind(spec.Kind, middle)
	level := s.webLevel(u.Chain)
	head := ""
	if speed != "" {
		head = "speed " + webNum(speed) + " >> "
	}
	base := "~" + strings.TrimPrefix(u.Chain, "~")
	name := func(vowel int) string {
		nm := base + "_" + synth.VowelName(vowel)
		for s.has(nm) || s.has(strings.TrimPrefix(nm, "~")) {
			nm += "x"
		}
		return nm
	}
	var b strings.Builder
	fmt.Fprintf(&b, "// %s: a saw for each vowel's notes, through three low-passes, one a formant\n", strings.TrimSpace(u.Chain+" sings "+strings.Join(f[1:], " ")))
	var sum []string
	for _, p := range parts {
		nm := name(p)
		fmt.Fprintf(&b, "%s_t: %sseq %s\n%s_e: %s_t >> envperc %s\n", nm, head, strings.Join(seqs[p], " "), nm, nm, env)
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
	fmt.Fprintf(&b, "%s: %s >> mul %.3f", u.Chain, strings.Join(sum, " >> add "), level)
	return b.String(), ""
}

// webNum is a number as Glicol reads one for speed: with a point.
func webNum(n string) string {
	if _, err := strconv.Atoi(n); err == nil {
		return n + ".0"
	}
	return n
}

// webLevel is how loud chain is by its gain, level and first vel lines.
func (s *Set) webLevel(chain string) float64 {
	g, level, vel := 1.0, 1.0, 0.8
	for _, x := range s.Gains() {
		if x.Chain == chain {
			g = math.Pow(10, x.DB/20)
		}
	}
	for _, c := range s.Said(KindLevel) {
		if v, err := strconv.ParseFloat(c.m[2], 64); err == nil && c.m[1] == chain {
			level = math.Min(v, maxLevel)
		}
	}
	for _, c := range s.Said(KindVel) {
		if v, err := strconv.ParseFloat(strings.Fields(c.m[2])[0], 64); err == nil && c.m[1] == chain {
			vel = math.Min(v, 127) / 127
		}
	}
	return g * level * (0.4 + 0.6*vel*vel)
}
