package runner

import "github.com/CurtisD4q/susynth/kit/lang"

// Plain is the lang.Conductor of a language that has none of its own:
// a set of it plays as it is written. Nothing is made ready, nothing is
// split among engines, and a set mixed out is not kept beside the new one.
// Version is the one version there is of its engine.
type Plain struct{ Version string }

func (p Plain) VersionOf(string) string                      { return p.Version }
func (Plain) OwnSound() string                               { return "" }
func (Plain) Explain(_ string, _, _ int, said string) string { return said }
func (Plain) Failed(_, said string) string                   { return said }
func (Plain) Ready(a lang.Asked, _ []lang.Tried) lang.Ready {
	return lang.Ready{Readied: lang.Readied{Made: true, Code: a.Code, Section: a.Section, At: a.At, Key: a.Key}, Played: a.Code}
}
func (Plain) Rescore(set, section string, key int, _, at float64, _ lang.Readied, _ float64) lang.Readied {
	return lang.Readied{Made: true, Code: set, Section: section, At: at, Key: key}
}
func (Plain) Fresh(_, _ lang.Readied) bool                    { return false }
func (Plain) Begun(p lang.Readied, beat float64) lang.Readied { p.At = beat; return p }
func (Plain) Steps(lang.Readied, float64) []lang.PartSteps    { return nil }
func (Plain) Variant(set string, _ lang.Readied, _ int, _ float64, _ []string, _ int) string {
	return set
}
func (Plain) WithOld(code, _ string, _ float64) string { return code }
func (Plain) OldNames(heard []string) []string         { return heard }
func (Plain) OldPart(string) (string, bool)            { return "", false }
func (Plain) Split(code string, engines int, _ []string, _ []int) ([]string, []string, []int) {
	return append([]string{code}, make([]string, max(engines, 1)-1)...), nil, nil
}
func (Plain) Samples(string) []lang.SampleUse                 { return nil }
func (Plain) RenameSamples(code string, _, _ []string) string { return code }
func (Plain) Sings(string, string) []string                   { return nil }
func (Plain) Pitches(string, string) []int                    { return nil }
func (Plain) Expands(string) bool                             { return false }
