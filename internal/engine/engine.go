// Package engine is the audio core. The sample counter is the master clock.
// Glicol's chains come in a block at a time (the chain feed), and sounds
// of the engine's own (samples, SFZ notes, auditions) come as timed hits,
// each started on the exact sample it is due. Everything else (UI, recording, MIDI clock) follows from
// the same counter.
package engine

import (
	"context"
	"errors"
	"github.com/CurtisD4q/susynth/internal/loudness"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CurtisD4q/susynth/internal/journal"
	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/internal/rt"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/fpu"
)

const (
	// SampleRate is fixed so recordings and offline renders are reproducible.
	SampleRate = 48000
	// BeatsPerCycle is a bar's beats in 4/4, which a set is in unless it
	// says another time (SetTime).
	BeatsPerCycle = 4
	// StepCells is the width of the step display (one bar).
	StepCells = 16

	tickEvery = 10 * time.Millisecond
	lookAhead = 100 * time.Millisecond
	// madeUpFor is the most silence, in frames, that the engine makes up
	// for by keeping that much more ahead. What the output played while
	// there was no sound is past, and an output holds no more than a
	// quarter of a second: chasing a longer gap, the engine would wait for
	// it for ever, and count itself behind.
	madeUpFor = SampleRate / 10
	maxVoices = 128
)

// Hit is something to happen at an exact sample: a sample an SFZ
// instrument plays for a chain's note, a plug-in's note, or a move the
// code makes (a track's controls, the mixer's, a plug-in's).
type Hit struct {
	At     int64 // absolute sample
	Track  string
	Word   string // the sample (synth.New)
	Params synth.Params
	Gate   int  // frames a note is held before its release
	Label  byte // what its step in the Tracks pane shows

	Mix      MixerSet  // a change to the master mixer; it makes no sound
	TrackCtl *TrackCtl // a change to a track's level, filter or mute, from code
	EndMoves *EndMoves // the set whose moves were made goes here
	// Plugin makes the hit a note for a plug-in (plugins.go); PluginSet a
	// change to a plug-in's parameters, which makes no sound.
	Plugin    *PluginNote
	PluginSet *PluginSet
	// FromChain marks a sample a chain's note plays (an SFZ instrument's):
	// the note is on the roll and sent to the outputs already, as a chain's.
	FromChain bool
	// Move marks a change that a move of the set's makes, for DropMoves.
	Move bool

	voice *Voice // made ahead of time by Schedule, off the render thread (prepare.go)
}

// TrackCtl is a change code makes to a track's controls (// move BEAT
// level|filter|mute CHAIN VALUE), as the live keys do.
type TrackCtl struct {
	Name  string // the track: a chain's name
	Op    string // "level", "filter" or "mute"
	Value float64
}

// OSCSend is an OSC message that code sends (osc "/path", …), for To.
type OSCSend struct {
	To   string // host:port
	Data []byte
}

type stamp struct {
	at    int64
	label byte
}

type track struct {
	id         int
	name       string
	span       RollSpan             // what it has played, for a piano roll that stays put (rollspan.go)
	touch      map[string]rollTouch // where each row\'s last note reaches, for RollNote.Alt
	loop       bool
	refs       int
	mute, solo bool
	level      float64
	hist       []stamp
	lastHit    int64
	ended      int64
	src        string
	fstep      int                // low-pass filter step, 0 = open
	moved      map[string]float64 // where its controls were before the set's moves (movesend.go)
	filter     trackFilter
	gain       float32 // gain applied at the end of the last block
	gainSet    bool    // gain has been applied at least once
	// sendGain is what reaches the buses the track's chain sends to, at
	// the end of the last block: its fader, mute and section, as gain is,
	// but whichever stem is being made (a bus's stem hears its sends)
	sendGain    float32
	sendGainSet bool
	meter       meter // its level, for the mixer page (meter.go)
	mbuf        []float32
	noteGain    noteGain // its level by its notes, where the set says (notelevel.go)
}

// gainSlew is the most a track's gain moves per sample: a full 0 to 1 change
// (mute, unmute, solo) takes 10 ms, so it never clicks.
const gainSlew = float32(1) / (SampleRate / 100)

// orOne is a level, or 1 where none was said.
func orOne(v float32) float32 {
	if v == 0 {
		return 1
	}
	return v
}

// ramp is the gain i+1 samples after cur, moving toward target at gainSlew.
func ramp(cur, target float32, i int) float32 {
	d := float32(i+1) * gainSlew
	if target > cur {
		return min(cur+d, target)
	}
	return max(cur-d, target)
}

// Engine renders audio. All methods are safe for concurrent use.
type Engine struct {
	mu sync.Mutex

	bpm        float64
	playing    bool
	anchorS    int64   // sample where anchorBeat was measured
	anchorBeat float64 // beats since play at anchorS
	queue      []Hit
	tracks     map[string]*track
	num, den   int                 // the time signature; 0: 4/4 (SetTime)
	bends      []bend              // the slides under way on plug-ins (slide.go)
	trims      map[string]float32  // each track's // CHAIN gain, as a factor (SetTrims)
	startMix   map[string]TrackMix // where a song's tracks begin in the mix (startmix.go)
	roll       []RollNote          // recent notes for the piano roll
	voices     []*Voice
	seedCtr    uint32

	samples  int64   // frames rendered so far
	lead     int64   // frames rendered but not yet audible (for the playhead)
	sinkLate int64   // frames the output takes to play what it is given (SetSinkLatency)
	clicks   []int64 // the tap test's clicks still to play (Clicks)
	// heardFrom, when the output can say what has been heard (SetHeardFrom):
	// sinkMiss is how much later than its guess it really plays, in frames
	heardFrom func() (int64, time.Time, bool)
	// pulledFrom, when the device pulls from the output (SetPulledFrom)
	pulledFrom func() (frames, short, later int64, at time.Time, ok bool)
	byComputer bool // keep the computer's clock all the same (KeepComputerClock)
	sinkGuess  int64
	sinkMiss   int64
	missKnown  bool

	stat statState // what it measures about itself (stats.go)

	// the block's work shared out over the cores (pool.go)
	rtNow         bool        // the render is at real-time priority: so are its helpers
	live          bool        // Run is rendering to a device
	offline       atomic.Bool // RenderOffline is rendering: effects may take their time (fxOptions)
	share         Share
	renderN       int
	vbufs         [][]float32 // each voice's sound for the block
	vlen          []int
	voiceJob      job
	renderVoiceFn func(int)
	// mixVoices' maps, kept from block to block and emptied each time: made
	// afresh, past eight tracks they were made on the heap every block, on
	// the audio thread
	mixGains, mixSends map[int]gainRamp
	mixMetered         map[int][]float32
	mixFiltered        map[int]*track
	pluginBlockFn      func()
	modulate           func(beat float64) // SetModulator
	prep               prepSeeds          // numbers the voices made ahead of time (prepare.go)
	hushed             bool
	underruns          int
	dropCause          DropCause     // why the last dropout happened
	dropLoad           float64       // the share of real time rendering took as it happened
	tickWork, tickMade time.Duration // render time since Run last looked, and the sound it made
	tickWait           time.Duration // and how long it waited for the lock
	tickStop           time.Duration // the longest it was off the processor within a block, for want of something else
	tickGave           time.Duration // how long it waited for effects that did not answer
	tickQueue          time.Duration // how long it stood ready within its blocks while others had the processor
	waited             rt.Queue      // which is read from this

	glanced glance // what the screen was last given (glance.go)

	rec    *WavWriter
	recErr error           // why the recording stopped by itself
	loud   *loudness.Meter // how loud the output is, as it goes

	mixer mixerState

	// outputs
	outputs        []Output
	internal       bool
	lowLatency     bool          // Run renders close to what is heard (SetLowLatency)
	lowAheadBy     time.Duration // how close, with lowLatency (SetLowLatencyBuffer)
	lowAheadSet    time.Duration // or this, set outright (SetLowLatencyAhead)
	wallBegin      time.Time
	samplesAtBegin int64
	startPending   bool
	outputDelay    time.Duration
	lastClock      int64

	// live controls (live.go)
	muteNew  bool
	fadeFrom int64
	fadeLen  int64
	fadeDone bool
	lit      []litHit

	journal *journal.Journal // live moves, when set (journal.go)

	// live input (input.go)
	input       InputFeed
	chains      ChainFeed         // Glicol's chains, as sound (chains.go)
	ownSound    string            // what a chain's own sound is called (SetOwnSound)
	chainNames  []string          // the chains of the last block
	sfzWait     bool              // an SFZ note waits for its samples (a render)
	moved       MixerSet          // where the master's controls were before the set's moves (movesend.go)
	drumWords   map[string]string // the sampler's word for each drum a chain's notes have named ("": none)
	sfzMissed   int               // SFZ notes left out while their samples were read
	sfzRand     uint64            // chance, for instruments that choose samples by it
	blockChains []string          // this block's chains and their sound, taken before its hits start
	blockBufs   [][]float32
	inBlock     []float32

	// stems (stems.go)
	plugins   plugin.Host    // third-party instruments, when set (plugins.go)
	plugOffs  []plugOff      // their notes still held, and when each ends
	plugParts []*plugPart    // where each one's sound goes
	plugLast  map[int]string // by track: the plug-in it last asked for

	chainPlugs map[string]ChainPlug // by chain: the plug-ins it plays and goes through (chains.go)
	chainPre   map[string][]float32 // by chain: its sound with them, this block
	chainBuf   map[string][]float32 // by chain: the buffers chainPre uses, kept
	// built-in effects and ducks on chains, buses, and the sound of the
	// chains some effect listens to (chainfx.go)
	chainFX   map[string][]*fxState
	goneFX    []string // the chains in chainFX that are gone, the one that went first at the front (letEffectsGo)
	buses     map[string]*bus
	busPlugs  map[string]string // the bus each effect plug-in was last on (PluginUsers)
	levels    *levelLog         // each track's level, kept for a render (levels.go)
	busOrder  []string
	chainKeys map[string][]float32
	keysAt    map[string]int64
	// the tracks a song's section leaves out, and the change to it due at
	// gateAt (chainfx.go)
	gate      map[string]bool
	gateLevel float32                // the section's level, 0 for none yet: 1
	gates     []gateChange           // to come, in order
	byHand    []ChainNote            // notes played by hand, for the next block (LiveNote)
	snapshots map[string]MixSnapshot // mixes kept by name with the song (SetSnapshots)
	// a tempo that begins on a sample not yet made (SetBPMAt)
	bpmNext float64
	bpmAt   int64
	bpmSet  bool
	// a Sounds page preview playing (chainfx.go)
	previewL, previewR []float32
	previewPos         int
	// live input being recorded, and recordings whole (input.go)
	recs      []*inputRec
	recsDone  []Recording
	chainHold map[string]*pdcDelay // by chain: its sound held back to meet the latest chain
	chainLate int                  // frames the chains are held back by, for the latest effect on one
	sfzOut    map[string][]float32 // by chain: this block's SFZ samples, before its effects

	only   string          // when set, only this track is heard
	played []string        // tracks that have played a sound, in order
	seen   map[string]bool // the same, to look up
}

// Voice aliases synth.Voice so engine callers need one import.
type Voice = synth.Voice

// New returns a stopped engine at 120 BPM, Glicol's default.
func New() *Engine {
	return &Engine{bpm: 120, tracks: map[string]*track{}, internal: true,
		mixer: newMixerState(), lastClock: -1, loud: loudness.New(false)}
}

// beatAt is the number of beats since play started at sample s.
func (e *Engine) beatAt(s int64) float64 {
	return e.anchorBeat + float64(s-e.anchorS)/SampleRate*e.bpm/60
}

// sampleAtBeat is the inverse of beatAt.
func (e *Engine) sampleAtBeat(b float64) int64 {
	return e.anchorS + int64(math.Round((b-e.anchorBeat)*60/e.bpm*SampleRate))
}

// auditionTrack is the pseudo-track for sounds that belong to no track:
// the metronome, and a plug-in's note on the Plug-ins page.
const auditionTrack = -1

// Now is the engine clock in seconds: everything before it has been rendered.
func (e *Engine) Now() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return float64(e.samples) / SampleRate
}

// NextBar is the engine time, in seconds, of the next bar line that is at
// least minAhead seconds after Now. A stopped transport has not started a
// bar yet (Play puts one at Now), so NextBar returns Now.
func (e *Engine) NextBar(minAhead float64) float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := float64(e.samples) / SampleRate
	if !e.playing || e.bpm <= 0 {
		return now
	}
	if minAhead < 0 {
		minAhead = 0
	}
	beat := e.beatAt(e.samples)
	bar := e.bar()
	n := math.Floor(beat/bar) + 1
	for step := 0; step < 8; step++ {
		t := float64(e.sampleAtBeat((n+float64(step))*bar)) / SampleRate
		if t >= now+minAhead {
			return t
		}
	}
	return now + bar*60/e.bpm
}

// Playing reports whether the transport is running.
func (e *Engine) Playing() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.playing
}

// Play starts the transport: the bar counter begins at the next rendered sample.
func (e *Engine) Play() { e.PlayThen(nil) }

// PlayThen starts the transport and, before another sample is rendered,
// calls then (when the transport was stopped): what then starts begins on
// the bar's first sample. then is called with the engine locked and must
// not call the engine.
func (e *Engine) PlayThen(then func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.playing {
		return
	}
	if then != nil {
		defer then()
	}
	e.playing = true
	e.hushed = false
	e.startPending = true
	e.anchorS, e.anchorBeat = e.samples, 0
	e.lastClock = -1
}

// Stop halts the transport, drops scheduled hits and fades out voices.
func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopLocked()
}

func (e *Engine) stopLocked() {
	e.playing = false
	e.queue = nil
	e.endMoves(nil)
	e.mixer.hold = killedFor // what is being cut off is not brought up by it
	e.tracks = map[string]*track{}
	e.roll = nil
	e.lit = nil
	e.fadeLen = 0
	for _, v := range e.voices {
		v.Kill()
	}
	e.pluginQuiet()
	e.plugLast = nil
	e.bends = nil
	if len(e.outputs) > 0 {
		e.emit(Event{Kind: KindStop, At: time.Now()})
		e.emit(Event{Kind: KindPanic, At: time.Now()})
	}
}

// Hush is Stop that also shows HUSH on the transport bar.
func (e *Engine) Hush() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.stopLocked()
	e.hushed = true
}

// MinBPM and MaxBPM are the tempos the engine plays at. A set may say 20
// to 999 (glicol's own limits) and a Link session holds the same, so the
// engine plays every tempo they can give as it is: it once stopped at 600,
// and a set at 800 played at 600 with nothing said.
const MinBPM, MaxBPM = 10, 999

// clampBPM is bpm within MinBPM and MaxBPM, and whether it is a tempo at
// all: not a number (0/0 in a set's JavaScript), nothing or less, or
// endless is not.
func clampBPM(bpm float64) (float64, bool) {
	if math.IsNaN(bpm) || math.IsInf(bpm, 0) || bpm <= 0 {
		return 0, false
	}
	return math.Max(MinBPM, math.Min(MaxBPM, bpm)), true
}

// SetBPM changes the display tempo (bars, MIDI clock), keeping the bar
// counter continuous. Note timing comes from the code, not from this.
func (e *Engine) SetBPM(b float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	b, ok := clampBPM(b)
	if !ok {
		return // not a tempo: the one playing stays
	}
	beat := e.beatAt(e.samples)
	e.anchorS, e.anchorBeat = e.samples, beat
	e.bpm = b
}

// SetBPMAt changes the tempo from sample at of the engine's clock, a
// sample not yet made (one already made: from now): the beat counted up
// to there is kept, and beats are counted at bpm from there, so a bar line
// at that sample stays a bar line. A song's section with a tempo of its
// own begins so. bpm 0 takes back a change not yet made.
func (e *Engine) SetBPMAt(at int64, bpm float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	bpm, ok := clampBPM(bpm)
	if !ok {
		e.bpmSet = false
		return
	}
	e.bpmNext, e.bpmAt, e.bpmSet = bpm, at, true
	e.tempoFor(0)
}

// tempoFor makes the tempo change that falls before the end of the block
// of n frames about to be made. e.mu is held.
func (e *Engine) tempoFor(n int) {
	if !e.bpmSet || e.bpmAt >= e.samples+int64(n) && e.bpmAt > e.samples {
		return
	}
	at := max(e.bpmAt, e.samples)
	e.anchorBeat, e.anchorS = e.beatAt(at), at
	e.bpm, e.bpmSet = e.bpmNext, false
}

// BPM returns the display tempo.
func (e *Engine) BPM() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.bpm
}

// Schedule queues hits. Hits already in the past play at once.
func (e *Engine) Schedule(hs ...Hit) {
	if len(hs) == 0 {
		return
	}
	hs = e.prepare(hs)
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := range hs {
		e.noteMargin(hs[i].At)
	}
	// The render waits for this lock, so the queue is kept in order as
	// cheaply as can be: hits nearly always come later than all that are
	// waiting, and go on the end; one that does not is put in its place
	// (after any at the same moment, as a stable sort would leave it).
	for _, h := range hs {
		if n := len(e.queue); n == 0 || e.queue[n-1].At <= h.At {
			e.queue = append(e.queue, h)
			continue
		}
		i := sort.Search(len(e.queue), func(i int) bool { return e.queue[i].At > h.At })
		e.queue = slices.Insert(e.queue, i, h)
	}
}

// track returns (creating) the track for a thread name. Tracks get a number
// (for Alt+u / Alt+k) only once they are worth showing: a chain, or a
// thread that played something. One-off runs that only define loops stay hidden.
func (e *Engine) track(name string) *track {
	t, ok := e.tracks[name]
	if !ok {
		t = &track{name: name, level: 1, lastHit: -1, ended: -1}
		if m, ok := e.startMix[name]; ok { // where the song's mix has it
			t.level, t.mute, t.fstep = m.Level, m.Mute, m.Filter
		}
		e.tracks[name] = t
	}
	return t
}

func (e *Engine) number(t *track) {
	if t.id > 0 {
		return
	}
	used := map[int]bool{}
	for _, o := range e.tracks {
		used[o.id] = true
	}
	id := 1
	for used[id] {
		id++
	}
	t.id = id
}

// ThreadStarted records that a chain (or a bus) with this name is playing.
func (e *Engine) ThreadStarted(name string, loop bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.threadStarted(name, loop)
}

func (e *Engine) threadStarted(name string, loop bool) {
	if old, ok := e.tracks[name]; e.muteNew && (!ok || old.refs == 0) {
		e.track(name).mute = true
	}
	t := e.track(name)
	t.refs++
	t.loop = t.loop || loop
	if t.loop {
		e.number(t)
	}
}

// ThreadEnded records that one thread with this name finished.
func (e *Engine) ThreadEnded(name string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.threadEnded(name)
}

func (e *Engine) threadEnded(name string) {
	if t, ok := e.tracks[name]; ok {
		if t.refs--; t.refs <= 0 {
			t.refs = 0
			t.ended = e.samples
			if t.loop { // a stopped loop's queued notes go too
				q := e.queue[:0]
				for _, h := range e.queue {
					if h.Track != name {
						q = append(q, h)
					}
				}
				e.queue = q
			}
		}
	}
}

func (e *Engine) trackByID(id int) *track {
	if id <= 0 {
		return nil
	}
	for _, t := range e.tracks {
		if t.id == id {
			return t
		}
	}
	return nil
}

// ToggleMute flips mute on a track; reports whether the track exists.
func (e *Engine) ToggleMute(id int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	t := e.trackByID(id)
	if t != nil {
		t.mute = !t.mute
		delete(t.moved, "mute")
		e.note(journalTrack(t.name), "mute", onOff(t.mute))
	}
	return t != nil
}

// SetSolo solos one track (id 0 clears all solos). Reports success.
func (e *Engine) SetSolo(id int) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if id == 0 {
		for _, t := range e.tracks {
			t.solo = false
		}
		e.note(journalMaster, "solo", "off")
		return true
	}
	t := e.trackByID(id)
	if t != nil {
		t.solo = !t.solo
		e.note(journalTrack(t.name), "solo", onOff(t.solo))
	}
	return t != nil
}

// TrackName is the thread name shown at a track number.
func (e *Engine) TrackName(id int) (string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	t := e.trackByID(id)
	if t == nil {
		return "", false
	}
	return t.name, true
}

// DropMoves takes out the changes that a set's moves would make from sample
// at on: the set they are of has gone, or has others now.
func (e *Engine) DropMoves(at int64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.queue = slices.DeleteFunc(e.queue, func(h Hit) bool { return h.Move && h.At >= at })
}

// SilenceTrack drops a track's queued hits and fades notes it is already playing.
func (e *Engine) SilenceTrack(name string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	t, ok := e.tracks[name]
	if !ok {
		return false
	}
	q := e.queue[:0]
	for _, h := range e.queue {
		if h.Track != name {
			q = append(q, h)
		}
	}
	e.queue = q
	e.note(journalTrack(name), "stop")
	if t.id > 0 {
		for _, v := range e.voices {
			if v.Track == t.id {
				v.Kill()
			}
		}
		e.pluginRelease(t.id)
	}
	return true
}

// AdjustLevel nudges a track's level by delta (clamped 0..1.5).
func (e *Engine) AdjustLevel(id int, delta float64) (float64, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	t := e.trackByID(id)
	if t == nil {
		return 0, false
	}
	t.level = math.Max(0, math.Min(1.5, math.Round((t.level+delta)*100)/100))
	delete(t.moved, "level")
	e.note(journalTrack(t.name), "level", num(t.level))
	return t.level, true
}

// StartRecording begins streaming the master output to path.
func (e *Engine) StartRecording(path string) error {
	w, err := NewWavWriter(path, SampleRate)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.rec != nil {
		e.rec.Close()
	}
	e.rec, e.recErr = w, nil
	return nil
}

// RecordingFailed is why a recording stopped by itself (the disk filled,
// the file went), once: nil when none has since it was last asked.
//
// It is asked before each drawing, and does not wait for the render: while
// that has the lock, there is nothing to say yet.
func (e *Engine) RecordingFailed() error {
	if !e.mu.TryLock() {
		return nil
	}
	defer e.mu.Unlock()
	err := e.recErr
	e.recErr = nil
	return err
}

// StopRecording finalises the WAV and returns the recorded duration: with
// an error, how much of it was kept.
func (e *Engine) StopRecording() (time.Duration, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.rec == nil {
		return 0, nil
	}
	err := e.rec.Close()
	d := time.Duration(e.rec.Frames()) * time.Second / SampleRate
	e.rec = nil
	return d, err
}

// The master stage (mixer.go) ends in a look-ahead limiter (limiter.go).
// Output is float, full scale ±1.
const (
	masterScale = 28800                        // mix 1.0 is this many 16-bit steps
	outScale    = float32(masterScale) / 32768 // mix 1.0 in full-scale float
)

// Render produces n stereo frames, interleaved float32 at full scale ±1.
func (e *Engine) Render(n int) []float32 {
	return e.renderInto(make([]float32, n*2))
}

// renderInto is Render into mix, which it clears first (n is len(mix)/2).
// The audio loops use one buffer over and over: every sink copies a block
// before Render runs again, and the audio thread then allocates nothing
// for its own blocks.
func (e *Engine) renderInto(mix []float32) []float32 {
	asked := time.Now()
	e.mu.Lock()
	defer e.mu.Unlock()
	began, cpu := time.Now(), rt.ThreadCPU()
	var queued time.Duration
	told := false
	if e.live {
		queued, told = e.waited.Waited()
	}
	n := len(mix) / 2
	defer func() {
		took := time.Since(began)
		e.noteRender(n, began.Sub(asked), took)
		if c := rt.ThreadCPU(); cpu > 0 && c > 0 {
			off := took - (c - cpu)
			e.stat.stallMax = max(e.stat.stallMax, off)
			if told {
				if q, ok := e.waited.Waited(); ok {
					q = max(0, min(q-queued, off))
					e.tickQueue += q
					off -= q
				}
			}
			e.tickStop = max(e.tickStop, off)
		}
	}()
	clear(mix)
	// the chains first: the notes they play on the built-in player (an
	// SFZ instrument) start with this block's hits
	in := e.takeInput(n)
	e.tempoFor(n)
	e.blockChains, e.blockBufs = e.takeChains(n, in)
	// after the chains: a bounce records this block's sound of its chain
	e.recordInput(in, n)
	e.startHits(n)
	if e.modulate != nil && e.playing {
		e.modulate(e.beatAt(e.samples))
	}
	if d := time.Since(began); d > e.stat.setupMax {
		e.stat.setupMax = d
	}
	e.startClicks(n)
	e.clock(n)
	e.mixVoices(mix, n)
	e.addPreview(mix, n) // heard with the set stopped too
	e.mixer.process(mix)
	out := mix
	for i, v := range mix {
		out[i] = v * outScale
	}
	e.samples += int64(n)
	e.loud.Write(out)
	if e.rec != nil {
		if err := e.rec.Write(out); err != nil {
			e.rec.Close()
			e.rec, e.recErr = nil, err // RecordingFailed tells it
		}
	}
	e.prune()
	return out
}

func (e *Engine) anySolo() bool {
	for _, t := range e.tracks {
		if t.solo {
			return true
		}
	}
	return false
}

func audible(t *track, anySolo bool) bool { return !t.mute && (!anySolo || t.solo) }

// startHits turns queued hits due in this block into voices.
func (e *Engine) startHits(n int) {
	end := e.samples + int64(n)
	k := 0
	for k < len(e.queue) && e.queue[k].At < end {
		k++
	}
	if k == 0 {
		return
	}
	// the due hits are taken off the front where they lie (no copy of all
	// that wait), and cleared when started so what they hold can be freed
	due := e.queue[:k]
	e.queue = e.queue[k:]
	defer clear(due)
	solo := e.anySolo()
	for _, h := range due {
		e.noteHit(h.At)
		if h.TrackCtl != nil {
			if h.Move {
				e.keepTrack(*h.TrackCtl)
			} else { // the person's from now on: a kept mix, or a control outside
				delete(e.track(h.TrackCtl.Name).moved, h.TrackCtl.Op)
			}
			e.trackCtl(*h.TrackCtl)
			continue
		}
		if h.PluginSet != nil {
			e.pluginSet(h)
			continue
		}
		if h.Mix != nil {
			if h.Move {
				e.keepMaster(h.Mix)
			} else {
				e.handed(h.Mix)
			}
			e.mixer.set = e.mixer.set.Apply(h.Mix)
			continue
		}
		if h.EndMoves != nil {
			e.endMoves(h.EndMoves.Tracks)
			continue
		}
		t := e.track(h.Track)
		e.number(t)
		e.notePlayed(t.name)
		t.lastHit = h.At
		if !h.FromChain { // a chain's note is in its steps already, as a note
			t.hist = append(t.hist, stamp{h.At, h.Label})
			t.src = h.Word
		}
		if rn := rollNote(h, t); !rn.rest() && !h.FromChain {
			if t.touch == nil {
				t.touch = map[string]rollTouch{}
			}
			rn.shade(t.touch, 60/e.bpm*SampleRate)
			e.roll = append(e.roll, rn)
			t.span.Add(rn)
		}
		if !audible(t, solo) {
			continue
		}
		off := h.At - e.samples
		if off < 0 {
			off = 0
		}
		if len(e.outputs) > 0 && !h.FromChain {
			if at := e.wallAt(e.samples + off); !at.IsZero() {
				e.emit(Event{Kind: KindNote, At: at, Track: t.id, Word: h.Word, Params: h.Params,
					Dur: time.Duration(h.Gate) * time.Second / SampleRate, BPM: e.bpm})
			}
		}
		if !e.internal {
			continue
		}
		if h.Plugin != nil {
			if e.plugLast == nil {
				e.plugLast = map[int]string{}
			}
			e.plugLast[t.id] = h.Plugin.Name
			if e.pluginNote(h, t, int(off)) {
				continue
			}
		} else {
			delete(e.plugLast, t.id)
		}
		v := h.voice
		if v != nil {
			v.SetDelay(int(off))
		} else { // not made ahead (a plug-in's note it could not play, say)
			e.seedCtr++
			var err error
			if v, err = synth.New(h.Word, SampleRate, int(off), h.Gate, h.Params, e.seedCtr); err != nil {
				continue
			}
		}
		v.Track = t.id
		e.voices = append(e.voices, v)
	}
	if over := len(e.voices) - maxVoices; over > 0 {
		for _, v := range e.voices[:over] {
			v.Kill()
		}
	}
}

// clock sends MIDI clock (24 per beat) and a start on the first bar line.
func (e *Engine) clock(n int) {
	if !e.playing || len(e.outputs) == 0 || e.wallBegin.IsZero() {
		return
	}
	a, b := e.beatAt(e.samples)*24, e.beatAt(e.samples+int64(n))*24
	for k := int64(math.Ceil(a)); float64(k) < b; k++ {
		if k <= e.lastClock {
			continue
		}
		e.lastClock = k
		abs := e.sampleAtBeat(float64(k) / 24)
		if e.startPending && k%int64(24*e.bar()) == 0 {
			e.startPending = false
			e.emit(Event{Kind: KindStart, At: e.wallAt(abs)})
		}
		e.emit(Event{Kind: KindClock, At: e.wallAt(abs), BPM: e.bpm})
	}
}

// ShareWork says whether renders share their work over the processor
// cores (pool.go): ShareAuto decides by the render and the machine.
func (e *Engine) ShareWork(s Share) {
	e.mu.Lock()
	e.share = s
	e.mu.Unlock()
}

// sharing says whether this block's work is shared out.
func (e *Engine) sharing() bool {
	workPool.start()
	switch {
	case workPool.workers == 0 || e.share == ShareNever:
		return false
	case e.share == ShareAlways || !e.live:
		return true
	}
	return workPool.workers+1 >= liveCores
}

// renderVoice makes voice i's sound for the block into its own buffer, and
// notes how much it made (a voice that ends part-way makes less).
func (e *Engine) renderVoice(i int) {
	n, v := e.renderN, e.voices[i]
	if cap(e.vbufs[i]) < 2*n {
		e.vbufs[i] = make([]float32, 2*n)
	}
	b := e.vbufs[i][:2*n]
	k := 0
	for ; k < n && !v.Done(); k++ {
		b[k*2], b[k*2+1] = v.Next()
	}
	e.vlen[i] = k
}

// mixVoices mixes every voice into mix (or the unit bus it plays into).
func (e *Engine) mixVoices(mix []float32, n int) {
	chainNames, chainBufs := e.blockChains, e.blockBufs
	solo := e.anySolo()
	if e.mixGains == nil {
		e.mixGains, e.mixSends = map[int]gainRamp{}, map[int]gainRamp{}
		e.mixMetered, e.mixFiltered = map[int][]float32{}, map[int]*track{}
	}
	gains, sends, metered, filtered := e.mixGains, e.mixSends, e.mixMetered, e.mixFiltered
	clear(gains)
	clear(sends)   // what each chain sends to its buses
	clear(metered) // each track's own sound, to measure
	clear(filtered)
	gains[auditionTrack] = gainRamp{1, 1, 0}
	end := e.samples + int64(n)
	wasLevel := orOne(e.gateLevel)
	gated, wasGated, gateFrom := e.gateFor(n)
	secLevel := orOne(e.gateLevel)
	for _, t := range e.tracks {
		if t.id <= 0 {
			continue
		}
		// A muted track keeps playing at zero gain, so it rejoins mid-note;
		// the gain glides to its target instead of jumping, so it never clicks.
		var to, send float32
		if audible(t, solo) {
			send = float32(t.level) * e.trimOf(t) * e.deckGain(t, end)
			if e.only == "" || t.name == e.only {
				to = send
			}
		}
		// A song's section change is heard to the frame: a chain it leaves out
		// is silent by that frame, and one it brings back is at its level by
		// then, the glide done in the frames before, so a note on the bar
		// line (a kick) is neither let through nor softened.
		at := 0
		var next gateChange
		if len(e.gates) > 0 {
			next = e.gates[0]
		}
		// the section's level, and the one after's once its glide has to
		// begin; a bus is sent what the chains are, so it has none itself
		level, change := secLevel, wasLevel != secLevel
		if e.buses[t.name] != nil {
			level = 1
		} else if need := int(math.Ceil(float64(max(to, send) * max(level, next.level) / gainSlew))); len(e.gates) > 0 && next.level != level && next.at-e.samples < int64(n)+int64(need) {
			at = int(max(0, next.at-int64(need)-e.samples))
			level = next.level
		} else if change {
			at = max(0, gateFrom-need)
		}
		to, send = to*level, send*level
		needDown := int(math.Ceil(float64(max(t.gain, t.sendGain) / gainSlew)))
		needUp := int(math.Ceil(float64(max(to, send) / gainSlew)))
		pending := len(e.gates) > 0 && next.at-e.samples < int64(n)+int64(max(needDown, needUp))
		switch {
		case gated[t.name] && pending && !next.silent[t.name]:
			// back in at the next section: up by its first frame
			at = int(max(0, next.at-int64(needUp)-e.samples))
		case gated[t.name]:
			// not in the song's section playing: neither its sound nor
			// what it sends to a bus is heard
			to, send = 0, 0
			if !wasGated[t.name] { // left out in this block: the glide as early as the block allows
				at = max(0, gateFrom-needDown)
			}
		case wasGated[t.name]:
			at = max(0, gateFrom-needUp) // back in, in this block
		case pending && next.silent[t.name]:
			// the next section leaves it out: silent by its first frame
			to, send = 0, 0
			at = int(max(0, next.at-int64(needDown)-e.samples))
		}
		if !t.gainSet { // first heard now: from where it should be, not gliding there
			t.gain, t.gainSet = to, true
		}
		if !t.sendGainSet {
			t.sendGain, t.sendGainSet = send, true
		}
		gains[t.id] = gainRamp{t.gain, to, at}
		t.gain = gains[t.id].gain(n - 1)
		sends[t.id] = gainRamp{t.sendGain, send, at}
		t.sendGain = sends[t.id].gain(n - 1)
		metered[t.id] = t.meterBuf(n)
		if t.filter.active(t.fstep) {
			t.filter.bufs(n)
			filtered[t.id] = t
		}
	}
	// Each voice's sound is made on whichever core is free, into a buffer
	// of its own, while this thread waits for the plug-ins' blocks (their
	// helpers make them on other cores meanwhile). The sounds are then
	// added up in the order of the voices, as they always were.
	if len(e.vbufs) < len(e.voices) {
		e.vbufs = append(e.vbufs, make([][]float32, len(e.voices)-len(e.vbufs))...)
		e.vlen = make([]int, len(e.vbufs))
	}
	e.renderN = n
	e.voiceJob.shared = e.sharing()
	if e.renderVoiceFn == nil {
		e.renderVoiceFn, e.pluginBlockFn = e.renderVoice, func() { e.pluginBlock(e.renderN) }
	}
	workPool.share(&e.voiceJob, len(e.voices), e.rtNow, e.pluginBlockFn, e.renderVoiceFn)
	// a chain on an SFZ instrument: its samples are its sound, made up
	// here and heard with the chain's (through its effects, in time)
	sfzByID := e.sfzChainBufs(n)
	live := e.voices[:0]
	for vi, v := range e.voices {
		vb, made := e.vbufs[vi], e.vlen[vi]
		if cb := sfzByID[v.Track]; cb != nil {
			for i := 0; i < made*2; i++ {
				cb[i] += vb[i] * 0.8 // as a voice is heard on its track
			}
			gr := gains[v.Track]
			v.Gain = gr.gain(n - 1)
			if !v.Done() {
				live = append(live, v)
			}
			continue
		}
		gr, ok := gains[v.Track]
		if !ok { // its track is gone (Stop): hold the gain while Kill fades it
			gr = gainRamp{v.Gain, v.Gain, 0}
		}
		dry := mix
		if t := filtered[v.Track]; t != nil {
			dry = t.filter.buf
		}
		mb := metered[v.Track]
		for i := 0; i < made; i++ {
			g := gr.gain(i)
			l, r := vb[i*2]*g*0.8, vb[i*2+1]*g*0.8
			dry[i*2] += l
			dry[i*2+1] += r
			if mb != nil {
				mb[i*2] += l
				mb[i*2+1] += r
			}
		}
		v.Gain = gr.gain(n - 1)
		if !v.Done() {
			live = append(live, v)
		}
	}
	e.voices = live
	e.clearBuses(n)
	taken := e.chainsThroughPlugins(chainNames, chainBufs, e.sfzOut, n)
	for _, p := range e.plugParts {
		if e.plugins == nil {
			break
		}
		if taken[p.name] {
			continue // a chain's instrument: its sound is in the chain's
		}
		out := e.plugins.Out(p.name)
		if len(out) < 2*n {
			continue
		}
		gr := gains[p.track] // a track that is gone: silence
		mb := metered[p.track]
		dry := mix
		if t := filtered[p.track]; t != nil {
			dry = t.filter.buf
		}
		for i := 0; i < n; i++ {
			g := gr.gain(i)
			g *= p.amp * 0.8
			dry[i*2] += out[i*2] * g
			dry[i*2+1] += out[i*2+1] * g
			if mb != nil {
				mb[i*2] += out[i*2] * g
				mb[i*2+1] += out[i*2+1] * g
			}
		}
	}
	for c, name := range chainNames {
		out, t := chainBufs[c], e.tracks[name]
		scale := float32(chainScale)
		if pre, ok := e.chainPre[name]; ok {
			out, scale = pre, 1 // through its plug-ins, at full scale already
		}
		// with the internal synth off, only the outputs (MIDI, OSC) play
		if t == nil || len(out) < 2*n || !e.internal {
			continue
		}
		gr := gains[t.id]
		mb := metered[t.id]
		dry := mix
		if filtered[t.id] != nil {
			dry = t.filter.buf
		}
		e.sendToBuses(e.chainPlugs[name].Sends, out, scale, n, sends[t.id])
		for i := 0; i < n; i++ {
			g := gr.gain(i)
			g *= scale
			l, r := out[i*2]*g, out[i*2+1]*g
			dry[i*2] += l
			dry[i*2+1] += r
			if mb != nil {
				mb[i*2] += l
				mb[i*2+1] += r
			}
		}
	}
	e.runBuses(mix, n, gains, metered, filtered)
	for _, t := range e.tracks {
		if mb := metered[t.id]; mb != nil {
			t.meter.block(mb, n)
			if e.levels != nil && !isOld(t.name) {
				e.levels.keep(t.name, e.samples, mb, n)
			}
		}
	}
	for _, t := range filtered {
		t.filter.run(FilterHz(t.fstep), mix, n)
	}
}

// barSamples is one bar at the current tempo.
func (e *Engine) barSamples() int64 {
	return int64(e.bar() * 60 / e.bpm * SampleRate)
}

// prune drops old step history and finished tracks that have gone quiet.
func (e *Engine) prune() {
	keep := e.samples - 3*e.barSamples()
	if len(e.lit) > 0 {
		i := 0
		for i < len(e.lit) && (e.lit[i].at < e.samples-litKeep || len(e.lit)-i > 2000) {
			i++
		}
		if i > 0 {
			e.lit = append(e.lit[:0:0], e.lit[i:]...)
		}
	}
	if e.fadeLen > 0 && e.fadeDone {
		old := false
		for _, t := range e.tracks {
			old = old || isOld(t.name)
		}
		if !old {
			e.fadeLen, e.fadeDone = 0, false
		}
	}
	if len(e.roll) > 0 {
		i := 0
		for i < len(e.roll) && (e.roll[i].End < e.samples-rollKeep*SampleRate || len(e.roll)-i > 4000) {
			i++
		}
		if i > 0 {
			e.roll = append(e.roll[:0:0], e.roll[i:]...)
		}
	}
	for name, t := range e.tracks {
		i := 0
		for i < len(t.hist) && t.hist[i].at < keep {
			i++
		}
		t.hist = t.hist[i:]
		if t.refs == 0 && t.ended >= 0 && e.samples-max(t.ended, t.lastHit) > e.barSamples() && !e.sounding(t.id) {
			delete(e.tracks, name)
		}
	}
}

// sounding reports whether any voice of track id is still playing: its track
// must stay, or the notes would lose their gain and stop dead.
func (e *Engine) sounding(id int) bool {
	if id <= 0 {
		return false
	}
	for _, v := range e.voices {
		if v.Track == id {
			return true
		}
	}
	return false
}

// StepCell is one cell of the step display.
type StepCell struct {
	On    bool
	Label byte
}

// TrackView is what the UI shows for one track (a chain, or a bus).
type TrackView struct {
	ID    int
	Name  string
	Loop  bool
	Src   string // the last sound it played
	Mute  bool
	Solo  bool
	Level float64
	Meter Meter    // what it is sending to the mix
	FX    []string // the effects it plays through, in order (// CHAIN through …)
	// Plugin is the plug-in it plays, if any, and PluginStatus how that
	// plug-in is (plugin.Ready, Pending while it loads or restarts, Failed
	// when the stand-in synth plays for it).
	Plugin       string
	PluginStatus plugin.Status
	Old          bool    // part of the old set after a mix (Name starts with OldPrefix)
	Fade         float64 // the old set's fade level now, 1 = full
	LPF          float64 // the track filter's cutoff in Hz, 0 = open
	Steps        [StepCells]StepCell
}

// View is a snapshot of the engine for the UI.
type View struct {
	Master Meter // the output, after the master mixer
	// LimiterGain is the least gain the limiter has applied lately: 1 when
	// it is not working, 0.5 when it is holding the mix down by 6 dB.
	LimiterGain float64
	Playing     bool
	BPM         float64
	Cycle       int64 // bar number from 0
	Beat        int   // 1..4
	Beats       int   // how many of them a bar has
	Phase       float64
	Tracks      []TrackView
	// Loudness is how loud the last three seconds of the output were, in
	// LUFS (loudness.Silence for none): what a song is mastered by.
	Loudness  float64
	Recording bool
	RecTime   time.Duration
	Hushed    bool
	Pending   int
	Voices    int
	Underruns int
	DropCause DropCause // why the last of them happened
	// DropLoad is the share of real time the rendering took as it
	// happened: over 1, the set needs more than there is
	DropLoad float64
}

// Snapshot captures the display state, offset by the output latency so the
// playhead matches what is audible, not what has merely been rendered.
func (e *Engine) Snapshot() View {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.view()
}

// view is Snapshot, with e.mu held.
func (e *Engine) view() View {
	v := View{Playing: e.playing, BPM: e.bpm, Hushed: e.hushed, Voices: len(e.voices), Underruns: e.underruns, DropCause: e.dropCause, DropLoad: e.dropLoad,
		Master: e.mixer.meter.view(), LimiterGain: e.mixer.heldGain}
	if v.LimiterGain == 0 { // nothing has been mixed yet
		v.LimiterGain = 1
	}
	v.Loudness = e.loud.ShortTerm()
	if e.rec != nil {
		v.Recording = true
		v.RecTime = time.Duration(e.rec.Frames()) * time.Second / SampleRate
	}
	heard := e.heardNow()
	beat := e.beatAt(heard)
	if !e.playing || beat < 0 {
		beat = 0
	}
	bar := e.bar()
	v.Beats = e.counts()
	v.Cycle = int64(beat / bar)
	v.Phase = beat/bar - float64(v.Cycle)
	v.Beat = int(v.Phase*float64(v.Beats)) + 1
	barStart := float64(v.Cycle) * bar
	var list []*track
	for _, t := range e.tracks {
		recent := t.lastHit >= 0 && heard-t.lastHit < e.barSamples()
		if t.id > 0 && ((t.loop && t.refs > 0) || recent || (t.refs > 0 && len(t.hist) > 0)) {
			list = append(list, t)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].id < list[j].id })
	for _, t := range list {
		tv := TrackView{ID: t.id, Name: t.name, Loop: t.loop, Src: t.src, Mute: t.mute, Solo: t.solo, Level: t.level,
			Old: isOld(t.name), Fade: float64(e.deckGain(t, heard)), LPF: FilterHz(t.fstep), Meter: t.meter.view()}
		cp := e.chainPlugs[t.name]
		names := cp.Effects
		if len(cp.FX) > 0 {
			names = nil
			for _, f := range cp.FX {
				switch {
				case f.Plugin != "":
					names = append(names, f.Plugin)
				case f.Duck != nil:
					names = append(names, "ducks under "+f.Key)
				default:
					names = append(names, f.FX)
				}
			}
		}
		for _, s := range cp.Sends {
			names = append(names, "→ "+s.Bus)
		}
		for _, name := range names {
			if !slices.Contains(tv.FX, name) {
				tv.FX = append(tv.FX, name)
			}
		}
		name := e.plugLast[t.id]
		if inst := e.chainPlugs[t.name].Instrument; inst != "" {
			name = inst // a chain plays it from its first note: loading shows
		}
		if name != "" {
			tv.Plugin = name
			tv.PluginStatus = plugin.Failed
			if e.plugins != nil {
				tv.PluginStatus = e.plugins.Status(name)
			}
		}
		for _, s := range t.hist {
			// a hit a sample or two before its step (Glicol's steps are
			// whole samples, the tempo's beat is not) is in that step
			cell := int((e.beatAt(s.at)-barStart)/bar*StepCells + 0.02)
			if cell >= 0 && cell < StepCells {
				tv.Steps[cell] = StepCell{On: true, Label: s.label}
			}
		}
		v.Tracks = append(v.Tracks, tv)
	}
	return v
}

// Run renders audio into write until ctx is cancelled. The scheduler ticks
// every 10 ms and keeps ~100 ms rendered ahead of the wall clock.
func (e *Engine) Run(ctx context.Context, write func([]float32) error, sinkLatency time.Duration) error {
	defer noDenormals()() // a tail dying away must not cost many times the sound
	block, every, ahead := SampleRate/100, tickEvery, lookAhead
	begin := time.Now()
	e.mu.Lock()
	e.wallBegin, e.samplesAtBegin = begin, e.samples
	if e.lowLatency {
		block, every, ahead = lowBlock, lowTick, e.lowAheadLocked()
	}
	blockBuf := make([]float32, block*2)
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.wallBegin = time.Time{}
		e.mu.Unlock()
	}()
	e.mu.Lock()
	e.sinkLate = int64(sinkLatency.Seconds() * SampleRate)
	e.sinkMiss, e.missKnown = 0, false
	heardFrom, pulledFrom, byComputer := e.heardFrom, e.pulledFrom, e.byComputer
	e.stat.devClock, e.stat.driftOK = false, false
	e.mu.Unlock()
	var clk devClock
	var short int64 // frames of silence the output made up for want of sound
	var lost int64  // of them, those that are not made up for (madeUpFor)
	// ahead of ordinary programs, where the system allows: what holds the
	// sound up is mostly this thread waiting its turn for a processor
	dropRT, rtErr := rt.Realtime(rt.Render)
	defer func() {
		dropRT()
		e.mu.Lock()
		e.rtNow, e.live = false, false // an offline render after this is neither
		e.waited.Close()
		e.mu.Unlock()
	}()
	e.mu.Lock()
	e.stat.realtime, e.stat.rtWhy = rtErr == nil, ""
	e.rtNow = rtErr == nil
	e.live = true
	if rtErr != nil {
		e.stat.rtWhy = rtErr.Error()
	}
	e.mu.Unlock()
	var written int64
	var wokeLate, behind time.Duration
	var did recent
	var last DropCause           // of the dropout the look before found
	next, looked := begin, begin // when to look, and when it last did
	for {
		next = next.Add(every)
		rt.SleepUntil(next)
		if ctx.Err() != nil {
			return nil
		}
		wokeLate = time.Since(next)
		due := next
		if wokeLate > 4*every { // held up for long: carry on from now, not in a burst
			next = time.Now()
		}
		// how far the device has got: by its own count where the output
		// can say, by the computer's clock where it cannot
		now := time.Now()
		heard := int64(now.Sub(begin).Seconds() * SampleRate)
		ranDry := false
		if pulledFrom != nil {
			if frames, sh, later, at, ok := pulledFrom(); ok {
				if !byComputer {
					clk.read(frames, at, begin)
					heard = clk.pos(now, begin)
				}
				ranDry, short = written > 0 && sh > short, sh
				lost = max(0, later-madeUpFor)
			}
		}
		taken := heard - lost // of what is written here
		want := taken + int64(ahead.Seconds()*SampleRate)
		e.mu.Lock()
		m := moment{work: e.tickWork, made: e.tickMade, wait: e.tickWait, gave: e.tickGave}
		if done := looked.Add(m.work + m.wait); done.After(due) {
			due = done
		}
		m.held, looked = max(0, now.Sub(due)), now
		m.work, m.held = m.work-e.tickQueue, m.held+e.tickQueue
		m.stopped(e.tickStop, ahead)
		e.tickWork, e.tickMade, e.tickWait, e.tickStop, e.tickQueue, e.tickGave = 0, 0, 0, 0, 0, 0
		did.add(m)
		if fell := written > 0 && written < taken; (fell || ranDry) && e.playing { // a gap while nothing plays can't be heard
			e.underruns++
			last = dropCauseOf(fell, m, ahead, e.rtNow, last)
			e.dropCause, e.dropLoad = last, did.load(ahead)
			e.stat.dropsBy[last]++
		} else {
			last = DropNone
		}
		e.mu.Unlock()
		// A set this machine cannot render in real time never lets the
		// loop sleep. At real-time priority that would starve everything
		// else of this processor, so after a second of it the priority
		// is given back.
		if written > 0 && written < taken {
			if behind += every; behind > time.Second && rtErr == nil {
				dropRT()
				dropRT, rtErr = func() {}, errFellBehind
				e.mu.Lock()
				e.stat.realtime, e.stat.rtWhy = false, rtErr.Error()
				e.rtNow = false
				e.mu.Unlock()
			}
		} else {
			behind = 0
		}
		for written < want {
			buf := e.renderInto(blockBuf)
			if err := write(buf); err != nil {
				return err
			}
			written += int64(block)
		}
		var miss int64
		var missOK bool
		from := begin
		if clk.set {
			from = clk.begin(begin)
		}
		if heardFrom != nil {
			if h, at, ok := heardFrom(); ok {
				// how far the speakers are behind the wall clock's run of
				// frames, against how far the output's guess has them
				miss, missOK = int64(at.Sub(from).Seconds()*SampleRate)-h, true
			}
		}
		e.mu.Lock()
		if clk.set {
			// the engine's frames are heard by the device's clock
			e.wallBegin = from
			e.stat.devClock = true
			e.stat.drift, e.stat.driftOK = clk.drift(now, begin)
		}
		if missOK {
			e.followMiss(miss - e.sinkGuess)
		}
		if heardFrom == nil && lost > 0 { // else sinkMiss has it: the output says what is heard
			heard = taken
			e.wallBegin = from.Add(time.Duration(lost) * time.Second / SampleRate)
		}
		e.lead = written - heard + e.sinkLate + e.sinkMiss
		if wokeLate > e.stat.wakeMax {
			e.stat.wakeMax = wokeLate
		}
		e.mu.Unlock()
	}
}

// SetSinkLatency changes how long the output is taken to need to play
// what it is given, while Run goes on: the playhead and the piano roll's
// line move by the change.
func (e *Engine) SetSinkLatency(d time.Duration) {
	e.mu.Lock()
	e.sinkLate = int64(d.Seconds() * SampleRate)
	e.mu.Unlock()
}

// SetHeardFrom gives the next Run an output that says how many of the
// frames written to it have been heard (f), and the delay it guesses it
// has (guess): the playhead then follows the sound, however far the guess
// is out. nil goes back to the guess alone.
func (e *Engine) SetHeardFrom(f func() (int64, time.Time, bool), guess time.Duration) {
	e.mu.Lock()
	e.heardFrom, e.sinkGuess = f, int64(guess.Seconds()*SampleRate)
	e.mu.Unlock()
}

// SetPulledFrom gives the next Run an output the device pulls from: f
// says how many frames the device has taken, how many of them were
// silence made up because the engine had given it none, how much later
// what the engine makes comes for it, and when it last took some. The
// device is then the clock (devclock.go). nil goes back to the computer's
// clock.
func (e *Engine) SetPulledFrom(f func() (frames, short, later int64, at time.Time, ok bool)) {
	e.mu.Lock()
	e.pulledFrom = f
	e.mu.Unlock()
}

// followMiss takes a new reading of how far the output's guess is out. A
// reading close to the last one moves it an eighth of the way, so the
// playhead does not shake with the server's answers; a jump (sound held up
// at the server, or caught up) is taken at once.
func (e *Engine) followMiss(m int64) {
	jump := int64(SampleRate / 50)
	if !e.missKnown || m-e.sinkMiss > jump || e.sinkMiss-m > jump {
		e.sinkMiss, e.missKnown = m, true
		return
	}
	e.sinkMiss += (m - e.sinkMiss) / 8
}

// OutputMiss is how much later than its own guess the output plays, as
// measured while Run goes on (0 for an output that cannot say).
func (e *Engine) OutputMiss() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	return time.Duration(e.sinkMiss) * time.Second / SampleRate
}

var errFellBehind = errors.New("given back: the engine could not keep up for a second")

// noDenormals is fpu.NoDenormals: every loop that renders begins with it.
var noDenormals = fpu.NoDenormals

func (e *Engine) heardNow() int64 { return e.samples - e.lead - e.mixLate() }

func (e *Engine) mixLate() int64 { return int64(Latency() + e.chainLate) }

// Clicks plays a short click at each of the given engine times (seconds),
// on no track, even while stopped: the output delay's tap test.
func (e *Engine) Clicks(at ...float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, t := range at {
		e.clicks = append(e.clicks, int64(math.Round(t*SampleRate)))
	}
	slices.Sort(e.clicks)
}

// startClicks starts the clicks due in this block.
func (e *Engine) startClicks(n int) {
	end := e.samples + int64(n)
	for len(e.clicks) > 0 && e.clicks[0] < end {
		off := max(0, e.clicks[0]-e.samples)
		e.clicks = e.clicks[1:]
		e.seedCtr++
		if v, err := synth.New(synth.Click, SampleRate, int(off), SampleRate/20, synth.Params{Gain: 1}, e.seedCtr); err == nil {
			v.Track = auditionTrack
			e.voices = append(e.voices, v)
		}
	}
}

// Low latency: for playing live input through, the engine renders only a
// little ahead of what is heard, in small blocks, and looks more often. It
// costs more of the processor and forgives a busy machine less, so it is
// only used with an output that is itself quick (the lowlatency one).
const (
	lowBlock = 128
	lowTick  = 2 * time.Millisecond
	lowAhead = 60 * time.Millisecond // the default buffer, 40 ms, and its margin (SetLowLatencyBuffer)
)

// lowMargin is what the engine renders beyond the output's buffer with low
// latency: enough for its own wake-ups to come late without the output
// running dry.
func lowMargin(buffer time.Duration) time.Duration { return max(2*time.Millisecond, buffer/2) }

// SetLowLatency chooses how far ahead the next Run renders: a tenth of a
// second (safe everywhere), or, low, the low-latency buffer and a margin.
func (e *Engine) SetLowLatency(low bool) {
	e.mu.Lock()
	e.lowLatency = low
	e.mu.Unlock()
}

// SetLowLatencyBuffer sets how far ahead of what is heard the engine
// renders with low latency: buffer, the output's own, and a margin over it
// for the render to wake late. 0 is the default.
func (e *Engine) SetLowLatencyBuffer(buffer time.Duration) {
	e.mu.Lock()
	e.lowAheadBy = 0
	if buffer > 0 {
		e.lowAheadBy = buffer + lowMargin(buffer)
	}
	e.mu.Unlock()
}

// Ahead is how far ahead of what is heard the engine makes its sound:
// what is asked of it now is heard that much later.
func (e *Engine) Ahead() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.lowLatency {
		return e.lowAheadLocked()
	}
	return lookAhead
}

func (e *Engine) lowAheadLocked() time.Duration {
	if e.lowAheadSet > 0 {
		return e.lowAheadSet
	}
	if e.lowAheadBy > 0 {
		return e.lowAheadBy
	}
	return lowAhead
}

// RunAhead is how far ahead of what is heard the engine renders.
func (e *Engine) RunAhead() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.lowLatency {
		return e.lowAheadLocked()
	}
	return lookAhead
}

// RenderOffline renders seconds of audio without a device. Before each block,
// feed is asked to schedule everything due up to the given time, so code can
// run in lockstep with rendering.
func (e *Engine) RenderOffline(seconds float64, feed func(until float64) error, write func([]float32) error) error {
	defer noDenormals()()
	e.offline.Store(true)
	defer e.offline.Store(false)
	e.Play()
	// the limiter delays everything by its look-ahead; a file starts that
	// much later, so each sound lands on its own sample
	skip := int64(Latency())
	total := int64(seconds*SampleRate) + skip
	var buf []float32
	for done := int64(0); done < total; {
		n := int64(SampleRate / 100)
		if total-done < n {
			n = total - done
		}
		if feed != nil {
			if err := feed(float64(e.clockSamples()+n)/SampleRate + 0.05); err != nil {
				return err
			}
		}
		if cap(buf) < int(n)*2 {
			buf = make([]float32, int(n)*2)
		}
		out := e.renderInto(buf[:n*2])
		if skip > 0 {
			k := min(skip, n)
			out, skip = out[2*k:], skip-k
		}
		if len(out) > 0 {
			if err := write(out); err != nil {
				return err
			}
		}
		done += n
	}
	return nil
}

func (e *Engine) clockSamples() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.samples
}

// ---- piano roll ----------------------------------------------------------------

// rollKeep is how many seconds of notes the piano roll remembers.
const rollKeep = 30

// RollNote is one note for the piano roll. Pitched notes have Note > 0;
// drums and samples have Drum set instead.
type RollNote struct {
	At, End int64 // samples
	Note    float64
	Drum    string
	Track   int // track number (for colour)
	Name    string
	Muted   bool
	// Alt marks a note that begins where its loop's note before it ends
	// (for a drum, that drum's hit before it), when that one is not
	// marked: the roll draws it in a second shade, so that notes played
	// end to end show as separate notes.
	Alt bool
	// Level is how hard the note is played, above 0 and up to 1, where
	// the set says (0: it does not).
	Level float64

	voice string // what played a chain's note: its next note ends it
}

func rollNote(h Hit, t *track) RollNote {
	n := RollNote{At: h.At, Track: t.id, Name: t.name, Muted: t.mute}
	if h.Params.Note > 0 { // a note: an instrument's, or a plug-in's
		n.Note = h.Params.Note
		n.End = h.At + int64(h.Gate) + int64(math.Max(h.Params.Release, 0.03)*SampleRate)
	} else {
		n.Drum = h.Word
		if i := strings.IndexByte(n.Drum, ':'); i > 0 && !strings.HasPrefix(n.Drum, "tom") {
			n.Drum = n.Drum[:i]
		}
		n.End = h.At + SampleRate/20
	}
	return n
}

// RollView is what the piano roll needs: notes around the audible moment and
// how to turn samples into beats.
type RollView struct {
	Now            int64   // the sample being heard
	Beat           float64 // beats since play at Now
	SamplesPerBeat float64
	Playing        bool
	Notes          []RollNote
	// Span is what the loops still here have played since the set was last
	// run as a whole: the roll is laid out from it, so it stays put while
	// notes come and go from view.
	Span RollSpan
}

// Roll returns notes from pastBeats before the audible moment to futureBeats
// after it (notes are scheduled slightly ahead, so a few are still to come).
func (e *Engine) Roll(pastBeats, futureBeats float64) RollView {
	e.mu.Lock()
	defer e.mu.Unlock()
	spb := 60 / e.bpm * SampleRate
	now := e.heardNow()
	v := RollView{Now: now, SamplesPerBeat: spb, Playing: e.playing}
	if e.playing {
		v.Beat = e.beatAt(now)
	}
	from, to := now-int64(pastBeats*spb), now+int64(futureBeats*spb)
	for _, n := range e.roll {
		if n.End >= from && n.At <= to {
			v.Notes = append(v.Notes, n)
		}
	}
	for _, t := range e.tracks {
		v.Span.Merge(t.span)
	}
	// notes already scheduled that the engine hasn't started yet
	queued := map[*track]map[string]rollTouch{}
	for _, h := range e.queue {
		if h.At > to {
			break
		}
		t := e.track(h.Track)
		if n := rollNote(h, t); t.id > 0 && !n.rest() {
			// shaded as it will be when it starts: from the track's last
			// note on, through the notes queued before it
			if queued[t] == nil {
				queued[t] = maps.Clone(t.touch)
				if queued[t] == nil {
					queued[t] = map[string]rollTouch{}
				}
			}
			n.shade(queued[t], spb)
			v.Notes = append(v.Notes, n)
		}
	}
	return v
}
