package engine

import (
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/internal/plugin"
	"github.com/CurtisD4q/susynth/internal/synth"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Glicol makes its sound itself, a block at a time, and does not send
// notes. So its chains reach the mixer as sound: each heard chain is a
// track, and its sound joins that track every block. It obeys the track's
// level, filter, mute and solo, is measured by its meter, and is in its
// stem.

// ChainFeed gives the engine each chain's sound for the n frames from
// sample at: a name and 2n interleaved stereo samples each, at SampleRate.
// The engine calls it once a block from the thread that renders, with the
// engine locked: it must not call the engine back. The slices are the
// feed's and are read before the next call.
type ChainFeed interface {
	Chains(at int64, n int) (names []string, bufs [][]float32)
}

// ChainNote is a note a chain played, as Glicol's seq gave it: the frame of
// the block it starts on, the MIDI note, what plays it (the node after the
// seq: sawsynth, bd, sp:NAME…), how long it sounds in seconds (0: not
// known) and how hard it is played, above 0 and up to 1 (0: the set does
// not say).
type ChainNote struct {
	Chain  string
	Frame  int
	Note   float64
	Voice  string
	Length float64
	Level  float64
	// Drum is the drum or sample the note strikes, as the roll and MIDI
	// files name it ("" for a note that plays a pitch), and Shown what the
	// Tracks pane then says the track last played ("": the drum's name).
	// The set's language says both: the engine knows no language's voices.
	Drum, Shown string
	// Sounded is that the language's own voices made this note's sound,
	// which is in the chain's: the sampler does not play it as well.
	Sounded bool
	// Gate is how long the set says the note is held, in seconds: after
	// it the chain's own sound is faded out until its next note (0: the
	// set does not say, and the note rings as its synth has it).
	Gate float64
	// SlideFrom is the note it slides from, in Glide seconds (0: it does not).
	// Glicol's own sound of it slides in Glicol.
	SlideFrom, Glide float64
	// Word is what the note sings, for an instrument that has words (the
	// built-in voice's vowels); "" leaves it to the instrument.
	Word string
	// OwnMIDI is Event.OwnMIDI.
	OwnMIDI bool
	// Where in the code the note is written, to light it as it plays: the
	// line (from 1, 0: nowhere known), its characters and what they say,
	// and the run that gave the code.
	Line, From, To, Run int
	Text                string
}

// Played is a note a chain played: the chain, the sample it starts on (on
// the engine's clock), the MIDI note, what plays it (the node after its
// seq, or sp:NAME), how long its synth sounds in seconds (0: not known)
// and how hard it is played, above 0 and up to 1 (0: the set does not say).
type Played struct {
	Chain  string
	At     int64
	Note   float64
	Voice  string
	Length float64
	Level  float64
	// Drum is the drum or sample it strikes, as ChainNote's.
	Drum string
}

// NoteFeed is a ChainFeed that also says which notes start in the frames
// its last Chains call gave. The engine asks straight after Chains, on the
// same thread, with the engine locked.
type NoteFeed interface {
	ChainFeed
	Notes() []ChainNote
}

// ChainSent is a message a chain sends out of the program, and the frame of the block it goes on.
type ChainSent struct {
	Chain string
	Frame int
	Event lang.Event
}

// SentFeed is a ChainFeed whose chains send messages of their own: those of the
// frames its last Chains call gave. The engine asks straight after Chains, whether that
// gave a chain or not, on the same thread, with the engine locked.
type SentFeed interface {
	ChainFeed
	Sent() []ChainSent
}

// InputTaker is a ChainFeed that takes live input: the engine gives it
// each block's input (interleaved stereo, silence when there is none) just
// before Chains, on the same thread, with the engine locked.
type InputTaker interface {
	ChainFeed
	TakeInput(in []float32)
}

// OwnSound is what Instrument says of a chain that its language's own
// sound plays, and not a plug-in or an SFZ instrument.
const OwnSound = "own"

// SetOwnSound says what the Tracks pane calls a chain's own sound until
// its first note says what it plays: the name of the set's language.
func (e *Engine) SetOwnSound(name string) {
	e.mu.Lock()
	e.ownSound = name
	e.mu.Unlock()
}

// chainScale brings a chain to the level it has in Glicol: a chain that
// peaks at 1 leaves the master at full scale (the master brings the mix
// down by outScale).
const chainScale = 1 / outScale

// BeatTaker is a ChainFeed that is told, before each block is asked of it, which beat the bars are
// at at its first frame, and the tempo.
type BeatTaker interface{ TakeBeat(beat, bpm float64) }

// SetChains connects the chains' sound (nil: none).
func (e *Engine) SetChains(f ChainFeed) {
	e.mu.Lock()
	e.chains = f
	e.mu.Unlock()
}

// takeChains is this block's chains. A chain heard for the first time
// starts a track, and a chain that is gone ends its
// track. e.mu is held.
func (e *Engine) takeChains(n int, in []float32) (names []string, bufs [][]float32) {
	if it, ok := e.chains.(InputTaker); ok {
		it.TakeInput(in)
	}
	if bt, ok := e.chains.(BeatTaker); ok {
		bt.TakeBeat(e.beatAt(e.samples), e.bpm)
	}
	if e.chains != nil {
		names, bufs = e.chains.Chains(e.samples, n)
	}
	// a set mixed out: its chains come back under old names, and keep
	// their tracks (level, mute, filter) as they go
	for _, name := range names {
		base, old := strings.CutPrefix(name, OldPrefix)
		if old && !slices.Contains(e.chainNames, name) && slices.Contains(e.chainNames, base) {
			e.renameTrack(base, name)
			e.chainNames[slices.Index(e.chainNames, base)] = name
		}
	}
	for _, name := range names {
		if !slices.Contains(e.chainNames, name) {
			e.threadStarted(name, true)
		}
	}
	for _, name := range e.chainNames {
		if !slices.Contains(names, name) {
			e.threadEnded(name)
		}
	}
	e.chainNames = append(e.chainNames[:0], names...)
	if len(names) > 0 {
		e.startBuses() // after the chains: they number first
	}
	for _, name := range names {
		t := e.track(name)
		e.notePlayed(name)
		t.lastHit = e.samples
		if t.src == "" {
			t.src = e.ownSound // until its first note says what it plays
		}
	}
	if nf, ok := e.chains.(NoteFeed); ok && len(names) > 0 {
		notes := nf.Notes()
		e.playChainNotes(notes)
		e.noteLevels(names, bufs, notes, n)
	}
	if sf, ok := e.chains.(SentFeed); ok {
		e.endMuted()
		e.sendOut(sf.Sent())
	}
	// notes played by hand: on the chains that are heard, from this block
	if len(e.byHand) > 0 {
		var live []ChainNote
		for _, cn := range e.byHand {
			if slices.Contains(names, cn.Chain) {
				live = append(live, cn)
			}
		}
		e.byHand = e.byHand[:0]
		e.playChainNotes(live)
	}
	return names, bufs
}

// LiveVoice is the voice of a note played by hand (LiveNote), on the piano
// roll and to the outputs.
const LiveVoice = "midi"

// Instrument says what plays a heard chain's notes: "plugin" or "sfz" for
// a chain that plays one, OwnSound for a chain of its language's own, and
// "" for a chain that is not heard now.
func (e *Engine) Instrument(chain string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	switch {
	case !slices.Contains(e.chainNames, chain):
		return ""
	case e.chainPlugs[chain].SFZ != nil:
		return "sfz"
	case e.chainInstrument(chain) != "":
		return "plugin"
	}
	return OwnSound
}

// LiveNote plays a note by hand on a heard chain, from the next block: on
// its plug-in or SFZ instrument, as hard as level (above 0, up to 1) and
// held for seconds; on the piano roll; and to the outputs. It reports
// whether the chain is heard. A chain of Glicol's own synths shows the
// note and sends it out, and makes no sound of it here.
func (e *Engine) LiveNote(chain string, note, level, seconds float64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !slices.Contains(e.chainNames, chain) || note <= 0 || note > 127 || len(e.byHand) >= 64 {
		return false
	}
	e.byHand = append(e.byHand, ChainNote{Chain: chain, Note: note, Voice: LiveVoice, Length: max(seconds, 0.02), Level: max(0.01, min(level, 1))})
	return true
}

// heldBeats is the longest a chain's note is held on its instrument, in
// beats: sixteen bars. It was a bar, so a closing chord told to ring for
// two (// keys len 8) was let go after one.
const heldBeats = 64

// noteEarly is how early a note may come before the section that brings
// its chain in and still be that section's: Glicol places a step on a
// whole frame, a few frames off a bar line that is not one (88 bpm), and
// humanise plays a note up to 50 ms early. Without it the first note of a
// section, on its first beat, was not played on its plug-in.
const noteEarly = SampleRate / 20

// OnTheLine is how close before a bar line a note is on it, in samples:
// Glicol's steps fall behind a bar line that is no whole frame by some
// thirty of them over a song (2 ms is said). Such a note is the section's
// that begins there: neither the last of the one before nor lost.
const OnTheLine = SampleRate / 500

// playChainNotes puts the chains' notes on the piano roll, and sends them
// to the outputs (MIDI, OSC) as notes. On the roll a note lasts as long as
// its synth sounds, up to a bar, and ends where the next note from the same
// chain and voice starts; an output, which must be told its length as it
// starts, gets the first of those it can know. e.mu is held.
func (e *Engine) playChainNotes(notes []ChainNote) {
	spb := 60 / e.bpm * SampleRate
	for _, cn := range notes {
		if at := e.samples + int64(cn.Frame); e.gatedAt(cn.Chain, at+OnTheLine) && e.gatedAt(cn.Chain, at+noteEarly) {
			continue // a song's section leaves its chain out: not played, inside or out
		}
		e.emitChainNote(cn, spb)
		e.chainPluginNote(cn, spb)
		e.chainSFZNote(cn, spb)
		e.chainDrumNote(cn)
	}
	for _, cn := range notes {
		t := e.track(cn.Chain)
		e.number(t)
		rn := RollNote{At: e.samples + int64(cn.Frame), Track: t.id, Name: t.name, Muted: t.mute, Level: cn.Level, voice: cn.Voice}
		if d := cn.Drum; d != "" {
			rn.Drum, rn.End = d, rn.At+SampleRate/20
		} else {
			rn.Note = cn.Note
			length := 4 * spb
			if cn.Length > 0 {
				length = min(length, cn.Length*SampleRate)
			}
			rn.End = rn.At + max(int64(length), SampleRate/50)
			for i := len(e.roll) - 1; i >= 0; i-- {
				p := &e.roll[i]
				if p.At < rn.At-int64(4*spb) {
					break
				}
				if p.Name == rn.Name && p.voice == rn.voice && p.At < rn.At && p.End > rn.At {
					p.End = rn.At
				}
			}
		}
		if rn.rest() {
			continue
		}
		label, src := chainStep(cn)
		t.hist = append(t.hist, stamp{rn.At, label})
		t.src = src
		if cn.Line > 0 && audible(t, e.anySolo()) && !isOld(t.name) && !e.gate[t.name] {
			e.lit = append(e.lit, litHit{at: rn.At, line: cn.Line, run: cn.Run, from: cn.From, to: cn.To, text: cn.Text})
		}
		if t.touch == nil {
			t.touch = map[string]rollTouch{}
		}
		rn.shade(t.touch, spb)
		e.roll = append(e.roll, rn)
		t.span.Add(rn)
	}
}

// chainStep is what a chain's note shows in the Tracks pane: the letter in
// its step (the drum's or sample's first letter, past any digits: \808sd
// is s, or the note's name) and what the track last played (a note, a drum
// or a sample).
func chainStep(cn ChainNote) (byte, string) {
	if d := cn.Drum; d != "" {
		src := d
		if cn.Shown != "" {
			src = cn.Shown
		}
		l := d[0]
		if i := strings.IndexFunc(d, func(r rune) bool { return r < '0' || r > '9' }); i >= 0 {
			l = d[i]
		}
		return l, src
	}
	n := int(math.Round(cn.Note))
	return "ccdeeffggabb"[((n%12)+12)%12], strconv.Itoa(n)
}

// sentKey is a MIDI note that a chain sent, or did not get to send.
type sentKey struct {
	chain        string
	channel, key int
}

// sendOut gives the outputs what the chains send, at the moment that what sounds then is
// heard. A chain that is muted, or left out of a song's section, sends nothing, and the
// notes that it holds have been ended (endMuted); the end of a note that it did not send for that is
// not sent later either: another chain may play that key. e.mu is held.
func (e *Engine) sendOut(sent []ChainSent) {
	for _, s := range sent {
		at := e.wallAt(e.samples + int64(s.Frame))
		if len(e.outputs) == 0 || at.IsZero() {
			return
		}
		still := false
		if slices.Contains(e.chainNames, s.Chain) {
			still = e.silentAt(s.Chain, e.samples+int64(s.Frame))
		}
		if ch, key, ok := s.Event.NoteOn(); ok {
			if e.sentNotes == nil {
				e.sentNotes = map[sentKey]bool{}
			}
			e.sentNotes[sentKey{s.Chain, ch, key}] = !still
		} else if ch, key, ok := s.Event.NoteOff(); ok {
			k := sentKey{s.Chain, ch, key}
			sent, known := e.sentNotes[k]
			delete(e.sentNotes, k)
			if known {
				still = !sent
			}
		}
		if still {
			continue
		}
		e.emit(Event{Kind: KindSent, At: at, BPM: e.bpm, Sent: s.Event})
	}
}

// silentAt reports whether a chain is muted, or left out, for what starts at a frame. e.mu is held.
func (e *Engine) silentAt(chain string, at int64) bool {
	return !audible(e.track(chain), e.anySolo()) || e.gatedAt(chain, at+OnTheLine) && e.gatedAt(chain, at+noteEarly)
}

// endMuted ends the MIDI notes that a chain sent and holds, once it is muted or left out: a mute is
// silence. The ends that the set sends for them later are then not sent: another chain may play those
// keys by then. e.mu is held.
func (e *Engine) endMuted() {
	at := e.wallAt(e.samples)
	if len(e.outputs) == 0 || at.IsZero() {
		return
	}
	for k, sent := range e.sentNotes {
		if sent && slices.Contains(e.chainNames, k.chain) && e.silentAt(k.chain, e.samples) {
			e.sentNotes[k] = false
			e.emit(Event{Kind: KindSent, At: at, BPM: e.bpm, Sent: lang.Event{Kind: lang.EventMIDI, Part: k.chain, Text: k.chain, Bytes: []int{0x80 | k.channel, k.key, 0}}})
		}
	}
}

// emitChainNote sends a chain's note to the outputs. e.mu is held.
func (e *Engine) emitChainNote(cn ChainNote, spb float64) {
	if len(e.outputs) == 0 {
		return
	}
	at := e.wallAt(e.samples + int64(cn.Frame))
	if at.IsZero() {
		return
	}
	t := e.track(cn.Chain)
	e.number(t)
	if !audible(t, e.anySolo()) {
		return
	}
	ev := Event{Kind: KindNote, At: at, Track: t.id, BPM: e.bpm, Params: synth.Params{Gain: 1, Speed: 1}, OwnMIDI: cn.OwnMIDI}
	if cn.Level > 0 {
		ev.Params.Gain = min(cn.Level, 1)
	}
	length := spb / 4
	if d := cn.Drum; d != "" {
		ev.Word = d
	} else {
		if cn.Note <= 0 {
			return
		}
		ev.Word = strconv.Itoa(int(math.Round(cn.Note)))
		ev.Params.Note = cn.Note
		ev.Params.Wave = cn.Voice // the Glicol synth, for an output with synths of its own (SuperDirt)
		if cn.Length > 0 {
			length = min(cn.Length*SampleRate, 4*spb)
		}
	}
	ev.Dur = time.Duration(length / SampleRate * float64(time.Second))
	e.emit(ev)
}

// ChainPlug is what a chain plays through plug-ins: an instrument that
// plays its notes in place of Glicol's synth, and effects its sound goes
// through, in order. The set says so in comments (glicol.Plugs).
type ChainPlug struct {
	Instrument string
	// SFZ, when set, is an instrument the built-in player plays the
	// chain's notes on (// keys plays sfz piano), in place of a plug-in.
	SFZ *synth.SFZ
	// Tone says that SFZ is the program's tone, which a language's notes play
	// for want of a voice. It does not stand in for a sample: a note that names
	// a drum is that sample, or silent.
	Tone bool
	// Effects are the effect plug-ins it goes through (by name); FX is
	// every effect, plug-in or built-in, in order (chainfx.go).
	Effects []string
	FX      []ChainFX
	// Sends are the shares of its sound it sends to buses.
	Sends []ChainSend
	// Velocity is how hard the instrument's notes are played, 0..1.
	Velocity float64
	// Drums has a note that names a drum play the sample of that name on
	// the chain: for a language that gives notes and no sound of its own.
	Drums bool
}

// SetChainPlugs says which chains play plug-ins (nil: none). The plug-ins
// must have been asked for (plugin.Host's Want and WantFX). Until an
// instrument is ready, and if it will not load, Glicol's own sound plays.
func (e *Engine) SetChainPlugs(m map[string]ChainPlug) {
	for _, st := range e.setChainPlugs(m) {
		st.giveBack() // with the engine's lock let go: what makes the sound does not wait for it
	}
}

// setChainPlugs is SetChainPlugs, and gives the effects that are let go.
func (e *Engine) setChainPlugs(m map[string]ChainPlug) []*fxState {
	e.mu.Lock()
	defer e.mu.Unlock()
	for name, cp := range e.chainPlugs {
		if cp.Instrument != "" && m[name].Instrument != cp.Instrument && e.plugins != nil {
			// the chain no longer plays it: let its notes go
			kept := e.plugOffs[:0]
			for _, o := range e.plugOffs {
				if o.name == cp.Instrument {
					e.plugins.Note(o.name, false, o.key, 0, 0)
					continue
				}
				kept = append(kept, o)
			}
			e.plugOffs = kept
		}
	}
	e.chainPlugs = m
	return e.letEffectsGo()
}

// othersGone is how many others may go after a chain before its effects are let go: four times the chains with effects of the fullest of 52 sets.
const othersGone = 16

// letEffectsGo lets go of the effects of the chains that went longest ago,
// those that more than othersGone others have gone after, and gives them.
// A chain is gone while there is none of its name, or it goes through no
// effect. Brought back while its effects are kept, it goes on with them,
// and what still rings in them is heard. e.mu is held.
func (e *Engine) letEffectsGo() (let []*fxState) {
	gone := func(name string) bool { return len(e.chainPlugs[name].FX) == 0 }
	e.goneFX = slices.DeleteFunc(e.goneFX, func(name string) bool { return !gone(name) })
	for _, name := range slices.Sorted(maps.Keys(e.chainFX)) { // of those that go at once, the same are kept each time
		if gone(name) && !slices.Contains(e.goneFX, name) {
			e.goneFX = append(e.goneFX, name)
		}
	}
	for len(e.goneFX)-1 > othersGone {
		let = append(let, e.chainFX[e.goneFX[0]]...)
		delete(e.chainFX, e.goneFX[0])
		e.goneFX = slices.Delete(e.goneFX, 0, 1)
	}
	return let
}

// PluginUsers are the chains and buses each plug-in is used on, by its
// name as the set gives it, each list in order.
func (e *Engine) PluginUsers() map[string][]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[string][]string{}
	for name, cp := range e.chainPlugs {
		if cp.Instrument != "" {
			out[cp.Instrument] = append(out[cp.Instrument], name)
		}
		for _, f := range cp.Effects {
			out[f] = append(out[f], name)
		}
	}
	for plug, bus := range e.busPlugs {
		out[plug] = append(out[plug], "bus "+bus)
	}
	for _, users := range out {
		slices.Sort(users)
	}
	return out
}

// chainInstrument is the instrument chain plays, when it is ready to.
// e.mu is held.
func (e *Engine) chainInstrument(chain string) string {
	cp := e.chainPlugs[chain]
	if cp.Instrument == "" || e.plugins == nil || e.plugins.Status(cp.Instrument) != plugin.Ready {
		return ""
	}
	return cp.Instrument
}

// chainPluginNote plays a chain's note on its instrument: as long as its
// synth's attack and decay (a beat at most when not known), as hard as
// the chain says. e.mu is held.
func (e *Engine) chainPluginNote(cn ChainNote, spb float64) {
	name := e.chainInstrument(cn.Chain)
	if name == "" || cn.Note <= 0 {
		return
	}
	t := e.track(cn.Chain)
	e.number(t)
	gate := spb / 4
	if cn.Length > 0 {
		gate = min(cn.Length*SampleRate, heldBeats*spb)
	}
	vel := e.chainPlugs[cn.Chain].Velocity
	if vel <= 0 {
		vel = 0.8
	}
	if cn.Level > 0 {
		vel = min(cn.Level, 1) // the note's own, where the set says it
	}
	h := Hit{At: e.samples + int64(cn.Frame), Track: cn.Chain, Gate: int(gate),
		Params: synth.Params{Note: cn.Note, Gain: 1}, Plugin: &PluginNote{Name: name, Velocity: vel}}
	if e.pluginNote(h, t, cn.Frame) && cn.SlideFrom > 0 && cn.Glide > 0 {
		e.slide(name, int(math.Round(cn.Note)), cn.SlideFrom-cn.Note, cn.Glide, cn.Frame)
	}
}

// chainsThroughPlugins makes this block's sound for each chain that plays
// plug-ins or an SFZ instrument: its instrument's in place of Glicol's
// (once it is ready; an SFZ instrument's samples are in sfz, by track),
// then through its effects. Effects that give their sound out late make
// their chain late: every chain is then held back to meet the latest
// (chainLate), so the chains stay in time with each other. It returns the
// plug-in instruments it took the sound of, which are not heard again by
// themselves. e.mu is held.
func (e *Engine) chainsThroughPlugins(names []string, bufs [][]float32, sfz map[string][]float32, n int) map[string]bool {
	clear(e.chainPre)
	var fx plugin.FXHost
	if e.plugins != nil {
		fx, _ = e.plugins.(plugin.FXHost)
	}
	// how late each chain's effects make it
	late, latest := map[string]int{}, 0
	for _, name := range names {
		if fx == nil {
			break
		}
		l := 0
		for _, f := range e.chainPlugs[name].Effects {
			if e.plugins.Status(f) == plugin.Ready {
				l += max(0, fx.Latency(f))
			}
		}
		l = min(l, maxLatency)
		late[name], latest = l, max(latest, l)
	}
	if latest != e.chainLate {
		e.chainLate = latest
	}
	keys := e.chainKeyNames()
	if len(e.chainPlugs) == 0 && latest == 0 && len(keys) == 0 {
		return nil
	}
	if e.chainPre == nil {
		e.chainPre, e.chainBuf, e.chainHold = map[string][]float32{}, map[string][]float32{}, map[string]*pdcDelay{}
	}
	if e.keysAt == nil {
		e.keysAt = map[string]int64{}
	}
	taken := map[string]bool{}
	// each chain's own sound first (Glicol's, or its instrument's), so an
	// effect can listen to any of them; then its effects
	type through struct {
		name string
		buf  []float32
	}
	var run []through
	for c, name := range names {
		cp, plays := e.chainPlugs[name]
		process := plays || latest > 0
		if (!process && !keys[name]) || len(bufs[c]) < 2*n {
			continue
		}
		buf := e.chainBuf[name]
		if cap(buf) < 2*n {
			buf = make([]float32, 2*n)
			e.chainBuf[name] = buf
		}
		buf = buf[:2*n]
		clear(buf)
		if inst := e.chainInstrument(name); inst != "" {
			taken[inst] = true
			if out := e.plugins.Out(inst); len(out) >= 2*n {
				for i := range buf {
					buf[i] = out[i] * 0.8 // as a plug-in's sound is heard on a track
				}
			}
		} else if cp.SFZ != nil {
			if t := e.tracks[name]; t != nil {
				copy(buf, sfz[name]) // its samples, already at a voice's level
			}
		} else {
			for i := range buf {
				buf[i] = bufs[c][i] * chainScale
			}
			if cp.Drums { // and with it the samples the sampler plays of its notes
				for i, x := range sfz[name] {
					buf[i] += x
				}
			}
		}
		if e.playsInstrument(name) {
			e.recordInstrument(name, buf, n) // a bounce of it: before its effects, as Glicol's is
		}
		if keys[name] {
			e.keepKey(name, buf)
		}
		if process {
			run = append(run, through{name, buf})
		}
	}
	for _, r := range run {
		name, buf := r.name, r.buf
		e.runChainFX(name, e.chainPlugs[name], buf, fx)
		// held back to meet the latest chain (a change starts from silence)
		h := e.chainHold[name]
		if h == nil {
			h = &pdcDelay{}
			e.chainHold[name] = h
		}
		h.run(buf, latest-late[name])
		e.chainPre[name] = buf
	}
	return taken
}

// SetSFZWait says whether a chain's SFZ note whose sample is not in memory
// waits for it to be read (a render), or is left out while it is read on
// the side, to play from its next time (playing live, where reading would
// hold the sound up).
func (e *Engine) SetSFZWait(wait bool) {
	e.mu.Lock()
	e.sfzWait = wait
	e.mu.Unlock()
}

// TakeSFZMissed is how many SFZ notes were left out since it was last
// asked, because their samples were still being read.
func (e *Engine) TakeSFZMissed() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := e.sfzMissed
	e.sfzMissed = 0
	return n
}

// chainSFZNote plays a chain's note on its SFZ instrument: each of the
// samples the instrument has for it, held for the synth's attack and decay
// (a beat at most when not known), as hard as the chain says. The hits
// join this block's queue, which starts next. e.mu is held.
func (e *Engine) chainSFZNote(cn ChainNote, spb float64) {
	cp := e.chainPlugs[cn.Chain]
	if cp.SFZ == nil || cn.Note <= 0 || cp.Tone && cn.Drum != "" {
		return
	}
	vel := cp.Velocity
	if vel <= 0 {
		vel = 0.8
	}
	e.sfzRand = e.sfzRand*6364136223846793005 + 1442695040888963407
	chance := float64(e.sfzRand>>11) / (1 << 53)
	layers := cp.SFZ.PlayWord(cn.Note, vel, chance, cn.Word)
	if len(layers) == 0 {
		return // nothing is mapped there: silent, as the instrument is
	}
	for _, l := range layers {
		if synth.SampleLoaded(l.Word) {
			continue
		}
		if e.sfzWait {
			synth.PreloadSample(l.Word)
			continue
		}
		for _, l := range layers {
			go synth.PreloadSample(l.Word)
		}
		e.sfzMissed++
		return
	}
	held := spb / 4 / SampleRate
	if cn.Length > 0 {
		held = min(cn.Length, heldBeats*spb/SampleRate)
	}
	t := e.track(cn.Chain)
	e.number(t)
	level := 1.0
	if cn.Level > 0 {
		level = min(cn.Level, 1)
	}
	for i, l := range layers {
		p := synth.Params{Gain: l.Gain * level, Pan: max(-1, min(1, l.Pan)), Speed: l.Speed, Start: l.Start, Finish: l.Finish,
			LoopA: l.LoopA, LoopB: l.LoopB, Attack: l.Attack, Release: l.Release}
		if cn.SlideFrom > 0 && cn.Glide > 0 {
			p.Bend, p.Glide = cn.SlideFrom-cn.Note, cn.Glide
		}
		if !l.OneShot {
			p.Held = held
		}
		if i == 0 {
			p.Note, p.Wave = cn.Note, "sfz" // the note it is, for whoever reads it
		}
		h := Hit{At: e.samples + int64(cn.Frame), Track: cn.Chain, Word: l.Word, Gate: int(held * SampleRate), Params: p, Label: 'z', FromChain: true}
		i := sort.Search(len(e.queue), func(i int) bool { return e.queue[i].At > h.At })
		e.queue = slices.Insert(e.queue, i, h)
	}
}

// chainDrumNote plays the sample a chain's note names as its drum, where
// the chain plays drums so (ChainPlug.Drums). One that is not in memory
// yet is read for the next time, and missed this once, as an instrument's
// is. e.mu is held.
func (e *Engine) chainDrumNote(cn ChainNote) {
	if cn.Drum == "" || cn.Sounded || !e.chainPlugs[cn.Chain].Drums {
		return
	}
	word, found := e.drumWords[cn.Drum]
	if !found {
		if !synth.SampleKnown(cn.Drum) && !synth.IsBuiltinSample(cn.Drum) {
			return // there is no such sample: silent. It is not kept, as one may be added
		}
		if !e.sfzWait { // found beside the sound, for the next time it is played
			e.sfzMissed++
			go func(name string) {
				word := drumWord(name)
				e.mu.Lock()
				e.setDrumWord(name, word)
				e.mu.Unlock()
			}(cn.Drum)
			return
		}
		word = drumWord(cn.Drum)
		e.setDrumWord(cn.Drum, word)
	}
	if word == "" {
		return // it could not be read: silent
	}
	if !synth.SampleLoaded(word) {
		if !e.sfzWait {
			go synth.PreloadSample(word)
			e.sfzMissed++
			return
		}
		synth.PreloadSample(word)
	}
	t := e.track(cn.Chain)
	e.number(t)
	level := 1.0
	if cn.Level > 0 {
		level = min(cn.Level, 1)
	}
	h := Hit{At: e.samples + int64(cn.Frame), Track: cn.Chain, Word: word, Params: synth.Params{Gain: level, Speed: 1}, Label: 'z', FromChain: true}
	i := sort.Search(len(e.queue), func(i int) bool { return e.queue[i].At > h.At })
	e.queue = slices.Insert(e.queue, i, h)
}

// drumWord is the word the sampler plays the sample called name by: one of
// the person's own under its name, one a module brings once it is read
// ("": there is none). It may read a file.
func drumWord(name string) string {
	if synth.SampleKnown(name) {
		return name
	}
	if synth.IsBuiltinSample(name) {
		if word, err := synth.BuiltinWord(name); err == nil {
			return word
		}
	}
	return ""
}

// setDrumWord keeps the word of a drum's sample. e.mu is held.
func (e *Engine) setDrumWord(name, word string) {
	if e.drumWords == nil || len(e.drumWords) > 4096 { // names without end are not kept
		e.drumWords = map[string]string{}
	}
	e.drumWords[name] = word
}

// sfzChainBufs readies this block's buffer for each chain that plays an
// SFZ instrument, by its track's number, for its samples to be added to.
// e.mu is held.
func (e *Engine) sfzChainBufs(n int) map[int][]float32 {
	if e.sfzOut == nil {
		e.sfzOut = map[string][]float32{}
	}
	var byID map[int][]float32
	for _, name := range e.blockChains {
		t := e.tracks[name]
		if (e.chainPlugs[name].SFZ == nil && !e.chainPlugs[name].Drums) || t == nil || t.id <= 0 {
			delete(e.sfzOut, name)
			continue
		}
		b := e.sfzOut[name]
		if cap(b) < 2*n {
			b = make([]float32, 2*n)
		}
		b = b[:2*n]
		clear(b)
		e.sfzOut[name] = b
		if byID == nil {
			byID = map[int][]float32{}
		}
		byID[t.id] = b
	}
	return byID
}
