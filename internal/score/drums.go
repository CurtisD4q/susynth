package score

import (
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The drummer: a line gives every drum of a set its part.
//
//	drummer drill, busy 0.6, fill every 8
//	chorus drummer drill, busy 0.9
//	drummer boombap, kick ~kt, snare ~st, hat ~ht
//
// A part is a drum by its name (kick, snare, hats, perc…), or as the line
// says. Each keeps its own sound and pitch, and is given when to play and
// how hard. What a drummer adds to the beat differs from bar to bar and is
// the same each time the set plays.

// Roles are what a drummer plays, with the General MIDI note of each on a
// kit that has them all on one part.
var Roles = []struct {
	Name string
	GM   int
}{{"kick", 36}, {"snare", 38}, {"hat", 42}, {"open", 46}, {"perc", 37}}

// kitRole is a part that is a whole kit.
const kitRole = "kit"

// style is a beat: for each role, sixteenths (a bar, or several, with a
// space between), X hard, x, o soft; and more, the hits a busier drummer
// adds, each a digit for how busy he has to be (3: 0.3), r a roll of two.
type style struct{ beat, more map[string]string }

var styles = map[string]style{
	"boombap": {
		map[string]string{"kick": "X......x..X..... X......x..X..x..", "snare": "....X.......X...", "hat": "x.x.x.x.x.x.x.x."},
		map[string]string{"kick": "..............6.", "snare": ".......5.4.....7", "hat": "...7...6...7...5", "open": "..............5.", "perc": "...8......7....."},
	},
	"trap": {
		map[string]string{"kick": "X.....x......... X.....x...x.....", "snare": "........X.......", "hat": "x.x.x.x.x.x.x.x."},
		map[string]string{"kick": "..........6...7.", "snare": "...............8", "hat": ".5.5.5.r.5.5.r.r", "open": "......6.........", "perc": "...6......5..7.."},
	},
	"drill": {
		map[string]string{"kick": "X..........x.... X.....x....x....", "snare": "........X....... ........X.....x.", "hat": "x..x..x.x..x..x."},
		map[string]string{"kick": "......6.......7.", "snare": "...............7", "hat": ".7..7..5.7..7.rr", "open": "..............6.", "perc": "...5..5....6...."},
	},
	"house": {
		map[string]string{"kick": "X...X...X...X...", "snare": "....x.......x...", "hat": "o.o.o.o.o.o.o.o.", "open": "..x...x...x...x."},
		map[string]string{"kick": "..............8.", "snare": ".......7.......6", "hat": ".5.5.5.5.5.5.5.5", "perc": "...4..5....4..6."},
	},
	"techno": {
		map[string]string{"kick": "X...X...X...X...", "snare": "............o...", "hat": "..x...x...x...x."},
		map[string]string{"kick": ".......8......7.", "snare": "....5...........", "hat": "4.64.46.4.64.46.", "open": "......7.......7.", "perc": "...5..4..5..4..."},
	},
	"dnb": {
		map[string]string{"kick": "X.........x.....", "snare": "....X.......X...", "hat": "x.x.x.x.x.x.x.x."},
		map[string]string{"kick": "..6...........7.", "snare": ".......4.4.....6", "hat": ".6.6.6.6.6.6.6.6", "open": "......7.........", "perc": "...7......6....."},
	},
	"afrobeats": {
		map[string]string{"kick": "X.....x.x.......", "snare": "...x..X....x..X.", "hat": "x.xxx.xxx.xxx.xx"},
		map[string]string{"kick": "...........6..7.", "snare": "..........7.....", "hat": ".5...5...5...5..", "open": "......6.......6.", "perc": "x..4..x...4.x..."},
	},
	"reggaeton": {
		map[string]string{"kick": "X...X...X...X...", "snare": "...X..X....X..X.", "hat": "x.x.x.x.x.x.x.x."},
		map[string]string{"kick": "..............7.", "snare": ".......7.......6", "hat": ".6.6.6.6.6.6.6.6", "open": "..............6.", "perc": "..5....5..5....."},
	},
	"garage": {
		map[string]string{"kick": "X.........x.....", "snare": "....X.......X...", "hat": "..x...x...x...x."},
		map[string]string{"kick": "...6...6........", "snare": ".......5.....5.6", "hat": ".5.4.5.4.5.4.5.4", "open": "......6.......5.", "perc": "...4.....5......"},
	},
	"lofi": {
		map[string]string{"kick": "x.........x.....", "snare": "....x.......x...", "hat": "o.o.o.o.o.o.o.o."},
		map[string]string{"kick": ".......6......7.", "snare": ".........6.....6", "hat": "...7...7...7...6", "open": "..............7.", "perc": "...8......7....."},
	},
	"rock": {
		map[string]string{"kick": "X.......X.......", "snare": "....X.......X...", "hat": "x.x.x.x.x.x.x.x."},
		map[string]string{"kick": "......5...4...7.", "snare": ".......7.......6", "hat": ".............8..", "open": "..............6."},
	},
	"funk": {
		map[string]string{"kick": "X..x......x.....", "snare": "....X.......X...", "hat": "x.x.x.x.x.x.x.x."},
		map[string]string{"kick": ".......6.....5..", "snare": ".......3.3.3...4", "hat": ".4.4.4.4.4.4.4.4", "open": "..........5.....", "perc": "...6...6......6."},
	},
	"halftime": {
		map[string]string{"kick": "X...............", "snare": "........X.......", "hat": "x...x...x...x..."},
		map[string]string{"kick": "......5...4...7.", "snare": "...............7", "hat": "..3...3...3...3.", "open": "..............6.", "perc": "...6......5....."},
	},
}

// in is the beat in the time of sc. The styles are in 4/4: in three it is
// a kick on the one and the snare on the rest, and in six two beats of
// three; in any other time the style's own bar is cut or goes round.
func (st style) in(sc Score) style {
	if sc.bar() != 3 {
		return st
	}
	beat := map[string]string{"kick": "X...........", "snare": "....x...x...", "hat": "x.x.x.x.x.x."}
	if sc.Den == 8 {
		beat = map[string]string{"kick": "X...........", "snare": "......X.....", "hat": "x.x.x.x.x.x."}
	}
	more := map[string]string{"kick": ".......6..5.", "snare": ".........7.6", "hat": ".6.7.6.7.6.6", "open": "..........6.", "perc": "...5....6..."}
	return style{beat, more}
}

// Styles are the beats a drummer knows, in the order of the alphabet.
func Styles() []string {
	var out []string
	for n := range styles {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// HowDrummer says how a drummer's line reads.
func HowDrummer() string {
	return "a drummer reads drummer STYLE, then busy 0 to 1, fill every 8, take 2 (what he adds, played another way), and kick NAME for a drum of another name, with commas between; the styles are " + strings.Join(Styles(), ", ")
}

var drummerLine = regexp.MustCompile(`^(?:(` + name + `)\s+)?drummer\s+([a-z]\S*)\s*(?:,\s*(.*))?$`)

func readDrummer(r Rule, m []string) (Rule, bool) {
	r.Kind, r.How, r.Busy, r.Drums = KindDrummer, strings.TrimRight(m[2], ","), 0.5, map[string]string{}
	if m[1] != "" {
		r.Sections = []string{m[1]}
	}
	r.How = strings.ReplaceAll(strings.ReplaceAll(r.How, "-", ""), "_", "")
	if _, ok := styles[r.How]; !ok {
		r.Err = fmt.Sprintf("there is no style called %s: %s", m[2], HowDrummer())
		return r, true
	}
	for _, item := range strings.Split(m[3], ",") {
		f := strings.Fields(item)
		num := func(i int) float64 {
			if i >= len(f) {
				return -1
			}
			v, err := strconv.ParseFloat(f[i], 64)
			if err != nil {
				return -1
			}
			return v
		}
		role := ""
		if len(f) == 2 {
			role = roleWord(f[0])
		}
		switch {
		case len(f) == 0:
		case len(f) == 2 && f[0] == "busy" && num(1) >= 0 && num(1) <= 1:
			r.Busy = num(1)
		case (len(f) == 3 || len(f) == 4 && strings.HasPrefix(f[3], "bar")) && f[0] == "fill" && f[1] == "every" && num(2) >= 2 && num(2) <= 32 && num(2) == math.Trunc(num(2)):
			r.Fill = int(num(2))
		case len(f) == 2 && f[0] == "take" && wholeNumber(f[1], 999999999) > 0:
			r.Take = wholeNumber(f[1], 999999999)
		case role != "" && oneName.MatchString(f[1]):
			r.Drums[f[1]] = role
		default:
			r.Err = fmt.Sprintf("%q is not something a drummer can be asked: %s", strings.TrimSpace(item), HowDrummer())
			return r, true
		}
	}
	return r, true
}

// short are drums' names that are only a drum's when they are the whole
// of a word; long are those that are wherever they begin one.
var (
	shortDrums = map[string]string{"bd": "kick", "sn": "snare", "sd": "snare", "cp": "snare", "hh": "hat", "ch": "hat", "oh": "open", "kit": kitRole, "drums": kitRole, "drumkit": kitRole}
	longDrums  = []struct{ begins, role string }{{"kick", "kick"}, {"snare", "snare"}, {"clap", "snare"}, {"rim", "snare"}, {"openhat", "open"}, {"ohat", "open"}, {"open", "open"},
		{"hat", "hat"}, {"hihat", "hat"}, {"ride", "hat"}, {"shaker", "hat"}, {"perc", "perc"}, {"tom", "perc"}, {"conga", "perc"}, {"bongo", "perc"}, {"cowbell", "perc"}}
)

func roleWord(w string) string {
	w = strings.TrimRight(strings.ToLower(w), "0123456789")
	if r := shortDrums[w]; r != "" {
		return r
	}
	for _, l := range longDrums {
		if strings.HasPrefix(w, l.begins) {
			return l.role
		}
	}
	return ""
}

// Drum is which drum the part called name is to a drummer's rule: as the
// rule says (said), or by its name; "" for none.
func (r Rule) Drum(name string) (role string, said bool) {
	if r.Kind != KindDrummer {
		return "", false
	}
	if role := r.Drums[name]; role != "" {
		return role, true
	}
	if strings.HasPrefix(name, "~") {
		return "", false // a helper is a drum only where the line says
	}
	for _, w := range strings.Split(name, "_") {
		if role := roleWord(w); role != "" {
			// a part named for a role stands aside for one the line names
			for _, r2 := range r.Drums {
				if r2 == role {
					return "", false
				}
			}
			return role, false
		}
	}
	return "", false
}

// chance is from 0 up to 1, the same for the same words.
func chance(words ...any) float64 {
	h := fnv.New64a()
	fmt.Fprint(h, words...)
	x := h.Sum64()
	x ^= x >> 33
	x *= 0xff51afd7ed558ccd
	x ^= x >> 33
	return float64(x>>11) / (1 << 53)
}

// drumPart is what the drummer has role play, at pitch.

// chance is chance for this drummer's take: the first is as it always was.
func (r Rule) chance(words ...any) float64 {
	if r.Take > 1 {
		words = append(words, "take", r.Take)
	}
	return chance(words...)
}

func (r Rule) drumPart(role string, pitch int, sc Score) Part {
	st := styles[r.How].in(sc)
	steps := int(math.Round(sc.bar() * 4))
	bars := 4
	if r.Fill > 0 {
		bars = r.Fill
		for bars < 4 {
			bars *= 2
		}
	}
	p := Part{Beats: float64(bars) * sc.bar()}
	hit := func(at, level float64) {
		p.Notes = append(p.Notes, Note{At: at, Pitch: pitch, Level: math.Round(level*100) / 100, Hit: len(p.Notes)})
	}
	beat, more := strings.Fields(st.beat[role]), strings.Fields(st.more[role])
	for b := range bars {
		fill := r.Fill > 0 && (b+1)%r.Fill == 0
		var row, extra string
		if len(beat) > 0 {
			row = beat[b%len(beat)]
		}
		if len(more) > 0 {
			extra = more[b%len(more)]
		}
		for i := range steps {
			at := float64(b*steps+i) / 4
			if fill && i >= steps-8 {
				r.fill(role, b, i-(steps-8), hit, at)
				continue
			}
			var c, x byte = '.', '.'
			if row != "" {
				c = row[i%len(row)]
			}
			if extra != "" {
				x = extra[i%len(extra)]
			}
			switch {
			case c == 'X':
				hit(at, 1)
			case c == 'x':
				hit(at, 0.8)
			case c == 'o':
				hit(at, 0.55)
			case x == 'x':
				hit(at, 0.6)
			case x == 'r' && r.Busy >= 0.6 && r.chance(r.How, role, i, b) < r.Busy:
				hit(at, 0.6)
				hit(at+0.125, 0.45)
			case x >= '1' && x <= '9':
				need := float64(x-'0') / 10
				if r.Busy >= need && r.chance(r.How, role, i, b) < 0.5+(r.Busy-need) {
					hit(at, 0.4+0.25*r.chance(role, b, i, "hard"))
				}
			}
		}
	}
	return p
}

// fill is the second half of a bar with a fill in it: the snare rises to
// the next bar, the hats make room, and the kick holds the beat.
func (r Rule) fill(role string, bar, k int, hit func(at, level float64), at float64) {
	// k is which of the bar's last eight sixteenths, from 0; a bar shorter
	// than that has the last of them
	if k < 0 {
		return
	}
	rise := 0.5 + 0.5*float64(k)/7
	switch role {
	case "snare":
		switch {
		case k%2 == 0 || k >= 4 || r.chance("fill", bar, k+8) < r.Busy:
			hit(at, rise)
			if k >= 6 && r.Busy >= 0.7 {
				hit(at+0.125, rise*0.8)
			}
		}
	case "kick":
		if k == 0 || k == 4 && r.Busy >= 0.5 {
			hit(at, 0.9)
		}
	case "perc":
		if k%2 == 1 && r.chance("fill perc", bar, k+8) < r.Busy {
			hit(at, rise*0.8)
		}
	case "open":
		if k == 7 {
			hit(at, 0.8)
		}
	}
}

// drummed is what the drummer has the part called name play, whose own
// notes say what pitch it is played at.
func (r Rule) drummed(own Part, role string, sc Score) Part {
	if role == kitRole {
		out := Part{}
		for _, x := range Roles {
			p := r.drumPart(x.Name, x.GM, sc)
			out.Beats = p.Beats
			out.Notes = append(out.Notes, p.Notes...)
		}
		// the drums struck together are a hit, a voice each
		sort.SliceStable(out.Notes, func(i, j int) bool { return out.Notes[i].At < out.Notes[j].At })
		h, v := -1, 0
		for i := range out.Notes {
			if i == 0 || out.Notes[i].At > out.Notes[i-1].At+1e-9 {
				h, v = h+1, 0
			} else {
				v++
			}
			out.Notes[i].Hit, out.Notes[i].Voice = h, v
		}
		return out
	}
	pitch := 60
	if i := slices.IndexFunc(own.Notes, func(n Note) bool { return n.Ref == "" }); i >= 0 {
		pitch = own.Notes[i].Pitch
		for _, n := range own.Notes { // the drum struck hardest: a softer hit is a lower note to some
			pitch = max(pitch, n.Pitch)
		}
	}
	return r.drumPart(role, pitch, sc)
}
