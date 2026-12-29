package ui

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/CurtisD4q/min-base/clean"
	txt "github.com/CurtisD4q/min-base/text"
	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/min-media/flac"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/instruments"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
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
	pageTracks
	pageRoll
	pagePlugins
	pageMidi
	numPages // the pages there are
)

var pageNames = [numPages]string{"Play", "Sets", "Recordings", "Sounds", "Settings", "Help", "Perform", "Mixer", "Tracks", "Piano roll", "Plug-ins", "MIDI"}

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
	lines, tracks int // tracks is -1 where they are not known (partsIn)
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
	presets bool       // the plug-in's presets are shown, not its controls
	noFace  bool       // a plug-in's knobs and curves are hidden (v)
	curve   bool       // a plug-in's curve is held: the arrows move its handle
	handle  int        // and which handle
	meters  liveMeters // its meters as last drawn
	plugAt  int        // in the pane: the plug-in whose controls are open, to go back to
	col     int        // a plug-in's controls: the column the cursor is in, in a grid or a row of two
	gcol    int        // the first column shown of a grid too wide to show whole
	spage   int        // which page of the Play strip is shown
	pw, ph  int        // the size the controls were last drawn at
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

// partsIn are the parts of the set in file that reach the output. ok is
// false for one in a language that is neither the main one nor the one in
// hand: that is not loaded to show them in a list.
func (a *App) partsIn(file, code string) (parts []string, ok bool) {
	switch l := chosen.For(file); {
	case l == nil, l.Main:
		return songmodel.For(builtIn, code).HeardParts(), true
	case l.Name == a.tongue().name:
		return a.songOf(code).HeardParts(), true
	}
	return nil, false
}

// newSet opens a new set, in the language last used.
func (a *App) newSet() {
	l := a.lastLanguage()
	if a.whenLoaded(l, func(typed bool) {
		if !typed {
			a.newSet()
		}
	}) {
		a.say("a new set opens when its language, "+l.Name+", is ready", false)
		return
	}
	if err := a.speakIn(l); err != nil {
		_ = a.speakIn(nil)
		defer a.say("the new set is in the main language: "+clean.Line(err.Error()), true)
	}
	first := a.firstSet()
	a.putSet("", first)
	a.setName = ""
	a.startMix, a.songPlugs, a.songFavs = nil, nil, nil
	a.sound, a.soundAt = nil, soundStamp{}
	a.unkept = nil
	a.eng.SetStartMix(nil)
	a.keepPlugSounds()
	if first != "" {
		a.say("new set — starter text loaded", false)
	} else { // a language that brings none
		a.say(a.w("a new set in {Lang}"), false)
	}
	a.gotoPage(pagePlay)
}

func (a *App) refreshSets() {
	a.ps.sets = nil
	for _, file := range chosen.SetsIn(paths.SetsDir()) { // as ^S saves them
		info, err := os.Lstat(filepath.Join(paths.SetsDir(), file))
		if err != nil {
			continue
		}
		si := setInfo{name: chosen.SetName(file), mod: info.ModTime()}
		if b, err := paths.ReadSet(filepath.Join(paths.SetsDir(), file)); err == nil {
			si.lines = strings.Count(string(b), "\n")
			parts, ok := a.partsIn(file, string(b))
			if si.tracks = len(parts); !ok {
				si.tracks = -1
			}
		}
		a.ps.sets = append(a.ps.sets, si)
	}
	sort.Slice(a.ps.sets, func(i, j int) bool { return a.ps.sets[i].mod.After(a.ps.sets[j].mod) })
}

// soundLength is how long the sound in a recording is, by its header: a
// WAV's bytes a second (the program's own are 24-bit, six bytes a frame),
// a FLAC's count of frames. 0 for what does not say (an MP3, a MIDI file).
func soundLength(path string, size int64) time.Duration {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	head := make([]byte, 4096)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav":
		if size <= 44 || n < 44 {
			return 0
		}
		rate := int64(6 * engine.SampleRate)
		if r := int64(binary.LittleEndian.Uint32(head[28:])); string(head[:4]) == "RIFF" && r > 0 {
			rate = r
		}
		return time.Duration(float64(size-44) / float64(rate) * float64(time.Second))
	case ".flac":
		if in, err := flac.ReadInfo(head); err == nil && in.Rate > 0 {
			return time.Duration(float64(in.Frames) / float64(in.Rate) * float64(time.Second))
		}
	}
	return 0
}

func (a *App) refreshRecs() {
	a.ps.recs = nil
	ents, _ := os.ReadDir(paths.RecordingsDir())
	for _, e := range ents {
		if !slices.Contains([]string{".wav", ".flac", ".mp3", ".mid"}, strings.ToLower(filepath.Ext(e.Name()))) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		r := recInfo{name: e.Name(), path: filepath.Join(paths.RecordingsDir(), e.Name()), mod: info.ModTime(), size: info.Size()}
		r.dur = soundLength(r.path, r.size)
		a.ps.recs = append(a.ps.recs, r)
	}
	sort.Slice(a.ps.recs, func(i, j int) bool { return a.ps.recs[i].mod.After(a.ps.recs[j].mod) })
}

// ---- sounds reference ------------------------------------------------------------

type soundItem struct {
	name, group, desc, example string
	plug                       string // a plug-in instrument: Enter plays a note on it
	preset                     bool   // a whole sound, a few chains: its example is its code
	own                        bool   // a preset of the person's, which x deletes
	missing                    string // why its example cannot play here ("": it can)
}

// sounds lists everything on the Sounds page, in group order.
func (a *App) sounds() []soundItem {
	out := a.presetItems()
	cat, has := lang.As[lang.Catalog](a.language())
	if !has {
		cat = noCatalog{}
	}
	for _, n := range cat.Sounds() {
		out = append(out, soundItem{name: n.Name, group: n.Group, desc: n.Desc, example: n.Example})
	}
	for _, name := range a.ownSamples() {
		out = append(out, soundItem{name: name, group: "Samples", desc: sampleDesc(name), example: cat.SampleExample(name)})
	}
	for _, in := range instruments.Catalogue {
		desc := in.Title + ": " + in.About
		missing := ""
		if _, ok := in.Path(); !ok {
			desc += " · not installed: susynth instruments install " + in.Name + " (" + in.Size + ")"
			missing = in.Name + " is not installed: susynth instruments install " + in.Name + " fetches it (" + in.Size + ")"
		}
		out = append(out, soundItem{name: in.Name, group: "Instruments", desc: desc, missing: missing, example: cat.InstrumentExample(in.Name, in.Name == "drums")})
	}
	out = append(out,
		soundItem{name: "voice", group: "Instruments", desc: "the built-in singer: vowels in turn, one a note (ah eh ee oh oo); soprano, alto, countertenor, tenor or bass, or each note's own",
			example: cat.BuiltinExample("voice")},
		soundItem{name: "voice choir", group: "Instruments", desc: "four built-in singers a little apart, left to right: oohs and aahs",
			example: cat.BuiltinExample("voice choir")})
	out = append(out,
		soundItem{name: "tone", group: "Instruments", desc: "a plain synth that holds its notes: sine, triangle, square, saw or noise; attack and decay in ms, detune in cents",
			example: cat.BuiltinExample("tone")},
		soundItem{name: "tone bell", group: "Instruments", desc: "a struck bell, bright at first and pure after: decay in ms",
			example: cat.BuiltinExample("tone bell")})
	if a.plugs != nil {
		for _, pl := range a.plugs.Found() {
			desc := strings.ToUpper(pl.Format) + " · " + pl.Vendor
			if pl.Kind == plugin.Effect {
				desc = "an effect · " + desc
			}
			switch a.plugs.Status(pl.Name) {
			case plugin.Ready:
				desc += " · loaded"
			case plugin.Pending:
				desc += " · loading"
			}
			out = append(out, soundItem{name: pl.Name, group: "Plug-ins", desc: desc, plug: pl.Name,
				example: a.plugExample(a.plugChainName(pl.Name), pl.Kind == plugin.Effect, pl.Name, "")})
		}
	}
	for _, b := range synth.Banks() {
		desc := fmt.Sprintf("%s, %.1fs — \\%s is the first, \\%s_1 the second", txt.Count(len(b.Samples), "file"), b.Seconds(), b.Name, b.Name)
		out = append(out, soundItem{name: b.Name, group: "Sample banks", desc: desc,
			example: cat.SampleExample(b.Name)})
	}
	return out
}

// sampleDesc says how long a sample is.
func sampleDesc(name string) string {
	if secs, ok := synth.SampleSeconds(name); ok {
		return fmt.Sprintf("a module's sample, %.2fs", secs)
	}
	return "a module's sample"
}

// A soundGroup is one of the Sounds page's drop-downs, and the line about it.
type soundGroup struct{ name, blurb string }

// The program's own groups, in the language's words (helpWords): the ones
// before the language's groups, and the ones after.
var soundGroupsFirst = []soundGroup{
	{groupPresets, "whole sounds ready to play: basses, leads, pads, keys and drums, each a few lines of {Lang} to put in your set and change"},
	{groupOwnPresets, "sounds you saved: Alt+Z in the code saves the cursor's {part}, with the {parts} it uses · x deletes one"},
}

var soundGroupsLast = []soundGroup{
	{"Built-in effects", "the effects the modules you have added bring, put on a {part} by a comment: {//} {PART} through EFFECT option value … (times in beats, frequencies in Hz)"},
	{"Buses and ducking", "effects {parts} share, and {parts} turned down as others play, by comments"},
	{"Samples", "the samples the modules you have added bring, each played by its name"},
	{"Instruments", "free sampled instruments for the built-in player: {//} keys plays sfz NAME · susynth instruments install NAME fetches one · and the built-in singer: {//} lead plays voice ah oo"},
	{"Plug-ins", "CLAP and VST3 plug-ins on this computer: {//} lead plays NAME, or {//} lead through NAME for an effect · the Plug-ins page has their controls"},
	{"Sample banks", "your WAV folders in the samples folder: \\bank, or \\bank_2 for its third file"},
}

// soundGroups orders the Sounds page's drop-downs for the set's language:
// the program's first groups, the language's own in the order it gives
// them (lang.Description.Groups) with any other group its sounds are in,
// then the program's last groups.
func (a *App) soundGroups(list []soundItem) []soundGroup {
	d := a.language().Describe()
	in := helpWords(d)
	var out []soundGroup
	has := func(name string) bool {
		return slices.ContainsFunc(out, func(g soundGroup) bool { return g.name == name }) ||
			slices.ContainsFunc(soundGroupsLast, func(g soundGroup) bool { return g.name == name })
	}
	for _, g := range soundGroupsFirst {
		out = append(out, soundGroup{g.name, in.Replace(g.blurb)})
	}
	for _, g := range d.Groups {
		if !has(g.Name) {
			out = append(out, soundGroup{g.Name, g.About})
		}
	}
	for _, it := range list {
		if !has(it.group) {
			out = append(out, soundGroup{name: it.group})
		}
	}
	for _, g := range soundGroupsLast {
		out = append(out, soundGroup{g.name, in.Replace(g.blurb)})
	}
	return out
}

func groupOf(it soundItem) string { return it.group }

func (a *App) blurbOf(g string) string {
	for _, x := range a.soundGroups(a.sounds()) {
		if x.name == g {
			return x.blurb
		}
	}
	return ""
}

// helpWords puts a language's words into a line of the program's:
// {part} {parts} {PART} its word for a part, {Lang} its name, {notes} its
// word for where notes are written, {//} its comment mark, {.ext} its
// files' ending.
func helpWords(d lang.Description) *strings.Replacer {
	return strings.NewReplacer("{parts}", d.PartWord+"s", "{part}", d.PartWord, "{PART}", strings.ToUpper(d.PartWord), "{Part}", strings.ToUpper(d.PartWord[:1])+d.PartWord[1:],
		"{Lang}", d.Titled(), "{notes}", d.NotesWord, "{//}", d.CommentMark, "{.ext}", d.Extensions[0])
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
	for _, g := range a.soundGroups(list) {
		var items []soundItem
		for _, it := range list {
			if groupOf(it) == g.name {
				items = append(items, it)
			}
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
	if it.preset {
		a.insertSound(it)
		return
	}
	r := a.rewriting()
	r.Append(true, it.example)
	a.rewrite("", r)
	a.say("inserted at the end of the set — Alt+Enter plays it", false)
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
			if !a.mayReplaceEditor() {
				return
			}
			a.loadSet(a.ps.sets[a.ps.sel].name)
			if !a.statusErr {
				a.gotoPage(pagePlay)
			}
		case isRune('a') && a.ps.sel < len(a.ps.sets):
			a.addToSetlist(a.ps.sets[a.ps.sel].name)
		case isRune('o'):
			a.startPrompt("openstate", "open a state file (its path): ", "")
		case isRune('s'):
			a.toggleAskState()
		case isRune('n'):
			a.newSet()
		case isRune('d') && a.ps.sel < len(a.ps.sets):
			name := a.ps.sets[a.ps.sel].name
			if !a.sure(armed, name, "Delete set "+name+"?", "press d again to delete set \""+name+"\"") {
				return
			}
			if p, err := setPath(name, chosen.Ending); err == nil && os.Remove(p) == nil {
				forgetState(p)
				a.say("deleted set "+name+" and its state", false)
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
		shown := shownSettings()
		at := slices.Index(shown, a.ps.sel)
		a.ps.sel = shown[moveSel(max(at, 0), len(shown), k)]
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
	case pageMidi:
		a.deviceKey(k)
	case pageTracks:
		a.tracksKeyOn(k, true)
	case pageHelp:
		a.ps.top = moveSel(a.ps.top, len(a.helpPage()), k)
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
	lang bool // where the set's language puts its own lines
	// plain is the text for a language that has no word for where a
	// part's notes are written ("": text serves every language).
	plain string
	// own is the text for a language that has itself when a change is heard, and
	// alone a line for one that can run a part alone.
	own   string
	alone bool
}

// helpPage is the help page's lines for the set's language: the
// program's own, in the language's words ({part}, {Lang}, {notes}, {//},
// {.ext}), with the language's part (lang.Helper) where it goes. A
// language that says nothing of itself has no part there.
func (a *App) helpPage() []helpLine {
	out := make([]helpLine, 0, len(helpLines)+64)
	d := a.language().Describe()
	in := helpWords(d)
	_, alone := a.partMover()
	for _, l := range helpLines {
		if l.alone && !alone {
			continue
		}
		if !l.lang {
			if l.plain != "" && d.NotesWord == "" {
				l.text = l.plain
			}
			if l.own != "" && a.changesItself() {
				l.text = l.own
			}
			l.key, l.text, l.plain, l.own, l.alone = in.Replace(l.key), in.Replace(l.text), "", "", false
			out = append(out, l)
			continue
		}
		h, ok := lang.As[lang.Helper](a.language())
		if !ok {
			continue
		}
		for _, e := range h.Help() {
			switch {
			case e.Name == "" && e.Desc == "" && e.Group != "":
				out = append(out, helpLine{head: true, text: e.Group})
			default:
				out = append(out, helpLine{key: e.Name, text: e.Desc})
			}
		}
	}
	return out
}

var helpLines = []helpLine{
	{head: true, text: "PAGES"},
	{key: "m", text: "the pages pop-up, in the middle of the screen: ↑↓ choose, Enter open, m or Esc close"},
	{text: "In the editor on Play, m types the letter: press Alt+m there."},
	{key: "Alt+f  /  Alt+b", text: "next / previous page"},
	{key: "Esc", text: "from any page, back to Play"},
	{text: "Shortcuts are Alt+key: hold Alt and press the key (on a Mac, set Option to act as Meta)."},
	{head: true, text: "KEYS ON EACH PAGE"},
	{key: "Sets", text: "↑↓ select · Enter load · a add to the set list · n new · d delete (asks first) · o open a state file, and the set of its name beside it · s ask, or not, for a state file when a set has none"},
	{key: "Recordings", text: "↑↓ select · Enter show the path · d delete (asks first)"},
	{key: "Sounds", text: "↑↓ select · ←→ fold a group · Enter plays its example ({Lang} makes it, beside the set) · i puts the example at the end of the set · the presets are whole sounds, and x deletes one of yours"},
	{key: "Settings", text: "↑↓ select · ←→ change · Enter edit or reload where it says so"},
	{key: "Perform", text: "Enter go live · i mix in · Alt+n / Alt+p next / previous · [ ] reorder · d remove", own: "Enter go live · Alt+n / Alt+p next / previous · [ ] reorder · d remove"},
	{key: "Help", text: "↑↓ PgUp PgDn scroll · Tab the Layout rows: Enter shows a tool beside the code, or opens a page in a window of its own"},
	{key: "Mixer", text: "←→ strip · ↑↓ its fader · u mute · s solo · , . filter · 0 back to 100% · Tab the master's controls"},
	{key: "Tracks", text: "↑↓ choose a track · ←→ its level · u mute · s solo · , . filter · 0 back to 100% · k silence · e: its {part} on Play · p: its panel · Enter: its steps"},
	{key: "Piano roll", text: "the notes each {part}'s {notes} plays, as they play; nothing to press but ^P ^G ^R", plain: "the notes each {part} plays, as they play; nothing to press but ^P ^G ^R"},
	{key: "every page but Play", text: "m the pages · ^Q quit"},
	{key: "Tracks pane (Alt+c)", text: "↑↓ choose a track · ←→ its level · u mute · s solo · , . filter · k silence · e go to its {part} · p its panel · Esc back to the editor"},
	{key: "a track's steps (Enter)", text: "its {notes} as steps, to edit: ←→ a step · Space a note on or off · ↑↓ a semitone (Shift an octave) · + - level · , . length · g slide · x clear · c v copy, paste · { } half, twice the steps · Esc the tracks. Each change rewrites the {part}'s {notes}, or its vel, len or slide line", plain: "its notes as steps, to edit: ←→ a step · Space a note on or off · ↑↓ a semitone (Shift an octave) · + - level · , . length · g slide · x clear · c v copy, paste · { } half, twice the steps · Esc the tracks. Each change rewrites the {part}'s notes, or its vel, len or slide line"},
	{key: "a window (Alt+v 0-8)", text: "that page's keys, as above · q closes it"},
	{key: "MIDI learn", text: "on a Mixer strip: l, then move a knob on your controller · L forgets it"},
	{key: "a pop-up", text: "↑↓ move in a list, type to filter it · ←→ choose between answers · y n yes or no · Enter confirm · Esc cancel"},
	{text: ""},
	{head: true, text: "PLAYING"},
	{key: "Alt+Enter  or  ^E", text: "run the code: {Lang} takes it all, and changes only the {parts} that differ"},
	{text: "A change is heard from the next bar, so a new {notes} starts in step (Settings › Changes heard: at once).", plain: "A change is heard from the next bar, so new notes start in step (Settings › Changes heard: at once).", own: "When a change is heard is {Lang}'s own to say."},
	{key: "Alt+e", text: "run the cursor's {part} alone: it (and the {parts} it uses) as it is now, the others as they were last run; from silence, it is all that plays", alone: true},
	{key: "^G", text: "stop; the next run starts from the top of the bar"},
	{key: "^P", text: "stop, or run the code again"},
	{key: "^R", text: "start / stop recording a WAV"},
	{key: "^S  ^O", text: "save / open a set: its name in the sets folder, or a path to a {.ext} file anywhere (Tab completes). Its state (the mix, plug-in sounds, settings, cursor and undo history) is saved beside it as NAME.state, and opened with it"},
	{key: "Alt+u  n", text: "mute / unmute track n — a digit alone does nothing"},
	{key: "Alt+k  n", text: "silence track n; take its {part} out of the code to end it"},
	{key: "Alt+s  n", text: "solo track n (0 clears)"},
	{key: "Alt+S", text: "solo the {part} the cursor is in, alone; again clears it"},
	{key: "Alt+l", text: "the session log (errors, and what {Lang} refused) in the right pane; Alt+↑↓ scrolls"},
	{key: "Alt+- / =", text: "level of the {part} the cursor is in"},
	{key: "Alt+, / .", text: "close / open a filter on the {part} the cursor is in (Alt+< / > in big steps)"},
	{key: "Ctrl+↑↓", text: "nudge the number under the cursor; while playing it is heard on the next bar", own: "nudge the number under the cursor; while playing it is heard when {Lang} takes the change"},
	{text: "Shift+Ctrl+↑↓ moves it 10×. Alt+↑ / Alt+↓ do the same where Ctrl+↑↓ is taken (macOS)."},
	{key: "Alt+r  0-9", text: "the right-hand pane: 7 the arrangement · 8 automation · 9 the MIDI device · 1 Tracks · 2 piano roll · 3 Mixer · 4 log · 5 Sounds · 6 Plug-ins · 0 none, the code alone · + - next / previous"},
	{key: "Alt+c", text: "the right-hand pane takes the keys (Tracks: ↑↓ choose a track, then u s ←→ , . k); Esc gives them back"},
	{key: "Alt+v  1-4", text: "a new window, for another monitor: 1 Tracks · 2 the piano roll · 3 the Mixer · 4 the log"},
	{key: "Alt+v  0", text: "the code in a new window too: lit as it plays, scrolled on its own (↑↓ PgUp PgDn Home End)"},
	{key: "Alt+G", text: "the notes selected (or the one under the cursor) slide from the ones before them, or stop: it writes {//} bass slide 0.1 notes 2 3; away from a note, the whole {part}"},
	{key: "Alt+y", text: "write a chord, chords or a scale by name (Cm7 · Am F C G · D dorian): among a {notes}'s notes, its notes one after another; elsewhere, {parts} of its own at the end of the set", plain: "write a chord, chords or a scale by name (Cm7 · Am F C G · D dorian): among a {part}'s notes, its notes one after another; elsewhere, {parts} of its own at the end of the set"},
	{key: "Alt+U / Alt+D", text: "transpose up / down a semitone: the notes of the cursor's {part}, or of the {parts} of the selected lines (drums stay)"},
	{key: "Alt+z", text: "the Sounds page, with the presets at its top: whole sounds (bass, lead, pad, keys, drums) to hear with Enter and put in your set with i"},
	{key: "Alt+Z", text: "save the cursor's {part}, with the {parts} it uses and the comments about it, as a preset of your own: it is then on the Sounds page for every set (x there deletes it)"},
	{key: "Alt+q", text: "the set's swing and humanise, or one {part}'s: 58 is a light swing of the off-beat eighths, 58/16 of the sixteenths, 66 a triplet shuffle; then how many ms notes are early or late, and how many % quieter at most (58 8 20 · hat 66 · 50 0 is straight)"},
	{key: "Alt+d", text: "on a note of a {notes}: how hard it is played (1-127) and how many steps it is held (0.5 is half a step), written above the {part} as {//} lead vel … and {//} lead len …; - leaves either as it is", plain: "on a note: how hard it is played (1-127) and how many steps it is held (0.5 is half a step), written above the {part} as {//} lead vel … and {//} lead len …; - leaves either as it is"},
	{key: "Alt+K", text: "the virtual MIDI device beside the code, with nothing plugged in: the letters a s d f g h j k l ; are a piano's white keys from C and w e t y u o p its black ones · z x the octave · c v how hard · b n how long a note is held · 1-8 hit a pad · ←→ choose a pad or fader, ↑↓ move a fader, Enter says what it does · m says which {part} the keys play · r records a take and Space ends it: what was played is written into the set on sixteenths, as the {part}'s notes, and every take is kept in a comment above the {part} ( , and . go between them) · q goes to the output with the least delay, and again takes its buffer down (it goes up by itself if the sound drops out) · / plays a click and says how late a key is heard. With OSC in on, a script does all of it too: susynth send /midi/note 64 100 (and /midi/pad, fader, cc, record, take). What it sends is MIDI, so the set's {//} midi lines and MIDI learn (l on the Mixer) work with it"},
	{key: "Alt+C", text: "the {part} panel: the cursor's {part} beside the code, with the keys: its sound, level, effects in order, sends, duck, arp, strum and slide. ↑↓ a row · ←→ change · Enter choose or type · Space bypass · < > order · x take out · [ ] another {part} · u s mute, solo. Each row is a line of the set"},
	{key: "Alt+N", text: "the song panel: tempo, time signature, chords everywhere and in each section, and the drummer. ↑↓ a row · ←→ change · Enter type or choose · x take out"},
	{key: "Alt+E", text: "the sample panel: the set's samples, with the picture of one and its hits. Enter hear · 1-9 a slice · f fit to the tempo · + - beats · g hits to the beat · t as a melody · s slice for a {part} · r record"},
	{key: "Alt+T", text: "the tools menu: a set from a MIDI file, a song split into stems, the set for glicol.org, the levels balanced, and the panels"},
	{key: "Alt+A", text: "the arrangement: the song's sections as a grid beside the code, a column a section and a row a {part}. Space puts a {part} in or out · + - change the bars, tempo or key under the cursor, Enter types one · n a new section · x takes one out · < > change the order · r renames · g goes there when this section ends · l has the song go round · every change is written into the {//} section lines"},
	{key: "Alt+W", text: "automation: a control's moves ({//} move …) as a curve and its points. ↑↓ a point · ←→ its value · [ ] its beat ({ } by a quarter) · o O a longer or shorter glide · Enter types beat, value and glide · n a new point · x deletes · Tab the next control · a adds a control (level drums · filter bass · mute keys · mixer volume)"},
	{key: "Alt+P", text: "pack the song into two files, NAME.to-share.glicolpack to give to others, with nothing to undo in it, and NAME.working.glicolpack to go on with, with your undo history: each has the set, its state and the sample files it plays from your samples folder; ^O with the pack's path unpacks and opens it"},
	{key: "Alt+X", text: "export the sound to a file, in the format its name ends with: .flac (every bit, half the room), .mp3 (192 kbit/s, by ffmpeg or lame) or .wav; then how many seconds. It plays silently in a second {Lang}, with the mix as it is"},
	{key: "Alt+x", text: "export the set as a MIDI file (it plays silently in a second {Lang})"},
	{key: "Alt+w", text: "write the live moves (faders, filters, mutes, master, plug-in controls) into the set as {//} move comments; a sweep becomes a glide"},
	{key: "Alt+n / p", text: "perform: next / previous set in the set list"},
	{key: "Alt+j / Alt+J", text: "a song's next or previous section, when this one ends (Alt+} { at the next bar) · Alt+g by name · Alt+h hold"},
	{key: "Alt+i", text: "mix in the next set: it starts muted beside what plays (bring its {parts} in with Alt+u)", own: "mix in the next set: not for a {Lang} set yet. Alt+n starts it instead"},
	{key: "Alt+o", text: "fade out the old set over 2 bars, then stop it", own: "fade out the old set: only where one was mixed in, which a {Lang} set can't be yet"},
	{key: "Alt+m", text: "the pages pop-up; the Mixer page is the master mixer (volume, drive, filters, mono, limiter)"},
	{key: "Alt+t / a", text: "next theme / next audio output"},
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
	// the set's language says its own part of the page here (langHelp)
	{lang: true},
	{text: ""},
	{head: true, text: "PLAYING WITH OTHERS  (Link: Ableton Live, Bitwig, Sonic Pi, phone apps)"},
	{text: "Turn on Link in Settings. Everyone on your network who has Link on shares one tempo,"},
	{text: "and bars that start together: your first run waits for the session's next bar line."},
	{text: "The bottom band shows Link and how many others are there."},
	{text: ""},
	{head: true, text: "OTHER SYNTHS, AND MESSAGES IN"},
	{text: "The notes {Lang}'s {notes}s play can go out too, as they are heard: to a MIDI output (one channel", plain: "The notes the set plays can go out too, as they are heard: to a MIDI output (one channel"},
	{text: "a track, drums on 10) and to SuperDirt over OSC. Turn the Internal synth off for those alone."},
	{text: "A Sonic Pi set can send MIDI and OSC itself: MIDI to that output alone, and OSC to this"},
	{text: "computer or one address, once you have turned that on. All of this is in Settings."},
	{text: ""},
	{head: true, text: "HOW IT RUNS"},
	{text: "Your code runs in {Lang}'s own engine inside a sandbox"},
	{text: "with no network or file access: it can make sound, and nothing goes out but as above. Each {part}'s sound"},
	{text: "goes to its track, and on through the Mixer's master and its limiter."},
	{text: ""},
	{head: true, text: "WHEN SOMETHING GOES WRONG"},
	{text: "Code {Lang} cannot play changes nothing: what was playing carries on, and a line in red"},
	{text: "under the code says what is wrong, in plain words, and where. Every change is tried first"},
	{text: "on a second {Lang}, so code that would make {Lang} itself fail is refused the same way."},
	{text: "A {part} you delete is marked \"not in code\" until the next run. Errors stay in the log."},
}

// pageInfo is the few words set into a page's box beside its title.
func (a *App) pageInfo() string {
	switch a.page {
	case pageSets:
		ask := "off"
		if a.cfg.AskState {
			ask = "on"
		}
		return fmt.Sprintf("%d saved · %s · ask for a state file: %s", len(a.ps.sets), paths.SetsDir(), ask)
	case pageRecs:
		return fmt.Sprintf("%d recorded · %s", len(a.ps.recs), paths.RecordingsDir())
	case pageSounds:
		return "presets and " + a.language().Describe().Titled() + "'s own sounds · Enter plays one · i inserts it · ←→ fold a group"
	case pageSettings:
		return "saved automatically"
	case pagePerform:
		return "set list · " + txt.Count(len(a.setlist), "set")
	case pageMixer:
		return "mixing desk"
	case pageMidi:
		return "the keyboard, pads and faders, and the MIDI settings"
	case pageHelp:
		return "every key, and the Layout rows"
	}
	return ""
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
