package live

import (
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
	if missing != nil {
		return fmt.Errorf("line %d: %s", missing.Line, missing.Text)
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
// them. A name with no sound is the note for the person, on the line it
// is first used.
func (s *Seq) samplesWith(code string, extra []sample) ([]sample, *Note) {
	return findSamplesWith(code, extra)
}

func findSamples(code string) ([]sample, *Note) { return findSamplesWith(code, nil) }

func findSamplesWith(code string, extra []sample) ([]sample, *Note) {
	var out []sample
	for _, use := range glicol.Samples(code) {
		if i := slices.IndexFunc(extra, func(e sample) bool { return e.name == use.Name }); i >= 0 {
			out = append(out, extra[i])
			continue
		}
		sm, err := synth.GlicolSample(use.Name)
		if err != nil {
			return nil, &Note{Kind: "err", Line: use.Line, Text: err.Error()}
		}
		if sm == nil || len(sm.Data) == 0 {
			return nil, &Note{Kind: "err", Line: use.Line, Text: noSample(use.Name)}
		}
		rate := sm.Rate
		if rate <= 0 {
			rate = engine.SampleRate
		}
		out = append(out, sample{name: use.Name, left: sm.Data, right: sm.Right, rate: rate})
	}
	return out, nil
}

// noSample says there is no sample by that name, and what there is.
func noSample(name string) string {
	msg := fmt.Sprintf("there is no sample called \\%s: the Sounds page lists Glicol's samples (\\808bd, \\808sd, \\guitar…), and a bank in your samples folder is \\bank, or \\bank_2 for its third file", name)
	if sonicPiSample(name) {
		msg += " · \\" + name + " is one of Sonic Pi's samples, which susynth-glicol does not carry: put the file in your samples folder to play it"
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
