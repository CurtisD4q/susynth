// The two modules that susynth's tests keep as files (internal/frozen): the kit's
// example that gives notes, as a reader in the sandbox and as a helper that is all
// three, a language, voices and an effect. Built with the tag strange, each says
// things in every place that no susynth knows.
package main

import (
	"bytes"
	"context"
	"strconv"
	"strings"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// language is rounds with an option that is a text: vowel 1 crosses as "a", and any
// other as "o". What it says that begins with midi or osc is sent: say midi 144 60 100.
type language struct{ *rounds.Player }

func (l language) Until(to float64, most int) (lang.Given, error) {
	g, err := l.Player.Until(to, most)
	for i, e := range g.Events {
		if e.Kind == lang.EventSaid {
			g.Events[i] = sent(e)
			continue
		}
		for j, o := range e.Options {
			if o.Name != "vowel" {
				continue
			}
			text := "o"
			if o.Value == 1 {
				text = "a"
			}
			g.Events[i].Options = append([]lang.Option(nil), e.Options...)
			g.Events[i].Options[j] = lang.Option{Name: o.Name, Type: lang.OptionText, Text: text}
		}
	}
	return g, err
}

func sent(e lang.Event) lang.Event {
	w := strings.Fields(e.Text)
	switch {
	case len(w) > 1 && w[0] == "midi":
		e.Kind, e.Text, e.Port = lang.EventMIDI, "", "a synth"
		for _, x := range w[1:] {
			n, _ := strconv.Atoi(x)
			e.Bytes = append(e.Bytes, n)
		}
	case len(w) > 1 && w[0] == "osc":
		e.Kind, e.Text, e.Port = lang.EventOSC, w[1], "127.0.0.1:9000"
		for _, x := range w[2:] {
			v := lang.Value{Type: lang.ValueText, Text: x}
			if n, err := strconv.ParseFloat(x, 64); err == nil {
				v = lang.Value{Number: n}
			}
			e.Values = append(e.Values, v)
		}
		e.Values = append(e.Values, lang.Value{Type: lang.ValueInt, Number: 3}, lang.Value{Type: lang.ValueTrue})
	}
	return e
}

// copyOf is a copy of the language in the helper.
type copyOf struct{ language }

func (c copyOf) Ask(_ context.Context, q []byte) ([]byte, error) {
	if bytes.Contains(q, []byte("# stops")) { // an answer that is not one line: the copy is ended for it
		return []byte("{\n}"), nil
	}
	return modwire.Reply(c.language, q), nil
}
func (copyOf) Close() {}
