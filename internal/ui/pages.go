package ui

import (
	txt "github.com/CurtisD4q/min-base/text"
	mint "github.com/CurtisD4q/min-kit"

	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/paths"
	"github.com/susynth/susynth-sonicpi/internal/plugin"
	"github.com/susynth/susynth-sonicpi/internal/rubyvm"
	"github.com/susynth/susynth-sonicpi/internal/synth"
)

type page int

const (
	pagePlay page = iota
	pageSets
	pageRecs
	pageSounds
	pageSettings
	pageHelp
	pagePerform
	pageMixer
	pagePlugins
	pageTracks
	pageRoll
	numPages
)

var pageNames = [numPages]string{"Play", "Sets", "Recordings", "Sounds", "Settings", "Help", "Perform", "Mixer", "Plug-ins", "Tracks", "Piano roll"}

// pageStep reports +1 or -1 for a next/previous page key, otherwise 0.
// Alt+f / Alt+b (and Alt+f / Alt+b) are the pair to use: f and b are
// unshifted on Latin keyboards, and a terminal sends Alt+letter as ESC
// plus that letter. Alt+] / Alt+[ and Alt+M are older aliases (Alt+m opens
// the pages pop-up). Alt+[ never arrives; ESC [ starts a cursor sequence.
func pageStep(r rune) int {
	switch r {
	case 'f', 'F', ']':
		return 1
	case 'b', 'B', '[', 'M':
		return -1
	default:
		return 0
	}
}

type setInfo struct {
	name          string
	mod           time.Time
	lines, tracks int
}

type recInfo struct {
	name, path string
	mod        time.Time
	size       int64
	dur        time.Duration
}

type pageState struct {
	sel, top int
	sets     []setInfo
	recs     []recInfo
	armed    string          // item armed for deletion (press d twice)
	closed   map[string]bool // Sounds groups that are folded up
	preview  setPreview      // the set shown in the Details box

	// the Mixer page: the strip under the cursor (the master's is one past
	// the last loop's), whether the cursor is in the master's controls
	// (sel is then which), and whether the strips stand side by side
	strip  int
	master bool
	wide   bool
	slim   bool // side by side, drawn close for a narrow screen

	// the Plug-ins page: the table the cursor is in, the plug-in whose
	// controls are open ("" for the lists), what is searched for, and the
	// controls' rows as last made
	table   string
	plug    string
	find    string
	presets bool // the plug-in's presets are shown, not its controls
	plugAt  int  // in the pane: the plug-in whose controls are open, to go back to
	col     int  // a plug-in's controls: the column the cursor is in, in a grid or a row of two
	gcol    int  // the first column shown of a grid too wide to show whole
	spage   int  // which page of the Play strip is shown
	pw, ph  int  // the size the controls were last drawn at
}

// stepPage moves from a page by step, wrapping around the ends.
// from is the page the step counts from.
func (a *App) stepPage(from page, step int) {
	n := int(numPages)
	i := (int(from) + step) % n
	if i < 0 {
		i += n
	}
	a.gotoPage(page(i))
}

func (a *App) refreshSets() {
	a.ps.sets = nil
	ents, _ := os.ReadDir(paths.SetsDir())
	for _, e := range ents {
		name, ok := strings.CutSuffix(e.Name(), ".rb") // as ^S saves them
		if !ok {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		si := setInfo{name: name, mod: info.ModTime()}
		if b, err := os.ReadFile(filepath.Join(paths.SetsDir(), e.Name())); err == nil {
			si.lines = strings.Count(string(b), "\n")
			si.tracks = len(rubyvm.LiveLoopNames(string(b)))
		}
		a.ps.sets = append(a.ps.sets, si)
	}
	sort.Slice(a.ps.sets, func(i, j int) bool { return a.ps.sets[i].mod.After(a.ps.sets[j].mod) })
}

func (a *App) refreshRecs() {
	a.ps.recs = nil
	ents, _ := os.ReadDir(paths.RecordingsDir())
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".wav") && !strings.HasSuffix(e.Name(), ".mid") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		r := recInfo{name: e.Name(), path: filepath.Join(paths.RecordingsDir(), e.Name()), mod: info.ModTime(), size: info.Size()}
		if r.size > 44 && strings.HasSuffix(r.name, ".wav") {
			r.dur = time.Duration(r.size-44) * time.Second / (engine.SampleRate * 4)
		}
		a.ps.recs = append(a.ps.recs, r)
	}
	sort.Slice(a.ps.recs, func(i, j int) bool { return a.ps.recs[i].mod.After(a.ps.recs[j].mod) })
}

// ---- sounds reference ------------------------------------------------------------

type soundItem struct {
	name, group, desc, example string
	plug                       string // a plug-in: Enter plays a note on it
	word                       string // what Enter auditions ("" = nothing to preview)
	params                     synth.Params
}

var fxItems = []struct{ name, desc, example string }{
	{"reverb", "room sound; mix: and room: (also :gverb)", "with_fx :reverb, mix: 0.5 do\n  play :e4\nend"},
	{"echo", "repeats; phase: (beats) decay: mix: (also :ping_pong)", "with_fx :echo, phase: 0.375 do\n  play :e4\nend"},
	{"lpf", "low-pass filter; cutoff: as a note (also :rlpf :nlpf)", "with_fx :lpf, cutoff: 80 do\n  play :e2\nend"},
	{"hpf", "high-pass filter; cutoff: (also :rhpf :nhpf)", "with_fx :hpf, cutoff: 90 do\n  sample :bd_haus\nend"},
	{"bitcrusher", "lo-fi; bits:", "with_fx :bitcrusher, bits: 4 do\n  sample :drum_snare_hard\nend"},
	{"distortion", "drive; distort: 0..1 (also :krush :tanh)", "with_fx :distortion, distort: 0.6 do\n  play :e2\nend"},
	{"level", "volume; amp:", "with_fx :level, amp: 0.5 do\n  play :e4\nend"},
	{"pan", "stereo position; pan: -1..1", "with_fx :pan, pan: -0.8 do\n  play :e4\nend"},
}

// sounds lists everything on the Sounds page, in group order.
func (a *App) sounds() []soundItem {
	var out []soundItem
	for _, sy := range synth.SonicSynths {
		it := soundItem{name: sy.Name, desc: sy.Desc}
		if sy.Drum != "" {
			it.group, it.word = "Drum synths", sy.Drum
			it.example = "synth :" + sy.Name
		} else if strings.HasPrefix(sy.Name, "sc808_") {
			it.group, it.word = "Drum synths", "c3"
			it.params = synth.Params{Wave: sy.Wave, Release: 0.6}
			if n, ok := synth.DefaultNote(sy.Wave); ok {
				it.params.Note = n
			}
			it.example = "synth :" + sy.Name
		} else if strings.HasPrefix(sy.Name, "sound_in") {
			// live input: auditioning plays the input for a moment
			it.group, it.word = "Synths", "c3"
			it.params = synth.Params{Wave: sy.Wave, Release: 0.05}
			it.example = "live_audio :mic" + map[bool]string{true: ", stereo: true", false: ""}[sy.Name == "sound_in_stereo"] +
				"   # Audio input must be on in Settings\n# live_audio :mic, :stop"
		} else {
			it.group, it.word = "Synths", "c3"
			it.params = synth.Params{Wave: sy.Wave, Release: 0.6}
			it.example = "use_synth :" + sy.Name + "\nplay :e3, release: 0.5"
		}
		out = append(out, it)
	}
	for _, sm := range synth.SonicSamples {
		out = append(out, soundItem{name: sm.Name, group: "Samples", desc: "played by susynth-sonicpi's " + sm.Drum,
			example: "sample :" + sm.Name, word: sm.Drum})
	}
	for _, fx := range fxItems {
		out = append(out, soundItem{name: fx.name, group: "Effects", desc: fx.desc, example: fx.example})
	}
	if a.plugs != nil {
		for _, pl := range a.plugs.Found() {
			if pl.Kind != plugin.Instrument {
				continue
			}
			desc := strings.ToUpper(pl.Format) + " · " + pl.Vendor
			switch a.plugs.Status(pl.Name) {
			case plugin.Ready:
				desc += " · loaded"
			case plugin.Pending:
				desc += " · loading"
			}
			out = append(out, soundItem{name: pl.Name, group: "Plug-ins", desc: desc, plug: pl.Name,
				example: fmt.Sprintf("use_plugin %q   # the Plug-ins page lists its controls\nplay :e3, sustain: 1", pl.Name)})
		}
	}
	for _, b := range synth.Banks() {
		out = append(out, soundItem{name: b.Name, group: "Sample banks",
			desc:    fmt.Sprintf("%s, %.1fs — sample :%s, 0 / 1 / … picks a file", txt.Count(len(b.Samples), "file"), b.Seconds(), b.Name),
			example: fmt.Sprintf("sample :%s, 0", b.Name), word: b.Name + ":0"})
	}
	return out
}

// soundGroups orders the Sounds page's drop-downs.
var soundGroups = []struct{ name, blurb string }{
	{"Synths", "use_synth :name, then play notes; each plays the nearest susynth-sonicpi voice"},
	{"Drum synths", "Sonic Pi's sc808 drums: synth :sc808_bassdrum"},
	{"Samples", "Sonic Pi sample names played by susynth-sonicpi's own drums"},
	{"Effects", "with_fx :name do … end; other Sonic Pi effects are skipped with a note"},
	{"Plug-ins", "CLAP and VST3 instruments on this computer: use_plugin \"name\", then play notes · the Plug-ins page has their controls"},
	{"Sample banks", "your WAV folders: sample :bank, n — or sample :file for one file"},
}

func groupOf(it soundItem) string { return it.group }

func blurbOf(g string) string {
	for _, x := range soundGroups {
		if x.name == g {
			return x.blurb
		}
	}
	return ""
}

// soundRow is one line of the Sounds page: a group header or a sound.
type soundRow struct {
	header bool
	group  string
	count  int
	item   soundItem
}

// soundRows is what is on screen: every group's header, then its sounds
// unless the group is folded up.
func (a *App) soundRows() []soundRow {
	list := a.sounds()
	var out []soundRow
	for _, g := range soundGroups {
		var items []soundItem
		for _, it := range list {
			if groupOf(it) == g.name {
				items = append(items, it)
			}
		}
		if len(items) == 0 && g.name == "Plug-ins" {
			continue // none installed: no empty heading
		}
		if len(items) == 0 && g.name == "Sample banks" {
			out = append(out, soundRow{header: true, group: g.name})
			continue
		}
		out = append(out, soundRow{header: true, group: g.name, count: len(items)})
		if a.ps.closed[g.name] {
			continue
		}
		for _, it := range items {
			out = append(out, soundRow{group: g.name, item: it})
		}
	}
	return out
}

func (a *App) toggleGroup(g string, open bool) {
	if a.ps.closed == nil {
		a.ps.closed = map[string]bool{}
	}
	a.ps.closed[g] = !open
}

// ---- keys ---------------------------------------------------------------------

func moveSel(sel, n int, k key) int {
	switch k.kind {
	case kUp:
		sel--
	case kDown:
		sel++
	case kPgUp:
		sel -= 10
	case kPgDn:
		sel += 10
	case kHome:
		sel = 0
	case kEnd:
		sel = n - 1
	}
	if sel >= n {
		sel = n - 1
	}
	if sel < 0 {
		sel = 0
	}
	return sel
}

// insertExample adds a sound's example to the end of the set and goes to
// the Play page to run it.
func (a *App) insertExample(it soundItem) {
	a.ed.row = len(a.ed.lines) - 1
	a.ed.End()
	a.ed.Newline()
	a.ed.Newline()
	for _, r := range it.example {
		if r == '\n' {
			a.ed.Newline()
			continue
		}
		a.ed.Insert(r)
	}
	a.edited()
	a.say("inserted at the end of the set — ^E to play it", false)
	a.gotoPage(pagePlay)
}

// sure asks before deleting name: a Mint pop-up, or, with no screen to
// show one on (the tests), a second press of the same key.
func (a *App) sure(armed, name, question, again string) bool {
	if a.inMint {
		return mint.Confirm(question, "It cannot be brought back.")
	}
	if armed != name {
		a.ps.armed = name
		a.say(again, true)
		return false
	}
	return true
}

func (a *App) pageKey(k key) {
	armed := a.ps.armed
	a.ps.armed = ""
	if a.page == pagePlugins && a.ps.plug != "" {
		a.plugKey(k) // Esc goes back from a plug-in's controls to the lists
		return
	}
	if k.kind == kEsc {
		a.gotoPage(pagePlay)
		return
	}
	if a.page == pagePlugins {
		a.plugKey(k)
		return
	}
	isRune := func(r rune) bool { return k.kind == kRune && !k.alt && k.r == r }
	switch a.page {
	case pageSets:
		a.ps.sel = moveSel(a.ps.sel, len(a.ps.sets), k)
		switch {
		case k.kind == kEnter && a.ps.sel < len(a.ps.sets):
			a.loadSet(a.ps.sets[a.ps.sel].name)
			if !a.statusErr {
				a.gotoPage(pagePlay)
			}
		case isRune('a') && a.ps.sel < len(a.ps.sets):
			a.addToSetlist(a.ps.sets[a.ps.sel].name)
		case isRune('n'):
			a.ed.SetText(starter)
			a.lineSnap = a.ed.Lines()
			a.setName, a.dirty = "", false
			a.errs, a.marks = nil, map[int]bool{}
			a.say("new set — starter text loaded", false)
			a.gotoPage(pagePlay)
		case isRune('d') && a.ps.sel < len(a.ps.sets):
			name := a.ps.sets[a.ps.sel].name
			if !a.sure(armed, name, "Delete set "+name+"?", "press d again to delete set \""+name+"\"") {
				return
			}
			if p, err := setPath(name); err == nil && os.Remove(p) == nil {
				a.say("deleted set "+name, false)
				if a.setName == name {
					a.dirty = true
				}
			} else {
				a.say("could not delete "+name, true)
			}
			a.refreshSets()
			a.ps.sel = moveSel(a.ps.sel, len(a.ps.sets), key{})
		}
	case pageRecs:
		a.ps.sel = moveSel(a.ps.sel, len(a.ps.recs), k)
		switch {
		case k.kind == kEnter && a.ps.sel < len(a.ps.recs):
			a.say(a.ps.recs[a.ps.sel].path, false)
		case isRune('d') && a.ps.sel < len(a.ps.recs):
			r := a.ps.recs[a.ps.sel]
			if !a.sure(armed, r.name, "Delete "+r.name+"?", "press d again to delete "+r.name) {
				return
			}
			if os.Remove(r.path) == nil {
				a.say("deleted "+r.name, false)
			} else {
				a.say("could not delete "+r.name, true)
			}
			a.refreshRecs()
			a.ps.sel = moveSel(a.ps.sel, len(a.ps.recs), key{})
		}
	case pageSounds:
		a.soundsKey(k)
	case pageSettings:
		a.ps.sel = moveSel(a.ps.sel, len(settingRows), k)
		switch k.kind {
		case kLeft:
			a.changeSetting(a.ps.sel, -1, false)
		case kRight:
			a.changeSetting(a.ps.sel, 1, false)
		case kEnter:
			a.changeSetting(a.ps.sel, 1, true)
		}
	case pageMixer:
		a.mixerKey(k)
	case pageTracks:
		a.tracksKeyOn(k, true)
	case pageHelp:
		a.ps.top = moveSel(a.ps.top, len(helpLines), k)
	case pagePerform:
		if a.ps.sel < 0 { // the cursor is on Now or Next
			if isRune('d') || isRune('[') || isRune(']') {
				a.say("move to a set in the list first", false)
			}
			return
		}
		a.ps.sel = moveSel(a.ps.sel, len(a.setlist), k)
		switch {
		case k.kind == kEnter:
			a.goLive(a.ps.sel)
		case isRune('i'):
			a.mixIn(a.ps.sel)
		case isRune('d') && a.ps.sel < len(a.setlist):
			a.removeFromSetlist(a.ps.sel)
			a.ps.sel = moveSel(a.ps.sel, len(a.setlist), key{})
		case isRune('['):
			a.ps.sel = a.moveInSetlist(a.ps.sel, -1)
		case isRune(']'):
			a.ps.sel = a.moveInSetlist(a.ps.sel, 1)
		}
	}
}

// ---- drawing ----------------------------------------------------------------------

func pad(s string, n int) string {
	s = txt.Clip(s, n)
	return s + strings.Repeat(" ", n-len([]rune(s)))
}

type helpLine struct {
	head bool
	key  string
	text string
}

var helpLines = []helpLine{
	{head: true, text: "PAGES"},
	{key: "m", text: "the pages pop-up, in the middle of the screen: ↑↓ choose, Enter open, m or Esc close"},
	{text: "In the editor on Play, m types the letter: press Alt+m there."},
	{key: "Alt+f  /  Alt+b", text: "next / previous page"},
	{key: "Esc", text: "from any page, back to Play"},
	{text: "Shortcuts are Alt+key: hold Alt and press the key (on a Mac, set Option to act as Meta)."},
	{head: true, text: "KEYS ON EACH PAGE"},
	{key: "Sets", text: "↑↓ select · Enter load · a add to the set list · n new · d delete (asks first)"},
	{key: "Recordings", text: "↑↓ select · Enter show the path · d delete (asks first)"},
	{key: "Sounds", text: "↑↓ select · ←→ fold a group · Enter preview or fold · i insert the example"},
	{key: "Settings", text: "↑↓ select · ←→ change · Enter edit or reload where it says so"},
	{key: "Help", text: "↑↓ PgUp PgDn scroll · Tab the Layout rows: Enter shows a tool beside the code, or opens a page in a window of its own"},
	{key: "every page but Play", text: "m the pages · ^Q quit"},
	{key: "Perform", text: "Enter go live · i mix in · Alt+n / Alt+p next / previous · [ ] reorder · d remove"},
	{key: "Mixer", text: "←→ strip · ↑↓ its fader · u mute · s solo · , . filter · 0 back to 100% · Tab the master's controls"},
	{key: "Tracks", text: "↑↓ choose a track · ←→ its level · u mute · s solo · , . filter · 0 back to 100% · k stop · Enter: its code on Play"},
	{key: "Piano roll", text: "the notes as they play; nothing to press but ^P ^G ^R"},
	{key: "Plug-ins", text: "Enter on one installed adds it to a loop · → or Enter: its controls · w its own window · p play · / search · r look again · x restart · l reload its preset"},
	{key: "goto_section :chorus", text: "send the song to a section when this one ends (at: :bar sooner, hold: true to stay there)"},
	{key: "stretch_mode: :beats", text: "with pitch_stretch: — keep drum hits sharp; :tones for melodies and voices; off is Sonic Pi's grains"},
	{key: "record_input :take, 4", text: "record 4 beats of live input, lined up with the beat; sample :take plays it (Audio input on)"},
	{key: "MIDI learn", text: "on a Mixer strip or a plug-in's control: l, then move a knob on your controller · L forgets it"},
	{key: "", text: "its controls: a Play strip of the ones that matter, then groups that fold, and grids for parts that repeat (operators, bands)"},
	{key: "", text: "←→ change (Shift: bigger) · Enter type a value in its own units, fold a group, pick from a list · Tab group, or the strip's next page"},
	{key: "", text: "[ ] column in a grid · z Z fold, open all · f fav favourite · h play: in or out of the Play strip · t kind of plug-in · i insert as code · p play · / search · Esc back"},
	{key: "", text: "s its presets: ↑↓ select · p play one · Enter insert it · s back to the controls · saving the set keeps each plug-in's sound"},
	{key: "Tracks pane (Alt+c)", text: "↑↓ choose a track · ←→ its level · u mute · s solo · , . filter · k stop · Enter go to its code · Esc back to the editor"},
	{key: "the pane's tools (Alt+c)", text: "Mixer: its page's keys · Sounds: ↑↓ ⏎ preview ←→ fold i insert · Plug-ins: ⏎ controls, then their page's keys, ⌫ back, w window"},
	{key: "a window (Alt+v 0-4)", text: "that page's keys, as above · q closes it"},
	{key: "a pop-up", text: "↑↓ move in a list, type to filter it · ←→ choose between answers · y n yes or no · Enter confirm · Esc cancel"},
	{text: ""},
	{head: true, text: "PLAYING"},
	{key: "^E", text: "run the block under the cursor (the whole live_loop; ┊ marks it)"},
	{key: "Alt+Enter", text: "run the whole buffer, like Sonic Pi's Run"},
	{key: "^G", text: "stop every live_loop and thread, like Sonic Pi's Stop"},
	{key: "^P", text: "stop, or run the whole buffer again"},
	{key: "^R", text: "start / stop recording a WAV"},
	{key: "^S  ^O", text: "save / load a set by name (sets are .rb files)"},
	{key: "Alt+u  n", text: "mute / unmute track n — a digit alone does nothing"},
	{key: "Alt+k  n", text: "stop that track (Enter stops the loop under the cursor)"},
	{key: "Alt+s  n", text: "solo track n (0 clears)"},
	{key: "Alt+l", text: "session log (errors, puts, cue) in the right pane; Alt+↑↓ scrolls"},
	{key: "Alt+- / =", text: "level of the live_loop the cursor is in"},
	{key: "Alt+, / .", text: "close / open a filter on the live_loop the cursor is in (Alt+< / > in big steps)"},
	{key: "Ctrl+↑↓", text: "nudge the number under the cursor; while playing it is heard on the next beat"},
	{text: "Shift+Ctrl+↑↓ moves it 10×. Alt+↑ / Alt+↓ do the same where Ctrl+↑↓ is taken (macOS)."},
	{key: "Alt+r  0-6", text: "the right-hand pane: 1 Tracks · 2 piano roll · 3 Mixer · 4 log · 5 Sounds · 6 Plug-ins · 0 none, the code alone · + - next / previous"},
	{key: "Alt+c", text: "the right-hand pane takes the keys (Tracks: ↑↓ choose a track, then u s ←→ , . k); Esc gives them back"},
	{key: "Alt+v  0-4", text: "a new window, for another monitor: 1 Tracks · 2 the piano roll · 3 the Mixer · 4 the log · 0 the code alone"},
	{key: "Alt+m", text: "the pages pop-up; the Mixer page is Sonic Pi's master mixer (volume, drive, filters, mono, limiter)"},
	{key: "Alt+t / a", text: "next theme / next audio output"},
	{key: "Alt+x", text: "export the set as a MIDI file (runs silently in a second sandbox)"},
	{key: "Alt+j / Alt+J", text: "a song's next or previous section, when this one ends (Alt+} { at the next bar) · Alt+g by name · Alt+h hold"},
	{key: "Alt+w", text: "write the live moves (faders, filters, mutes, master, plug-in controls) as code; a sweep becomes a glide"},
	{key: "Alt+n / p", text: "perform: next / previous set in the set list"},
	{key: "Alt+i", text: "mix in the next set: it starts muted on the next bar, beside what plays"},
	{key: "Alt+o", text: "fade out the old set over 2 bars, then stop it"},
	{key: "^Q", text: "quit (asks first if there are unsaved changes)"},
	{text: ""},
	{head: true, text: "EDITING"},
	{key: "Shift + arrows", text: "select text (also Shift+Home/End/PgUp/PgDn); ^A selects everything"},
	{key: "^C  ^X  ^V", text: "copy / cut / paste; with nothing selected, copy or cut the whole line"},
	{key: "terminal paste", text: "Ctrl+Shift+V (Linux) or Cmd+V (macOS) pastes from other apps"},
	{key: "Backspace  Delete", text: "delete the selection (or one character)"},
	{key: "^Z  ^Y", text: "undo / redo"},
	{key: "^K", text: "delete the current line"},
	{text: "Copies also go to the system clipboard in terminals that support it (OSC 52)."},
	{text: ""},
	{head: true, text: "THE LANGUAGE  (Sonic Pi, running in real Ruby 4.0)"},
	{key: "live_loop :name do", text: "a loop that runs forever; re-run it to change it on its next pass"},
	{key: "  play :e3", text: "a note: :c4 :fs3 :eb2 or MIDI 60; chords: play chord(:e3, :minor)"},
	{key: "  sample :bd_haus", text: "a sample (see the Sounds page); sample :mybank, 2 for your own"},
	{key: "  sleep 0.5", text: "wait, in beats; every loop must sleep"},
	{key: "end", text: ""},
	{key: "use_bpm 120", text: "tempo (Sonic Pi starts at 60); with_bpm 90 do … end"},
	{key: "use_synth :prophet", text: "the synth for play; with_synth :pluck do … end"},
	{key: "amp: pan: release:", text: "options: attack: decay: sustain: release: cutoff: rate:"},
	{key: "with_fx :reverb do", text: "effects: reverb echo ping_pong lpf rlpf hpf bitcrusher distortion compressor eq chorus level pan"},
	{key: "sync :drums", text: "wait for the next pass of :drums (live_loops cue their name)"},
	{key: "in_thread do", text: "run something alongside; at [0, 1.5] do … end schedules it"},
	{key: "stop", text: "end the current loop or thread"},
	{text: ""},
	{head: true, text: "RINGS, RANDOMNESS, MUSIC THEORY"},
	{key: "(ring 1, 2, 3).tick", text: "step through a ring each pass; .look, .choose, .shuffle"},
	{key: "spread(3, 8)", text: "Euclidean rhythm as a ring of true/false"},
	{key: "scale(:e3, :minor)", text: "also :major :dorian :minor_pentatonic :blues_minor …"},
	{key: "chord(:e3, :m7)", text: "also :major :minor :dom7 :sus4 :dim; invert: 1"},
	{key: "rrand(0.5, 1)", text: "rrand_i choose dice one_in rand — repeatable, like Sonic Pi"},
	{key: "define :riff do |n|", text: "your own functions; or plain Ruby def, each, map, hashes…"},
	{key: "puts x", text: "prints x to the log (Alt+l); cue :name does too"},
	{text: ""},
	{head: true, text: "PLUG-INS  (CLAP and VST3 instruments; susynth-sonicpi's own words)"},
	{key: "use_plugin \"Surge XT\"", text: "notes now go to that plug-in; use_plugin nil goes back to the built-in synths"},
	{key: "with_plugin \"Dexed\" do", text: "the same, for a block"},
	{key: "play :e3, sustain: 1", text: "held for attack + decay + sustain + release (1 beat if none); vel: how hard, amp: how loud"},
	{key: "plugin_set \"Cutoff\", 0.4", text: "set a control by its name; play 60, cutoff: 0.4 sets it as the note starts"},
	{key: "preset: \"Bright Pad\"", text: "after use_plugin \"name\": load one of its presets by name, or a preset file"},
	{key: "use_synth :sfz, file: \"piano\"", text: "play an SFZ instrument with the built-in player: a file, or one fetched with susynth-sonicpi instruments install"},
	{key: "sidechain: :kick", text: "on with_fx :compressor (or a plug-in with a sidechain input): duck this sound when the loop :kick plays"},
	{key: "bus :space, :reverb", text: "an effect that stays, for loops to share (plugin: \"name\" for a plug-in) · send :space, 0.3 sends 30% there"},
	{key: "with_plugin_fx \"name\" do", text: "the block's sound goes through an effect plug-in · mix: as on with_fx · other options set its controls"},
	{key: "use_plugin sfz: \"p.sfz\"", text: "play an SFZ instrument (needs the sfizz plug-in); each file is its own copy"},
	{key: "use_plugin \"Dexed#2\"", text: "a second copy of a plug-in, with a sound of its own"},
	{text: "The Plug-ins page lists what is installed and each plug-in's controls. One that is not"},
	{text: "installed, or will not load, is played by :prophet, and the Mixer marks its strip with !."},
	{text: ""},
	{head: true, text: "PLAYING WITH OTHERS  (Link: Ableton Live, Bitwig, Sonic Pi, phone apps)"},
	{text: "Turn on Link in Settings. Everyone on your network who has Link on shares one tempo,"},
	{text: "and bars that start together. Your first run waits for the next bar line."},
	{key: "use_bpm :link", text: "keep this code to the shared tempo and beat (a loop with use_bpm 120 keeps its own)"},
	{key: "link", text: "wait for the next shared bar line; link 8 for every 8 beats"},
	{key: "set_link_bpm! 128", text: "change the tempo for everyone; so does Tempo in Settings while Link is on"},
	{text: "The bottom band shows Link and how many others are there. If you are heard a little"},
	{text: "early or late beside them, move Link offset in Settings."},
	{text: ""},
	{head: true, text: "HOW IT RUNS"},
	{text: "Your code runs in real Ruby inside a sandbox with no network or file access."},
	{text: "Sonic Pi's synths, samples and effects are played by susynth-sonicpi's own sounds, so"},
	{text: "the names work but the timbre is susynth-sonicpi's. midi_* and osc calls in code go to the"},
	{text: "MIDI device and OSC address chosen on the Settings page."},
	{text: ""},
	{head: true, text: "WHEN SOMETHING GOES WRONG"},
	{text: "A syntax error runs nothing, and a line in red under the code names the line."},
	{text: "An error inside a live_loop stops that loop only; the others keep playing."},
	{text: "A loop that never sleeps stops, with a \"did not sleep\" error. The others"},
	{text: "keep playing. A loop you delete is marked \"not in code\"; Alt+k stops it."},
	{text: "Errors stay in the log for the session. Inserting a line moves their marker."},
}

// pageInfo is the few words set into a page's box beside its title.
func (a *App) pageInfo() string {
	switch a.page {
	case pageSets:
		return fmt.Sprintf("%d saved · %s", len(a.ps.sets), paths.SetsDir())
	case pageRecs:
		return fmt.Sprintf("%d recorded · %s", len(a.ps.recs), paths.RecordingsDir())
	case pageSounds:
		return "susynth-sonicpi's own sounds, by Sonic Pi's names · ←→ fold a group"
	case pageSettings:
		return "saved automatically"
	case pagePerform:
		return "set list · " + txt.Count(len(a.setlist), "set")
	case pageMixer:
		return "mixing desk"
	case pagePlugins:
		if a.plugs == nil {
			return "not available here"
		}
		return fmt.Sprintf("%d in this set · %s installed", len(a.plugSetRows()), plugCount(a.plugs.Found()))
	case pageHelp:
		return "every key, and the Layout rows"
	}
	return ""
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
