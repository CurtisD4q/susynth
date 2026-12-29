package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// isolate gives a test its own sets folder and home folder.
func isolate(t *testing.T) (home string) {
	t.Helper()
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	t.Setenv("SUSYNTH_CONFIG", t.TempDir())
	home = t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ^O opens a .glicol file anywhere, by any way of writing its path.
func TestOpenASetFromAnywhere(t *testing.T) {
	home := isolate(t)
	song := filepath.Join(home, "music", "dark trap.glicol")
	write(t, song, "o: sin 440 >> mul 0.1\n")
	wd, _ := os.Getwd()
	t.Cleanup(func() { os.Chdir(wd) })
	if err := os.Chdir(filepath.Join(home, "music")); err != nil {
		t.Fatal(err)
	}
	for _, typed := range []string{song, "~/music/dark trap.glicol", "~/music/dark trap", "./dark trap.glicol", "$HOME/music/dark trap.glicol"} {
		a := testApp()
		a.loadSet(typed)
		if a.ed.Text() != "o: sin 440 >> mul 0.1\n" || a.setFile != song || a.setName != "dark trap" || a.statusErr {
			t.Fatalf("%q: file %q name %q text %q status %q", typed, a.setFile, a.setName, a.ed.Text(), a.status)
		}
		if !strings.Contains(a.status, "from ~/music") {
			t.Errorf("%q: status %q does not say where it came from", typed, a.status)
		}
	}
}

// What cannot be a set is refused with why, and the editor keeps its code.
func TestOpenRefusesWhatIsNotASet(t *testing.T) {
	home := isolate(t)
	write(t, filepath.Join(home, "bin.glicol"), "o: sin\x00\xff")
	big := filepath.Join(home, "big.glicol")
	write(t, big, strings.Repeat("// x\n", paths.MaxSet/4))
	os.MkdirAll(filepath.Join(home, "songs"), 0o755)
	for typed, why := range map[string]string{
		"~/songs":      "is a folder",
		"~/bin.glicol": "not a text file",
		"~/big.glicol": "too big",
		"~/nosuch":     "no such file",
	} {
		a := testApp()
		before := a.ed.Text()
		a.loadSet(typed)
		if !a.statusErr || !strings.Contains(a.status, why) || a.ed.Text() != before {
			t.Errorf("%q: status %q, want %q, and the code kept", typed, a.status, why)
		}
	}
}

// A name with no / is still a saved set's.
func TestOpenBySetNameStillWorks(t *testing.T) {
	isolate(t)
	a := testApp()
	a.ed = newEditor("o: saw 110\n")
	a.saveSet("groove")
	b := testApp()
	b.loadSet("groove")
	if b.ed.Text() != "o: saw 110\n" || !inSetsFolder(b.setFile) || strings.Contains(b.status, "from ") {
		t.Fatalf("file %q status %q", b.setFile, b.status)
	}
}

// A set opened from elsewhere is saved back there: ^S offers its path. A
// path typed at ^S saves there, with .glicol added.
func TestSaveGoesBackWhereTheSetCameFrom(t *testing.T) {
	home := isolate(t)
	song := filepath.Join(home, "music", "song.glicol")
	write(t, song, "o: sin 220\n")
	a := testApp()
	a.loadSet(song)
	a.ed = newEditor("o: sin 330\n")
	a.handleKey(key{kind: kCtrl, r: 's'})
	if a.prompt == nil || string(a.prompt.buf) != "~/music/song.glicol" {
		t.Fatalf("^S offers %v", a.prompt)
	}
	a.promptKey(key{kind: kEnter})
	if b, _ := os.ReadFile(song); string(b) != "o: sin 330\n" || a.statusErr {
		t.Fatalf("saved %q, status %q", b, a.status)
	}
	a.saveSet("~/music/copy")
	if b, err := os.ReadFile(filepath.Join(home, "music", "copy.glicol")); err != nil || string(b) != "o: sin 330\n" {
		t.Fatalf("copy: %q %v", b, err)
	}
	a.saveSet("~/nowhere/song.glicol")
	if !a.statusErr || !strings.Contains(a.status, "no folder") {
		t.Fatalf("into a missing folder: %q", a.status)
	}
	if _, err := os.Stat(filepath.Join(home, "nowhere")); err == nil {
		t.Fatal("a missing folder was made")
	}
}

// Tab completes paths to folders and .glicol files, and saved sets' names.
func TestTabCompletes(t *testing.T) {
	home := isolate(t)
	write(t, filepath.Join(home, "songs", "dark trap.glicol"), "")
	write(t, filepath.Join(home, "songs", "dawn.glicol"), "")
	write(t, filepath.Join(home, "songs", "notes.txt"), "")
	write(t, filepath.Join(home, "songs", ".hidden.glicol"), "")
	os.MkdirAll(filepath.Join(home, "songs", "drafts"), 0o755)
	write(t, filepath.Join(home, "songs", "drafts", "one.glicol"), "")
	for _, c := range []struct {
		typed, want string
		fits        []string
	}{
		{"~/so", "~/songs/", nil},
		{"~/songs/d", "~/songs/d", []string{"dark trap.glicol", "dawn.glicol", "drafts/"}},
		{"~/songs/da", "~/songs/da", []string{"dark trap.glicol", "dawn.glicol"}},
		{"~/songs/dar", "~/songs/dark trap.glicol", nil},
		{"~/songs/dr", "~/songs/drafts/", nil},
		{"~/songs/drafts/", "~/songs/drafts/one.glicol", nil},
		{"~/songs/n", "~/songs/n", nil}, // notes.txt is not a set
		{"~/songs/.h", "~/songs/.hidden.glicol", nil},
		{"~/nosuch/x", "~/nosuch/x", nil},
	} {
		got, fits := complete(c.typed)
		if got != c.want || strings.Join(fits, "|") != strings.Join(c.fits, "|") {
			t.Errorf("%q: %q %q, want %q %q", c.typed, got, fits, c.want, c.fits)
		}
	}
	a := testApp()
	a.ed = newEditor("o: sin 1\n")
	a.saveSet("groove")
	a.saveSet("grime")
	if got, fits := complete("gr"); got != "gr" || len(fits) != 2 {
		t.Errorf("set names: %q %q", got, fits)
	}
	if got, _ := complete("groo"); got != "groove" {
		t.Errorf("set name: %q", got)
	}
	// in the ^O question, Tab fills it in
	a.handleKey(key{kind: kCtrl, r: 'o'})
	for _, r := range "~/songs/dar" {
		a.promptKey(key{kind: kRune, r: r})
	}
	a.promptKey(key{kind: kTab})
	a.promptKey(key{kind: kEnter})
	if a.setFile != filepath.Join(home, "songs", "dark trap.glicol") {
		t.Fatalf("^O, Tab, Enter opened %q (%s)", a.setFile, a.status)
	}
}

// Only a set in the sets folder is opened again at the next start.
func TestOnlyASavedSetIsReopened(t *testing.T) {
	home := isolate(t)
	song := filepath.Join(home, "song.glicol")
	write(t, song, "o: sin 1\n")
	if inSetsFolder(song) {
		t.Fatal("a file in the home folder is not a saved set")
	}
	p, _ := setPath("groove", chosen.Ending)
	if !inSetsFolder(p) {
		t.Fatal("a saved set is")
	}
}

// Names that differ in an accented letter complete to what they share,
// never to half of the letter.
func TestTabKeepsLettersWhole(t *testing.T) {
	home := isolate(t)
	write(t, filepath.Join(home, "é.glicol"), "a: sin 220\n")
	write(t, filepath.Join(home, "è.glicol"), "a: sin 220\n")
	got, fits := complete("~/")
	if got != "~/" || len(fits) != 2 {
		t.Errorf("~/ completes to %q, %v", got, fits)
	}
	write(t, filepath.Join(home, "café-a.glicol"), "")
	write(t, filepath.Join(home, "café-b.glicol"), "")
	if got, _ := complete("~/ca"); got != "~/café-" {
		t.Errorf("~/ca completes to %q", got)
	}
}

// Another set does not replace unsaved changes at one press: ^O says so
// first, and so does Enter on the Sets page.
func TestOpeningASetKeepsUnsavedChanges(t *testing.T) {
	isolate(t)
	a := testApp()
	a.ed = newEditor("o: sin 1\n")
	a.saveSet("groove")
	a.saveSet("grime")
	a.ed.SetText("o: sin 2\n")
	a.dirty = true
	open := func() {
		a.handleKey(key{kind: kCtrl, r: 'o'})
		if a.prompt == nil {
			return
		}
		for _, r := range "groove" {
			a.promptKey(key{kind: kRune, r: r})
		}
		a.promptKey(key{kind: kEnter})
	}
	open()
	if a.ed.Text() != "o: sin 2\n" || !strings.Contains(a.status, "unsaved changes") {
		t.Fatalf("the first ^O: %q (%s)", a.ed.Text(), a.status)
	}
	open()
	if a.ed.Text() != "o: sin 1\n" || a.dirty {
		t.Errorf("the second ^O: %q (%s)", a.ed.Text(), a.status)
	}
	a.ed.SetText("o: sin 3\n")
	a.dirty = true
	a.gotoPage(pageSets)
	enter := func() { a.pageKey(key{kind: kEnter}) }
	enter()
	if a.ed.Text() != "o: sin 3\n" || a.page != pageSets {
		t.Fatalf("the first Enter on Sets: %q (%s)", a.ed.Text(), a.status)
	}
	enter()
	if a.ed.Text() != "o: sin 1\n" || a.page != pagePlay {
		t.Errorf("the second Enter on Sets: %q (%s)", a.ed.Text(), a.status)
	}
}

// ^S with the name of another set asks before it writes over it, and the
// set that is open is saved under its own name at once.
func TestSavingAsAnotherSetAsksFirst(t *testing.T) {
	home := isolate(t)
	a := testApp()
	set := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(paths.SetsDir(), name+".glicol"))
		return string(b)
	}
	enter := key{kind: kEnter}
	save := func(as string) {
		t.Helper()
		a.handleKey(key{kind: kCtrl, r: 's'})
		if a.prompt == nil {
			t.Fatalf("nothing is asked: %s", a.status)
		}
		a.prompt.buf = []rune(as)
		a.handleKey(enter)
	}
	saved := func(what, name, want string) {
		t.Helper()
		if a.prompt != nil || a.statusErr || !strings.HasPrefix(a.status, "saved ") || set(name) != want {
			t.Errorf("%s: %s holds %q, asked %v, status %q", what, name, set(name), a.prompt, a.status)
		}
	}
	kept := func(what string) {
		t.Helper()
		if a.prompt == nil || !strings.Contains(a.prompt.label, "another set") || set("groove") != "o: sin 1\n" {
			t.Fatalf("%s: groove holds %q, asked %v, status %q", what, set("groove"), a.prompt, a.status)
		}
	}
	a.ed = newEditor("o: sin 1\n")
	save("groove")
	saved("a new name", "groove", "o: sin 1\n")
	a.ed.SetText("o: sin 2\n")
	save("grime")
	saved("another new name", "grime", "o: sin 2\n")
	a.ed.SetText("o: sin 3\n")
	save("grime")
	saved("its own name", "grime", "o: sin 3\n")
	save(filepath.Join(paths.SetsDir(), "grime.glicol"))
	saved("its own path", "grime", "o: sin 3\n")

	save("groove")
	kept("one Enter")
	a.handleKey(key{kind: kEsc})
	if a.prompt != nil || set("groove") != "o: sin 1\n" || a.setName != "grime" {
		t.Errorf("Esc: groove holds %q, %s is open", set("groove"), a.setName)
	}
	save("groove") // a question put away is asked again
	kept("after Esc")
	if string(a.prompt.buf) != "groove" {
		t.Errorf("it asks with %q", string(a.prompt.buf))
	}
	a.prompt.buf = []rune("groove-2") // and another name can be typed at it
	a.handleKey(enter)
	saved("a free name at the question", "groove-2", "o: sin 3\n")
	kept2 := set("groove")
	save("groove")
	kept("from groove-2")
	a.handleKey(enter)
	saved("Enter again", "groove", "o: sin 3\n")
	if kept2 != "o: sin 1\n" || a.setName != "groove" {
		t.Errorf("%s is open", a.setName)
	}

	// by its path, which is another way to one's own file too
	os.Symlink(paths.SetsDir(), filepath.Join(home, "sets"))
	a.ed.SetText("o: sin 4\n")
	save("~/sets/groove.glicol")
	saved("its own file by another path", "groove", "o: sin 4\n")
	save("~/sets/grime.glicol")
	if a.prompt == nil || set("grime") != "o: sin 3\n" {
		t.Errorf("another by its path: %q", set("grime"))
	}
}

// A set in a language that is not added is not opened as another's: the person is
// told which module plays it. One whose ending is nobody's is opened as before,
// with what it is read as.
func TestASetWhoseLanguageIsNotHere(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUSYNTH_DATA", t.TempDir())
	ruby, text := filepath.Join(dir, "song.rb"), filepath.Join(dir, "song.txt")
	for _, p := range []string{ruby, text} {
		if err := os.WriteFile(p, []byte("o: seq 60 >> bd 0.2\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a := layoutApp(t, "default", pagePlay)
	was := a.ed.Text()
	a.loadSet(ruby)
	if a.ed.Text() != was || !a.statusErr || !strings.Contains(a.status, "song.rb is a Sonic Pi set, and the sonicpi module, which plays .rb sets, is not added. To add it") {
		t.Errorf("it says %q, with %q in the editor", a.status, a.ed.Text())
	}
	a.loadSet(text)
	if a.ed.Text() == was || !strings.Contains(a.status, "no language here has .txt sets: it is read as Glicol") {
		t.Errorf("it says %q, with %q in the editor", a.status, a.ed.Text())
	}
	// and as it is named at the start
	b := layoutApp(t, "default", pagePlay)
	b.loadInitial(Options{File: text}, false)
	b.sayReadAs()
	if b.status != "song.txt is open: no language here has .txt sets: it is read as Glicol" || b.ed.Text() == was {
		t.Errorf("at the start it says %q", b.status)
	}
	// and of one that is not there yet, whatever was said before it
	c := layoutApp(t, "default", pagePlay)
	c.loadInitial(Options{File: filepath.Join(dir, "new.txt")}, true)
	c.say("welcome!", false)
	c.sayReadAs()
	if c.status != "new.txt is open: no language here has .txt sets: it is read as Glicol" {
		t.Errorf("of a new one it says %q", c.status)
	}
}
