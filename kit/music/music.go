// Package music knows the names musicians give to notes: chords (Cm7,
// F#maj7, Am/E) and scales (D dorian, E minor pentatonic), and the MIDI
// notes each is. It plays nothing and knows nothing of Glicol.
package music

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Middle C, C4, is MIDI note 60: octave n begins at 12*(n+1).
const (
	ChordOctave = 3 // where a chord's root is put when no octave is given
	ScaleOctave = 4 // and a scale's
)

var sharps = []string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}
var flats = []string{"C", "Db", "D", "Eb", "E", "F", "Gb", "G", "Ab", "A", "Bb", "B"}

// Name is the name of a MIDI note's pitch, with sharps or with flats.
func Name(note int, flat bool) string {
	pc := ((note % 12) + 12) % 12
	if flat {
		return flats[pc]
	}
	return sharps[pc]
}

// root reads a note's name from the start of s: a letter A to G, in
// capitals or not, then # or b. It gives its pitch in semitones above C
// (-1 for Cb), whether its key is written with flats, and the rest of s.
func root(s string) (pc int, flat bool, rest string, ok bool) {
	if s == "" {
		return 0, false, s, false
	}
	base, is := map[byte]int{'c': 0, 'd': 2, 'e': 4, 'f': 5, 'g': 7, 'a': 9, 'b': 11}[s[0]|0x20]
	if !is {
		return 0, false, s, false
	}
	rest = s[1:]
	switch {
	case strings.HasPrefix(rest, "#"):
		base, rest = base+1, rest[1:]
	case strings.HasPrefix(rest, "♯"):
		base, rest = base+1, rest[len("♯"):]
	case strings.HasPrefix(rest, "b"):
		base, rest, flat = base-1, rest[1:], true
	case strings.HasPrefix(rest, "♭"):
		base, rest, flat = base-1, rest[len("♭"):], true
	}
	// F alone is a flat key; Cb is the B under its C, so nothing is wrapped
	return base, flat || (s[0]|0x20 == 'f' && rest == s[1:]), rest, true
}

// qualities are the kinds of chord, by what is written after the root, as
// semitones above it. Capitals matter where they do in chord names: M7 is
// a major seventh and m7 a minor.
var qualities = map[string][]int{
	"": {0, 4, 7}, "maj": {0, 4, 7}, "M": {0, 4, 7}, "major": {0, 4, 7},
	"m": {0, 3, 7}, "min": {0, 3, 7}, "-": {0, 3, 7}, "minor": {0, 3, 7},
	"dim": {0, 3, 6}, "°": {0, 3, 6}, "aug": {0, 4, 8}, "+": {0, 4, 8},
	"sus2": {0, 2, 7}, "sus4": {0, 5, 7}, "sus": {0, 5, 7}, "5": {0, 7},
	"6": {0, 4, 7, 9}, "m6": {0, 3, 7, 9}, "min6": {0, 3, 7, 9}, "69": {0, 4, 7, 9, 14},
	"7": {0, 4, 7, 10}, "maj7": {0, 4, 7, 11}, "M7": {0, 4, 7, 11},
	"m7": {0, 3, 7, 10}, "min7": {0, 3, 7, 10}, "-7": {0, 3, 7, 10},
	"mmaj7": {0, 3, 7, 11}, "mM7": {0, 3, 7, 11}, "minmaj7": {0, 3, 7, 11},
	"dim7": {0, 3, 6, 9}, "°7": {0, 3, 6, 9}, "m7b5": {0, 3, 6, 10}, "ø": {0, 3, 6, 10},
	"7sus4": {0, 5, 7, 10}, "7sus": {0, 5, 7, 10}, "aug7": {0, 4, 8, 10}, "7#5": {0, 4, 8, 10},
	"7b9": {0, 4, 7, 10, 13}, "7#9": {0, 4, 7, 10, 15},
	"9": {0, 4, 7, 10, 14}, "maj9": {0, 4, 7, 11, 14}, "M9": {0, 4, 7, 11, 14},
	"m9": {0, 3, 7, 10, 14}, "min9": {0, 3, 7, 10, 14},
	"add9": {0, 4, 7, 14}, "madd9": {0, 3, 7, 14},
	"11": {0, 4, 7, 10, 14, 17}, "m11": {0, 3, 7, 10, 14, 17},
	"13": {0, 4, 7, 10, 14, 21},
}

// Chord is a chord by its name and its MIDI notes, lowest first.
type Chord struct {
	Name  string
	Notes []int
}

// ParseChord reads a chord's name: a root (C, F#, Bb), a kind (m, 7, maj7,
// m7, dim, sus4, add9… none: major) and, after a /, a bass note put under
// it. Its root is in octave.
func ParseChord(s string, octave int) (Chord, error) {
	const try = " (a chord is a root and a kind: C, Cm, C7, Cmaj7, Cm7, Cdim, Caug, Csus4, C6, C9, Cadd9, and C/E for a bass note)"
	name, bass, slash := strings.Cut(s, "/")
	pc, _, kind, ok := root(name)
	if !ok {
		return Chord{}, fmt.Errorf("%s does not begin with a note, A to G%s", s, try)
	}
	steps, ok := qualities[kind]
	if !ok {
		steps, ok = qualities[strings.ToLower(kind)]
		if !ok || kind == "M" || strings.HasPrefix(kind, "M") && len(kind) <= 2 {
			return Chord{}, fmt.Errorf("%s: no kind of chord is written %q%s", s, kind, try)
		}
	}
	base := 12*(octave+1) + pc
	c := Chord{Name: s}
	if slash {
		bpc, _, rest, ok := root(bass)
		if !ok || rest != "" {
			return Chord{}, fmt.Errorf("%s: the bass note after the / is a note's name, as in C/E", s)
		}
		b := base - 12 + ((bpc-pc)%12+12)%12 // the nearest such note under the root
		c.Notes = append(c.Notes, b)
	}
	for _, st := range steps {
		c.Notes = append(c.Notes, base+st)
	}
	for _, n := range c.Notes {
		if n < 0 || n > 127 {
			return Chord{}, fmt.Errorf("%s in octave %d has notes no MIDI note can be (0 to 127)", s, octave)
		}
	}
	return c, nil
}

// scales are the scales, by name, as semitones above the root.
var scales = map[string][]int{
	"major": {0, 2, 4, 5, 7, 9, 11}, "ionian": {0, 2, 4, 5, 7, 9, 11},
	"minor": {0, 2, 3, 5, 7, 8, 10}, "natural minor": {0, 2, 3, 5, 7, 8, 10}, "aeolian": {0, 2, 3, 5, 7, 8, 10},
	"dorian": {0, 2, 3, 5, 7, 9, 10}, "phrygian": {0, 1, 3, 5, 7, 8, 10},
	"lydian": {0, 2, 4, 6, 7, 9, 11}, "mixolydian": {0, 2, 4, 5, 7, 9, 10},
	"locrian":        {0, 1, 3, 5, 6, 8, 10},
	"harmonic minor": {0, 2, 3, 5, 7, 8, 11}, "melodic minor": {0, 2, 3, 5, 7, 9, 11},
	"pentatonic": {0, 2, 4, 7, 9}, "major pentatonic": {0, 2, 4, 7, 9},
	"minor pentatonic": {0, 3, 5, 7, 10}, "blues": {0, 3, 5, 6, 7, 10},
	"whole tone": {0, 2, 4, 6, 8, 10}, "chromatic": {0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11},
}

// ScaleNames are the names of the scales, in the order of the alphabet.
func ScaleNames() []string {
	var out []string
	for n := range scales {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Scale is a scale by its name and its MIDI notes, an octave of them and
// the root above; Letters are the names of its notes, without that last.
type Scale struct {
	Name    string
	Notes   []int
	Letters []string
}

// What is the chords, or the scale, a line of text names.
type What struct {
	Chords []Chord
	Scale  *Scale
}

// Parse reads what a person asks for: a scale ("D dorian", "f# minor
// pentatonic") or chords with spaces between ("Cm7", "Am F C G"). "@2" at
// the end puts it in that octave, where middle C begins octave 4; without
// it a chord's root is in octave 3 and a scale begins in octave 4.
func Parse(text string) (What, error) {
	text = strings.TrimSpace(text)
	octave, given := 0, false
	if at := strings.LastIndex(text, "@"); at >= 0 {
		n, err := strconv.Atoi(strings.TrimSpace(text[at+1:]))
		if err != nil || n < -1 || n > 8 {
			return What{}, fmt.Errorf("after @ comes an octave, from -1 to 8 (middle C begins octave 4)")
		}
		octave, given, text = n, true, strings.TrimSpace(text[:at])
	}
	f := strings.Fields(text)
	if len(f) == 0 {
		return What{}, fmt.Errorf("name a chord (Cm7), chords (Am F C G) or a scale (D dorian)")
	}
	if len(f) >= 2 {
		if steps, ok := scales[strings.ToLower(strings.Join(f[1:], " "))]; ok {
			pc, flat, rest, ok := root(f[0])
			if !ok || rest != "" {
				return What{}, fmt.Errorf("%s is not a note's name to begin a scale on (C, F#, Bb)", f[0])
			}
			if !given {
				octave = ScaleOctave
			}
			base := 12*(octave+1) + pc
			s := &Scale{Name: Name(pc, flat) + " " + strings.ToLower(strings.Join(f[1:], " "))}
			for _, st := range steps {
				s.Notes = append(s.Notes, base+st)
				s.Letters = append(s.Letters, Name(base+st, flat))
			}
			s.Notes = append(s.Notes, base+12)
			if s.Notes[len(s.Notes)-1] > 127 {
				return What{}, fmt.Errorf("%s in octave %d goes above the highest MIDI note, 127", s.Name, octave)
			}
			return What{Scale: s}, nil
		}
	}
	if !given {
		octave = ChordOctave
	}
	var w What
	for _, name := range f {
		c, err := ParseChord(name, octave)
		if err != nil {
			if len(f) >= 2 {
				if _, _, rest, ok := root(f[0]); ok && rest == "" {
					return What{}, fmt.Errorf("%w; and no scale is called %q (there are: %s)", err, strings.Join(f[1:], " "), strings.Join(ScaleNames(), ", "))
				}
			}
			return What{}, err
		}
		w.Chords = append(w.Chords, c)
	}
	return w, nil
}
