package langtest

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/lang"
	"github.com/susynth/susynth-glicol/internal/score"
)

// Taps is a language for tests, and as unlike Glicol as a few lines can
// be: its comments start with #, it sets its tempo in its own words, a
// part is a line of steps, and it makes no sound, only notes.
//
//	# a comment
//	tempo 96
//	lead: 60 _ 64 67      four steps to a bar of four beats
//	kick!: x _ x _        a name that ends in ! is a drum, and x strikes it
var Taps = lang.Language{Reader: taps{}, Engine: taps{}}

type taps struct{}

func (taps) Describe() lang.Description {
	return lang.Description{
		Name: "taps", Kind: lang.Notes, Version: "1", Extensions: []string{".taps"}, CommentMark: "#", PartWord: "line",
		MinTempo: 30, MaxTempo: 300,
		Words:  []lang.Word{{Text: "tempo", Group: "song", About: "tempo 96: beats a minute"}},
		Cannot: []string{"make sound of its own: its notes play the program's voices"},
	}
}

// tapsLine is one line read: a part's name and steps, or a tempo.
type tapsLine struct {
	part, drum string
	steps      []string
	tempo      float64
	wrong      string
	from, to   int
}

func tapsRead(line string) (l tapsLine, blank bool) {
	body := strings.TrimSpace(line)
	if body == "" || strings.HasPrefix(body, "#") {
		return l, true
	}
	if rest, ok := strings.CutPrefix(body, "tempo "); ok {
		v, err := strconv.ParseFloat(strings.TrimSpace(rest), 64)
		if err != nil || !(v >= 30 && v <= 300) {
			l.wrong = "tempo " + rest + ": a number from 30 to 300"
		}
		l.tempo = v
		return l, false
	}
	name, steps, ok := strings.Cut(body, ":")
	if !ok || name == "" || strings.ContainsAny(name, " \t") {
		l.wrong = "not a part (name: steps), a tempo or a comment"
		return l, false
	}
	l.part = strings.TrimSuffix(name, "!")
	if l.part != name {
		l.drum = l.part
	}
	l.steps = strings.Fields(steps)
	if len(l.steps) == 0 {
		l.wrong = l.part + " has no steps"
	}
	for _, w := range l.steps {
		if _, err := strconv.Atoi(w); err != nil && w != "_" && w != "x" {
			at := strings.Index(line, w)
			l.wrong, l.from, l.to = w+" is no step: a note's number, x or _", at, at+len(w)
		}
	}
	return l, false
}

func (taps) Read(code string) lang.Reading {
	var r lang.Reading
	seen := map[string]bool{}
	for i, line := range strings.Split(code, "\n") {
		if text, ok := strings.CutPrefix(strings.TrimSpace(line), "#"); ok {
			r.Comments = append(r.Comments, lang.Comment{Line: i + 1, Text: strings.TrimSpace(text)})
		}
		l, blank := tapsRead(line)
		switch {
		case blank:
		case l.wrong != "":
			r.Mistakes = append(r.Mistakes, lang.Mistake{Line: i + 1, From: l.from, To: l.to, Text: l.wrong})
		case l.part != "" && seen[l.part]:
			r.Mistakes = append(r.Mistakes, lang.Mistake{Line: i + 1, Text: "there is a part called " + l.part + " already"})
		case l.part != "":
			seen[l.part] = true
			r.Parts = append(r.Parts, lang.Part{Name: l.part, First: i + 1, Last: i + 1, Heard: true})
		default:
			r.Tempo = l.tempo
		}
	}
	return r
}

// tapsPart is the line of the part called name, and its number from 1.
func tapsPart(code, name string) (tapsLine, int, error) {
	seen := map[string]bool{}
	for i, line := range strings.Split(code, "\n") {
		if l, blank := tapsRead(line); !blank && l.wrong == "" && l.part != "" && !seen[l.part] {
			if seen[l.part] = true; l.part == name {
				return l, i + 1, nil
			}
		}
	}
	return tapsLine{}, 0, fmt.Errorf("there is no part called %s", name)
}

func (taps) PartNotes(code, part string) (score.Part, error) {
	l, _, err := tapsPart(code, part)
	if err != nil {
		return score.Part{}, err
	}
	p := score.Part{Beats: 4}
	for i, w := range l.steps {
		if w == "_" {
			continue
		}
		pitch := 60
		if w != "x" {
			pitch, _ = strconv.Atoi(w)
		}
		p.Notes = append(p.Notes, score.Note{At: 4 * float64(i) / float64(len(l.steps)), Pitch: pitch, Hit: len(p.Notes)})
	}
	return p, nil
}

func (taps) WritePart(code, part string, notes score.Part) ([]lang.Edit, error) {
	l, line, err := tapsPart(code, part)
	if err != nil {
		return nil, err
	}
	if notes.Beats != 4 {
		return nil, fmt.Errorf("a part of %v beats: taps has bars of 4 alone", notes.Beats)
	}
	// the fewest steps that have every note on one
	for n := 1; n <= 64; n++ {
		steps := make([]string, n)
		for i := range steps {
			steps[i] = "_"
		}
		fits := true
		for _, nt := range notes.Notes {
			x := nt.At / 4 * float64(n)
			k := int(math.Round(x))
			if math.Abs(x-float64(k)) > 1e-9 || k >= n || steps[k] != "_" {
				fits = false
				break
			}
			if steps[k] = strconv.Itoa(nt.Pitch); l.drum != "" && nt.Pitch == 60 {
				steps[k] = "x"
			}
		}
		if fits {
			name := part
			if l.drum != "" {
				name += "!"
			}
			return []lang.Edit{{First: line, Last: line, Lines: []string{name + ": " + strings.Join(steps, " ")}}}, nil
		}
	}
	return nil, fmt.Errorf("its notes do not fall on 64 steps or fewer")
}

func (taps) Start(o lang.Options) (lang.Player, error) {
	if o.SampleRate <= 0 {
		return nil, fmt.Errorf("a sample rate of %d", o.SampleRate)
	}
	return &tapsPlayer{rate: float64(o.SampleRate), bpm: 120}, nil
}

// tapsPlayer plays a set from its first bar, round and round. It is also
// a lang.BarWaiter, a lang.HandPlayer and a lang.Restarter, and none of
// the other things a Player may be: a language answers what it needs to.
type tapsPlayer struct {
	rate, bpm float64
	code      string
	at        int64 // frames played
	out       []lang.Note

	wait   bool
	next   *string // code waiting for the bar line
	taken  int
	byHand []lang.Note
}

func (p *tapsPlayer) Update(code string) error {
	r := taps{}.Read(code)
	if len(r.Mistakes) > 0 {
		m := r.Mistakes[0]
		return fmt.Errorf("line %d: %s", m.Line, m.Text)
	}
	if p.wait && p.code != "" {
		p.next = &code
		return nil
	}
	p.take(code)
	return nil
}

func (p *tapsPlayer) take(code string) {
	p.code, p.next = code, nil
	p.taken++
	if t := (taps{}).Read(code).Tempo; t > 0 {
		p.bpm = t
	}
}

func (p *tapsPlayer) WaitForBar(wait bool) error { p.wait = wait; return nil }
func (p *tapsPlayer) Taken() int                 { return p.taken }

func (p *tapsPlayer) HandVoices() int { return 4 }
func (p *tapsPlayer) HandNote(pitch, level float64) bool {
	parts := taps{}.Read(p.code).Parts
	if len(parts) == 0 || len(p.byHand) >= p.HandVoices() || !(level > 0 && level <= 1) {
		return false
	}
	p.byHand = append(p.byHand, lang.Note{Part: parts[0].Name, Pitch: pitch, Voice: "tap", Level: level})
	return true
}

func (p *tapsPlayer) Restart() error {
	p.code, p.next, p.at, p.byHand = "", nil, 0, nil
	return nil
}

func (p *tapsPlayer) SetTempo(bpm float64) error {
	if !(bpm >= 30 && bpm <= 300) {
		return fmt.Errorf("a tempo of %v", bpm)
	}
	p.bpm = bpm
	return nil
}

func (p *tapsPlayer) AddSample(string, []float32, []float32, int) error { return nil }

func (p *tapsPlayer) Render(frames int) (lang.Block, error) {
	p.out = append(p.out[:0], p.byHand...) // notes by hand: at the block's start
	p.byHand = p.byHand[:0]
	from := 0
	if p.next != nil {
		// the code that waits is taken in on the first bar line in the block
		bar := 4 * 60 / p.bpm * p.rate
		line := math.Ceil(float64(p.at)/bar) * bar
		if at := int(math.Ceil(line)) - int(p.at); at < frames {
			p.span(0, at)
			p.take(*p.next)
			from = at
		}
	}
	p.span(from, frames)
	p.at += int64(frames)
	return lang.Block{Notes: p.out}, nil
}

// span adds the notes that start in the block's frames from to to.
func (p *tapsPlayer) span(from, to int) {
	bar := 4 * 60 / p.bpm * p.rate // frames
	lo, hi := float64(p.at)+float64(from), float64(p.at)+float64(to)
	for _, part := range (taps{}).Read(p.code).Parts {
		l, line, _ := tapsPart(p.code, part.Name)
		step := bar / float64(len(l.steps))
		for k := int64(math.Ceil(lo / step)); float64(k)*step < hi; k++ {
			w := l.steps[int(k)%len(l.steps)]
			if w == "_" {
				continue
			}
			n := lang.Note{Part: part.Name, Frame: int(math.Floor(float64(k)*step)) - int(p.at), Pitch: 60, Voice: "tap", Drum: l.drum, Line: line}
			if w != "x" {
				v, _ := strconv.Atoi(w)
				n.Pitch = float64(v)
			}
			n.Frame = max(from, min(n.Frame, to-1))
			p.out = append(p.out, n)
		}
	}
}

func (p *tapsPlayer) Close() error { return nil }
