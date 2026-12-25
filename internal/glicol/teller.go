package glicol

import "github.com/CurtisD4q/susynth/kit/lang"

// What Glicol says of a set's chains beyond their names (lang.SetTeller):
// what the song model asks of a Glicol set it was not given by Glicol
// itself (a Glicol that is a module).
type teller struct{}

func (teller) Missing(code, name string) string { return chainMissing(name) }

func (teller) OwnWords(code, name string) string {
	if own := Parse(code).Own; own != nil {
		return own(name)
	}
	return ""
}

func (teller) Settable(code, name string) bool {
	s := Parse(code)
	return s.Settable != nil && s.Settable(name)
}

func (teller) CanKey(code string, semitones int) string {
	if can := Parse(code).CanKey; can != nil {
		return can(semitones)
	}
	return ""
}

var _ lang.SetTeller = teller{}
