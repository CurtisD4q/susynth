// Package live is the middleman between the Ruby sandbox and the audio
// engine. It keeps Ruby's virtual time a little ahead of the audio clock,
// turns the notes Ruby plays into engine hits, and collects errors and
// output for the screen.
package live

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/susynth/susynth-sonicpi/internal/engine"
	"github.com/susynth/susynth-sonicpi/internal/instruments"
	"github.com/susynth/susynth-sonicpi/internal/osc"
	"github.com/susynth/susynth-sonicpi/internal/paths"
	"github.com/susynth/susynth-sonicpi/internal/plugin"
	"github.com/susynth/susynth-sonicpi/internal/rubyvm"
	"github.com/susynth/susynth-sonicpi/internal/synth"
)

// ahead is how far Ruby runs ahead of the rendered audio. It is larger than
// the engine's own buffer so notes are always scheduled before they are due.
const ahead = 0.25

// startAhead is how far ahead of the audio a run starts when nothing is
// playing (or in Sonic Pi's way of changing, OnPass). Running the code and
// Ruby's first step take tens of milliseconds, on a slow computer more: at
// 30 ms the first notes of every start came late.
const startAhead = 0.15

// changeAhead is how far ahead Ruby keeps while a change is on its way in.
// Taking it in is Ruby's heaviest step: the run's own code, every loop it
// swaps catching up with its pass, perhaps a collection of Ruby's garbage
// too. That took over 250 ms on a busy computer, more than ahead leaves,
// and notes came late. So a change lands on a beat at least this far off,
// and Ruby is brought up to just before it in ordinary steps, to take it
// with this much in hand.
const changeAhead = 0.5

// Note is something for the screen: an error, a puts line, or "ran".
type Note struct {
	Kind   string // "err", "log", "ran", "info", "cue"
	Line   int
	Thread string
	Text   string
	Warn   bool // log: susynth-sonicpi could not play something, as against a puts line
	First  int  // ran: first and last line evaluated
	Last   int
	RunID  int
	When   string // ran: "beat" or "bar" when the change waits for one
}

// Changes say when a run reaches music that is already playing.
const (
	OnBeat = "beat" // a changed loop is heard from the next beat, in place
	OnBar  = "bar"  // the same, from the next bar
	OnPass = "pass" // Sonic Pi's way: a changed loop starts on its next pass
)

// Seq runs code in Ruby and feeds the engine.
type Seq struct {
	VM  *rubyvm.VM
	Eng *engine.Engine

	stopped chan struct{} // closed when Start's loop has returned (see Wait)

	// vm keeps a run and a step of the clock apart, so a change can be timed
	// after everything Ruby has already played.
	vm sync.Mutex

	mu      sync.Mutex
	notes   []Note
	song    SongView
	wait    bool // rendering: reading a sample file may hold things up
	running bool
	horizon float64
	timing  Timing // since TakeTiming
	lastGC  [2]int // Ruby's collections, and full ones, after the last step

	// changeAt is when a change made while music plays lands (0: none on
	// its way): Ruby steps up to just before it, then takes it in one step
	// with changeAhead in hand. mixUntil is when a set mixed in starts:
	// tracks that start before Ruby reaches it start muted.
	changeAt, mixUntil float64

	link      Session       // the Link session followed, if any (link.go)
	quantum   float64       // a bar's length in beats, for lining up with it
	linkOff   float64       // the session's beat less the engine's: whole bars
	gridSent  engine.Grid   // the grid Ruby was last told
	linkShift time.Duration // susynth-sonicpi against the session (SetLinkOffset)
	startAt   float64       // when the first run starts, while it waits for the session's bar
	runID     int
	pending   *pendingRun
	warned    map[string]bool
	changeOn  string
}

type pendingRun struct {
	id     int
	code   string
	cursor int
}

// New ties a VM to an engine. Call Start to begin feeding in real time.
func New(vm *rubyvm.VM, eng *engine.Engine) *Seq {
	s := &Seq{VM: vm, Eng: eng, warned: map[string]bool{}, changeOn: OnBeat}
	s.RefreshTables()
	return s
}

// RefreshTables sends the synth and sample names to Ruby (after the samples
// folder is reloaded, for example).
func (s *Seq) RefreshTables() {
	s.VM.SetTables(synth.SynthNames(), synth.SampleTable())
}

// Timing is how well Ruby kept ahead of the audio.
type Timing struct {
	Steps       int           // steps of Ruby's clock
	StepMax     time.Duration // the longest one took
	LockWaitMax time.Duration // the longest a step waited for a run (or a stop) to finish with Ruby
	Behind      int           // steps that began after the audio had passed what Ruby had sent: notes late

	// Of the longest step: Ruby's garbage collections during it (and how
	// many of them were full ones), and the processor time this program
	// had in it: much less than the step took is a step that waited for a
	// processor, not one that worked (-1: not measured here)
	StepGCs, StepMajorGCs int
	StepCPU               time.Duration
}

// TakeTiming returns the timing since the last call, and starts again.
func (s *Seq) TakeTiming() Timing {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.timing
	s.timing = Timing{}
	return t
}

// Start keeps Ruby ahead of the audio until ctx ends.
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
			s.flushPending()
			s.tick()
		}
	}()
}

// Wait returns once the loop Start began has stopped (its context is
// done), so nothing of this sequencer is still talking to Ruby. Without a
// Start it returns at once.
func (s *Seq) Wait() {
	s.mu.Lock()
	done := s.stopped
	s.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (s *Seq) note(n Note) {
	s.mu.Lock()
	s.notes = append(s.notes, n)
	if len(s.notes) > 200 {
		s.notes = s.notes[len(s.notes)-200:]
	}
	s.mu.Unlock()
}

// Say adds a message for the person from outside the code that is running
// (a plug-in that crashed, say). It is safe from any goroutine.
func (s *Seq) Say(text string, warn bool) {
	s.note(Note{Kind: "log", Warn: warn, Text: text})
}

// Notes returns and clears what happened since the last call.
func (s *Seq) Notes() []Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.notes
	s.notes = nil
	return n
}

// Running reports whether code is running.
func (s *Seq) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Waiting reports whether a run is queued until Ruby is ready.
func (s *Seq) Waiting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pending != nil
}

func (s *Seq) tick() {
	t0 := time.Now()
	s.vm.Lock()
	defer s.vm.Unlock()
	waited := time.Since(t0)
	s.follow()
	s.mu.Lock()
	running, h, changeAt, mixUntil := s.running, s.horizon, s.changeAt, s.mixUntil
	s.timing.LockWaitMax = max(s.timing.LockWaitMax, waited)
	s.mu.Unlock()
	if !running || !s.VM.IsReady() {
		return
	}
	s.dispatch(s.sendGrid(false), "")
	now := s.Eng.Now()
	target := now + ahead
	if changeAt > 0 {
		if changeAt-1e-4 > h {
			// a change is coming: up to just before it, in ordinary steps
			target = min(now+changeAhead, changeAt-1e-4)
		} else {
			// up to it: take it in with all that is in hand
			target = max(target, now+changeAhead, changeAt+1e-4)
		}
	}
	if target <= h {
		return
	}
	t1, cpu1 := time.Now(), cpuTime()
	ms, err := s.VM.Advance(target)
	took, cpu := time.Since(t1), cpuTime()-cpu1
	gcs, majors := -1, -1
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i].Kind() == "gc" {
			gcs, _ = strconv.Atoi(ms[i].Arg(0))
			majors, _ = strconv.Atoi(ms[i].Arg(1))
			ms = append(ms[:i], ms[i+1:]...)
			break
		}
	}
	s.mu.Lock()
	s.timing.Steps++
	if took > s.timing.StepMax {
		s.timing.StepMax = took
		s.timing.StepGCs, s.timing.StepMajorGCs = gcs-s.lastGC[0], majors-s.lastGC[1]
		s.timing.StepCPU = cpu
		if cpu1 < 0 {
			s.timing.StepCPU = -1
		}
	}
	if gcs >= 0 {
		s.lastGC = [2]int{gcs, majors}
	}
	if now > h {
		s.timing.Behind++ // the audio had passed what Ruby had sent
	}
	s.horizon = target
	if changeAt > 0 && target > changeAt {
		s.changeAt = 0
	}
	mixed := mixUntil > 0 && target >= mixUntil
	if mixed {
		s.mixUntil = 0
	}
	s.mu.Unlock()
	s.dispatch(ms, "")
	if mixed {
		// the mixed-in set's tracks have all started, muted: what starts
		// from now on starts as usual
		s.Eng.MuteNewTracks(false)
	}
	if err != nil {
		s.crashed(err)
	}
}

// ExternalCue hands Ruby a cue from outside: an OSC message ("/osc:127.0.0.1:53000/trigger")
// or a MIDI message. It happens at the time Ruby has reached, so whatever
// a thread does when it wakes is heard as soon as the music can take it.
func (s *Seq) ExternalCue(path string, args []string) error {
	s.vm.Lock()
	defer s.vm.Unlock()
	s.mu.Lock()
	running, h := s.running, s.horizon
	s.mu.Unlock()
	if !running || !s.VM.IsReady() {
		return nil
	}
	ms, err := s.VM.Cue(h, path, args)
	s.dispatch(ms, "")
	return err
}

// SongView is the song that is playing: its sections in order, the one
// playing, the one that comes next if a jump was asked for (or the same
// one, when held), and whether it is held.
type SongView struct {
	Sections []string
	Current  string
	Next     string
	Bars     float64
	Hold     bool
}

// Song is the song playing; Current is "" when there is none.
func (s *Seq) Song() SongView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.song
}

// GotoSection has the song go to a section (by name, or next, previous,
// again) when the one playing ends, or at the next bar line with atBar.
func (s *Seq) GotoSection(name string, atBar bool) error {
	at := "end"
	if atBar {
		at = "bar"
	}
	return s.ExternalCue("/susynth/section/"+name+"/"+at+"/go", nil)
}

// HoldSection keeps the song in the section playing, or lets it go on.
func (s *Seq) HoldSection() error {
	return s.ExternalCue("/susynth/section/hold", nil)
}

// SetChangeOn says when a run reaches music that is already playing: OnBeat,
// OnBar or OnPass. The first run always starts at once.
func (s *Seq) SetChangeOn(when string) {
	if when != OnBar && when != OnPass {
		when = OnBeat
	}
	s.mu.Lock()
	s.changeOn = when
	s.mu.Unlock()
}

// ChangeOn reports when changes are heard.
func (s *Seq) ChangeOn() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeOn
}

func (s *Seq) crashed(err error) {
	s.mu.Lock()
	s.running = false
	s.horizon = 0
	s.changeAt, s.mixUntil = 0, 0
	s.mu.Unlock()
	s.Eng.MuteNewTracks(false)
	s.Eng.Hush()
	s.note(Note{Kind: "err", Text: err.Error()})
}

// Run evaluates code: the block around cursor (a 1-based line), or all of it
// when cursor is 0. If Ruby is still starting, the run waits for it. The id
// it returns comes back on the "ran" note and on every note the code plays.
func (s *Seq) Run(code string, cursor int) int {
	s.mu.Lock()
	s.runID++
	id := s.runID
	s.mu.Unlock()
	if !s.VM.IsReady() {
		s.mu.Lock()
		s.pending = &pendingRun{id, code, cursor}
		s.mu.Unlock()
		if err := s.VM.Err(); err != nil {
			s.note(Note{Kind: "err", Text: err.Error()})
		}
		return id
	}
	s.run(id, code, cursor, false)
	return id
}

func (s *Seq) flushPending() {
	s.mu.Lock()
	p := s.pending
	if p == nil || !s.VM.IsReady() {
		s.mu.Unlock()
		return
	}
	s.pending = nil
	s.mu.Unlock()
	s.run(p.id, p.code, p.cursor, false)
}

// MixIn plays code beside what is playing: the loops that are playing become
// the old set (old/drums and so on) and the new code starts on the next bar.
// An old set left from an earlier mix stops. With nothing playing it is an
// ordinary run.
func (s *Seq) MixIn(code string) (int, error) {
	if !s.VM.IsReady() {
		return 0, errors.New("Ruby is still starting")
	}
	s.mu.Lock()
	s.runID++
	id := s.runID
	s.mu.Unlock()
	s.run(id, code, 0, true)
	return id, nil
}

// StopOld stops the old set left by MixIn.
func (s *Seq) StopOld() {
	if !s.VM.IsReady() {
		return
	}
	s.vm.Lock()
	defer s.vm.Unlock()
	ms, err := s.VM.StopOld()
	s.dispatch(ms, "")
	if err != nil {
		s.crashed(err)
	}
}

// when returns the time a run starts and how it treats loops already playing.
// While music plays, a change is timed from the next beat or bar after
// everything Ruby has already sent, so no note is played twice.
func (s *Seq) when(mix bool) (at float64, mode, waits string) {
	at = s.Eng.Now() + startAhead
	mode = "swap"
	if !s.running {
		if bar, ok := s.linkStart(at); ok {
			return bar, mode, "bar" // wait for the Link session's bar line
		}
		s.Eng.SetDownbeat(at) // the first run starts the bar
		return at, mode, ""
	}
	on := s.changeOn
	if mix {
		on = OnBar
	}
	if on == OnPass {
		return at, "pass", ""
	}
	step := 1.0
	if on == OnBar {
		step = engine.BeatsPerCycle
	}
	// far enough ahead for Ruby to take it in (changeAhead), and after
	// everything Ruby has already sent
	return s.Eng.NextGrid(step, math.Max(s.horizon, s.Eng.Now()+changeAhead)), mode, on
}

func (s *Seq) run(id int, code string, cursor int, mix bool) {
	s.vm.Lock()
	defer s.vm.Unlock()
	if !s.Eng.Playing() {
		s.Eng.Play()
	}
	if mix && s.Running() {
		ms, err := s.VM.NewDeck()
		s.dispatch(ms, "")
		if err != nil {
			s.crashed(err)
			return
		}
		// the new set's tracks start muted until Ruby has reached the bar
		// it starts on (tick lets them be then), to be brought in by hand
		s.Eng.MuteNewTracks(true)
	}
	s.mu.Lock()
	at, mode, waits := s.when(mix)
	if !s.running {
		// the run plays at at itself: a change made before Ruby steps on
		// is timed after it, so nothing there plays twice
		s.horizon = at + 1e-6
	} else if mode == "swap" && at > s.horizon {
		s.changeAt = max(s.changeAt, at)
	}
	if mix && s.running {
		s.mixUntil = at + 0.001
	}
	s.mu.Unlock()
	s.dispatch(s.sendGrid(true), "")
	ms, err := s.VM.RunMode(id, cursor, at, mode, code)
	s.dispatch(ms, waits)
	if err != nil {
		s.crashed(err)
		return
	}
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
}

// Stop ends every loop and thread and silences the engine.
func (s *Seq) Stop(hush bool) {
	s.mu.Lock()
	s.song = SongView{}
	s.running = false
	s.pending = nil
	s.horizon = 0
	s.changeAt, s.mixUntil = 0, 0
	s.mu.Unlock()
	s.Eng.MuteNewTracks(false)
	if s.VM.IsReady() {
		s.vm.Lock()
		ms, _ := s.VM.StopAll()
		s.dispatch(ms, "")
		s.vm.Unlock()
	}
	if hush {
		s.Eng.Hush()
	} else {
		s.Eng.Stop()
	}
}

// StopOne stops a single live_loop or thread. Everything else keeps playing.
func (s *Seq) StopOne(name string) error {
	if !s.VM.IsReady() {
		return errors.New("Ruby is not running")
	}
	s.vm.Lock()
	ms, err := s.VM.Kill(name)
	s.dispatch(ms, "")
	s.vm.Unlock()
	s.Eng.SilenceTrack(name)
	if err != nil {
		s.crashed(err)
	}
	return err
}

// Check reports syntax errors without running anything.
func (s *Seq) Check(code string) []Note {
	ms, err := s.VM.Check(code)
	var out []Note
	for _, m := range ms {
		if m.Kind() == "err" {
			out = append(out, errNote(m))
		}
	}
	if err != nil {
		out = append(out, Note{Kind: "err", Text: err.Error()})
	}
	return out
}

func errNote(m rubyvm.Msg) Note {
	line, _ := strconv.Atoi(m.Arg(0))
	return Note{Kind: "err", Line: line, Thread: m.Arg(1), Text: m.Arg(2)}
}

func (s *Seq) dispatch(ms []rubyvm.Msg, waits string) {
	var hits []engine.Hit
	for _, m := range ms {
		switch m.Kind() {
		case "ev":
			// a plug-in starts loading as soon as code names it (gu), well
			// before its first note is due
			if m.Arg(3) == "zl" { // use_synth :sfz, file: — read the instrument now
				if err := s.loadSFZ(m); err != nil {
					line, _ := strconv.Atoi(m.Arg(2))
					s.note(Note{Kind: "log", Warn: true, Line: line, Thread: m.Arg(1), Text: err.Error()})
				}
				continue
			}
			if k := m.Arg(3); k == "gu" || k == "g" || k == "gs" || k == "gf" {
				// use_plugin's name may carry a preset file after it
				name, preset, _ := strings.Cut(m.Arg(4), "\x1f")
				if host := s.Eng.Plugins(); host != nil {
					if fx, ok := host.(plugin.FXHost); ok && k == "gf" {
						fx.WantFX(name) // with_plugin_fx: wanted as an effect
					} else if k != "gf" && k != "gs" {
						host.Want(name)
					}
					if preset != "" {
						// a file's path, a preset's name, or sfz:<file>
						if f, ok := strings.CutPrefix(preset, "sfz:"); ok {
							if p, err := instruments.Resolve(f); err == nil { // "piano": an installed one
								f = p
							} else {
								s.note(Note{Kind: "log", Warn: true, Text: err.Error()})
							}
							preset = "sfz:" + paths.Expand(f)
						} else {
							preset = paths.Expand(preset)
						}
						host.Preset(name, preset)
					}
				}
				if k == "gu" || k == "gf" {
					continue
				}
			}
			h, err := Translate(m)
			if err == errSFZNoSample {
				continue
			}
			if err != nil {
				key := err.Error()
				s.mu.Lock()
				seen := s.warned[key]
				s.warned[key] = true
				s.mu.Unlock()
				if !seen {
					line, _ := strconv.Atoi(m.Arg(2))
					if m.Arg(3) == "s" {
						// a sample file that can't be read is skipped and the
						// rest of the music plays on, so it is a warning
						s.note(Note{Kind: "log", Warn: true, Line: line, Thread: m.Arg(1), Text: key + "; it is skipped"})
					} else {
						s.note(Note{Kind: "err", Line: line, Thread: m.Arg(1), Text: key})
					}
				}
				continue
			}
			if strings.HasPrefix(h.Word, "@sfz") && !s.sfzReady(&h) {
				continue
			}
			hits = append(hits, h)
			hits = append(hits, h.Layers...)
		case "osc":
			// time, thread, line, host, port, address, typed arguments
			t, err := strconv.ParseFloat(m.Arg(0), 64)
			if err != nil || len(m) < 7 {
				continue
			}
			line, _ := strconv.Atoi(m.Arg(2))
			hits = append(hits, engine.Hit{At: int64(math.Round(t * engine.SampleRate)), Track: m.Arg(1), Line: line,
				OSC: &engine.OSCSend{To: net.JoinHostPort(m.Arg(3), m.Arg(4)), Data: osc.Typed(m.Arg(5), m[7:])}})
		case "lbpm":
			s.linkTempo(m)
		case "bpm":
			if s.Linked() {
				break // the grid is the Link session's; code's own tempo does not move it
			}
			if b, err := strconv.ParseFloat(m.Arg(0), 64); err == nil {
				if at, err := strconv.ParseFloat(m.Arg(1), 64); err == nil {
					s.Eng.SetBPMAt(b, at)
				} else {
					s.Eng.SetBPM(b)
				}
			}
		case "thr+":
			s.Eng.ThreadStarted(m.Arg(0), m.Arg(1) == "loop")
		case "thr-":
			s.Eng.ThreadEnded(m.Arg(0))
		case "ren":
			s.Eng.RenameTrack(m.Arg(0), m.Arg(1))
		case "err":
			s.note(errNote(m))
		case "log":
			s.note(Note{Kind: "log", Text: m.Arg(0), Warn: m.Arg(1) == "warn"})
		case "sec": // the song's section: playing, bars, all of them, next, held
			sv := SongView{Current: m.Arg(0), Next: m.Arg(3), Hold: m.Arg(4) == "1"}
			sv.Bars, _ = strconv.ParseFloat(m.Arg(1), 64)
			if m.Arg(2) != "" {
				sv.Sections = strings.Split(m.Arg(2), ",")
			}
			s.mu.Lock()
			s.song = sv
			s.mu.Unlock()
		case "cue":
			s.note(Note{Kind: "cue", Text: "cue :" + m.Arg(0)})
		case "ran":
			id, _ := strconv.Atoi(m.Arg(0))
			a, _ := strconv.Atoi(m.Arg(1))
			b, _ := strconv.Atoi(m.Arg(2))
			n := Note{Kind: "ran", RunID: id, First: a, Last: b}
			if a > 0 {
				n.When = waits
			}
			s.note(n)
		}
	}
	s.Eng.Schedule(hits...)
}

func midiHz(n float64) float64 { return 440 * math.Pow(2, (n-69)/12) }

var noteLetters = "ccddeffggaab"

// Translate turns one "ev" line from Ruby into an engine hit.
// synthOptKeys are the event keys that carry synth-specific options
// (see __synth_opts in runtime.rb).
var synthOptKeys = []string{"det", "div", "dep", "vel", "vr", "vd", "vdl", "von", "pw", "dpw", "mr", "mp", "mw", "mpw", "moff", "minv"}

func Translate(m rubyvm.Msg) (h engine.Hit, err error) {
	t, err := strconv.ParseFloat(m.Arg(0), 64)
	if err != nil {
		return h, errors.New("bad event time")
	}
	h.At = int64(math.Round(t * engine.SampleRate))
	h.Track = m.Arg(1)
	h.Line, _ = strconv.Atoi(m.Arg(2))
	h.Run, _ = strconv.Atoi(m.Arg(6))
	kind, name := m.Arg(3), m.Arg(4)
	kv := map[string]float64{}
	for _, f := range strings.Split(m.Arg(5), ",") {
		if k, v, ok := strings.Cut(f, "="); ok {
			if x, err := strconv.ParseFloat(v, 64); err == nil {
				kv[k] = x
			}
		}
	}
	get := func(k string, d float64) float64 {
		if v, ok := kv[k]; ok {
			return v
		}
		return d
	}
	// level reads an envelope level: absent is 0 (the default); a real 0 is
	// sent as a tiny value, which EnvTimes takes as silence.
	level := func(k string) float64 {
		v, ok := kv[k]
		if !ok {
			return 0
		}
		return math.Max(v, 1e-9)
	}
	defRes := 0.0           // the synth's own resonance
	var sfz []synth.SFZNote // an SFZ note's samples (the first is this hit, the rest its Layers)
	var sfzHeld, sfzAtk, sfzRel, sfzGain, sfzPan float64
	p := synth.Params{Gain: get("amp", 1), Pan: get("pan", 0), Speed: 1}
	h.Node = int64(get("id", 0))
	h.Bus = int64(get("bus", 0))
	for k, v := range kv { // sends to buses: sd<bus id> = level
		if id, ok := strings.CutPrefix(k, "sd"); ok && v > 0 {
			if n, err := strconv.ParseInt(id, 10, 64); err == nil {
				h.Sends = append(h.Sends, synth.Send{Bus: n, Level: float32(math.Min(v, 4))})
			}
		}
	}
	slideKeys := [5]string{"nsl", "asl", "psl", "cusl", "rsl"}
	for i, k := range slideKeys {
		if v, ok := kv[k]; ok {
			if h.Slides == nil {
				h.Slides = &[5]float64{}
			}
			h.Slides[i] = v
		}
	}
	// A note for a plug-in (g) is also a note for the synth that stands in
	// when the plug-in will not load, so it is read as one (p) and marked.
	var plug *engine.PluginNote
	if kind == "g" || kind == "gs" {
		sets := map[string]float64{}
		for k, v := range kv {
			if strings.HasPrefix(k, "q_") {
				sets[k[2:]] = v
			}
		}
		if kind == "gs" {
			h.PluginSet = &engine.PluginSet{Name: name, Sets: sets}
			return h, nil
		}
		plug = &engine.PluginNote{Name: name, Velocity: math.Max(0, math.Min(1, get("gv", 0.8))), Sets: sets}
		kind, name = "p", plugin.StandIn(plugin.Info{Kind: plugin.Instrument})
		defer func() { h.Plugin = plug }()
	}
	switch kind {
	case "m": // a raw MIDI message: status and up to two data bytes
		raw := []byte{byte(get("st", 0))}
		for _, k := range []string{"d1", "d2"} {
			if v, ok := kv[k]; ok {
				raw = append(raw, byte(v))
			}
		}
		h.Raw = raw
		return h, nil
	case "t": // track_level / track_filter / track_mute: name is the track
		for _, op := range []string{"level", "filter", "mute"} {
			if v, ok := kv[op]; ok {
				h.TrackCtl = &engine.TrackCtl{Name: name, Op: op, Value: v}
			}
		}
		if h.TrackCtl == nil {
			return h, errors.New("a track control needs a value")
		}
		return h, nil
	case "x": // the master mixer
		h.Mix = engine.MixerSet(kv)
		return h, nil
	case "f", "fc", "fb": // with_fx starts (f) or its block ends (fc); a bus is made or changed (fb)
		op := "open"
		switch kind {
		case "fc":
			op = "close"
		case "fb":
			op = "bus"
		}
		opts := map[string]float64{}
		for k, v := range kv {
			if k != "id" && k != "parent" && k != "bpm" {
				opts[k] = v
			}
		}
		h.Unit = &engine.UnitOp{Op: op, ID: int64(get("id", 0)), Parent: int64(get("parent", 0)), Name: name,
			Opts: opts, BPM: get("bpm", 0)}
		return h, nil
	case "c": // control a playing node
		if get("fx", 0) != 0 { // an effect unit: new options, or kill
			op := "ctl"
			if get("kill", 0) != 0 {
				op = "kill"
			}
			opts := map[string]float64{}
			for k, v := range kv {
				if k != "id" && k != "fx" && k != "kill" {
					opts[k] = v
				}
			}
			h.Unit = &engine.UnitOp{Op: op, ID: int64(get("id", 0)), Name: name, Opts: opts, BPM: get("bpm", 0)}
			return h, nil
		}
		c := synth.NoControl()
		c.Kill = get("kill", 0) != 0
		for k, dst := range map[string]*float64{"n": &c.Note, "amp": &c.Amp, "pan": &c.Pan, "cutoff": &c.Cutoff, "rate": &c.Rate} {
			if v, ok := kv[k]; ok {
				*dst = v
			}
		}
		for i, dst := range []*float64{&c.NoteSlide, &c.AmpSlide, &c.PanSlide, &c.CutoffSlide, &c.RateSlide} {
			if v, ok := kv[slideKeys[i]]; ok {
				*dst = v
			}
		}
		h.Ctl = &c
		h.Slides = nil
		return h, nil
	case "p":
		if name == "sfz" { // the built-in SFZ player: a sample or more for the note
			z := synth.SFZByID(int(get("zi", 0)))
			if z == nil {
				return h, errors.New("use_synth :sfz: its file did not load, so its notes are skipped")
			}
			sfz = z.Play(get("n", 60), get("gv", 0.8), get("zr", 0))
			if len(sfz) == 0 {
				return h, errSFZNoSample // nothing is mapped there: a rest
			}
			sfzHeld = math.Max(get("s", 1), 1e-3)
			sfzRel, sfzAtk = get("r", -1), get("a", -1)
			if c, ok := kv["cutoff"]; ok {
				p.LPF = midiHz(c)
			}
			sfzGain, sfzPan = p.Gain, p.Pan
			sfzFill(&h, &p, sfz[0], sfzHeld, sfzAtk, sfzRel)
			// the note it is, for the piano roll and MIDI export (the sample
			// plays at its own speed: Note is not read for a sample)
			p.Note, p.Wave = get("n", 60), "sfz"
			h.Gate = int(sfzHeld * engine.SampleRate)
			h.Label = 'z'
			break
		}
		sy, ok := synth.LookupSynth(name)
		if !ok {
			return h, fmt.Errorf("synth :%s isn't available", name)
		}
		if sy.Drum != "" {
			h.Word = sy.Drum
			h.Label = sy.Drum[0]
			break
		}
		n := get("n", 60)
		// Sonic Pi plays any note, however high or low, and so does a note
		// past what can be heard here: it is held at the edge, not an error
		n = math.Max(0, math.Min(135, n))
		p.Wave, p.Note = sy.Wave, n
		_, hasEC := kv["ec"]
		p.EnvShape, p.EnvCurve = synth.EnvFor(sy.Name, get("ec", 1), hasEC)
		for k, v := range kv { // a native voice's options by their Sonic Pi names
			if strings.HasPrefix(k, "o_") {
				if p.Opt == nil {
					p.Opt = map[string]float64{}
				}
				p.Opt[k[2:]] = v
			}
		}
		native := synth.IsNative(sy.Wave)
		for _, k := range synthOptKeys {
			if v, ok := kv[k]; ok {
				if p.Opt == nil {
					p.Opt = map[string]float64{}
				}
				p.Opt[k] = v
			}
		}
		h.Word = strconv.Itoa(int(math.Round(math.Min(127, n))))
		h.Label = noteLetters[int(math.Round(n))%12]
		a, d, sus, r := get("a", 0), get("d", 0), get("s", 0), get("r", 1)
		p.Attack, p.Decay = a, d
		p.Release = math.Max(r, 0.005)
		p.AttackLevel, p.DecayLevel, p.SustainLevel = level("al"), level("dl"), level("sl")
		h.Gate = int((a + d + sus) * engine.SampleRate)
		fd := sy.Filter()
		defRes = fd.Res
		cut := get("cutoff", fd.Cutoff)
		if cut > 0 && !native {
			p.LPF = midiHz(cut)
		}
		if cmin := get("cmin", fd.CutoffMin); !native && cmin > 0 && cut > cmin {
			p.CutoffMin = midiHz(cmin)
			p.CutoffEnv = synth.EnvTimes{
				Attack: get("ca", a), Decay: get("cd", d), Sustain: get("cs", sus), Release: get("cr", r),
				AttackLevel: level("cal"), DecayLevel: level("cdl"), SustainLevel: level("csl"),
			}
		}
	case "s":
		idx := int(get("i", 0))
		w, err := synth.ResolveSample(name, idx)
		if err != nil {
			return h, err
		}
		if k, ok := kv["stk"]; ok { // stretch_mode: a stretched copy plays instead
			if w, err = synth.Stretched(w, k, int(get("stm", synth.StretchTones))); err != nil {
				return h, err
			}
		}
		h.Word = w
		h.Label = w[0]
		if strings.HasPrefix(w, "@") || strings.Contains(w, ":") && !strings.HasPrefix(w, "tom") {
			base := strings.ToLower(filepath.Base(name))
			if base == "" {
				base = "x"
			}
			h.Label = base[0]
		}
		rate := get("rate", 1)
		p.Speed, p.Reverse = math.Abs(rate), rate < 0
		if p.Speed == 0 {
			p.Speed = 1
		}
		if c, ok := kv["cutoff"]; ok {
			p.LPF = midiHz(c)
		}
		if c, ok := kv["hpf"]; ok {
			p.HPF = midiHz(c)
		}
		p.Start, p.Finish = get("st", 0), get("fi", 1)
		p.Attack, p.Release = get("a", 0), get("r", 0)
		if sus, ok := kv["s"]; ok {
			p.Held = math.Max(get("a", 0)+get("d", 0)+sus, 1e-9)
		}
	default:
		return h, fmt.Errorf("unknown event kind %q", kind)
	}
	// res: on the note or sample
	p.Res = get("res", defRes)
	p.Mods = mods(kv)
	h.Params = p
	for _, n := range sfz[min(1, len(sfz)):] { // an SFZ note's other layers
		l, lp := h, p
		l.Layers, l.Node = nil, 0
		lp.Gain, lp.Pan = sfzGain, sfzPan
		sfzFill(&l, &lp, n, sfzHeld, sfzAtk, sfzRel)
		lp.Wave = "" // only the note itself is drawn and exported, not each layer
		l.Params = lp
		h.Layers = append(h.Layers, l)
	}
	return h, nil
}

// errSFZNoSample is a note an SFZ instrument has no sample for: skipped
// without a word, as a real instrument is silent past its range.
var errSFZNoSample = errors.New("")

// sfzFill sets a hit to play one of an SFZ note's samples: held seconds
// long (unless it is a one-shot, which plays out), with the attack and
// release the code gave or else the instrument's.
func sfzFill(h *engine.Hit, p *synth.Params, n synth.SFZNote, held, attack, release float64) {
	h.Word = n.Word
	p.Speed, p.Pan = n.Speed, math.Max(-1, math.Min(1, p.Pan+n.Pan))
	p.Gain *= n.Gain
	p.Start, p.Finish, p.LoopA, p.LoopB = n.Start, n.Finish, n.LoopA, n.LoopB
	p.Attack, p.Release = n.Attack, n.Release
	if attack >= 0 {
		p.Attack = attack
	}
	if release >= 0 {
		p.Release = release
	}
	p.Held = 0
	if !n.OneShot {
		p.Held = held
	}
}

// mods reads a sample's own pitch: shifter, which Ruby sends as x0k=1 and its
// settings.
func mods(kv map[string]float64) []synth.Mod {
	if k, ok := kv["x0k"]; ok && k == 12 {
		return []synth.Mod{{Kind: synth.ModPitch, A: kv["x0a"], Delay: kv["x0dl"]}}
	}
	return nil
}

// Collect runs code from time 0 for seconds without audio and returns every
// hit, for MIDI export. Ruby must be ready.
func Collect(vm *rubyvm.VM, code string, seconds float64) ([]engine.Hit, float64, []Note, error) {
	var notes []Note
	if _, err := vm.StopAll(); err != nil {
		return nil, 0, nil, err
	}
	ms, err := vm.Run(1, 0, 0, code)
	if err != nil {
		return nil, 0, nil, err
	}
	m2, err := vm.Advance(seconds)
	ms = append(ms, m2...)
	bpm := 60.0
	var hits []engine.Hit
	for _, m := range ms {
		switch m.Kind() {
		case "ev":
			switch m.Arg(3) {
			case "zl": // use_synth :sfz, file: — its notes need it read
				if _, e := loadSFZEvent(m); e != nil {
					notes = append(notes, Note{Kind: "log", Warn: true, Text: e.Error()})
				}
				continue
			case "gu", "gf": // a plug-in wanted: nothing is loaded here
				continue
			}
			if h, e := Translate(m); e == errSFZNoSample {
				continue
			} else if e == nil {
				if h.Ctl != nil || h.Mix != nil || h.Unit != nil {
					continue // control changes a sound; MIDI export keeps the note as it started
				}
				hits = append(hits, h)
			} else {
				notes = append(notes, Note{Kind: "err", Text: e.Error()})
			}
		case "bpm":
			if b, e := strconv.ParseFloat(m.Arg(0), 64); e == nil {
				bpm = b
			}
		case "err":
			notes = append(notes, errNote(m))
		}
	}
	vm.StopAll()
	return hits, bpm, notes, err
}

// Render plays code through a fresh engine for seconds and writes the audio,
// in lockstep with Ruby. Ruby must be ready.
func Render(vm *rubyvm.VM, eng *engine.Engine, code string, seconds float64, write func([]float32) error) ([]Note, error) {
	s := New(vm, eng)
	s.wait = true // a render waits for a sample to be read; playing live does not
	if _, err := vm.StopAll(); err != nil {
		return nil, err
	}
	g := eng.Grid() // use_bpm :link, in a render, keeps to the engine's own grid
	if _, err := vm.Grid(g.At, g.Beat, g.BPM); err != nil {
		return nil, err
	}
	ms, err := vm.Run(1, 0, 0, code)
	s.dispatch(ms, "")
	if err != nil {
		return s.Notes(), err
	}
	err = eng.RenderOffline(seconds, func(until float64) error {
		ms, err := vm.Advance(until)
		s.dispatch(ms, "")
		return err
	}, write)
	vm.StopAll()
	return s.Notes(), err
}

// loadSFZ reads the SFZ file a "zl" event names, under the number Ruby
// gave it, and says what it found the first time.
func (s *Seq) loadSFZ(m rubyvm.Msg) error {
	said, err := loadSFZEvent(m)
	if said != "" {
		s.note(Note{Kind: "log", Text: said})
	}
	return err
}

// loadSFZEvent reads the SFZ file a "zl" event names. said is what to tell
// the person the first time the file is read.
func loadSFZEvent(m rubyvm.Msg) (said string, err error) {
	id := 0
	for _, f := range strings.Split(m.Arg(5), ",") {
		if k, v, ok := strings.Cut(f, "="); ok && k == "id" {
			id, _ = strconv.Atoi(v)
		}
	}
	path, err := instruments.Resolve(m.Arg(4)) // an installed instrument's name, or a file
	if err != nil {
		return "", err
	}
	path = paths.Expand(path)
	had := synth.SFZByID(id)
	z, err := synth.LoadSFZ(id, path)
	if err != nil {
		return "", fmt.Errorf("use_synth :sfz, file: %q: %v", m.Arg(4), err)
	}
	if z == had {
		return "", nil
	}
	n, skipped := z.Regions()
	said = fmt.Sprintf("SFZ %s: %d samples mapped", filepath.Base(path), n)
	if skipped > 0 {
		said += fmt.Sprintf(" (%d more are left out: release samples, missing files or parts this player does not do)", skipped)
	}
	return said, nil
}

// sfzReady reports whether an SFZ note's samples are in memory. A sample
// file takes a moment to read, and reading it here would hold up every
// loop, so when playing live a note whose sample is not in yet is left
// out and the file is read on the side: the note plays from its next
// time. A render waits instead.
func (s *Seq) sfzReady(h *engine.Hit) bool {
	words := []string{h.Word}
	for _, l := range h.Layers {
		words = append(words, l.Word)
	}
	ready := true
	for _, w := range words {
		if synth.SampleLoaded(w) {
			continue
		}
		if s.wait {
			synth.PreloadSample(w)
			continue
		}
		ready = false
		go synth.PreloadSample(w)
	}
	if !ready {
		s.mu.Lock()
		seen := s.warned["sfzread"]
		s.warned["sfzread"] = true
		s.mu.Unlock()
		if !seen {
			s.note(Note{Kind: "log", Text: "SFZ: each sample is read the first time its note is played, so a note's first playing may be missed"})
		}
	}
	return ready
}
