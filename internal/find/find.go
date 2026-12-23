package find

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

// Sound is one that could be the answer.
type Sound struct {
	Name  string  `json:"name"`
	Plan  string  `json:"plan"`            // how a plan names it
	Set   string  `json:"set"`             // how a set does
	About string  `json:"about,omitempty"` // in words, where it has some
	Facts *Facts  `json:"facts,omitempty"` // nil where it is made and not recorded
	Fit   float64 `json:"fit"`             // how well it is what was asked for, 0 to 1
}

// up is 0 at a and 1 at b, by ratio, since ears hear in ratios.
func up(v, a, b float64) float64 {
	return min(1, max(0, math.Log(max(v, 1e-6)/a)/math.Log(b/a)))
}

func between(v, a, b float64) float64 { return min(up(v, a/2, a), 1-up(v, b, b*2)) }

// is what each word means in what is measured.
var is = map[string]func(Facts) float64{
	"short":     func(f Facts) float64 { return 1 - up(f.Decay, .08, .5) },
	"long":      func(f Facts) float64 { return up(f.Decay, .3, 1.5) },
	"ringing":   func(f Facts) float64 { return min(up(f.Decay, .2, .8), tonal(f)) },
	"sharp":     func(f Facts) float64 { return 1 - up(f.Attack+1, 6, 40) },
	"slow":      func(f Facts) float64 { return up(f.Attack+1, 30, 200) },
	"deep":      func(f Facts) float64 { return up(f.Bands[0], .3, 1) },
	"dark":      func(f Facts) float64 { return 1 - up(f.Centre, 300, 1800) },
	"warm":      func(f Facts) float64 { return between(f.Centre, 180, 900) },
	"bright":    func(f Facts) float64 { return up(f.Centre, 1200, 4500) },
	"thin":      func(f Facts) float64 { return 1 - up(f.Bands[0]+f.Bands[1], .02, .3) },
	"airy":      func(f Facts) float64 { return up(f.Bands[4], .05, .5) },
	"noisy":     func(f Facts) float64 { return up(f.Noise, .12, .5) },
	"tonal":     tonal,
	"pitched":   func(f Facts) float64 { return b2f(f.Pitch > 0) },
	"unpitched": func(f Facts) float64 { return b2f(f.Pitch == 0) },
	"metallic":  func(f Facts) float64 { return min(up(f.Centre, 900, 2500), max(tonal(f), .5*up(f.Decay, .1, .5))) },
	"glassy":    func(f Facts) float64 { return min(up(f.Centre, 700, 2000), tonal(f), up(f.Decay, .08, .4)) },
	"wooden":    func(f Facts) float64 { return min(between(f.Centre, 400, 1800), 1-up(f.Decay, .08, .4), tonal(f)) },
}

func tonal(f Facts) float64 { return 1 - up(f.Noise, .05, .4) }

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// same are words that mean another.
var same = map[string]string{
	"tight": "short", "quick": "short", "brief": "short", "clipped": "short", "stab": "short",
	"sustained": "long", "lasting": "long", "endless": "long", "resonant": "ringing", "rings": "ringing",
	"punchy": "sharp", "snappy": "sharp", "plucked": "sharp", "percussive": "sharp", "hard": "sharp", "clicky": "sharp",
	"soft": "slow", "swelling": "slow", "pad": "slow", "rising": "slow",
	"low": "deep", "sub": "deep", "boomy": "deep", "heavy": "deep", "muffled": "dark", "dull": "dark", "round": "warm", "mellow": "warm",
	"high": "bright", "crisp": "bright", "shiny": "bright", "sparkly": "bright", "breathy": "airy", "hissy": "noisy", "hiss": "noisy", "noise": "noisy", "gritty": "noisy", "harsh": "noisy",
	"tuned": "pitched", "melodic": "pitched", "note": "pitched", "untuned": "unpitched", "pure": "tonal", "clean": "tonal",
	"metal": "metallic", "glass": "glassy", "bell": "glassy", "icy": "glassy", "wood": "wooden", "woody": "wooden",
}

// called are the names files go by for what they are.
var called = map[string][]string{
	"kick": {"kick", "bd", "bassdrum"}, "snare": {"snare", "sd", "rim"}, "clap": {"clap", "cp"},
	"hat": {"hat", "hh", "ch", "oh"}, "hihat": {"hat", "hh", "ch", "oh"}, "cymbal": {"ride", "crash", "cy"}, "ride": {"ride"}, "crash": {"crash"},
	"tom": {"tom", "lt", "mt", "ht"}, "cowbell": {"cb", "cowbell"}, "rim": {"rim", "rm"}, "perc": {"perc", "tok", "tink", "tabla", "conga", "bongo"},
	"percussion": {"perc", "tok", "tink", "conga", "bongo"}, "shaker": {"shaker", "ma"}, "bass": {"bass", "sub", "moog"}, "voice": {"voice", "vox", "talk", "sing", "choir"},
	"vocal": {"voice", "vox", "talk", "sing", "choir"}, "wind": {"wind", "whoosh"}, "guitar": {"guitar"}, "piano": {"piano", "rhodes"},
}

var skip = strings.Fields("a an the and or with of for that is it sound sounds hit like some something sort kind very quite one to in")

// Words are every word it knows.
func Words() []string {
	var out []string
	for w := range is {
		out = append(out, w)
	}
	for w := range same {
		out = append(out, w)
	}
	for w := range called {
		out = append(out, w)
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// named reports whether a name is what a word is called: a whole part of
// it, since "ch" is in "crunch" and is no hat.
func named(name string, of []string) bool {
	parts := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r < 'a' || r > 'z' })
	for _, p := range parts {
		for _, w := range of {
			if p == w || len(w) > 3 && strings.Contains(p, w) {
				return true
			}
		}
	}
	return false
}

// For is the sounds that fit the words best, best first, and the words that
// say nothing it can measure or match.
func For(words string, all []Sound, n int) (best []Sound, unknown []string) {
	type want struct {
		word string
		not  bool
	}
	var wants []want
	not := false
	for _, w := range strings.FieldsFunc(strings.ToLower(words), func(r rune) bool { return strings.ContainsRune(" ,.;:/\t\n\"'()-", r) }) {
		if w == "not" || w == "no" || w == "without" {
			not = true
			continue
		}
		if !slices.Contains(skip, w) {
			wants = append(wants, want{w, not})
			not = false
		}
	}
	known := 0
	for _, w := range wants {
		m := w.word
		if s, ok := same[m]; ok {
			m = s
		}
		inName := slices.ContainsFunc(all, func(s Sound) bool { return s.says(w.word) })
		if is[m] == nil && called[w.word] == nil && !inName {
			unknown = append(unknown, w.word)
			continue
		}
		known++
		for i := range all {
			s := &all[i]
			v := 0.0
			switch {
			case is[m] != nil && s.Facts != nil:
				v = is[m](*s.Facts)
				if s.says(w.word) {
					v = max(v, .8)
				}
			case named(s.Name, called[w.word]) || s.says(w.word):
				v = 1
			}
			if w.not {
				v = 1 - v
			}
			s.Fit += v
		}
	}
	if known == 0 {
		return nil, unknown
	}
	for i := range all {
		all[i].Fit = math.Round(100*all[i].Fit/float64(known)) / 100
	}
	return top(all, n), unknown
}

// says reports whether a word is in the sound's name or what is said of it.
func (s Sound) says(w string) bool {
	return named(s.Name, []string{w}) || slices.Contains(strings.FieldsFunc(strings.ToLower(s.About), func(r rune) bool { return r < 'a' || r > 'z' }), w)
}

func top(all []Sound, n int) []Sound {
	all = slices.DeleteFunc(all, func(s Sound) bool { return s.Fit < .34 })
	sort.SliceStable(all, func(i, j int) bool { return all[i].Fit > all[j].Fit })
	return all[:min(n, len(all))]
}

// Like is the recorded sounds nearest to one of them, best first.
func Like(f Facts, name string, all []Sound, n int) []Sound {
	all = slices.DeleteFunc(all, func(s Sound) bool { return s.Facts == nil || s.Name == name })
	oct := func(a, b float64) float64 { return math.Abs(math.Log2(max(a, 1e-3) / max(b, 1e-3))) }
	for i := range all {
		g := *all[i].Facts
		d := .35*oct(f.Centre, g.Centre) + .3*oct(f.Decay+.03, g.Decay+.03) + .15*oct(f.Attack+4, g.Attack+4) + 1.2*math.Abs(f.Noise-g.Noise)
		for b := range f.Bands {
			d += .5 * math.Abs(f.Bands[b]-g.Bands[b])
		}
		all[i].Fit = math.Round(100/(1+d)) / 100
	}
	return top(all, n)
}
