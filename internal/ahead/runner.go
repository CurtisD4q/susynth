package ahead

import (
	"errors"

	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Runner is a language that gives its notes ahead of time, as the
// sequencer runs a language: reader reads its sets, open starts what
// plays them, and each part of a set is given a track, on which the
// program's own voices play its notes. A set of it plays as it is
// written.
func Runner(reader lang.Reader, open Open, o Options) runner.Runner {
	if o.Parts == nil {
		o.Parts = func(code string) []string {
			var names []string
			for _, p := range reader.Read(code).Parts {
				names = append(names, p.Name)
			}
			return names
		}
	}
	if o.Uses == nil {
		o.Uses = func(code string) []string { return reader.Read(code).Samples }
	}
	return runner.Conducted(runner.Conduct{
		Reader:    reader,
		Conductor: runner.Plain{Version: reader.Describe().Version},
		Engine:    Engine(open, o),
		Voices:    o.Sound != nil,
		Notes:     true,
		Refused: func(err error) (line, col int, text string, ok bool) {
			var r *Refused
			if !errors.As(err, &r) {
				return 0, 0, "", false
			}
			if len(r.Mistakes) == 0 {
				return 0, 0, "refused", true
			}
			for _, m := range r.Mistakes {
				if !m.Warning {
					return m.Line, 0, m.Text, true
				}
			}
			return r.Mistakes[0].Line, 0, r.Mistakes[0].Text, true
		},
	})
}
