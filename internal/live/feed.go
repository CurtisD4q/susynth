package live

import (
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// feed is the Glicol that is heard, as the engine sees it: an
// engine.ChainFeed. Everything Glicol does happens on the thread that
// renders, inside Chains; the rest of the program only leaves word here of
// what it should do with the next block.
type feed struct {
	mu sync.Mutex
	in atomic.Pointer[language] // of the sets it plays (Seq.in)
	// Glicol: one engine, and more beside it on other cores for a set
	// with more chains than one can play. nil until Glicol has started.
	vm *runner.Pool

	on      bool  // playing
	startAt int64 // the sample Glicol's clock starts on (0: the next block)
	// again, when set, has Glicol begin afresh on a sample: a song's
	// section with a tempo of its own (restartOn)
	again *restart
	// barOnce: the code waiting is to be taken in on Glicol's bar line,
	// whatever waitBar says (a section in another key begins on the bar)
	barOnce  bool
	joined   [][]float32       // the chains of a block Glicol begins afresh in
	byHand   [][2]float64      // notes played by hand, and how loud, for the next block
	handAt   time.Time         // when the first of them was played
	handWait time.Duration     // how long the last of them waited for its block
	clear    bool              // forget the code and start the clock again, before the next block
	code     runner.Prepared   // new code for the next block
	parts    []string          // that code, as each engine is to have it (Runner.Split)
	rename   map[string]string // chains renamed by that code: their sound until it is in
	back     runner.Places     // where that code's places were written (its ##...# moved them)
	samples  []sample          // the samples it names
	order    []string
	bpm      float64
	bar      float64 // a bar's beats: bpm is Glicol's, which makes its bar of four that long
	sentBPM  float64
	waitBar  bool
	sentBar  bool
	sentAny  bool

	err      error        // Glicol itself failed
	silenced int64        // samples that were not numbers, not yet reported
	said     []lang.Event // what the language said as it played, not yet reported
	seen     int64
	timing   Timing

	names []string
	bufs  [][]float32
	notes []engine.ChainNote // the notes that start in the last Chains' frames
	// what the set sends in those frames, the MIDI notes it has begun and not ended, by
	// channel and key, with the chain each is of, and whether it has sent any MIDI
	sent    []engine.ChainSent
	held    map[heldNote]bool
	ownMIDI bool
	lead    int  // the frame of the block that what is made next begins on
	owes    bool // what began those is gone: they are to be ended
	// input waiting for Glicol's ~input, interleaved stereo: the engine
	// adds each block's, Glicol takes a block of its own at a time
	input []float32
	// numbers to set in nodes while they play (Send), and what went wrong
	// with the last that could not be set
	sends    []send
	sendErr  string
	sendErrs int

	// record, when set, is given each block's notes and the sample the
	// block starts on (a render that collects them)
	record func(at int64, notes []engine.ChainNote)
	whole  bool        // record is given every note Glicol played, those of oldNotes too
	pad    [][]float32 // the chains of a block Glicol starts part-way through

	// lighting the code as it plays: where each heard chain's seq steps
	// are written, for the code Glicol plays (and for the code given it,
	// until that is taken in), the run each came from, Glicol's clock and
	// the frame each chain's seq started counting from
	clock     int64
	steps     map[string]lang.Steps
	run       int
	nextSteps map[string]lang.Steps
	nextRun   int
	nextAt    int64 // the frame of Glicol's clock the next code is taken in on
	codeRun   int   // the run of the code left for the next block
	codeSet   int   // and the set it is of
	set       int   // the set that code left from here on is of (ofSet)
	// The steps of code are made before the thread that renders needs
	// them (a language in a module cannot be asked there): with the code
	// when it is left for the next block, at the tempo the feed has then
	// (codeSteps, codeStepsBPM), and again if the tempo changes before
	// the code is taken in (resteps). took is the code last taken in,
	// the tempo it was taken in at and the tempo its steps were made
	// for: where those differ, resteps puts the steps right.
	codeSteps    map[string]lang.Steps
	codeStepsBPM float64
	took         runner.Prepared
	tookBack     runner.Places
	tookBPM      float64
	tookStepsBPM float64
	tookNext     bool // its steps are still nextSteps: not yet the ones lit
	anchors      map[string]int64
	// renamed are chains that play under new names until the code that
	// names them so is taken in (renameSteps): the old name by the new
	renamed map[string]string
	// clockAt is the engine's sample that Glicol's clock is at clock: the
	// end of the last block made (0: none yet), for the forecast
	clockAt int64
	// what the forecast reads, without f.mu (which a block's making
	// holds): the steps and where each chain's count began, remade when
	// they change, and beside them the tempo, how far the engine's clock
	// is ahead of Glicol's, and whether there is anything to forecast
	plan      atomic.Pointer[plan]
	planBPM   atomic.Uint64 // a float64's bits
	planAhead atomic.Int64
	planReady atomic.Bool

	// tracks is the track each part the engine may give is heard on
	// (trackName), found when the code is left: the language is asked
	// for it, and the thread that renders may not ask. strange are the
	// parts the engine gave that are not there, to be found at the next
	// tick; until then each is heard under its own name.
	tracks  atomic.Pointer[map[string]string]
	strange []string
	// beat is the engine's at the block that is made, and beatBPM its tempo (TakeBeat)
	beat, beatBPM float64
	// moving: the tempo was another at the last tick than the one before
	moving bool
}

// newFeed is a feed of sets in a language, at a tempo.
func newFeed(in language, bpm float64) *feed {
	f := &feed{bpm: bpm, waitBar: true}
	f.in.Store(&in)
	return f
}

// plan is the seqs Glicol plays now: each chain's steps, and the frame of
// Glicol's clock its count began on. It is not changed once made.
type plan struct {
	steps   map[string]lang.Steps
	anchors map[string]int64
}

// publish gives the forecast the feed as it is now. f.mu is held.
func (f *feed) publish() {
	f.planBPM.Store(math.Float64bits(f.sentBPM))
	f.planAhead.Store(f.clockAt - f.clock)
	f.planReady.Store(f.on && f.clockAt != 0 && f.sentBPM > 0 && len(f.steps) > 0)
}

// publishPlan gives the forecast the steps, when they have changed. f.mu
// is held.
func (f *feed) publishPlan() {
	if len(f.steps) == 0 {
		f.plan.Store(nil)
		return
	}
	p := &plan{steps: maps.Clone(f.steps), anchors: make(map[string]int64, len(f.steps))}
	for _, was := range f.renamed {
		if f.renamed[was] == "" {
			delete(p.steps, was) // its notes are given under its new name alone
		}
	}
	for name := range p.steps {
		p.anchors[name] = f.anchors[name]
	}
	f.plan.Store(p)
}

func (f *feed) setVM(vm *runner.Pool) {
	f.mu.Lock()
	had := f.vm
	f.vm, f.sentAny, f.seen, f.err, f.ownMIDI = vm, false, 0, nil, false
	f.owes = len(f.held) > 0
	if vm != nil {
		vm.SetInput(f.takeBlock) // called inside Chains, with f.mu held
	}
	f.mu.Unlock()
	if had != nil {
		had.Close() // the thread that renders does not wait for this
	}
}

// forAFile tells the engines that nobody hears the sound as it is made: a
// language that is asked for its notes is waited for.
func (f *feed) forAFile() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.vm != nil {
		f.vm.Unheard(true)
	}
}

// take gives the engines there are, and leaves none.
func (f *feed) take() *runner.Pool {
	f.mu.Lock()
	defer f.mu.Unlock()
	vm := f.vm
	f.vm = nil
	return vm
}

// lang is the language of the sets it plays.
func (f *feed) lang() language { return *f.in.Load() }

// speak has it play sets in another language from here on, by the engines
// vm, and gives those it had. It is not playing, and nothing is kept of what
// it played: names, and numbers on their way to a part, are the old
// language's.
func (f *feed) speak(in language, vm *runner.Pool) (was *runner.Pool) {
	was = f.take()
	f.mu.Lock()
	f.in.Store(&in)
	f.tracks.Store(nil)
	f.order, f.strange, f.sends, f.sendErr, f.sendErrs = nil, nil, f.sends[:0], "", 0
	f.code, f.parts, f.samples, f.rename, f.back, f.codeSteps = nil, nil, nil, nil, nil, nil
	f.took, f.tookBack, f.tookNext = nil, nil, false
	f.steps, f.nextSteps, f.anchors, f.renamed, f.barOnce, f.again = nil, nil, nil, nil, false, nil
	f.publishPlan()
	f.mu.Unlock()
	f.setVM(vm)
	return was
}

// engines is how many engines there are, and how many have code to play.
func (f *feed) engines() (have, busy int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.vm == nil {
		return 0, 0
	}
	return f.vm.Engines()
}

// namesSample reports whether code may play the sample: its name is in it.
func namesSample(code, name string) bool {
	return strings.Contains(code, name)
}

// maxInput is the most input kept waiting, in frames: more than that
// means Glicol is not taking it, and the oldest goes.
const maxInput = 4096

// TakeInput is engine.InputTaker: this block's live input, before Chains.
func (f *feed) TakeInput(in []float32) {
	f.mu.Lock()
	f.input = append(f.input, in...)
	if over := len(f.input) - 2*maxInput; over > 0 {
		f.input = append(f.input[:0], f.input[over:]...)
	}
	f.mu.Unlock()
}

// takeBlock gives Glicol one block of input, silence for what has not come.
// f.mu is held.
func (f *feed) takeBlock(dst []float32) {
	n := copy(dst, f.input)
	clear(dst[n:])
	f.input = append(f.input[:0], f.input[n:]...)
}

// send is a number to set in a node while it plays.
type send struct {
	chain       string
	node, param int
	value       float64
}

// maxSends is how many numbers can wait for the next block.
const maxSends = 256

// send leaves a number to set in a node with the next block. Nothing
// happens when Glicol is not playing.
func (f *feed) send(s send) {
	f.mu.Lock()
	if f.on && len(f.sends) < maxSends {
		f.sends = append(f.sends, s)
	}
	f.mu.Unlock()
}

// takeSendErr is what went wrong with the numbers that could not be set
// since it was last asked, and how many there were.
func (f *feed) takeSendErr() (string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, n := f.sendErr, f.sendErrs
	f.sendErr, f.sendErrs = "", 0
	return e, n
}

func (f *feed) close() {
	f.mu.Lock()
	if f.vm != nil {
		f.vm.Close()
		f.vm = nil
	}
	f.on = false
	f.publish()
	f.mu.Unlock()
}

// TakeBeat is engine.BeatTaker: the beat at the first frame of the block to come, and the tempo.
func (f *feed) TakeBeat(beat, bpm float64) {
	f.mu.Lock()
	f.beat, f.beatBPM = beat, bpm
	f.mu.Unlock()
}

// barFor is the bar that the tempo given to the language goes by. Glicol counts in bars
// of four beats, and is given a tempo that makes one as long as the set's bar. A language
// of notes is given the tempo as it is written: only susynth's own bars are of another
// length.
func (f *feed) barFor(bar float64) float64 {
	if in := f.lang(); in.Runner != nil && in.Reader().Describe().Kind == lang.Notes {
		return 4
	}
	return bar
}

func (f *feed) setBPM(bpm, bar float64) {
	bar = f.barFor(bar)
	f.mu.Lock()
	was := f.bpm
	f.bpm, f.bar = bpm*4/bar, bar
	// a tempo that moves at tick after tick (a Link session's, swept) is
	// waited out: the steps of code that waits are made for the first of
	// its tempos and for the one it comes to rest at, and if the code is
	// taken in between, for the one it was taken in at
	swept := f.moving && f.bpm != was
	f.moving = f.bpm != was
	strange := f.strange
	f.strange = nil
	f.mu.Unlock()
	f.learn(strange)
	f.resteps(!swept)
}

// resteps makes again the steps that were made for another tempo than
// the one they are for: those of the code left for the next block, when
// the tempo has changed since, and those of the code last taken in, when
// it was taken in before its steps could be made again. It is called from
// the thread that changed the tempo or left the code, never from the one
// that renders, which only takes steps that are made. waiting is false
// when the code left for the next block is to be let be for now.
func (f *feed) resteps(waitingToo bool) {
	for {
		f.mu.Lock()
		var code runner.Prepared
		var back runner.Places
		var bpm float64
		waiting := false
		switch {
		case waitingToo && f.code != nil && f.codeStepsBPM != f.bpm:
			code, back, bpm, waiting = f.code, f.back, f.bpm, true
		case f.took != nil && f.tookStepsBPM != f.tookBPM:
			code, back, bpm = f.took, f.tookBack, f.tookBPM
		default:
			f.mu.Unlock()
			return
		}
		f.mu.Unlock()
		steps := stepsBack(code.Steps(bpm), back)
		f.mu.Lock()
		switch {
		case waiting && f.code == code:
			f.codeSteps, f.codeStepsBPM = steps, bpm
		case !waiting && f.took == code && f.tookBPM == bpm:
			f.tookStepsBPM = bpm
			if f.tookNext && f.nextSteps != nil {
				f.nextSteps = steps
			} else if f.steps != nil {
				f.steps = steps
				f.publishPlan()
			}
		case waiting && f.took == code && f.tookBPM == bpm && f.tookStepsBPM != bpm:
			// taken in while its steps were being made: they are these
			f.tookStepsBPM = bpm
			if f.tookNext && f.nextSteps != nil {
				f.nextSteps = steps
			} else if f.steps != nil {
				f.steps = steps
				f.publishPlan()
			}
		}
		f.mu.Unlock()
	}
}

func (f *feed) setWaitBar(wait bool) {
	f.mu.Lock()
	f.waitBar = wait
	f.mu.Unlock()
}

// ofSet says which set the code that is left from here on is of (runner.Setter).
func (f *feed) ofSet(set int) {
	f.mu.Lock()
	f.set = set
	f.mu.Unlock()
}

// setCodeRenaming is setCode for code that renames chains that play now
// (a set being mixed out): until it is taken in, from's sound is to's.
// run is the run the code came from, for lighting it as it plays.
// parts is the code as each engine is to have it (Runner.Split).
func (f *feed) setCodeRenaming(code runner.Prepared, parts []string, samples []sample, rename map[string]string, run int, back runner.Places) {
	f.setOrder(code.Code())
	f.mu.Lock()
	bpm := f.bpm
	f.mu.Unlock()
	steps := stepsBack(code.Steps(bpm), back) // made here, for the thread that renders to take
	f.mu.Lock()
	f.code, f.parts, f.samples, f.rename, f.codeRun, f.codeSet, f.back = code, parts, samples, rename, run, f.set, back
	f.codeSteps, f.codeStepsBPM = steps, bpm
	f.mu.Unlock()
	f.resteps(true) // the tempo may have changed meanwhile
}

// setOrder has the tracks in the order code has its chains.
func (f *feed) setOrder(code string) {
	order := f.lang().heardOf(code)
	f.learn(order)
	for i, n := range order {
		order[i] = f.track(n)
	}
	f.mu.Lock()
	f.order = order
	f.mu.Unlock()
}

// maxTracks is how many parts' tracks are kept: more than any set has.
const maxTracks = 4096

// learn finds the tracks parts are heard on, for track to give. It asks
// the language, so it is not called by the thread that renders, nor with
// f.mu held.
func (f *feed) learn(parts []string) {
	had := f.tracks.Load()
	var now map[string]string
	for _, n := range parts {
		if had != nil {
			if _, ok := (*had)[n]; ok {
				continue
			}
		}
		if now == nil {
			now = map[string]string{}
		}
		now[n] = f.lang().trackName(n)
	}
	if now == nil {
		return
	}
	if had != nil && len(*had) < maxTracks {
		for n, t := range *had { // the parts that play until the new code is in
			now[n] = t
		}
	}
	f.tracks.Store(&now)
}

// known is trackName from what learn found: a lookup, for any thread. A
// part that was not looked for is its own name; ok is false. track is that
// name alone.
func (f *feed) known(part string) (track string, ok bool) {
	if t := f.tracks.Load(); t != nil {
		track, ok = (*t)[part]
	}
	if !ok {
		return part, false
	}
	return track, true
}

func (f *feed) track(part string) string {
	t, _ := f.known(part)
	return t
}

// heardAs is track for the thread that renders, f.mu held: a part that
// was not looked for is, at the next tick.
func (f *feed) heardAs(part string) string {
	t, ok := f.known(part)
	if !ok && len(f.strange) < maxTracks && !slices.Contains(f.strange, part) {
		f.strange = append(f.strange, part)
	}
	return t
}

// trackName is the track a chain is heard on: its name, or for a chain of a
// set being mixed out (Runner.WithOld) the engine's name for an old track.
// It asks the language: never on the thread that renders (feed.track).
func (in language) trackName(chain string) string {
	if n, ok := in.OldPart(chain); ok {
		return engine.OldPrefix + n
	}
	return chain
}

// restart is Glicol beginning afresh on a sample of the engine's clock:
// its clock at zero, at a tempo, with code.
type restart struct {
	at      int64
	bpm     float64
	bar     float64 // a bar's beats
	code    runner.Prepared
	parts   []string
	samples []sample
	run     int
	back    runner.Places
	steps   map[string]lang.Steps // the code's steps at bpm, made by restartOn
	set     int                   // the set the code is of, from ofSet
}

// restartOn has Glicol begin afresh on sample r.at, to the frame: what it
// plays until then is as it was, and from there it plays r.code at r.bpm
// from the top of its clock, so that sample is a bar line of the new tempo
// (Glicol counts its bars from the top of its clock, at the tempo it has,
// and a tempo changed as it plays leaves its seqs part-way through a bar).
// nil takes back one not yet made.
func (f *feed) restartOn(r *restart) {
	if r != nil {
		r.bar = f.barFor(r.bar)
	}
	if r != nil && r.code != nil {
		r.steps = stepsBack(r.code.Steps(r.bpm*4/r.bar), r.back)
	}
	f.mu.Lock()
	if r != nil {
		r.set = f.set
	}
	f.again = r
	f.mu.Unlock()
}

// liveNote plays a MIDI note by hand on the chains the code has voices
// for (glicol.Voiced), from the next block.
func (f *feed) liveNote(note, level float64) {
	f.mu.Lock()
	if len(f.byHand) < 32 {
		if len(f.byHand) == 0 {
			f.handAt = time.Now()
		}
		f.byHand = append(f.byHand, [2]float64{note, level})
	}
	f.mu.Unlock()
}

// liveWait is how long the last note played by hand waited for the block
// that took it.
func (f *feed) liveWait() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.handWait
}

// liveBuses is how many notes played by hand Glicol can sound at once.
func (f *feed) liveBuses() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.vm == nil {
		return 0
	}
	return f.vm.HandVoices()
}

// setCodeAtBar is setCode for code Glicol is to take in on its next bar
// line whatever waitBar says.
func (f *feed) setCodeAtBar(code runner.Prepared, parts []string, samples []sample, run int, back runner.Places) {
	f.setCodeRenaming(code, parts, samples, nil, run, back)
	f.atBar()
}

// atBar has the code just set taken in on Glicol's next bar line.
func (f *feed) atBar() {
	f.mu.Lock()
	f.barOnce = f.code != nil
	f.mu.Unlock()
}

// start begins playing with the next block, from the top of Glicol's
// clock. It is also what engine.PlayThen calls, with the engine locked (as
// Chains is called), so the two clocks start on the same sample.
func (f *feed) start() { f.startOn(0) }

// startOn begins playing on sample at of the engine's clock (0: the next
// block), from the top of Glicol's: silence until then.
func (f *feed) startOn(at int64) {
	f.mu.Lock()
	if !f.on {
		f.on, f.clear, f.startAt = true, true, at
	}
	f.mu.Unlock()
}

func (f *feed) stop() {
	f.mu.Lock()
	f.on, f.code = false, nil
	f.owes = false
	clear(f.held) // the outputs are told to end what sounds (engine.KindPanic)
	f.publish()
	f.byHand = f.byHand[:0] // a note played while it stops is not kept for the next start
	f.again = nil
	f.mu.Unlock()
}

func (f *feed) takeErr() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	err := f.err
	f.err = nil
	return err
}

// takeSaid is what the language said as it played, since the last asking.
func (f *feed) takeSaid() []lang.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	said := f.said
	f.said = nil
	return said
}

func (f *feed) takeSilenced() int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := f.silenced
	f.silenced = 0
	return n
}

func (f *feed) takeTiming() Timing {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.timing
	f.timing = Timing{}
	return t
}

// Chains is engine.ChainFeed: the n frames from sample at of every heard
// chain.
func (f *feed) Chains(at int64, n int) ([]string, [][]float32) {
	f.mu.Lock()
	defer f.mu.Unlock()
	defer f.publish()
	f.notes, f.sent = f.notes[:0], f.sent[:0]
	f.payOwed(0)
	if f.vm == nil || !f.on || f.startAt >= at+int64(n) {
		return nil, nil
	}
	// the block Glicol starts in: silence before its first sample
	lead := 0
	if f.startAt > at {
		lead = int(f.startAt - at)
	}
	f.startAt = 0
	began := time.Now()
	// Glicol begins afresh part-way through this block: the frames before
	// are made first, and kept
	var before map[string][]float32
	line, old := n+2*engine.OnTheLine, -1 // the frame of this block Glicol is stopped on, and its notes until then
	if f.again != nil {
		line = int(min(f.again.at-at, int64(line)))
	}
	if r := f.again; r != nil && lead == 0 && r.at < at+int64(n) {
		f.again = nil
		if k := int(r.at - at); k > 0 {
			f.lead = 0
			if f.prepare() == nil {
				if blk, err := f.vm.Render(k); err == nil {
					before = make(map[string][]float32, len(blk.Parts))
					for i, name := range blk.Parts {
						before[name] = slices.Clone(blk.Sound[i])
					}
					f.takeSent(blk.Sent, 0)
					f.takeNotes(blk.Notes, 0)
					f.clock += int64(k)
				}
			}
			lead = k
		}
		old = len(f.notes)
		f.clear, f.bpm, f.bar, f.barOnce = true, r.bpm*4/r.bar, r.bar, false
		f.code, f.parts, f.samples, f.rename, f.codeRun, f.codeSet, f.back = r.code, r.parts, r.samples, nil, r.run, r.set, r.back
		f.codeSteps, f.codeStepsBPM = r.steps, f.bpm
	}
	f.lead = lead
	err := f.prepare()
	took := time.Since(began)
	f.timing.TakeMax = max(f.timing.TakeMax, took)
	var names []string
	var bufs [][]float32
	var played []lang.Note
	var sent []lang.Sent
	if err == nil {
		var blk lang.Block
		blk, err = f.vm.Render(n - lead)
		names, bufs, played, sent = blk.Parts, blk.Sound, blk.Notes, blk.Sent
	}
	if err == nil && before != nil {
		bufs = f.join(names, bufs, before, lead, n)
	} else if err == nil && lead > 0 {
		bufs = f.padFront(bufs, lead, n)
	}
	if err != nil {
		// Glicol failed and cannot go on. The sound stops here; the
		// sequencer starts another Glicol.
		f.err, f.on, f.code = err, false, nil
		f.timing.Crashes++
		return nil, nil
	}
	f.timing.Blocks++
	f.timing.BlockMax = max(f.timing.BlockMax, time.Since(began)-took)
	if nn := f.vm.NotNumbers(); nn != f.seen {
		f.silenced += nn - f.seen
		f.seen = nn
	}
	if said := f.vm.Said(); len(said) > 0 {
		f.said = append(f.said, said...)
	}
	f.takeSent(sent, lead)
	f.takeNotes(played, lead)
	if old < 0 { // it goes on through all of this block
		old = len(f.notes)
	}
	f.clock += int64(n - lead)
	f.clockAt = at + int64(n)
	if f.record != nil && len(f.notes) > 0 && f.whole {
		f.record(at, f.notes)
	}
	f.oldNotes(old, line)
	if f.record != nil && len(f.notes) > 0 && !f.whole {
		f.record(at, f.notes)
	}
	for i, n := range names {
		names[i] = f.heardAs(n) // the VM's own slice, written again next block
	}
	// Glicol gives the chains by name; the tracks follow the code.
	f.names, f.bufs = f.names[:0], f.bufs[:0]
	for _, want := range f.order {
		if i := slices.Index(names, want); i >= 0 {
			f.names, f.bufs = append(f.names, want), append(f.bufs, bufs[i])
		}
	}
	for i, name := range names {
		if !slices.Contains(f.order, name) {
			f.names, f.bufs = append(f.names, name), append(f.bufs, bufs[i])
		}
	}
	return f.names, f.bufs
}

// heldNote is a MIDI note that a chain began.
type heldNote struct {
	chain        string
	channel, key int
}

// takeSent adds what the set sends in the frames that were just made, which begin lead frames
// into the block. f.mu is held.
func (f *feed) takeSent(sent []lang.Sent, lead int) {
	for _, s := range sent {
		if s.Event.Kind == lang.EventMIDI {
			f.ownMIDI = true
		}
		chain := f.heardAs(s.Event.Part)
		if ch, key, ok := s.Event.NoteOn(); ok {
			if f.held == nil {
				f.held = map[heldNote]bool{}
			}
			f.held[heldNote{chain, ch, key}] = true
		} else if ch, key, ok := s.Event.NoteOff(); ok {
			delete(f.held, heldNote{chain, ch, key})
		}
		f.sent = append(f.sent, engine.ChainSent{Chain: chain, Frame: lead + s.Frame, Event: s.Event})
	}
}

// payOwed ends the MIDI notes of a language that is gone, or begins afresh, at a frame of
// the block. f.mu is held.
func (f *feed) payOwed(frame int) {
	if !f.owes {
		return
	}
	f.owes = false
	for k := range f.held {
		f.sent = append(f.sent, engine.ChainSent{Chain: k.chain, Frame: frame, Event: lang.Event{Kind: lang.EventMIDI, Bytes: []int{0x80 | k.channel, k.key, 0}}})
	}
	clear(f.held)
}

// Sent is engine.SentFeed.
func (f *feed) Sent() []engine.ChainSent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sent
}

// takeNotes adds the notes of the frames Glicol has just made to the
// block's, those frames beginning lead frames into it.
func (f *feed) takeNotes(played []lang.Note, lead int) {
	for _, nt := range played {
		cn := engine.ChainNote{Chain: f.heardAs(nt.Part), Frame: lead + nt.Frame, Note: nt.Pitch, Voice: nt.Voice, Length: nt.Length}
		cn.Drum, cn.Shown, cn.Level = setsName(nt.Drum), setsName(nt.Shown), nt.Level
		cn.Sounded, cn.OwnMIDI = nt.Sounded, f.ownMIDI
		f.light(&cn, nt.Part, f.clock+int64(nt.Frame))
		f.notes = append(f.notes, cn)
	}
}

// oldNotes takes out of the block's first old notes those on the bar line at
// frame line, which Glicol begins afresh on: they are the first of the bar
// after it, and it plays that bar's anew, at its own tempo and in its own key
// and chords. Its clock can come to the line a frame before the engine's
// does. Its synths are cut there, and what a chain plays in place of one
// (a plug-in, a sampled instrument, the voice) would hold both notes.
func (f *feed) oldNotes(old, line int) {
	i := -1
	f.notes = slices.DeleteFunc(f.notes, func(cn engine.ChainNote) bool {
		i++
		return i < old && cn.Frame+engine.OnTheLine >= line
	})
}

// join is the chains of a block of n frames that Glicol began afresh in,
// lead frames in: each chain's frames from before, then those it has now.
func (f *feed) join(names []string, bufs [][]float32, before map[string][]float32, lead, n int) [][]float32 {
	for len(f.joined) < len(bufs) {
		f.joined = append(f.joined, nil)
	}
	for c, b := range bufs {
		p := f.joined[c]
		if cap(p) < 2*n {
			p = make([]float32, 2*n)
		}
		p = p[:2*n]
		clear(p[:2*lead])
		if c < len(names) {
			copy(p[:2*lead], before[names[c]])
		}
		copy(p[2*lead:], b)
		f.joined[c] = p
	}
	return f.joined[:len(bufs)]
}

// Notes is engine.NoteFeed: the notes that start in the frames the last
// Chains call gave. The engine calls it straight after Chains.
func (f *feed) Notes() []engine.ChainNote {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.notes
}

// takenAt is the frame of Glicol's clock that code given it now is taken
// in on: the start of the next block it makes or, when changes wait for the
// bar, of the block that reaches the bar line from then, as it ends or
// before (gl_process has the same sum). A chain new in the code begins
// there, a block before the bar line or less.
func (f *feed) takenAt() int64 {
	const block = 128 // frames: Glicol's
	at := f.clock + int64(f.vm.Pending())
	if f.sentBar && f.sentBPM > 0 && at > 0 {
		if bar := int64(240 / float32(f.sentBPM) * engine.SampleRate); bar > 0 {
			line := (at + bar - 1) / bar * bar
			at = max(at, (line+block-1)/block*block-block)
		}
	}
	return at
}

// takeSteps makes the code given Glicol the one lit, from the frame it is
// taken in on. A chain new in it starts its seq's count there.
func (f *feed) takeSteps(at int64) {
	if f.nextSteps == nil || at < f.nextAt {
		return
	}
	if f.anchors == nil {
		f.anchors = map[string]int64{}
	}
	for name := range f.nextSteps {
		if was, had := f.steps[name]; !had || was.Fresh != f.nextSteps[name].Fresh || f.renamed[name] != "" {
			f.anchors[name] = f.nextAt
		}
	}
	for name := range f.anchors {
		if _, has := f.nextSteps[name]; !has {
			delete(f.anchors, name)
		}
	}
	f.steps, f.run, f.nextSteps, f.tookNext, f.renamed = f.nextSteps, f.nextRun, nil, false, nil
	f.publishPlan()
}

// renameSteps has the steps of chains that play be those of the names their
// sound and their notes are given under from now until the code that
// renames them is taken in, when they begin anew.
func (f *feed) renameSteps(names map[string]string) {
	f.steps, f.renamed = maps.Clone(f.steps), map[string]string{} // the map may be another's still
	for from, to := range names {
		st, has := f.steps[from]
		if !has {
			continue
		}
		f.steps[to], f.renamed[to] = st, from
		if at, has := f.anchors[from]; has {
			f.anchors[to] = at
		}
	}
	f.publishPlan()
}

// lightTol is how far from its step, in frames, a note may fall and still
// be that step's: Glicol finds a step by whole frames, and falls behind one
// that is no whole frame by some thirty of them over a song. A note that is
// no step's is played with no level or length of its own, so one missed is
// heard: too loud. It is a millisecond, a fifth of the closest two steps are.
const lightTol = engine.SampleRate / 1000

// realBPM is the set's tempo: Glicol's own makes its bar of four beats as
// long as the set's.
func (f *feed) realBPM() float64 {
	if f.bar <= 0 {
		return f.sentBPM
	}
	return f.sentBPM * f.bar / 4
}

// light says where a chain's note is written: the seq step that played
// it, or else the chain's name. A note no step of the code can have played
// (its seq restarted out of step with the clock, or the tempo changed)
// lights the name.
func (f *feed) light(cn *engine.ChainNote, chain string, at int64) {
	f.takeSteps(at + lightTol) // a note a hair before new code is taken in is the new code's
	st, ok := f.steps[chain]
	if !ok || f.sentBPM <= 0 {
		return
	}
	span := st.Name
	if len(st.Steps) > 0 && st.Speed > 0 {
		bar := int64(240 / f.sentBPM * engine.SampleRate / st.Speed)
		if bar > 0 {
			pos := (at - f.anchors[chain]) % bar
			if pos < 0 {
				pos += bar
			}
			if step, ok := st.Find(float64(pos)/float64(bar), int(math.Round(cn.Note)), lightTol/float64(bar)); ok {
				span = step.Span
				// what the set says of this one note
				if step.Level > 0 {
					cn.Level = step.Level
				}
				cn.Word = step.Word
				if step.From > 0 && step.Glide > 0 {
					cn.SlideFrom, cn.Glide = float64(step.From), step.Glide*60/f.realBPM()
				}
				if step.Beats > 0 {
					cn.Length = step.Beats * 60 / f.realBPM()
					cn.Gate = cn.Length
				}
			}
		}
	}
	cn.Line, cn.From, cn.To, cn.Text, cn.Run = span.Line, span.From, span.To, span.Text, f.run
}

// padFront moves each chain's sound lead frames later in a block of n,
// with silence before it.
func (f *feed) padFront(bufs [][]float32, lead, n int) [][]float32 {
	for len(f.pad) < len(bufs) {
		f.pad = append(f.pad, nil)
	}
	for c, b := range bufs {
		if cap(f.pad[c]) < 2*n {
			f.pad[c] = make([]float32, 2*n)
		}
		p := f.pad[c][:2*n]
		clear(p[:2*lead])
		copy(p[2*lead:], b)
		f.pad[c] = p
	}
	return f.pad[:len(bufs)]
}

// prepare does what was asked for since the last block.
func (f *feed) prepare() error {
	if f.clear {
		f.clear, f.owes, f.ownMIDI = false, len(f.held) > 0, false
		f.payOwed(f.lead)
		if err := f.vm.Restart(); err != nil {
			return err
		}
		f.clock, f.steps, f.nextSteps, f.anchors, f.renamed = 0, nil, nil, nil, nil
		f.publishPlan()
	}
	if len(f.byHand) > 0 {
		f.handWait = time.Since(f.handAt)
	}
	for _, n := range f.byHand {
		f.vm.HandNote(n[0], n[1])
	}
	f.byHand = f.byHand[:0]
	// code to be taken in on the bar is waited for until it is in
	if f.barOnce && f.code == nil && f.nextSteps == nil {
		f.barOnce = false
	}
	if wait := f.waitBar || f.barOnce; !f.sentAny || wait != f.sentBar {
		if err := f.vm.WaitForBar(wait); err != nil {
			return err
		}
		f.sentBar = wait
	}
	f.vm.BeatIs(f.beat + float64(f.lead)*f.beatBPM/60/engine.SampleRate)
	if !f.sentAny || f.bpm != f.sentBPM {
		if err := f.vm.SetTempo(f.bpm); err != nil {
			return err
		}
		f.sentBPM = f.bpm
	}
	f.sentAny = true
	if f.code != nil {
		code, samples, steps := f.code, f.samples, f.codeSteps
		f.code, f.samples, f.codeSteps = nil, nil, nil
		// each engine is given the samples its part of the code names
		add := func(part string, has map[string]bool, add runner.AddSample) error {
			for _, sm := range samples {
				if !has[sm.name] && namesSample(part, sm.name) {
					if err := add(sm.name, sm.left, sm.right, sm.rate); err != nil {
						return err
					}
					has[sm.name] = true
				}
			}
			return nil
		}
		f.vm.OfSet(f.codeSet)
		// The trial Glicol has already taken this code, so a refusal here
		// is not expected; if there is one, what plays carries on.
		if err := f.vm.UpdateParts(f.parts, add); err != nil {
			if !f.lang().Refused(err) {
				return err
			}
		} else {
			if f.rename != nil {
				f.vm.RenameUntilTaken(f.rename)
				f.renameSteps(f.rename)
			}
			// its steps were made before, for the tempo it was left at;
			// if the tempo has changed since, resteps is making them again
			f.nextSteps, f.nextRun, f.nextAt = steps, f.codeRun, f.takenAt()
			f.took, f.tookBack, f.tookBPM, f.tookStepsBPM, f.tookNext = code, f.back, f.bpm, f.codeStepsBPM, true
		}
		f.rename = nil
	}
	for _, s := range f.sends {
		err := f.vm.Send(s.chain, s.node, s.param, s.value)
		if err != nil && !strings.HasPrefix(s.chain, "~") && strings.Contains(err.Error(), "no chain called") {
			// a chain named without its ~
			if f.vm.Send("~"+s.chain, s.node, s.param, s.value) == nil {
				err = nil
			}
		}
		if err != nil {
			f.sendErr, f.sendErrs = err.Error(), f.sendErrs+1
		}
	}
	f.sends = f.sends[:0]
	return nil
}

// stepsBack is steps with each place where it was written, before its
// ##...# JavaScript ran (back), so the step that lights is the one the
// person reads.
func stepsBack(steps map[string]lang.Steps, back runner.Places) map[string]lang.Steps {
	if back == nil {
		return steps
	}
	span := func(s lang.Span) lang.Span {
		s.Line, s.From, s.To, s.Text = back.Span(s.Line, s.From, s.To, s.Text)
		return s
	}
	for name, st := range steps {
		st.Name = span(st.Name)
		st.Steps = append([]lang.Step(nil), st.Steps...)
		for i := range st.Steps {
			st.Steps[i].Span = span(st.Steps[i].Span)
		}
		steps[name] = st
	}
	return steps
}
