package modhost

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// The bounds on the notes a module gives. docs/modules.md has them.
const (
	maxGiven   = 8192    // the events of one answer
	maxBar     = 1000    // the beats of a bar
	maxOptions = 200     // the options of one note
	maxPitch   = 1000    // a pitch, and as far below 0
	maxLength  = 86400   // how long a note is held, in seconds
	maxID      = 1 << 40 // the number of a note or an effect is below it
)

// halfFrame is how far a time may be from the one it is meant to be: half of what a
// frame of the sound lasts, which nobody hears.
const halfFrame = 0.5 / 48000

// Notes is a module's reader as what plays a set (lang.NotePlayer). It is of a
// Reader opened for that, and not of the one that reads for the editor: what it
// is asked depends on what it was asked before.
//
// What it gives is held to what can be, as a reading is. An event that is not
// in its time, or has a name that is no plain word, or a number that cannot be, is
// left out, and that is said in its place, once for each reason since the set was
// run. One of no kind susynth knows is left out in silence. An answer that goes
// back, or gives more than was asked for, is an error.
func Notes(r *Reader) (lang.NotePlayer, error) {
	if !r.plays {
		return nil, fmt.Errorf("the %s module's language gives no notes", r.name)
	}
	return &notes{r: r}, nil
}

type notes struct {
	r    *Reader
	upTo float64 // how far it has given what plays
	// the lines of the set that was taken last, the time it is heard from, and
	// the lines of the one that plays until then
	text, was []string
	from      float64
	said      map[string]bool // why something was left out, since the set was run
}

func (n *notes) Run(run lang.Run) ([]lang.Mistake, error) {
	a, err := n.r.ask(modwire.Question{Ask: modwire.AskRun, Code: run.Code, Play: &modwire.Play{Run: &run}})
	if err != nil {
		return nil, err
	}
	text := strings.Split(run.Code, "\n")
	wrong := mistakesIn(a.Mistakes, len(text), text)
	if len(wrong) < len(a.Mistakes) && !refuses(wrong) && refuses(a.Mistakes) {
		// what refused it is on a line there is not: refused it is, all the same
		wrong = append(wrong, lang.Mistake{Text: "the " + n.r.name + " module's language refuses the set, and does not say where"})
	}
	if !refuses(wrong) {
		n.text, n.was, n.from, n.said = text, n.text, max(run.At, n.upTo), nil
	}
	return wrong, nil
}

func refuses(ms []lang.Mistake) bool {
	for _, m := range ms {
		if !m.Warning {
			return true
		}
	}
	return false
}

func (n *notes) Until(to float64, most int) (lang.Given, error) {
	a, err := n.r.ask(modwire.Question{Ask: modwire.AskUntil, Play: &modwire.Play{To: to, Most: most}})
	switch {
	case err != nil:
		return lang.Given{}, err
	case a.Given == nil:
		return lang.Given{}, errors.New("it does not say what plays")
	}
	// a number that was written with fewer places than it was asked in is meant to be
	// that one: the end of what was asked for, and the end of what was given before
	full := most > 0 && len(a.Given.Events) >= most
	switch upTo := a.Given.UpTo; {
	case upTo > to && upTo-to <= halfFrame, upTo < to && to-upTo <= halfFrame && !full:
		a.Given.UpTo = to
	case upTo < n.upTo && n.upTo-upTo <= halfFrame:
		a.Given.UpTo = min(n.upTo, to)
	}
	switch {
	case len(a.Given.Events) > maxGiven || most > 0 && len(a.Given.Events) > most:
		return lang.Given{}, errors.New("it gives more at once than it was asked for")
	case a.Given.UpTo > to || a.Given.UpTo < min(n.upTo, to):
		return lang.Given{}, fmt.Errorf("asked for what plays until %g, it gives it until %g", to, a.Given.UpTo)
	}
	out, last := lang.Given{UpTo: a.Given.UpTo}, n.upTo
	for _, e := range a.Given.Events {
		if e.At < last && last-e.At <= halfFrame {
			e.At = last
		} else if e.At > to && e.At-to <= halfFrame {
			e.At = math.Nextafter(to, 0)
		}
		// at UpTo itself there may be more to come (lang.Given)
		got, ok, why := e, false, reason{}
		switch {
		case e.At < last:
			why = because("it is given after one of a later time")
		case e.At > a.Given.UpTo || e.At >= to:
			why = because("it is of a time past what is given (up_to), or was asked for (to)")
		default:
			got, ok, why = n.event(e)
			last = e.At
		}
		if why.kind != "" && slices.Contains(knownKinds, e.Kind) && !n.said[why.kind] {
			if n.said == nil {
				n.said = map[string]bool{}
			}
			n.said[why.kind] = true
			what := "a note is left out"
			switch {
			case ok:
				what = "some of a note's options are left out"
			case e.Kind != lang.EventNote:
				what = "an event (" + e.Kind + ") is left out"
			}
			said := lang.Event{At: last, Kind: lang.EventMistake, Text: what + ": " + why.text}
			if text := n.textAt(last); e.Line >= 1 && e.Line <= len(text) {
				said.Line = e.Line
			}
			out.Events = append(out.Events, said)
		}
		if ok {
			out.Events = append(out.Events, got)
		}
	}
	n.upTo = max(n.upTo, out.UpTo)
	return out, nil
}

// reason is why something is left out: the kind of reason it is, which is said once, and
// as it is said the first time, with the number that was wrong.
type reason struct{ kind, text string }

func because(format string, a ...any) reason {
	kind := format
	if format == "%s" {
		kind = fmt.Sprint(a...)
	}
	return reason{kind, fmt.Sprintf(format, a...)}
}

// knownKinds are the kinds of event susynth does something with.
var knownKinds = []string{lang.EventNote, lang.EventTempo, lang.EventSaid, lang.EventMistake, lang.EventEffect,
	lang.EventEffectEnd, lang.EventChange, lang.EventMIDI, lang.EventOSC}

// textAt are the lines of the set that is heard at a time.
func (n *notes) textAt(at float64) []string {
	if at < n.from {
		return n.was
	}
	return n.text
}

// event is an event with what of it can be, whether it is one, and why it, or some of
// it, is not taken (none: all is, or it is of a kind that is not known).
func (n *notes) event(e lang.Event) (_ lang.Event, ok bool, why reason) {
	out := lang.Event{At: e.At, Kind: e.Kind}
	if name(e.Part) {
		out.Part = e.Part
	}
	text := n.textAt(e.At)
	if e.Line >= 1 && e.Line <= len(text) {
		out.Line = e.Line
		if width := utf8.RuneCountInString(text[e.Line-1]); e.From >= 0 && e.From < e.To && e.To <= width {
			out.From, out.To = e.From, e.To
		}
	}
	left := func(format string, a ...any) (lang.Event, bool, reason) { return out, false, because(format, a...) }
	named := func(what, s string) string {
		switch {
		case len(s) > maxText:
			return fmt.Sprintf("%s is longer than %d bytes", what, maxText)
		case !name(s):
			return what + " has characters that are not plain ones"
		}
		return ""
	}
	numbered := func(n int64) bool { return n >= 0 && n < maxID }
	options := func() {
		if len(e.Options) > maxOptions {
			why = because("it has %d options, and %d are the most", len(e.Options), maxOptions)
		}
		for _, o := range e.Options[:min(len(e.Options), maxOptions)] {
			if o.Name == "" {
				why = because("an option has no name")
				continue
			} else if wrong := named("an option's name", o.Name); wrong != "" {
				why = because("%s", wrong)
				continue
			}
			if o.Type == "" && o.Text != "" { // as in a cue's values
				o.Type = lang.OptionText
			}
			switch o.Type {
			case "":
			case lang.OptionText:
				if wrong := named("the text of the option "+o.Name, o.Text); wrong != "" {
					why = because("%s", wrong)
					continue
				}
				o.Value = 0
			default: // one that is not known here is no number
				continue
			}
			out.Options = append(out.Options, o)
		}
	}
	if !numbered(e.ID) || !numbered(e.Into) {
		return left("its id or into is not from 1 to 2 to the 40th less 1")
	}
	switch e.Kind {
	case lang.EventNote:
		if wrong := cmp.Or(named("its voice", e.Voice), named("its drum", e.Drum)); wrong != "" {
			return left("%s", wrong)
		}
		switch {
		case !within(e.Pitch, -maxPitch, maxPitch):
			return left("its pitch is %g, and one is from -%d to %d", e.Pitch, maxPitch, maxPitch)
		case !within(e.Level, 0, 1):
			return left("its level is %g, and one is above 0 and up to 1", e.Level)
		case !within(e.Length, 0, maxLength):
			return left("its length is %g s, and one is from 0 to %d", e.Length, maxLength)
		}
		out.Voice, out.Drum, out.Pitch, out.Level, out.Length = e.Voice, e.Drum, e.Pitch, e.Level, e.Length
		options()
		out.ID, out.Into = e.ID, e.Into
		return out, true, why
	case lang.EventEffect:
		if e.ID == 0 || e.Voice == "" {
			return left("it has no id, or no name (voice)")
		} else if wrong := named("its name (voice)", e.Voice); wrong != "" {
			return left("%s", wrong)
		}
		options()
		out.Voice, out.ID, out.Into = e.Voice, e.ID, e.Into
		return out, true, why
	case lang.EventEffectEnd:
		if out.ID = e.ID; e.ID == 0 {
			return left("it has no id")
		}
		return out, true, reason{}
	case lang.EventChange:
		options()
		if out.ID = e.ID; e.ID == 0 {
			return left("it has no id")
		}
		return out, len(out.Options) > 0, why // with none that is known it changes nothing
	case lang.EventMIDI, lang.EventOSC: // whoever plays it looks at what is in it (lang.Event.SentWrong)
		out.Port, out.Text, out.Bytes, out.Values = plainText(e.Port), e.Text, e.Bytes, e.Values
		return out, true, why
	case lang.EventTempo:
		if out.Tempo = e.Tempo; within(e.Beats, 0, maxBar) {
			out.Beats = e.Beats
		}
		if least, most := n.r.desc.MinTempo, n.r.desc.MaxTempo; !within(e.Tempo, least, most) {
			return left("its tempo is %g, and the language says it has them from %g to %g", e.Tempo, least, most)
		}
		return out, true, reason{}
	case lang.EventSaid, lang.EventMistake:
		out.Text = plainText(e.Text)
		return out, true, why
	}
	return out, false, reason{}
}

// name reports whether s is no name, or one that can be: plain, and not longer
// than is shown.
func name(s string) bool { return len(s) <= maxText && plainText(s) == s }

func within(x, least, most float64) bool { return x >= least && x <= most }

func (n *notes) Came(c lang.Came) error {
	_, err := n.r.ask(modwire.Question{Ask: modwire.AskCame, Play: &modwire.Play{Came: &c}})
	return err
}

func (n *notes) Stop(at float64, part string) error {
	_, err := n.r.ask(modwire.Question{Ask: modwire.AskStop, Part: part, Play: &modwire.Play{At: at}})
	return err
}
