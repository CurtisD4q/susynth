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

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/paths"
	"github.com/susynth/susynth-glicol/internal/songstate"
	"github.com/susynth/susynth-glicol/internal/soundfile"
)

// convert writes a set's sound file from its state file: what is heard and
// was kept beside the set as the program's own data (the mix, the
// plug-ins' sounds, a tempo the set does not name) becomes lines a person
// or a script can read and write. The state file is left as it is; the
// sound file goes over it from then on.
func convert(args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: susynth-glicol convert set.glicol   (writes set.sound from set.state)")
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
	if _, err := os.Stat(out); err == nil {
		return fail(fmt.Errorf("%s is there already: it is the set's sound now, and is not written over", out))
	}
	st, err := songstate.Read(songstate.Path(set))
	if errors.Is(err, os.ErrNotExist) {
		return fail(fmt.Errorf("%s has no state file: all its sound is in its code already", filepath.Base(set)))
	}
	if err != nil {
		return fail(err)
	}
	var b strings.Builder
	base := strings.TrimSuffix(filepath.Base(set), filepath.Ext(set))
	fmt.Fprintf(&b, "# the sound of %s: its mix and its plug-ins' sounds, from %s\n", filepath.Base(set), filepath.Base(songstate.Path(set)))
	if st.Mix != nil {
		b.WriteString(mixLines(st.Mix.Master, st.Mix.Tracks))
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
	if err := safefile.Write(out, []byte(b.String()), 0o644); err != nil {
		return fail(err)
	}
	fmt.Printf("wrote %s: %d plug-in sound(s) kept in %s\n", out, len(names), soundfile.Library())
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

// mixLines are a mix as a sound file's lines: the master's controls that
// are not as the mixer starts, and each chain.
func mixLines(master engine.MixerSet, tracks map[string]engine.TrackMix) string {
	var b strings.Builder
	num := func(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }
	def := engine.DefaultMixer.Controls()
	var ms []string
	for _, c := range engine.MixerControls {
		if v, ok := master[c]; ok && c != "reset" && num(v) != num(def[c]) {
			ms = append(ms, c+" "+num(v))
		}
	}
	if len(ms) > 0 {
		b.WriteString("mix master " + strings.Join(ms, " ") + "\n")
	}
	names := make([]string, 0, len(tracks))
	for n := range tracks {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		t := tracks[n]
		l := "mix " + n + " level " + num(t.Level)
		if t.Mute {
			l += " mute"
		}
		if t.Filter != 0 {
			l += " filter " + strconv.Itoa(t.Filter)
		}
		b.WriteString(l + "\n")
	}
	return b.String()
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
