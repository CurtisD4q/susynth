package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	txt "github.com/CurtisD4q/min-base/text"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/songpack"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/internal/soundfile"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// outside is what a set plays that is neither in it nor in the program.
type outside struct {
	samples []string // the samples it names that are files in the samples folder
	files   []string // those files
	needs   songpack.Needs
}

// outsideOf finds what the set plays from outside itself.
func (a *App) outsideOf(set *songmodel.Set) outside {
	var o outside
	add := func(list *[]string, name string) {
		if !slices.Contains(*list, name) {
			*list = append(*list, name)
		}
	}
	recorded := map[string]bool{}
	for _, t := range set.Takes {
		recorded[t.Name] = true
		add(&o.needs.Recordings, t.Name)
	}
	for _, sample := range set.SampleNames {
		if recorded[sample] {
			continue
		}
		files, builtin := synth.SampleFiles(sample)
		switch {
		case builtin:
		case len(files) == 0:
			add(&o.needs.Missing, sample)
		default:
			add(&o.samples, sample)
			for _, f := range files {
				add(&o.files, f)
			}
		}
	}
	for _, u := range set.Plugs {
		switch {
		case u.Builtin, u.Voice, u.Tone, u.Slices != nil: // built in: nothing to carry
		case u.SFZ:
			add(&o.needs.SFZ, u.Name)
		default:
			add(&o.needs.Plugins, u.Name)
		}
	}
	for _, b := range set.Buses {
		if b.Plugin != "" {
			add(&o.needs.Plugins, b.Plugin)
		}
	}
	return o
}

// askPack (Alt+P) asks where to put the song's pack.
func (a *App) askPack() {
	if a.setName == "" {
		a.say("save the set first (^S): a pack is named after it", true)
		return
	}
	dir := paths.SetsDir()
	if a.setFile != "" {
		dir = filepath.Dir(a.setFile)
	}
	a.startPrompt("pack", "pack the song and what it needs into: ", shortPath(filepath.Join(dir, a.packName())))
}

// packName is what the set's pack is called when nothing else is said: no
// two sets' are the same.
func (a *App) packName() string {
	if a.setFile != "" && !chosen.IsSet(a.setFile) {
		return filepath.Base(chosen.Stem(a.setFile)) + songpack.Ext
	}
	return a.setName + songpack.Ext
}

// packSong writes the song in the editor, its state as it is now and the
// sample files it plays into one file (songpack), and says what is in it
// and what could not be.
func (a *App) packSong(typed string) {
	file, err := filepath.Abs(paths.Expand(typed))
	if err != nil {
		a.say("pack: "+withoutPath(err), true)
		return
	}
	if st, err := os.Stat(file); err == nil && st.IsDir() {
		file = filepath.Join(file, a.packName())
	} else if filepath.Ext(file) != songpack.Ext {
		file += songpack.Ext
	}
	text := a.ed.Text()
	out := a.outsideOf(a.songOf(text))
	setFile := a.setFile
	if setFile == "" {
		setFile = filepath.Join(paths.SetsDir(), chosen.SetFile(a.setName))
	}
	state, err := a.stateNow(setFile).Bytes()
	if err != nil {
		a.say("pack: "+withoutPath(err), true)
		return
	}
	song := songpack.Song{Name: a.setName, Text: text, State: state, SamplesDir: a.samplesDir(), Samples: out.files, Needs: out.needs}
	// its sound file as it is on disk, and the library files that names
	if b, err := os.ReadFile(soundfile.Path(setFile)); err == nil {
		song.Sound = b
		if sf, err := soundfile.Read(soundfile.Path(setFile)); err == nil {
			song.Library = sf.Carried()
		}
	}
	m, err := songpack.Write(file, song)
	if err != nil {
		a.say("the song was not packed: "+withoutPath(err), true)
		return
	}
	var bytes int64
	for _, f := range m.Files {
		bytes += f.Bytes
	}
	msg := fmt.Sprintf("packed %s into %s: the set, its state and %s (%s)", a.setName, shortPath(file), txt.Count(len(out.files), "sample file"), size(bytes))
	if a.dirty {
		msg += ", as the editor has it (not yet saved)"
	}
	a.say(msg+needsSaid(m.Needs, "not in it, for whoever opens it to have"), len(m.Needs.Missing) > 0)
}

// size says a number of bytes in words.
func size(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d kB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}

// needsSaid says what a pack does not hold.
func needsSaid(n songpack.Needs, lead string) string {
	var parts []string
	if len(n.Plugins) > 0 {
		parts = append(parts, plural(len(n.Plugins), "the plug-in", "the plug-ins")+" "+strings.Join(n.Plugins, ", "))
	}
	if len(n.SFZ) > 0 {
		parts = append(parts, plural(len(n.SFZ), "the SFZ instrument", "the SFZ instruments")+" "+strings.Join(n.SFZ, ", "))
	}
	if len(n.Recordings) > 0 {
		parts = append(parts, "what the set records as it plays (\\"+strings.Join(n.Recordings, ", \\")+")")
	}
	if len(n.Missing) > 0 {
		parts = append(parts, plural(len(n.Missing), "the sample", "the samples")+" \\"+strings.Join(n.Missing, ", \\")+", which could not be found")
	}
	if len(parts) == 0 {
		return ""
	}
	return " · " + lead + ": " + strings.Join(parts, "; ")
}

// plural is one when n is 1, and many otherwise.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// isPack reports whether a name typed at ^O is a pack's.
func isPack(name string) bool {
	return strings.EqualFold(filepath.Ext(strings.TrimSpace(name)), songpack.Ext)
}

// openPack (^O with a pack's path) unpacks a pack: its set and state into
// the sets folder and its sample files into the samples folder, writing
// over nothing that is there, and opens the set.
func (a *App) openPack(typed string) {
	file, err := filepath.Abs(paths.Expand(typed))
	var p *songpack.Pack
	if err == nil {
		p, err = songpack.Open(file)
	}
	if err != nil {
		a.say("the pack was not opened: "+withoutPath(err), true)
		return
	}
	if a.toLoad(p.SetFile(), func() { a.openPack(typed) }) {
		return
	}
	if _, err := paths.Ensure(paths.SetsDir()); err != nil {
		a.say("the pack was not opened: "+withoutPath(err), true)
		return
	}
	// the library's files first: the set's sound file names them
	libAdded, libKept, err := p.UnpackLibrary(soundfile.Library())
	if err != nil {
		a.say("the pack was not all unpacked: "+withoutPath(err), true)
		return
	}
	was := soundsOf(p.SampleFiles())
	u, err := p.Unpack(paths.SetsDir(), a.samplesDir())
	if err != nil {
		a.say("the pack was not all unpacked: "+withoutPath(err), true)
		return
	}
	if len(u.Added) > 0 {
		a.reloadSamples(false) // so the set finds them
	}
	a.loadSetAs(u.Set, unpacked)
	if a.statusErr {
		return
	}
	msg := "unpacked " + filepath.Base(file) + ": the set " + u.Set
	if u.Renamed {
		msg += " (another set is called " + p.Manifest.Set + ", and was left as it is)"
	}
	if u.State {
		msg += ", its state"
	}
	if u.Sound {
		msg += ", its sound file"
	}
	if n := len(libAdded); n > 0 {
		msg += ", " + txt.Count(n, "library file")
	}
	if n := len(libKept); n > 0 {
		msg += fmt.Sprintf(" (%s in your library with another sound %s kept: %s)", txt.Count(n, "file"), plural(n, "was", "were"), strings.Join(libKept, ", "))
	}
	msg += " and " + txt.Count(len(u.Added), "new sample file")
	if n := len(u.Had); n > 0 {
		msg += fmt.Sprintf(" (%d you had already)", n)
	}
	if n := len(u.Kept); n > 0 {
		msg += fmt.Sprintf(" · %s of yours with the same name as the pack's, and another sound, %s kept: %s", txt.Count(n, "sample file"), plural(n, "was", "were"), strings.Join(u.Kept, ", "))
	}
	others := nowOthers(was)
	if len(others) > 0 {
		msg += " · in your other sets too, " + strings.Join(others, ", ") + plural(len(others), " now plays another sound", " now play other sounds") + ": the pack's samples have those names"
	}
	a.say(msg+needsSaid(p.Manifest.Needs, "it also plays, and the pack does not hold"), len(u.Kept)+len(others) > 0)
}

// sound is what a sample's name plays: the files behind it, or one of the
// language's own.
type sound struct {
	files []string
	own   bool
}

// soundsOf is what plays now for the names some files of a samples folder
// will have, for those that play anything.
func soundsOf(files []string) map[string]sound {
	out := map[string]sound{}
	for _, f := range files {
		name := synth.BankOf(f)
		if files, own := synth.SampleFiles(name); own || len(files) > 0 {
			out[name] = sound{files, own}
		}
	}
	return out
}

// nowOthers are the names, as a set has them, that play another sound than
// they did. More files after those a name had change nothing.
func nowOthers(was map[string]sound) []string {
	var out []string
	for name, w := range was {
		files, own := synth.SampleFiles(name)
		if own != w.own || len(files) < len(w.files) || !slices.Equal(files[:len(w.files)], w.files) {
			out = append(out, `\`+name)
		}
	}
	slices.Sort(out)
	return out
}

// uses is what a state file says the song uses.
func (o outside) uses() *songstate.Uses {
	if len(o.samples)+len(o.needs.Plugins)+len(o.needs.SFZ) == 0 {
		return nil
	}
	return &songstate.Uses{Samples: o.samples, Plugins: o.needs.Plugins, SFZ: o.needs.SFZ}
}
