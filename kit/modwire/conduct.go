package modwire

import (
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/score"
)

// The questions of lang.Conductor and lang.Expander: what whoever runs a
// language's engines asks to make a set ready for them.
const (
	AskVersionOf     = "version-of"     // Conductor.VersionOf
	AskOwnSound      = "own-sound"      // Conductor.OwnSound
	AskExplain       = "explain"        // Conductor.Explain
	AskFailed        = "failed"         // Conductor.Failed
	AskReady         = "ready"          // Conductor.Ready
	AskRescore       = "rescore"        // Conductor.Rescore
	AskFresh         = "fresh"          // Conductor.Fresh
	AskBegun         = "begun"          // Conductor.Begun
	AskReadiedSteps  = "readied-steps"  // Conductor.Steps
	AskVariant       = "variant"        // Conductor.Variant
	AskWithOld       = "with-old"       // Conductor.WithOld
	AskTurned        = "turned"         // Turner.Turned
	AskOldNames      = "old-names"      // Conductor.OldNames
	AskOldPart       = "old-part"       // Conductor.OldPart
	AskSplit         = "split"          // Conductor.Split
	AskSamples       = "samples"        // Conductor.Samples
	AskRenameSamples = "rename-samples" // Conductor.RenameSamples
	AskSings         = "sings"          // Conductor.Sings
	AskPitches       = "pitches"        // Conductor.Pitches
	AskExpands       = "expands"        // Conductor.Expands
	AskExpand        = "expand"         // Expander.Expand

	// lang.SetTeller
	AskMissing  = "missing"   // SetTeller.Missing
	AskOwnWords = "own-words" // SetTeller.OwnWords
	AskSettable = "settable"  // SetTeller.Settable
	AskCanKey   = "can-key"   // SetTeller.CanKey

	// lang.SetWriter
	AskFromPlan       = "from-plan"       // SetWriter.FromPlan
	AskAddPart        = "add-part"        // SetWriter.AddPart
	AskDocInstruments = "doc-instruments" // SetWriter.DocInstruments
	AskFromDoc        = "from-doc"        // SetWriter.FromDoc
	AskChordsFor      = "chords-for"      // SetWriter.ChordsFor
)

// The abilities they are asked under.
const (
	CanConduct = "conduct" // lang.Conductor
	CanTurn    = "turn"    // lang.Turner
	CanExpand  = "expand"  // lang.Expander
	CanTell    = "tell"    // lang.SetTeller
	CanSets    = "sets"    // lang.SetWriter
)

// Conduct is what a question of a Conductor or an Expander carries beyond
// the code, the part and the names of any question.
type Conduct struct {
	Asked   *lang.Asked   `json:"asked,omitempty"`   // ready
	Tried   []lang.Tried  `json:"tried,omitempty"`   // ready
	Readied *lang.Readied `json:"readied,omitempty"` // the set made ready that is asked about
	Was     *lang.Readied `json:"was,omitempty"`     // rescore, fresh: what plays now
	Section string        `json:"section,omitempty"` // rescore
	Key     int           `json:"key,omitempty"`     // rescore, variant
	BPM     float64       `json:"bpm,omitempty"`     // rescore, readied-steps, variant, with-old (the old set's)
	At      float64       `json:"at,omitempty"`      // rescore; begun: the beat
	NextBar float64       `json:"next_bar,omitempty"`
	Buses   int           `json:"buses,omitempty"`   // variant
	Engines int           `json:"engines,omitempty"` // split
	Homed   bool          `json:"homed,omitempty"`   // split: there are homes (Names, Homes), if none
	Homes   []int         `json:"homes,omitempty"`   // split
	Old     string        `json:"old,omitempty"`     // with-old: the set going out
	On      []float64     `json:"on,omitempty"`      // turned: for each of the question's Names, in beats
	To      []string      `json:"to,omitempty"`      // rename-samples
	Said    string        `json:"said,omitempty"`    // explain, failed: what the engine said
	Version string        `json:"version,omitempty"` // failed
	Seed    int64         `json:"seed,omitempty"`    // expand

	Plan  string     `json:"plan,omitempty"`  // from-plan, add-part: the plan as it is written
	Over  bool       `json:"over,omitempty"`  // add-part
	Doc   *score.Doc `json:"doc,omitempty"`   // doc-instruments, from-doc
	Title string     `json:"title,omitempty"` // from-doc
	Plays string     `json:"plays,omitempty"` // chords-for
	Hits  string     `json:"hits,omitempty"`  // chords-for
}

// Conducted is what an answer to one carries.
type Conducted struct {
	Ready    *lang.Ready      `json:"ready,omitempty"`
	Readied  *lang.Readied    `json:"readied,omitempty"`
	Steps    []lang.PartSteps `json:"steps,omitempty"`
	Parts    []string         `json:"parts,omitempty"` // split: each engine's code
	Homes    []int            `json:"homes,omitempty"` // split
	By       []float64        `json:"by,omitempty"`    // turned: for each of the answer's Names
	Uses     []lang.SampleUse `json:"uses,omitempty"`
	Expanded *lang.Expanded   `json:"expanded,omitempty"`
	PartsOf  []lang.PartOf    `json:"parts_of,omitempty"` // from-plan, add-part
	Failed   string           `json:"failed,omitempty"`   // from-plan, add-part: why it could not be done
}

func readiedOf(r *lang.Readied) lang.Readied {
	if r == nil {
		return lang.Readied{}
	}
	return *r
}

// conduct answers ask if it is a question of a Conductor or an Expander
// that r answers, and reports whether it was.
func conduct(r lang.Reader, ask Question, a *Answer) bool {
	q := ask.Conduct
	if q == nil {
		q = &Conduct{}
	}
	out := &Conducted{}
	if x, ok := lang.As[lang.Expander](r); ok && ask.Ask == AskExpand {
		got := x.Expand(ask.Code, ask.Names, q.Seed)
		out.Expanded = &got
		a.Conducted = out
		return true
	}
	if t, ok := lang.As[lang.SetTeller](r); ok {
		switch ask.Ask {
		case AskMissing:
			a.Text = t.Missing(ask.Code, ask.Name)
			return true
		case AskOwnWords:
			a.Text = t.OwnWords(ask.Code, ask.Name)
			return true
		case AskSettable:
			a.Yes = t.Settable(ask.Code, ask.Name)
			return true
		case AskCanKey:
			a.Text = t.CanKey(ask.Code, ask.N)
			return true
		}
	}
	if w, ok := lang.As[lang.SetWriter](r); ok {
		var err error
		switch ask.Ask {
		case AskFromPlan:
			a.Text, out.PartsOf, err = w.FromPlan(q.Plan)
		case AskAddPart:
			a.Text, out.PartsOf, err = w.AddPart(ask.Code, q.Plan, ask.Name, q.Over)
		case AskDocInstruments:
			if q.Doc == nil {
				return false
			}
			a.Names = w.DocInstruments(*q.Doc)
		case AskFromDoc:
			if q.Doc == nil {
				return false
			}
			a.Text = w.FromDoc(*q.Doc, q.Title, ask.Names)
		case AskChordsFor:
			a.Text = w.ChordsFor(ask.Name, ask.Label, q.Plays, q.Hits, ask.Chords)
		default:
			w = nil
		}
		if w != nil {
			if err != nil {
				// said whole: a command gives it to the person as it is
				a.Text, out.PartsOf, out.Failed = "", nil, err.Error()
			}
			a.Conducted = out
			return true
		}
	}
	if t, ok := lang.As[lang.Turner](r); ok && ask.Ask == AskTurned {
		a.Text, a.Names, out.By = t.Turned(readiedOf(q.Readied), ask.Code, ask.Names, q.On)
		a.Conducted = out
		return true
	}
	c, ok := lang.As[lang.Conductor](r)
	if !ok {
		return false
	}
	switch ask.Ask {
	case AskVersionOf:
		a.Text = c.VersionOf(ask.Code)
	case AskOwnSound:
		a.Text = c.OwnSound()
	case AskExplain:
		a.Text = c.Explain(ask.Code, ask.Line, ask.Col, q.Said)
	case AskFailed:
		a.Text = c.Failed(q.Version, q.Said)
	case AskReady:
		if q.Asked == nil {
			return false
		}
		got := c.Ready(*q.Asked, q.Tried)
		out.Ready = &got
	case AskRescore:
		got := c.Rescore(ask.Code, q.Section, q.Key, q.BPM, q.At, readiedOf(q.Was), q.NextBar)
		out.Readied = &got
	case AskFresh:
		a.Yes = c.Fresh(readiedOf(q.Readied), readiedOf(q.Was))
	case AskBegun:
		got := c.Begun(readiedOf(q.Readied), q.At)
		out.Readied = &got
	case AskReadiedSteps:
		out.Steps = c.Steps(readiedOf(q.Readied), q.BPM)
	case AskVariant:
		a.Text = c.Variant(ask.Code, readiedOf(q.Readied), q.Key, q.BPM, ask.Names, q.Buses)
	case AskWithOld:
		a.Text = c.WithOld(ask.Code, q.Old, q.BPM)
	case AskOldNames:
		a.Names = c.OldNames(ask.Names)
	case AskOldPart:
		a.Text, a.Yes = c.OldPart(ask.Part)
	case AskSplit:
		names, homes := ask.Names, q.Homes
		if q.Homed && names == nil {
			names, homes = []string{}, []int{}
		}
		out.Parts, a.Names, out.Homes = c.Split(ask.Code, q.Engines, names, homes)
	case AskSamples:
		out.Uses = c.Samples(ask.Code)
	case AskRenameSamples:
		a.Text = c.RenameSamples(ask.Code, ask.Names, q.To)
	case AskSings:
		a.Names = c.Sings(ask.Code, ask.Part)
	case AskPitches:
		a.Ints = c.Pitches(ask.Code, ask.Part)
	case AskExpands:
		a.Yes = c.Expands(ask.Code)
	default:
		return false
	}
	a.Conducted = out
	return true
}
