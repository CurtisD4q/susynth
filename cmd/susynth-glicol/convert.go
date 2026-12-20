package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/susynth/susynth-glicol/internal/config"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/paths"
	"github.com/susynth/susynth-glicol/internal/songstate"
	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// convert writes a set's sound file from what is kept elsewhere: from its
// state file, what is heard and was kept beside the set as the program's
// own data (the mix, the plug-ins' sounds, a tempo the set does not name),
// and the song's wiring to a controller, from the set's own // midi lines
// and from what MIDI learn has tied, for every song, to things this set
// has. All become lines a person or a script can read and write. The
// state file, the settings and the set's midi lines are left as they are.
//
// A sound file that is there already is not written over: the wiring it
// has no line for is added to it, and nothing else.
func convert(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: susynth-glicol convert set.glicol   (writes set.sound from set.state, the set's // midi lines and MIDI learn)")
		return 2
	}
	set := paths.Expand(args[0])
	code, ok := readSet(set)
	if !ok {
		return 1
	}
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "susynth-glicol convert:", err)
		return 1
	}
	out := soundfile.Path(set)
	old, err := os.ReadFile(out)
	had := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fail(err)
	}
	cfg, _ := config.Load()
	fromSet, fromLearn := wiringOf(code, string(old), cfg.MidiMap)
	said := func(n int) {
		if n == 0 {
			return
		}
		fmt.Printf("%s: %d line(s) of wiring added (%d of the set's // midi lines, %d knob(s) of MIDI learn)\n", filepath.Base(out), n, len(fromSet), len(fromLearn))
		if len(fromSet) > 0 {
			fmt.Printf("the set's own // midi lines are left in %s, and win while they are there: take them out to leave the wiring to %s\n", filepath.Base(set), filepath.Base(out))
		}
	}
	if had {
		text, n := soundfile.AddWiring(string(old), append(fromSet, fromLearn...))
		if n == 0 {
			return fail(fmt.Errorf("%s is there already: it is the set's sound now, and is not written over (and it has every line of the set's wiring)", out))
		}
		if err := safefile.Write(out, []byte(text), 0o644); err != nil {
			return fail(err)
		}
		said(n)
		return 0
	}
	st, err := songstate.Read(songstate.Path(set))
	if errors.Is(err, os.ErrNotExist) {
		if len(fromSet)+len(fromLearn) == 0 {
			return fail(fmt.Errorf("%s has no state file and no wiring (// midi lines, or knobs of MIDI learn for what it has): all its sound is in its code already", filepath.Base(set)))
		}
		st, err = &songstate.State{}, nil
	}
	if err != nil {
		return fail(err)
	}
	var b strings.Builder
	base := strings.TrimSuffix(filepath.Base(set), filepath.Ext(set))
	fmt.Fprintf(&b, "# the sound of %s: its mix, its plug-ins' sounds and its wiring\n", filepath.Base(set))
	if st.Mix != nil {
		b.WriteString(soundfile.MixLines(st.Mix.Master, st.Mix.Tracks))
	}
	names := make([]string, 0, len(st.Plugins))
	for n := range st.Plugins {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		js, err := json.Marshal(st.Plugins[n])
		if err != nil {
			return fail(err)
		}
		lib := "states/" + slug(base) + "-" + slug(n) + ".state"
		fp, err := soundfile.Keep(lib, js)
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(&b, "state %q %s\nfile %s %s\n", n, lib, lib, fp)
	}
	text, wired := soundfile.AddWiring(b.String(), append(fromSet, fromLearn...))
	if err := safefile.Write(out, []byte(text), 0o644); err != nil {
		return fail(err)
	}
	fmt.Printf("wrote %s: %d plug-in sound(s) kept in %s\n", out, len(names), soundfile.Library())
	said(wired)
	// a tempo the set does not name is the music's: it goes in the set
	if _, named := glicol.BPM(code); !named && st.Settings != nil && st.Settings.BPM > 0 {
		line := glicol.CommentMark + " bpm " + strconv.FormatFloat(st.Settings.BPM, 'g', 6, 64)
		if err := safefile.Write(set, []byte(line+"\n"+code), 0o644); err != nil {
			return fail(err)
		}
		fmt.Printf("%s now names its tempo on its first line: %s\n", filepath.Base(set), line)
	}
	return 0
}

// wiringOf is a song's wiring as a sound file's midi lines: those the
// set's code has as // midi lines (fromSet), and what MIDI learn has tied
// for every song to something this song has (fromLearn): the master, a
// chain it hears, a plug-in it plays. sound is the text of the sound file
// it has already, whose lines say which plug-ins it plays too. A learnt
// knob the set has a line for is left out: the set's line wins.
func wiringOf(code, sound string, learnt []config.MidiBinding) (fromSet, fromLearn []string) {
	set := glicol.Parse(code)
	for _, p := range set.MidiPlays {
		fromSet = append(fromSet, "midi notes play "+p.Chain)
	}
	for _, m := range set.MidiMaps {
		if m.Bad == "" {
			fromSet = append(fromSet, soundfile.MidiLine(m.CC, m.Number, m.Channel, m.Text(), ""))
		}
	}
	heard := code
	if sf, err := soundfile.Parse(strings.NewReader(sound)); err == nil {
		heard = sf.Merge(code, glicol.CommentMark)
	}
	plays := func(name string) bool {
		for _, u := range glicol.Plugs(heard) {
			if strings.EqualFold(u.Name, name) {
				return true
			}
		}
		return false
	}
	for _, l := range learnt {
		kind, rest, _ := strings.Cut(l.Target, ":")
		name, _, _ := strings.Cut(rest, "\x1f")
		what := config.TargetLine(l.Target)
		if what == "" || kind == "track" && !set.Hears(name) || kind == "plugin" && !plays(name) {
			continue
		}
		taken := false
		for _, m := range set.MidiMaps {
			taken = taken || m.Bad == "" && m.CC && m.Number == l.Control && (m.Channel == 0 || m.Channel == l.Channel)
		}
		if !taken {
			fromLearn = append(fromLearn, soundfile.MidiLine(true, l.Control, l.Channel, what, "from MIDI learn"))
		}
	}
	return fromSet, fromLearn
}

// slug is a name as part of a file's name: its letters and digits, lower
// case, the rest as dashes.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	if out := strings.Trim(b.String(), "-"); out != "" {
		return out
	}
	return "sound"
}
