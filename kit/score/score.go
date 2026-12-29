// Package score is what a set says of its music and no language has words
// for: a line of chords the parts follow, patterns to play in this section
// or that, an arpeggio, a strum. It reads those lines, holds notes, and
// works out what each part then plays. It knows nothing of Glicol, nor of
// any language a set is written in.
//
//	chords Gm Eb Cm D            a chord a bar, round and round
//	chorus chords Bb F [Gm F]    a section's own; two in one bar
//	bass follows roots           its rhythm, on each chord's root
//	pad follows chords           its rhythm, the whole chord
//	lead follows tones           each note to the nearest of the chord's
//	keys arp up 16ths 2 octaves  the chord, a note at a time
//	keys strum 20ms              the chord's notes one after another
//	pattern riff 2 bars: 60 _ 63 _ 67 _ 63 _
//	lead in chorus: riff, up 12, double speed
//	lead in all: down 12
//	hook sings ah ee - oh        a word a note
//	bass slide 0.1               each note glides from the one before
//	bass slide 0.1 bars 3 to 4 in chorus, bass slide 0.2 notes 2 5
//	drummer drill, fill every 8  a part for every drum
//
// # What a language brings
//
// The lines are comments of the set, so each is given here without its
// comment mark (Comments takes the mark off, whichever it is). The rest is
// a language's own, and the Glicol module's glicol/scored.go is Glicol's:
//
//   - the notes a part is written with, as a Part;
//   - which names are parts and which are sections (to know a line from
//     someone's own words);
//   - the Part that Play gives back, written as the language's code, or
//     given note by note to whatever instrument plays it.
package score

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Line is a comment that has its line to itself: its number, from 1, and
// what it says after its mark.
type Line struct {
	No   int
	Text string
}

// Comments are the comments of lines that have a line to themselves, in a
// language whose comments start with mark and run to the line's end.
func Comments(lines []string, mark string) []Line {
	var out []Line
	for i, l := range lines {
		if t, ok := strings.CutPrefix(strings.TrimSpace(l), mark); ok {
			out = append(out, Line{i + 1, strings.TrimSpace(t)})
		}
	}
	return out
}

// Note is one note of a part.
type Note struct {
	At    float64 `json:"at"`    // in beats from the part's start
	Len   float64 `json:"len"`   // beats it is held; 0: as its instrument has it
	Pitch int     `json:"pitch"` // a MIDI note; 0 with a Ref
	// Ref is what the language picks the pitch with as it plays, where
	// the note is not written as a number (Glicol's ~a). It is carried,
	// and cannot be moved.
	Ref string `json:"ref"`
	// Hit is which of the part's notes in turn this is, from 0: the notes
	// of a chord are one hit. Voice is which note of the chord.
	Hit   int     `json:"hit"`
	Voice int     `json:"voice"`
	Level float64 `json:"level"` // how hard it is played, above 0 and up to 1; 0: it is not said
	Word  string  `json:"word"`  // what it sings, for an instrument that has words
	From  int     `json:"from"`  // the pitch it slides from; 0: it does not
	Glide float64 `json:"glide"` // beats the slide takes
}

// Part is notes that go round every so many beats.
type Part struct {
	Beats float64 `json:"beats"`
	Notes []Note  `json:"notes"`
}

// BeatsPerBar is a bar's beats in 4/4, and MaxBars the longest a part goes before
// it comes round.
const (
	BeatsPerBar = 4
	MaxBars     = 64
)

// tick is the finest that lengths of parts are compared to: 1/48 beat.
const tick = 48

// together is how many beats it takes parts of a and b beats to come round
// together.
func together(a, b float64) (float64, error) {
	x, y := int(math.Round(a*tick)), int(math.Round(b*tick))
	if x <= 0 || y <= 0 {
		return 0, fmt.Errorf("a part has no length")
	}
	g, h := x, y
	for h > 0 {
		g, h = h, g%h
	}
	n := float64(x/g*y) / tick
	if n > MaxBars*BeatsPerBar {
		return 0, fmt.Errorf("its notes (%g beats) and the chords (%g) take more than %d bars to come round together", a, b, MaxBars)
	}
	return n, nil
}

// Over is p played round until beats have gone by.
func (p Part) Over(beats float64) Part {
	out := Part{Beats: beats}
	hits := p.hits()
	for k := 0; float64(k)*p.Beats < beats-1e-9; k++ {
		for _, n := range p.Notes {
			n.At += float64(k) * p.Beats
			n.Hit += k * hits
			if n.At < beats-1e-9 {
				out.Notes = append(out.Notes, n)
			}
		}
	}
	return out
}

func (p Part) hits() int {
	n := 0
	for _, x := range p.Notes {
		n = max(n, x.Hit+1)
	}
	return n
}

// Voices is how many notes the fullest of the part's chords has.
func (p Part) Voices() int {
	n := 0
	for _, x := range p.Notes {
		n = max(n, x.Voice+1)
	}
	return n
}

// Voice is the part's notes in one voice alone, in the order they play.
func (p Part) Voice(v int) Part {
	out := Part{Beats: p.Beats}
	for _, n := range p.Notes {
		if n.Voice == v {
			out.Notes = append(out.Notes, n)
		}
	}
	sort.SliceStable(out.Notes, func(i, j int) bool { return out.Notes[i].At < out.Notes[j].At })
	return out
}

// Turned is p begun beats later in its round: what plays on the beat it is
// turned by is what p begins with.
func (p Part) Turned(beats float64) Part {
	out := Part{Beats: p.Beats}
	for _, n := range p.Notes {
		n.At = math.Mod(math.Mod(n.At+beats, p.Beats)+p.Beats, p.Beats)
		if p.Beats-n.At < 1e-9 {
			n.At = 0
		}
		out.Notes = append(out.Notes, n)
	}
	return out
}

// Faster is p at so many times its speed.
func (p Part) Faster(by float64) Part {
	out := Part{Beats: p.Beats / by}
	for _, n := range p.Notes {
		n.At, n.Len, n.Glide = n.At/by, n.Len/by, n.Glide/by
		out.Notes = append(out.Notes, n)
	}
	return out
}

// Moved is p with its notes moved by semitones.
func (p Part) Moved(semitones int) (Part, error) {
	out := Part{Beats: p.Beats}
	for _, n := range p.Notes {
		if n.Ref != "" && semitones != 0 {
			return p, fmt.Errorf("its notes are picked as it plays (%s), so they cannot be moved", n.Ref)
		}
		if n.Ref == "" {
			n.Pitch += semitones
			if n.From > 0 {
				n.From = max(1, min(127, n.From+semitones))
			}
			if n.Pitch < 1 || n.Pitch > 127 {
				return p, fmt.Errorf("%d cannot go to %d (a note is from 1 to 127)", n.Pitch-semitones, n.Pitch)
			}
		}
		out.Notes = append(out.Notes, n)
	}
	return out, nil
}

// Steps reads notes written as steps, as a pattern's are: words that share
// beats out between them, each a note's number, _ for a rest, or several
// with no space (60_62, _60) that share the word's time; 60+64+67 is a chord.
func Steps(words []string, beats float64) (Part, error) {
	p := Part{Beats: beats}
	hit := 0
	for i, w := range words {
		cells, err := cells(w)
		if err != nil {
			return p, err
		}
		for j, c := range cells {
			if c == "_" {
				continue
			}
			for v, one := range strings.Split(c, "+") { // 60+64+67: a chord
				n := Note{At: (float64(i) + float64(j)/float64(len(cells))) / float64(len(words)) * beats, Hit: hit, Voice: v}
				if strings.HasPrefix(one, "~") {
					n.Ref = one
				} else if _, err := fmt.Sscanf(one, "%d", &n.Pitch); err != nil || n.Pitch < 1 || n.Pitch > 127 {
					return p, fmt.Errorf("%s is not a note (a number from 1 to 127)", one)
				}
				p.Notes = append(p.Notes, n)
			}
			hit++
		}
	}
	return p, nil
}

func cells(w string) ([]string, error) {
	var out []string
	for i := 0; i < len(w); {
		j := i + 1
		switch {
		case w[i] == '_':
		case w[i] == '~' && j < len(w) && w[j] >= 'a' && w[j] <= 'z':
			j++
		case w[i] >= '0' && w[i] <= '9':
			for j < len(w) && (w[j] >= '0' && w[j] <= '9' || w[j] == '+' && j+1 < len(w) && w[j+1] >= '0' && w[j+1] <= '9') {
				j++
			}
		default:
			return nil, fmt.Errorf("%s is not a step (a note's number, _ for a rest, 60_62 for two in one step, or 60+64+67 for a chord)", w)
		}
		out = append(out, w[i:j])
		i = j
	}
	return out, nil
}

// spread is p with a voice for each note that sounds while others do: a
// note struck while one before it is held does not cut it short. Only
// notes said to be held (Len) hold a voice.
func (p Part) spread() Part {
	const most = 8
	var free []float64 // when each voice is free
	notes := p.Notes
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].At < notes[j].At })
	for i := range notes {
		n := &notes[i]
		v := 0
		for v < len(free) && free[v] > n.At+1e-6 && v < most-1 {
			v++
		}
		if v == len(free) {
			free = append(free, 0)
		}
		n.Voice, free[v] = v, n.At+max(n.Len, 1e-3)
	}
	return p
}
