package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/paths"
	"github.com/susynth/susynth-glicol/internal/plughost"
)

// What plugins check found of each plug-in on this computer is kept, so
// that check and render can say, before a song is made, that a set names
// one that does not work here, and name working ones of the same kind.

type plugVerdict struct {
	Name    string `json:"name"`
	Verdict string `json:"verdict"` // works, no change, does nothing, silent, BROKEN, does not load
	Kind    string `json:"kind"`    // instrument or effect
	More    string `json:"more,omitempty"`
}

func verdictsFile() string { return filepath.Join(paths.CacheDir(), "plugins-check.json") }

// loadVerdicts is what plugins check found, by the plug-in's name lowered
// (none, when it has not been run here).
func loadVerdicts() map[string]plugVerdict {
	out := map[string]plugVerdict{}
	if b, err := os.ReadFile(verdictsFile()); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func saveVerdicts(v map[string]plugVerdict) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(verdictsFile()), 0o755); err != nil {
		return err
	}
	return os.WriteFile(verdictsFile(), b, 0o644)
}

// plugJob is what kind of thing a plug-in is, from its name: a reverb, a
// delay..., so that one which does not work can be swapped for one that
// does the same job; "" when its name does not say.
func plugJob(name string) string {
	n := strings.ToLower(name)
	jobs := []struct{ job, words string }{
		{"reverb", "verb hall room plate reflection"},
		{"delay", "delay echo"},
		{"EQ", "eq"},
		{"compressor", "comp limit maxim gate breather"},
		{"drive", "tube sat crush force clip dist phono"},
		{"modulation", "flang chorus phas pan shift"},
	}
	for _, j := range jobs {
		for _, w := range strings.Fields(j.words) {
			if strings.Contains(n, w) {
				return j.job
			}
		}
	}
	return ""
}

// verdictNotes are, for each plug-in a set names, what plugins check found
// wrong with it here, with working plug-ins of the same job; by line.
func verdictNotes(code string) []glicol.Mistake {
	vs := loadVerdicts()
	if len(vs) == 0 {
		return nil
	}
	var out []glicol.Mistake
	for _, u := range glicol.Plugs(code) {
		if u.SFZ || u.Builtin {
			continue
		}
		name := plughost.BaseName(u.Name)
		if _, rest, ok := strings.Cut(name, ":"); ok && (strings.HasPrefix(name, "clap:") || strings.HasPrefix(name, "vst3:")) {
			name = rest
		}
		v, ok := vs[strings.ToLower(strings.TrimSpace(name))]
		if !ok || v.Verdict == "works" || v.Verdict == "no change" {
			continue
		}
		text := fmt.Sprintf("%s: plugins check found it %s here (%s)", v.Name, strings.ToLower(v.Verdict), v.More)
		like := func(verdict string) []string {
			var alt []string
			for _, w := range vs {
				same := plugJob(v.Name) != "" && plugJob(w.Name) == plugJob(v.Name) // an effect: one with the same job
				if v.Kind == "instrument" {
					same = true // any instrument that works can play the part
				}
				if w.Verdict == verdict && w.Kind == v.Kind && w.Name != v.Name && same {
					alt = append(alt, w.Name)
				}
			}
			slices.Sort(alt)
			return alt[:min(len(alt), 4)]
		}
		if alt := like("works"); len(alt) > 0 {
			text += "; " + strings.Join(alt, ", ") + " work here"
		} else if alt := like("no change"); len(alt) > 0 {
			text += "; " + strings.Join(alt, ", ") + " work here once a control is set"
		}
		out = append(out, glicol.Mistake{Line: u.Line, Text: text})
	}
	return out
}
