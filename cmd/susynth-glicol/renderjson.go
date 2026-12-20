package main

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/susynth/susynth-glicol/internal/export"
	"github.com/susynth/susynth-glicol/internal/loudness"
)

// printRenderJSON says what a render wrote as one JSON object, for a
// program: what render prints as words, with nothing to be picked out of
// a table. A number there is none of (a track that does not play in a
// section, the loudness of silence) is null.
func printRenderJSON(file string, secs, bpm float64, rep export.Report, plugs []export.PlugReport, spans []levelSpan, rows []levelRow) {
	num := func(v float64) *float64 {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
		v = math.Round(v*10) / 10
		return &v
	}
	type plug struct {
		Text      string `json:"text"`
		Warning   bool   `json:"warning"`
		NotLoaded bool   `json:"not_loaded"`
		Broken    bool   `json:"broken"`
		Silent    bool   `json:"silent"`
	}
	type track struct {
		Name     string              `json:"name"`
		Sections map[string]*float64 `json:"sections"`
		Peak     *float64            `json:"peak"`
		Crest    *float64            `json:"crest"`
	}
	out := struct {
		File     string   `json:"file"`
		Seconds  float64  `json:"seconds"`
		BPM      float64  `json:"bpm"`
		LUFS     *float64 `json:"lufs"`
		TruePeak *float64 `json:"true_peak"`
		Mastered bool     `json:"mastered"`
		Reached  bool     `json:"reached"`
		Summary  string   `json:"summary"`
		Plugins  []plug   `json:"plugins"`
		Sections []string `json:"sections,omitempty"`
		Tracks   []track  `json:"tracks,omitempty"`
	}{File: file, Seconds: secs, BPM: bpm, TruePeak: num(rep.TruePeak), Mastered: rep.Mastered, Reached: rep.Reached, Summary: rep.String(), Plugins: []plug{}}
	if rep.LUFS != loudness.Silence {
		out.LUFS = num(rep.LUFS)
	} else {
		out.TruePeak = nil
	}
	for _, p := range plugs {
		out.Plugins = append(out.Plugins, plug{p.Text, p.Warn, p.NotLoaded, p.Broken, p.Silent})
	}
	for _, sp := range spans {
		out.Sections = append(out.Sections, sp.name)
	}
	for _, r := range rows {
		t := track{Name: r.track, Sections: map[string]*float64{}, Peak: num(r.peak), Crest: num(r.crest)}
		for i, v := range r.db {
			t.Sections[spans[i].name] = num(v)
		}
		out.Tracks = append(out.Tracks, t)
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
}
