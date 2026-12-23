// Package roll lets chance choose some of what a plan leaves open, so that
// one idea does not always make one song. It belongs to no language.
//
// Whoever writes a song from a few words reaches for the likeliest answer to
// each thing the words do not say, and all the likeliest answers together
// are everybody's song. Here some of them are chosen by dice instead: the
// chords, the structure, a surprise. How many is chance too, from none to
// half of what there is; which, and in what way, goes by the style. The key is
// rolled every time, any of the twelve as likely as another. Nothing goes by
// the songs made before: a plan and a number are one roll, wherever it is. What a
// person asked for is never touched: only lines marked as guesses, and
// things the plan does not say.
package roll

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"

	"github.com/susynth/susynth-glicol/internal/plan"
	"github.com/susynth/susynth-glicol/internal/score"
)

// Roll is what came of it.
type Roll struct {
	Song    int      `json:"song"`
	Style   string   `json:"style"`   // the style whose taste it went by; "": an even one
	Touched []string `json:"touched"` // the aspects, of Of there could have been
	Of      int      `json:"of"`
	Lines   []string `json:"lines"` // the lines chosen
	Plan    string   `json:"plan"`  // the plan with them in it
}

// howMany is how likely each count of aspects is, the key left out:
// mostly a few.
var howMany = []float64{.10, .22, .25, .20, .13, .07, .03}

// Plan rolls for the plan text, by the song's number.
func Plan(text string, song int) (Roll, error) {
	p, before := plan.Read(text)
	out := Roll{Song: song, Plan: text, Lines: []string{}, Touched: []string{}}
	if p.Song > 0 {
		return out, fmt.Errorf("this plan is rolled already, as song %d: what is rolled is played (take its (rolled) lines and its song line out to begin again)", p.Song)
	}
	k, ok := keyOf(p.Key)
	if !ok {
		return out, fmt.Errorf("the plan has no key yet, and chords come of it: key: F minor")
	}
	if len(p.Sections) == 0 || len(p.Parts) == 0 {
		return out, fmt.Errorf("name the song's sections and its parts first, though nothing else is said of them: there is nothing to roll for")
	}
	var t taste
	t, out.Style = tasteOf(p.Style)
	r := rand.New(rand.NewPCG(uint64(song), 0x5059e1))
	d := &dice{Rand: r, taste: t, key: k, open: opened(text)}
	d.lines = strings.Split(strings.TrimRight(text, "\n"), "\n")
	wrong := errorsOf(before)
	out.Of = len(aspects)
	most := weighed(r, howMany)
	turns := inTurn(r, t.odds)
	most++                                               // the key, which is always tried and is none of the few
	for i, a := range append([]string{home}, turns...) { // first, since chords come of it
		if i == 1 && len(out.Touched) == 0 {
			most-- // it was asked for
		}
		if len(out.Touched) == most {
			break
		}
		was := slices.Clone(d.lines)
		for range 12 { // a roll that breaks the plan is not one it could have
			d.lines, d.chose = slices.Clone(was), nil
			if !d.roll(a) {
				break
			}
			now, after := plan.Read(strings.Join(d.lines, "\n"))
			if slices.ContainsFunc(errorsOf(after), func(e string) bool { return !slices.Contains(wrong, e) }) || tooLong(now) {
				d.chose = nil
				continue
			}
			break
		}
		if len(d.chose) == 0 {
			d.lines = was
			continue
		}
		out.Touched = append(out.Touched, a)
		out.Lines = append(out.Lines, d.chose...)
	}
	n := 0
	for _, l := range d.lines {
		if rolled.MatchString(l) {
			n++
		}
	}
	d.song(fmt.Sprintf("song: %d, %d rolled", song, n))
	out.Plan = strings.Join(d.lines, "\n") + "\n"
	return out, nil
}

// inTurn is every aspect the odds have, in the order chance comes to them.
func inTurn(r *rand.Rand, odds map[string]float64) []string {
	var can, out []string
	for _, a := range aspects {
		if odds[a] > 0 {
			can = append(can, a)
		}
	}
	for len(can) > 0 {
		w := make([]float64, len(can))
		for i, a := range can {
			w[i] = odds[a]
		}
		i := weighed(r, w)
		out = append(out, can[i])
		can = slices.Delete(can, i, i+1)
	}
	return out
}

// tooLong reports whether a section is over before its chords are.
func tooLong(p *plan.Plan) bool {
	return slices.ContainsFunc(p.Sections, func(s *plan.Section) bool { return s.ChordBars() > s.Bars })
}

func errorsOf(ps []plan.Problem) []string {
	var out []string
	for _, p := range ps {
		if p.Kind == "error" {
			out = append(out, p.What)
		}
	}
	return out
}

var (
	rolled  = regexp.MustCompile(`\(rolled[^)]*\)\s*$`)
	guessed = regexp.MustCompile(`\(guess[^)]*\)\s*$`)
	header  = regexp.MustCompile(`^\s*(section|part|motif)\s+([a-z][a-z0-9_]*)`)
)

// dice is a plan being rolled for.
type dice struct {
	*rand.Rand
	taste
	key
	open  map[string]bool
	lines []string
	chose []string
}

// opened says which lines of a plan may be written over: those that are
// guesses. By "section NAME", "NAME chords" and "order", say.
func opened(text string) map[string]bool {
	out := map[string]bool{}
	in := ""
	for _, l := range strings.Split(text, "\n") {
		id := ""
		if m := header.FindStringSubmatch(l); m != nil {
			in, id = m[2], m[1]+" "+m[2]
			if m[1] != "section" {
				in = "-"
			}
		} else if k, _, ok := strings.Cut(strings.TrimSpace(l), ":"); ok && !strings.HasPrefix(k, "#") {
			id = strings.TrimSpace(in + " " + k)
		}
		if id != "" {
			out[id] = guessed.MatchString(l)
		}
	}
	return out
}

// may reports whether a thing is chance's to say: nobody has, or it was
// only guessed.
func (d *dice) may(id string) bool {
	open, said := d.open[id]
	return open || !said
}

func (d *dice) plan() *plan.Plan {
	p, _ := plan.Read(strings.Join(d.lines, "\n"))
	return p
}

const mark = "   (rolled)"

// put writes a section's line, over the one it has or under its header.
func (d *dice) put(section, key, val string) {
	l := "  " + key + ": " + val
	d.chose = append(d.chose, "section "+section+", "+strings.TrimSpace(l))
	at := d.header(section)
	if at < 0 {
		return
	}
	for i := at + 1; i < len(d.lines) && !header.MatchString(d.lines[i]); i++ {
		if k, _, ok := strings.Cut(strings.TrimSpace(d.lines[i]), ":"); ok && k == key {
			d.lines[i] = l + mark
			return
		}
	}
	d.lines = slices.Insert(d.lines, at+1, l+mark)
}

func (d *dice) header(section string) int {
	return slices.IndexFunc(d.lines, func(l string) bool {
		m := header.FindStringSubmatch(l)
		return m != nil && m[1] == "section" && m[2] == section
	})
}

// top writes a line of the whole song, over the one it has or before the
// first section.
func (d *dice) top(key, val string) {
	d.chose = append(d.chose, key+": "+val)
	d.lineOnTop(key, key+": "+val+mark)
}

func (d *dice) song(l string) { d.lineOnTop("song", l) }

func (d *dice) lineOnTop(key, l string) {
	end := 0
	for i, x := range d.lines {
		if header.MatchString(x) {
			break
		}
		if k, _, ok := strings.Cut(strings.TrimSpace(x), ":"); ok && !strings.HasPrefix(k, "#") {
			if k == key {
				d.lines[i] = l
				return
			}
			end = i + 1
		}
	}
	d.lines = slices.Insert(d.lines, end, l)
}

// busiest is the section with the most parts, the later of two: what a song
// builds to.
func busiest(p *plan.Plan) *plan.Section {
	best := p.Sections[0]
	for _, s := range p.Sections {
		if len(s.Parts) >= len(best.Parts) {
			best = s
		}
	}
	return best
}

// structure reports whether the song's order is chance's: no section, nor
// their order, was asked for.
func (d *dice) structure(p *plan.Plan) bool {
	return d.may("order") && !slices.ContainsFunc(p.Sections, func(s *plan.Section) bool { return !d.may("section " + s.Name) })
}

// roll does one thing by chance; false where the plan has no room for it.
func (d *dice) roll(aspect string) bool {
	p := d.plan()
	bar := score.BarBeats(p.Num, p.Den)
	pitched := slices.ContainsFunc(p.Parts, func(o *plan.Part) bool { return !o.Drum() })
	var free []*plan.Section // whose chords are chance's
	for _, s := range p.Sections {
		if d.may(s.Name+" chords") && len(s.Parts) > 0 {
			free = append(free, s)
		}
	}
	switch aspect {
	case home:
		return d.rehome(p)
	case speed:
		return d.respeed(p)
	case chords:
		if len(free) == 0 || !pitched {
			return false
		}
		one := pick(d.Rand, free)
		if big := busiest(p); slices.Contains(free, big) && d.Float64() < .6 {
			one = big // mostly the chords the song is known by
		}
		n := pick(d.Rand, d.many)
		d.put(one.Name, "chords", strings.Join(d.progression(d.Rand, n, d.taste), " "))
	case turn:
		if len(free) == 0 || !pitched {
			return false
		}
		s := pick(d.Rand, free)
		c := slices.Clone(s.Chords)
		if len(c) == 0 {
			c = d.progression(d.Rand, pick(d.Rand, d.many), d.taste)
		}
		x := d.stranger(d.Rand, d.taste, pick(d.Rand, d.ext) > 3)
		if x == "" || strings.ContainsAny(strings.Join(c, ""), "[*") {
			return false
		}
		if len(c) == 1 {
			c = append(c, x)
		} else {
			c[1+d.IntN(len(c)-1)] = x // not the first, which says where home is
		}
		d.put(s.Name, "chords", strings.Join(c, " "))
	case pace:
		if len(free) == 0 || !pitched {
			return false
		}
		s := pick(d.Rand, free)
		c := slices.Clone(s.Chords)
		if len(c) == 0 {
			c = d.progression(d.Rand, pick(d.Rand, d.many), d.taste)
		}
		if len(c) < 2 || strings.ContainsAny(strings.Join(c, ""), "[*") {
			return false
		}
		if i := d.IntN(len(c)); d.Float64() < d.rest+.3 {
			c[i] += "*2" // one stays
		} else { // two share a bar
			i = d.IntN(len(c) - 1)
			c[i], c[i+1] = "["+c[i], c[i+1]+"]"
		}
		d.put(s.Name, "chords", strings.Join(c, " "))
	case order:
		if !d.structure(p) || len(p.Sections) < 2 {
			return false
		}
		return d.reorder(p)
	case length:
		var any []*plan.Section
		for _, s := range p.Sections {
			if d.may("section " + s.Name) {
				any = append(any, s)
			}
		}
		if len(any) == 0 {
			return false
		}
		s := pick(d.Rand, any)
		n := pick(d.Rand, d.bars)
		if n == s.Bars {
			return false
		}
		like := ""
		if s.Like != "" {
			like = " like " + s.Like
		}
		l := fmt.Sprintf("section %s %d bars%s", s.Name, n, like)
		d.chose = append(d.chose, l)
		d.lines[d.header(s.Name)] = l + mark
	case pause:
		if !d.structure(p) || len(p.Parts) < 3 || p.Sections[0].Name == "break" || d.header("break") >= 0 {
			return false
		}
		from := busiest(p)
		if len(from.Parts) < 3 {
			return false
		}
		who := slices.Clone(from.Parts)
		d.Shuffle(len(who), func(i, j int) { who[i], who[j] = who[j], who[i] })
		who = who[:1+d.IntN(2)]
		n := pick(d.Rand, []int{2, 4, 4, 8})
		seq := slices.Clone(p.Order)
		at := slices.Index(seq, from.Name)
		for i := len(seq) - 1; i > 0; i-- { // before the last time it comes
			if seq[i] == from.Name {
				at = i
				break
			}
		}
		if at == 0 {
			seq = append(seq, "break", from.Name)
		} else {
			seq = slices.Insert(seq, at, "break")
		}
		end := d.end(p.Sections[len(p.Sections)-1].Name)
		l := []string{"", fmt.Sprintf("section break %d bars like %s%s", n, from.Name, mark), "  parts: " + strings.Join(who, " ") + mark}
		d.lines = slices.Insert(d.lines, end, l...)
		d.chose = append(d.chose, strings.TrimSuffix(l[1], mark), "section break, parts: "+strings.Join(who, " "))
		d.top("order", strings.Join(seq, " "))
	case drop:
		// at the end of the one before what the song builds to
		big := busiest(p)
		i := slices.Index(p.Order, big.Name)
		s := big
		if i > 0 {
			s = section(p, p.Order[i-1])
		}
		if s == nil || len(s.Parts) == 0 || !d.may(s.Name+" out") {
			return false
		}
		beats := min(pick(d.Rand, d.drop), bar)
		who := slices.Clone(s.Parts)
		if len(who) > 2 && d.Float64() < .5 { // all but one, left hanging
			who = slices.Delete(who, d.IntN(len(who)), len(who))
			if len(who) == 0 {
				who = slices.Clone(s.Parts[:len(s.Parts)-1])
			}
		}
		how := "for the last beat"
		if beats != 1 {
			how = fmt.Sprintf("for the last %g beats", beats)
		}
		d.put(s.Name, "out", strings.Join(who, " ")+" "+how)
	case late:
		var any []*plan.Section
		for _, s := range p.Sections {
			if len(s.Parts) >= 2 && s.Bars >= 4 && d.may(s.Name+" enter") {
				any = append(any, s)
			}
		}
		if len(any) == 0 {
			return false
		}
		s := pick(d.Rand, any)
		at := []int{s.Bars/2 + 1, s.Bars/4 + 1, s.Bars/2 + 1, s.Bars*3/4 + 1}
		d.put(s.Name, "enter", fmt.Sprintf("%s bar %d", pick(d.Rand, s.Parts), max(2, pick(d.Rand, at))))
	case contrast:
		big := busiest(p)
		var any []*plan.Section
		for _, s := range p.Sections {
			if s != big && d.may(s.Name+" level") {
				any = append(any, s)
			}
		}
		if len(any) == 0 {
			return false
		}
		d.put(pick(d.Rand, any).Name, "level", fmt.Sprintf("-%d dB", 5+d.IntN(7)))
	case ending:
		if !d.structure(p) || d.header("last") >= 0 {
			return false
		}
		from := section(p, p.Order[len(p.Order)-1])
		if from == nil || len(from.Parts) < 2 {
			return false
		}
		who := pick(d.Rand, from.Parts)
		n := pick(d.Rand, []int{1, 2, 2, 4})
		unit := "bars"
		if n == 1 {
			unit = "bar"
		}
		end := d.end(p.Sections[len(p.Sections)-1].Name)
		l := []string{"", fmt.Sprintf("section last %d %s like %s%s", n, unit, from.Name, mark), "  parts: " + who + mark}
		d.lines = slices.Insert(d.lines, end, l...)
		d.chose = append(d.chose, strings.TrimSuffix(l[1], mark), "section last, parts: "+who)
		d.top("order", strings.Join(append(slices.Clone(p.Order), "last"), " "))
	}
	return true
}

func section(p *plan.Plan, name string) *plan.Section {
	for _, s := range p.Sections {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// end is the line after a section's last.
func (d *dice) end(name string) int {
	i := d.header(name) + 1
	for i < len(d.lines) && !header.MatchString(d.lines[i]) {
		i++
	}
	for i > 0 && (strings.TrimSpace(d.lines[i-1]) == "" || strings.HasPrefix(strings.TrimSpace(d.lines[i-1]), "#")) {
		i--
	}
	return i
}

// reorder has the sections come otherwise than they were written: what the
// song builds to first, or one of them again, or one fewer time.
func (d *dice) reorder(p *plan.Plan) bool {
	seq := slices.Clone(p.Order)
	big := busiest(p).Name
	switch d.IntN(4) {
	case 0: // it begins with what it builds to
		if seq[0] == big {
			return false
		}
		seq = append([]string{big}, seq...)
	case 1: // that comes twice as it ends
		if seq[len(seq)-1] != big {
			return false
		}
		seq = append(seq, big)
	case 2: // it ends where it began
		if seq[0] == seq[len(seq)-1] {
			return false
		}
		seq = append(seq, seq[0])
	default: // one of them does not come back
		var again []int
		for i, n := range seq {
			if i > 0 && slices.Contains(seq[:i], n) && (i+1 == len(seq) || seq[i-1] != seq[i+1]) {
				again = append(again, i)
			}
		}
		if len(again) == 0 || len(seq) < 4 {
			return false
		}
		i := pick(d.Rand, again)
		seq = slices.Delete(seq, i, i+1)
	}
	d.top("order", strings.Join(seq, " "))
	return true
}
