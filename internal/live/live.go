// Package live is the middleman between Glicol and the audio engine. Glicol
// makes the sound itself; this package hands it the code, keeps it in step
// with the engine's transport and tempo, gives its chains to the mixer as
// tracks, and collects errors for the screen.
package live

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/instruments"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/score"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// DefaultBPM is Glicol's own tempo: what a set plays at when it does not
// ask for one in a "// bpm 140" comment.
const DefaultBPM = 120

// Note is something for the screen: an error, a line of the log, or "ran".
type Note struct {
	// "err", "log", "ran" or "info"; "hint": the code does something not
	// as it may seem (glicol.Hints), for the log; "ask": may this set fetch from Host;
	// "again": what run RunID waited for is here (the samples it asked for,
	// the Glicol it asked for), so run the code again
	Kind   string
	Host   string
	Count  int // "ask": how many samples it asks for
	Line   int
	Thread string
	Text   string
	Warn   bool // log: something could not be played, as against plain news; err: the set plays all the same, without it
	First  int  // ran: first and last line of the code
	Last   int
	RunID  int
	When   string // ran: OnBar when the change waits for one, OnOwn when it is the language's to say

	absent string // the sample there is none of, where that is all that is wrong
}

// Absent is the sample there is none of, where that is all that a note says:
// the set plays, silent where it names it. "" for any other note.
func (n Note) Absent() string { return n.absent }

// Changes say when a run reaches music that is already playing.
const (
	OnBar = "bar" // Glicol's own way: at the next bar line, so a new seq is in step with the others
	OnNow = "now" // with the next block, a few milliseconds on

	// OnBeat and OnPass were susynth's; Glicol has no such moments, and
	// they mean OnNow.
	OnBeat = "beat"
	OnPass = "pass"

	// OnOwn is when the set's language takes the change: one that gives its notes itself.
	OnOwn = "own"
)

// Seq gives code to Glicol and its sound to the engine.
type Seq struct {
	Eng *engine.Engine

	inputNoted atomic.Bool // the log has said ~input plays nothing, since it last did

	back runner.Places // where the running code's places were written (WithJS), under mu

	given *given // what the last run gave Glicol (song.go), under mu

	// fetchWaits has a run wait for the samples its code asks for from the
	// web (a render, a check): live, they are fetched beside the playing
	fetchWaits bool
	stood      map[string]bool // samples there were none of, which the engines have silence for (come), under mu
	reading    *reading        // the sounds a run waits for (soundsFor), under mu
	readLast   *reading        // the last that was begun, wanted or not: the next waits for it
	reads      atomic.Int32    // how many times a set's sounds were read beside the playing

	lfos atomic.Pointer[lfoSet] // the controls that move by themselves (lfo.go)

	presetMu  sync.Mutex
	hinted    map[string]bool        // what hint has said (presetMu)
	named     map[string]bool        // the plug-ins the last run named (presetMu)
	presets   map[string]string      // by plug-in: the preset the code last loaded (usePlugs)
	sets      map[string]float64     // by plug-in and control: what the code last set
	serials   map[string]int64       // by plug-in: which one had those (asked)
	plugCode  string                 // the code usePlugs last read
	sfzIDs    map[string]int         // by file: the id its SFZ instrument is loaded under
	sfzSaid   bool                   // it has said that SFZ samples are read as their notes first play
	mixOut    *mixedOut              // the set going out as it is given to Glicol
	voiceSaid map[string]bool        // the voice lines it has said how it sings
	cuts      map[string]slicedState // by chain: the slices it plays
	voiceOwn  map[string]*synth.SFZ  // by chain and words: its voice, with its own turn of the vowels
	lastMoves string                 // the move comments of the code last run
	movesSet  int                    // and the set they are of (OfSet)
	lastCode  string                 // the code last run, as it was given
	song      *songState             // the song playing (song.go); s.mu guards it
	// recordings and fitted samples (takes.go); s.mu guards them
	takes        map[string]*takeState
	fits         map[string]fitState
	made         map[string]*sample // what each sample of the last code prepared is now
	fitN, recN   int
	recFor       map[int]string
	inputLate    time.Duration
	lastUserCode string // the code last run, as given (before a set mixed out joins it)
	lastRunID    int
	lastSet      int  // the set it is of (OfSet)
	quiet        bool // running again for a recording: no "ran" note
	midiMaps     []songmodel.MidiMap
	midiPlays    []string // the chains that play the notes that come in (// midi notes play)
	liveBeats    float64  // how long a note played by hand is held (SetLiveLength)
	linkBPMSet   float64  // the tempo "// link bpm" last gave the session
	mixCode      string   // while a set is mixed in: its code, without the old set's
	mixOld       string   // while a set is mixed in: the code of the one going out
	mixLevel     float64  // in dB, what its section had its chains at (its song is gone)
	mixGate      bool     // that section still has them so, until they have it of themselves
	mixFresh     bool     // MixIn's run is still to come: the old set's chains are renamed in it

	stopped chan struct{} // closed when Start's loop has returned (see Wait)

	// trial is a second Glicol that takes every change first, and plays a
	// moment of it: code that is wrong, or that makes Glicol itself fail,
	// never reaches the one that is heard.
	trialMu sync.Mutex
	trial   *runner.Trial

	// A set in another language than the one playing has that language put
	// in its place (another.go): next is the one being started. runs is
	// held while a set is run, and ticks while the ticks do their work, so
	// that neither is half-way through a set as its language goes; ticks
	// is taken before runs.
	next    *another // s.mu guards these four
	changer bool     // changeOver is at work
	beside  *Seq     // and the language it has started, until that takes its place
	stops   int      // counts Stop
	// the runs that are not waited for (newest.go), under s.mu: the one that waits, whether any is at
	// work, and which was the last to be
	newest  *pendingRun
	working bool
	atWork  int
	runs    sync.Mutex
	// script ends the JavaScript of the set that was last run, or is being tried, where that is
	// still at work: a run after it, or a Stop, does not wait for it. s.mu's
	script   context.CancelFunc
	patience time.Duration
	ticks    sync.Mutex

	// version is the Glicol that plays (glicol.Versions): a set can ask
	// for another (// glicol: 0.13.5), and it is started then. changing is
	// the one being started beside the playing, and changeRun the last run
	// that waits for it.
	version   string
	changing  string
	changeRun int

	// Glicol runs on one core, so a set with more chains than one core
	// can play is shared among several engines (runner.Pool): cores is
	// how many the person allows (0: Engines decides), home where each
	// chain of the playing set is (glicol.Split), and busy how many
	// engines the person was last told play it.
	cores int
	home  map[string]int
	busy  int

	feed *feed

	mu       sync.Mutex
	ready    chan struct{} // closed when Glicol has started, or failed to
	bootErr  error
	cacheDir string
	notes    []Note
	running  bool
	runID    int
	pending  *pendingRun
	set      int // the set the runs asked for from here on are of (OfSet)
	checks   int // counts Check: each is of a set of its own
	changeOn string

	link      Session       // the Link session followed, if any (link.go)
	quantum   float64       // a bar's length in beats
	linkOff   float64       // the session's beat less the engine's: whole bars
	linkShift time.Duration // this program against the session (SetLinkOffset)
	startAt   float64       // when the first run starts, while it waits for the session's bar
}

type pendingRun struct {
	id    int
	set   int // OfSet's
	code  string
	in    language
	stops int // how often it had been stopped as this was asked for (newest)
}

// in is the language of its sets, with the engine that plays them.
func (s *Seq) in() language { return s.feed.lang() }

// New starts Glicol for an engine: it is compiled in the background (a
// second the first time, then kept in cacheDir), and Ready says when it can
// play. Call Start to keep it in step in real time.
func New(eng *engine.Engine, cacheDir string) *Seq {
	return NewWith(eng, cacheDir, nil)
}

// NewWith is New with the sets played by another engine of the language
// than its own (nil: its own), for a test to compare two.
func NewWith(eng *engine.Engine, cacheDir string, plays lang.Engine) *Seq {
	s := newSeq(eng, cacheDir, plays)
	go s.boot()
	return s
}

// NewIn is New for sets in another language than the main one: l is it, as
// a sequencer runs one (chosen.Language's Runner).
func NewIn(l runner.Runner, eng *engine.Engine, cacheDir string) *Seq {
	s := newSeqIn(language{l, l.Reader().Describe().Name}, eng, cacheDir)
	go s.boot()
	return s
}

func newSeq(eng *engine.Engine, cacheDir string, plays lang.Engine) *Seq {
	in := mainLanguage()
	if plays != nil {
		in = language{runner.WithEngine(in.Runner, plays), in.name}
	}
	return newSeqIn(in, eng, cacheDir)
}

func newSeqIn(in language, eng *engine.Engine, cacheDir string) *Seq {
	s := &Seq{Eng: eng, changeOn: OnBar, ready: make(chan struct{}), cacheDir: cacheDir, feed: newFeed(in, DefaultBPM), version: in.Reader().Describe().Version}
	s.cores = startCores
	eng.SetBPM(DefaultBPM)
	eng.SetChains(s.feed)
	eng.SetOwnSound(in.OwnSound())
	return s
}

// newVM starts a Glicol as the one that plays.
func (s *Seq) newVM() (*runner.Trial, error) {
	return runner.StartTrial(s.in().Runner, s.optionsOf(s.Version()))
}

// optionsOf are what a Glicol of that version is started with.
func (s *Seq) optionsOf(version string) lang.Options {
	return lang.Options{Version: version, SampleRate: engine.SampleRate, CacheDir: s.cacheDir}
}

// startCores is the cores a new Seq is allowed (SetCores): 0, but for the
// tests that say how many.
var startCores = 0

// MaxEngines is the most engines a set is shared among.
const MaxEngines = 8

// Engines is how many engines a setting of cores gives: itself, or for 0
// one for each core of this computer up to four.
func Engines(cores int) int {
	if cores <= 0 {
		cores = min(runtime.NumCPU(), 4)
	}
	return min(max(cores, 1), MaxEngines)
}

// SetCores says how many cores Glicol may play a set on (0: as many as
// this computer has, up to four; 1: one, as Glicol itself plays). It is
// used from the next time a set starts from the top.
func (s *Seq) SetCores(n int) {
	s.mu.Lock()
	s.cores = n
	s.mu.Unlock()
}

// Cores is how many engines there are for a set to be shared among, and
// how many of them the playing set uses.
func (s *Seq) Cores() (have, busy int) {
	return s.feed.engines()
}

// newPool starts the engines that are heard.
func (s *Seq) newPool(version string) (*runner.Pool, error) { return s.newPoolIn(s.in(), version) }

func (s *Seq) newPoolIn(in language, version string) (*runner.Pool, error) {
	s.mu.Lock()
	n := Engines(s.cores)
	s.mu.Unlock()
	return runner.Start(in.Engine(), s.optionsOf(version), n)
}

// sizePool has as many engines as the person allows, before a set starts
// from the top: after the setting changed.
func (s *Seq) sizePool() error {
	s.mu.Lock()
	want := Engines(s.cores)
	s.mu.Unlock()
	if have, _ := s.feed.engines(); have == want || have == 0 || s.Running() {
		return nil
	}
	main, err := s.newPool(s.Version())
	if err != nil {
		return err
	}
	main.WaitForBar(s.ChangeOn() == OnBar)
	s.feed.setVM(main)
	return nil
}

// tempoWith is the tempo code will play at: the one it names, unless a
// Link session has the tempo (linked), or else the engine's.
func (s *Seq) tempoWith(code string, linked bool) float64 {
	if bpm, ok := s.in().tempoOf(code); ok && !linked {
		return bpm
	}
	return s.Eng.BPM()
}

// share cuts the code among the engines (glicol.Split), keeping each
// chain that plays where it is. Each engine's part is tried first: should
// Glicol refuse one that it takes with the rest, the set stays whole in
// the first engine.
func (s *Seq) share(id, set int, code string, samples []sample, playing bool) []string {
	have, _ := s.feed.engines()
	s.mu.Lock()
	home := s.home
	if !playing { // from the top: nothing has a place yet
		home = nil
	}
	s.mu.Unlock()
	parts, homes := s.in().Split(code, have, home)
	busy := 0
	for _, p := range parts {
		if p != "" {
			busy++
		}
	}
	if busy > 1 {
		for _, p := range parts {
			if p != "" && s.try(set, p, samples, false) != nil {
				parts, homes = s.in().Split(code, 1, nil)
				parts, busy = append(parts, make([]string, have-1)...), 1
				break
			}
		}
	}
	s.mu.Lock()
	s.home = homes
	told := s.busy
	s.busy = max(s.busy, busy)
	s.mu.Unlock()
	if busy > max(told, 1) {
		s.note(Note{Kind: "log", RunID: id, Text: fmt.Sprintf("this set has more %ss than one core plays easily: %s plays it on %d cores", s.in().Reader().Describe().PartWord, s.in().title(), busy)})
	}
	return parts
}

// Version is the Glicol that plays: glicol.DefaultVersion until a set asks
// for another.
func (s *Seq) Version() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version
}

// useVersion has another Glicol play from here on: the one that is heard
// and the trial one are both started afresh as it, and what was playing
// stops (a set that asks for another Glicol is another set).
func (s *Seq) useVersion(version string) error {
	main, trial, err := s.startVersion(s.in(), version)
	if err == nil {
		s.takeVersion(main, trial, version)
	}
	return err
}

// startVersion starts the engines useVersion puts in place.
func (s *Seq) startVersion(in language, version string) (*runner.Pool, *runner.Trial, error) {
	main, err := s.newPoolIn(in, version)
	if err != nil {
		return nil, nil, fmt.Errorf("%s %s did not start: %w", in.title(), version, err)
	}
	trial, err := runner.StartTrial(in.Runner, s.optionsOf(version))
	if err != nil {
		main.Close()
		return nil, nil, fmt.Errorf("%s %s did not start: %w", in.title(), version, err)
	}
	return main, trial, nil
}

func (s *Seq) takeVersion(main *runner.Pool, trial *runner.Trial, version string) {
	if s.Running() {
		s.halt(false)
	}
	main.WaitForBar(s.ChangeOn() == OnBar)
	s.trialMu.Lock()
	if s.trial != nil {
		s.trial.Close()
	}
	s.trial = trial
	s.trialMu.Unlock()
	s.feed.setVM(main)
	s.mu.Lock()
	s.version = version
	s.mu.Unlock()
}

// versionFor sees that the Glicol the code asks for is the one that plays.
// It reports whether the run goes on now: when another Glicol has to be
// started beside the playing, the run ends here and an "again" note says
// when to run the code again.
func (s *Seq) versionFor(id int, code string) bool {
	want := s.in().VersionOf(code)
	s.mu.Lock()
	if s.changing != "" {
		// one is being started: this run waits for it too
		s.changeRun = id
		s.mu.Unlock()
		return false
	}
	if want == s.version {
		s.mu.Unlock()
		return true
	}
	if !s.fetchWaits {
		s.changing, s.changeRun = want, id
	}
	s.mu.Unlock()
	if s.fetchWaits {
		if err := s.useVersion(want); err != nil {
			s.noteAsIs(Note{Kind: "err", RunID: id, Text: err.Error()})
			return false
		}
		return true
	}
	s.noteAsIs(Note{Kind: "log", RunID: id, Text: "starting " + s.in().title() + " " + want + " for this set (the first time compiles it, which takes a moment)…"})
	in := s.in()
	go func() {
		main, trial, err := s.startVersion(in, want)
		s.runs.Lock()
		s.mu.Lock()
		gone := s.changing != want || s.in().name != in.name // another language has taken its place
		s.mu.Unlock()
		if gone {
			s.runs.Unlock()
			if err == nil {
				main.Close()
				trial.Close()
			}
			return
		}
		if err == nil {
			s.takeVersion(main, trial, want)
		}
		s.runs.Unlock()
		s.mu.Lock()
		run := s.changeRun
		s.changing = ""
		s.mu.Unlock()
		if err != nil {
			s.noteAsIs(Note{Kind: "err", RunID: run, Text: err.Error()})
			return
		}
		s.noteAsIs(Note{Kind: "log", RunID: run, Text: s.in().title() + " " + want + " plays this set"})
		s.noteAsIs(Note{Kind: "again", RunID: run})
	}()
	return false
}

func (s *Seq) boot() {
	defer close(s.ready)
	main, err := s.newPool(s.Version())
	if err == nil {
		err = main.WaitForBar(true)
	}
	var trial *runner.Trial
	if err == nil {
		trial, err = s.newVM()
	}
	if err != nil {
		s.mu.Lock()
		s.bootErr = fmt.Errorf("%s did not start: %w", s.in().title(), err)
		s.mu.Unlock()
		return
	}
	s.trialMu.Lock()
	s.trial = trial
	s.trialMu.Unlock()
	s.feed.setVM(main)
}

// Ready is closed when Glicol has started, or has failed to (see Err).
func (s *Seq) Ready() <-chan struct{} { return s.ready }

// IsReady reports whether Glicol can play.
func (s *Seq) IsReady() bool {
	select {
	case <-s.ready:
		return s.Err() == nil
	default:
		return false
	}
}

// Err is why Glicol did not start, if it did not.
func (s *Seq) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bootErr
}

// Status says in a few words how far starting Glicol has got, or the
// language that is to take its place.
func (s *Seq) Status() string {
	s.mu.Lock()
	next := s.next
	s.mu.Unlock()
	if next != nil {
		return "starting " + next.in.title()
	}
	select {
	case <-s.ready:
		if err := s.Err(); err != nil {
			return err.Error()
		}
		return s.in().title() + " is ready"
	default:
		return "starting " + s.in().title()
	}
}

// Close ends Glicol. Nothing may use the sequencer afterwards.
func (s *Seq) Close() {
	<-s.ready
	s.mu.Lock()
	s.next, s.newest = nil, nil // a language that is being started is let go by what starts it
	s.stops++
	s.mu.Unlock()
	s.endScript()
	s.endBeside()
	s.runs.Lock()
	defer s.runs.Unlock()
	s.Eng.SetChains(nil)
	s.presetMu.Lock()
	s.storeLFOs(&lfoSet{}) // nothing moves a control once this is closed
	s.presetMu.Unlock()
	s.feed.close()
	s.trialMu.Lock()
	if s.trial != nil {
		s.trial.Close()
		s.trial = nil
	}
	s.trialMu.Unlock()
}

// Timing is how well Glicol kept up with the audio.
type Timing struct {
	Blocks   int           // blocks of sound Glicol made
	BlockMax time.Duration // the longest one took
	TakeMax  time.Duration // the longest taking new code in took, on the thread that renders
	Crashes  int           // times Glicol itself failed while playing
}

// TakeTiming returns the timing since the last call, and starts again.
func (s *Seq) TakeTiming() Timing { return s.feed.takeTiming() }

// Start keeps Glicol in step with the engine until ctx ends.
func (s *Seq) Start(ctx context.Context) {
	done := make(chan struct{})
	s.mu.Lock()
	s.stopped = done
	s.mu.Unlock()
	go func() {
		defer close(done)
		t := time.NewTicker(10 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			s.ticks.Lock()
			s.flushPending()
			s.tick()
			s.ticks.Unlock()
		}
	}()
}

func (s *Seq) note(n Note) {
	s.mu.Lock()
	n.Line = lineBack(s.back, n.Line)
	s.mu.Unlock()
	s.noteAsIs(n)
}

// noteAsIs is note for what names a line of the code as it is written.
func (s *Seq) noteAsIs(n Note) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keepNote(n)
}

// keepNote is noteAsIs with mu held.
func (s *Seq) keepNote(n Note) {
	if s.overtaken(n) {
		return
	}
	s.notes = append(s.notes, n)
	if len(s.notes) > 200 {
		s.notes = s.notes[len(s.notes)-200:]
	}
}

// Say adds a message for the person from outside the code that is running.
// It is safe from any goroutine.
func (s *Seq) Say(text string, warn bool) {
	s.note(Note{Kind: "log", Warn: warn, Text: text})
}

// SayAt is Say for what a line of the code did (0: no line of it).
func (s *Seq) SayAt(line int, text string, warn bool) {
	s.note(Note{Kind: "log", Warn: warn, Line: line, Text: text})
}

// Notes returns and clears what happened since the last call.
func (s *Seq) Notes() []Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.notes
	s.notes = nil
	return n
}

// Running reports whether code is playing.
func (s *Seq) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Waiting reports whether a run is queued until Glicol is ready, or the
// language it is in.
func (s *Seq) Waiting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pending != nil || s.next != nil
}

// tick follows the engine: its tempo goes to Glicol, and what the feed
// has to say (a change taken in, a failure) goes to the screen.
func (s *Seq) tick() {
	s.follow()
	s.stepSong()
	if s.lfosWait() {
		s.findLFOs()
	}
	s.takeRecordings()
	s.feed.setBPM(s.Eng.BPM(), s.Eng.Bar())
	if err := s.feed.takeErr(); err != nil {
		s.crashed(err)
	}
	if EffectNotes != nil {
		for _, said := range EffectNotes() {
			s.note(Note{Kind: "log", Warn: true, Text: said})
		}
	}
	if n := s.feed.takeSilenced(); n > 0 {
		s.note(Note{Kind: "log", Warn: true, Text: fmt.Sprintf("%s gave %d samples that were not numbers (a note far out of range does it); they were played as silence", s.in().title(), n)})
	}
	for _, ev := range s.feed.takeSaid() {
		s.note(Note{Kind: "log", Warn: ev.Kind == lang.EventMistake, Line: ev.Line, Text: ev.Text})
	}
	if n := s.Eng.TakeSFZMissed(); n > 0 && !s.sfzSaid {
		s.sfzSaid = true
		text := "each sample is read the first time it is played, so its first playing may be missed"
		s.mu.Lock()
		code := s.lastUserCode
		s.mu.Unlock()
		if slices.ContainsFunc(s.in().songOf(code).Plugs, func(u songmodel.PlugUse) bool { return u.SFZ }) {
			text = "SFZ: each sample is read the first time its note is played, so a note's first playing may be missed"
		}
		s.note(Note{Kind: "log", Text: text})
	}
	if why, n := s.feed.takeSendErr(); n > 0 {
		if n > 1 {
			why += fmt.Sprintf(" (and %d more)", n-1)
		}
		s.note(Note{Kind: "log", Warn: true, Text: "OSC /glicol: " + why})
	}
}

// crashed is Glicol itself failing while it played: the sound stops, and a
// new Glicol is started so the next run can play.
func (s *Seq) crashed(err error) {
	s.note(Note{Kind: "err", Text: s.in().title() + " itself failed and stopped (" + firstLine(err.Error()) + "). Run the code again to start it afresh."})
	s.halt(false)
	if vm, verr := s.newPool(s.Version()); verr == nil {
		vm.WaitForBar(s.ChangeOn() == OnBar)
		s.feed.setVM(vm)
	} else {
		s.mu.Lock()
		s.bootErr = fmt.Errorf("%s did not start again: %w", s.in().title(), verr)
		s.mu.Unlock()
	}
}

func firstLine(s string) string {
	for i, r := range s {
		if r == '\n' {
			return s[:i]
		}
	}
	return s
}

// SetChangeOn says when a run reaches music that is already playing: OnBar
// (Glicol's way) or OnNow. The first run always starts at once.
func (s *Seq) SetChangeOn(when string) {
	if when != OnBar {
		when = OnNow
	}
	s.mu.Lock()
	s.changeOn = when
	s.mu.Unlock()
	s.feed.setWaitBar(when == OnBar)
}

// ChangeOn reports when changes are heard.
func (s *Seq) ChangeOn() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeOn
}

// Run gives Glicol the code. Code Glicol refuses is reported as an "err"
// note and what was playing carries on. If Glicol is still starting, the
// run waits for it. The id it returns comes back on the "ran" note. cursor
// is not used: Glicol always takes the whole code, and changes only the
// chains that differ.
func (s *Seq) Run(code string, cursor int) int { return s.runIn(s.in(), code) }

// OfSet says which set the runs asked for from here on are of, by a number: the
// same for a set that is changed and run again, whose loops then go on where
// they are, and another for another file, which has a copy of its language to
// itself. It is 0 until it is told.
func (s *Seq) OfSet(set int) {
	s.mu.Lock()
	s.set = set
	s.mu.Unlock()
}

func (s *Seq) runIn(in language, code string) int {
	s.mu.Lock()
	s.runID++
	id, set := s.runID, s.set
	s.next, s.newest = nil, nil // this is the set that is to play
	s.mu.Unlock()
	s.endBeside()
	if err := s.Err(); err != nil && in.name == s.in().name {
		s.note(Note{Kind: "err", Text: err.Error()})
		return id
	} else if err == nil && !s.IsReady() {
		s.mu.Lock()
		s.pending = &pendingRun{id: id, set: set, code: code, in: in}
		s.mu.Unlock()
		return id
	}
	s.mu.Lock()
	over := s.song != nil && s.song.over && in.name == s.in().name
	s.mu.Unlock()
	if over { // it only rings on: run now, it begins again
		s.halt(false)
	}
	if !s.inTheBack(in, id, set, code) {
		s.runNow(in, id, set, code)
	}
	return id
}

func (s *Seq) flushPending() {
	select {
	case <-s.ready:
	default:
		return
	}
	s.mu.Lock()
	p := s.pending
	s.pending = nil
	s.mu.Unlock()
	if p != nil {
		s.runNow(p.in, p.id, p.set, p.code)
	}
}

// OSCIn takes an OSC message from outside: its address and its arguments
// as text (osc.Text). The ones at /glicol set numbers in the code as it
// plays:
//
//	/glicol CHAIN NODE PARAM VALUE
//	/glicol/CHAIN/NODE/PARAM VALUE
//	/glicol/CHAIN VALUE              (its first node's first number)
//
// NODE counts the chain's nodes from 0, PARAM the node's numbers from 0,
// and CHAIN may leave out its ~. With `~amp: sig 0.5` in the code,
// /glicol/amp 0.2 turns it down. Any other address is let be.
func (s *Seq) OSCIn(addr string, args []string) error {
	snd, ok, err := glicolMessage(addr, args)
	if err != nil {
		s.note(Note{Kind: "log", Warn: true, Text: "OSC " + err.Error()})
	}
	if !ok || err != nil {
		return err
	}
	s.feed.send(snd)
	return nil
}

// glicolMessage reads an OSC message for Glicol. ok is false for one
// whose address is not /glicol's.
func glicolMessage(addr string, args []string) (send, bool, error) {
	if addr != "/glicol" && !strings.HasPrefix(addr, "/glicol/") {
		return send{}, false, nil
	}
	args = slices.Clone(args)
	for i, a := range args {
		args[i] = strings.TrimSpace(a)
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(addr, "/glicol"), "/"), "/")
	if parts[0] == "" {
		parts = nil
	}
	words := append(parts, args...)
	var s send
	switch len(words) {
	case 2: // chain value
		s.chain = words[0]
	case 4: // chain node param value
		s.chain = words[0]
		var err1, err2 error
		s.node, err1 = strconv.Atoi(words[1])
		s.param, err2 = strconv.Atoi(words[2])
		if err1 != nil || err2 != nil || s.node < 0 || s.param < 0 {
			return send{}, true, fmt.Errorf("%s: the node and the number's place are counted 0, 1, 2…", addr)
		}
	default:
		return send{}, true, fmt.Errorf("%s: Glicol takes a chain and a value (/glicol/amp 0.5), or a chain, node, place and value", addr)
	}
	v, err := strconv.ParseFloat(words[len(words)-1], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return send{}, true, fmt.Errorf("%s: %q is not a number", addr, words[len(words)-1])
	}
	s.value = v
	return s, true, nil
}

// try gives the code, and the samples it names, to the trial Glicol and
// plays a moment of it. set is the set it is of (OfSet). The error is a refusal (Runner.Explain) when Glicol refused
// the code.
func (s *Seq) try(set int, code string, samples []sample, play bool) error {
	s.trialMu.Lock()
	trial := s.trial
	s.trialMu.Unlock()
	if trial == nil {
		return errors.New(s.in().title() + " is not running")
	}
	if runner.GivesNotes(s.in().Runner) { // before the set is given to what plays it, with nobody waiting for the disk there
		synth.LookAtFolder()
	}
	return trial.TryOf(set, code, play, func(has map[string]bool, add runner.AddSample) error {
		for _, sm := range samples {
			if !has[sm.name] {
				if err := add(sm.name, sm.left, sm.right, sm.rate); err != nil {
					return err
				}
				has[sm.name] = true
			}
		}
		return nil
	})
}

// refusal is the note for code Glicol refused, in plain words.
func (in language) refusal(code string, err error) Note {
	n := Note{Kind: "err", Text: err.Error()}
	if line, text, ok := in.Explain(code, err); ok {
		n.Line, n.Text = line, text
	}
	return n
}

// runAgain runs the set that plays again, for a recording that has come: nothing is said of its lines.
func (s *Seq) runAgain() {
	s.runs.Lock()
	defer s.runs.Unlock()
	s.mu.Lock()
	id, set, code := s.lastRunID, s.lastSet, s.lastUserCode // no older than what plays, as runs is held
	s.quiet = true
	s.mu.Unlock()
	s.runHeld(id, set, s.in().scripted(context.Background(), code)) // it has been run before
	s.mu.Lock()
	s.quiet = false
	s.mu.Unlock()
}

// SetPatience says how long a run waits for a set's own JavaScript before it goes on without
// it: what plays plays on, and the set is run when that is done, unless another is run, or the sound
// stopped, before (0: it waits until it is done, as whoever has no screen to draw may).
func (s *Seq) SetPatience(most time.Duration) {
	s.mu.Lock()
	s.patience = most
	s.mu.Unlock()
}

// newScript ends the JavaScript that is at work for a run before, and is what that of the one to come ends with.
func (s *Seq) newScript() context.Context {
	ctx, end := context.WithCancel(context.Background())
	s.mu.Lock()
	was := s.script
	s.script = end
	s.mu.Unlock()
	if was != nil {
		was()
	}
	return ctx
}

// endScript ends the JavaScript that is at work, if any is.
func (s *Seq) endScript() {
	s.mu.Lock()
	was := s.script
	s.script = nil
	s.mu.Unlock()
	if was != nil {
		was()
	}
}

// withScript gives then the set with its JavaScript run: at once where that is done within the time there
// is for it (SetPatience), and else on another thread, when it is. Where another set was run meanwhile, or the
// sound was stopped, it is not called.
func (s *Seq) withScript(in language, id int, code string, then func(x scripted, wanted func() bool)) {
	ctx := s.newScript()
	wanted := func() bool { return ctx.Err() == nil }
	s.mu.Lock()
	patience := s.patience
	s.mu.Unlock()
	if patience <= 0 || !runner.HasPrograms(in.Runner, code) {
		then(in.scripted(ctx, code), wanted)
		return
	}
	done := make(chan scripted, 1)
	go func() { done <- in.scripted(ctx, code) }()
	soon := time.NewTimer(patience)
	defer soon.Stop()
	select {
	case x := <-done:
		then(x, wanted)
	case <-soon.C:
		text := "the set's own JavaScript is at work: the set is run when that is done, and what plays goes on"
		if !runner.ProgramsReady(in.Runner) {
			text = "getting JavaScript ready, which can take half a minute the first time: the set is run when that is done, and what plays goes on"
		}
		s.noteAsIs(Note{Kind: "info", RunID: id, Text: text})
		go func() {
			if x := <-done; wanted() {
				then(x, wanted)
			}
		}()
	}
}

// runHeld runs a set whose JavaScript has been run, with s.runs held.
func (s *Seq) runHeld(id, set int, x scripted) {
	// ##...# JavaScript, as glicol.org runs it, before anything reads the code
	asWritten, code, jsNotes, back, wants := x.asWritten, x.code, x.notes, x.back, x.wants
	s.mu.Lock()
	s.back = back // what is said of this code is said where it was written (note)
	s.mu.Unlock()
	for _, n := range jsNotes {
		n.RunID = id
		s.note(n)
	}
	// samples it asks for from the web (addSampleFiles): asked about, or
	// fetched, before anything plays
	need, fNotes, stop := wanted(wants)
	say := func(ns []Note) {
		for _, n := range ns {
			n.RunID = id
			s.noteAsIs(n)
		}
	}
	say(fNotes)
	if stop {
		return
	}
	if len(need) > 0 {
		if s.fetchWaits {
			ns, ok := fetchAll(need)
			say(ns)
			if !ok {
				return
			}
			// its s() and allSamples() now have them too
			code, _, back, _ = s.in().withJS(asWritten)
			s.mu.Lock()
			s.back = back
			s.mu.Unlock()
		} else {
			// as it plays, the fetching is not waited for here: the code
			// is run again when the samples are in (an "again" note)
			s.note(Note{Kind: "log", RunID: id, Text: fmt.Sprintf("fetching %d sample(s) this set asks for…", len(need))})
			go func() {
				ns, ok := fetchAll(need)
				say(ns)
				if ok {
					s.noteAsIs(Note{Kind: "again", RunID: id})
				}
			}()
			return
		}
	}
	// what it asks for that is not here: it is not played without it
	if lacks := Missing(s.in().Reader(), code); len(lacks) > 0 {
		for _, m := range lacks {
			s.noteAsIs(Note{Kind: "err", RunID: id, Line: m.Line, Text: m.Text})
		}
		return
	}
	if text := Without(s.in().Reader(), code); text != "" && s.firstHint(text) {
		s.noteAsIs(Note{Kind: "log", Warn: true, RunID: id, Text: text})
	}
	// the Glicol it asks for
	if !s.versionFor(id, code) {
		return
	}
	if err := s.sizePool(); err != nil {
		s.noteAsIs(Note{Kind: "err", RunID: id, Text: s.in().title() + " did not start: " + err.Error()})
		return
	}
	// while a set is mixed in, the one going out plays on beside it
	s.mu.Lock()
	s.lastUserCode, s.lastRunID, s.lastSet = code, id, set
	quiet := s.quiet
	mixOld, mixFresh, linked := s.mixOld, false, s.link != nil
	if mixOld != "" {
		s.mixCode = code
		if mixFresh = s.mixFresh; mixFresh { // until a run of it is taken in: one refused leaves the old set as it was
			s.mixOut = nil
		}
	}
	s.mu.Unlock()
	alone := code
	var rename map[string]string // the old set's chains, as they play now
	mixBeat := 0.0               // and the beat they begin on under their new names
	if mixOld != "" {
		if mixFresh { // the first run of the set mixed in: the old set is renamed now
			rename = s.in().OldNames(s.in().heardOf(mixOld))
			mixBeat = s.clearOfBar()
		}
		code = s.withOld(alone, mixOld, mixBeat, linked)
	}
	// recordings and fitted samples, under the names of their versions
	glCode, extra, sNotes := s.prepareSamples(code, true)
	if !onlyAbsent(sNotes) {
		for _, n := range sNotes {
			n.RunID = id
			s.note(n)
		}
		return
	}
	samples, missing, ready := s.soundsFor(id, glCode, extra)
	if !ready {
		return
	}
	missing = withFits(missing, sNotes)
	plays := onlyAbsent(missing) // without those samples: silent where it names them, and each is said
	for _, m := range missing {
		if m.RunID = id; plays {
			m.Kind, m.Warn = "log", true
		}
		s.note(m)
	}
	if !plays {
		return
	}
	s.stoodIn(samples)
	if err := s.try(set, glCode, samples, true); err != nil {
		n := s.in().refusal(glCode, err)
		n.RunID = id
		s.note(n)
		return
	}
	if mixFresh { // it is taken in: the old set's song ends here, and its chains stay as it had them
		level := 0.0
		if by := s.Eng.MuteSilenced(); by > 0 && by != 1 {
			level = 20 * math.Log10(by)
		}
		s.mu.Lock()
		s.mixFresh, s.mixLevel, s.mixGate = false, level, true
		s.mu.Unlock()
	}
	// the set's swing and humanise: Glicol is given its seqs with the
	// notes where they are to be played
	// and, in a song, the key and the tempo of the section playing
	section, key, secBPM := s.sectionNow(code)
	link, _ := s.session()
	s.mu.Lock()
	base, own := s.Eng.BPM(), false
	if st := s.song; st != nil && st.own && st.base > 0 {
		base, own = st.base, true // the tempo in force is a section's: the set's is kept
		if mixFresh {
			base = s.Eng.BPM() // unless that section's song ends here: it is the old set's
		}
	}
	s.mu.Unlock()
	stated, says := s.in().tempoOf(code)
	if says && link == nil {
		base = stated
	}
	bpmNow := base
	if secBPM > 0 && link == nil {
		bpmNow = secBPM
	}
	// its chords, patterns and what follows them, as the section has them
	s.mu.Lock()
	var before runner.Prepared
	if s.given != nil && s.running {
		before = s.given.scored
	}
	s.mu.Unlock()
	// a chain with other voices than it has begins on the next bar, and so
	// does a song new to what plays; the first run begins where the music
	// does (Begun, once that is known)
	num, den := s.in().songOf(code).Num, s.in().songOf(code).Den
	retimed := score.BarBeats(num, den) != s.Eng.Bar()
	s.Eng.SetTime(num, den)
	retimed = retimed && before != nil
	at, nextBar := 0.0, 0.0
	if retimed {
		at = s.clearOfBar()
		before, nextBar = nil, at
	} else if before != nil {
		nextBar = s.clearOfBar()
		at = nextBar
		if before.Section() == section {
			at = before.At()
		}
	}
	if mixFresh && nextBar > 0 && nextBar != mixBeat { // the bar went by while the two were tried: the old set begins on the next
		code = s.withOld(alone, mixOld, nextBar, linked)
		glCode, extra, _ = s.prepareSamples(code, true)
		samples, _ = s.samplesWith(glCode, extra)
	}
	buses := s.feed.liveBuses()
	scored, played, voices := s.in().Prepare(runner.Asked{Set: code, Code: glCode, Section: section, Key: key, BPM: bpmNow, At: at, NextBar: nextBar, Before: before, Buses: buses},
		func(code string) error { return s.try(set, code, samples, true) },
		func(text string, warn bool) { s.note(Note{Kind: "log", Warn: warn, RunID: id, Text: text}) })
	if x.stopped != nil && x.stopped() {
		return
	}
	key = scored.Key()
	if link == nil && (says || secBPM > 0 || own) && bpmNow != s.Eng.BPM() {
		s.Eng.SetBPM(bpmNow)
	}
	s.feed.restartOn(nil) // a section's fresh start asked for with the code before
	s.Eng.SetBPMAt(0, 0)
	if !retimed { // else Glicol begins afresh at the new time (below)
		s.feed.setBPM(s.Eng.BPM(), s.Eng.Bar())
	}
	s.mu.Lock()
	s.given = &given{in: s.in(), code: glCode, scored: scored, samples: samples, back: back, id: id, key: key, voices: voices, buses: buses}
	s.mu.Unlock()
	s.mu.Lock()
	was, waits := s.running, ""
	if was && (s.changeOn == OnBar || mixFresh) { // every chain of a set going out begins anew: in time, on the bar
		waits = OnBar
	}
	s.running = true
	s.mu.Unlock()
	parts := s.share(id, set, played, samples, was)
	s.feed.ofSet(set)
	if !retimed {
		s.feed.setCodeRenaming(s.besideOld(scored), parts, samples, rename, id, back)
	} else { // another time: Glicol begins afresh on a bar line of it
		s.feed.setOrder(scored.Code())
		at := s.Eng.SampleAtBeat(nextBar)
		s.feed.restartOn(&restart{at: at, bpm: s.Eng.BPM(), bar: s.Eng.Bar(), code: s.besideOld(scored), parts: parts, samples: samples, run: id, back: back})
	}
	// ~input with no input connected is silence: say so once, not each run
	if silent := s.in().Reader().Read(code).Input && !s.Eng.HasInput(); !silent {
		s.inputNoted.Store(false)
	} else if !s.inputNoted.Swap(true) {
		s.note(Note{Kind: "log", Warn: true, RunID: id, Text: "~input plays the audio input, which is off, so it is silent: turn on Audio input in Settings"})
	}
	if before != nil && (mixFresh || scored.Fresh(before)) {
		s.feed.atBar()
	}
	s.usePlugs(code)
	s.useControl(code)
	if !was {
		s.start()
		if s.StartsIn() > 0 {
			waits = OnBar
		}
	}
	// the moves written into the code play from where it starts: when it
	// first starts, or when they are new
	moves := s.in().songOf(code).MovesText()
	s.mu.Lock()
	other := was && set != s.movesSet // its moves are its own, though they read as those of the set before
	newMoves := !was || other || moves != s.lastMoves
	s.lastMoves, s.lastCode, s.movesSet = moves, code, set
	s.mu.Unlock()
	// the song of sections, if the code is one, from where it starts
	songAt := s.Eng.Now()
	switch {
	case !was && s.StartsIn() > 0:
		songAt += s.StartsIn().Seconds()
	case was && waits == OnBar:
		songAt = s.Eng.NextBar(startAhead)
	case was:
		songAt += startAhead
	}
	startBeat := s.Eng.BeatAt(int64(math.Round(songAt * engine.SampleRate)))
	s.useSong(code, startBeat, base, secBPM > 0 && link == nil)
	if before == nil && !retimed { // Glicol's seqs began with the first bar: the beat that is
		// the language is asked with s.mu free: what waits for it (the
		// editor's screen, the ticks) does not wait for a module
		plays := func() bool { return s.given != nil && s.given.scored == scored } // s.mu is held
		s.mu.Lock()
		still := plays()
		s.mu.Unlock()
		if still {
			begun := scored.Begun(math.Ceil(startBeat/s.Eng.Bar()-0.05) * s.Eng.Bar())
			s.mu.Lock()
			if plays() {
				s.given.scored = begun
			}
			s.mu.Unlock()
		}
	}
	// recordings asked for start on the bar
	s.startTakes(math.Ceil(startBeat/s.Eng.Bar()-0.05) * s.Eng.Bar())
	if newMoves {
		at := s.Eng.Now() + startAhead
		switch {
		case !was && s.StartsIn() > 0:
			at = s.Eng.Now() + s.StartsIn().Seconds()
		case !was:
			at = s.Eng.Now()
		case waits == OnBar:
			at = s.Eng.NextBar(startAhead)
		}
		s.Eng.DropMoves(int64(math.Round(at * engine.SampleRate))) // those of the code before, or of the set before
		if other {                                                 // what they did goes with that set: the chains this one has too, but for one mixed in, whose chains are new
			var both []string
			if !mixFresh {
				for _, part := range s.in().heardOf(code) {
					both = append(both, s.in().trackName(part))
				}
			}
			s.Eng.Schedule(engine.Hit{At: int64(math.Round(at * engine.SampleRate)), EndMoves: &engine.EndMoves{Tracks: both}})
		}
		s.playMoves(code, at)
	}
	last := 1
	for _, r := range s.ownCode(code) {
		if r == '\n' {
			last++
		}
	}
	if !quiet {
		if was && runner.GivesNotes(s.in().Runner) {
			if waits = OnOwn; other { // it begins, and changes nothing
				waits = ""
			}
		}
		s.note(Note{Kind: "ran", First: 1, Last: lineBack(back, last), RunID: id, When: waits})
	}
}

// withOld is code, a set mixed in, with the one going out (old) beside it.
func (s *Seq) withOld(code, old string, at float64, linked bool) string {
	bpm := s.tempoWith(old, linked)
	return s.in().WithOld(code, s.mixedOut(old, bpm, at).code, bpm)
}

// mixedOut is the set going out (old) as it is given to Glicol beside the
// one mixed in: in the section and the key it is in, with its chords and
// patterns as notes and its own swing at bpm. Its chains have new names,
// and so begin anew on the beat at, from where they are then. Until another
// set goes out it stays as it was made. The language is asked for it, so
// s.mu is not held.
func (s *Seq) mixedOut(old string, bpm, at float64) *mixedOut {
	s.mu.Lock()
	had, g := s.mixOut, s.given
	s.mu.Unlock()
	if had != nil && had.of == old && (at == 0 || had.at == at) {
		return had
	}
	section, key, from := "", 0, at
	if g != nil { // what plays now, which is old, may be beside one that went out before it
		s.mu.Lock()
		section, key, from = g.scored.Section(), g.key, g.scored.At()
		s.mu.Unlock()
	}
	none := s.in().Rescore("", "", 0, bpm, at, nil, at) // no chain of it goes on: each begins on at
	scored := s.in().Rescore(old, section, key, bpm, from, none, at)
	out := &mixedOut{of: old, at: at, code: s.in().Variant(old, scored, key, bpm, nil, 0), scored: scored}
	s.mu.Lock()
	s.mixOut = out
	s.mu.Unlock()
	return out
}

type mixedOut struct {
	of     string
	at     float64 // the beat its chains begin on
	code   string
	scored runner.Prepared
}

// besideOld is p, code with a set going out in it, with what that set says
// of each of its notes (how loud, how long, the word sung, the slide). p
// has the notes themselves; the lines that said the rest were done with as
// they were written.
func (s *Seq) besideOld(p runner.Prepared) runner.Prepared {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mixOld == "" || s.mixOut == nil {
		return p
	}
	return &withSteps{p, s.mixOut.scored, s.in()}
}

// withSteps is a set that plays beside one going out, old.
type withSteps struct {
	runner.Prepared
	old runner.Prepared
	in  language
}

func (p *withSteps) Steps(bpm float64) map[string]lang.Steps {
	out, old := p.Prepared.Steps(bpm), p.old.Steps(bpm)
	for was, now := range p.in.OldNames(slices.Collect(maps.Keys(old))) {
		is, plays := out[now]
		if !plays {
			continue
		}
		st := old[was]
		st.Name, st.Fresh = is.Name, is.Fresh
		st.Steps = slices.Clone(st.Steps)
		for i := range st.Steps {
			st.Steps[i].Span = is.Name // it is not where it was written
		}
		out[now] = st
	}
	return out
}

// clearOfBar is the beat of the next bar line, once it is not so near that
// Glicol might be given code on either side of it.
func (s *Seq) clearOfBar() float64 {
	const near = 0.08 // seconds
	for range 4 {
		beat := s.Eng.BeatAt(s.Eng.Rendered())
		bar := math.Ceil(beat/s.Eng.Bar()+1e-6) * s.Eng.Bar()
		left := (bar - beat) * 60 / s.Eng.BPM()
		if left > near {
			return bar
		}
		time.Sleep(time.Duration((left + 0.01) * float64(time.Second)))
	}
	return math.Ceil(s.Eng.BeatAt(s.Eng.Rendered())/s.Eng.Bar()+1e-6) * s.Eng.Bar()
}

// startAhead is how far ahead of the audio a first run waiting for a Link
// session's bar line may start: the code must reach Glicol before then.
const startAhead = 0.15

// start begins the music. Glicol's clock starts on the sample the engine's
// first bar does; with a Link session followed, that is the session's next
// bar line.
func (s *Seq) start() {
	s.mu.Lock()
	s.startAt = 0
	s.mu.Unlock()
	if s.Linked() {
		if !s.Eng.Playing() {
			s.Eng.PlayThen(nil)
		}
		if at, ok := s.linkStart(s.Eng.Now() + startAhead); ok {
			s.feed.startOn(int64(math.Round(at * engine.SampleRate)))
			return
		}
	} else if !s.Eng.Playing() {
		// the transport and Glicol start together, before another sample
		s.Eng.PlayThen(s.feed.start)
		return
	}
	s.Eng.SetDownbeat(s.Eng.Now())
	s.feed.start()
}

// Stop ends the music and silences the engine. Glicol forgets the code and
// its clock: the next run starts from the top. A language that is being
// started to take its place is not waited for any more.
func (s *Seq) Stop(hush bool) {
	s.mu.Lock()
	s.next, s.newest = nil, nil
	s.stops++
	s.mu.Unlock()
	s.endScript()
	s.endBeside()
	s.halt(hush)
}

// halt is Stop as what plays ends of itself, or for another to play.
func (s *Seq) halt(hush bool) {
	s.mu.Lock()
	s.running = false
	s.pending = nil
	s.startAt = 0
	s.home, s.busy = nil, 0
	s.reading = nil // sounds read for a run that does not come are not kept
	s.mu.Unlock()
	s.presetMu.Lock()
	s.voiceOwn = nil // the next playing starts from the first vowel
	s.presetMu.Unlock()
	s.feed.stop()
	s.Eng.MuteNewTracks(false)
	s.mu.Lock()
	s.mixOld, s.mixCode = "", ""
	s.mu.Unlock()
	s.Eng.SetBuses(nil) // running the set makes them again
	s.mu.Lock()
	back := 0.0
	if st := s.song; st != nil && st.own && s.link == nil {
		back = st.base // a section's own tempo was in force: the set's is the tempo again
	}
	s.song, s.given = nil, nil
	s.mu.Unlock()
	s.feed.restartOn(nil)
	s.Eng.SetBPMAt(0, 0)
	if back > 0 {
		s.Eng.SetBPM(back)
	}
	s.Eng.SilenceFrom(0, nil)
	if hush {
		s.Eng.Hush()
	} else {
		s.Eng.Stop()
	}
}

// StopOne silences one chain. Glicol goes on making it, so the others keep
// their place; taking the chain out of the code and running again ends it.
func (s *Seq) StopOne(name string) error {
	if !s.Eng.SilenceTrack(name) {
		return fmt.Errorf("no chain called %s is playing", name)
	}
	return nil
}

// Check reports what Glicol would refuse, without playing anything.
func (s *Seq) Check(code string) []Note {
	notes, _ := s.checked(code, true)
	return notes
}

// would says whether the set would be run, and where it would not, why.
func (s *Seq) would(code string) ([]Note, bool) { return s.checked(code, false) }

// checked is both: all has it look on, once the set is taken, for what is
// said of a set that plays.
func (s *Seq) checked(code string, all bool) (notes []Note, taken bool) {
	<-s.ready
	if err := s.Err(); err != nil {
		return []Note{{Kind: "err", Text: err.Error()}}, false
	}
	s.mu.Lock()
	s.checks++
	set := -s.checks // it may be any set: it is one of its own
	s.mu.Unlock()
	asWritten := code
	until := context.Background()
	if !all { // whoever asks may have no use for it any more (endBeside)
		until = s.newScript()
	}
	x := s.in().scripted(until, code)
	code, out, back, wants := x.code, x.notes, x.back, x.wants
	// the samples it asks for from the web are fetched first, if they may be
	need, first, stop := wanted(wants)
	if !stop && len(need) > 0 {
		ns, ok := fetchAll(need)
		first, stop = append(first, ns...), !ok
		code, out, back, _ = s.in().withJS(asWritten)
	}
	if stop {
		return append(out, first...), false
	}
	defer func() {
		// what is said from here on names lines of the code the JavaScript
		// gave; what was said of the fetching names them as written
		for i := range notes {
			notes[i].Line = lineBack(back, notes[i].Line)
		}
		notes = append(first, notes...)
	}()
	// what it asks for that is not here: it would not be played (run
	// refuses it), and that is all that is said of it
	if lacks := Missing(s.in().Reader(), code); len(lacks) > 0 {
		for _, m := range lacks {
			out = append(out, Note{Kind: "err", Line: m.Line, Text: m.Text})
		}
		return out, false
	}
	if text := Without(s.in().Reader(), code); text != "" {
		out = append(out, Note{Kind: "log", Warn: true, Text: text})
	}
	if want := s.in().VersionOf(code); want != s.Version() {
		if err := s.useVersion(want); err != nil {
			return append(out, Note{Kind: "err", Text: err.Error()}), false
		}
	}
	glCode, extra, sNotes := s.prepareSamples(code, false)
	if !onlyAbsent(sNotes) {
		return append(out, sNotes...), false
	}
	samples, missing := s.samplesWith(glCode, extra)
	missing = withFits(missing, sNotes)
	out = append(out, missing...)
	if !onlyAbsent(missing) {
		return out, false
	}
	s.triedSaid() // of what was tried before
	if err := s.try(set, glCode, samples, true); err != nil {
		no := s.in().refusal(glCode, err)
		if all && no.Line > 0 && !strings.HasSuffix(no.Text, " more)") { // a language may say one as it is run, and all as it reads
			more := 0
			for _, m := range s.in().Reader().Read(code).Mistakes {
				if !m.Warning && m.Line != no.Line {
					more++
				}
			}
			if more > 0 {
				no.Text += fmt.Sprintf(" (and %d more)", more)
			}
		}
		return append(out, no), false
	}
	if !all {
		return out, true
	}
	warned := s.triedSaid()
	for _, u := range slices.Clone(s.in().songOf(code).Plugs) {
		if u.Slices != nil {
			if _, _, err := s.sliced(u.Slices.Of); err != nil {
				out = append(out, Note{Kind: "err", Line: u.Line, Text: err.Error()})
			}
		}
	}
	for _, m := range s.in().mistakesOf(code) {
		n := Note{Kind: "err", Line: m.Line, Text: m.Text, Warn: m.Warning}
		if m.Warning && m.Absent {
			n.Kind = "log"
		}
		out = append(out, n)
	}
	for _, n := range warned {
		if !slices.ContainsFunc(out, func(had Note) bool { return had.Line == n.Line && had.Text == n.Text }) {
			out = append(out, n)
		}
	}
	return out, true
}

// triedSaid is what the language said, with its line, of the set that was tried
// last: a sample there is no sound of, say, which only the set as it is run is told.
func (s *Seq) triedSaid() (notes []Note) {
	s.trialMu.Lock()
	trial := s.trial
	s.trialMu.Unlock()
	for _, ev := range trial.Said() {
		if ev.Kind == lang.EventMistake && ev.Line > 0 {
			n := Note{Kind: "err", Line: ev.Line, Text: ev.Text, Warn: true}
			if ev.Absent {
				n.Kind = "log" // the set passes
			}
			notes = append(notes, n)
		}
	}
	return notes
}

// hint says in the log what the code does that may not be what it seems
// (glicol.Hints), each once: the same code run again says nothing more.
// One about a plug-in this computer does not have is not said: that is
// said already, and Glicol's sound is all there is.
func (s *Seq) hint(code string, host plugin.Host) {
	var found []plugin.Info
	if f, ok := host.(interface{ Found() []plugin.Info }); ok {
		found = f.Found()
	}
	missing := func(text string) bool {
		name, _, ok := strings.Cut(text, ": ")
		_, plug, plays := strings.Cut(name, " plays ")
		if !ok || !plays {
			return false
		}
		for _, i := range found {
			if strings.EqualFold(i.Name, plug) {
				return false
			}
		}
		return true
	}
	for _, h := range s.in().hintsOf(code) {
		if missing(h.Text) {
			continue
		}
		if s.firstHint(h.Text) {
			s.note(Note{Kind: "hint", Line: h.Line, Text: h.Text})
		}
	}
}

// firstHint reports whether text has not been said yet, and has it be said.
func (s *Seq) firstHint(text string) bool {
	s.presetMu.Lock()
	defer s.presetMu.Unlock()
	if s.hinted[text] {
		return false
	}
	if s.hinted == nil {
		s.hinted = map[string]bool{}
	}
	s.hinted[text] = true
	return true
}

// Render plays code through the engine without a sound device: seconds of
// it, written a block at a time. The notes are what Glicol refused.
// cacheDir keeps the compiled engine between renders ("": none).
func Render(eng *engine.Engine, cacheDir, code string, seconds float64, write func([]float32) error) ([]Note, error) {
	return RenderNotes(eng, cacheDir, code, seconds, write, nil)
}

// RenderIn is Render for a set in the language l.
func RenderIn(l runner.Runner, eng *engine.Engine, cacheDir, code string, seconds float64, write func([]float32) error) ([]Note, error) {
	return renderNotes(NewIn(l, eng, cacheDir), code, seconds, write, nil)
}

// RenderAt is RenderIn at the tempo bpm, where the set names none.
func RenderAt(l runner.Runner, eng *engine.Engine, cacheDir string, bpm float64, code string, seconds float64, write func([]float32) error) ([]Note, error) {
	s := NewIn(l, eng, cacheDir)
	eng.SetBPM(bpm)
	return renderNotes(s, code, seconds, write, nil)
}

// Base is the tempo a set is played at that names none: the one there is, or
// where a section that has a tempo of its own plays, the one it goes back to.
func (s *Seq) Base() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.song; st != nil && st.own && st.base > 0 {
		return st.base
	}
	return s.Eng.BPM()
}

// Collect renders code offline for seconds, with no sound kept, and
// returns every note its chains played, in the order they started, and the
// heard chains in the order the code has them. In a song, a chain's notes
// in the sections that leave it out are not among them. Notes are what
// Glicol refused, as Render gives them.
func Collect(eng *engine.Engine, cacheDir, code string, seconds float64) ([]engine.Played, []string, []Note, error) {
	return CollectIn(chosen.Runner(), eng, cacheDir, code, seconds)
}

// CollectIn is Collect for a set in the language l.
func CollectIn(l runner.Runner, eng *engine.Engine, cacheDir, code string, seconds float64) ([]engine.Played, []string, []Note, error) {
	return CollectAt(l, eng, cacheDir, DefaultBPM, code, seconds)
}

// CollectAt is CollectIn at the tempo bpm, where the set names none.
func CollectAt(l runner.Runner, eng *engine.Engine, cacheDir string, bpm float64, code string, seconds float64) ([]engine.Played, []string, []Note, error) {
	var played []engine.Played
	s := NewIn(l, eng, cacheDir)
	eng.SetBPM(bpm)
	heard := s.in().heardIn(code, bpm)
	notes, err := renderNotes(s, code, seconds, func([]float32) error { return nil }, Before(seconds, func(at int64, ns []engine.ChainNote) {
		for _, n := range ns {
			if !heard(n.Chain, at+int64(n.Frame)) {
				continue
			}
			played = append(played, engine.Played{Chain: n.Chain, At: at + int64(n.Frame), Note: n.Note, Voice: n.Voice, Length: n.Length, Level: n.Level, Drum: n.Drum})
		}
	}))
	return played, s.in().heardOf(code), notes, err
}

// heardIn says whether the song of code has a chain play on a sample of
// it, played once from the start: true for a set with no sections.
func (l language) heardIn(code string, base float64) func(chain string, at int64) bool {
	song := l.songIn(code)
	bpm, ok := l.tempoOf(code)
	if !ok {
		bpm = base
	}
	type stretch struct {
		end    float64
		silent map[string]bool
	}
	var in []stretch
	end := 0.0
	for i, sec := range song.Sections {
		t := sec.Tempo
		if t == 0 {
			t = bpm
		}
		end += float64(sec.Bars) * song.BarBeats() * 60 / t * engine.SampleRate
		in = append(in, stretch{end, song.Silenced(i, l.heardOf(code))})
	}
	return func(chain string, at int64) bool {
		if len(in) == 0 {
			return true
		}
		x := float64(at) + engine.OnTheLine // a note on the bar line is the new section's
		if song.Repeat {
			x = math.Mod(x, end)
		}
		for _, s := range in {
			if x < s.end {
				return !s.silent[chain]
			}
		}
		return false // the song is over
	}
}

// RenderNotes is Render that also gives record every note the chains
// play, block by block: the sample its block starts on (on the engine's
// clock) and the notes, each with its frame in the block. They are all that
// Glicol played, those too that nothing else is given (feed.oldNotes).
func RenderNotes(eng *engine.Engine, cacheDir, code string, seconds float64, write func([]float32) error, record func(int64, []engine.ChainNote)) ([]Note, error) {
	return RenderNotesIn(chosen.Runner(), eng, cacheDir, code, seconds, write, record)
}

// RenderNotesIn is RenderNotes for a set in the language l.
func RenderNotesIn(l runner.Runner, eng *engine.Engine, cacheDir, code string, seconds float64, write func([]float32) error, record func(int64, []engine.ChainNote)) ([]Note, error) {
	return renderNotes(NewIn(l, eng, cacheDir), code, seconds, write, record)
}

// RenderNotesWith is RenderNotes with the set played by another engine
// of the language than its own (NewWith).
func RenderNotesWith(plays lang.Engine, eng *engine.Engine, cacheDir, code string, seconds float64, write func([]float32) error, record func(int64, []engine.ChainNote)) ([]Note, error) {
	return renderNotes(NewWith(eng, cacheDir, plays), code, seconds, write, record)
}

// Before is record (RenderNotes') for the notes that begin before so many seconds, and not one on
// their end: a set is made a little further than it is asked for, for the limiter to look ahead, and
// a note that begins as the time is over is the next bar's.
func Before(seconds float64, record func(int64, []engine.ChainNote)) func(int64, []engine.ChainNote) {
	end := int64(math.Round(seconds * engine.SampleRate))
	return func(at int64, ns []engine.ChainNote) {
		over := func(n engine.ChainNote) bool { return at+int64(n.Frame)+engine.OnTheLine >= end }
		if slices.ContainsFunc(ns, over) {
			if ns = slices.DeleteFunc(slices.Clone(ns), over); len(ns) == 0 {
				return
			}
		}
		record(at, ns)
	}
}

func renderNotes(s *Seq, code string, seconds float64, write func([]float32) error, record func(int64, []engine.ChainNote)) ([]Note, error) {
	eng := s.Eng
	defer s.Close()
	s.fetchWaits = true
	s.feed.record, s.feed.whole = record, true
	eng.SetSFZWait(true) // a render waits for an SFZ instrument's samples
	defer eng.SetSFZWait(false)
	<-s.ready
	if err := s.Err(); err != nil {
		return nil, err
	}
	s.feed.forAFile()
	s.Run(code, 0)
	notes := s.Notes()
	if slices.ContainsFunc(notes, func(n Note) bool { return n.Kind == "err" || n.Kind == "ask" }) {
		return notes, nil
	}
	err := eng.RenderOffline(seconds, func(float64) error {
		s.stepSong() // a song's sections, as they come
		if s.lfosWait() {
			s.findLFOs()
		}
		s.takeRecordings() // a bounce that is whole plays from here
		if err := s.feed.takeErr(); err != nil {
			return fmt.Errorf("%s itself failed: %s", s.in().title(), firstLine(err.Error()))
		}
		return nil
	}, write)
	if err == nil { // it failed in the very last of it
		if ferr := s.feed.takeErr(); ferr != nil {
			err = fmt.Errorf("%s itself failed: %s", s.in().title(), firstLine(ferr.Error()))
		}
	}
	if n := s.feed.takeSilenced(); n > 0 {
		notes = append(notes, Note{Kind: "log", Warn: true, Text: fmt.Sprintf("%s gave %d samples that were not numbers; they were played as silence", s.in().title(), n)})
	}
	return append(notes, saidOnce(s.feed.takeSaid())...), err
}

// mostSaid is how many of the things a set said as it was rendered are told.
const mostSaid = 40

// saidOnce is what a set said as it was rendered, and what went wrong in it,
// each once: a set says the same at every turn, and nobody was there to read
// it as it came. What went wrong is all told before the rest is left out.
func saidOnce(said []lang.Event) (notes []Note) {
	had := map[Note]bool{}
	left := 0
	for _, wrong := range []bool{true, false} {
		for _, ev := range said {
			n := Note{Kind: "log", Warn: ev.Kind == lang.EventMistake, Line: ev.Line, Text: ev.Text}
			if n.Warn != wrong || had[n] {
				continue
			}
			had[n] = true
			if len(notes) == mostSaid {
				left++
				continue
			}
			notes = append(notes, n)
		}
	}
	if left > 0 {
		notes = append(notes, Note{Kind: "log", Text: fmt.Sprintf("(and %d more things the set said)", left)})
	}
	return notes
}

// tryAgain has the host look afresh for the plug-ins and effects that a
// line names again, after a run that did not name them, where they failed:
// one may be here now, and if not it is said again.
func (s *Seq) tryAgain(uses []songmodel.PlugUse, host plugin.Host) {
	named := map[string]bool{}
	for _, u := range uses {
		if !u.SFZ && !u.Builtin {
			named[strings.ToLower(u.Name)] = true
		}
	}
	s.presetMu.Lock()
	before := s.named
	s.named = named
	s.presetMu.Unlock()
	r, ok := host.(interface{ Restart(name string) })
	if !ok {
		return
	}
	for name := range named {
		if !before[name] && host.Status(name) == plugin.Failed {
			r.Restart(name) // nothing, for one not asked for yet
		}
	}
}

// asked says that plug-in name has just been asked for. Where that is not
// the one the code gave a preset and controls to, since that was let go or
// started afresh, this one is to have them too.
func (s *Seq) asked(name string, host plugin.Host) {
	h, ok := host.(interface{ Serial(name string) int64 })
	if !ok {
		return
	}
	now, k := h.Serial(name), strings.ToLower(name)
	s.presetMu.Lock()
	defer s.presetMu.Unlock()
	if s.serials[k] == now {
		return
	}
	if s.serials == nil {
		s.serials = map[string]int64{}
	}
	s.serials[k] = now
	maps.DeleteFunc(s.presets, func(n, _ string) bool { return strings.EqualFold(n, name) })
	maps.DeleteFunc(s.sets, func(c string, _ float64) bool { return strings.HasPrefix(c, k+"\x00") })
}

// letPlugsGo tells the host which plug-ins the code names, so that it can
// let the others go in time.
func (s *Seq) letPlugsGo(code string, host plugin.Host) {
	h, ok := host.(interface{ Use(names []string) })
	if !ok {
		return
	}
	var names []string
	for _, u := range s.in().songOf(code).Plugs {
		if !u.SFZ && !u.Builtin {
			names = append(names, u.Name)
		}
	}
	for _, b := range s.in().songOf(code).Buses {
		if b.Plugin != "" {
			names = append(names, b.Plugin)
		}
	}
	h.Use(names)
}

// ownTone is the tone a part of a language that gives notes plays, where
// its set names no instrument for it: the words after "tone" in a plays line.
const ownTone = "triangle decay 900"

// everyKey are the MIDI notes, for the tone to be made ready at all of them.
var everyKey = func() (keys []int) {
	for k := range 128 {
		keys = append(keys, k)
	}
	return keys
}()

// usePlugs gives the engine the plug-ins the code's comments name
// (glicol.Plugs), and starts loading them. A comment that names a chain
// the code does not have is said only when its plug-in is installed: a
// comment that only happens to read "x plays y" is not one.
func (s *Seq) usePlugs(code string) {
	s.presetMu.Lock()
	s.plugCode = code
	s.presetMu.Unlock()
	uses := slices.Clone(s.in().songOf(code).Plugs)
	s.dropSlices(uses)
	host := s.Eng.Plugins()
	s.tryAgain(uses, host)
	defer s.letPlugsGo(code, host)
	defer s.setLFOs(code, host)     // after the controls are set: an lfo swings about what a set line gives
	defer s.setControls(code, host) // once the plug-ins are asked for
	own := s.ownCode(code)          // what is wrong with a set being mixed out was said as it was run
	said := map[int]bool{}
	for _, m := range s.in().mistakesOf(own) {
		said[m.Line] = true
		s.note(Note{Kind: "log", Warn: true, Line: m.Line, Text: m.Text})
	}
	for _, m := range Doubts(s.in().Reader(), own) {
		if !said[m.Line] { // the language has said what is wrong with it
			s.note(Note{Kind: "log", Warn: true, Line: m.Line, Text: m.Text})
		}
	}
	s.hint(own, host)
	s.Eng.SetTrims(s.trimsOf(code))
	s.mu.Lock()
	gone := s.mixGate
	s.mixGate = false
	s.mu.Unlock()
	if gone { // the song mixed out: its chains have its section's level and silence themselves now
		s.Eng.SilenceFrom(0, nil)
	}
	repeats := s.in().songOf(code).Repeats()
	s.useBuses(code, host)
	ducks, sends := slices.Clone(s.in().songOf(code).Ducks), slices.Clone(s.in().songOf(code).Sends)
	notes := s.in().Reader().Describe().Kind == lang.Notes // it gives notes, and the program's voices sound them
	if len(uses) == 0 && len(ducks) == 0 && len(sends) == 0 && !notes {
		s.Eng.SetChainPlugs(nil)
		return
	}
	heard := s.in().heardSetOf(code)
	installed := map[string]bool{}
	if f, ok := host.(interface{ Found() []plugin.Info }); ok {
		for _, i := range f.Found() {
			installed[strings.ToLower(i.Name)] = true
		}
	}
	m := map[string]engine.ChainPlug{}
	files := sfzFiles{seq: s}
	// sing now the notes the seqs of the voices name, so their first playing is
	// heard. The language is asked which they are, a chain at a time, and
	// neither the keys nor the set wait for it
	var warm []func()
	defer func() {
		for _, sing := range warm {
			go sing()
		}
	}()
	for _, u := range uses {
		if _, rep := repeats[songmodel.RepeatKey{Line: u.Line, Name: u.Part}]; rep {
			continue // the plug-in is another line's: said with the mistakes
		}
		if !heard[u.Part] {
			if installed[strings.ToLower(u.Name)] || u.SFZ {
				why := "the code has no chain called " + u.Part
				if strings.HasPrefix(u.Part, "~") {
					why = u.Part + " is not heard by itself: name a chain without ~"
				}
				s.note(Note{Kind: "log", Warn: true, Line: u.Line, Text: u.Name + ": " + why})
			}
			continue
		}
		if u.Builtin {
			if u.Bad == "" && !u.Off && slices.Contains(engine.EffectNames(), u.Name) { // one not here: Without says so
				cp := m[s.in().trackName(u.Part)]
				cp.FX = append(cp.FX, engine.ChainFX{FX: u.Name, Opts: u.Opts, Key: s.in().trackName(u.Key), Line: u.Line})
				m[s.in().trackName(u.Part)] = cp
			}
			continue
		}
		if u.SFZ {
			name := u.Name
			if u.Voice {
				if words := s.in().Sings(code, u.Part); len(words) > 0 {
					name = synth.VoiceWords(name, words)
				}
			}
			var z *synth.SFZ
			var err error
			if u.Slices != nil {
				z, err = s.slices(u)
			} else {
				z, err = files.load(name)
			}
			if u.Voice && err == nil {
				z = s.ownVoice(u.Part, name, z)
			}
			if err != nil {
				s.note(Note{Kind: "log", Warn: true, Line: u.Line, Text: err.Error() + "; " + s.in().title() + "'s own sound plays"})
				continue
			}
			if u.Voice || u.Tone {
				warm = append(warm, func() { z.Warm(s.in().Pitches(code, u.Part)) })
			}
			cp := m[s.in().trackName(u.Part)]
			cp.SFZ, cp.Instrument = z, ""
			m[s.in().trackName(u.Part)] = cp
			continue
		}
		if host == nil {
			s.note(Note{Kind: "log", Warn: true, Line: u.Line, Text: u.Name + ": plug-ins cannot run here (Settings › Plug-ins says why), so " + s.in().title() + "'s own sound plays"})
			continue
		}
		cp := m[s.in().trackName(u.Part)]
		if u.Effect {
			if fx, ok := host.(plugin.FXHost); ok {
				fx.WantFX(u.Name) // loaded even when bypassed, to come back at once
				s.asked(u.Name, host)
			}
			if u.Off {
				continue
			}
			cp.Effects = append(cp.Effects, u.Name)
			cp.FX = append(cp.FX, engine.ChainFX{Plugin: u.Name, Key: s.in().trackName(u.Key), Line: u.Line})
		} else {
			host.Want(u.Name)
			s.asked(u.Name, host)
			cp.Instrument, cp.SFZ = u.Name, nil
		}
		// a preset loads when the code first asks for it, or another:
		// running the code again keeps what was changed by hand since
		s.presetMu.Lock()
		if u.Preset != "" && s.presets[u.Name] != u.Preset {
			host.Preset(u.Name, paths.Expand(u.Preset))
			if s.presets == nil {
				s.presets = map[string]string{}
			}
			s.presets[u.Name] = u.Preset
		}
		s.presetMu.Unlock()
		m[s.in().trackName(u.Part)] = cp
	}
	if notes {
		// a part the set gives no instrument plays the tone, where the
		// language brings no voices of its own, and every part plays the
		// samples its notes name as drums, but for those that are sounded
		own := runner.HasVoices(s.in().Runner)
		for part := range heard {
			cp := m[s.in().trackName(part)]
			if cp.SFZ == nil && cp.Instrument == "" && !own {
				if z, err := synth.ToneSFZ(ownTone); err == nil {
					cp.SFZ, cp.Tone = z, true
					// the first note may come with the next block, and which notes there are nobody
					// knows before: all of them are made here. It takes some 40 ms, once
					z.Warm(everyKey)
				}
			}
			cp.Drums = true
			m[s.in().trackName(part)] = cp
		}
	}
	for _, d := range ducks {
		if !heard[d.Part] || !heard[d.Key] || d.Key == d.Part {
			continue
		}
		cp := m[s.in().trackName(d.Part)]
		cp.FX = append(cp.FX, engine.ChainFX{Key: s.in().trackName(d.Key), Duck: &engine.Duck{Amount: d.Amount, Release: d.Release}, Line: d.Line})
		m[s.in().trackName(d.Part)] = cp
	}
	for name, cp := range m { // in the order of their lines
		slices.SortStableFunc(cp.FX, func(a, b engine.ChainFX) int { return a.Line - b.Line })
		m[name] = cp
	}
	silent := map[string]bool{} // buses whose plug-in is another line's
	for _, r := range repeats {
		if r.Bus != "" {
			silent[r.Bus] = true
		}
	}
	for _, sd := range sends {
		if !heard[sd.Part] || silent[sd.Bus] {
			continue
		}
		cp := m[s.in().trackName(sd.Part)]
		cp.Sends = append(cp.Sends, engine.ChainSend{Bus: sd.Bus, Level: sd.Level})
		m[s.in().trackName(sd.Part)] = cp
	}
	s.Eng.SetChainPlugs(m)
}

// useBuses makes the buses the code names (glicol.Buses), asking for the
// effect plug-ins they are on.
func (s *Seq) useBuses(code string, host plugin.Host) {
	heard := s.in().heardSetOf(code)
	repeats := s.in().songOf(code).Repeats()
	var defs []engine.BusDef
	for _, b := range slices.Clone(s.in().songOf(code).Buses) {
		if heard[b.Name] || b.Bad != "" {
			continue // a mistake, said already
		}
		if b.FX != "" && !slices.Contains(engine.EffectNames(), b.FX) {
			continue // the set plays without it (Without): nothing comes from the bus
		}
		if _, rep := repeats[songmodel.RepeatKey{Line: b.Line, Name: b.Name}]; rep {
			// its plug-in is another line's: the bus is kept, silent (no
			// chain's sound is sent to it), so what sends to it is not a
			// mistake as well
			defs = append(defs, engine.BusDef{Name: b.Name})
			continue
		}
		if b.Plugin != "" {
			fx, ok := host.(plugin.FXHost)
			if !ok {
				s.note(Note{Kind: "log", Warn: true, Line: b.Line, Text: "bus " + b.Name + ": plug-ins cannot run here, so what is sent to it is not heard"})
			} else {
				fx.WantFX(b.Plugin)
				s.asked(b.Plugin, host)
			}
		}
		defs = append(defs, engine.BusDef{Name: b.Name, FX: b.FX, Plugin: b.Plugin, Opts: b.Opts, Key: s.in().trackName(b.Key)})
	}
	s.Eng.SetBuses(defs)
}

// Replug asks the plug-ins the code that plays names of the engine's
// plug-ins again: after they were started afresh (Settings › Plug-ins).
func (s *Seq) Replug() {
	s.presetMu.Lock()
	code := s.plugCode
	s.presets, s.sets = nil, nil // a new host: the presets load again, the controls are set again
	s.presetMu.Unlock()
	if code != "" && s.Running() {
		s.usePlugs(code)
	}
}

// setControls sets the plug-ins' controls the code sets (glicol.PlugSets).
func (s *Seq) setControls(code string, host plugin.Host) {
	if host != nil {
		// a control the code sets is set when the code first says so, or
		// says another value: running it again keeps a knob turned since
		copies := s.in().songOf(code).Copies
		for _, ps := range slices.Clone(s.in().songOf(code).PlugSets) {
			s.presetMu.Lock()
			for _, name := range append([]string{ps.Plug}, copies[strings.ToLower(ps.Plug)]...) { // a group line's copies are set as it is
				k := strings.ToLower(name) + "\x00" + ps.Control
				if v, ok := s.sets[k]; !ok || v != ps.Value {
					host.Set(name, ps.Control, ps.Value, 0)
					if s.sets == nil {
						s.sets = map[string]float64{}
					}
					s.sets[k] = ps.Value
				}
			}
			s.presetMu.Unlock()
		}
	}
}

// sfzFiles loads the instruments of one set. Each is read once, however
// many chains play it, and all of them together are held to
// synth.MaxSFZSet: from there on none is read.
type sfzFiles struct {
	seq  *Seq
	had  map[string]sfzFile // by its path
	cost int
}

type sfzFile struct {
	z   *synth.SFZ
	err error
}

func (f *sfzFiles) load(name string) (*synth.SFZ, error) {
	if w := strings.Fields(name); len(w) > 0 && strings.EqualFold(w[0], "voice") || len(w) > 1 && strings.EqualFold(w[0], "tone") {
		return f.seq.ownSFZ(name)
	}
	path, err := instruments.Resolve(name)
	if err != nil {
		return nil, err
	}
	path = filepath.Clean(paths.Expand(path))
	if had, ok := f.had[path]; ok {
		return had.z, had.err
	}
	var z *synth.SFZ
	tooMany := fmt.Errorf("sfz %s: the set's SFZ instruments have too many regions to play together", name)
	if f.cost > synth.MaxSFZSet {
		err = tooMany
	} else {
		var id int
		z, id, err = f.seq.loadSFZ(name, path)
		if f.cost += synth.SFZCost(z, err); z != nil && f.cost > synth.MaxSFZSet {
			synth.ForgetSFZ(id)
			z, err = nil, tooMany
		}
	}
	if f.had == nil {
		f.had = map[string]sfzFile{}
	}
	f.had[path] = sfzFile{z, err}
	return z, err
}

// ownSFZ is an instrument susynth makes itself: a voice, or a tone.
func (s *Seq) ownSFZ(name string) (*synth.SFZ, error) {
	if f := strings.Fields(name); len(f) > 0 && strings.EqualFold(f[0], "voice") {
		z, spec, err := synth.VoiceSFZ(strings.Join(f[1:], " "))
		if err != nil {
			return nil, err
		}
		s.presetMu.Lock()
		said := s.voiceSaid[name]
		if s.voiceSaid == nil {
			s.voiceSaid = map[string]bool{}
		}
		s.voiceSaid[name] = true
		s.presetMu.Unlock()
		if !said {
			s.note(Note{Kind: "log", Text: "voice: sings " + spec.String()})
		}
		return z, nil
	}
	if f := strings.Fields(name); len(f) > 1 && strings.EqualFold(f[0], "tone") {
		return synth.ToneSFZ(strings.Join(f[1:], " "))
	}
	return nil, fmt.Errorf("sfz %s: susynth has no such instrument of its own", name)
}

// loadSFZ reads an SFZ instrument for a chain to play: one installed by
// name (susynth instruments install piano), or a file, at path. A file read
// before is read again only when it has changed. The first time, it says
// how many samples it mapped. The number is what it is kept under.
func (s *Seq) loadSFZ(name, path string) (*synth.SFZ, int, error) {
	s.presetMu.Lock()
	if s.sfzIDs == nil {
		s.sfzIDs = map[string]int{}
	}
	id, ok := s.sfzIDs[path]
	if !ok {
		id = int(sfzNextID.Add(1))
		s.sfzIDs[path] = id
	}
	s.presetMu.Unlock()
	had := synth.SFZByID(id)
	z, err := synth.LoadSFZ(id, path)
	if err != nil {
		return nil, id, fmt.Errorf("sfz %s: %w", name, err)
	}
	z.SetTrim(instruments.TrimOf(name))
	if z != had {
		n, skipped := z.Regions()
		said := fmt.Sprintf("SFZ %s: %d samples mapped", filepath.Base(path), n)
		if skipped > 0 {
			said += fmt.Sprintf(" (%d more are left out: release samples, missing files or parts this player does not do)", skipped)
		}
		s.note(Note{Kind: "log", Text: said})
	}
	return z, id, nil
}

// ownVoice is chain's own copy of the voice z, so that its vowels go in
// turn by its own notes, from the first when playing starts, and go on
// from where they are when the set is run again as it plays.
func (s *Seq) ownVoice(chain, words string, z *synth.SFZ) *synth.SFZ {
	s.presetMu.Lock()
	defer s.presetMu.Unlock()
	key := chain + "\x00" + words
	if own := s.voiceOwn[key]; own != nil {
		return own
	}
	if s.voiceOwn == nil {
		s.voiceOwn = map[string]*synth.SFZ{}
	}
	s.voiceOwn[key] = z.Own()
	return s.voiceOwn[key]
}

// sfzNextID numbers SFZ instruments across every Seq, as the player keeps
// them by number.
var sfzNextID atomic.Int64

// MixIn plays code beside the set that is playing, rather than in its
// place: the new set's chains start muted (bring them in with their mute
// keys), and the old set's go on as old tracks until FadeOld and StopOld.
// Glicol has one set of names, so the old set's chains are renamed
// (glicol.MixOut) when the new one is taken in. With nothing playing, it is
// Run.
func (s *Seq) MixIn(code string) (int, error) {
	if s.Running() && !s.Mixes() {
		return 0, errors.New("a " + s.in().title() + " set can't be mixed in yet")
	}
	s.mu.Lock()
	running := s.running
	old := s.lastCode
	if s.mixCode != "" { // a set already mixed in is the one that goes out now
		old = s.mixCode
	}
	s.mu.Unlock()
	if !running || old == "" {
		return s.Run(code, 0), nil
	}
	s.mu.Lock()
	s.mixOld, s.mixFresh = old, true
	s.mu.Unlock()
	s.Eng.MuteNewTracks(true)
	return s.Run(code, 0), nil
}

// Mixes reports whether a set of the language there is can be mixed into another (MixIn). One that gives its
// notes ahead of time has one copy of itself to play, and so one set.
func (s *Seq) Mixes() bool { return !runner.GivesNotes(s.in().Runner) }

// ownCode is the set the person ran, of the code that plays: while a set is
// mixed in, that is it with the old one after it.
func (s *Seq) ownCode(code string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.mixOld != "" && s.mixCode != "" {
		return s.mixCode
	}
	return code
}

// trimsOf is each track's own gain, in dB: what the set's // CHAIN gain
// lines say. While a set is mixed in, code is both sets', in which a gain
// line of the old one still names its chain as that set did: each set's are
// read from its own, and the old set's chains stay as loud as they were,
// its section's level with them.
func (s *Seq) trimsOf(code string) map[string]float64 {
	s.mu.Lock()
	in, out, level := s.mixCode, s.mixOld, s.mixLevel
	s.mu.Unlock()
	trims := map[string]float64{}
	if out != "" && in != "" {
		code = in
		for _, part := range s.in().heardOf(out) {
			trims[engine.OldPrefix+part] = level
		}
		for _, g := range s.in().songOf(out).Gains() {
			trims[engine.OldPrefix+g.Part] += g.DB
		}
	}
	for _, g := range s.in().songOf(code).Gains() {
		trims[s.in().trackName(g.Part)] = g.DB
	}
	return trims
}

// StopOld ends the set left by MixIn: its chains leave the code, and the
// set mixed in plays alone.
func (s *Seq) StopOld() {
	s.mu.Lock()
	code := s.mixCode
	s.mixOld, s.mixCode = "", ""
	s.mu.Unlock()
	s.Eng.MuteNewTracks(false)
	if code != "" {
		s.Run(code, 0)
	}
}
