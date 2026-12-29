// The two modules that susynth's tests keep as files (internal/frozen): the kit's
// example that gives notes, as a reader in the sandbox and as a helper that is all
// three, a language, voices and an effect. Built with the tag strange, each says
// things in every place that no susynth knows.
package main

import (
	"context"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// language is rounds with an option that is a text: vowel 1 crosses as "a", and any
// other as "o".
type language struct{ *rounds.Player }

func (l language) Until(to float64, most int) (lang.Given, error) {
	g, err := l.Player.Until(to, most)
	for i, e := range g.Events {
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

// copyOf is a copy of the language in the helper.
type copyOf struct{ language }

func (c copyOf) Ask(_ context.Context, q []byte) ([]byte, error) {
	return modwire.Reply(c.language, q), nil
}
func (copyOf) Close() {}
