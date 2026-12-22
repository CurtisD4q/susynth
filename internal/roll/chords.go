package roll

import (
	"math/rand/v2"
	"slices"

	"github.com/susynth/susynth-glicol/internal/music"
)

// Chords by chance: a walk through the key, a chord at a time, each more
// likely to go where chords of its place tend to go. It is a walk and not a
// list of known progressions, so what comes of it belongs to no song.

// next is where a chord of a key tends to go, by its degree (0 is the
// tonic), in minor and in major.
var next = map[bool][7][7]float64{
	true: { // minor
		{0, .02, .13, .22, .14, .27, .22}, // i
		{.1, 0, .05, .1, .55, .1, .1},     // ii
		{.12, 0, 0, .25, .08, .3, .25},    // III
		{.28, .04, .12, 0, .2, .16, .2},   // iv
		{.4, 0, .1, .18, 0, .27, .05},     // v
		{.18, .02, .24, .16, .12, 0, .28}, // VI
		{.38, 0, .22, .12, .06, .22, 0},   // VII
	},
	false: { // major
		{0, .16, .12, .26, .2, .24, .02}, // I
		{.12, 0, .1, .16, .45, .15, .02}, // ii
		{.06, .12, 0, .32, .08, .4, .02}, // iii
		{.28, .14, .08, 0, .3, .18, .02}, // IV
		{.34, .06, .1, .2, 0, .28, .02},  // V
		{.08, .24, .12, .34, .2, 0, .02}, // vi
		{.6, 0, .2, .05, .05, .1, 0},     // vii
	},
}

// key is a scale of seven notes, and the names its chords are given.
type key struct {
	notes []int // from the tonic up, 0 to 11
	flat  bool
	minor bool
}

// keyOf is the key a plan's words name. A scale with other than seven notes
// (a pentatonic) has the chords of the major or minor it is part of.
func keyOf(words string) (key, bool) {
	w, err := music.Parse(words)
	if err != nil || w.Scale == nil {
		return key{}, false
	}
	n := w.Scale.Notes[:len(w.Scale.Notes)-1]
	has := func(up int) bool {
		return slices.ContainsFunc(n, func(x int) bool { return (x-n[0]-up)%12 == 0 })
	}
	k := key{minor: has(3) && !has(4), flat: slices.ContainsFunc(w.Scale.Letters, func(l string) bool { return len(l) > 1 && l[1] == 'b' })}
	if len(n) != 7 {
		name := " major"
		if k.minor {
			name = " minor"
		}
		if w, err = music.Parse(w.Scale.Letters[0] + name); err != nil {
			return key{}, false
		}
		n = w.Scale.Notes[:7]
	}
	for _, x := range n {
		k.notes = append(k.notes, x%12)
	}
	// flats where the major scale of the same notes is written with them (G
	// minor is Bb major's: Eb, and not D#)
	for _, major := range []int{5, 10, 3, 8, 1} {
		same := 0
		for _, up := range []int{0, 2, 4, 5, 7, 9, 11} {
			if slices.Contains(k.notes, (major+up)%12) {
				same++
			}
		}
		k.flat = k.flat || same == 7
	}
	if k.minor { // harmonic and melodic minors: as the natural one
		k.flat = k.flat || slices.Contains([]int{2, 7, 0, 5, 10}, k.notes[0])
	}
	return k, true
}

func pick[T any](r *rand.Rand, of []T) T { return of[r.IntN(len(of))] }

// weighed is an index picked by weight; -1 where all are 0.
func weighed(r *rand.Rand, w []float64) int {
	t := 0.0
	for _, v := range w {
		t += v
	}
	if t <= 0 {
		return -1
	}
	x := r.Float64() * t
	for i, v := range w {
		if x -= v; x < 0 {
			return i
		}
	}
	return len(w) - 1
}

// chord is the chord on a degree of the key, of so many notes (3 to 5): the
// notes of the key and no other, by the name they make together. One that
// has no name a set reads is made with fewer.
func (k key) chord(degree, thick int) string {
	at := func(i int) int { // semitones over the chord's root
		return (k.notes[(degree+i)%7] - k.notes[degree] + 120) % 12
	}
	third, fifth, seventh, ninth := at(2), at(4), at(6), at(1)
	kind := map[[2]int]string{{4, 7}: "", {3, 7}: "m", {3, 6}: "dim", {4, 8}: "aug"}[[2]int{third, fifth}]
	if thick >= 4 && fifth == 7 {
		switch {
		case third == 4 && seventh == 11:
			kind = "maj7"
		case third == 4 && seventh == 10:
			kind = "7"
		case third == 3 && seventh == 10:
			kind = "m7"
		}
		if thick >= 5 && ninth == 2 {
			if nine := map[string]string{"maj7": "maj9", "7": "9", "m7": "m9"}[kind]; nine != "" {
				kind = nine
			}
		}
	} else if thick >= 4 && third == 3 && fifth == 6 && seventh == 10 {
		kind = "m7b5"
	}
	return music.Name(k.notes[degree], k.flat) + kind
}

// progression is n chords of the key. It begins at home more often than
// not, and does not end where it begins, so it turns over as it goes round.
func (k key) progression(r *rand.Rand, n int, t taste) []string {
	d := 0
	if r.Float64() < .35 {
		d = pick(r, []int{3, 5, 5, 2})
		if k.minor {
			d = pick(r, []int{5, 5, 3, 6})
		}
	}
	var degrees []int
	for i := range n {
		degrees = append(degrees, d)
		from := next[k.minor][d]
		w := from[:]
		if i == n-2 {
			w[degrees[0]] = 0 // the last is not the first
		}
		if i > 0 && n > 2 {
			w[degrees[i-1]] *= .4 // back where it came from is less of a move
		}
		if d = weighed(r, w); d < 0 {
			d = 4
		}
	}
	var out []string
	thick := pick(r, t.ext)
	for _, d := range degrees {
		th := thick
		if r.Float64() < .25 {
			th = pick(r, t.ext)
		}
		out = append(out, k.chord(d, th))
	}
	return out
}

// outside are chords a key does not have, as semitones over its tonic and
// their kind: thin and thick.
var outside = map[string]struct {
	up          int
	thin, thick string
}{
	"bII": {1, "", "maj7"}, "II": {2, "", "7"}, "bIII": {3, "", "maj7"}, "iv": {5, "m", "m7"}, "IV": {5, "", "7"},
	"V": {7, "", "7"}, "bVI": {8, "", "maj7"}, "bVII": {10, "", "7"},
}

// stranger is a chord from outside the key that the style leans to, or ""
// where the key has all of them.
func (k key) stranger(r *rand.Rand, t taste, thick bool) string {
	var all []string
	for _, n := range t.turn {
		o := outside[n]
		root := (k.notes[0] + o.up) % 12
		name := music.Name(root, k.flat || n[0] == 'b')
		own := false
		for d := range 7 {
			own = own || k.chord(d, 3) == music.Name(root, k.flat)+o.thin
		}
		if own {
			continue
		}
		if thick {
			name += o.thick
		} else {
			name += o.thin
		}
		all = append(all, name)
	}
	if len(all) == 0 {
		return ""
	}
	return pick(r, all)
}
