package synth

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"

	"github.com/CurtisD4q/min-media/flac"
)

// SampleSet is named sounds that come with a language and are not the
// person's own: Glicol's samples, the ones glicol.org loads, so code that
// uses \808bd or \guitar plays the sound it plays there. Each is a FLAC
// file, decoded the first time it is played. A set of them is brought by a
// module (AddSampleSet).
type SampleSet interface {
	// Names are the samples it has.
	Names() []string
	// FLAC is the file of the sample called name.
	FLAC(name string) ([]byte, error)
}

// Glicol's samples as they are compiled in (see glicol_samples/README.md).
//
//go:embed glicol_samples/*.flac
var builtinFS embed.FS

// embedded is the samples compiled in, as a SampleSet.
type embedded struct{}

func (embedded) Names() []string {
	ents, _ := fs.ReadDir(builtinFS, "glicol_samples")
	out := make([]string, 0, len(ents))
	for _, e := range ents {
		out = append(out, strings.TrimSuffix(e.Name(), ".flac"))
	}
	return out
}

func (embedded) FLAC(name string) ([]byte, error) {
	return builtinFS.ReadFile(path.Join("glicol_samples", name+".flac"))
}

var builtin struct {
	sync.Mutex
	sets   []SampleSet
	info   map[string]flac.Info // name -> stream info, read once
	from   map[string]SampleSet // name -> the set that has it
	loaded map[string]string    // name -> registry key, cleared by LoadSamples
	failed map[string]error
}

func init() { builtin.sets = []SampleSet{embedded{}} }

// AddSampleSet has the program know the samples of s as well, after those
// it has: a name two sets have is the first's. It is for when the program
// starts, before any sound.
func AddSampleSet(s SampleSet) {
	builtin.Lock()
	defer builtin.Unlock()
	builtin.sets = append(builtin.sets, s)
	builtin.info, builtin.from = nil, nil // read again, with the new set
}

// UseSampleSets has the program know the samples of these sets and no
// others, and gives the sets it knew.
func UseSampleSets(sets ...SampleSet) []SampleSet {
	builtin.Lock()
	defer builtin.Unlock()
	old := builtin.sets
	builtin.sets = sets
	builtin.info, builtin.from, builtin.loaded, builtin.failed = nil, nil, nil, nil
	return old
}

func builtinInfo() map[string]flac.Info {
	builtin.Lock()
	defer builtin.Unlock()
	if builtin.info != nil {
		return builtin.info
	}
	builtin.info, builtin.from = map[string]flac.Info{}, map[string]SampleSet{}
	for _, set := range builtin.sets {
		for _, name := range set.Names() {
			if _, had := builtin.info[name]; had {
				continue
			}
			b, err := set.FLAC(name)
			if err != nil {
				continue
			}
			if in, err := flac.ReadInfo(b); err == nil {
				builtin.info[name] = in
				builtin.from[name] = set
			}
		}
	}
	return builtin.info
}

// BuiltinSamples lists the names of the samples that come with a language
// (Glicol's), from every set the program knows.
func BuiltinSamples() []string {
	in := builtinInfo()
	out := make([]string, 0, len(in))
	for n := range in {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// IsBuiltinSample reports whether name is one of Glicol's own samples.
func IsBuiltinSample(name string) bool {
	_, ok := builtinInfo()[name]
	return ok
}

// BuiltinWord is the word New plays one of Glicol's samples by (\pad is
// "@sp.pad"), decoding it the first time.
func BuiltinWord(name string) (string, error) {
	k, err := builtinKey(name)
	if err == nil && k == "" {
		err = fmt.Errorf("there is no sample called %s", name)
	}
	return k, err
}

// builtinKey decodes a built-in sample (once) and returns its registry key,
// or "" if there is no such sample.
func builtinKey(name string) (string, error) {
	if _, ok := builtinInfo()[name]; !ok {
		return "", nil
	}
	builtin.Lock()
	defer builtin.Unlock()
	if k, ok := builtin.loaded[name]; ok {
		return k, nil
	}
	if err := builtin.failed[name]; err != nil {
		return "", err
	}
	s, err := decodeBuiltin(name)
	if err != nil {
		if builtin.failed == nil {
			builtin.failed = map[string]error{}
		}
		builtin.failed[name] = err
		return "", err
	}
	key := "@sp." + name
	reg.Lock()
	if reg.banks == nil {
		reg.banks = map[string]*Bank{}
	}
	reg.banks[key] = &Bank{Name: key, Samples: []*Sample{s}}
	reg.Unlock()
	if builtin.loaded == nil {
		builtin.loaded = map[string]string{}
	}
	builtin.loaded[name] = key
	return key, nil
}

func decodeBuiltin(name string) (*Sample, error) {
	set := builtin.from[name] // builtinKey holds the lock, and has asked builtinInfo
	if set == nil {
		return nil, fmt.Errorf("there is no sample called %s", name)
	}
	b, err := set.FLAC(name)
	if err != nil {
		return nil, err
	}
	s, err := sampleFromFLAC(b)
	if err != nil {
		return nil, fmt.Errorf("sample \\%s: %w", name, err)
	}
	s.Name = name
	return s, nil
}

// SampleSeconds is how long a sample name plays at rate 1, if it is known
// without loading it: one of Glicol's samples or a loaded bank.
func SampleSeconds(name string) (float64, bool) {
	if s := findSample(name, 0); s != nil && s.Seconds() > 0 {
		return s.Seconds(), true
	}
	if in, ok := builtinInfo()[name]; ok && in.Frames > 0 {
		return in.Seconds(), true
	}
	return 0, false
}
