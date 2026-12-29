package ui

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/CurtisD4q/min-base/clean"
	txt "github.com/CurtisD4q/min-base/text"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/plughost"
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

// presetFiles are the presets the set names that are files of the person's
// own, as the set has them: a pack holds a preset only when the library
// has it. One in a folder that came with the plug-in is not told of.
func (a *App) presetFiles(set *songmodel.Set) []string {
	var out []string
	home, _ := os.UserHomeDir()
	for _, u := range set.Plugs {
		if u.Preset == "" || slices.Contains(out, u.Preset) {
			continue
		}
		if st, err := os.Stat(paths.Expand(u.Preset)); err == nil && st.Mode().IsRegular() {
			out = append(out, u.Preset)
			continue
		}
		if a.plugs == nil || home == "" {
			continue
		}
		list, _ := a.plugs.Presets(u.Name)
		for _, p := range list {
			if p.Name == u.Preset && !p.Internal && strings.HasPrefix(p.Location, home+string(filepath.Separator)) {
				out = append(out, u.Preset)
				break
			}
		}
	}
	return out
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
	a.presetFiles(a.song()) // has the plug-ins list theirs, by the time there is an answer
	a.startPrompt("pack", "pack the song and what it needs, as NAME.working and NAME.to-share: ", shortPath(filepath.Join(dir, a.packName())))
}

// packName is what the set's pack is called when nothing else is said: no
// two sets' are the same.
func (a *App) packName() string {
	if a.setFile != "" && !chosen.IsSet(a.setFile) {
		return filepath.Base(chosen.Stem(a.setFile)) + songpack.Ext
	}
	return a.setName + songpack.Ext
}

// The two packs of a song: one to go on with, which has the undo history,
// and one to give to others, in which there is nothing to undo.
const (
	packWorking = ".working"
	packToShare = ".to-share"
)

// packFiles are the two packs' files, where file is what was typed for
// them: a name, or that of either. name is the set's, for one that has none.
func packFiles(file, name string) (working, toShare string) {
	file = strings.TrimSuffix(file, songpack.Ext)
	file = strings.TrimSuffix(strings.TrimSuffix(file, packWorking), packToShare)
	if file == "" || os.IsPathSeparator(file[len(file)-1]) { // an ending and no name
		file += name
	}
	return file + packWorking + songpack.Ext, file + packToShare + songpack.Ext
}

// shared is what a pack to share has of a song's sound file.
type shared struct {
	sound   []byte
	library map[string][]byte
	// lost is what was said of a script of the set's that could not be run:
	// which chains it has is not known then, and nothing said of a chain or a
	// plug-in is left out. "" is that each was.
	lost string
}

// written is a set's text as its JavaScript writes it, which may put names
// together; lost is what was said of a script that could not be run, or that it is
// still at work: the screen waits for it no longer than for a pack.
func (a *App) written(text string) (out, lost string) {
	if in := a.tongue(); in.run != nil {
		return a.scripted(in, text, packPatience)
	}
	return text, ""
}

// toShare takes out of a song's state what is not of the song as it is now:
// what can be undone, chains and plug-ins that are gone, where on this
// computer a preset is, and where the person was looking and when. It gives
// the sound file and its library files without the same.
func (a *App) toShare(st *songstate.State, text, written, unrun, setFile string) (s shared) {
	s.lost = unrun
	set := a.songOf(written)
	// a name that the set's own text has is no secret of its past
	words := map[string]bool{}
	for _, w := range chainName.FindAllString(text+"\n"+written, -1) {
		words[w] = true
	}
	chain := func(name string) bool { return s.lost != "" || inSet(set, name) }
	has := func(name string) bool { return chain(name) || words[name] }
	var gone []string
	lost := func(name string) {
		if !has(name) && !slices.Contains(gone, name) {
			gone = append(gone, name)
		}
	}
	for _, e := range slices.Concat(st.Undo, st.Redo) {
		for l := range strings.Lines(e.Text) {
			if m := chainHead.FindStringSubmatch(l); m != nil {
				lost(m[1])
			}
		}
	}
	mixes := map[string]engine.MixSnapshot{}
	for name, m := range st.Snapshots {
		tracks := map[string]engine.TrackMix{}
		for track, t := range m.Tracks {
			if chain(track) {
				tracks[track] = t
			} else {
				lost(track)
			}
		}
		m.Tracks = tracks
		mixes[name] = m
	}
	if st.Snapshots != nil {
		st.Snapshots = mixes
	}

	// the plug-ins of the set, with those its sound file gives its chains
	sound, _ := os.ReadFile(soundfile.Path(setFile))
	every := func(string) bool { return true }
	whole := written
	if sf, err := soundfile.Parse(strings.NewReader(soundfile.Share(string(sound), gone, has, every))); err == nil {
		whole = sf.Merge(written, a.mark())
	}
	plugs := a.outsideOf(a.songOf(whole)).needs.Plugins
	plug := func(name string) bool {
		return s.lost != "" || slices.ContainsFunc(plugs, func(p string) bool {
			return strings.EqualFold(p, name) || strings.EqualFold(plughost.BaseName(p), name)
		})
	}
	if sound != nil {
		s.sound = []byte(soundfile.Share(string(sound), gone, has, plug))
		if sf, err := soundfile.Parse(strings.NewReader(string(s.sound))); err == nil {
			s.library = sf.Carried()
		}
	}
	saved := map[string]plughost.Saved{}
	for name, v := range st.Plugins {
		if plug(name) {
			if strings.ContainsAny(v.Preset, `/\`) && !strings.Contains(text, v.Preset) && !strings.Contains(written, v.Preset) {
				v.Preset = "" // where a file is on this computer
			}
			saved[name] = v
		}
	}
	favs := map[string][]string{}
	for name, v := range st.Favourites {
		if plug(name) {
			favs[name] = v
		}
	}
	st.Plugins, st.Favourites = saved, favs
	st.Undo, st.Redo, st.View, st.Saved = nil, nil, nil, time.Time{}
	return s
}

// chainName is a word that could be a chain's name.
var chainName = regexp.MustCompile(`~?[a-z][a-z0-9_]*`)

// packSong writes the song in the editor, its state as it is now and the
// sample files it plays into two files (songpack): one with the undo
// history and one without. It says what is in them and what could not be.
func (a *App) packSong(typed string) {
	file, err := filepath.Abs(paths.Expand(typed))
	if err != nil {
		a.say("pack: "+withoutPath(err), true)
		return
	}
	if st, err := os.Stat(file); err == nil && st.IsDir() {
		file = filepath.Join(file, a.packName())
	}
	working, toShare := packFiles(file, strings.TrimSuffix(a.packName(), songpack.Ext))
	text := a.ed.Text()
	// what it plays is asked of it as its JavaScript writes it, which may
	// name samples and plug-ins that the text does not
	written, lost := a.written(text)
	asked := written
	if lost != "" && written == text { // as it stands: no script has been run
		asked = live.Unscripted(a.tongue().run, text)
	}
	set := a.songOf(asked)
	out := a.outsideOf(set)
	out.needs.Presets = a.presetFiles(set)
	setFile := a.setFile
	if setFile == "" {
		setFile = filepath.Join(paths.SetsDir(), chosen.SetFile(a.setName))
	}
	st := a.stateNow(setFile)
	st.Uses = out.uses()
	withHistory, err := st.Bytes()
	share := a.toShare(st, text, written, lost, setFile)
	final, ferr := st.Bytes()
	if err = cmp.Or(err, ferr); err != nil {
		a.say("pack: "+withoutPath(err), true)
		return
	}
	song := songpack.Song{Name: a.setName, Text: text, State: withHistory, SamplesDir: a.samplesDir(), Samples: out.files, Needs: out.needs}
	// its sound file as it is on disk, and the library files that names
	if b, err := os.ReadFile(soundfile.Path(setFile)); err == nil {
		song.Sound = b
		if sf, err := soundfile.Read(soundfile.Path(setFile)); err == nil {
			song.Library = sf.Carried()
		}
	}
	if _, err := songpack.Write(working, song); err != nil {
		a.say("the song was not packed: "+withoutPath(err), true)
		return
	}
	song.State, song.Sound, song.Library, song.Undated = final, share.sound, share.library, true
	m, err := songpack.Write(toShare, song)
	if err != nil {
		a.say("the pack to share was not written: "+withoutPath(err)+" ("+shortPath(working)+" was, and has your undo history)", true)
		return
	}
	var bytes int64
	for _, f := range m.Files {
		bytes += f.Bytes
	}
	msg := fmt.Sprintf("packed %s to give to others, with nothing to undo: %s, and to go on with, with your undo history: %s · in each the set, its state and %s (%s)", a.setName, shortPath(toShare), filepath.Base(working), txt.Count(len(out.files), "sample file"), size(bytes))
	if a.dirty {
		msg += ", as the editor has it (not yet saved)"
	}
	if share.lost != "" {
		msg += " · it is not known what the set's JavaScript was to write (" + clean.Line(share.lost) + "): samples that it names may be missing from both, and chains and plug-ins that are gone may still be named in the pack to share"
	}
	a.say(msg+needsSaid(m.Needs, "not in it, for whoever opens it to have"), len(m.Needs.Missing) > 0 || share.lost != "")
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
	if len(n.Presets) > 0 {
		parts = append(parts, plural(len(n.Presets), "the preset file", "the preset files")+" "+strings.Join(n.Presets, ", ")+" (k on the plug-in's presets keeps one in the library, and a pack made then holds it)")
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
	libAdded, libBeside, err := p.UnpackLibrary(soundfile.Library())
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
	if a.setName != u.Set { // it did not open, and that has been said
		return
	}
	wrong := ""
	if a.statusErr { // it opened, with something to say of its state or its sound file
		wrong = a.status
	}
	msg := "unpacked " + filepath.Base(file) + ": the set " + u.Set
	if u.Renamed {
		msg += " (" + p.Manifest.Set + " is taken by a set, a state or a sound file of yours, left as it is)"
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
	if n := len(libBeside); n > 0 {
		msg += fmt.Sprintf(" (your library has %s of the same name with another sound, left as %s: the pack's %s %s)", plural(n, "a file", "files"), plural(n, "it is", "they are"), plural(n, "is", "are"), strings.Join(libBeside, ", "))
	}
	msg += " and " + txt.Count(len(u.Added), "new sample file")
	if n := len(u.Had); n > 0 {
		msg += fmt.Sprintf(" (%d you had already)", n)
	}
	if n := len(u.Kept); n > 0 {
		msg += fmt.Sprintf(" · %s of yours with the same name as the pack's, and another sound, %s kept: %s", txt.Count(n, "sample file"), plural(n, "was", "were"), strings.Join(u.Kept, ", "))
	}
	first := yoursFirst(a.song().SampleNames, p.SampleFiles(), a.samplesDir())
	if len(first) > 0 {
		msg += " · files of your own come first in " + strings.Join(first, ", ") + ", so this set does not sound as it was packed"
	}
	if n := len(u.Own); n > 0 {
		msg += " · you had this set already, with a " + strings.Join(u.Own, " and a ") + " of your own beside it: " + plural(n, "that was", "those were") + " kept, not the pack's"
	}
	others := nowOthers(was)
	if len(others) > 0 {
		msg += " · in your other sets too, " + strings.Join(others, ", ") + plural(len(others), " now plays another sound", " now play other sounds") + ": the pack's samples have those names"
	}
	msg += needsSaid(p.Manifest.Needs, "it also plays, and the pack does not hold")
	if wrong != "" {
		msg += " · " + wrong
	}
	a.say(msg, len(u.Kept)+len(others)+len(first) > 0 || wrong != "")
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

// yoursFirst are the names in a set just unpacked that play files of the
// person's own before the pack's: a bank of theirs has its name, and files
// that come before. files are the pack's, by their paths in the samples
// folder dir.
func yoursFirst(names, files []string, dir string) []string {
	var out []string
	for _, name := range names {
		have, _ := synth.SampleFiles(name)
		mine, packs := false, false // one of yours has come; and one of the pack's after it
		for _, f := range have {
			rel, err := filepath.Rel(dir, f)
			if err != nil || !slices.Contains(files, rel) {
				mine = true
			} else if mine {
				packs = true
			}
		}
		if packs && !slices.Contains(out, `\`+name) {
			out = append(out, `\`+name)
		}
	}
	return out
}

// uses is what a state file says the song uses.
func (o outside) uses() *songstate.Uses {
	if len(o.samples)+len(o.needs.Plugins)+len(o.needs.SFZ) == 0 {
		return nil
	}
	return &songstate.Uses{Samples: o.samples, Plugins: o.needs.Plugins, SFZ: o.needs.SFZ}
}
