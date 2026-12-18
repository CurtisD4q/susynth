package synth

import (
	"strconv"
	"strings"
)

// SampleFiles are the files behind the sample a set names (sp \name), as
// GlicolSample finds it: every file of its bank in the samples folder (a
// set may name any of them: \kicks_2), builtin for one of Glicol's own,
// which the program carries, and neither for a name there is no sample for.
func SampleFiles(name string) (files []string, builtin bool) {
	if IsBuiltinSample(name) {
		return nil, true
	}
	bank := func(n string) []string {
		reg.RLock()
		defer reg.RUnlock()
		n = strings.ToLower(n)
		b := reg.banks[n]
		if b == nil {
			b = reg.banks[reg.under[n]]
		}
		if b == nil {
			return nil
		}
		var out []string
		for _, s := range b.Samples {
			if s.path != "" {
				out = append(out, s.path)
			}
		}
		return out
	}
	if f := bank(name); len(f) > 0 {
		return f, false
	}
	if i := strings.LastIndexByte(name, '_'); i > 0 {
		if n, err := strconv.Atoi(name[i+1:]); err == nil && n >= 0 {
			if f := bank(name[:i]); n < len(f) {
				return f, false
			}
		}
	}
	if to, ok := SampleAlias(name); ok && IsBuiltinSample(to) {
		return nil, true
	}
	if base, ok := strings.CutSuffix(name, "_0"); ok && IsBuiltinSample(base) {
		return nil, true
	}
	return nil, false
}
