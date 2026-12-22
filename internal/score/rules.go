package score

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/music"
)

// Kind is what a line asks for.
type Kind string

// The kinds of line.
const (
	KindChords  Kind = "chords"
	KindFollow  Kind = "follows"
	KindArp     Kind = "arp"
	KindStrum   Kind = "strum"
	KindPattern Kind = "pattern"
	KindIn      Kind = "in"
	KindSings   Kind = "sings"
	KindDrummer Kind = "drummer"
	KindSlide   Kind = "slide"
	KindAbout   Kind = "about" // pattern NAME vel …, len …
)

// Rule is one such line. Err is why it cannot be done, for one that reads
// as its kind and does not go on as it: it is for the reader to say, if
// its names are the set's and it is not someone's own words.
type Rule struct {
	Line  int
	Kind  Kind
	Text  string
	Names []string // the parts it is about; for a pattern, its name
	// Sections are where it holds: none is everywhere.
	Sections []string
	Err      string

	Chords  []Change // chords
	How     string   // follows: roots, chords or tones; arp and strum: up, down, updown, alternate
	Step    float64  // arp: beats between its notes; 0: the part's own rhythm
	Octaves int      // arp
	Glide   float64  // slide: beats a slide takes
	Notes   []int    // slide: which of the part's notes, from 1; none is all
	FromBar int      // slide: the bars it holds in, from 1; 0 is all. in: the bar the part comes in at
	ToBar   int
	Millis  float64           // strum: between one note and the next
	Bars    int               // pattern
	Steps   []string          // pattern and in: the notes, as they are written
	Use     string            // in: the pattern played
	Up      int               // in: semitones
	Speed   float64           // in: times as fast
	Early   float64           // in: beats before the section's end that the part stops
	Words   []string          // sings
	Busy    float64           // drummer: from 0 to 1
	Fill    int               // drummer: a fill every so many bars; 0: none
	Take    int               // drummer: which way he plays what he adds; 0: the first
	Drums   map[string]string // drummer: which drum each part it names is
	Each    []float64         // about: a number for each note in turn; 0 leaves it
}

// Change is a chord and how long it lasts: in bars, as it is read, and in
// beats once a time signature is known.
type Change struct {
	Beats float64
	Chord music.Chord
}

const name = `~?[A-Za-z][A-Za-z0-9_]*`

var (
	chordsLine  = regexp.MustCompile(`^(?:(` + name + `)\s+)?chords\s+(\S.*)$`)
	followLine  = regexp.MustCompile(`^((?:` + name + `\s+)+?)follows\s+(\S.*)$`)
	arpLine     = regexp.MustCompile(`^((?:` + name + `\s+)+?)arp(?:\s+(\S.*))?$`)
	strumLine   = regexp.MustCompile(`^((?:` + name + `\s+)+?)strum(?:\s+(\S.*))?$`)
	aboutLine   = regexp.MustCompile(`^pattern\s+([A-Za-z][A-Za-z0-9_]*)\s+(vel|len)\s+([-0-9.]+(?:\s+[-0-9.]+)*)$`)
	patternLine = regexp.MustCompile(`^pattern\s+([A-Za-z][A-Za-z0-9_]*)(?:\s+([0-9]+)\s+bars?)?\s*:\s*(\S.*)$`)
	inLine      = regexp.MustCompile(`^((?:` + name + `\s+)+?)in\s+(` + name + `(?:\s+` + name + `)*)\s*:\s*(\S.*)$`)
	slideLine   = regexp.MustCompile(`^((?:` + name + `\s+)+?)slide(?:\s+(\S.*))?$`)
	singsLine   = regexp.MustCompile(`^(` + name + `)\s+sings\s+([a-zA-Z-]+(?:\s+[a-zA-Z-]+)*)$`)
	oneName     = regexp.MustCompile(`^` + name + `$`)
	hasDigit    = regexp.MustCompile(`^[0-9_~]`)
)

// How each kind reads.
const (
	HowChords  = "chords are named one a bar, chords Gm Eb Cm D; [Gm F] shares a bar and Gm*2 lasts two"
	HowFollow  = "a part follows roots (its notes on each chord's root), chords (the whole chord) or tones (the nearest of its notes)"
	HowArp     = "an arpeggio reads NAME arp up, down or updown, then 4ths, 8ths, 16ths, 32nds or triplets, and 2 octaves (all but arp may be left out)"
	HowStrum   = "a strum reads NAME strum 20ms, then up, down or alternate"
	HowSlide   = "a slide reads NAME slide 0.1 (beats, up to 4), then notes 2 5, or bars 3 to 4, and in SECTION; all but NAME slide may be left out"
	HowPattern = "a pattern reads pattern NAME 2 bars: 60 _ 63 _ (one bar if it does not say)"
	HowIn      = "it reads PART in SECTION (or all): then a pattern's name or notes, up 12, down 5, double speed, half speed or speed 1.5, from bar 5 (it comes in there), stop 2 beats early (before the section ends), with commas between"
)

// Read reads the lines that are for the score; the rest are left alone.
func Read(lines []Line) []Rule {
	var out []Rule
	for _, l := range lines {
		if r, ok := ReadLine(l); ok {
			out = append(out, r)
		}
	}
	return out
}

// ReadLine reads one line; not ok for one that is no such line.
func ReadLine(l Line) (Rule, bool) {
	r := Rule{Line: l.No, Text: l.Text}
	fail := func(format string, a ...any) (Rule, bool) {
		r.Err = fmt.Sprintf(format, a...)
		return r, true
	}
	t := l.Text
	if m := aboutLine.FindStringSubmatch(t); m != nil {
		r.Kind, r.Names, r.How = KindAbout, []string{m[1]}, m[2]
		for _, w := range strings.Fields(m[3]) {
			v, err := strconv.ParseFloat(w, 64)
			switch {
			case w == "-":
				v = 0
			case err != nil || v <= 0 || r.How == "vel" && v > 127 || v > MaxBars*BeatsPerBar:
				return fail("%s: a pattern's vel is 1 to 127 for each of its notes in turn, and its len beats", w)
			case r.How == "vel":
				v /= 127
			}
			r.Each = append(r.Each, v)
		}
		return r, true
	}
	if m := patternLine.FindStringSubmatch(t); m != nil {
		r.Kind, r.Names, r.Bars, r.Steps = KindPattern, []string{m[1]}, 1, strings.Fields(m[3])
		if m[2] != "" {
			r.Bars, _ = strconv.Atoi(m[2])
		}
		if r.Bars < 1 || r.Bars > MaxBars {
			return fail("a pattern has 1 to %d bars", MaxBars)
		}
		if _, err := Steps(r.Steps, 4); err != nil {
			return fail("%v: %s", err, HowPattern)
		}
		return r, true
	}
	if m := drummerLine.FindStringSubmatch(t); m != nil {
		return readDrummer(r, m)
	}
	if m := inLine.FindStringSubmatch(t); m != nil {
		return readIn(r, m)
	}
	if m := chordsLine.FindStringSubmatch(t); m != nil {
		r.Kind = KindChords
		if m[1] != "" {
			r.Sections = []string{m[1]}
		}
		ch, err := readChords(m[2])
		if err != nil {
			// "chords are in Am" is someone's own words; "chords [" is a line
			// still being typed
			if first := strings.Fields(strings.TrimLeft(m[2], "[ \t")); m[1] == "" && len(first) > 0 {
				if _, bad := music.ParseChord(strings.TrimRight(first[0], "]*0123456789"), music.ChordOctave); bad != nil {
					return r, false
				}
			}
			return fail("%v: %s", err, HowChords)
		}
		r.Chords = ch
		return r, true
	}
	if m := followLine.FindStringSubmatch(t); m != nil {
		r.Kind, r.Names, r.How = KindFollow, strings.Fields(m[1]), m[2]
		if strings.Contains(r.How, " ") {
			return r, false // the bass follows the kick: someone's own words
		}
		if r.How != "roots" && r.How != "chords" && r.How != "tones" {
			return fail("%s", HowFollow)
		}
		return r, true
	}
	if m := arpLine.FindStringSubmatch(t); m != nil {
		return readArp(r, m)
	}
	if m := strumLine.FindStringSubmatch(t); m != nil {
		r.Kind, r.Names, r.How, r.Millis = KindStrum, strings.Fields(m[1]), "up", 25
		for _, w := range strings.Fields(m[2]) {
			ms, err := strconv.ParseFloat(strings.TrimSuffix(w, "ms"), 64)
			switch {
			case w == "up" || w == "down" || w == "alternate":
				r.How = w
			case err == nil && ms > 0 && ms <= 200:
				r.Millis = ms
			case !strings.ContainsAny(w, "0123456789") && r.How == "up" && r.Millis == 25:
				return r, false
			default:
				return fail("%s (1 to 200 ms)", HowStrum)
			}
		}
		return r, true
	}
	if m := slideLine.FindStringSubmatch(t); m != nil {
		return readSlide(r, m)
	}
	if m := singsLine.FindStringSubmatch(t); m != nil {
		r.Kind, r.Names, r.Words = KindSings, []string{m[1]}, strings.Fields(m[2])
		return r, true
	}
	return r, false
}

// wholeNumber is a whole number from 1 to most, or 0.
func wholeNumber(w string, most int) int {
	if n, err := strconv.Atoi(w); err == nil && n > 0 && n <= most {
		return n
	}
	return 0
}

// early is a number of beats, up to 64, or 0.
func early(w string) float64 {
	if v, err := strconv.ParseFloat(w, 64); err == nil && v > 0 && v <= 64 {
		return v
	}
	return 0
}

func readIn(r Rule, m []string) (Rule, bool) {
	r.Kind, r.Names, r.Sections, r.Speed = KindIn, strings.Fields(m[1]), strings.Fields(m[2]), 1
	if len(r.Sections) == 1 && r.Sections[0] == "all" {
		r.Sections = nil
	}
	for _, item := range strings.Split(m[3], ",") {
		f := strings.Fields(item)
		num := func(i int) float64 {
			if len(f) != 2 {
				return 0
			}
			v, _ := strconv.ParseFloat(f[i], 64)
			return v
		}
		switch {
		case len(f) == 0:
		case len(f) == 2 && f[0] == "double" && f[1] == "speed":
			r.Speed *= 2
		case len(f) == 2 && f[0] == "half" && f[1] == "speed":
			r.Speed /= 2
		case f[0] == "speed" && num(1) >= 0.125 && num(1) <= 8:
			r.Speed *= num(1)
		case len(f) == 3 && f[0] == "from" && f[1] == "bar" && wholeNumber(f[2], MaxBars) > 0:
			r.FromBar = wholeNumber(f[2], MaxBars)
		case len(f) == 4 && f[0] == "stop" && strings.HasPrefix(f[2], "beat") && f[3] == "early" && early(f[1]) > 0:
			r.Early = early(f[1])
		case f[0] == "up" && num(1) > 0 && num(1) <= 48 && num(1) == float64(int(num(1))):
			r.Up += int(num(1))
		case f[0] == "down" && num(1) > 0 && num(1) <= 48 && num(1) == float64(int(num(1))):
			r.Up -= int(num(1))
		case hasDigit.MatchString(f[0]):
			if _, err := Steps(f, 4); err != nil {
				r.Err = fmt.Sprintf("%v: %s", err, HowIn)
				return r, true
			}
			r.Steps = f
		case len(f) == 1 && oneName.MatchString(f[0]) && !strings.Contains(" up down double half speed ", " "+f[0]+" "):
			r.Use = f[0]
		default:
			r.Err = fmt.Sprintf("%q is not something a part can be asked: %s", strings.TrimSpace(item), HowIn)
			return r, true
		}
	}
	if r.Speed < 0.125 || r.Speed > 8 {
		r.Err = "a part plays from an eighth of its speed to 8 times it"
	}
	return r, true
}

func readArp(r Rule, m []string) (Rule, bool) {
	r.Kind, r.Names, r.How, r.Octaves = KindArp, strings.Fields(m[1]), "up", 1
	rates := map[string]float64{"4ths": 1, "8ths": 0.5, "16ths": 0.25, "32nds": 0.125, "triplets": 1.0 / 3}
	f := strings.Fields(m[2])
	for i := 0; i < len(f); i++ {
		n, err := strconv.Atoi(f[i])
		switch {
		case f[i] == "up" || f[i] == "down" || f[i] == "updown":
			r.How = f[i]
		case rates[f[i]] > 0:
			r.Step = rates[f[i]]
		case err == nil && n >= 1 && n <= 4 && i+1 < len(f) && (f[i+1] == "octaves" || f[i+1] == "octave"):
			r.Octaves = n
			i++
		case i == 0 && err != nil:
			return r, false // the keys arp over two bars: someone's own words
		default:
			r.Err = HowArp
			return r, true
		}
	}
	return r, true
}

func readSlide(r Rule, m []string) (Rule, bool) {
	r.Kind, r.Names, r.Glide = KindSlide, strings.Fields(m[1]), 0.1
	f := strings.Fields(strings.ReplaceAll(m[2], ",", " "))
	for i := 0; i < len(f); {
		v, err := strconv.ParseFloat(f[i], 64)
		num := func(k int) int {
			if k >= len(f) {
				return 0
			}
			n, _ := strconv.Atoi(f[k])
			return n
		}
		switch {
		case i == 0 && err == nil && v > 0 && v <= 4:
			r.Glide = v
			i++
		case (f[i] == "notes" || f[i] == "note") && num(i+1) > 0:
			for i++; num(i) > 0; i++ {
				r.Notes = append(r.Notes, num(i))
			}
		case (f[i] == "bars" || f[i] == "bar") && num(i+1) > 0:
			r.FromBar, r.ToBar = num(i+1), num(i+1)
			i += 2
			if i < len(f) && f[i] == "to" {
				r.ToBar = num(i + 1)
				i += 2
			}
			if r.ToBar < r.FromBar || r.ToBar > MaxBars {
				r.Err = HowSlide
				return r, true
			}
		case f[i] == "in" && i+1 < len(f):
			r.Sections = f[i+1:]
			i = len(f)
		case i == 0 && err != nil:
			return r, false // the guitars slide into the verse: someone's own words
		default:
			r.Err = HowSlide
			return r, true
		}
	}
	return r, true
}

// readChords reads chords, a bar each: Gm*2 lasts two bars, and those in
// [ ] share one.
func readChords(text string) ([]Change, error) {
	text = strings.NewReplacer("[", " [ ", "]", " ] ", " - ", " ", "|", " ").Replace(text)
	var out []Change
	from, in, beats := 0, false, 0.0
	for _, w := range strings.Fields(text) {
		switch w {
		case "[":
			if in {
				return nil, fmt.Errorf("a [ inside another")
			}
			in, from = true, len(out)
			continue
		case "]":
			if !in || len(out) == from {
				return nil, fmt.Errorf("a ] with no chords before it")
			}
			for i := from; i < len(out); i++ {
				out[i].Beats = 1 / float64(len(out)-from)
			}
			in = false
			continue
		}
		bars := 1
		if nm, n, ok := strings.Cut(w, "*"); ok {
			v, err := strconv.Atoi(n)
			if err != nil || v < 1 || v > MaxBars || in {
				return nil, fmt.Errorf("%s: after * comes how many bars the chord lasts", w)
			}
			w, bars = nm, v
		}
		c, err := music.ParseChord(w, music.ChordOctave)
		if err != nil {
			return nil, fmt.Errorf("%s is not a chord (a root and a kind: C, Cm, C7, Cmaj7, Cm7, Csus4, C/E)", w)
		}
		out = append(out, Change{Beats: float64(bars), Chord: c})
	}
	if in {
		return nil, fmt.Errorf("a [ with no ] after it")
	}
	for _, c := range out {
		beats += c.Beats
	}
	if len(out) == 0 || beats > MaxBars {
		return nil, fmt.Errorf("chords go round in 1 to %d bars", MaxBars)
	}
	return out, nil
}
