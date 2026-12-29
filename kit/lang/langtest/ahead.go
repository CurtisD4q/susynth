package langtest

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// Song is a set to hold a language of notes to, and what happens to it.
type Song struct {
	Name string
	Code string // a set that plays a note within Seconds
	// Change is the set changed, as a person changes one while it plays.
	Change string
	// Wrong is a set with a mistake in it, which is not taken.
	Wrong string
	// Came is what comes in as it plays, in the order of its times.
	Came []lang.Came
	// Seconds is how much of it is asked for; 0: ten.
	Seconds float64
}

// CheckNotes holds a language to what lang.NotePlayer says, on each of
// songs: that the notes are the same asked for in one piece or in a
// thousand, each asked once, twice or ten times, a few at a time or all at
// once, with what happens told early or just in time; and that each note is
// one the program could play, at a time that was asked for.
//
// open gives the language with nothing played yet, a new one each time (it
// is asked some thirty times for a song). One that is an io.Closer is
// closed when it is done with. A module, whatever it is written in, is
// checked through modwire.Asked. Check holds the same language to what a
// Reader is to do.
func CheckNotes(t *testing.T, open func() (lang.Reader, error), songs ...Song) {
	t.Helper()
	if len(songs) == 0 {
		t.Errorf("CheckNotes was given no song")
	}
	for i, s := range songs {
		if s.Name == "" {
			s.Name = fmt.Sprintf("song %d", i)
		}
		t.Run(s.Name, func(t *testing.T) {
			c := noteCheck{open: open, song: s}
			for _, f := range c.faults() {
				t.Error(f)
			}
			t.Logf("%d events in %v s, the same each time; %d players were asked %d times", len(c.whole), c.song.Seconds, c.opened, c.questions)
		})
	}
}

// noteCheck is one song being checked.
type noteCheck struct {
	open  func() (lang.Reader, error)
	song  Song
	whole []lang.Event // in one piece

	opened, questions int
	tempos            map[string]float64 // of the codes it has run
}

// happens is something told of a time.
type happens struct {
	at   float64
	tell func(p lang.NotePlayer, at float64) error
}

// way is a way to ask for a song.
type way struct {
	how    string
	pieces []float64 // the times asked up to; none: the end alone
	times  int       // how often each is asked; 0: once
	most   int
	early  bool // everything is told at the start, and not just in time
}

// tempoOf is the tempo that a program gives the code: its own, or the one there is.
func (c *noteCheck) tempoOf(code string) float64 {
	if c.tempos == nil {
		c.tempos = map[string]float64{}
	}
	if _, known := c.tempos[code]; !known {
		if r, _, shut, err := c.player(); err == nil {
			c.tempos[code] = r.Read(code).Tempo
			shut()
		}
	}
	if t := c.tempos[code]; t > 0 {
		return t
	}
	return 120
}

func (c *noteCheck) run(code string, when float64, afresh bool) happens {
	return happens{when, func(p lang.NotePlayer, at float64) error {
		// the bars went at the song's tempo until then, and go on at the code's
		was, tempo := c.tempoOf(c.song.Code), c.tempoOf(code)
		mistakes, err := p.Run(lang.Run{Code: code, At: at, Beat: (when*was + (at-when)*tempo) / 60, Afresh: afresh, Tempo: tempo})
		if err != nil {
			return err
		}
		for _, m := range mistakes {
			if !m.Warning {
				return fmt.Errorf("it does not take the set: line %d: %s", m.Line, m.Text)
			}
		}
		return nil
	}}
}

func came(x lang.Came) happens {
	return happens{x.At, func(p lang.NotePlayer, at float64) error {
		x := x
		x.At = at
		return p.Came(x)
	}}
}

func stop(at float64, part string) happens {
	return happens{at, func(p lang.NotePlayer, at float64) error { return p.Stop(at, part) }}
}

// player opens the language.
func (c *noteCheck) player() (r lang.Reader, p lang.NotePlayer, shut func(), err error) {
	c.opened++
	r, err = c.open()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("it does not open: %w", err)
	}
	shut = func() {
		if x, ok := r.(io.Closer); ok {
			x.Close()
		}
	}
	p, ok := lang.As[lang.NotePlayer](r)
	if !ok {
		shut()
		return nil, nil, nil, errors.New("it is no lang.NotePlayer")
	}
	return r, p, shut, nil
}

// asking is a player being asked, and what it has given.
type asking struct {
	c     *noteCheck
	p     lang.NotePlayer
	asked float64 // the furthest time asked for
	given float64 // the time everything before which has been given
	got   []lang.Event
}

// upTo asks until everything before a time has been given.
func (a *asking) upTo(to float64, most int) error {
	a.asked = max(a.asked, to)
	for {
		a.c.questions++
		g, err := a.p.Until(to, most)
		if err != nil {
			return fmt.Errorf("asked up to %v s: %w", to, err)
		}
		if most > 0 && len(g.Events) > most {
			return fmt.Errorf("asked for %d events at most, it gave %d", most, len(g.Events))
		}
		if !(g.UpTo <= a.asked) {
			return fmt.Errorf("it says it has given everything up to %v s, and was asked up to %v", g.UpTo, a.asked)
		}
		last := a.given
		for _, e := range g.Events {
			if !(e.At >= last) || e.At >= to || e.At > g.UpTo {
				return fmt.Errorf("asked from %v to %v s, it gave up to %v, and an event at %v after one at %v: %s", a.given, to, g.UpTo, e.At, last, shown(e))
			}
			last = e.At
		}
		a.got = append(a.got, g.Events...)
		if g.UpTo < to && g.UpTo <= a.given && len(g.Events) == 0 {
			return fmt.Errorf("asked up to %v s, it gives nothing and gets no further than %v", to, g.UpTo)
		}
		a.given = max(a.given, g.UpTo)
		if g.UpTo >= to {
			return nil
		}
	}
}

// play is the events of a player that is told things and asked in a way.
func (c *noteCheck) play(w way, things ...happens) ([]lang.Event, error) {
	_, p, shut, err := c.player()
	if err != nil {
		return nil, err
	}
	defer shut()
	a := &asking{c: c, p: p}
	pieces := w.pieces
	if len(pieces) == 0 || pieces[len(pieces)-1] < c.song.Seconds {
		pieces = append(slices.Clone(pieces), c.song.Seconds)
	}
	for i, to := range pieces {
		for first := i == 0; len(things) > 0 && (w.early || first || things[0].at < to); first = false {
			if err := things[0].tell(p, things[0].at); err != nil {
				return nil, err
			}
			things = things[1:]
		}
		for range max(w.times, 1) {
			if err := a.upTo(to, w.most); err != nil {
				return nil, err
			}
		}
	}
	return a.got, nil
}

// faults is what is wrong; none: it does as it should.
func (c *noteCheck) faults() (out []string) {
	if c.song.Seconds <= 0 {
		c.song.Seconds = 10
	}
	s, end := c.song, c.song.Seconds
	fault := func(how string, err error) {
		if err != nil {
			out = append(out, how+": "+err.Error())
		}
	}
	// everything that happens to the song: the change, and what comes in
	song := []happens{c.run(s.Code, 0, false)}
	for _, x := range s.Came {
		song = append(song, came(x))
	}
	if s.Change != "" {
		song = append(song, c.run(s.Change, end*0.4, false))
	}
	slices.SortStableFunc(song, func(a, b happens) int { return cmp.Compare(a.at, b.at) })

	var err error
	c.whole, err = c.play(way{early: true}, song...)
	if err != nil {
		return []string{"in one piece: " + err.Error()}
	}
	fault("in one piece", c.playable())

	same := func(w way) {
		got, err := c.play(w, song...)
		if err == nil {
			err = differ(got, c.whole)
		}
		fault(w.how, err)
	}
	thousand := even(end, 1000)
	same(way{how: "in one piece, and again"})
	same(way{how: "in a thousand pieces", pieces: thousand})
	same(way{how: "in a thousand pieces, told of everything at the start", pieces: thousand, early: true})
	same(way{how: "in a thousand pieces, each asked twice", pieces: thousand, times: 2})
	same(way{how: "in a thousand pieces, each asked ten times", pieces: thousand, times: 10})
	same(way{how: "in one piece, asked ten times", times: 10})
	same(way{how: "in pieces of all lengths", pieces: uneven(end)})
	same(way{how: "in pieces that end at each event", pieces: at(c.whole, end, func(x float64) float64 { return x })})
	same(way{how: "in pieces that end just after each event", pieces: at(c.whole, end, func(x float64) float64 { return math.Nextafter(x, math.Inf(1)) })})
	same(way{how: "one event at a time", most: 1})
	same(way{how: "three events at a time, in pieces, each asked twice", pieces: even(end, 7), most: 3, times: 2})
	for n := range 8 {
		same(way{how: fmt.Sprintf("in one piece, opened for the %dth time", n+3), early: n%2 == 0})
	}

	fault("asked before a set is run", c.silent())
	fault("asked again for what is past", c.back())
	fault("told late", c.late())
	fault("stopped", c.stopped())
	fault("run afresh", c.afresh())
	fault("a set with a mistake", c.wrong())
	return out
}

// playable is whether the program could play what was given.
func (c *noteCheck) playable() error {
	r, _, shut, err := c.player()
	if err != nil {
		return err
	}
	defer shut()
	parts, lines := map[string]bool{"": true}, 0
	for _, code := range []string{c.song.Code, c.song.Change} {
		lines = max(lines, strings.Count(code, "\n")+1)
		for _, p := range r.Read(code).Parts {
			parts[p.Name] = true
		}
	}
	number := func(x float64) bool { return x-x == 0 }
	notes := 0
	numbers := map[int64]string{} // what has had each
	ended := map[int64]bool{}
	for _, e := range c.whole {
		wrong := ""
		switch {
		case !parts[e.Part]:
			wrong = "it is of a part the set does not have"
		case e.Line < 0 || e.Line > lines || e.From < 0 || e.To < 0 || e.To > 0 && e.To < e.From:
			wrong = "it is of a line the set does not have"
		case slices.ContainsFunc(e.Options, func(o lang.Option) bool { return o.Name == "" || !number(o.Value) }):
			wrong = "it has an option that is none"
		case e.ID < 0 || e.ID >= 1<<40:
			wrong = "its number is none"
		case e.Into != 0 && numbers[e.Into] != lang.EventEffect:
			wrong = "it plays into an effect that has not opened"
		case e.Into != 0 && ended[e.Into]:
			wrong = "it plays into an effect that has ended"
		case e.Kind == lang.EventNote || e.Kind == lang.EventEffect:
			if e.ID != 0 {
				if numbers[e.ID] != "" {
					wrong = "its number is another's"
					break
				}
				numbers[e.ID] = e.Kind
			}
			if e.Kind == lang.EventEffect {
				if e.ID == 0 || e.Voice == "" {
					wrong = "it is an effect with no number, or no name"
				}
				break
			}
			notes++
			switch {
			case e.Part == "":
				wrong = "it is of no part"
			case e.Voice == "":
				wrong = "nothing is said to play it"
			case !number(e.Pitch) || !(e.Level >= 0 && e.Level <= 1) || !(e.Length >= 0) || !number(e.Length):
				wrong = "its pitch, level or length is none"
			}
		case e.Kind == lang.EventEffectEnd:
			if numbers[e.ID] != lang.EventEffect || ended[e.ID] {
				wrong = "it ends an effect that has not opened, or has ended"
			}
			ended[e.ID] = true
		case e.Kind == lang.EventChange:
			if numbers[e.ID] == "" || len(e.Options) == 0 {
				wrong = "it changes nothing there is"
			}
		case e.Sends():
			wrong = e.SentWrong()
		case e.Kind == lang.EventTempo:
			if !(e.Tempo > 0) || !number(e.Tempo) {
				wrong = "it is no tempo"
			}
		case e.Kind == lang.EventMistake:
			if strings.TrimSpace(e.Text) == "" {
				wrong = "it does not say what went wrong"
			}
		case e.Kind != lang.EventSaid:
			wrong = "it is of no kind there is"
		}
		if wrong != "" {
			return fmt.Errorf("%s: %s", wrong, shown(e))
		}
	}
	if notes == 0 {
		return fmt.Errorf("no note in %v s", c.song.Seconds)
	}
	return nil
}

// silent: a language that has been given no set says so.
func (c *noteCheck) silent() error {
	_, p, shut, err := c.player()
	if err != nil {
		return err
	}
	defer shut()
	if g, err := p.Until(1, 0); err == nil {
		return fmt.Errorf("it answers as one that plays (%d events), and one that was started again could not be told from it", len(g.Events))
	}
	return nil
}

// begun is a player asked for the song as it is, unchanged, up to a time.
func (c *noteCheck) begun(to float64, things ...happens) (*asking, func(), error) {
	_, p, shut, err := c.player()
	if err != nil {
		return nil, nil, err
	}
	a := &asking{c: c, p: p}
	for _, x := range append([]happens{c.run(c.song.Code, 0, false)}, things...) {
		if err = x.tell(p, x.at); err != nil {
			break
		}
	}
	if err == nil && to > 0 {
		err = a.upTo(to, 0)
	}
	if err != nil {
		shut()
		return nil, nil, err
	}
	return a, shut, nil
}

// back: what has been given is not given again, and what follows is as if
// it had not been asked for.
func (c *noteCheck) back() error {
	end := c.song.Seconds
	a, shut, err := c.begun(end / 2)
	if err != nil {
		return err
	}
	defer shut()
	had := len(a.got)
	for _, to := range []float64{end / 4, 0, end / 2} {
		if err := a.upTo(to, 0); err != nil {
			return err
		}
	}
	if len(a.got) != had {
		return fmt.Errorf("asked again it gave %s", shown(a.got[had]))
	}
	if err := a.upTo(end, 0); err != nil {
		return err
	}
	plain, shut, err := c.begun(end)
	if err != nil {
		return err
	}
	defer shut()
	return differ(a.got, plain.got)
}

// late: what is told of a time that has been asked for happens at the
// furthest time asked for.
func (c *noteCheck) late() error {
	end := c.song.Seconds
	things := []happens{stop(0, "no such part, surely")}
	for _, x := range c.song.Came {
		things = append(things, came(x))
	}
	if c.song.Change != "" {
		things = append(things, c.run(c.song.Change, 0, false))
	}
	things = append(things, stop(0, ""), c.run(c.song.Code, 0, true))
	told := func(x happens, at float64) ([]lang.Event, error) {
		a, shut, err := c.begun(end / 2)
		if err != nil {
			return nil, err
		}
		defer shut()
		if err := x.tell(a.p, at); err != nil {
			return nil, err
		}
		err = a.upTo(end, 0)
		return a.got, err
	}
	for i, x := range things {
		got, err := told(x, end/8)
		if err != nil {
			return err
		}
		want, err := told(x, end/2)
		if err == nil {
			err = differ(got, want)
		}
		if err != nil {
			return fmt.Errorf("thing %d of %d, told of %v s when it had been asked up to %v, is not as told of %v: %w", i+1, len(things), end/8, end/2, end/2, err)
		}
	}
	return nil
}

// stopped: a part that is stopped plays no more, nor does anything once all
// are, and what was before is as it was.
func (c *noteCheck) stopped() error {
	end := c.song.Seconds
	plain, shut, err := c.begun(end)
	if err != nil {
		return err
	}
	defer shut()
	before := func(es []lang.Event) []lang.Event {
		i := slices.IndexFunc(es, func(e lang.Event) bool { return e.At >= end/2 })
		if i < 0 {
			return es
		}
		return es[:i]
	}
	parts := []string{""}
	for _, e := range plain.got {
		if e.Part != "" && !slices.Contains(parts, e.Part) {
			parts = append(parts, e.Part)
		}
	}
	for _, part := range parts {
		a, shut, err := c.begun(end, stop(end/2, part))
		if err != nil {
			return err
		}
		shut()
		if err := differ(before(a.got), before(plain.got)); err != nil {
			return fmt.Errorf("before the stop at %v s: %w", end/2, err)
		}
		for _, e := range a.got[len(before(a.got)):] {
			if _, _, off := e.NoteOff(); (part == "" || e.Part == part) && e.Kind != lang.EventEffectEnd && !off { // what it opened is to end
				return fmt.Errorf("%q was stopped at %v s, and then: %s", part, end/2, shown(e))
			}
		}
	}
	return nil
}

// afresh: a set run afresh plays as one that begins at 0, from its moment on. (One that a
// language just opened is given in the middle has been playing since 0, and is no measure.)
func (c *noteCheck) afresh() error {
	half := c.song.Seconds / 2
	first := c.song.Change
	if first == "" {
		first = c.song.Code
	}
	want, err := c.play(way{}, c.run(c.song.Code, 0, false))
	if err != nil {
		return err
	}
	got, err := c.play(way{}, c.run(first, 0, false), c.run(c.song.Code, half, true))
	if err != nil {
		return err
	}
	// from its beginning, to a millionth of a second: the times are not the same numbers
	from := func(events []lang.Event, at float64) (out []lang.Event) {
		for _, e := range events {
			if e.At = math.Round((e.At-at)*1e6) / 1e6; e.At >= 0 && e.At < half-1e-5 {
				out = append(out, e)
			}
		}
		return out
	}
	i := slices.IndexFunc(got, func(e lang.Event) bool { return e.At >= half })
	if i < 0 {
		i = len(got)
	}
	return differ(from(got[i:], half), from(want, 0))
}

// wrong: a set with a mistake in it is not taken, and changes nothing.
func (c *noteCheck) wrong() error {
	if c.song.Wrong == "" {
		return nil
	}
	end := c.song.Seconds
	plain, shut, err := c.begun(end)
	if err != nil {
		return err
	}
	defer shut()
	a, shut2, err := c.begun(end / 2)
	if err != nil {
		return err
	}
	defer shut2()
	mistakes, err := a.p.Run(lang.Run{Code: c.song.Wrong, At: end / 2, Beat: end / 2 * c.tempoOf(c.song.Code) / 60, Tempo: c.tempoOf(c.song.Wrong)})
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(mistakes, func(m lang.Mistake) bool { return !m.Warning && strings.TrimSpace(m.Text) != "" }) {
		return errors.New("it does not say what is wrong")
	}
	if err := a.upTo(end, 0); err != nil {
		return err
	}
	return differ(a.got, plain.got)
}

// even is a length in n pieces, each time worked out and not added up.
func even(end float64, n int) (out []float64) {
	for i := 1; i <= n; i++ {
		out = append(out, end*float64(i)/float64(n))
	}
	return out
}

// uneven is a length in pieces from nothing to a second, the same each time.
func uneven(end float64) (out []float64) {
	x := uint64(1)
	for t := 0.0; t < end; {
		x = x*6364136223846793005 + 1442695040888963407
		if t += math.Pow(float64(x>>40)/(1<<24), 4); x>>33&7 == 0 && len(out) > 0 {
			t = out[len(out)-1] // nothing
		}
		out = append(out, min(t, end))
	}
	return out
}

// at is the times of events, each moved.
func at(es []lang.Event, end float64, move func(float64) float64) (out []float64) {
	for _, e := range es {
		if x := move(e.At); x <= end && (len(out) == 0 || x > out[len(out)-1]) {
			out = append(out, x)
		}
	}
	return out
}

// differ is where two runs of events part, to the last bit.
func differ(got, want []lang.Event) error {
	for i := range min(len(got), len(want)) {
		if !reflect.DeepEqual(got[i], want[i]) {
			return fmt.Errorf("event %d of %d is not the same:\n  %s\n  and in one piece\n  %s", i+1, len(want), shown(got[i]), shown(want[i]))
		}
	}
	switch {
	case len(got) > len(want):
		return fmt.Errorf("%d events for %d, the first too many: %s", len(got), len(want), shown(got[len(want)]))
	case len(got) < len(want):
		return fmt.Errorf("%d events for %d, the first that is missing: %s", len(got), len(want), shown(want[len(got)]))
	}
	return nil
}

func shown(e lang.Event) string { return fmt.Sprintf("%+v", e) }
