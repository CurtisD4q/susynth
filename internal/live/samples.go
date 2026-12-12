package live

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/glicolvm"
	"github.com/susynth/susynth-glicol/internal/synth"
)

// sample is a sound for Glicol's sp, ready to hand to an engine.
type sample struct {
	name        string
	left, right []float32
	rate        int
}

// AddSamples gives a Glicol engine of its own every sample the code names,
// as a Seq gives the one it plays: for a raw render, or a bench.
func AddSamples(vm *glicolvm.VM, code string) error {
	samples, missing := findSamples(code)
	if len(missing) > 0 {
		var said []string
		for _, m := range missing {
			said = append(said, fmt.Sprintf("line %d: %s", m.Line, m.Text))
		}
		return errors.New(strings.Join(said, "\n"))
	}
	for _, sm := range samples {
		if err := vm.AddSample(sm.name, sm.left, sm.right, sm.rate); err != nil {
			return err
		}
	}
	return nil
}

// samplesWith finds every sample the code names (sp \name), with
// samples the set made for itself (recordings, fitted samples) among
// them. Each name with no sound is a note for the person, on the line it
// is first used: all of them, so one run says everything that is missing.
func (s *Seq) samplesWith(code string, extra []sample) ([]sample, []Note) {
	return findSamplesWith(code, extra)
}

func findSamples(code string) ([]sample, []Note) { return findSamplesWith(code, nil) }

func findSamplesWith(code string, extra []sample) ([]sample, []Note) {
	var out []sample
	var missing []Note
	for _, use := range glicol.Samples(code) {
		if i := slices.IndexFunc(extra, func(e sample) bool { return e.name == use.Name }); i >= 0 {
			out = append(out, extra[i])
			continue
		}
		sm, err := synth.GlicolSample(use.Name)
		if err != nil {
			missing = append(missing, Note{Kind: "err", Line: use.Line, Text: err.Error()})
			continue
		}
		if sm == nil || len(sm.Data) == 0 {
			missing = append(missing, Note{Kind: "err", Line: use.Line, Text: fmt.Sprintf(
				"there is no sample called \\%s: the Sounds page lists Sonic Pi's samples and the glicol.org names that play one, and a bank in your samples folder is \\bank, or \\bank_2 for its third file", use.Name)})
			continue
		}
		rate := sm.Rate
		if rate <= 0 {
			rate = engine.SampleRate
		}
		out = append(out, sample{name: use.Name, left: sm.Data, right: sm.Right, rate: rate})
	}
	if len(missing) > 0 {
		return nil, missing
	}
	return out, nil
}
