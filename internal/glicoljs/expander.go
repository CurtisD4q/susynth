package glicoljs

import "github.com/CurtisD4q/susynth/kit/lang"

// Expander is Run as whoever runs a language's engines asks for it
// (lang.Expander): in plain data, with the seed given.
var Expander lang.Expander = expander{}

type expander struct{}

func (expander) Expand(code string, samples []string, seed int64) lang.Expanded {
	res := RunSeeded(code, samples, uint64(seed))
	out := lang.Expanded{Code: res.Code}
	for _, n := range res.Notes {
		out.Said = append(out.Said, lang.ExpandSaid{Line: n.Line, Warn: n.Warn, Text: n.Text})
	}
	for _, w := range res.Wants {
		out.Wants = append(out.Wants, lang.ExpandWant{Name: w.Name, URL: w.URL, Line: w.Line})
	}
	if m := res.Map; m != nil {
		out.Moved.Lines = m.lines
		for _, e := range m.edits {
			out.Moved.Pieces = append(out.Moved.Pieces, lang.MovedPiece{
				Out0: lang.Pos(e.out0), Out1: lang.Pos(e.out1), In0: lang.Pos(e.in0), In1: lang.Pos(e.in1),
			})
		}
	}
	return out
}
