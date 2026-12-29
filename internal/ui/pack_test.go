package ui

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/songpack"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/internal/soundfile"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/internal/testsamples"
)

const packedSet = "// bpm 100\n// lead plays Surge XT\n// keys plays sfz piano\n// record \\take 4 beats\n" +
	"kick: seq 60 _ 60 _ >> sp \\mykick\nsnare: seq _ 60 >> sp \\snares_1\nhat: seq 60 60 >> sp \\test_hat\n" +
	"lead: seq 72 _ >> sawsynth 0.01 0.1\nkeys: seq 60 >> sawsynth 0.01 0.1\nloop: seq 60 >> sp \\take\nlost: seq 60 >> sp \\nowhere\n"

// Alt+P packs the song, its state and the sample files it plays into one
// file; ^O with that file's path, on a computer with none of them, unpacks
// it and opens the song as it was.
func TestASongIsPackedAndOpenedElsewhere(t *testing.T) {
	a := stateApp(t)
	defer synth.LoadSamples(filepath.Join(t.TempDir(), "none"))
	altP := key{kind: kRune, r: 'P', alt: true}

	// a set with no name has nothing to be packed as
	a.handleKey(altP)
	if a.prompt != nil || !said(a, "save the set first") {
		t.Fatalf("unsaved: %+v %q", a.prompt, lastSaid(a))
	}

	wav := string(squareWAV())
	samples := paths.SamplesDir()
	for _, f := range []string{"mykick.wav", "snares/a.wav", "snares/b.wav", "unused.wav"} {
		p := filepath.Join(samples, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(wav), 0o644)
	}
	os.WriteFile(filepath.Join(samples, "mykick.url"), []byte("https://example.org/mykick.wav\n"), 0o644)
	if _, n, err := synth.LoadSamples(samples); n != 4 || err != nil {
		t.Fatalf("%d sample files, %v", n, err)
	}
	a.ed.SetText(packedSet)
	a.eng.SetMixer(engine.MixerSet{"volume": 0.6})
	a.saveSet("carried")
	a.handleKey(altP)
	if a.prompt == nil || a.prompt.kind != "pack" || !strings.HasSuffix(string(a.prompt.buf), "carried"+songpack.Ext) {
		t.Fatalf("no question, or no name offered: %+v", a.prompt)
	}
	out := t.TempDir()
	a.prompt.buf = []rune(out) // a folder: the pack takes the set's name in it
	a.handleKey(key{kind: kEnter})
	file := filepath.Join(out, "carried.to-share"+songpack.Ext)
	p, err := songpack.Open(file)
	if err != nil {
		t.Fatalf("%v: %q", err, lastSaid(a))
	}
	var names []string
	for _, f := range p.Manifest.Files {
		names = append(names, f.Name)
	}
	if got := strings.Join(names, " "); got != "carried.glicol carried.state samples/mykick.wav samples/snares/a.wav samples/snares/b.wav" {
		t.Errorf("the pack holds: %s", got)
	}
	n := p.Manifest.Needs
	if strings.Join(n.Plugins, ",") != "Surge XT" || strings.Join(n.SFZ, ",") != "piano" || strings.Join(n.Recordings, ",") != "take" || strings.Join(n.Missing, ",") != "nowhere" {
		t.Errorf("what it needs: %+v", n)
	}
	for _, w := range []string{"packed carried to give to others", "carried.working.glicolpack", "in each the set, its state and 3 sample files", "the plug-in Surge XT", "the SFZ instrument piano", "\\nowhere, which could not be found"} {
		if !said(a, w) {
			t.Errorf("it does not say %q: %q", w, lastSaid(a))
		}
	}
	// the state saved says what the song uses
	if st, err := songstate.Read(songstate.Path(a.setFile)); err != nil || st.Uses == nil || strings.Join(st.Uses.Samples, ",") != "mykick,snares_1" || strings.Join(st.Uses.Plugins, ",") != "Surge XT" {
		t.Errorf("the state's uses: %+v %v", st.Uses, err)
	}

	// another computer: no sets, no samples
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	synth.LoadSamples(paths.SamplesDir())
	b := testApp()
	b.cfg = config.Default()
	b.loadSet(file)
	if b.setName != "carried" || b.ed.Text() != packedSet || b.prompt != nil || b.eng.Mixer().Amp != 0.6 || !b.cfg.AskState {
		t.Fatalf("opened %q, master %+v, prompt %+v: %q", b.setName, b.eng.Mixer(), b.prompt, lastSaid(b))
	}
	for _, f := range []string{"mykick.wav", "snares/a.wav", "snares/b.wav"} {
		if _, err := os.Stat(filepath.Join(paths.SamplesDir(), filepath.FromSlash(f))); err != nil {
			t.Errorf("%s was not unpacked", f)
		}
	}
	if files, _ := synth.SampleFiles("snares_1"); len(files) != 2 {
		t.Errorf("the samples unpacked are not found: %v", files)
	}
	for _, w := range []string{"unpacked carried.to-share.glicolpack: the set carried, its state and 3 new sample files", "it also plays, and the pack does not hold: the plug-in Surge XT"} {
		if !said(b, w) {
			t.Errorf("it does not say %q: %q", w, lastSaid(b))
		}
	}

	// opened again, with one sample of the same name that is another sound
	os.WriteFile(filepath.Join(paths.SamplesDir(), "mykick.wav"), []byte(wav+"more"), 0o644)
	b.loadSet(file)
	if !said(b, "1 sample file of yours with the same name as the pack's, and another sound, was kept: mykick.wav") || !said(b, "(2 you had already)") {
		t.Errorf("a sample of mine: %q", lastSaid(b))
	}
	// what is no pack opens nothing
	bad := filepath.Join(out, "bad"+songpack.Ext)
	os.WriteFile(bad, []byte("hello"), 0o644)
	b.loadSet(bad)
	if b.setName != "carried" || !said(b, "the pack was not opened") {
		t.Errorf("a bad pack: %q", lastSaid(b))
	}
}

// A pack's samples may have names that the person's other sets already
// play. It is said which of them now play something else.
func TestAPackSaysWhatItChanges(t *testing.T) {
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	defer synth.LoadSamples(filepath.Join(t.TempDir(), "none"))
	other := testsamples.Kick + "_0" // a module's sample, until the pack brings a file called that
	from, wav := t.TempDir(), string(squareWAV())
	song := songpack.Song{Name: "s", Text: "o: seq 60 >> sp \\kit\n", SamplesDir: from}
	for _, f := range []string{other + ".wav", "kit/b.wav", "end/z.wav", "fresh.wav"} {
		p := filepath.Join(from, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(wav), 0o644)
		song.Samples = append(song.Samples, p)
	}
	file := filepath.Join(t.TempDir(), "s"+songpack.Ext)
	if _, err := songpack.Write(file, song); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"kit/a.wav", "kit/c.wav", "end/a.wav"} {
		p := filepath.Join(paths.SamplesDir(), filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(wav), 0o644)
	}
	synth.LoadSamples(paths.SamplesDir())
	a := testApp()
	a.cfg = config.Default()
	a.loadSet(file)
	if !said(a, `in your other sets too, \kit, \`+other+` now play other sounds: the pack's samples have those names`) {
		t.Errorf("it does not say so: %q", lastSaid(a))
	}
	if !said(a, `files of your own come first in \kit, so this set does not sound as it was packed`) {
		t.Errorf("it does not say what comes first: %q", lastSaid(a))
	}
	a.loadSet(file) // nothing is new the second time
	if said(a, "in your other sets too") && strings.Contains(lastSaid(a), "in your other sets too") {
		t.Errorf("again: %q", lastSaid(a))
	}
}

// A pack opened beside files of the same names: nothing is written over,
// the song has its own preset, and all of it is said, a note about the
// sound file too.
func TestAPackBesideFilesOfItsNames(t *testing.T) {
	a := stateApp(t)
	defer synth.LoadSamples(filepath.Join(t.TempDir(), "none"))
	put := func(rel, text string) {
		p := filepath.Join(paths.DataDir(), filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	get := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(paths.DataDir(), filepath.FromSlash(rel)))
		return string(b)
	}
	mine := filepath.Join(t.TempDir(), "My Own.fxp")
	os.WriteFile(mine, []byte("fxp"), 0o644)
	a.ed.SetText("// lead plays Surge XT\n// pad plays Dexed preset " + mine + "\nlead: seq 72 >> sawsynth 0.01 0.1\npad: seq 60 >> sawsynth 0.01 0.1\n")
	a.saveSet("theirs")
	put("library/presets/Surge XT/Bass.fxp", "their bass")
	put("sets/theirs.sound", "preset \"Surge XT\" lib:presets/Surge XT/Bass.fxp\nfile presets/Surge XT/Bass.fxp "+soundfile.Fingerprint([]byte("their bass"))+"\nmix lead nothing\n")
	file := filepath.Join(t.TempDir(), "theirs"+songpack.Ext)
	a.packSong(file)
	file = filepath.Join(filepath.Dir(file), "theirs.to-share"+songpack.Ext)
	if !said(a, "the preset file "+mine) {
		t.Errorf("a preset file it does not hold: %q", lastSaid(a))
	}

	t.Setenv("SUSYNTH_DATA", t.TempDir())
	b := testApp()
	b.cfg = config.Default()
	put("sets/theirs.sound", "mix lead level 0.1\n") // left of a set that is gone
	put("library/presets/Surge XT/Bass.fxp", "my bass")
	b.loadSet(file)
	if get("sets/theirs.sound") != "mix lead level 0.1\n" || get("library/presets/Surge XT/Bass.fxp") != "my bass" {
		t.Error("a file of mine was written over")
	}
	uses := b.sound.Uses()
	if b.setName != "theirs-2" || len(uses) != 1 || get("library/"+uses[0]) != "their bass" {
		t.Errorf("opened %q, which uses %q", b.setName, uses)
	}
	for _, w := range []string{"the set theirs-2 (theirs is taken by", "the pack's is presets/Surge XT/Bass-", "theirs-2.sound"} {
		if !said(b, w) {
			t.Errorf("it does not say %q: %q", w, lastSaid(b))
		}
	}
	put("sets/theirs-2.sound", "mix lead level 0.2\n") // changed since
	os.Remove(filepath.Join(paths.SetsDir(), "theirs.sound"))
	os.Remove(filepath.Join(paths.SetsDir(), "theirs.state"))
	put("sets/theirs.glicol", b.ed.Text())
	put("sets/theirs.sound", "mix lead level 0.2\n")
	b.loadSet(file)
	if b.setName != "theirs" || get("sets/theirs.sound") != "mix lead level 0.2\n" || !said(b, "with a sound file of your own beside it: that was kept, not the pack's") {
		t.Errorf("my own sound file: %q %q", b.setName, lastSaid(b))
	}
}

// A song is packed twice: to go on with, with its undo history, and to give
// to others, with nothing anywhere in it of what was typed and taken back.
func TestAPackToShareHasNothingToUndo(t *testing.T) {
	a := stateApp(t)
	const undone, before = "wordtakenback", "wordfrombefore"
	a.ed.SetText("// " + before + "\nbass: saw 55\n")
	a.saveSet("s")
	a.ed.Checkpoint("cut")
	a.ed.SetText("bass: saw 55\n")
	a.ed.Checkpoint("type")
	a.ed.SetText("bass: saw 55\n// " + undone + "\n")
	a.edited()
	a.handleKey(key{kind: kCtrl, r: 'z'})
	if strings.Contains(a.ed.Text(), undone) || len(a.ed.redo) != 1 || len(a.ed.undo) != 1 {
		t.Fatalf("not taken back: %q, %d to redo", a.ed.Text(), len(a.ed.redo))
	}
	a.saveSet("s")
	out := t.TempDir()
	holds := func(file string) []string {
		t.Helper()
		return holding(t, file, undone, before)
	}
	working, toShare := filepath.Join(out, "s.working"+songpack.Ext), filepath.Join(out, "s.to-share"+songpack.Ext)
	for _, typed := range []string{out, filepath.Join(out, "s"), filepath.Join(out, "s"+songpack.Ext), working, toShare} {
		a.packSong(typed)
		if files, _ := filepath.Glob(filepath.Join(out, "*")); a.statusErr || len(files) != 2 {
			t.Fatalf("%s: %v, %q", typed, files, lastSaid(a))
		}
	}
	if in := holds(working); len(in) != 1 || in[0] != "s.state" {
		t.Errorf("the working pack has the history in %v, not in its state", in)
	}
	if in := holds(toShare); len(in) != 0 {
		t.Errorf("the pack to share has it in %v", in)
	}
	for file, undo := range map[string]bool{working: true, toShare: false} {
		t.Setenv("SUSYNTH_DATA", t.TempDir())
		b := testApp()
		b.cfg = config.Default()
		b.loadSet(file)
		if b.setName != "s" || b.ed.Text() != a.ed.Text() || (len(b.ed.undo)+len(b.ed.redo) > 0) != undo {
			t.Errorf("%s opened %q %q, %d to undo", filepath.Base(file), b.setName, b.ed.Text(), len(b.ed.undo))
		}
	}
}

// holding is where a pack has one of the words: in the file's own bytes, or
// in a file in it, by its name.
func holding(t *testing.T, file string, words ...string) (in []string) {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	look := map[string]string{"the pack itself": string(raw)}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		look[f.Name] = f.Name + f.Comment + string(b)
	}
	for name, text := range look {
		if slices.ContainsFunc(words, func(w string) bool { return strings.Contains(text, w) }) {
			in = append(in, name)
		}
	}
	return in
}

// Of what was once in a song and is not now, the pack to share has nothing:
// no chain in a kept mix or in the sound file, no plug-in with its sound,
// and no folder of the person's. The working pack is whole.
func TestAPackToShareHasTheSongAsItIsNow(t *testing.T) {
	a := stateApp(t)
	a.ed.SetText("// lead plays Surge XT\n// pad plays Dexed preset /home/annasmith/own.syx\nlead: seq 60 >> sawsynth 0.01 0.1\npad: seq 48 >> sawsynth 0.01 0.1\n")
	a.saveSet("s")
	a.setSnapshots(map[string]engine.MixSnapshot{"chorus": {Tracks: map[string]engine.TrackMix{"lead": {Level: 0.5}, "secretchain": {Level: 0.2}}}})
	a.songPlugs = map[string]plughost.Saved{
		"Surge XT":    {ID: "surge", State: []byte("its sound"), Preset: "/home/hiddenfolder/p.fxp"},
		"Dexed":       {ID: "dexed", State: []byte("its sound"), Preset: "/home/annasmith/own.syx"},
		"SecretSynth": {ID: "secretid", State: []byte("its sound"), Preset: "secretpreset"},
	}
	a.songFavs = map[string][]string{"Surge XT": {"Cutoff"}, "SecretSynth": {"secretknob"}}
	a.setFavs(a.songFavs)
	sound := "mix lead level 0.7\nmix secretchain level 0.4\nsecretchain plays SecretSynth\n# secretchain is loud\n"
	if err := os.WriteFile(soundfile.Path(a.setFile), []byte(sound), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	a.packSong(out)
	working, toShare := filepath.Join(out, "s.working"+songpack.Ext), filepath.Join(out, "s.to-share"+songpack.Ext)
	for _, word := range []string{"secretchain", "SecretSynth", "secretid", "secretpreset", "secretknob", "hiddenfolder"} {
		if in := holding(t, toShare, word); len(in) != 0 {
			t.Errorf("the pack to share has %s in %v", word, in)
		}
		if in := holding(t, working, word); len(in) == 0 {
			t.Errorf("the working pack has lost %s", word)
		}
	}
	// what tells when, and where the person was looking
	for _, word := range []string{`"saved"`, `"made"`, `"view"`, `"row"`} {
		if in := holding(t, toShare, word); len(in) != 0 {
			t.Errorf("the pack to share has %s in %v", word, in)
		}
	}
	// and what the song has is there
	for _, word := range []string{"chorus", "Surge XT", "Cutoff", "mix lead level 0.7", "/home/annasmith/own.syx"} {
		if in := holding(t, toShare, word); len(in) == 0 {
			t.Errorf("the pack to share has lost %s", word)
		}
	}
	if _, ok := a.snapshots["chorus"].Tracks["secretchain"]; !ok {
		t.Error("packing changed the song's own kept mixes")
	}

	// a name that is only an ending is the set's
	out = t.TempDir()
	a.packSong(filepath.Join(out, songpack.Ext))
	if files, _ := filepath.Glob(filepath.Join(out, "*")); len(files) != 2 || filepath.Base(files[0]) != "s.to-share"+songpack.Ext {
		t.Errorf("with no name typed: %v, %q", files, lastSaid(a))
	}
}

// The chains of a set are those its JavaScript writes: what the sound file and
// a kept mix say of them is in the pack to share. Where the script fails it
// cannot be known which there are, so all is kept, and that is said.
func TestAPackToShareKeepsWhatJavaScriptWrites(t *testing.T) {
	const sound = "mix v1 level 0.3\nmix v2 mute\nv1 plays Surge XT\nset \"Surge XT\" \"Cutoff\" 0.4\n"
	for name, c := range map[string]struct {
		js     string
		unsure bool
	}{
		"it runs":  {`##return [1,2].map(i => "v" + i + ": saw " + (55 * i) + " >> mul 0.1").join("\n")#`, false},
		"it fails": {`##return nothing.like("v" + 1)#`, true},
		// the failure is the reason, and not what was said before it, nor of the next script
		"it warns, and fails": {`##warn("look out"); return nothing.like("v" + 1)#` + "\n" + `##return nothing.at.all#`, true},
		// a warning is no failure
		"it warns":  {`##warn("look out"); return [1,2].map(i => "v" + i + ": saw " + (55 * i) + " >> mul 0.1").join("\n")#`, false},
		"no sample": {`##return [1,2].map(i => "v" + i + ": saw " + (55 * i) + " >> mul 0.1").join("\n") + "\nz: seq 60 >> sp \\" + s("zzz")#`, false},
	} {
		t.Run(name, func(t *testing.T) {
			a := stateApp(t)
			t.Setenv("SUSYNTH_CACHE", engineCache)
			a.ed.SetText("// bpm 120\n" + c.js + "\no: sin 440 >> mul 0.1\n")
			a.saveSet("s")
			a.setSnapshots(map[string]engine.MixSnapshot{"chorus": {Tracks: map[string]engine.TrackMix{"v1": {Level: 0.5}, "secretchain": {Level: 0.2}}}})
			a.songPlugs = map[string]plughost.Saved{"Surge XT": {ID: "surgeid", State: []byte("its sound")}}
			if err := os.WriteFile(soundfile.Path(a.setFile), []byte(sound+"mix secretchain level 0.1\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			a.packSong(out)
			toShare := filepath.Join(out, "s.to-share"+songpack.Ext)
			for _, line := range append(strings.Split(strings.TrimSpace(sound), "\n"), "surgeid", `"v1"`) {
				if len(holding(t, toShare, line)) == 0 {
					t.Errorf("the pack to share has lost %s", line)
				}
			}
			if gone := len(holding(t, toShare, "secretchain")) == 0; gone == c.unsure {
				t.Errorf("a chain that is gone is left out: %v", gone)
			}
			if said(a, "it is not known what the set's JavaScript was to write (line 2: JavaScript failed") != c.unsure {
				t.Errorf("it says %q", lastSaid(a))
			}
		})
	}
}

// A sample that only the set's JavaScript names goes into both packs. Where the
// script cannot be run, it is said that some may be missing.
func TestSamplesThatOnlyJavaScriptNamesArePacked(t *testing.T) {
	defer synth.LoadSamples(filepath.Join(t.TempDir(), "none"))
	for name, c := range map[string]struct {
		js   string
		lost bool
	}{
		"it runs":  {`##"k: seq 60 >> sp \\my" + "kick"#`, false},
		"it fails": {`##return nothing.like("mykick")#`, true},
	} {
		t.Run(name, func(t *testing.T) {
			a := stateApp(t)
			t.Setenv("SUSYNTH_CACHE", engineCache)
			for _, f := range []string{"mykick.wav", "plain.wav", "unused.wav"} {
				os.MkdirAll(paths.SamplesDir(), 0o755)
				os.WriteFile(filepath.Join(paths.SamplesDir(), f), squareWAV(), 0o644)
			}
			synth.LoadSamples(paths.SamplesDir())
			a.ed.SetText("// bpm 120\n" + c.js + "\np: seq 60 >> sp \\plain\n")
			a.saveSet("s")
			out := t.TempDir()
			a.packSong(out)
			for _, pack := range []string{"s.working", "s.to-share"} {
				p, err := songpack.Open(filepath.Join(out, pack+songpack.Ext))
				if err != nil {
					t.Fatalf("%v: %q", err, lastSaid(a))
				}
				want := "mykick.wav plain.wav"
				if c.lost {
					want = "plain.wav"
				}
				if got := strings.Join(p.SampleFiles(), " "); got != want {
					t.Errorf("%s holds %s, not %s", pack, got, want)
				}
			}
			if said(a, "samples that it names may be missing from both") != c.lost {
				t.Errorf("it says %q", lastSaid(a))
			}
		})
	}
}
