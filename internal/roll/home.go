package roll

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/susynth/susynth-glicol/internal/music"
	"github.com/susynth/susynth-glicol/internal/plan"
)

// The key and the tempo. "Dark" says minor and does not say G, so the scale
// stays and only the note it is home on is chance's.

// The names a key goes by, from C up.
var (
	minors = []string{"C", "C#", "D", "Eb", "E", "F", "F#", "G", "G#", "A", "Bb", "B"}
	majors = []string{"C", "Db", "D", "Eb", "E", "F", "F#", "G", "Ab", "A", "Bb", "B"}
)

var root = regexp.MustCompile(`(^|[\s\[/])([A-G][#b]?)`)

// rehome has the song in any key, the one guessed no less than another, and the chords already guessed with
// it. Where notes are written there is no room: they were written in this one.
func (d *dice) rehome(p *plan.Plan) bool {
	if !d.may("key") || len(p.Motifs) > 0 {
		return false
	}
	var moved []int
	in := ""
	for i, l := range d.lines {
		if m := header.FindStringSubmatch(l); m != nil {
			in = m[2]
		}
		k, _, _ := strings.Cut(strings.TrimSpace(l), ":")
		switch {
		case strings.HasPrefix(k, "#"):
		case k == "notes" || strings.HasSuffix(k, " notes") || k == "range" || strings.HasSuffix(k, " range"):
			return false
		case k == "chords":
			if !d.may(in + " chords") {
				return false
			}
			moved = append(moved, i)
		}
	}
	_, scale, _ := strings.Cut(strings.TrimSpace(p.Key), " ")
	names := majors
	if d.minor {
		names = minors
	}
	up := d.IntN(12)
	was := d.notes[0]
	val := strings.TrimSpace(names[(was+up)%12] + " " + scale)
	k, ok := keyOf(val)
	if !ok || k.notes[0] != (was+up)%12 {
		return false
	}
	for _, i := range moved {
		at := strings.Index(d.lines[i], ":") + 1
		end := len(d.lines[i])
		if j := strings.Index(d.lines[i], "("); j >= 0 {
			end = j
		}
		d.lines[i] = d.lines[i][:at] + root.ReplaceAllStringFunc(d.lines[i][at:end], func(s string) string {
			m := root.FindStringSubmatch(s)
			w, err := music.ParseChord(m[2], 3)
			if err != nil {
				return s
			}
			return m[1] + music.Name((w.Notes[0]+up)%12, k.flat)
		}) + d.lines[i][end:]
	}
	d.key = k
	d.top("key", val)
	return true
}

var guess = regexp.MustCompile(`\(guess:?\s*([^)]*)\)\s*$`)

// respeed has the song a little faster or slower: anywhere its style goes
// where the style is all the tempo was guessed from, else near the guess,
// since "slow" was heard in it.
func (d *dice) respeed(p *plan.Plan) bool {
	if !d.may("tempo") {
		return false
	}
	lo, hi := d.bpm[0], d.bpm[1]
	i := slices.IndexFunc(d.lines, func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "tempo:") })
	if i < 0 {
		if hi == 0 {
			return false
		}
	} else {
		from := ""
		if m := guess.FindStringSubmatch(d.lines[i]); m != nil {
			from = strings.ToLower(strings.Trim(strings.TrimSpace(m[1]), `"`))
		}
		known := from == "" || from == "not given" || p.Style != "" && strings.Contains(strings.ToLower(p.Style), from)
		if hi == 0 || !known || p.BPM < lo || p.BPM > hi {
			in := p.BPM >= lo && p.BPM <= hi
			a, b := p.BPM*.95, p.BPM*1.05
			if in {
				a, b = max(a, lo), min(b, hi)
			}
			lo, hi = a, b
		}
	}
	lo, hi = math.Ceil(lo), math.Floor(hi)
	if hi <= lo {
		return false
	}
	bpm := lo + float64(d.IntN(int(hi-lo)+1))
	if i >= 0 && math.Abs(bpm-p.BPM) < 1 {
		return false
	}
	d.top("tempo", fmt.Sprintf("%g", bpm))
	return true
}
