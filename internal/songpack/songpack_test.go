package songpack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t testing.TB, path, text string) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func song(t testing.TB) (Song, string) {
	t.Helper()
	samples := t.TempDir()
	return Song{
		Name: "my song", Text: "o: seq 60 >> sp \\kicks\n", State: []byte(`{"version":1}` + "\n"),
		SamplesDir: samples,
		Samples: []string{
			write(t, filepath.Join(samples, "kicks", "One.wav"), "RIFFone"),
			write(t, filepath.Join(samples, "kicks", "two.wav"), "RIFFtwo"),
			write(t, filepath.Join(samples, "snap.flac"), "fLaC"),
			write(t, filepath.Join(samples, "snap.url"), "https://example.org/snap.flac"), // as packs once held them: not unpacked
			filepath.Join(samples, "snap.flac"),                                           // named twice: carried once
		},
		Needs: Needs{Plugins: []string{"Surge XT"}, SFZ: []string{"piano"}},
	}, samples
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestASongPackedIsTheSongUnpacked(t *testing.T) {
	s, _ := song(t)
	file := filepath.Join(t.TempDir(), "my song"+Ext)
	m, err := Write(file, s)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Files) != 6 || m.Set != "my song" || m.Needs.Empty() {
		t.Fatalf("the list: %+v", m)
	}
	p, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if p.Manifest.Needs.Plugins[0] != "Surge XT" || p.Manifest.Needs.SFZ[0] != "piano" {
		t.Errorf("needs: %+v", p.Manifest.Needs)
	}
	sets, samples := t.TempDir(), t.TempDir()
	write(t, filepath.Join(samples, "kicks", "two.wav"), "RIFFmine") // theirs differs: mine is kept
	write(t, filepath.Join(samples, "snap.flac"), "fLaC")            // the same already
	u, err := p.Unpack(sets, samples)
	if err != nil {
		t.Fatal(err)
	}
	if u.Set != "my song" || u.Renamed || !u.State || strings.Join(u.Added, " ") != filepath.Join("kicks", "One.wav") ||
		strings.Join(u.Had, " ") != "snap.flac" || strings.Join(u.Kept, " ") != filepath.Join("kicks", "two.wav") {
		t.Errorf("unpacked: %+v", u)
	}
	if read(t, u.SetPath) != s.Text || read(t, filepath.Join(sets, "my song.state")) != string(s.State) ||
		read(t, filepath.Join(samples, "kicks", "One.wav")) != "RIFFone" || read(t, filepath.Join(samples, "kicks", "two.wav")) != "RIFFmine" {
		t.Error("the files unpacked are not the files packed")
	}

	// again: the same set is not a second set, and the state saved since stays
	write(t, filepath.Join(sets, "my song.state"), "saved since")
	if u, err = p.Unpack(sets, samples); err != nil || u.Set != "my song" || u.Renamed || u.State || strings.Join(u.Own, ",") != "state" || len(u.Added) != 0 || read(t, filepath.Join(sets, "my song.state")) != "saved since" {
		t.Errorf("unpacked twice: %+v %v", u, err)
	}
	// a set of that name that is another: it and its state stay, and the pack's has a number
	write(t, filepath.Join(sets, "my song.glicol"), "o: sin 440\n")
	write(t, filepath.Join(sets, "my song.state"), "mine")
	u, err = p.Unpack(sets, samples)
	if err != nil || u.Set != "my song-2" || !u.Renamed || read(t, filepath.Join(sets, "my song.glicol")) != "o: sin 440\n" ||
		read(t, filepath.Join(sets, "my song.state")) != "mine" || read(t, filepath.Join(sets, "my song-2.state")) != string(s.State) {
		t.Errorf("a name taken: %+v %v", u, err)
	}
}

func TestWhatASongCannotPack(t *testing.T) {
	s, samples := song(t)
	dir := t.TempDir()
	for name, change := range map[string]func(*Song){
		"is not a name a set can have": func(s *Song) { s.Name = "../up" },
		"is not in the samples folder": func(s *Song) { s.Samples = []string{write(t, filepath.Join(dir, "out.wav"), "x")} },
		"no such file":                 func(s *Song) { s.Samples = []string{filepath.Join(samples, "gone.wav")} },
		"too big":                      func(s *Song) { s.Text = strings.Repeat("x", maxFile+1) },
	} {
		c := s
		change(&c)
		file := filepath.Join(dir, "bad"+Ext)
		if _, err := Write(file, c); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := os.Stat(file); err == nil {
			t.Errorf("%s: a pack was written all the same", name)
		}
	}
}

// zipOf makes a zip of files, with the list a pack of them would have.
func zipOf(t *testing.T, files map[string]string, list string) string {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, text := range files {
		w, _ := z.Create(name)
		w.Write([]byte(text))
	}
	if list != "" {
		w, _ := z.Create(listName)
		w.Write([]byte(list))
	}
	z.Close()
	return write(t, filepath.Join(t.TempDir(), "x"+Ext), buf.String())
}

// A pack comes from someone else: one that holds anything a song's pack
// does not, or names a file outside where its files go, is not opened.
func TestAPackThatIsNotOneIsNotOpened(t *testing.T) {
	good := `{"version":1,"set":"s","files":[]}`
	for why, file := range map[string]string{
		"is not a pack: zip":                    write(t, filepath.Join(t.TempDir(), "words"+Ext), "hello"),
		"has no pack.json":                      zipOf(t, map[string]string{"s.glicol": "o: sin 1"}, ""),
		"does not read":                         zipOf(t, map[string]string{"s.glicol": "o: sin 1"}, "{"),
		"names no version":                      zipOf(t, map[string]string{"s.glicol": "o: sin 1"}, `{"set":"s"}`),
		"packed by a later":                     zipOf(t, map[string]string{"s.glicol": "o: sin 1"}, `{"version":9,"set":"s"}`),
		"is not a name a set can have":          zipOf(t, map[string]string{"s.glicol": "o: sin 1"}, `{"version":1,"set":"../s"}`),
		"its set t.glicol is not in it":         zipOf(t, map[string]string{"s.glicol": "o: sin 1"}, `{"version":1,"set":"t"}`),
		"which its list does not name":          zipOf(t, map[string]string{"s.glicol": "o: sin 1"}, good),
		`"../s.glicol", which is nothing`:       zipOf(t, map[string]string{"../s.glicol": "o: sin 1"}, good),
		"nothing a song's pack holds":           zipOf(t, map[string]string{"s.glicol": "", "run.sh": "#!/bin/sh"}, good),
		`"samples/a/b/c.wav", which is nothing`: zipOf(t, map[string]string{"s.glicol": "", "samples/a/b/c.wav": "x"}, good),
		`"samples/../../x.wav" is not a plain`:  zipOf(t, map[string]string{"s.glicol": "", "samples/../../x.wav": "x"}, good),
		`"samples/.hidden.wav", which`:          zipOf(t, map[string]string{"s.glicol": "", "samples/.hidden.wav": "x"}, good),
		`"samples/k/run.exe", which`:            zipOf(t, map[string]string{"s.glicol": "", "samples/k/run.exe": "x"}, good),
		`"sub/s.glicol", which is nothing`:      zipOf(t, map[string]string{"sub/s.glicol": "o: sin 1"}, good),
		"is damaged":                            zipOf(t, map[string]string{"s.glicol": "o: sin 1"}, `{"version":1,"set":"s","files":[{"name":"s.glicol","bytes":8,"sha256":"00"}]}`),
		"no such file":                          filepath.Join(t.TempDir(), "none"+Ext),
	} {
		if p, err := Open(file); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("want %q: %v %+v", why, err, p)
		}
	}
	// a pack with a second set in it, though listed, is not one
	s, _ := song(t)
	file := filepath.Join(t.TempDir(), "two"+Ext)
	m, _ := Write(file, s)
	extra := map[string]string{"other.glicol": "o: sin 1"}
	sum := sha256.Sum256([]byte(extra["other.glicol"]))
	m.Files = append(m.Files, File{Name: "other.glicol", SHA256: hex.EncodeToString(sum[:])})
	list, _ := json.Marshal(m)
	z, _ := zip.OpenReader(file)
	for _, f := range z.File {
		if f.Name != listName {
			r, _ := f.Open()
			var b bytes.Buffer
			b.ReadFrom(r)
			extra[f.Name] = b.String()
		}
	}
	z.Close()
	if _, err := Open(zipOf(t, extra, string(list))); err == nil || !strings.Contains(err.Error(), `holds "other.glicol"`) {
		t.Errorf("a pack with two sets: %v", err)
	}
}

// A pack carries the song's sound file and the library files it names,
// and puts them back without writing over what is there.
func TestPackCarriesTheSound(t *testing.T) {
	file := filepath.Join(t.TempDir(), "s"+Ext)
	_, err := Write(file, Song{Name: "s", Text: "a: sin 440", Sound: []byte("state \"Dexed\" states/bell.state\n"),
		Library: map[string][]byte{"states/bell.state": []byte("{}"), "presets/Surge XT/Deep Sub.fxp": []byte("fxp")}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Write(filepath.Join(t.TempDir(), "x"+Ext), Song{Name: "x", Text: "a: sin 440", Library: map[string][]byte{"../x": nil}}); err == nil {
		t.Error("a library name outside presets/ and states/ should not be packed")
	}
	p, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	sets, lib := t.TempDir(), t.TempDir()
	write(t, filepath.Join(lib, "states", "bell.state"), "mine")
	added, beside, err := p.UnpackLibrary(lib)
	if err != nil || strings.Join(added, ",") != "presets/Surge XT/Deep Sub.fxp,states/bell-44136f.state" || strings.Join(beside, ",") != "states/bell-44136f.state" ||
		read(t, filepath.Join(lib, "states", "bell.state")) != "mine" || read(t, filepath.Join(lib, "states", "bell-44136f.state")) != "{}" {
		t.Errorf("the library: added %v beside %v %v", added, beside, err)
	}
	u, err := p.Unpack(sets, t.TempDir())
	if err != nil || !u.Sound || read(t, filepath.Join(sets, "s.sound")) != "state \"Dexed\" states/bell-44136f.state\n" {
		t.Errorf("the sound file: %+v %v", u, err)
	}
}

// Opening a pack again changes nothing, though a file of its had to be
// given another name the first time.
func TestAPackOpenedTwiceBesideAnotherFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "s"+Ext)
	if _, err := Write(file, Song{Name: "s", Text: "a: sin 440", State: []byte("{}"), Sound: []byte("preset \"Dexed\" lib:presets/Dexed/Bell.syx\n"),
		Library: map[string][]byte{"presets/Dexed/Bell.syx": []byte("theirs")}}); err != nil {
		t.Fatal(err)
	}
	sets, lib := t.TempDir(), t.TempDir()
	write(t, filepath.Join(lib, "presets", "Dexed", "Bell.syx"), "mine")
	for i := range 2 {
		p, err := Open(file)
		if err != nil {
			t.Fatal(err)
		}
		added, beside, err := p.UnpackLibrary(lib)
		if err != nil || len(added) != 1-i || len(beside) != 1 {
			t.Errorf("time %d: added %v beside %v %v", i+1, added, beside, err)
		}
		u, err := p.Unpack(sets, t.TempDir())
		if err != nil || u.Set != "s" || u.Renamed || u.Sound != (i == 0) || len(u.Own) != 0 {
			t.Errorf("time %d: %+v %v", i+1, u, err)
		}
	}
}

// A state or a sound file left where a set was would give a pack's set of
// that name its sound: the set has another name.
func TestASetIsNotPutBesideWhatIsLeftOfAnother(t *testing.T) {
	file := filepath.Join(t.TempDir(), "s"+Ext)
	if _, err := Write(file, Song{Name: "s", Text: "a: sin 440", State: []byte("theirs")}); err != nil {
		t.Fatal(err)
	}
	for _, left := range []string{"s.state", "s.sound"} {
		p, err := Open(file)
		if err != nil {
			t.Fatal(err)
		}
		sets := t.TempDir()
		write(t, filepath.Join(sets, left), "mine")
		u, err := p.Unpack(sets, t.TempDir())
		if err != nil || u.Set != "s-2" || !u.Renamed || !u.State || read(t, filepath.Join(sets, left)) != "mine" || read(t, filepath.Join(sets, "s-2.state")) != "theirs" {
			t.Errorf("beside %s: %+v %v", left, u, err)
		}
	}
}

// A set's file that cannot be read is said to be so: it is not taken for
// another set of that name, with every number tried after it.
func TestASetThatCannotBeReadIsSaid(t *testing.T) {
	file := filepath.Join(t.TempDir(), "s"+Ext)
	if _, err := Write(file, Song{Name: "s", Text: "a: sin 440"}); err != nil {
		t.Fatal(err)
	}
	p, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	sets := t.TempDir()
	if err := os.Mkdir(filepath.Join(sets, "s.glicol"), 0o755); err != nil { // nothing reads a folder as a file
		t.Fatal(err)
	}
	u, err := p.Unpack(sets, t.TempDir())
	if err == nil || strings.Contains(err.Error(), "too many") || u.Renamed {
		t.Errorf("%+v %v", u, err)
	}
	if in, _ := os.ReadDir(sets); len(in) != 1 {
		t.Errorf("written beside it: %v", in)
	}
}
