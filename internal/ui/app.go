// Package ui is the terminal front end: editor, track panes, step display,
// transport and toasts. It is a Mint program: min-kit runs the terminal,
// the trail, the pages, the pane titles, the footer and the pop-ups, and
// susynth draws what is inside its panes (the code, the piano roll, the
// lists) and keeps its own keys. The small helpers (wording, clipping,
// cleaning text, checking paths) come from min-base.
package ui

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CurtisD4q/min-base/clean"
	"github.com/CurtisD4q/min-base/safefile"
	txt "github.com/CurtisD4q/min-base/text"
	"github.com/CurtisD4q/min-base/values"
	mint "github.com/CurtisD4q/min-kit"
	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/audio"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/config"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/journal"
	"github.com/CurtisD4q/susynth/internal/link"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/midi"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/osc"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/plughost"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/internal/soundfile"
	"github.com/CurtisD4q/susynth/internal/templates"
	"github.com/CurtisD4q/susynth/internal/wasmcache"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Options come from the command line.
type Options struct {
	Version string // the release, shown on the Help page
	File    string // optional .glicol set to open
	Sink    string // overrides config when non-empty
	Theme   string // overrides config when non-empty
	// NoRecovery keeps no copy of unsaved code to offer back after a crash.
	NoRecovery bool
}

type prompt struct {
	label string
	buf   []rune
	kind  string // "save" | "load"
}

// App is the whole UI state.
type App struct {
	setLines  *setsCache // the set's // set lines, for plug-in windows
	viewWatch *viewWatch // a window asked for, until it joins
	// the set's sound file, as last read, and when it was last looked at
	sound    *soundfile.File
	soundAt  soundStamp
	stateWas songstate.Known // the set's state as it was opened or last saved
	// what another susynth's saving of the same set's state came to, when
	// this one last saved it
	stateTheirs songstate.Theirs
	// oldSoundsKept is the file that sounds an earlier version saved, and
	// that could not be read, were kept in by the last ^S.
	oldSoundsKept string
	heldOff       config.Config // what was switched off here since another has it (applyOutputs)
	// why the devices in heldOff are off: "in use", "not there"
	midiDevWhy, midiInWhy string
	soundSeen             time.Time
	setAt                 soundStamp // the set's file as the editor last had it
	setNext               soundStamp // and as it was last seen, while it changes
	setHeld               string     // the text it held
	setSeen               time.Time
	diskText              string              // the file's text, while it is asked about
	unkept                map[string]float64  // plug-in controls turned by hand and not kept (unkeptKey)
	ab                    map[string]*abState // each plug-in's other version (a flips), by its name lowered
	moves                 *movesCache         // the code's moves, for the marks on plug-ins' controls
	tap                   *tapTest            // the output delay's tap test, while it runs (tap.go)
	ctx                   *mint.Ctx           // while a key is being handled: to change page
	scr                   *mint.Screen        // the page shown
	inMint                bool                // running under Mint: questions are its pop-ups

	cfg config.Config

	// a set's asking to fetch samples from the web (live/fetch.go), and
	// running again what waited for them, or for another Glicol
	askHost string // the site the question on screen is about
	// The song's state, as it was opened or last saved (state.go): where
	// its tracks begin in the mix, and its plug-ins' sounds and favourites.
	startMix  map[string]engine.TrackMix
	songPlugs map[string]plughost.Saved
	songFavs  map[string][]string

	presetChain string // the chain Alt+Z is to save as a preset
	arr         arrangePane
	lang        lang.Reader // the language of the set, when it is not Glicol (lang.go)
	langName    string      // and what it is called, with what plays it (tongue)
	langRun     runner.Runner
	langMu      sync.RWMutex    // an export reads the language while another set may be opened
	tookBack    string          // the file of the recovery copy that is open, until it is saved
	loading     string          // the set that waits for its language to be ready
	opening     int             // counts the sets opened and asked for: toLoad's
	notPlayed   error           // why the sequencer does not play the set; nil: it does
	ahead       readAhead       // the set as it was last read, to draw (lastread.go)
	readWait    time.Duration   // how long a drawing waits for it; 0: until it is read
	words       map[string]bool // the language's own words, for drawing the code (isWord)
	wordsOf     string          // the language they are of
	cp          chainPane
	sp          songPane
	smp         samplePane
	reloadLater atomic.Bool // a tool put samples in the folder: they are read on the next frame
	arrSection  string      // the section a prompt of the arrangement is about
	vd          vdevice
	snapshots   map[string]engine.MixSnapshot // mixes kept by name, saved with the song's state
	vdBeat      func() float64                // the beat heard now, in a test
	auto        autoPane
	autoLine    int    // the line of the point a prompt of the automation editor is about
	exportFile  string // the file Alt+X is to write the sound to
	noteChain   string // the note Alt+d was pressed on: its chain,
	noteIndex   int    // and which of the chain's notes it is

	lastRunText string         // the code last given to Glicol
	lastRunID   int            // and that run
	lastRunIn   string         // and the language it is in (tongue's name)
	lastRunSet  int            // and which set it is of (whichSet)
	which       int            // the set that is open (whichSet)
	whichFile   map[string]int // the sets opened, by their files
	whichLast   int            // the last number given
	whichRan    map[int]string // each set's text as it was last run (textSum)
	runsAgain   int            // times it was run again by itself since you ran it
	eng         *engine.Engine
	ed          *Editor
	th          *Theme

	sink      audio.Sink
	cancel    context.CancelFunc
	runDone   chan struct{}
	audioFail chan error
	rejoin    context.CancelFunc // ends the waiting for a sound server that has gone (soundserver.go)

	setName string
	dirty   bool

	errs      []codeErr
	lineSnap  []string    // buffer lines when the markers were last aligned
	lineEdits []lineEdit  // edits that moved lines, for lighting up code that plays
	runEpoch  map[int]int // run id -> len(lineEdits) when it ran

	oscIn       *osc.Server      // OSC in, when on (outputs.go)
	oscInWhy    string           // why it could not be switched on; "" when it was
	oscInLook   time.Time        // when its port was last looked at, while another program has it
	oscInTaken  bool             // and whether it had it then
	lnk         *link.Link       // the Link session, when Link is on (outputs.go)
	lnkPlaying  bool             // the session's transport as last acted on
	dropSeen    int              // dropouts the bottom band has seen
	dropAt      time.Time        // when it saw the last
	dropSaid    engine.DropCause // the cause it last explained, and when
	dropSaidAt  time.Time
	setFile     string        // the file the set was read from or saved to, when there is one
	toMake      string        // the file susynth was started with, which is not there yet: ^S offers it
	feed        *audio.Feed   // live audio input, when on (outputs.go)
	inLate      time.Duration // how late live input reaches a recording
	inLateAt    time.Time
	midiIn      io.Closer         // MIDI input, when on (outputs.go)
	midiPorts   func() []string   // the devices it is listening to
	midiCC      chan midi.Message // control changes waiting for the next frame
	mapsOf      heardWiring       // heardMaps, and what it was read from
	holdNs      atomic.Int64      // how long a note played by hand is held, for the lights (vdHeader keeps it)
	seen        vdSeen            // what came in by MIDI lately, for the device's lights (vdlook.go)
	ccPorts     sync.Map          // channel<<8|control: the port a control last came from (ccFrom)
	learning    string            // MIDI learn: the target waiting for a knob to move
	movesUpTo   uint64            // the last live move Alt+w has written
	midiInPath  string
	oscInPort   int
	seq         *live.Seq
	seqCancel   context.CancelFunc
	waitToast   bool
	clipboard   string // what ^C or ^X copied last
	side        sidePane
	laterMsgs   chan laterMsg
	uiDo        chan func() // what another thread asks of the pages, done between frames (vdevice_osc.go)
	marks       map[int]bool
	plugs       plugSession                     // plug-ins, when they can run here
	plugWhy     string                          // why they cannot, otherwise
	plugTouched bool                            // a plug-in's sound was changed by hand since the set was opened
	plugByHand  map[string]bool                 // which were, by their names lowered (touchPlug)
	plugHeld    atomic.Pointer[map[string]bool] // those not to be let go, for another goroutine to ask (holdPlugs)
	plugFavs    map[string]map[string]bool      // each plug-in's favourite controls, kept with the set
	asking      *plugAsk                        // the control a value is being typed for
	plugModels  map[string]*plugModelEntry      // each plug-in's controls, laid out
	plugGen     int                             // goes up when a layout must be made again
	plugFold    map[string]map[string]bool      // groups opened or closed by hand, by plug-in
	plugOver    map[string]plugOverride         // what the person changed of a plug-in's layout

	log       []logLine // session log: errors, puts, cues, what you did
	logOff    int       // rows above the newest (messages, where Mint breaks them); 0 keeps the latest in view
	logRows   int       // the rows the whole log takes as last drawn, 0 where Mint breaks them
	status    string    // the message row; it does not expire
	statusErr bool
	statusAt  time.Time
	starting  time.Time // until then, or a key, what went wrong at the start stays on the message row
	warned    string    // what the last run said could not be done (warnRow)
	editN     int       // how many times the code has been changed: what poll draws for

	prompt   *prompt
	awaiting string // "mute", "solo" or "stop" while a track number is expected; "view" while a page's number is (Alt+v)
	// the Tracks pane, when it has the keys (Alt+c): the track chosen, by
	// number and by place in case that number stops, and the first row shown
	tp trackPane
	// sideps is the place of the Mixer, Sounds and Plug-ins in the pane
	// beside the code: their own, apart from their pages'
	sideps pageState
	// ms is what the mouse is doing, and what can be clicked (mouse.go)
	ms mouseState
	// menu is the pop-up of keys that is open, if one is (keymenu.go)
	menu struct {
		on    bool
		scr   *mint.Screen // the screen it floats over
		items []keyChoice
		moved bool // the arrows have moved its cursor: Enter takes that row
	}

	version string // the release, for the Help page ("" in tests)

	// the piano roll's steady clock; smoothRoll is off in tests, whose
	// engines do not run with the wall clock
	rollClock  rollClock
	smoothRoll bool

	views    *viewServer // viewer windows (nil: none can join)
	viewsErr error       // why not
	awaitBuf string

	page page
	ps   pageState

	outs         []engineOutput
	setlist      []string
	live         int // set list index currently live, -1 = none
	scripts      scripts
	signals      bool      // takeSignals was called
	discardUntil time.Time // a second go-live inside this window discards unsaved edits
	saveOver     string    // the file ^S has asked about writing over, and has not yet
	exports      exports   // the exports of sound being written (export.go)

	recFile string
	quit    bool
	// rec keeps copies of unsaved code; nil when off.
	rec *mint.Recovery

	cfgKept string // the name a settings file with a mistake in it was kept under, once that was said
}

// keepASlot has Go run one thing more at a time than there are cores. A
// module's code is not one that Go can interrupt: on two cores a reading
// of the set and the sound held both of Go's slots for as long as either
// took, and a key waited for one. With one more, the system shares the
// cores out among them, as it does among programs.
func keepASlot() { runtime.GOMAXPROCS(runtime.GOMAXPROCS(0) + 1) }

// Run starts the interactive UI.
func Run(o Options) error {
	cfg, first := config.Load()
	if o.Sink != "" {
		cfg.Sink = o.Sink
	}
	if o.Theme != "" {
		cfg.Theme = o.Theme
	}
	if !mint.Interactive() {
		return errors.New("susynth needs an interactive terminal (for headless use try: susynth render -o out.wav set.glicol)")
	}
	keepASlot()
	a := newApp(cfg)
	a.version = o.Version
	a.smoothRoll = true
	a.settingsRead()
	a.applyInput()
	// Glicol starts in the background; the editor is usable straight away
	a.seq = live.New(a.eng, paths.CacheDir())
	a.seq.SetChangeOn(cfg.ChangeOn)
	a.seq.SetCores(cfg.Cores)
	a.seq.SetPatience(scriptPatience)
	sctx, scancel := context.WithCancel(context.Background())
	a.seqCancel = scancel
	a.seq.Start(sctx)
	go func() { // what was compiled for a module that has been replaced goes, once this one plays
		select {
		case <-a.seq.Ready():
			wasmcache.Tidy(paths.CacheDir(), modules.Needs)
		case <-sctx.Done():
		}
	}()
	a.applyPlugins()
	a.applyLink()
	a.addTemplates()
	a.loadInitial(o, first)
	a.loadSetlist()
	a.applyLowBuffer()
	a.startAudio(cfg.Sink)
	if first && !a.statusErr {
		a.say("welcome! ^E runs the block under the cursor — audio: "+a.sink.Name(), false)
	}
	a.reloadSamples(false)
	if err := a.startViews(); err != nil {
		a.viewsErr = err
	}
	defer a.shutdown()
	a.rec = a.recovery(o)
	a.sayAskedFirst()
	a.inMint = true
	mint.ToastDuration = 4 * time.Second
	a.sayReadAs()
	a.sayFromStart()
	mint.SetMouse(!a.cfg.MouseOff) // as it was left (Alt+O, Settings)
	a.app().Run()
	return nil
}

func newApp(cfg config.Config) *App {
	a := &App{cfg: cfg, eng: engine.New(), readWait: readWait, th: themeByName(cfg.Theme),
		marks: map[int]bool{}, audioFail: make(chan error, 1), live: -1, laterMsgs: make(chan laterMsg, 8), uiDo: make(chan func(), 64)}
	a.eng.SetBPM(cfg.BPM)
	a.eng.SetJournal(journal.New())
	a.ps.closed = map[string]bool{"Samples": true, "Drum synths": true}
	a.usePalette()
	return a
}

// addTemplates gives the sets folder the template sets, once: a song of
// each of a few kinds to play, read and change. Ones deleted or changed
// later stay as they were left.
func (a *App) addTemplates() {
	starter, ok := lang.As[lang.Starter](a.language())
	if !ok {
		return
	}
	version, sets := starter.Starters()
	a.renewTemplates(sets)
	if a.cfg.Templates >= version {
		return
	}
	if f := a.cfg.Fault(); f != nil && f.All() {
		// the settings that say they were added could not be read: any
		// that were deleted since are not to come back
		a.cfg.Templates = version
		return
	}
	added, err := templates.Install(paths.SetsDir(), sets)
	if err != nil {
		a.say("the template sets were not added: "+withoutPath(err), true)
		return
	}
	a.cfg.Templates = version
	_ = a.saveCfg()
	if len(added) > 0 {
		a.say(fmt.Sprintf("%d template sets are in your sets folder: ^O opens one (template-house, …), and the Sets page lists them", len(added)), false)
	}
}

// renewTemplates gives the template sets that nobody changed since an earlier
// release wrote them today's text, once, and says so. One with a mix or a sound of
// the person's beside it stays as it is, and has today's put next to it. The samples
// that four of them had their drums from are gone.
func (a *App) renewTemplates(sets []lang.Entry) {
	if a.cfg.Renewed >= templates.Renewal {
		return
	}
	renewed, beside, has, err := templates.Renew(paths.SetsDir(), sets, chosen.Keeps)
	if err != nil {
		a.say("the template sets were not brought up to date: "+withoutPath(err), true)
		return
	}
	if !has { // the language that is here has only the ones released before
		return
	}
	a.cfg.Renewed = templates.Renewal
	_ = a.saveCfg()
	named := func(files []string) string {
		var names []string
		for _, n := range files {
			names = append(names, chosen.SetName(n))
		}
		return andList(names)
	}
	var says []string
	if len(renewed) > 0 {
		says = append(says, "brought up to date, as you had not changed them: "+named(renewed))
	}
	if len(beside) > 0 {
		says = append(says, "new beside the ones you worked on, which are left as they are: "+named(beside))
	}
	if len(says) > 0 {
		a.say(strings.Join(says, "; ")+". The drums of the ones from before came from samples that are no longer there: these have Glicol's own synths", false)
	}
}

func (a *App) loadInitial(o Options, first bool) {
	text := a.firstSet()
	later := ""    // a set whose language is not loaded: the screen does not wait for it
	fresh := false // or a new one, in such a language
	switch {
	case o.File != "":
		if b, err := paths.ReadSet(paths.Expand(o.File)); err == nil {
			if l := chosen.For(o.File); l != nil && !l.Loaded() && a.uiDo != nil {
				later = absOf(paths.Expand(o.File))
				break
			}
			if err := a.speak(o.File); err != nil {
				a.say(filepath.Base(o.File)+" was not opened: "+clean.Line(err.Error()), true)
				break
			}
			text = string(b)
			a.setName = chosen.SetName(o.File)
			a.setFile = paths.Expand(o.File)
		} else if !errors.Is(err, os.ErrNotExist) {
			a.say(clean.Line(err.Error()), true)
		} else {
			a.setName, a.toMake = chosen.SetName(o.File), absOf(paths.Expand(o.File))
			if err := a.speak(o.File); err != nil {
				a.setName, a.toMake = "", ""
				a.say(clean.Line(err.Error()), true)
			}
			text = a.firstSet()
		}
	case !first && a.cfg.AutoLoad && a.cfg.Set != "":
		// The name comes from config.json, which anything could have
		// written: only read a set that is inside the sets folder.
		if p := chosen.Find(paths.SetsDir(), a.cfg.Set); !values.Within(paths.SetsDir(), p) {
			a.say("not loading "+clean.Line(a.cfg.Set)+": it is outside the sets folder", true)
		} else if b, err := paths.ReadSet(p); err == nil {
			if l := chosen.For(p); l != nil && !l.Loaded() && a.uiDo != nil {
				later = absOf(p)
				break
			}
			if err := a.speak(p); err != nil {
				a.say(filepath.Base(p)+" was not opened: "+clean.Line(err.Error()), true)
				break
			}
			text, a.setName, a.setFile = string(b), a.cfg.Set, p
		}
	default: // a new set, in the language last used
		if l := a.lastLanguage(); l != nil && !l.Loaded() && a.uiDo != nil {
			fresh = true
		} else if a.speakIn(l) == nil {
			text = a.firstSet()
		}
	}
	a.ed = newEditor(text)
	a.lineSnap = a.ed.Lines()
	// start on the first real statement so ^E does something straight away
	for i := range a.ed.lines {
		if t := strings.TrimSpace(a.ed.Line(i)); t != "" && !strings.HasPrefix(t, "#") {
			a.ed.row = i
			break
		}
	}
	if a.setFile != "" { // the state beside the set: nothing is asked at start-up
		a.savedAs(a.setFile)
		a.markSetOnDisk(text)
		if st, err := songstate.Read(songstate.Path(a.setFile)); err == nil {
			left := a.useState(st, opened)
			a.knowState(a.setFile, st)
			if said := a.formerNames() + leftOut(left); said != "" {
				a.say(a.setName+"'s state is open"+said, false)
			}
		} else {
			if !errors.Is(err, os.ErrNotExist) {
				a.say("the state of "+a.setName+" was not opened: "+err.Error(), true)
			} else if was := a.formerNames(); was != "" {
				a.say(a.setName+" is open"+was, false)
			}
			a.noState(a.setFile)
			a.knowState(a.setFile, nil)
		}
		a.loadSound(false)
	}
	switch {
	case later != "":
		a.loadSetAs(later, begun)
	case fresh:
		a.newSet()
	case a.lang == nil && chosen.Else() != nil:
		// the set asked for was not opened, and there is no main language: what
		// is typed is in the one there is. What was said stays to be read
		l := a.lastLanguage()
		if !a.whenLoaded(l, func(bool) { _ = a.speakIn(l) }) {
			_ = a.speakIn(l)
		}
	}
}

func (a *App) shutdown() {
	if a.views != nil {
		a.views.stop()
	}
	// First what must not be missed and takes no time, for a signal gives all of this
	// a second or so (signals.go), and an export or a language that is starting can take longer.
	a.endFirst()
	a.exports.end(3 * time.Second) // what one has written is taken away, and not left hidden
	a.seqCancel()
	if a.lnk != nil {
		a.lnk.Stop()
	}
	if a.plugs != nil {
		a.eng.SetPlugins(nil)
		a.plugs.Close()
	}
	if a.oscIn != nil {
		a.oscIn.Close()
	}
	if a.feed != nil {
		a.eng.SetInput(nil)
		a.feed.Close()
	}
	if a.midiIn != nil {
		a.midiIn.Close()
	}
	a.seq.Close()
	a.stopAudio()
}

// endFirst is what must not be missed as susynth ends, and takes no time.
func (a *App) endFirst() {
	a.eng.SetOutputs(nil) // the notes that are held on a MIDI output end
	for _, o := range a.outs {
		o.Close()
	}
	a.eng.StopRecording() // a recording still going is finished and kept
	a.keepSettings()
}

// keepSettings writes the settings as susynth ends.
func (a *App) keepSettings() {
	a.cfg.Theme = a.th.Name
	a.cfg.BPM = a.eng.BPM()
	// the set to open next time, which must be in the sets folder: one
	// opened from elsewhere is not, and its name could be another set's
	a.cfg.Set = a.setName
	if p, err := setPath(a.setName, chosen.Ending); a.setFile != "" && (err != nil || p != absOf(a.setFile)) {
		a.cfg.Set = ""
	}
	// the message row is gone by now: what is to be said is said under it
	kept := a.cfgKept
	if err := a.saveCfg(); err != nil {
		fmt.Fprintln(os.Stderr, "susynth: the settings were not saved: "+withoutPath(err))
	} else if a.cfgKept != kept {
		fmt.Fprintln(os.Stderr, "susynth: config.json had a mistake in it: it is kept as "+a.cfgKept)
	}
}

func (a *App) say(msg string, isErr bool) {
	kind := "info"
	if isErr {
		kind = "err"
	}
	a.addLog(kind, msg, 0)
}

// sayReadAs says of the set that susynth was started with, there or yet to be made, that
// its ending is no language's: last of what is said at the start, and by itself.
func (a *App) sayReadAs() {
	if file := cmp.Or(a.setFile, a.toMake); file != "" {
		if as := chosen.ReadAs(file); as != "" {
			a.say(filepath.Base(file)+" is open: "+as, false)
		}
	}
}

// sayFromStart shows on the message row what was said before there was a
// screen: the first thing that went wrong, with how many more the log has, and
// where nothing did, the last thing said. Until then it is in the log alone.
func (a *App) sayFromStart() {
	a.starting = time.Now().Add(startSaid)
	first, wrong := "", 0
	for _, l := range a.log {
		if l.Kind != "err" {
			continue
		}
		if wrong++; wrong == 1 {
			first = l.Text
		}
	}
	switch {
	case wrong > 1: // how many comes first: a long line is cut at its end
		first = fmt.Sprintf("%d things went wrong at the start (Alt+l shows them): %s", wrong, first)
		fallthrough
	case wrong == 1:
		a.status, a.statusErr, a.statusAt = first, true, time.Now()
		mint.ToastError(first)
	case a.status != "":
		a.statusAt = time.Now()
		mint.Toast(a.status)
	}
}

// startSaid is how long what goes wrong still belongs to the start: an output that
// does not open says so a moment after the screen is there.
const startSaid = 10 * time.Second

// addLog keeps one session line, and shows an error or a message on the
// message row.
func (a *App) addLog(kind, text string, line int) {
	if text != "" { // nothing clears the message row, and is no line of the session
		a.log = append(a.log, logLine{At: time.Now(), Kind: kind, Text: text, Line: line})
	}
	if len(a.log) > 400 {
		a.log = append([]logLine(nil), a.log[len(a.log)-400:]...)
	}
	if a.statusErr && time.Now().Before(a.starting) {
		if kind == "err" { // counted in, and what was said first still is
			until := a.starting
			a.sayFromStart()
			a.starting = until
		}
		return
	}
	a.status, a.statusErr, a.statusAt = text, kind == "err", time.Now()
	if a.inMint && (kind == "info" || kind == "err") {
		// Shown on the footer for a few seconds; the log keeps it (Alt+l).
		if kind == "err" {
			mint.ToastError(text)
		} else {
			mint.Toast(text)
		}
	}
}

// ---- audio ----------------------------------------------------------------

func (a *App) startAudio(name string) {
	a.stopAudio()
	s, err := audio.Open(name)
	if err != nil {
		a.say("no sound: "+err.Error()+" — running silent; ^R still records", true)
		s, _ = audio.Open("none")
	}
	a.runAudio(s)
}

// runAudio plays the engine into s, on a goroutine of its own.
func (a *App) runAudio(s audio.Sink) {
	a.sink = s
	a.eng.SetLowLatency(audio.LowLatency(s))
	if p, ok := s.(audio.Pulling); ok { // the device is the clock
		a.eng.SetPulledFrom(p.Pulled)
	} else {
		a.eng.SetPulledFrom(nil)
	}
	if h, ok := s.(audio.Heard); ok { // the playhead follows the sound itself
		a.eng.SetHeardFrom(h.Heard, s.Latency())
	} else {
		a.eng.SetHeardFrom(nil, 0)
	}
	defer a.applyOutputs()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.runDone = make(chan struct{})
	done, eng, delay := a.runDone, a.eng, a.outDelay()
	a.tap = nil // its clicks were timed for the output before
	go func() {
		defer close(done)
		if err := eng.Run(ctx, s.Write, delay); err != nil && ctx.Err() == nil {
			select {
			case a.audioFail <- err:
			default:
			}
		}
	}()
}

func (a *App) stopAudio() {
	if a.rejoin != nil {
		a.rejoin()
		a.rejoin = nil
	}
	if a.cancel != nil {
		a.cancel()
	}
	// The sink is closed before the engine is waited for: the engine may
	// be inside the sink's Write, waiting for a device that has stopped
	// taking sound (a sound server gone, a card unplugged), and only Close
	// wakes it. Waiting first froze susynth on Alt+a, a new output in
	// Settings, or ^Q.
	if a.sink != nil {
		a.sink.Close()
	}
	if a.cancel != nil {
		<-a.runDone
		a.cancel = nil
	}
	a.sink = nil
}

func (a *App) cycleAudio() { a.stepAudio(1) }

// ---- main loop --------------------------------------------------------------

// ---- keys -------------------------------------------------------------------

// loopRe finds the line a heard chain begins on: "bass: saw 55". A chain
// is a track.
var loopRe = regexp.MustCompile(`^\s*([a-z][a-z0-9_]*)\s*:`)

// trackOnCursor finds the chain the cursor is in and its track number.
func (a *App) trackOnCursor() (int, string, bool) {
	name := a.loopOnCursor()
	if name == "" {
		return 0, "", false
	}
	for _, t := range a.eng.Snapshot().Tracks {
		if t.Name == name {
			return t.ID, t.Name, true
		}
	}
	return 0, name, false
}

func (a *App) handleKey(k key) {
	a.starting = time.Time{}
	if a.tap != nil {
		a.tapKey(k)
		return
	}
	if a.prompt != nil {
		a.awaiting, a.awaitBuf = "", ""
		a.promptKey(k)
		return
	}
	if a.awaiting != "" {
		a.trackCommand(k)
		return
	}
	// The shortcuts are Alt+key. Esc on its own goes back to Play, gives the
	// Tracks pane's keys back and closes questions; it is not a shortcut's
	// first half, and it does not clear the log or an error.
	from := a.page // the page a page-cycling key counts from
	if k.alt && k.kind == kRune && k.r == 'm' {
		if a.ctx != nil {
			a.ctx.OpenPages()
		}
		return
	}
	if k.alt && k.kind == kRune {
		if step := pageStep(k.r); step != 0 {
			a.stepPage(from, step)
			return
		}
	}
	if k.alt {
		a.altKey(k)
		return
	}
	if a.tp.focus {
		if a.page == pagePlay {
			switch a.side {
			case sideTracks:
				a.tracksKey(k)
				return
			case sideMixer, sideSounds, sidePlugins, sideArrange, sideAutomation, sideDevice, sideChain, sideSong, sideSample:
				a.sideToolKey(k)
				return
			}
		}
		a.tp.focus = false
	}
	if a.page != pagePlay {
		// transport keys work everywhere; the rest belongs to the page
		if k.kind == kCtrl && strings.ContainsRune("gprq", k.r) {
			a.ctrlKey(k.r)
			return
		}
		a.pageKey(k)
		return
	}
	a.editorKey(k)
}

// editorKey handles typing, moving, selecting and clipboard keys in the editor.
func (a *App) editorKey(k key) {
	ed := a.ed
	// moving: Shift extends the selection, anything else drops it
	move := func(f func()) {
		if k.shift {
			ed.Mark()
		} else {
			ed.Unmark()
		}
		f()
		ed.BreakRun()
	}
	edit := func(kind string, f func()) {
		ed.Checkpoint(kind)
		f()
		a.edited()
	}
	switch k.kind {
	case kCtrl:
		switch k.r {
		case 'a':
			ed.SelectAll()
		case 'c':
			a.copySelection(false)
		case 'x':
			a.copySelection(true)
		case 'v':
			if a.clipboard == "" {
				a.say("nothing copied yet — select with Shift+arrows and ^C (or paste with your terminal's paste key)", false)
				return
			}
			edit("", func() { ed.InsertText(a.clipboard) })
		case 'z':
			if ed.Undo() {
				a.edited()
			} else {
				a.say("nothing to undo", false)
			}
		case 'y':
			if ed.Redo() {
				a.edited()
			} else {
				a.say("nothing to redo", false)
			}
		case 'k':
			edit("", func() { ed.Unmark(); ed.KillLine() })
		default:
			a.ctrlKey(k.r)
		}
	case kPaste:
		if k.text != "" {
			edit("", func() { ed.InsertText(k.text) })
		}
	case kEsc:
		ed.Unmark()
	case kRune:
		kind := "type"
		if k.r == ' ' {
			kind = "space"
		}
		if _, _, sel := ed.Selection(); sel {
			kind = ""
		}
		edit(kind, func() { ed.DeleteSelection(); ed.Insert(k.r) })
	case kTab:
		if k.shift {
			return // Shift+Tab is a plug-in's controls' key: it types nothing
		}
		edit("", func() { ed.DeleteSelection(); ed.Insert(' '); ed.Insert(' ') })
	case kEnter:
		edit("", func() { ed.DeleteSelection(); ed.Newline() })
	case kBackspace:
		if _, _, sel := ed.Selection(); sel {
			edit("", func() { ed.DeleteSelection() })
		} else {
			edit("back", func() { ed.Unmark(); ed.Backspace() })
		}
	case kDelete:
		if _, _, sel := ed.Selection(); sel {
			edit("", func() { ed.DeleteSelection() })
		} else {
			edit("del", func() { ed.Unmark(); ed.Delete() })
		}
	case kUp, kDown:
		if k.ctrl {
			a.nudge(map[bool]int{true: 1, false: -1}[k.kind == kUp], k.shift)
			return
		}
		move(func() { ed.Vert(map[bool]int{true: -1, false: 1}[k.kind == kUp]) })
	case kLeft:
		move(ed.Left)
	case kRight:
		move(ed.Right)
	case kHome:
		move(ed.Home)
	case kEnd:
		move(ed.End)
	case kPgUp:
		move(func() { ed.Vert(-10) })
	case kPgDn:
		move(func() { ed.Vert(10) })
	}
}

// copySelection copies (or cuts) the selection, or the current line when
// nothing is selected, to susynth's clipboard and the system clipboard.
func (a *App) copySelection(cut bool) {
	ed := a.ed
	text := ed.SelectedText()
	whole := text == ""
	if whole {
		text = ed.Line(ed.row) + "\n"
	}
	a.clipboard = text
	copyToSystem(text)
	n := strings.Count(strings.TrimSuffix(text, "\n"), "\n") + 1
	what := txt.Count(n, "line")
	if !whole && n == 1 {
		what = txt.Count(len([]rune(text)), "character")
	}
	if !cut {
		ed.Unmark()
		a.say("copied "+what, false)
		return
	}
	ed.Checkpoint("")
	if whole {
		ed.KillLine()
	} else {
		ed.DeleteSelection()
	}
	a.edited()
	a.say("cut "+what+" — ^V pastes, ^Z undoes", false)
}

func (a *App) edited() {
	a.editN++
	a.dirty = true
	lines := a.ed.Lines()
	if a.lineSnap != nil && len(lines) != len(a.lineSnap) {
		a.errs = remapErrs(a.errs, a.lineSnap, lines)
		a.marks = remapMarks(a.marks, a.lineSnap, lines)
		p, s := lineAffinity(a.lineSnap, lines)
		a.lineEdits = append(a.lineEdits, lineEdit{p, s, len(a.lineSnap), len(lines)})
	}
	a.lineSnap = lines
}

func (a *App) altKey(k key) {
	if isLogScroll(k) {
		if a.page == pagePlay && a.side == sideLog {
			a.scrollLog(k, 8)
			return
		}
		if a.page == pagePlay && (k.kind == kUp || k.kind == kDown) && a.numberUnderCursor() {
			a.nudge(map[bool]int{true: 1, false: -1}[k.kind == kUp], k.shift)
			return
		}
		// Alt+arrows are not a shortcut. Treat them as plain movement, which is
		// what they did before the log learned to scroll.
		k.alt = false
		if a.page == pagePlay {
			a.editorKey(k)
		} else {
			a.pageKey(k)
		}
		return
	}
	switch {
	case k.kind == kEnter:
		a.eval(true)
	case k.kind != kRune:
	case k.r >= '1' && k.r <= '9':
		// A digit on its own used to mute, and caught people by surprise.
		// Mute and stop now ask for a number on purpose.
		a.say("tracks: Alt+u then a number mutes, Alt+k then a number stops, Alt+s solos", false)
	case k.r == 'u':
		a.awaiting, a.awaitBuf = "mute", ""
		a.trackMenu("Mute", "its number mutes it, or brings it back", "mute: track number (Enter confirms)")
	case k.r == 'k':
		a.awaiting, a.awaitBuf = "stop", ""
		a.trackMenu("Stop", a.w("its number stops it · Enter: the cursor's {part}"), a.w("stop: track number, or Enter for the {part} under the cursor"))
	case k.r == 's':
		a.awaiting, a.awaitBuf = "solo", ""
		a.trackMenu("Solo", "its number solos it · 0 clears", "solo: press a track number (0 clears)")
	case k.r == '-' || k.r == '=' || k.r == '+' || k.r == '_':
		id, name, ok := a.trackOnCursor()
		if name == "" {
			a.say(a.w("put the cursor in a {part} to change its level"), true)
			return
		}
		if !ok {
			a.say(name+" is not playing — ^E runs it", true)
			return
		}
		d := 0.1
		if k.r == '-' || k.r == '_' {
			d = -0.1
		}
		if v, ok := a.eng.AdjustLevel(id, d); ok {
			a.say(fmt.Sprintf("%s level %d%%", name, int(v*100+0.5)), false)
		}
	case k.r == ',' || k.r == '<':
		a.filterKey(map[bool]int{true: -4, false: -1}[k.r == '<'])
	case k.r == '.' || k.r == '>':
		a.filterKey(map[bool]int{true: 4, false: 1}[k.r == '>'])
	case k.r == 'i':
		a.mixStep(1)
	case k.r == 'o':
		a.fadeOld()
	case k.r == 'l':
		if a.page != pagePlay {
			a.gotoPage(pagePlay)
		}
		a.setCodeOnly(false)
		if a.side == sideLog {
			a.side = sideTracks
			a.say("tracks — Alt+l shows the log", false)
		} else {
			a.side = sideLog
			a.logOff = 0
			a.say("log — Alt+↑↓ scrolls, Alt+l goes back to tracks", false)
		}
	case k.r == 'r':
		if a.page != pagePlay {
			a.gotoPage(pagePlay)
		}
		a.chooseSide()
	case k.r == 'c':
		a.chooseTracks()
	case k.r == 'v':
		a.chooseView()
	case k.r == 'x':
		a.startPrompt("midi", "export MIDI, seconds (1-600): ", "30")
	case k.r == 'w':
		a.writeMoves()
	case k.r == 'j', k.r == 'J', k.r == '}', k.r == '{':
		// j and J: the next and previous section, when this one ends; } and {
		// the same at the next bar
		name := map[bool]string{true: "next", false: "previous"}[k.r == 'j' || k.r == '}']
		a.gotoSection(name, k.r == '}' || k.r == '{')
	case k.r == 'g':
		if a.songPlaying() {
			a.askSection()
		}
	case k.r == 'h':
		if a.songPlaying() {
			if err := a.seq.HoldSection(); err != nil {
				a.say("hold: "+err.Error(), true)
			}
		}
	case k.r == 'n':
		a.liveStep(1)
	case k.r == 'p':
		a.liveStep(-1)
	case k.r == 't':
		a.th = nextTheme(a.th)
		a.usePalette()
		a.cfg.Theme = a.th.Name
		if err := a.saveCfg(); err != nil {
			a.say("theme: "+a.th.Name+", but it could not be saved: "+withoutPath(err), true)
			return
		}
		a.say("theme: "+a.th.Name, false)
	case k.r == 'a':
		a.cycleAudio()
	case k.r == 'e':
		a.evalAlone()
	case k.r == 'S':
		a.soloCursor()
	case k.r == 'C':
		a.showChain()
	case k.r == 'N':
		a.showSong()
	case k.r == 'E':
		a.showSamples()
	case k.r == 'T':
		a.chooseTool()
	case k.r == 'G':
		a.slideNotes()
	case k.r == 'y':
		a.askChord()
	case k.r == 'U':
		a.transpose(1)
	case k.r == 'D':
		a.transpose(-1)
	case k.r == 'K':
		a.chooseDevice()
	case k.r == 'A':
		a.showArrange()
	case k.r == 'W':
		a.showAutomation()
	case k.r == 'z':
		a.browsePresets()
	case k.r == 'Z':
		a.askPreset()
	case k.r == 'O':
		a.setMouse(a.cfg.MouseOff, true)
	case k.r == 'P':
		a.askPack()
	case k.r == 'X':
		a.askExport()
	case k.r == 'q':
		a.askGroove()
	case k.r == 'd':
		a.askNote()
	}
}

func (a *App) ctrlKey(r rune) {
	switch r {
	case 'e':
		a.eval(false)
	case 'g':
		a.eng.StopPreview()
		a.linkTransport(false)
		a.seq.Stop(true)
		a.marks = map[int]bool{}
		a.say(a.w("stopped every {part} (^E or ^P to start again)"), false)
	case 'p':
		if a.seq.Running() || a.eng.Playing() {
			a.linkTransport(false)
			a.seq.Stop(false)
			a.marks = map[int]bool{}
			a.say("stopped", false)
		} else {
			a.eval(true)
		}
	case 'r':
		a.toggleRecord()
	case 's':
		// a set opened from elsewhere is saved back where it came from
		initial := a.setName
		if a.setFile != "" && !inSetsFolder(a.setFile) {
			initial = shortPath(a.setFile)
		} else if a.setFile == "" && a.toMake != "" {
			initial = shortPath(a.toMake)
		}
		a.saveOver = ""
		a.startPrompt("save", "save set as (name or path): ", initial)
	case 'o':
		if !a.mayReplaceEditor() {
			return
		}
		a.startPrompt("load", "open (set name or path, Tab completes): ", "")
		a.say("sets: "+a.listSets()+a.w("   · or a path to a {.ext} file anywhere: ~/songs/groove{.ext}"), false)
	case 'l':
		a.errs = nil
		a.say("error markers cleared — the log keeps them (Alt+l)", false)
	case 'q':
		a.quit = true // Mint asks canLeave before it closes
	}
}

// ---- eval -------------------------------------------------------------------

// codeErr is an error to mark in the editor; line is 0-based, -1 = none.
type codeErr struct {
	Line int
	Text string
}

func (e codeErr) String() string {
	if e.Line < 0 {
		return e.Text
	}
	return fmt.Sprintf("line %d: %s", e.Line+1, e.Text)
}

// eval gives the code to Glicol: all of it, which changes only the chains
// that differ.
func (a *App) eval(all bool) {
	cursor := a.ed.row + 1
	if all {
		cursor = 0
	}
	a.give(a.ed.Text(), cursor, all)
}

// scriptPatience is how long the keys and the screen wait for a set's own JavaScript, which is done in a few
// milliseconds unless something is wrong with it.
const scriptPatience = 80 * time.Millisecond

// packPatience is that for a pack, which is asked for by hand and now and then.
const packPatience = 2 * time.Second

// give gives Glicol code to run: the editor's, or what glicol.Alone makes
// of it, which has the editor's lines on the editor's line numbers.
func (a *App) give(code string, cursor int, all bool) {
	if a.relearn() || a.unplayed() {
		return
	}
	a.errs = nil
	if !a.seq.Running() {
		a.linkTransport(true)
	}
	if all { // the piano roll fits itself to the set afresh
		a.eng.ResetRollSpans()
	}
	a.runsAgain = 0
	a.lastRunText = code
	in := a.tongue()
	a.lastRunIn, a.lastRunSet = in.name, a.which
	a.runsAs(code)
	a.lastRunID = a.seq.RunIn(in.name, in.run, a.withSound(code), cursor)
	a.runStarted(a.lastRunID)
	if a.seq.IsReady() && a.seq.Waiting() {
		a.say(a.w("{Lang} is starting: your code runs, and what plays stops, when it is ready"), false)
	}
	if !a.seq.IsReady() {
		if err := a.seq.Err(); err != nil {
			return
		}
		a.waitToast = true
		a.say(a.w("{Lang} is still starting — your code runs the moment it's ready"), false)
	}
}

type laterMsg struct {
	text  string
	isErr bool
}

// later shows a message from a background job on the next frame.
func (a *App) later(text string, isErr bool) {
	select {
	case a.laterMsgs <- laterMsg{text, isErr}:
	default:
	}
}

// pollLater shows what later was given.
func (a *App) pollLater() {
	for len(a.laterMsgs) > 0 {
		m := <-a.laterMsgs
		a.say(m.text, m.isErr)
	}
}

// pollSeq shows what Glicol reported since the last frame.
func (a *App) pollSeq() {
	a.pollDo()
	a.pollMidi()
	a.pollInput()
	a.pollLater()
	if a.reloadLater.Swap(false) {
		a.reloadSamples(false)
	}
	a.pollLink()
	if a.waitToast && a.seq.IsReady() && !a.seq.Waiting() {
		a.waitToast = false
	}
	if err := a.eng.RecordingFailed(); err != nil {
		a.say(a.recordingStopped(err), true)
	}
	sawErr := false
	fresh := time.Since(a.statusAt) < 2*time.Second && !a.statusErr // what the person just did is on the message row
	var warned []string                                             // what this batch says could not be done, though the set plays
	for _, n := range a.seq.Notes() {
		switch n.Kind {
		case "err":
			n.Line, n.Text = a.placed(n.Line, n.Text)
			e := codeErr{Line: n.Line - 1, Text: n.Text}
			a.errs = append(a.errs, e)
			if len(a.errs) > 20 {
				a.errs = a.errs[len(a.errs)-20:]
			}
			a.addLog("err", e.String(), n.Line)
			sawErr = true
		case "log":
			if !n.Warn {
				a.addLog("log", n.Text, 0)
				continue
			}
			if n.Text == ahead.VoicesLate {
				if a.saidAgain(n.Text, time.Now()) {
					warned = append(warned, n.Text)
				}
				continue
			}
			n.Line, n.Text = a.placed(n.Line, n.Text)
			text := codeErr{Line: n.Line - 1, Text: n.Text}.String()
			a.log = append(a.log, logLine{At: time.Now(), Kind: "log", Text: text, Line: n.Line})
			warned = append(warned, text)
		case "info": // what the person waits for, on the message row
			a.addLog("info", n.Text, 0)
		case "hint": // the code does something not as it may seem
			n.Line, n.Text = a.placed(n.Line, n.Text)
			a.addLog("log", n.Text, n.Line)
		case "ask":
			// the set asks to fetch a sample from a site not yet allowed
			a.addLog("log", n.Text, n.Line)
			if a.prompt == nil {
				a.askHost = n.Host
				a.askFetch(n.Host, n.Count)
			}
		case "again":
			// what that run waited for is here (the samples it asked
			// for, the Glicol it asked for): run it again, if the code is
			// still what was run. A few times at most for one run of
			// yours: a sample that is fetched and still not there is not
			// fetched round and round.
			if n.RunID == a.lastRunID && a.ed.Text() == a.lastRunText && a.runsAgain < 3 {
				again := a.runsAgain + 1
				a.eval(true)
				a.runsAgain = again
			}
		case "ran":
			if n.First == 0 {
				continue
			}
			for i := n.First - 1; i <= n.Last-1; i++ {
				a.marks[i] = true
			}
			msg := fmt.Sprintf("running lines %d–%d", n.First, n.Last)
			switch n.When {
			case "":
			case live.OnOwn:
				msg += " " + a.heardWhen()
			default:
				msg += " on the next " + n.When
			}
			if time.Since(a.statusAt) < 2*time.Second && !a.statusErr {
				// what the person just did (a nudge, going live) stays on the
				// message row; the log has this too
				a.log = append(a.log, logLine{At: time.Now(), Kind: "info", Text: msg})
				continue
			}
			a.addLog("info", msg, 0)
		}
	}
	if !sawErr {
		a.warnRow(warned, fresh)
	}
	if sawErr {
		// an error in the same batch stays on the message row
		for i := len(a.log) - 1; i >= 0; i-- {
			if a.log[i].Kind == "err" {
				a.status, a.statusErr, a.statusAt = a.log[i].Text, true, a.log[i].At
				break
			}
		}
	}
}

// warnRow shows on the message row what a run says could not be done, the
// first of it: the set plays, and the log has it all. What was said of the
// last run too does not cover what the person has just done (a value
// nudged runs the code each time).
func (a *App) warnRow(texts []string, fresh bool) {
	if len(texts) == 0 {
		return
	}
	said, text := a.warned == texts[0], texts[0]
	a.warned = texts[0]
	if said && fresh {
		return
	}
	if more := len(texts) - 1; more > 0 {
		text += fmt.Sprintf(" (and %d more: Alt+l shows the log)", more)
	}
	a.status, a.statusErr, a.statusAt = text, false, time.Now()
	if a.inMint {
		mint.ToastWarn(text)
	}
}

// ---- sets & recording --------------------------------------------------------

// startPrompt asks for a name or a number. On the Play page the question
// is typed on the line under the code, so nothing covers the code while
// music plays; on the other pages it is a Mint pop-up.
func (a *App) startPrompt(kind, label, initial string) {
	if a.page != pagePlay && a.inMint {
		title := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(label), ":"))
		if title != "" {
			title = strings.ToUpper(title[:1]) + title[1:]
		}
		name, ok := mint.Prompt(title, "", initial)
		if !ok {
			a.say("cancelled", false)
			return
		}
		a.finishPrompt(kind, strings.TrimSpace(name))
		return
	}
	a.prompt = &prompt{label: label, buf: []rune(initial), kind: kind}
}

func (a *App) promptKey(k key) {
	p := a.prompt
	switch {
	case k.kind == kEsc || (k.kind == kCtrl && k.r == 'c'):
		a.prompt = nil
		a.say("cancelled", false)
	case k.kind == kEnter && !k.alt:
		name := strings.TrimSpace(string(p.buf))
		a.prompt = nil
		a.finishPrompt(p.kind, name)
	case k.kind == kBackspace:
		if len(p.buf) > 0 {
			p.buf = p.buf[:len(p.buf)-1]
		}
	case k.kind == kTab && !k.shift && (p.kind == "load" || p.kind == "save"):
		a.tabInPrompt()
	case k.kind == kRune && !k.alt:
		p.buf = append(p.buf, k.r)
	case k.kind == kPaste:
		p.buf = append(p.buf, []rune(strings.TrimSpace(strings.SplitN(k.text, "\n", 2)[0]))...)
	}
}

// finishPrompt acts on what was typed for a question of this kind.
func (a *App) finishPrompt(kind, name string) {
	switch kind {
	case "chainpanel":
		then := a.cp.ask
		a.cp.ask = nil
		if then != nil && strings.TrimSpace(name) != "" {
			then(name)
		}
		return
	case "diskset":
		text := a.diskText
		a.diskText = ""
		if yes := strings.ToLower(strings.TrimSpace(name)); yes == "y" || yes == "yes" {
			a.takeSetFromDisk(text)
		} else {
			a.say("kept what is here: ^S writes it over the file", false)
		}
		return
	case "fetch":
		host := a.askHost
		a.askHost = ""
		if yes := strings.ToLower(strings.TrimSpace(name)); yes != "y" && yes != "yes" {
			name = ""
		}
		if name == "" || host == "" {
			a.say("nothing is fetched from "+host+"; the set plays once its samples are in your samples folder", false)
			return
		}
		if !slices.Contains(a.cfg.FetchHosts, host) {
			a.cfg.FetchHosts = append(a.cfg.FetchHosts, host)
			a.saveConfig()
		}
		live.AllowHost(host)
		a.say("sets may fetch samples from "+host+" (Settings forgets it)", false)
		if a.ed.Text() == a.lastRunText {
			a.eval(true)
		}
		return
	case "plugval":
		a.typedControl(name)
		return
	case "plugfind": // nothing typed shows everything again
		a.ps.find, a.ps.sel = name, 0
		a.reopen()
		return
	case "viewterm":
		a.cfg.ViewTerm = strings.TrimSpace(name)
		a.saveConfig()
		if a.cfg.ViewTerm == "" {
			a.say("viewer windows open in a terminal susynth finds", false)
		}
		return
	case "oscaddr":
		if err := validAddr(name); err != nil {
			a.say(err.Error(), true)
			return
		}
		a.cfg.OSCAddr = name
		a.applyOutputs()
		a.saveConfig()
		return
	case "oscsets":
		if name = strings.TrimSpace(name); name != "" {
			if _, err := setsAddr(name); err != nil {
				a.say(err.Error(), true)
				return
			}
		}
		a.cfg.OSCSetsTo = name
		if name != "" {
			a.cfg.OSCSets = oscAddress
		} else if a.cfg.OSCSets == oscAddress {
			a.cfg.OSCSets = oscHere
		}
		a.applyOutputs()
		a.saveConfig()
		return
	case "midiin":
		a.cfg.MidiIn, a.heldOff.MidiIn = name, ""
		a.applyOutputs()
		a.saveConfig()
		return
	case "plugindirs":
		a.cfg.PluginDirs = strings.TrimSpace(name)
		a.applyPlugins()
		a.saveConfig()
		return
	case "oscinport":
		var port int
		if _, err := fmt.Sscan(name, &port); err != nil || port < 1 || port > 65535 {
			a.say("use a port number from 1 to 65535", true)
			return
		}
		a.cfg.OSCInPort, a.cfg.OSCIn = port, true
		a.applyOutputs()
		a.saveConfig()
		return
	case "mididev":
		a.cfg.MidiDev, a.heldOff.MidiDev = name, ""
		a.applyOutputs()
		a.saveConfig()
		if a.cfg.MidiDev != "" {
			a.say("MIDI output: "+a.cfg.MidiDev, false)
		}
		return
	}
	if name == "" {
		if kind == "load" {
			a.say("sets: "+a.listSets(), false)
		}
		return
	}
	switch kind {
	case "section":
		if name != "" {
			a.gotoSection(strings.TrimPrefix(name, ":"), false)
		}
	case "save":
		a.saveSet(name)
	case "chord":
		a.writeChord(name)
	case "pack":
		a.packSong(name)
	case "preset":
		a.savePreset(name)
	case "arrbars", "arrtempo", "arrkey", "arrlevel", "arrname":
		a.arrangeTyped(kind, name)
	case "autoadd", "autopoint":
		a.autoTyped(kind, name)
	case "vdmap", "vdplay":
		a.deviceTyped(kind, name)
	case "mixkeep":
		a.keepMix(name)
	case "mixgo":
		a.goMixTyped(name)
	case "groove":
		a.writeGroove(name)
	case "note":
		a.writeNote(name)
	case "sound":
		a.exportTo(name)
	case "soundsecs":
		a.exportSound(name)
	case "stateask":
		if yes := strings.ToLower(name); yes == "y" || yes == "yes" {
			a.startPrompt("statefile", "state file, or the folder it is in: ", "")
		}
	case "statefile":
		a.takeStateFile(name)
	case "openstate":
		a.openStateFile(name)
	case "midi":
		var n int
		if _, err := fmt.Sscanf(name, "%d", &n); err != nil || n < 1 || n > 600 {
			a.say("seconds must be a number from 1 to 600", true)
			return
		}
		a.exportMIDI(n)
	default:
		a.loadSet(name)
	}
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._ -]*$`)

// maxSetName is the most characters a set's name has, its ending aside.
const maxSetName = 61

// setPath is the file of the set called name in the sets folder: with
// ending, where the name has no set's ending.
func setPath(name, ending string) (string, error) {
	bare := strings.TrimSuffix(name, chosen.Ending)
	if !nameRe.MatchString(bare) || strings.Contains(name, "..") {
		return "", errors.New("use letters, digits, - _ . and spaces in set names")
	}
	if len(bare) > maxSetName {
		return "", fmt.Errorf("that name is too long: it has %d characters, and a set's has %d at most", len(bare), maxSetName)
	}
	if !chosen.IsSet(name) {
		name += ending
	}
	return filepath.Join(paths.SetsDir(), name), nil
}

// setThere is setPath for a set that is to be there: one listed, or kept in
// the set list or the settings (chosen.Find).
func setThere(name string) (string, error) {
	p, err := setPath(name, chosen.Ending)
	if err != nil {
		return "", err
	}
	return chosen.Find(filepath.Dir(p), filepath.Base(p)), nil
}

// ownFile is the file of the set that is open, where typed at ^S is its name
// or its path: a set that is open keeps its file, whatever it is called and
// whatever languages come and go meanwhile. "" where it is another.
func (a *App) ownFile(typed string) string {
	if a.setFile == "" {
		return ""
	}
	own := absOf(a.setFile)
	if typed == a.setName && inSetsFolder(own) {
		return own
	}
	if looksLikePath(typed) && absOf(paths.Expand(typed)) == own {
		return own
	}
	return ""
}

// absOf is a file's whole path, however it was named.
func absOf(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

func (a *App) saveSet(name string) {
	own := a.ownFile(name)
	p, err := own, error(nil)
	if own == "" {
		p, err = setTarget(name, false, a.ending())
	}
	if err == nil && !looksLikePath(name) {
		_, err = paths.Ensure(paths.SetsDir())
	}
	if err == nil {
		if st, e := os.Stat(filepath.Dir(p)); e != nil || !st.IsDir() {
			err = fmt.Errorf("there is no folder %s", shortPath(filepath.Dir(p)))
		}
	}
	if err == nil && own == "" && !a.mayWriteOver(name, p) {
		return
	}
	if err == nil && a.changedUnseen(p) {
		return // asked first; ^S after it saves
	}
	var moved []string // another set's files, which were kept under this one's name
	if err == nil {
		moved, err = chosen.MakeRoom(p)
	}
	if err == nil {
		err = safefile.WriteString(p, a.ed.Text(), 0o644)
	}
	if err != nil {
		a.say("save failed: "+withoutPath(err), true)
		return
	}
	a.setName, a.dirty = chosen.SetName(p), false
	a.setFile, a.toMake = p, ""
	a.savedAs(p)
	a.markSetOnDisk(a.ed.Text())
	if own == "" { // saved with another ending, it is a set in another language
		if err := a.speak(p); err != nil {
			a.say("saved "+shortPath(p)+", and not its state: "+clean.Line(err.Error()), true)
			return
		}
	}
	a.keepTakesLogged()
	if a.saveState(p) {
		a.say("saved "+shortPath(p)+" and its state ("+filepath.Base(songstate.Path(p))+")"+a.theirsSaid()+a.unkeptSaid()+movedSaid(moved), false)
	}
}

// mayWriteOver checks before a set is saved as typed, in the file p, where
// another set has that file: a pop-up off the Play page, and on it a second
// Enter at the same question.
func (a *App) mayWriteOver(typed, p string) bool {
	was := a.saveOver
	a.saveOver = ""
	there, err := os.Stat(p)
	if err != nil || !there.Mode().IsRegular() {
		return true
	}
	if own, err := os.Stat(a.setFile); err == nil && os.SameFile(own, there) {
		return true // the open set's, by another path
	}
	name := chosen.SetName(p)
	if a.page != pagePlay && a.inMint {
		return mint.Confirm("There is a set called "+name+". Write over it?", "It is another set than the one that is open: its code and its state are lost.")
	}
	if was == p {
		return true
	}
	a.saveOver = p
	a.startPrompt("save", name+" is another set. Enter again writes over it, Esc does not: ", typed)
	return false
}

// movedSaid names the files of another set that chosen.MakeRoom moved.
func movedSaid(moved []string) string {
	if len(moved) == 0 {
		return ""
	}
	var names []string
	for _, p := range moved {
		names = append(names, filepath.Base(p))
	}
	return " · another set was called that: its files are now " + andList(names)
}

func (a *App) loadSet(name string) { a.loadSetAs(name, opened) }

// loadSetAs opens the set called name (or at that path) and the state
// beside it.
func (a *App) loadSetAs(name string, how opening) {
	if isPack(name) {
		a.openPack(name)
		return
	}
	p, err := setTarget(name, true, chosen.Ending)
	var text string
	if err == nil {
		text, err = readSetFile(p)
	}
	if err == nil && a.toLoad(p, func() { a.loadSetAs(name, how) }) {
		return
	}
	if err == nil {
		err = a.speak(p)
	}
	if err != nil {
		why := withoutPath(err)
		if why != err.Error() { // the path was all that said which file
			why = filepath.Base(p) + ": " + why
		}
		a.say("load failed: "+why, true)
		return
	}
	a.putSet(p, text)
	from := ""
	if !inSetsFolder(p) {
		from = " from " + shortPath(filepath.Dir(p))
	}
	if as := chosen.ReadAs(p); as != "" {
		from += " (" + as + ")"
	}
	a.openState(p, "loaded "+a.setName+from, how)
	a.loadSound(false)
}

// putSet puts the set at p, whose text is text, in the editor.
func (a *App) putSet(p, text string) {
	a.ed.SetText(text)
	a.ed.undo, a.ed.redo = nil, nil // the history of the set before is not this one's
	a.lineSnap = a.ed.Lines()
	a.lineEdits, a.runEpoch = nil, nil // lines from the old code no longer apply
	a.setName, a.dirty = chosen.SetName(p), false
	a.errs, a.marks = nil, map[int]bool{}
	a.setFile, a.toMake = p, ""
	a.whichSet(p, text)
	a.opening++
	a.markSetOnDisk(text)
}

// whichSet has the set in file be the one that is open: which one that is, by a
// number, is what the sequencer is told with each run (live.Seq's OfSet). A file
// opened again is the set it was, so that what plays of it goes on as it is
// changed; one whose text is not what was last run of it is another, and so is
// one that has no file, each time.
func (a *App) whichSet(file, text string) {
	if file != "" {
		n, ok := a.whichFile[absOf(file)]
		if ran, has := a.whichRan[n]; ok && (!has || ran == textSum(text)) {
			a.which = n
			return
		}
	}
	a.whichLast++
	a.which = a.whichLast
	if file != "" {
		a.savedAs(file)
	}
}

// runsAs tells the sequencer which set the text it is to be given now is of.
func (a *App) runsAs(text string) {
	if a.whichRan == nil {
		a.whichRan = map[int]string{}
	}
	a.whichRan[a.which] = textSum(text)
	a.seq.OfSet(a.which)
}

// textSum is the same for two texts that are one set (sameSet).
func textSum(text string) string {
	sum := sha256.Sum256([]byte(setText(text)))
	return string(sum[:])
}

// savedAs has file be that of the set that is open, and no other.
func (a *App) savedAs(file string) {
	if a.whichFile == nil {
		a.whichFile = map[string]int{}
	}
	maps.DeleteFunc(a.whichFile, func(_ string, n int) bool { return n == a.which })
	a.whichFile[absOf(file)] = a.which
}

func (a *App) listSets() string {
	var names []string
	for _, file := range chosen.SetsIn(paths.SetsDir()) {
		names = append(names, chosen.SetName(file))
	}
	if len(names) == 0 {
		return "(none saved yet)"
	}
	return strings.Join(names, "  ")
}

// recordingStopped says why a recording ended before it was asked to, and
// the name of the file with what it kept, if it kept any: short enough to
// show whole on an 80-column message row. The Recordings page lists the file.
func (a *App) recordingStopped(err error) string {
	why := "recording stopped: " + withoutPath(err)
	if _, gone := os.Stat(a.recFile); gone != nil {
		return why + "; nothing was recorded"
	}
	return why + "; kept in " + filepath.Base(a.recFile)
}

// withoutPath is what went wrong with a file, in the words of err but for
// the file's path: a long one would push the reason off the end of the
// message row.
func withoutPath(err error) string {
	text := err.Error()
	if pe := (*os.PathError)(nil); errors.As(err, &pe) {
		return strings.Replace(text, pe.Error(), pe.Err.Error(), 1)
	}
	if le := (*os.LinkError)(nil); errors.As(err, &le) {
		return strings.Replace(text, le.Error(), le.Err.Error(), 1)
	}
	return text
}

func (a *App) toggleRecord() {
	if a.eng.Snapshot().Recording {
		d, err := a.eng.StopRecording()
		if err != nil {
			a.say(a.recordingStopped(err), true)
			return
		}
		a.say(fmt.Sprintf("saved %s (%.0fs)", shortPath(a.recFile), d.Seconds()), false)
		return
	}
	if _, err := paths.Ensure(paths.RecordingsDir()); err != nil {
		a.say("cannot make the recordings folder: "+withoutPath(err), true)
		return
	}
	file, err := a.eng.StartNewRecording(filepath.Join(paths.RecordingsDir(), "set-"+time.Now().Format("20060102-150405")+".wav"))
	if err != nil {
		a.say("cannot record: "+withoutPath(err), true)
		return
	}
	a.recFile = file
	a.say("recording → "+shortPath(a.recFile), false)
}

// songPlaying says whether a song is playing, with a note when none is.
func (a *App) songPlaying() bool {
	if a.seq == nil || a.seq.Song().Current == "" {
		a.say(a.w("no song is playing: {//} section NAME 8 bars: {PART}S lines make one, then Alt+j and Alt+J move through it (Alt+g by name, Alt+h holds)"), true)
		return false
	}
	return true
}

// gotoSection sends the song to a section by name (or next, previous).
func (a *App) gotoSection(name string, atBar bool) {
	if !a.songPlaying() {
		return
	}
	if err := a.seq.GotoSection(strings.TrimSpace(name), atBar); err != nil {
		a.say("section "+name+": "+err.Error(), true)
	}
}
