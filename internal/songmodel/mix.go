package songmodel

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/score"
)

// Effects that do not belong to one part, and sounds that steer another
// part's, are said in comments:
//
//	bus space reverb room 0.8               a bus, on a built-in effect
//	bus hall through Dragonfly Hall Reverb  or on an effect plug-in
//	keys sends 0.3 to space                 30% of a part's sound goes there
//	pad ducks under kick 0.6                turned down as the kick plays
//
// A built-in effect is one of the program's own, named in lower case with
// its options as words and numbers; a plug-in is named as the Plug-ins
// page lists it. "sidechain PART" has an effect listen to another part in
// place of its own input. Which names are built-in effects is asked of
// whoever reads (a language may have words of its own for some).
var (
	busLine  = regexp.MustCompile(`^bus\s+([a-z][a-z0-9_]*)\s+(\S.*?)$`)
	sendLine = regexp.MustCompile(`^(~?[a-z][a-z0-9_]*)\s+sends\s+([0-9]*\.?[0-9]+)\s+to\s+([a-z][a-z0-9_]*)$`)
	duckLine = regexp.MustCompile(`^(~?[a-z][a-z0-9_]*)\s+ducks\s+under\s+([a-z][a-z0-9_]*)(?:\s+([0-9]*\.?[0-9]+))?(?:\s+release\s+([0-9]*\.?[0-9]+))?$`)
)

// BusFields are a bus line's name and what it is on.
func BusFields(text string) []string { return busLine.FindStringSubmatch(text) }

// SendFields are a send line's part, its share and its bus; SendAt is
// where each stands in the comment, as pairs of a start and an end.
func SendFields(text string) []string { return sendLine.FindStringSubmatch(text) }
func SendAt(text string) []int        { return sendLine.FindStringSubmatchIndex(text) }

// DuckFields are a duck line's part, the part it ducks under, how much
// and how long its release; DuckAt is where each stands in the comment.
func DuckFields(text string) []string { return duckLine.FindStringSubmatch(text) }
func DuckAt(text string) []int        { return duckLine.FindStringSubmatchIndex(text) }

// FXOpts reads an effect's options, "room 0.8 mix 0.4", and the part it
// listens to ("sidechain kick", which may come anywhere among them). A word
// without a number after it is a mistake, given back as bad.
func FXOpts(s string) (opts map[string]float64, key, bad string) {
	f := strings.Fields(s)
	for i := 0; i < len(f); i++ {
		w := f[i]
		if i+1 >= len(f) {
			return opts, key, w
		}
		if w == "sidechain" {
			key = f[i+1]
			i++
			continue
		}
		v, err := Number(f[i+1])
		if err != nil {
			return opts, key, w
		}
		if opts == nil {
			opts = map[string]float64{}
		}
		opts[w] = v
		i++
	}
	return opts, key, ""
}

// SplitKey cuts " sidechain PART" off the end of a plug-in's name.
func SplitKey(name string) (string, string) {
	if i := strings.LastIndex(name, " sidechain "); i >= 0 {
		k := strings.TrimSpace(name[i+len(" sidechain "):])
		if k != "" && !strings.Contains(k, " ") {
			return strings.TrimSpace(name[:i]), k
		}
	}
	return name, ""
}

// Bus is one bus a set makes.
type Bus struct {
	Name   string
	FX     string // a built-in effect; "" for a plug-in
	Plugin string
	Opts   map[string]float64
	Key    string // the part it listens to (sidechain)
	Bad    string // a word of the options that is not one, or an unknown effect
	Line   int
}

// Buses are the buses the comments make, in the order of their lines. A
// name made twice is the later line's. isFX says which names are built-in
// effects: a bus on any other has it as its Bad.
func Buses(lines []score.Line, isFX func(name string) bool) []Bus {
	var out []Bus
	for _, l := range lines {
		m := busLine.FindStringSubmatch(l.Text)
		if m == nil {
			continue
		}
		b := Bus{Name: m[1], Line: l.No}
		if p, ok := strings.CutPrefix(m[2], "through "); ok {
			b.Plugin, b.Key = SplitKey(strings.TrimSpace(p))
		} else {
			f := strings.Fields(m[2])
			b.FX = f[0]
			b.Opts, b.Key, b.Bad = FXOpts(strings.Join(f[1:], " "))
			if !isFX(b.FX) {
				b.Bad = b.FX
			}
		}
		out = slices.DeleteFunc(out, func(o Bus) bool { return o.Name == b.Name })
		out = append(out, b)
	}
	return out
}

// Send is a share of a part's sound that goes to a bus.
type Send struct {
	Part, Bus string
	Level     float64
	Line      int
}

// Sends are the sends the comments make, in the order of their lines.
func Sends(lines []score.Line) []Send {
	var out []Send
	for _, l := range lines {
		if m := sendLine.FindStringSubmatch(l.Text); m != nil {
			v, _ := strconv.ParseFloat(m[2], 64)
			out = append(out, Send{Part: m[1], Bus: m[3], Level: v, Line: l.No})
		}
	}
	return out
}

// Duck is a part turned down as another plays: by Amount (0 to 1) at the
// other's loudest, coming back up over Release seconds.
type Duck struct {
	Part, Key       string
	Amount, Release float64
	Line            int
}

// Ducks are the ducks the comments make, in the order of their lines.
func Ducks(lines []score.Line) []Duck {
	var out []Duck
	for _, l := range lines {
		m := duckLine.FindStringSubmatch(l.Text)
		if m == nil {
			continue
		}
		d := Duck{Part: m[1], Key: m[2], Amount: 0.7, Release: 0.25, Line: l.No}
		if m[3] != "" {
			d.Amount, _ = strconv.ParseFloat(m[3], 64)
		}
		if m[4] != "" {
			d.Release, _ = strconv.ParseFloat(m[4], 64)
		}
		d.Amount = math.Min(1, d.Amount)
		out = append(out, d)
	}
	return out
}
