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

// Glicol's own samples, the ones glicol.org loads (see
// glicol_samples/README.md), so code that uses \808bd or \guitar plays the
// sound it plays there. They are decoded the first time they are played.
//
//go:embed glicol_samples/*.flac
var builtinFS embed.FS

var builtin struct {
	sync.Mutex
	info   map[string]flac.Info // name -> stream info, read once
	loaded map[string]string    // name -> registry key, cleared by LoadSamples
	failed map[string]error
}

func builtinInfo() map[string]flac.Info {
	builtin.Lock()
	defer builtin.Unlock()
	if builtin.info != nil {
		return builtin.info
	}
	builtin.info = map[string]flac.Info{}
	ents, _ := fs.ReadDir(builtinFS, "glicol_samples")
	for _, e := range ents {
		name := strings.TrimSuffix(e.Name(), ".flac")
		b, err := builtinFS.ReadFile(path.Join("glicol_samples", e.Name()))
		if err != nil {
			continue
		}
		if in, err := flac.ReadInfo(b); err == nil {
			builtin.info[name] = in
		}
	}
	return builtin.info
}

// BuiltinSamples lists the names of Glicol's samples, which susynth-glicol
// carries.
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
	b, err := builtinFS.ReadFile(path.Join("glicol_samples", name+".flac"))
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
