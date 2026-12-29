package modhost

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/modwire"
	"github.com/CurtisD4q/susynth/kit/score"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// A module's reader asked how its sets are made ready for an engine
// (lang.Conductor), and what runs a set's own programs (lang.Expander).
// What it answers goes to an engine and to the person: code is kept to
// text of a bounded length, what it says to plain lines, and the numbers
// to what they count. A reader that gives no answer leaves the set as it
// is written. None of this is asked on the thread that renders.

// The bounds on what a conductor answers.
const (
	maxPlayed = 8 << 20 // code for an engine, in bytes
	maxState  = 8 << 20 // what a language keeps of a set made ready
	maxSaid   = 4000    // what it says of one thing, in characters
	maxParts  = 4096    // parts, engines, voices, samples, pieces
	maxBeat   = 1e9     // a beat, or a number of them: years of playing
	maxSpeed  = 1e5     // how many times a bar a part's steps go round
)

// upTo reports whether x is a number from low to high: not one that is
// not a number, nor one without end.
func upTo(x, low, high float64) bool { return x >= low && x <= high }

// played is code a reader gives for an engine: text, of a bounded length.
func played(s string) (string, bool) {
	if len(s) > maxPlayed || !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return "", false
	}
	return s, true
}

// saidText is what a reader says of a set, in lines of plain characters.
func saidText(s string) string {
	var b strings.Builder
	n := 0
	for _, c := range s {
		if n == maxSaid {
			b.WriteRune('…')
			break
		}
		if c != '\n' && c != '\t' && !unicode.IsPrint(c) {
			continue
		}
		b.WriteRune(c)
		n++
	}
	return b.String()
}

// sampleName reports whether s is a name a sample may be fetched under:
// lower-case letters, digits and _, 31 at most.
func sampleName(s string) bool {
	for i, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' && i > 0) {
			return false
		}
	}
	return s != "" && len(s) <= 31
}

// readied is a set made ready as a reader gives it, and whether it is one.
func readied(r *lang.Readied) (lang.Readied, bool) {
	if r == nil || !r.Made || len(r.State) > maxState || !utf8.ValidString(r.State) {
		return lang.Readied{}, false
	}
	// the beat it counts from is asked back of it, and the key is the one
	// a section may have
	if !upTo(r.At, -maxBeat, maxBeat) || r.Key < -songmodel.MaxKey || r.Key > songmodel.MaxKey {
		return lang.Readied{}, false
	}
	code, ok := played(r.Code)
	if !ok {
		return lang.Readied{}, false
	}
	out := *r
	out.Code, out.Section = code, plainText(r.Section)
	return out, true
}

func conduct(a modwire.Answer) modwire.Conducted {
	if a.Conducted == nil {
		return modwire.Conducted{}
	}
	return *a.Conducted
}

type conductor struct{ *Reader }

func (c conductor) text(q modwire.Question, kept bool) string {
	var a modwire.Answer
	var err error
	if kept {
		a, err = c.once(q)
	} else {
		a, err = c.again(q)
	}
	if err != nil {
		return ""
	}
	return a.Text
}

func (c conductor) VersionOf(code string) string {
	v := c.text(modwire.Question{Ask: modwire.AskVersionOf, Code: code}, false)
	if plainText(v) != v || len(v) > 40 {
		return ""
	}
	return v
}

func (c conductor) OwnSound() string {
	return plainText(c.text(modwire.Question{Ask: modwire.AskOwnSound}, true))
}

func (c conductor) Explain(code string, line, col int, said string) string {
	return saidText(c.text(modwire.Question{Ask: modwire.AskExplain, Code: code, Line: line, Col: col, Conduct: &modwire.Conduct{Said: said}}, false))
}

func (c conductor) Failed(version, said string) string {
	return saidText(c.text(modwire.Question{Ask: modwire.AskFailed, Conduct: &modwire.Conduct{Version: version, Said: said}}, false))
}

func (c conductor) Ready(a lang.Asked, tried []lang.Tried) lang.Ready {
	got, err := c.ask(modwire.Question{Ask: modwire.AskReady, Conduct: &modwire.Conduct{Asked: &a, Tried: tried}})
	g := conduct(got).Ready
	if err != nil || g == nil {
		return lang.Ready{}
	}
	if g.Try != "" {
		try, ok := played(g.Try)
		if !ok {
			return lang.Ready{}
		}
		return lang.Ready{Try: try}
	}
	r, ok := readied(&g.Readied)
	code, fits := played(g.Played)
	if !ok || !fits {
		return lang.Ready{}
	}
	out := lang.Ready{Readied: r, Played: code}
	for _, v := range g.Voices {
		if v != "" && plainText(v) == v && len(out.Voices) < maxParts {
			out.Voices = append(out.Voices, v)
		}
	}
	for _, s := range g.Said {
		if len(out.Said) < maxParts {
			out.Said = append(out.Said, lang.Remark{Text: saidText(s.Text), Warn: s.Warn})
		}
	}
	return out
}

func (c conductor) Rescore(set, section string, key int, bpm, at float64, was lang.Readied, nextBar float64) lang.Readied {
	q := &modwire.Conduct{Section: section, Key: key, BPM: bpm, At: at, NextBar: nextBar}
	if was.Made {
		q.Was = &was
	}
	got, err := c.ask(modwire.Question{Ask: modwire.AskRescore, Code: set, Conduct: q})
	if err != nil {
		return lang.Readied{}
	}
	r, _ := readied(conduct(got).Readied)
	return r
}

func (c conductor) Fresh(p, was lang.Readied) bool {
	q := &modwire.Conduct{Readied: &p}
	if was.Made {
		q.Was = &was
	}
	got, err := c.ask(modwire.Question{Ask: modwire.AskFresh, Conduct: q})
	return err == nil && got.Yes
}

func (c conductor) Begun(p lang.Readied, beat float64) lang.Readied {
	got, err := c.ask(modwire.Question{Ask: modwire.AskBegun, Conduct: &modwire.Conduct{Readied: &p, At: beat}})
	if err != nil {
		return lang.Readied{}
	}
	r, _ := readied(conduct(got).Readied)
	return r
}

// spanIn reports whether a span is a place in code of n lines (line 0:
// nowhere in it).
func spanIn(s lang.Span, n int) bool {
	return s.Line >= 0 && s.Line <= n && s.From >= 0 && s.To >= s.From && s.To <= maxPlayed
}

// stepIn reports whether the numbers of a step are ones a note can have:
// they are how loud, how long and from where an instrument plays it.
func stepIn(s lang.Step) bool {
	return upTo(s.At, -maxBeat, maxBeat) && s.Note >= -maxCount && s.Note <= maxCount &&
		upTo(s.Level, 0, 1) && upTo(s.Beats, 0, maxBeat) && s.From >= 0 && s.From <= 127 && upTo(s.Glide, 0, maxBeat)
}

func (c conductor) Steps(p lang.Readied, bpm float64) []lang.PartSteps {
	got, err := c.again(modwire.Question{Ask: modwire.AskReadiedSteps, Conduct: &modwire.Conduct{Readied: &p, BPM: bpm}})
	if err != nil {
		return nil
	}
	n := lines(p.Code)
	var out []lang.PartSteps
	for _, s := range conduct(got).Steps {
		if s.Part == "" || plainText(s.Part) != s.Part || len(out) == maxParts || len(s.Steps.Steps) > maxCount {
			continue
		}
		st := s.Steps
		st.Steps = make([]lang.Step, 0, len(s.Steps.Steps))
		ok := spanIn(st.Name, n) && upTo(st.Speed, 0, maxSpeed)
		st.Name.Text = plainText(st.Name.Text)
		for _, step := range s.Steps.Steps {
			if !spanIn(step.Span, n) || !stepIn(step) {
				ok = false
				break
			}
			step.Span.Text, step.Word = plainText(step.Span.Text), plainText(step.Word)
			st.Steps = append(st.Steps, step)
		}
		if !ok {
			continue
		}
		if s.Steps.Steps == nil {
			st.Steps = nil
		}
		out = append(out, lang.PartSteps{Part: s.Part, Steps: st})
	}
	return out
}

func (c conductor) code(q modwire.Question, or string) string {
	got, err := c.ask(q)
	if err != nil {
		return or
	}
	code, ok := played(got.Text)
	if !ok {
		return or
	}
	return code
}

func (c conductor) Variant(set string, p lang.Readied, key int, bpm float64, voices []string, buses int) string {
	return c.code(modwire.Question{Ask: modwire.AskVariant, Code: set, Names: voices, Conduct: &modwire.Conduct{Readied: &p, Key: key, BPM: bpm, Buses: buses}}, p.Code)
}

func (c conductor) WithOld(code, old string, oldBPM float64) string {
	return c.code(modwire.Question{Ask: modwire.AskWithOld, Code: code, Conduct: &modwire.Conduct{Old: old, BPM: oldBPM}}, code)
}

// turner is a reader that says it can turn a set's parts (lang.Turner).
type turner struct{ *Reader }

func (t turner) Turned(p lang.Readied, code string, parts []string, on []float64) (string, []string, []float64) {
	got, err := t.ask(modwire.Question{Ask: modwire.AskTurned, Code: code, Names: parts, Conduct: &modwire.Conduct{Readied: &p, On: on}})
	by := conduct(got).By
	out, ok := played(got.Text)
	if err != nil || !ok || out == "" || len(got.Names) != len(by) || len(by) > maxParts {
		return code, nil, nil
	}
	for i, n := range got.Names {
		if plainText(n) != n || !upTo(by[i], 0, 1) {
			return code, nil, nil
		}
	}
	return out, got.Names, by
}

func (c conductor) OldNames(heard []string) []string {
	got, err := c.again(modwire.Question{Ask: modwire.AskOldNames, Names: heard})
	if err != nil || len(got.Names) != len(heard) {
		return nil
	}
	out := make([]string, len(heard))
	for i, n := range got.Names {
		if plainText(n) == n {
			out[i] = n
		}
	}
	return out
}

func (c conductor) OldPart(part string) (string, bool) {
	got, err := c.again(modwire.Question{Ask: modwire.AskOldPart, Part: part})
	if err != nil || !got.Yes || plainText(got.Text) != got.Text {
		return part, false
	}
	return got.Text, true
}

func (c conductor) Split(code string, engines int, homeParts []string, homeIn []int) ([]string, []string, []int) {
	got, err := c.ask(modwire.Question{Ask: modwire.AskSplit, Code: code, Names: homeParts, Conduct: &modwire.Conduct{Engines: engines, Homed: homeParts != nil, Homes: homeIn}})
	g := conduct(got)
	if err != nil || len(g.Parts) != max(engines, 1) || len(got.Names) != len(g.Homes) || len(got.Names) > maxParts {
		return nil, nil, nil
	}
	parts := make([]string, len(g.Parts))
	for i, p := range g.Parts {
		code, ok := played(p)
		if !ok {
			return nil, nil, nil
		}
		parts[i] = code
	}
	for i, n := range got.Names {
		if n == "" || plainText(n) != n || g.Homes[i] < 0 || g.Homes[i] >= len(parts) {
			return nil, nil, nil
		}
	}
	return parts, got.Names, g.Homes
}

func (c conductor) Samples(code string) []lang.SampleUse {
	got, err := c.again(modwire.Question{Ask: modwire.AskSamples, Code: code})
	if err != nil {
		return nil
	}
	n := lines(code)
	var out []lang.SampleUse
	for _, u := range conduct(got).Uses {
		if u.Name != "" && plainText(u.Name) == u.Name && u.Line >= 1 && u.Line <= n && len(out) < maxParts {
			out = append(out, u)
		}
	}
	return out
}

func (c conductor) RenameSamples(code string, from, to []string) string {
	return c.code(modwire.Question{Ask: modwire.AskRenameSamples, Code: code, Names: from, Conduct: &modwire.Conduct{To: to}}, code)
}

func (c conductor) Sings(code, part string) []string {
	got, err := c.again(modwire.Question{Ask: modwire.AskSings, Code: code, Part: part})
	if err != nil || len(got.Names) > maxCount {
		return nil
	}
	var out []string
	for _, w := range got.Names {
		out = append(out, plainText(w))
	}
	return out
}

func (c conductor) Pitches(code, part string) []int {
	got, err := c.again(modwire.Question{Ask: modwire.AskPitches, Code: code, Part: part})
	if err != nil || len(got.Ints) > maxCount {
		return nil
	}
	return got.Ints
}

func (c conductor) Expands(code string) bool {
	got, err := c.again(modwire.Question{Ask: modwire.AskExpands, Code: code})
	return err == nil && got.Yes
}

type expander struct{ *Reader }

// Expand asks the reader to run the code's own programs. A reader that
// gives no answer leaves the code as it is written, and says so.
func (x expander) Expand(code string, samples []string, seed int64) lang.Expanded {
	fail := func(why string) lang.Expanded {
		return lang.Expanded{Code: code, Said: []lang.ExpandSaid{{Warn: true, Text: "the set's own program is not run: " + why}}}
	}
	got, err := x.ask(modwire.Question{Ask: modwire.AskExpand, Code: code, Names: samples, Conduct: &modwire.Conduct{Seed: seed}})
	if err != nil {
		return fail(err.Error())
	}
	g := conduct(got).Expanded
	if g == nil {
		return fail("the module gave no answer")
	}
	out, ok := played(g.Code)
	if !ok || len(g.Said) > maxParts || len(g.Wants) > maxParts || len(g.Moved.Pieces) > maxParts {
		return fail("the module's answer is not code")
	}
	n := lines(code)
	res := lang.Expanded{Code: out}
	for _, s := range g.Said {
		res.Said = append(res.Said, lang.ExpandSaid{Line: min(max(s.Line, 0), n), Warn: s.Warn, Text: saidText(s.Text)})
	}
	for _, w := range g.Wants {
		// the name is to be a file's, and the address is to be asked for:
		// neither is taken on the module's word (internal/live holds them
		// to the same before it uses them)
		if !sampleName(w.Name) || len(w.URL) > 2048 || plainText(w.URL) != w.URL {
			res.Said = append(res.Said, lang.ExpandSaid{Line: min(max(w.Line, 0), n), Warn: true, Text: "a sample the set asks for is not fetched: its name, or its address, is not one"})
			continue
		}
		res.Wants = append(res.Wants, lang.ExpandWant{Name: w.Name, URL: w.URL, Line: min(max(w.Line, 0), n)})
	}
	if g.Moved.Ran() {
		// where its places were written is told of the code that was given
		res.Moved.Lines = strings.Split(code, "\n")
		for _, p := range g.Moved.Pieces {
			for _, at := range []lang.Pos{p.Out0, p.Out1, p.In0, p.In1} {
				if at.Line < 1 || at.Col < 0 || at.Line > maxCount || at.Col > maxPlayed {
					return fail("the module's answer is not code")
				}
			}
			if p.In0.Line > n || p.In1.Line > n {
				return fail("the module's answer is not code")
			}
			res.Moved.Pieces = append(res.Moved.Pieces, p)
		}
	}
	return res
}

// teller is a Reader that answers lang.SetTeller.
type teller struct{ *Reader }

func (t teller) said(q modwire.Question) string {
	a, err := t.again(q)
	if err != nil {
		return ""
	}
	return plainText(a.Text)
}

func (t teller) Missing(code, name string) string {
	return t.said(modwire.Question{Ask: modwire.AskMissing, Code: code, Name: name})
}

func (t teller) OwnWords(code, name string) string {
	a, err := t.again(modwire.Question{Ask: modwire.AskOwnWords, Code: code, Name: name})
	if err != nil {
		return ""
	}
	return saidText(a.Text)
}

func (t teller) Settable(code, name string) bool {
	a, err := t.again(modwire.Question{Ask: modwire.AskSettable, Code: code, Name: name})
	return err == nil && a.Yes
}

func (t teller) CanKey(code string, semitones int) string {
	return t.said(modwire.Question{Ask: modwire.AskCanKey, Code: code, N: semitones})
}

// setWriter is a Reader that answers lang.SetWriter.
type setWriter struct{ *Reader }

// written is a set a reader wrote from a plan, and the part of the plan
// each of its parts is.
func (w setWriter) written(q modwire.Question) (string, []lang.PartOf, error) {
	got, err := w.ask(q)
	if err != nil {
		return "", nil, err
	}
	g := conduct(got)
	if g.Failed != "" {
		return "", nil, errors.New(saidText(g.Failed))
	}
	code, ok := played(got.Text)
	if !ok || len(g.PartsOf) > maxParts {
		return "", nil, errors.New("what the module wrote is not a set")
	}
	var parts []lang.PartOf
	for _, p := range g.PartsOf {
		if p.Part != "" && plainText(p.Part) == p.Part && plainText(p.Of) == p.Of {
			parts = append(parts, p)
		}
	}
	return code, parts, nil
}

func (w setWriter) FromPlan(plan string) (string, []lang.PartOf, error) {
	return w.written(modwire.Question{Ask: modwire.AskFromPlan, Conduct: &modwire.Conduct{Plan: plan}})
}

func (w setWriter) AddPart(code, plan, name string, over bool) (string, []lang.PartOf, error) {
	return w.written(modwire.Question{Ask: modwire.AskAddPart, Code: code, Name: name, Conduct: &modwire.Conduct{Plan: plan, Over: over}})
}

func (w setWriter) DocInstruments(d score.Doc) []string {
	got, err := w.ask(modwire.Question{Ask: modwire.AskDocInstruments, Conduct: &modwire.Conduct{Doc: &d}})
	if err != nil {
		return nil
	}
	return names(got.Names)
}

func (w setWriter) FromDoc(d score.Doc, title string, has []string) string {
	got, err := w.ask(modwire.Question{Ask: modwire.AskFromDoc, Names: has, Conduct: &modwire.Conduct{Doc: &d, Title: title}})
	if err != nil {
		return ""
	}
	code, _ := played(got.Text)
	return code
}

func (w setWriter) ChordsFor(name, label, plays, hits string, chords [][]int) string {
	got, err := w.ask(modwire.Question{Ask: modwire.AskChordsFor, Name: name, Label: label, Chords: chords, Conduct: &modwire.Conduct{Plays: plays, Hits: hits}})
	if err != nil {
		return ""
	}
	return codeText(got.Text)
}
