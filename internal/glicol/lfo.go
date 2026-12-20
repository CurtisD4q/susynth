package glicol

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// A comment can have a plug-in's control move by itself, in time with the
// set:
//
//	// lfo "Surge XT" "A Filter 1 Cutoff" sine 4 beats depth 0.3
//
// The shape is sine, triangle, saw, square or random; N beats is one
// cycle; depth is how far the control swings in all, as a part of its
// range (0.3: three tenths of it), half above and half below the value the
// control is set to.
var lfoLine = regexp.MustCompile(`^\s*//\s*lfo\s+("\S.*?)\s*$`)

// nearLFO is a comment that begins as an lfo line and has one of its words,
// but not the quotes its names go in.
var nearLFO = regexp.MustCompile(`^lfo\s+[^"\s].*\b(beats?|depth)\b`)

var lfoArgs = regexp.MustCompile(`^"([^"]+)"\s+"([^"]+)"\s+(\S+)\s+(\S+)\s+beats?\s+depth\s+(\S+)$`)

// LFOShapes are the shapes an lfo line can name.
var LFOShapes = []string{"sine", "triangle", "saw", "square", "random"}

const howLFO = `a control moves by itself with // lfo "PLUG-IN" "CONTROL" SHAPE N beats depth D: SHAPE is sine, triangle, saw, square or random, N beats is one cycle (more than 0), and D is from 0 to 1, the part of the control's range it swings over`

// LFO is one such comment.
type LFO struct {
	Plug, Control string
	Shape         string
	Beats         float64 // one cycle
	Depth         float64 // 0 to 1: the part of the control's range it swings over in all
	Line          int     // from 1
}

// LFOs are the controls the code has move by themselves, in the order of
// their lines; of two lines for one control, the later.
func LFOs(code string) []LFO { return slices.Clone(Parse(code).LFOs) }

// readLFO reads an lfo comment; why says what is wrong with one that
// begins as an lfo and does not go on as one.
func readLFO(c Comment) (l LFO, why string) {
	a := lfoArgs.FindStringSubmatch(c.m[1])
	if a == nil {
		return l, howLFO
	}
	l = LFO{Plug: a[1], Control: a[2], Shape: strings.ToLower(a[3]), Line: c.Line}
	if !slices.Contains(LFOShapes, l.Shape) {
		return l, fmt.Sprintf("%s is not a shape an lfo has: sine, triangle, saw, square or random", a[3])
	}
	var err error
	if l.Beats, err = Number(a[4]); err != nil || l.Beats <= 0 {
		return l, fmt.Sprintf("%s beats is not how long a cycle can be: a number of beats above 0", a[4])
	}
	if l.Depth, err = Number(a[5]); err != nil || l.Depth < 0 || l.Depth > 1 {
		return l, fmt.Sprintf("depth %s is not a depth: 0 to 1, the part of the control's range it swings over", a[5])
	}
	return l, ""
}

func (s *Set) readLFOs() {
	at := map[string]int{} // by plug-in and control: where it is in s.LFOs
	for _, c := range s.Said(KindLFO) {
		l, why := readLFO(c)
		if why != "" {
			continue // said by lfoMistakes
		}
		k := strings.ToLower(l.Plug) + "\x00" + strings.ToLower(l.Control)
		if i, ok := at[k]; ok {
			s.LFOs[i] = l
			continue
		}
		at[k] = len(s.LFOs)
		s.LFOs = append(s.LFOs, l)
	}
}

// lfoMistakes say the lfo lines that are not read, and why.
func (s *Set) lfoMistakes() []Mistake {
	var out []Mistake
	for _, c := range s.Said(KindLFO) {
		if _, why := readLFO(c); why != "" {
			out = append(out, Mistake{c.Line, "// " + c.Text + " is not read: " + why})
		}
	}
	// one written without its quotes says nothing at all
	for _, c := range s.words {
		if nearLFO.MatchString(c.Text) {
			out = append(out, Mistake{c.Line, "// " + c.Text + " is not read: " + howLFO})
		}
	}
	return out
}

// LFOLine is the comment that has plug's control move so.
func LFOLine(l LFO) string {
	return fmt.Sprintf("// lfo %q %q %s %s beats depth %s", l.Plug, l.Control, l.Shape, num(l.Beats), num(l.Depth))
}
