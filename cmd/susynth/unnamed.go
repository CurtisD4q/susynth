package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/internal/soundfile"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// notKept are the moves of the set at setPath to a mix (// move 16 snapshot
// chorus) that no state beside it keeps: the set plays, and those do
// nothing.
func notKept(setPath, code string) []lang.Mistake {
	var out []lang.Mistake
	var kept map[string]engine.MixSnapshot
	for _, m := range songOf(code).Moves {
		if m.Kind != "snapshot" {
			continue
		}
		if kept == nil {
			if kept = songstate.Snapshots(paths.Expand(setPath)); kept == nil {
				kept = map[string]engine.MixSnapshot{}
			}
		}
		if _, ok := kept[m.Name]; !ok {
			out = append(out, lang.Mistake{Line: m.Line, Text: "move: no mix is kept as " + m.Name + " with this set (the Mixer's k keeps one, and ^S saves it)"})
		}
	}
	return out
}

// unnamed says what of a set's sound its code does not name: what is
// heard only because the state file beside the set (the program's own
// data) says so. A mix there that the sound file does not have, and a
// plug-in's sound there with no state line for it. Each is a note: the
// set plays, but a script that writes the set and its sound file would not
// know of it.
func unnamed(setPath string, sound *soundfile.File) []string {
	st, err := songstate.Read(songstate.Path(setPath))
	if errors.Is(err, os.ErrNotExist) || err != nil {
		return nil
	}
	var out []string
	state, how := filepath.Base(songstate.Path(setPath)), "susynth convert writes it into a sound file"
	if sound != nil {
		how = "K on the Mixer keeps it in " + filepath.Base(sound.Path)
	}
	if st.Mix != nil {
		num := func(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }
		var has engine.MixerSet
		var tracks map[string]engine.TrackMix
		if sound != nil {
			has, tracks = sound.Master, sound.Tracks
		}
		def := engine.DefaultMixer.Controls()
		var differ []string
		for _, c := range engine.MixerControls {
			v, ok := st.Mix.Master[c]
			if !ok || c == "reset" {
				continue
			}
			want := def[c]
			if hv, named := has[c]; named {
				want = hv
			}
			if num(v) != num(want) {
				differ = append(differ, "the master's "+c)
			}
		}
		for name, t := range st.Mix.Tracks {
			want := engine.TrackMix{Level: 1}
			if ht, named := tracks[name]; named {
				want = ht
			}
			if num(t.Level) != num(want.Level) || t.Mute != want.Mute || t.Filter != want.Filter {
				differ = append(differ, name)
			}
		}
		if len(differ) > 0 {
			sort.Strings(differ)
			out = append(out, fmt.Sprintf("part of the mix is only in %s, not in the code (%s): %s", state, strings.Join(differ, ", "), how))
		}
	}
	var plugs []string
	for name := range st.Plugins {
		named := false
		if sound != nil {
			for _, ref := range sound.States {
				named = named || strings.EqualFold(ref.Plug, name)
			}
		}
		if !named {
			plugs = append(plugs, name)
		}
	}
	if len(plugs) > 0 {
		sort.Strings(plugs)
		out = append(out, fmt.Sprintf("a sound shaped by hand is only in %s, not named in the code (%s): K on the plug-in's controls keeps it as a named state, or susynth convert does for a set with no sound file",
			state, strings.Join(plugs, ", ")))
	}
	return out
}
