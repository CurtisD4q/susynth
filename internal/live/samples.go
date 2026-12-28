package live

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/runner"
)

// sample is a sound for Glicol's sp, ready to hand to an engine.
type sample struct {
	name        string
	left, right []float32
	rate        int
	absent      bool // there is no such sample, and this is silence in its place
}

// AddSamples gives an engine of its own every sample the code names,
// as a Seq gives the one it plays: for a raw render, or a bench. l is the
// code's language. Samples there are none of are silent, and absent says
// which, each with its line.
func AddSamples(l runner.Runner, add runner.AddSample, code string) (absent []string, err error) {
	samples, missing := language{Runner: l}.findSamples(code)
	for _, m := range missing {
		absent = append(absent, fmt.Sprintf("line %d: %s", m.Line, m.Text))
	}
	if !onlyAbsent(missing) {
		return nil, errors.New(strings.Join(absent, "\n"))
	}
	for _, sm := range samples {
		if err := add(sm.name, sm.left, sm.right, sm.rate); err != nil {
			return nil, err
		}
	}
	return absent, nil
}

// samplesWith finds every sample the code names (sp \name), with
// samples the set made for itself (recordings, fitted samples) among
// them. Each name with no sound is a note for the person, on the line it
// is first used: all of them, so one run says everything that is missing.
func (s *Seq) samplesWith(code string, extra []sample) ([]sample, []Note) {
	return s.in().findSamplesWith(code, extra)
}

func (in language) findSamples(code string) ([]sample, []Note) { return in.findSamplesWith(code, nil) }

func (in language) findSamplesWith(code string, extra []sample) ([]sample, []Note) {
	var out []sample
	var missing []Note
	floats := 0
	for _, use := range in.Samples(code) {
		if i := slices.IndexFunc(extra, func(e sample) bool { return e.name == use.Name }); i >= 0 {
			out = append(out, extra[i])
			continue
		}
		sm, err := sampleCalled(use.Name)
		if err != nil {
			missing = append(missing, Note{Kind: "err", Line: use.Line, Text: err.Error()})
			continue
		}
		if sm == nil || len(sm.Data) == 0 {
			// there is none: said, and silent where the set plays it, so that the
			// rest of the set is heard (nothing plays in its place)
			missing = append(missing, Note{Kind: "err", Line: use.Line, Text: NoSample(use.Name), absent: use.Name})
			out = append(out, sample{name: use.Name, left: silenceSample, rate: engine.SampleRate, absent: true})
			continue
		}
		rate := sm.Rate
		if rate <= 0 {
			rate = engine.SampleRate
		}
		n := len(sm.Data) + len(sm.Right)
		if floats += n; floats+n > maxTogether {
			// no more are read: an engine has no room to take this one
			return nil, []Note{{Kind: "err", Line: use.Line, Text: fmt.Sprintf("the sounds this set plays are too long to play together (\\%s is one too many): use fewer, or shorter ones", use.Name)}}
		}
		out = append(out, sample{name: use.Name, left: sm.Data, right: sm.Right, rate: rate})
	}
	if !onlyAbsent(missing) {
		return nil, missing
	}
	return out, missing
}

// withFits is what is missing, with the samples to fit that are not there:
// each is said once, where it is played.
func withFits(missing, fits []Note) []Note {
	for _, n := range fits {
		if !slices.ContainsFunc(missing, func(m Note) bool { return m.absent == n.absent }) {
			missing = append(missing, n)
		}
	}
	return missing
}

// onlyAbsent reports whether all that is missing is samples that are not
// there: a set plays without those, silent where it names them. Anything
// else (a file that cannot be read, sounds too long together) refuses it.
func onlyAbsent(missing []Note) bool {
	return !slices.ContainsFunc(missing, func(n Note) bool { return n.absent == "" })
}

// maxTogether is how many float32 values the sounds of one set may have
// together, and the one being taken once more: an engine has 512 MB for
// everything, and takes a copy of each. (A variable so that a test need
// not read that many.)
var maxTogether = 512 << 20 / 4

// reading is the sounds of a set being read beside the playing, or read
// for a run to come.
type reading struct {
	names   []string
	done    chan struct{}
	samples []sample
	missing []Note
	run     int // the run that ended before they were there (0: none did)
	// dropped: another set's were asked for before these were begun, and
	// they were not read
	dropped bool
	at      time.Time // when they were read
}

// readKept is how long sounds that were read, and that no run has taken,
// are still the ones to play: a file may be another by then.
var readKept = time.Minute

// soundsWait is how long a run waits for its sounds itself. Those a set
// has are there in far less; one made to be long can take half a minute.
var soundsWait = 400 * time.Millisecond

// soundsFor is samplesWith for a run. Sounds that take long to read are
// read beside the playing: the run ends here (ready is false), and an
// "again" note says when to run the code again.
func (s *Seq) soundsFor(id int, code string, extra []sample) (samples []sample, missing []Note, ready bool) {
	if s.fetchWaits {
		samples, missing = s.samplesWith(code, extra)
		return samples, missing, true
	}
	var names []string
	for _, use := range s.in().Samples(code) {
		names = append(names, use.Name)
	}
	s.mu.Lock()
	r := s.reading
	if r == nil || !slices.Equal(r.names, names) || !r.at.IsZero() && time.Since(r.at) > readKept {
		before := s.readLast
		r = &reading{names: names, done: make(chan struct{})}
		s.reading, s.readLast = r, r
		go func() {
			if before != nil {
				<-before.done // one set's at a time
			}
			s.mu.Lock()
			if s.reading != r { // others were asked for meanwhile: these are not read for nothing
				r.dropped = true
				close(r.done)
				s.mu.Unlock()
				return
			}
			s.mu.Unlock()
			s.reads.Add(1)
			samples, missing := s.samplesWith(code, extra)
			s.mu.Lock()
			r.samples, r.missing, r.at = samples, missing, time.Now()
			run, wanted := r.run, s.reading == r
			close(r.done)
			s.mu.Unlock()
			if run != 0 && wanted {
				s.noteAsIs(Note{Kind: "again", RunID: run})
			}
		}()
	}
	s.mu.Unlock()
	select {
	case <-r.done:
	case <-time.After(soundsWait):
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-r.done:
		if r.dropped {
			return nil, nil, false // a later run asked for others: this one is over
		}
		if s.reading == r { // not a later run's, which it waits for
			s.reading = nil
		}
		return r.samples, r.missing, true
	default:
		r.run = id
		return nil, nil, false
	}
}

// NoSample says there is no sample by that name, and what there is.
func NoSample(name string) string {
	msg := fmt.Sprintf("there is no sample called \\%s: a sample is a file in your samples folder, and a bank there is \\bank, or \\bank_2 for its third file", name)
	if sonicPiSample(name) {
		msg += " · \\" + name + " is one of Sonic Pi's samples, which susynth does not carry: put the file in your samples folder to play it"
	}
	return msg
}

// sonicPiSample reports whether name looks like one of Sonic Pi's
// samples (bd_haus, loop_amen, drum_snare_hard).
func sonicPiSample(name string) bool {
	for _, p := range []string{"ambi_", "bass_", "bd_", "drum_", "elec_", "glitch_", "guit_", "hat_", "loop_", "mehackit_", "misc_", "perc_", "sn_", "tabla_", "vinyl_", "arovane_"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}
