package modhost

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// The bounds on the notes a module gives.
const (
	maxGiven   = 8192  // the events of one answer
	maxBar     = 1000  // the beats of a bar
	maxOptions = 200   // the options of one note
	maxPitch   = 1000  // a pitch, and as far below 0
	maxLength  = 86400 // how long a note is held, in seconds
)

// Notes is a module's reader as what plays a set (lang.NotePlayer). It is of a
// Reader opened for that, and not of the one that reads for the editor: what it
// is asked depends on what it was asked before.
//
// What it gives is held to what can be, as a reading is. An event that is not
// in its time, or is of no kind susynth knows, or has a name that is no plain
// word, is left out; an answer that goes back, or gives more than was asked for,
// is an error.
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
		n.text, n.was, n.from = text, n.text, max(run.At, n.upTo)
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
	case len(a.Given.Events) > maxGiven || most > 0 && len(a.Given.Events) > most:
		return lang.Given{}, errors.New("it gives more at once than it was asked for")
	case a.Given.UpTo > to || a.Given.UpTo < min(n.upTo, to):
		return lang.Given{}, fmt.Errorf("asked for what plays until %g, it gives it until %g", to, a.Given.UpTo)
	}
	out, last := lang.Given{UpTo: a.Given.UpTo}, n.upTo
	for _, e := range a.Given.Events {
		// at UpTo itself there may be more to come (lang.Given)
		if e.At < last || e.At > a.Given.UpTo || e.At >= to {
			continue
		}
		if e, ok := n.event(e); ok {
			out.Events, last = append(out.Events, e), e.At
		}
	}
	n.upTo = max(n.upTo, out.UpTo)
	return out, nil
}

// event is an event with what of it can be, and whether it is one.
func (n *notes) event(e lang.Event) (lang.Event, bool) {
	out := lang.Event{At: e.At, Kind: e.Kind}
	if name(e.Part) {
		out.Part = e.Part
	}
	text := n.text
	if e.At < n.from {
		text = n.was
	}
	if e.Line >= 1 && e.Line <= len(text) {
		out.Line = e.Line
		if width := utf8.RuneCountInString(text[e.Line-1]); e.From >= 0 && e.From < e.To && e.To <= width {
			out.From, out.To = e.From, e.To
		}
	}
	numbered := func(n int64) bool { return n >= 0 && n < 1<<40 }
	options := func() {
		for _, o := range e.Options[:min(len(e.Options), maxOptions)] {
			if o.Name == "" || !name(o.Name) {
				continue
			}
			switch o.Type {
			case "":
				o.Text = ""
			case lang.OptionText:
				if o.Value = 0; !name(o.Text) {
					continue
				}
			default: // one that is not known here is no number
				continue
			}
			out.Options = append(out.Options, o)
		}
	}
	if !numbered(e.ID) || !numbered(e.Into) {
		return out, false
	}
	switch e.Kind {
	case lang.EventNote:
		if !name(e.Voice) || !name(e.Drum) || !within(e.Pitch, -maxPitch, maxPitch) || !within(e.Level, 0, 1) || !within(e.Length, 0, maxLength) {
			return out, false
		}
		out.Voice, out.Drum, out.Pitch, out.Level, out.Length = e.Voice, e.Drum, e.Pitch, e.Level, e.Length
		options()
		out.ID, out.Into = e.ID, e.Into
		return out, true
	case lang.EventEffect:
		if e.ID == 0 || e.Voice == "" || !name(e.Voice) {
			return out, false
		}
		options()
		out.Voice, out.ID, out.Into = e.Voice, e.ID, e.Into
		return out, true
	case lang.EventEffectEnd:
		out.ID = e.ID
		return out, e.ID != 0
	case lang.EventChange:
		options()
		out.ID = e.ID
		return out, e.ID != 0 && len(out.Options) > 0
	case lang.EventMIDI, lang.EventOSC: // whoever plays it looks at what is in it (lang.Event.SentWrong)
		out.Port, out.Text, out.Bytes, out.Values = plainText(e.Port), e.Text, e.Bytes, e.Values
		return out, true
	case lang.EventTempo:
		if out.Tempo = e.Tempo; within(e.Beats, 0, maxBar) {
			out.Beats = e.Beats
		}
		return out, within(e.Tempo, n.r.desc.MinTempo, n.r.desc.MaxTempo)
	case lang.EventSaid, lang.EventMistake:
		out.Text = plainText(e.Text)
		return out, true
	}
	return out, false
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
