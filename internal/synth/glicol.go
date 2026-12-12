package synth

import (
	"fmt"
	"strconv"
	"strings"
)

// GlicolSample finds the sound a Glicol sp node names (sp \name): one of
// Glicol's own samples, which susynth-glicol carries (\808bd, \guitar), the first
// file of a bank in the samples folder (\kicks), or another of its files
// by number (\kicks_2 is the third). It is read from disk or decoded the
// first time. It returns nil, nil when there is no such sound.
func GlicolSample(name string) (*Sample, error) {
	sm, err := glicolSample(name)
	if sm != nil || err != nil {
		return sm, err
	}
	// a name Glicol's set lacks but code asks for (sp \808hh) plays the sample it means
	if to, ok := SampleAlias(name); ok {
		return glicolSample(to)
	}
	// glicol.org once numbered a sample's files from 0 (sp \808bd_0 in
	// Glicol's own node examples); here each of its samples is one file
	if base, ok := strings.CutSuffix(name, "_0"); ok {
		if _, own := builtinInfo()[base]; own {
			return glicolSample(base)
		}
	}
	return nil, nil
}

// glicolSample is GlicolSample without the glicol.org names.
func glicolSample(name string) (*Sample, error) {
	if _, ok := builtinInfo()[name]; ok {
		key, err := builtinKey(name)
		if err != nil {
			return nil, err
		}
		return loaded1(key, 0)
	}
	if findSample(name, 0) != nil {
		return loaded1(name, 0)
	}
	if i := strings.LastIndexByte(name, '_'); i > 0 {
		if n, err := strconv.Atoi(name[i+1:]); err == nil && n >= 0 {
			reg.RLock()
			bank := strings.ToLower(name[:i])
			b := reg.banks[bank]
			if b == nil {
				bank = reg.under[bank]
				b = reg.banks[bank]
			}
			reg.RUnlock()
			if b != nil && n < len(b.Samples) {
				return loaded1(bank, n)
			}
		}
	}
	return nil, nil
}

func loaded1(bank string, idx int) (*Sample, error) {
	s := findSample(bank, idx)
	if s == nil {
		return nil, nil
	}
	if err := s.ensure(); err != nil {
		return nil, fmt.Errorf("sample %s: %w", bank, err)
	}
	return s, nil
}
