package ui

import (
	"crypto/sha256"
	"fmt"
	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/presets"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CurtisD4q/susynth/kit/lang/langtest"
)

// The panes that name no language work on a set in another one: the
// arrangement makes and changes sections in that language's comments, and
// says its word for a part.
func TestArrangementInAnotherLanguage(t *testing.T) {
	a := testApp()
	a.lang = langtest.Taps.Reader
	a.ed = newEditor("# bpm 100\ntempo 100\ntune: 60 _ 62\nkick!: x _ x _\n")
	a.lineSnap = a.ed.Lines()
	a.arrangeKey(key{kind: kRune, r: 'n'})
	if got := a.ed.Text(); !strings.HasPrefix(got, "# bpm 100\n# section intro 8 bars: all\n") {
		t.Fatalf("n in a set with no sections gives:\n%s", got)
	}
	if !strings.Contains(a.status, "every line, 8 bars") || strings.Contains(a.status, "chain") {
		t.Errorf("it says %q", a.status)
	}
	a.arr.row, a.arr.col = arrChains+1, 0 // kick, in the intro
	a.arrangeKey(key{kind: kRune, r: ' '})
	if got := a.ed.Text(); !strings.Contains(got, "# section intro 8 bars: tune\n") {
		t.Errorf("Space on kick gives:\n%s", got)
	}
	if set := a.song(); len(set.Song.Sections) != 1 || set.Song.Sections[0].Plays("kick") || !set.Song.Sections[0].Plays("tune") {
		t.Errorf("the song is %+v", set.Song)
	}
}

// What only some languages can do is not done, and is said, for a set in
// a language that cannot: nothing is written and nothing breaks.
func TestALanguageWithoutAnAbilitySaysSo(t *testing.T) {
	a := testApp()
	a.lang = langtest.Taps.Reader
	code := "# bpm 100\ntempo 100\ntune: 60 _ 62\n"
	a.ed = newEditor(code)
	a.lineSnap = a.ed.Lines()
	a.ed.row = 2
	for name, do := range map[string]func(){
		"the note under the cursor": a.askNote,
		"transposing":               func() { a.transpose(1) },
		"a preset":                  func() { a.presetChain = "tune"; a.savePreset("mine") },
	} {
		a.status = ""
		do()
		if !strings.Contains(a.status, "taps has no way to") {
			t.Errorf("%s: it says %q", name, a.status)
		}
		if a.ed.Text() != code {
			t.Errorf("%s changed the set:\n%s", name, a.ed.Text())
		}
	}
	// it brings no presets, and reads its own from files of its own ending
	dir := t.TempDir()
	old := presetsDir
	presetsDir = func() string { return dir }
	t.Cleanup(func() { presetsDir = old })
	testShelf.Save(dir, presets.Preset{Name: "glic", Code: "g: sin 440"}, false)
	if _, err := a.shelf().Save(dir, presets.Preset{Name: "knock", About: "Two knocks.", Code: "door: 60 _ 60"}, false); err != nil {
		t.Fatal(err)
	}
	if got := a.presetItems(); len(got) != 1 || got[0].name != "knock" || got[0].example != "# Two knocks.\ndoor: 60 _ 60" || !got[0].own {
		t.Errorf("the presets of a set in taps: %+v", got)
	}
	if g := a.grid(a.song(), "tune"); g.Why == "" || len(g.Cells) != 0 {
		t.Errorf("a grid of a language without steps: %+v", g)
	}
	if takes, now := a.keptTakes(a.song(), "tune"); takes != nil || now != -1 {
		t.Errorf("takes of a language that keeps none: %v, %d", takes, now)
	}
	if a.isWord("seq") {
		t.Error("seq is drawn as a word of a language that has no such word")
	}
}

// The editor, the commands and the sequencer reach a set's language
// through an interface: each asks internal/chosen for it in one file
// (lang.go). What runs a language's engine file is chosen's alone.
func TestOnlyOnePlaceNamesTheLanguage(t *testing.T) {
	for _, dir := range []string{".", "../live", "../../cmd/susynth"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) < 10 {
			t.Fatalf("%s: %d files, %v", dir, len(files), err)
		}
		for _, f := range files {
			name := filepath.Base(f)
			if strings.HasSuffix(name, "_test.go") || name == "lang.go" {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, own := range []string{"glicolvm", "glicolrun", "modengine"} {
				if strings.Contains(string(src), `/internal/`+own+`"`) {
					t.Errorf("%s imports internal/%s: ask the set's language (lang.go) and the song model instead", f, own)
				}
			}
		}
	}
}

// The help page is the program's own lines with the language's part of it
// where that goes. For Glicol the page is, line for line, what it was when
// Glicol's lines were written into the program; another language's part
// is its own; a language that says nothing of itself has none.
func TestTheHelpPageHasTheLanguagesPart(t *testing.T) {
	a := testApp()
	h := sha256.New()
	page := a.helpPage()
	for _, l := range page {
		fmt.Fprintf(h, "%v\x00%s\x00%s\n", l.head, l.key, l.text)
	}
	if got := fmt.Sprintf("%d %x", len(page), h.Sum(nil)); got != "165 aab44dca20cb6c8ac28c4508111d7e07fec25754cfa8ab8edfd816253bcdb0df" {
		t.Errorf("Glicol's help page is not what it was: %s", got)
	}
	has := func(page []helpLine, text string) bool {
		for _, l := range page {
			if strings.Contains(l.key+" "+l.text, text) {
				return true
			}
		}
		return false
	}
	a.lang = langtest.TapsShown
	shown := a.helpPage()
	if !has(shown, "THE LANGUAGE  (taps)") || !has(shown, "lead: 60 _ 64 67") || has(shown, "sawsynth") || !has(shown, "the pages pop-up") {
		t.Errorf("the page of a set in taps, with its part")
	}
	a.lang = langtest.Taps.Reader
	none := a.helpPage()
	if has(none, "THE LANGUAGE") || has(none, "sawsynth") || len(none) != len(helpLines)-2 || has(none, "Alt+e ") { // nor can it run a line alone
		t.Errorf("the page of a language that says nothing of itself: %d lines", len(none))
	}
	// The program's own lines are in the language's words: its word for a
	// part, its name, its comment mark and its files' ending. What is left
	// of Glicol in them is facts about Glicol, which are not words to
	// change: the lines named here, and no other.
	glicols := []string{"the set for glicol.org", "NAME.to-share.glicolpack", "/glicol/amp", "/glicol/f/1/0", "Glicol's own engine"}
	for _, l := range none {
		both := l.key + " " + l.text
		left := false
		for _, g := range glicols {
			left = left || strings.Contains(both, g)
		}
		low := strings.ToLower(both)
		if !left && (strings.Contains(low, "chain") || strings.Contains(low, "glicol") || strings.Contains(low, "seq") || strings.Contains(both, "//") || strings.Contains(both, "{part") || strings.Contains(both, "{Lang}") || strings.Contains(both, "{notes}")) {
			t.Errorf("Glicol's words on the page of a set in taps: %q", both)
		}
	}
	if !has(none, "# lead vel") || !has(none, "a path to a .taps file") || !has(none, "Code taps cannot play") || !has(none, "its notes as steps") {
		t.Errorf("the page of a set in taps is not in its words")
	}
	// no line of Glicol is written into the program's own page
	for _, l := range helpLines {
		if strings.Contains(l.key, ">>") || strings.Contains(l.key, "seq ") {
			t.Errorf("a line of Glicol in the program's help: %q", l.key)
		}
	}
}

// The Sounds page's groups: for Glicol the same ones in the same order as
// when they were written into the program, its own with the lines Glicol
// gives; for another language the program's groups in its words, and none
// of Glicol's.
func TestTheSoundsPagesGroupsAreTheLanguages(t *testing.T) {
	a := testApp()
	var names []string
	for _, g := range a.soundGroups(a.sounds()) {
		names = append(names, g.name)
	}
	want := "Presets|" + groupOwnPresets + "|Oscillators|Sequences|Synths|Drums|Effects|Mixing|Built-in effects|Buses and ducking|Samples|Instruments|Plug-ins|Sample banks"
	if got := strings.Join(names, "|"); got != want {
		t.Errorf("Glicol's groups are\n%s, not\n%s", got, want)
	}
	if b := a.blurbOf("Sequences"); b != "notes in time: a seq plays one bar of steps" {
		t.Errorf("the line about Glicol's sequences is %q", b)
	}
	if b := a.blurbOf(groupOwnPresets); !strings.Contains(b, "the cursor's chain, with the chains it uses") {
		t.Errorf("the line about a person's presets, in Glicol: %q", b)
	}
	a.lang = langtest.Taps.Reader
	for _, g := range a.soundGroups(a.sounds()) {
		low := strings.ToLower(g.name + " " + g.blurb)
		if g.name == "Oscillators" || g.name == "Synths" || strings.Contains(low, "glicol") || strings.Contains(low, "chain") || strings.Contains(low, "seq") || strings.Contains(low, "//") || strings.Contains(low, "{") {
			t.Errorf("Glicol's on the Sounds page of a set in taps: %q %q", g.name, g.blurb)
		}
	}
	if b := a.blurbOf("Built-in effects"); !strings.Contains(b, "# LINE through EFFECT") {
		t.Errorf("the line about effects, in taps: %q", b)
	}
}

// What the editor says is in the set's language's words. Each of these is
// a line that said "chain", "Glicol" or // for every language.
func TestTheEditorSpeaksTheSetsLanguage(t *testing.T) {
	a := testApp()
	glicol := []string{a.w(chainHints), a.w(newLoopChoice), a.w(settingRows[setTempo].hint), a.w(mixerRows[mixVolume].hint)}
	for i, want := range []string{"[ ] chain  u mute", "a new chain of its own", "in a // bpm comment; Glicol's bars", "(// move 0 mixer volume 0.8)"} {
		if !strings.Contains(glicol[i], want) {
			t.Errorf("in Glicol: %q lacks %q", glicol[i], want)
		}
	}
	a.lang = langtest.Taps.Reader
	for _, s := range []string{a.w(chainHints), a.w(newLoopChoice), a.w(settingRows[setTempo].hint), a.w(settingRows[setPlugins].hint), a.w(mixerRows[mixVolume].hint), a.sideHints()} {
		low := strings.ToLower(s)
		if strings.Contains(low, "chain") || strings.Contains(low, "glicol") || strings.Contains(s, "//") || strings.Contains(s, "{") && !strings.Contains(s, "{ }") {
			t.Errorf("in taps: %q", s)
		}
	}
	// taps has no word for where notes are written: the plain wording
	if s := a.w(settingRows[setChangeOn].hint); !strings.Contains(s, "taps's way, so new notes are in step") || strings.Contains(s, "[[") {
		t.Errorf("the changes-heard setting, in taps: %q", s)
	}
	a.lang = nil
	if s := a.w(settingRows[setChangeOn].hint); s != "next bar: Glicol's way, so a new seq is in step with the others; at once: within a few milliseconds" {
		t.Errorf("the changes-heard setting, in Glicol: %q", s)
	}
	a.lang = langtest.Taps.Reader
	if s := a.w(settingRows[setPlugins].hint); !strings.Contains(s, "for a line's notes (# lead plays NAME)") {
		t.Errorf("the plug-ins setting, in taps: %q", s)
	}
}

// worded is rounds with a word for where a part's notes are written, as Sonic Pi has.
type worded struct{ *rounds.Player }

func (w worded) Describe() lang.Description {
	d := w.Player.Describe()
	d.NotesWord, d.PartWord, d.Title = "play", "loop", "Loops"
	return d
}

// A language that gives its notes ahead of time has itself when a change is heard, whatever words it
// has: nothing over such a set, in Settings or on the help page speaks of the bar, and where it cannot run a part alone
// Alt+e is not promised.
func TestWhenAChangeIsHeardIsSaidAsItIs(t *testing.T) {
	a := testApp()
	says := func(in string, bar, alone bool) {
		t.Helper()
		page := ""
		for _, l := range a.helpPage() {
			page += l.key + " " + l.text + "\n"
		}
		for _, s := range []struct {
			what string
			got  bool
		}{{"the heading", strings.Contains(a.screen(pagePlay).TopInfo(), "on the bar")}, {"Settings", strings.Contains(a.settingHint(setChangeOn), "next bar")},
			{"the help page", strings.Contains(page, "A change is heard from the next bar")}} {
			if s.got != bar {
				t.Errorf("%s: %s speaks of the bar: %v", in, s.what, s.got)
			}
		}
		if got := strings.Contains(page, "it is heard on the next bar"); got != bar {
			t.Errorf("%s: a nudge is on the bar, by the help page: %v", in, got)
		}
		if got := strings.Contains(page, "Alt+e "); got != alone {
			t.Errorf("%s: the help page has Alt+e: %v", in, got)
		}
	}
	says("Glicol", true, true)
	a.lang, a.langName = worded{rounds.New()}, "rounds"
	a.langRun = ahead.Runner(a.lang, nil, ahead.Options{})
	says("a language of notes", false, false)
	if s := a.settingHint(setChangeOn); s != "when a change is heard is "+a.lang.Describe().Titled()+"'s own to say: for its sets this makes no difference" {
		t.Error(s)
	}
	if s := a.heardWhen(); s != "from each loop's next round" {
		t.Errorf("a change is heard %q", s)
	}
	if a.cannot("vary a part"); a.status != "Loops has no way to vary a part" {
		t.Error(a.status)
	}
	a.lang, a.langRun, a.cfg.ChangeOn = nil, nil, "now"
	if s := a.screen(pagePlay).TopInfo(); strings.Contains(s, "bar") {
		t.Errorf("at once: %s", s)
	}
}
