package live

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/score"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// Samples a set makes for itself (glicol.Takes, glicol.Fits): live input
// recorded as it plays, and samples stretched to the tempo. Glicol is
// given each under a name of its own for each version (\take__r2): a
// sample changed under one name would not reach an sp already playing it.

// takeState is one recording a set asks for. s.mu guards it.
type takeState struct {
	beats   float64 // as the line asked
	ver     int     // the version playing (0: none yet, silence)
	data    *sample
	from    string // the chain whose own sound it records; "": live input
	waiting bool   // a recording is asked for, not yet started
	recID   int    // the recording being made (0: none)
}

type fitState struct {
	key string
	sm  sample
}

// SetInputLatency says how late live input reaches the engine: a
// recording takes the input that late, so it lines up with the beat.
func (s *Seq) SetInputLatency(d time.Duration) {
	s.mu.Lock()
	s.inputLate = d
	s.mu.Unlock()
}

// silenceSample stands in for a recording not made yet.
var silenceSample = []float32{0, 0, 0, 0}

// prepareSamples gives code as Glicol is to have it, with its recordings
// and fitted samples under the names of their versions, and those
// samples. A recording new or changed is asked for (made by startTakes).
func (s *Seq) prepareSamples(code string, asking bool) (string, []sample, []Note) {
	takes, fits := slices.Clone(s.in().songOf(code).Takes), slices.Clone(s.in().songOf(code).Fits)
	here, came := s.come(code)
	if len(takes) == 0 && len(fits) == 0 {
		if len(here) == 0 {
			return code, nil, nil
		}
		return s.in().RenameSamples(code, here), came, nil
	}
	names := map[string]string{}
	var extra []sample
	var notes []Note
	s.mu.Lock()
	if s.takes == nil {
		s.takes, s.fits = map[string]*takeState{}, map[string]fitState{}
	}
	for _, t := range takes {
		if t.Beats <= 0 || t.Beats > 64 {
			continue
		}
		st := s.takes[t.Name]
		if st == nil {
			st = &takeState{}
			s.takes[t.Name] = st
		}
		if asking && (st.beats != t.Beats || st.from != t.From || (st.ver == 0 && st.recID == 0 && !st.waiting)) {
			st.beats, st.from, st.waiting = t.Beats, t.From, true
		}
		name := t.Name + "__r" + strconv.Itoa(st.ver)
		names[t.Name] = name
		if st.data != nil {
			extra = append(extra, *st.data)
		} else {
			extra = append(extra, sample{name: name, left: silenceSample, right: silenceSample, rate: engine.SampleRate})
		}
	}
	bpm := s.Eng.BPM()
	for _, f := range fits {
		take := s.takes[f.Name]
		if _, rec := names[f.Name]; !rec {
			take = nil
		}
		if take != nil && f.Beats == 0 {
			f.Beats = take.beats
		}
		if f.Beats <= 0 || f.Beats > 64 || take != nil && take.data == nil {
			continue
		}
		key := fmt.Sprintf("%g|%v|%g|%g|%.4f", f.Beats, f.Tones, f.Grid, f.Pull, bpm)
		if take != nil {
			key += "|" + take.data.name
		}
		fs, ok := s.fits[f.Name]
		if !ok || fs.key != key {
			var src *synth.Sample
			var err error
			if take != nil {
				src = take.data.asSample()
			} else {
				src, err = sampleCalled(f.Name)
			}
			if err != nil {
				notes = append(notes, Note{Kind: "err", Line: f.Line, Text: "fit: " + err.Error()})
				continue
			}
			if src == nil || len(src.Data) == 0 {
				notes = append(notes, Note{Kind: "err", Line: f.Line, Text: fmt.Sprintf("fit: there is no sample called \\%s", f.Name), absent: f.Name})
				continue
			}
			beat := 60 / bpm * float64(src.Rate)
			st, err := synth.StretchTo(src, synth.Retime{Frames: int(math.Round(f.Beats * beat)), Tones: f.Tones, Grid: f.Grid * beat, Pull: f.Pull})
			if err != nil {
				notes = append(notes, Note{Kind: "err", Line: f.Line, Text: "fit \\" + f.Name + ": " + err.Error()})
				continue
			}
			s.fitN++
			right := st.Right
			if right == nil {
				right = st.Data
			}
			fs = fitState{key: key, sm: sample{name: f.Name + "__f" + strconv.Itoa(s.fitN), left: st.Data, right: right, rate: st.Rate}}
			s.fits[f.Name] = fs
		}
		names[f.Name] = fs.sm.name
		extra = append(extra, fs.sm)
	}
	s.made = map[string]*sample{}
	for name, as := range names {
		for i := range extra {
			if extra[i].name == as {
				s.made[name] = &extra[i]
			}
		}
	}
	s.mu.Unlock()
	for name, as := range here {
		if names[name] == "" { // neither recorded nor fitted
			names[name] = as
		}
	}
	return s.in().RenameSamples(code, names), append(extra, came...), notes
}

// stoodIn keeps the names of the samples there are none of, which the
// engines were given silence for.
func (s *Seq) stoodIn(samples []sample) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sm := range samples {
		if sm.absent {
			if s.stood == nil {
				s.stood = map[string]bool{}
			}
			s.stood[sm.name] = true
		}
	}
}

// hereSuffix ends the name an engine has such a sample by.
const hereSuffix = "__here"

// setsName is the name a set gives a sample that an engine has by a name of
// its own: a recording's or a fitted sample's version (take__r2, loop__f1), or one
// that came later. The person is shown the set's (feed.takeNotes, on the
// thread that makes the sound).
func setsName(name string) string {
	i := strings.LastIndex(name, "__")
	if i <= 0 {
		return name
	}
	end := name[i+2:]
	if name[i:] == hereSuffix || len(end) > 1 && (end[0] == 'r' || end[0] == 'f') && strings.Trim(end[1:], "0123456789") == "" {
		return name[:i]
	}
	return name
}

// come are the samples code names that were not there when it was run
// before, and are now, and the names they play under. An engine keeps the
// sample it was given under a name, and that was silence, so each has
// another name, as a recording has.
func (s *Seq) come(code string) (names map[string]string, came []sample) {
	names = map[string]string{}
	s.mu.Lock()
	stood := maps.Clone(s.stood)
	s.mu.Unlock()
	if len(stood) == 0 {
		return names, nil
	}
	for _, use := range s.in().Samples(code) {
		if !stood[use.Name] || names[use.Name] != "" {
			continue
		}
		sm, err := sampleCalled(use.Name)
		if err != nil || sm == nil || len(sm.Data) == 0 {
			continue // still not there, or not to be read: said as any other is
		}
		as := use.Name + hereSuffix
		names[use.Name] = as
		rate := sm.Rate
		if rate <= 0 {
			rate = engine.SampleRate
		}
		came = append(came, sample{name: as, left: sm.Data, right: sm.Right, rate: rate})
	}
	return names, came
}

// startTakes starts the recordings asked for, from beat on: each takes
// its beats of live input, as late as input arrives.
func (s *Seq) startTakes(beat float64) {
	s.mu.Lock()
	late := int64(s.inputLate.Seconds() * engine.SampleRate)
	var asked []string // those of live input
	for name, st := range s.takes {
		if !st.waiting {
			continue
		}
		st.waiting = false
		s.recN++
		st.recID = s.recN
		if s.recFor == nil {
			s.recFor = map[int]string{}
		}
		s.recFor[st.recID] = name
		frames := int(math.Round(st.beats * 60 / s.Eng.BPM() * engine.SampleRate))
		if st.from != "" { // a chain's own sound: it is there on the beat
			s.Eng.RecordChain(st.recID, s.Eng.SampleAtBeat(beat), frames, st.from)
			continue
		}
		s.Eng.RecordInput(st.recID, s.Eng.SampleAtBeat(beat)+late, frames)
		asked = append(asked, name)
	}
	s.mu.Unlock()
	if len(asked) > 0 && !s.Eng.HasInput() {
		s.note(Note{Kind: "log", Warn: true, Text: "record: Audio input is off (Settings), so the recording is silence"})
	}
}

// takeRecordings takes in the recordings that are whole: each becomes
// the version of its sample that plays, and the code runs again to give
// it to Glicol (heard as a change is: from the next bar, or at once).
func (s *Seq) takeRecordings() {
	recs := s.Eng.TakeRecordings()
	if len(recs) == 0 {
		return
	}
	s.mu.Lock()
	for _, r := range recs {
		name, ok := s.recFor[r.ID]
		delete(s.recFor, r.ID)
		st := s.takes[name]
		if !ok || st == nil || st.recID != r.ID {
			continue // a recording asked for again since
		}
		st.recID = 0
		st.ver++
		st.data = &sample{name: name + "__r" + strconv.Itoa(st.ver), left: r.Left, right: r.Right, rate: engine.SampleRate}
	}
	code, id, set, running := s.lastUserCode, s.lastRunID, s.lastSet, s.running
	s.quiet = true
	s.mu.Unlock()
	if running && code != "" {
		s.run(id, set, code)
		s.note(Note{Kind: "log", Text: "recorded: the new take plays"})
	}
	s.mu.Lock()
	s.quiet = false
	s.mu.Unlock()
}

// asSample is sm for the synth package to work on.
func (sm *sample) asSample() *synth.Sample {
	out := &synth.Sample{Name: sm.name, Rate: sm.rate, Data: sm.left, Right: sm.right}
	if out.Right != nil && &out.Right[0] == &out.Data[0] {
		out.Right = nil
	}
	return out
}

// slicedState is a chain's slices: of which version of which sample.
type slicedState struct {
	key string
	z   *synth.SFZ
}

// sliced is the sample called name as the set has it now: recorded or
// fitted, else as it is found; version tells one from another. A
// recording not made yet is nil.
func (s *Seq) sliced(name string) (src *synth.Sample, version string, err error) {
	s.mu.Lock()
	made := s.made[name]
	s.mu.Unlock()
	if made != nil {
		if &made.left[0] == &silenceSample[0] {
			return nil, made.name, nil
		}
		return made.asSample(), made.name, nil
	}
	src, err = sampleCalled(name)
	if err == nil && (src == nil || len(src.Data) == 0) {
		err = errors.New(NoSample(name))
	}
	return src, name, err
}

// slices is the instrument a chain that plays slices of a sample has. It
// is made again when the sample is another, and says how many there are.
func (s *Seq) slices(u songmodel.PlugUse) (*synth.SFZ, error) {
	src, version, err := s.sliced(u.Slices.Of)
	if err != nil {
		return nil, err
	}
	if src == nil || u.Slices.N > score.MaxSlices {
		return &synth.SFZ{}, nil // silence, until it is recorded
	}
	key := fmt.Sprint(version, "|", u.Slices.N)
	s.presetMu.Lock()
	was, ok := s.cuts[u.Part]
	s.presetMu.Unlock()
	if ok && was.key == key {
		return was.z, nil
	}
	z, at := synth.SliceSFZ(src, u.Slices.N, score.SliceBase)
	s.presetMu.Lock()
	was, ok = s.cuts[u.Part] // another run of the code may have made them meanwhile
	if s.cuts == nil {
		s.cuts = map[string]slicedState{}
	}
	s.cuts[u.Part] = slicedState{key, z}
	s.presetMu.Unlock()
	if ok {
		synth.DropSlices(was.z)
	}
	last := score.SliceBase + len(at) - 1
	said := fmt.Sprintf("%s: \\%s in %d slices, notes %d to %d", u.Part, u.Slices.Of, len(at), score.SliceBase, last)
	if u.Slices.N == 0 {
		beats := float64(len(src.Data)) / float64(src.Rate) * s.Eng.BPM() / 60
		said += "; as it is, they begin at beats"
		for i, a := range at {
			if i == 16 {
				said += " …"
				break
			}
			said += " " + strconv.FormatFloat(math.Round(a*beats*100)/100, 'f', -1, 64)
		}
	}
	s.note(Note{Kind: "log", Line: u.Line, Text: said})
	return z, nil
}

// dropSlices lets go of the slices of chains that play none any more.
func (s *Seq) dropSlices(uses []songmodel.PlugUse) {
	s.presetMu.Lock()
	defer s.presetMu.Unlock()
	for chain, c := range s.cuts {
		if !slices.ContainsFunc(uses, func(u songmodel.PlugUse) bool { return u.Part == chain && u.Slices != nil }) {
			synth.DropSlices(c.z)
			delete(s.cuts, chain)
		}
	}
}
