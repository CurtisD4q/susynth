package ui

import (
	"fmt"
	"github.com/CurtisD4q/susynth/internal/soundfile"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	txt "github.com/CurtisD4q/min-base/text"
	"github.com/CurtisD4q/susynth/internal/audio"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/midi"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// The virtual MIDI device is a controller in the pane beside the code: a
// keyboard on the letter keys, eight pads and eight faders. It needs
// nothing outside the program. What it sends are MIDI messages, taken in
// where a real controller's are (midiGot), so the set's // midi lines say
// what its pads and faders do, MIDI learn ties a fader to a strip or a
// plug-in's control, and // midi notes play CHAIN says what its keys play.

// The device's MIDI numbers: its keys play on channel 1, its pads are
// notes 36 to 43 on the drum channel, and its faders are controls 20 to 27.
const (
	vdPads, vdFaders = midi.DevicePads, midi.DeviceFaders
	vdPadNote        = midi.DevicePadNote
	vdFaderCC        = midi.DeviceFaderCC
	vdKeyChannel     = midi.DeviceChannel
)

// vdKeys are the letter keys as a piano: the home row is the white keys
// from C, the row above the black ones.
const vdKeys = "awsedftgyhujkolp;"

// vdLengths are the lengths a note played can have, in beats: a terminal
// says when a key goes down and not when it comes up.
var vdLengths = []float64{0.25, 0.5, 1, 2, 4}

// vdevice is the virtual device as it stands.
type vdevice struct {
	octave   int // of the key a: 4 is middle C
	velocity int
	length   int               // into vdLengths
	view     vdView            // which device's window is shown (vdviews.go)
	recBy    string            // what played the take being recorded (the log's)
	help     bool              // ? shows the keys in full, in place of the device
	shared   bool              // drawn side by side with the others, with one foot between them
	shown    [vdFaders]float64 // where each fader is drawn (vdShown)
	sel      int               // the pad (0-7) or fader (8-15) under the cursor
	faders   [vdFaders]int
	last     string // the last note played, to show
	lastKey  rune
	started  bool
	// rec: a take is being recorded, from the bar that began on beat
	// recFrom, of the notes recNotes
	rec      bool
	recFrom  float64
	recNotes []songmodel.HandNote
	// auto: the device chose the quick output's buffer, and takes it up
	// when the sound drops out; drops are the dropouts of the last seconds
	auto  bool
	drops []time.Time
}

const vdHints = "letters play  z x octave  c v velocity  b n length  r record  ␣ stop  , . takes  1-8 pads  ←→ ↑↓ ⏎ pads and faders  m keys play…  q quicker  / how late  Esc back"

func (a *App) vdInit() {
	if a.vd.started {
		return
	}
	a.vd = vdevice{octave: 4, velocity: 100, length: 1, sel: vdPads, started: true, auto: a.vd.auto, view: a.vd.view}
	for i := range a.vd.faders {
		a.vd.faders[i], a.vd.shown[i] = 100, 100
	}
}

// quickest is the output with the least delay, and whether it is here; a
// test gives its own.
var quickest = audio.Quickest

// serverQuantum is the sound server's chunk; a test gives its own.
var serverQuantum = audio.ServerQuantum

// vdFirstBuffer is the buffer the device first asks the quick output for,
// in ms, when the person has chosen none: from there it goes up by itself
// if the sound drops out (deviceDropped), and q takes it down a step.
const vdFirstBuffer = 10

// heardIn says how late a key is heard, as far as the program can know.
func (a *App) heardIn() string {
	ahead := a.eng.Ahead()
	said := fmt.Sprintf("a key is heard about %d ms on", ahead.Milliseconds())
	if q, ok := serverQuantum(); ok && q.Duration() > 5*time.Millisecond {
		said += fmt.Sprintf(", and the sound server's chunk of %d ms after that", q.Duration().Milliseconds())
	}
	return said
}

// goQuick has the sound go out by the output with the least delay, and
// its buffer be small, so a key is heard as soon as can be. The output is
// opened anew, which stops the sound for a moment: asked says the person
// asked for that (q); unasked, it is done only while nothing plays. Asked
// again on the quick output, it takes the buffer down a step. It says how
// late a key is heard.
func (a *App) goQuick(asked bool) string {
	name, ok := quickest()
	playing := a.seq != nil && a.seq.Running()
	switch {
	case !ok && !audio.LowLatency(a.sink):
		return a.heardIn() + ": this computer has no quicker output"
	case audio.LowLatency(a.sink) && !asked:
		return a.heardIn() + " · q tries a smaller buffer"
	case audio.LowLatency(a.sink):
		at := slices.Index(lowBuffers, int(audio.LowLatencyBuffer().Milliseconds()))
		if at <= 0 {
			return a.heardIn() + ": the buffer is the smallest there is"
		}
		a.vd.auto, a.vd.drops = true, nil
		a.stepLowBuffer(-1)
		return fmt.Sprintf("a buffer of %d ms: %s · it goes up again by itself if the sound drops out", audio.LowLatencyBuffer().Milliseconds(), a.heardIn())
	case !asked && playing:
		return a.heardIn() + " · q goes to the quick output (the sound stops for a moment)"
	}
	if a.cfg.LowBuffer == 0 { // none chosen: the device chooses, and watches it
		a.cfg.LowBuffer = vdFirstBuffer
		a.applyLowBuffer()
		a.vd.auto, a.vd.drops = true, nil
	}
	a.cfg.Sink = name
	a.saveConfig()
	a.startAudio(name)
	if !audio.LowLatency(a.sink) {
		return "the quick output would not open: " + a.heardIn()
	}
	return "the sound goes out by the quick output now: " + a.heardIn()
}

// deviceDropped is told of each dropout: while the device is choosing the
// buffer, two within ten seconds take it up a step, so that what plays
// stays whole. A buffer the person set in Settings is left as they set it.
func (a *App) deviceDropped(cause engine.DropCause) {
	if !a.vd.auto || !audio.LowLatency(a.sink) || (cause != engine.DropOutput && cause != engine.DropWaited && cause != engine.DropWaitedNoRT) {
		return
	}
	now := time.Now()
	a.vd.drops = append(a.vd.drops, now)
	for len(a.vd.drops) > 0 && now.Sub(a.vd.drops[0]) > 10*time.Second {
		a.vd.drops = a.vd.drops[1:]
	}
	if len(a.vd.drops) < 2 {
		return
	}
	a.vd.drops = nil
	was := audio.LowLatencyBuffer().Milliseconds()
	if int(was) >= lowBuffers[len(lowBuffers)-1] {
		return
	}
	a.stepLowBuffer(1)
	a.say(fmt.Sprintf("the sound dropped out with a buffer of %d ms: it is %d ms now · %s", was, audio.LowLatencyBuffer().Milliseconds(), a.heardIn()), false)
}

// timeKey (/ on the device) plays a click and says what is known of how
// late a key is heard: how long the last note waited for the engine, how
// far ahead of the output the engine works, and the sound server's chunk,
// with the command that makes that smaller.
func (a *App) timeKey() {
	const n = engine.SampleRate / 200 // 5 ms
	click := make([]float32, n)
	for i := range click {
		click[i] = float32(0.5 * math.Sin(2*math.Pi*1000*float64(i)/engine.SampleRate) * float64(n-i) / n)
	}
	a.eng.PlayPreview(click, click)
	parts := []string{fmt.Sprintf("the click is heard about %d ms after the key", a.eng.Ahead().Milliseconds())}
	if a.seq != nil {
		if w := a.seq.LiveWait(); w > 0 {
			parts = append(parts, fmt.Sprintf("the last note waited %.1f ms for the engine", float64(w.Microseconds())/1000))
		}
	}
	if q, ok := serverQuantum(); ok {
		chunk := fmt.Sprintf("the sound server works in chunks of %d ms", q.Duration().Milliseconds())
		if q.Duration() > 5*time.Millisecond {
			chunk += ": " + audio.LowerQuantum(128) + " makes them 3 ms"
		}
		parts = append(parts, chunk)
	}
	if !audio.LowLatency(a.sink) {
		parts = append(parts, "q goes to the quick output")
	}
	a.say(strings.Join(parts, " · "), false)
}

// showDevice (Alt+K) puts the virtual MIDI device in the pane and gives it
// the keys.
func (a *App) showDevice() {
	if a.page != pagePlay {
		a.gotoPage(pagePlay)
	}
	a.vdInit()
	a.setCodeOnly(false)
	a.side, a.tp.focus = sideDevice, true
	set := a.heardSet()
	delay := a.goQuick(false)
	switch {
	case len(set.MidiPlays) == 0:
		a.say(a.w("the MIDI device has the keys: the letters are a piano · m says which {part} they play · ")+delay, false)
	default:
		a.say("the MIDI device has the keys: the letters play "+a.vdPlays(set)+" · "+delay, false)
	}
}

// vdPlays names the chains the keys play.
func (a *App) vdPlays(set *songmodel.Set) string {
	var names []string
	for _, p := range set.MidiPlays {
		names = append(names, p.Part)
	}
	return strings.Join(names, " and ")
}

// vdSend is the device sending a MIDI message: it is taken in as one from
// a controller is.
func (a *App) vdSend(kind string, channel int, values ...int) {
	// its faders are learnt from and move what is learnt with no MIDI
	// input open (the setting is off until a controller is plugged in):
	// the queue the input makes is made here too
	if a.midiCC == nil {
		a.midiCC = make(chan midi.Message, 256)
	}
	a.midiGot(midi.DevicePort, midi.Message{Kind: kind, Channel: channel, Values: values})
}

var noteNames = []string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}

func noteName(n int) string { return noteNames[n%12] + strconv.Itoa(n/12-1) }

// heardBeat is the beat that is heard now: what a player plays to. A test
// gives its own.
func (a *App) heardBeat() float64 {
	if a.vdBeat != nil {
		return a.vdBeat()
	}
	return a.eng.BeatAt(int64(a.eng.Heard() * engine.SampleRate))
}

// recStart (r) begins a take: what is played from here is kept, counted
// from the bar that is playing.
func (a *App) recStart() {
	set := a.heardSet()
	switch {
	case a.vd.rec:
		a.recStop()
		return
	case len(set.MidiPlays) == 0:
		a.say(a.w("nothing to record on: m says which {part} the keys play"), true)
		return
	case a.seq == nil || !a.seq.Running():
		a.say("a take is played to the set: Alt+Enter runs it, then r records", true)
		return
	}
	now := a.heardBeat()
	a.vd.rec, a.vd.recFrom, a.vd.recNotes = true, math.Floor(now/a.eng.Bar())*a.eng.Bar(), nil
	a.say(fmt.Sprintf("recording on %s, from this bar · play · Space stops and writes the take (%d bars at most)", set.MidiPlays[0].Part, a.maxTakeBars()), false)
}

// recNote keeps a note played while a take is recorded, and ends the take
// when it is as long as a take can be.
func (a *App) recNote(note, velocity int) { a.recNoteAt(a.heardBeat(), note, velocity) }

// recNoteAt is recNote for a note played when beat at was heard.
func (a *App) recNoteAt(at float64, note, velocity int) {
	if !a.vd.rec {
		return
	}
	beat := at - a.vd.recFrom
	if beat >= a.eng.Bar()*float64(a.maxTakeBars())-0.125 {
		a.recStop()
		return
	}
	a.vd.recNotes = append(a.vd.recNotes, songmodel.HandNote{Beat: beat, Note: note, Velocity: velocity})
}

// recStop (Space, or r again) ends the take and writes it into the set as
// a chain of its own, which the chain it was played on plays from then on.
func (a *App) recStop() {
	if !a.vd.rec {
		a.say("nothing is being recorded: r starts a take", false)
		return
	}
	notes, from := a.vd.recNotes, a.vd.recFrom
	a.vd.rec, a.vd.recNotes = false, nil
	if len(notes) == 0 {
		a.say("the take has no notes: nothing is written", false)
		return
	}
	set := a.song()
	plays := a.heardSet().MidiPlays // the set's, or its sound file's
	if len(plays) == 0 {
		a.say(a.w("the set no longer says which {part} the keys play: the take is not written"), true)
		return
	}
	chain := plays[0].Part
	keeper, ok := a.takeKeeper()
	if !ok {
		a.cannot("write what is played as a take")
		return
	}
	takeSteps, _, takeVoices := keeper.TakeLimits()
	bars := keeper.TakeBars(max(a.heardBeat()-from, notes[len(notes)-1].Beat+0.25), a.eng.Bar())
	seq, vel, lost := keeper.TakeCode(notes, bars, a.eng.Bar())
	lenSteps := 0.0
	if kind := a.eng.Instrument(chain); kind == "plugin" || kind == "sfz" { // an instrument holds its notes
		lenSteps = vdLengths[a.vd.length] * float64(takeSteps) / 4
	}
	edits, take, err := keeper.AddTake(set.Text(), chain, seq, vel, lenSteps)
	if err != nil {
		a.say("the take is not written: "+withoutPath(err), true)
		return
	}
	r, ok := a.editsOf(set, edits)
	if !ok {
		return
	}
	a.rewrite("", r)
	count := keeper.TakeNotes(seq)
	a.logTake(chain, take, count, bars)
	said := fmt.Sprintf("take %d: %s, %s on sixteenths, is what %s plays", take, txt.Count(bars, "bar"), txt.Count(count, "note"), chain)
	if v := strings.Count(seq, " | "); v > 0 { // a chord: a ~chain for each note past the first
		said += fmt.Sprintf(" · its chords are in %s", txt.Count(v, "~chain"))
	}
	if lost > 0 {
		said += fmt.Sprintf(" · %s went (a note twice on a step, or past a chord of %d)", txt.Count(lost, "note"), takeVoices)
	}
	if a.seq != nil && a.seq.Running() {
		a.eval(false)
		said += " · " + a.heardWhen()
	}
	a.say(said+" · , and . go between the takes · ^Z takes it back", false)
}

// stepTake (, and .) has the chain the keys play go to the take before or
// after the one it plays.
func (a *App) stepTake(d int) {
	set := a.song()
	plays := a.heardSet().MidiPlays // the set's, or its sound file's
	if len(plays) == 0 {
		a.say(a.w("m says which {part} the keys play: its takes are gone between here"), false)
		return
	}
	chain := plays[0].Part
	takes, now := a.keptTakes(set, chain)
	if len(takes) == 0 {
		a.say(chain+" has no takes yet: r records one", false)
		return
	}
	at := slices.IndexFunc(takes, func(t songmodel.KeptTake) bool { return t.N == now })
	if at < 0 { // its notes are none of the takes: the first, or the last
		at = 0
		if d < 0 {
			at = len(takes) - 1
		}
	} else {
		at = ((at+d)%len(takes) + len(takes)) % len(takes)
	}
	keeper, ok := a.takeKeeper()
	if !ok {
		a.cannot("keep takes")
		return
	}
	edits, err := keeper.UseTake(set.Text(), chain, takes[at].N)
	if err != nil {
		a.say(err.Error(), true)
		return
	}
	r, ok := a.editsOf(set, edits)
	if !ok {
		return
	}
	a.rewrite("", r)
	a.markTake(chain, takes[at].N)
	said := fmt.Sprintf("%s plays take %d (%d of %d)", chain, takes[at].N, at+1, len(takes))
	if takes[at].N == 0 {
		said = fmt.Sprintf("%s plays the notes it had before the takes (%d of %d)", chain, at+1, len(takes))
	}
	if a.seq != nil && a.seq.Running() {
		a.eval(false)
		said += " · " + a.heardWhen()
	}
	a.say(said, false)
}

// useTake has the chain the keys play play take n.
func (a *App) useTake(n int) {
	set := a.song()
	plays := a.heardSet().MidiPlays // the set's, or its sound file's
	if len(plays) == 0 {
		a.say(a.w("the set does not say which {part} the keys play, so it has no takes"), true)
		return
	}
	chain := plays[0].Part
	keeper, ok := a.takeKeeper()
	if !ok {
		a.cannot("keep takes")
		return
	}
	edits, err := keeper.UseTake(set.Text(), chain, n)
	if err != nil {
		a.say(err.Error(), true)
		return
	}
	r, ok := a.editsOf(set, edits)
	if !ok {
		return
	}
	a.rewrite("", r)
	a.markTake(chain, n)
	said := fmt.Sprintf("%s plays take %d", chain, n)
	if a.seq != nil && a.seq.Running() {
		a.eval(false)
		said += " · " + a.heardWhen()
	}
	a.say(said, false)
}

// vdNote plays the note of a letter key.
func (a *App) vdNote(r rune) {
	i := strings.IndexRune(vdKeys, r)
	note := 12*(a.vd.octave+1) + i
	if note < 0 || note > 127 {
		a.say(fmt.Sprintf("octave %d has no such key: a MIDI note is from 0 to 127", a.vd.octave), true)
		return
	}
	a.vd.last, a.vd.lastKey = noteName(note), r
	set := a.heardSet()
	if len(set.MidiPlays) == 0 {
		a.say(noteName(note)+a.w(" plays nothing yet: m says which {part} the keys play ({//} midi notes play {PART})"), false)
		return
	}
	if a.seq == nil || !a.seq.Running() {
		a.say(noteName(note)+": the set is not playing — Alt+Enter runs it, and the keys play "+a.vdPlays(set), false)
		return
	}
	a.seq.SetLiveLength(vdLengths[a.vd.length])
	a.vdSend("note_on", vdKeyChannel, note, a.vd.velocity)
	a.vd.recBy = "MIDI device"
	a.recNote(note, a.vd.velocity)
	// what is not heard, and why
	var silent []string
	for _, p := range set.MidiPlays {
		switch a.eng.Instrument(p.Part) {
		case "":
			silent = append(silent, p.Part+" is not playing (run the set again)")
		case engine.OwnSound:
			if !a.seq.Voiced(p.Part) {
				silent = append(silent, p.Part+" does not sound the keys (the log says why): a seq into a synth, a drum or sp does, and so does a chain that plays a plug-in or an sfz instrument")
			}
		}
	}
	if len(silent) > 0 {
		a.say(noteName(note)+" · "+strings.Join(silent, " · "), false)
		return
	}
	a.say(fmt.Sprintf("%s · velocity %d", noteName(note), a.vd.velocity), false)
}

// vdMapOf is what the set has a pad or fader of the device do, and whether
// it says.
func vdMapOf(set *songmodel.Set, sel int) (songmodel.MidiMap, bool) {
	cc, number := sel >= vdPads, vdPadNote+sel
	if cc {
		number = vdFaderCC + sel - vdPads
	}
	for _, m := range set.MidiMaps {
		if m.CC == cc && m.Number == number && m.Bad == "" && (m.Channel == 0 || cc && m.Channel == vdKeyChannel || !cc && m.Channel == live.DrumChannel) {
			return m, true
		}
	}
	return songmodel.MidiMap{}, false
}

// vdLearnt is what MIDI learn has tied a fader to, "" for nothing.
func (a *App) vdLearnt(fader int) string {
	for _, b := range a.cfg.MidiMap {
		if b.Channel == vdKeyChannel && b.Control == vdFaderCC+fader {
			return targetName(b.Target)
		}
	}
	return ""
}

// deviceLine is what the pane's title bar says beside "MIDI device": the
// chain the keys play, and the take being recorded.
func (a *App) deviceLine() string {
	a.vdInit()
	set := a.heardSet()
	plays := "nothing yet (m)"
	if len(set.MidiPlays) > 0 {
		plays = a.vdPlays(set)
	}
	if v := &a.vd; v.rec {
		return fmt.Sprintf("● REC bar %d · %s · keys play %s", int((a.heardBeat()-v.recFrom)/4)+1, txt.Count(len(v.recNotes), "note"), plays)
	}
	return "keys play " + plays
}

func (a *App) drawDevice(f *frame, w, h int) {
	a.vdInit()
	switch a.vd.view {
	case vdKeyboard:
		a.drawKeyboard(f, w, h)
	case vdPadGrid:
		a.drawPadGrid(f, w, h)
	case vdFaderBank:
		a.drawFaderBank(f, w, h)
	default:
		a.drawDeviceAll(f, w, h)
	}
}

// vdFader moves fader i to value (0-127) and sends it, as a fader of a
// MIDI device does.
func (a *App) vdFader(i, value int) {
	v := &a.vd
	value = max(0, min(127, value))
	v.faders[i], v.shown[i] = value, float64(value) // moved here: it does not glide
	learning := a.learning != ""
	a.vdSend("control_change", vdKeyChannel, vdFaderCC+i, value)
	a.pollMidi() // what was learnt moves now, not with the next frame
	if learning && a.learning == "" {
		return // this move was learnt from: what it was tied to has just been said
	}
	does := "moves nothing yet: Enter says what, or l on the Mixer learns it"
	if m, ok := vdMapOf(a.heardSet(), vdPads+i); ok {
		does = m.Text()
	} else if t := a.vdLearnt(i); t != "" {
		does = t
	}
	a.say(fmt.Sprintf("fader %d at %d · %s", i+1, value, does), false)
}

// deviceKey is a key while the virtual MIDI device has the keys.
func (a *App) deviceKey(k key) {
	a.vdInit()
	switch {
	case k.kind == kEsc:
		a.tp.focus = false
		a.say("keys back to the editor", false)
		return
	case k.kind == kCtrl:
		a.ctrlKey(k.r)
		return
	}
	v := &a.vd
	isRune := func(rs string) bool { return k.kind == kRune && !k.alt && strings.ContainsRune(rs, k.r) }
	fader := v.sel - vdPads
	moveFader := func(d int) {
		if fader >= 0 {
			a.vdFader(fader, v.faders[fader]+d)
		}
	}
	hitPad := func(i int) {
		v.sel = i
		m, ok := vdMapOf(a.heardSet(), i)
		if !ok {
			a.say(fmt.Sprintf(a.w("pad %d does nothing yet: Enter says what (next section · section NAME · hold · toggles {PART})"), i+1), false)
			return
		}
		if a.seq == nil || !a.seq.Running() {
			a.say(fmt.Sprintf("pad %d (%s): the set is not playing — Alt+Enter runs it", i+1, m.Text()), false)
			return
		}
		a.vdSend("note_on", live.DrumChannel, vdPadNote+i, 127)
		a.say(fmt.Sprintf("pad %d · %s", i+1, m.Text()), false)
	}
	switch {
	case k.kind == kRune && !k.alt && strings.ContainsRune(vdKeys, k.r):
		a.vdNote(k.r)
	case isRune("zx"):
		v.octave = max(-1, min(8, v.octave+map[rune]int{'z': -1, 'x': 1}[k.r]))
		a.say(fmt.Sprintf("octave %d: a is %s", v.octave, noteName(12*(v.octave+1))), false)
	case isRune("cv"):
		v.velocity = max(1, min(127, v.velocity+map[rune]int{'c': -10, 'v': 10}[k.r]))
		a.say(fmt.Sprintf("velocity %d", v.velocity), false)
	case isRune("bn"):
		v.length = max(0, min(len(vdLengths)-1, v.length+map[rune]int{'b': -1, 'n': 1}[k.r]))
		a.say("a note is held "+strconv.FormatFloat(vdLengths[v.length], 'f', -1, 64)+" beats", false)
	case k.kind == kRune && !k.alt && k.r >= '1' && k.r <= '8':
		hitPad(int(k.r - '1'))
	case k.kind == kLeft:
		v.sel = max(v.sel-1, 0)
	case k.kind == kRight:
		v.sel = min(v.sel+1, vdPads+vdFaders-1)
	case k.kind == kUp && fader >= 0:
		moveFader(4)
	case k.kind == kDown && fader >= 0:
		moveFader(-4)
	case k.kind == kPgUp:
		moveFader(16)
	case k.kind == kPgDn:
		moveFader(-16)
	case k.kind == kUp || k.kind == kDown:
		hitPad(v.sel)
	case k.kind == kEnter:
		set := a.song()
		was := ""
		if m, ok := vdMapOf(a.heardSet(), v.sel); ok {
			was = m.Text()
		}
		a.askMap(set, fader, was)
	case isRune("?"):
		v.help = !v.help
	case isRune("r"):
		a.recStart()
	case isRune(" "):
		a.recStop()
	case isRune(",."):
		a.stepTake(map[rune]int{',': -1, '.': 1}[k.r])
	case isRune("q"):
		a.say(a.goQuick(true), false)
	case isRune("/"):
		a.timeKey()
	case isRune("m"):
		set := a.song()
		was := ""
		if plays := a.heardSet().MidiPlays; len(plays) > 0 {
			was = plays[0].Part
		} else if c, ok := set.PartAt(a.ed.row + 1); ok && set.Hears(c.Name) {
			was = c.Name
		}
		a.askPlays(set, was)
	}
}

// deviceTyped takes what was typed for a pad or fader, or for the chain
// the keys play, and writes it into the set as its // midi line.
func (a *App) deviceTyped(kind, typed string) {
	set := a.song()
	typed = strings.TrimSpace(typed)
	written := func(r *songmodel.Rewrite, err error, said string) {
		if err != nil {
			a.say(err.Error(), true)
			return
		}
		if !r.Changed() {
			a.say(said, false)
			return
		}
		a.rewrite("", r)
		if a.seq != nil && a.seq.Running() {
			a.eval(false)
			said += " · " + a.heardWhen()
		} else {
			said += " · it does so once the set runs (Alt+Enter)"
		}
		a.say(said, false)
	}
	switch kind {
	case "vdmap":
		sel := a.vd.sel
		cc, number, what := sel >= vdPads, vdPadNote+sel, fmt.Sprintf("pad %d", sel+1)
		if cc {
			number, what = vdFaderCC+sel-vdPads, fmt.Sprintf("fader %d", sel-vdPads+1)
		}
		if typed == "nothing" {
			typed = ""
		}
		r, err := set.SetMidi(cc, number, typed)
		said := what + ": " + typed
		if typed == "" {
			said = what + " does nothing"
		}
		// the song's wiring goes in its sound file; where the set has a
		// line of its own for the pad or fader, that line is the one changed
		if _, own := vdMapOf(set, sel); err == nil && !own && a.setFile != "" {
			if a.editSound(func(text string) (string, error) {
				return soundfile.PutMidi(text, cc, number, 0, typed, midi.Tag(midi.DevicePort, cc, number, 0)), nil
			}) {
				a.wired(said)
			}
			return
		}
		written(r, err, said)
	case "vdplay":
		if len(set.MidiPlays) == 0 && a.setFile != "" { // not the set's to say: the sound file's
			chain, said := typed, "the keys play "+typed
			if typed == "" || typed == "nothing" {
				chain, said = "", a.w("the keys play no {part}")
			} else if !set.Hears(typed) {
				_, err := set.SetMidiPlay(typed, true)
				a.say(err.Error(), true)
				return
			}
			if a.editSound(func(text string) (string, error) { return soundfile.PutMidiPlay(text, chain), nil }) {
				a.wired(said)
			}
			return
		}
		if typed == "" || typed == "nothing" {
			r := set.Rewrite()
			for _, p := range set.MidiPlays {
				r.Delete(p.Line)
			}
			written(r, nil, a.w("the keys play no {part}"))
			return
		}
		r, err := set.SetMidiPlay(typed, true)
		if err == nil {
			for _, p := range set.MidiPlays { // one chain at a time from here: the others' lines go
				if p.Part != typed {
					r.Delete(p.Line)
				}
			}
		}
		written(r, err, "the keys play "+typed)
	}
}
