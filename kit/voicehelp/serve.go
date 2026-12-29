package voicehelp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/CurtisD4q/susynth/kit/beside"
	"github.com/CurtisD4q/susynth/kit/fpu"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// Source is the voices a helper has.
type Source interface {
	// Names are what it can sound. They do not change while it runs.
	Names() Names
	// Open gives the voices of a player: a set that plays, at so many frames a
	// second. Those of two players are asked beside each other.
	Open(rate int) Voices
}

// Voices are what sounds the notes of one player. Start is called from the
// thread that makes the player's sound, and is to be quick.
type Voices interface {
	// Start gives what sounds a note, from its first frame. An error is why it
	// cannot be: the note is silent, and the person is told.
	Start(ev lang.Event) (Voice, error)
}

// Voice is a note as it sounds.
type Voice interface {
	// Make adds the note's next frames to out: stereo, one sample of each side
	// in turn, where 1 is full scale at the master with every fader as it
	// begins. more is false once it is over, and it is then asked no more.
	Make(out []float32) (more bool)
}

// Skipper is a Voice that can go on some frames without making them: what sounds when the helper
// was held up is then where it would be, and ends when it would. more is as Make's. One that cannot
// goes on from where it was, and ends as much later as was not made. A long note whose start was
// missed is begun part-way with it: a voice without it is left out then.
type Skipper interface {
	Voice
	Skip(frames int) (more bool)
}

// Preparer is Voices that are told of each note as it comes, about a tenth of a
// second or more before it starts, on a thread of its own: to read a sample's
// file, say, that Start is to find in memory.
type Preparer interface {
	Prepare(ev lang.Event)
}

// Parts is Voices that do something to the whole sound of a part, last of all: a
// mixer's level, say, or its filters, which come after the effects.
type Parts interface {
	// Part gives what does it, for one part, as the part first sounds.
	Part() Part
}

// Part is the last stage of a part's sound.
type Part interface {
	// Process turns the part's sound, its notes and what comes out of its effects
	// added together, into what is heard. Stereo, one sample of each side in turn. It
	// is given all of it, silence too, in order, and what comes out is not to
	// depend on how many frames it is given at once. A part goes on for as long as
	// what comes out is not 0.
	Process(x []float32)
}

// Teller is a Source that has something to say to the person, now and then. It
// is given what says it before anything else is asked of it.
type Teller interface {
	Tell(say func(text string))
}

// Serve answers susynth from in on out with the voices of src, until in ends. It
// is the whole of a helper's main when it is started with Arg.
func Serve(src Source, in io.Reader, out io.Writer) error {
	var mu sync.Mutex
	say := func(fields ...string) {
		line := strings.Join(fields, "\t") + "\n"
		mu.Lock()
		defer mu.Unlock()
		io.WriteString(out, line)
	}
	say(hello())
	if t, ok := src.(Teller); ok {
		t.Tell(func(text string) { say("say", Words(text)) })
	}
	players := map[string]*served{}
	sounds := &shelf{}
	samples := make(chan []string, 256)
	defer close(samples)
	go sounds.takes(samples, say)
	defer func() {
		for _, p := range players {
			p.tell(told{what: "close"})
		}
	}()
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), MostLine)
	for sc.Scan() {
		f := strings.SplitN(sc.Text(), "\t", 4)
		var p *served
		if len(f) > 1 {
			p = players[f[1]]
		}
		switch {
		case f[0] == "names" && len(f) == 1:
			b, err := json.Marshal(src.Names())
			if err != nil {
				return err
			}
			say("names", string(b))
		case f[0] == "open" && len(f) == 4 && p == nil:
			rate, err := strconv.Atoi(f[2])
			if err == nil && (rate < 8000 || rate > MostRate) {
				err = errRate
			}
			if err == nil {
				p, err = openServed(f[1], rate, f[3], say)
			}
			if err != nil {
				say("refused", f[1], Words(err.Error()))
				continue
			}
			p.handed = sounds
			players[f[1]] = p
			say("opened", f[1])
			go p.run(src)
		case f[0] == "notes" && len(f) >= 3:
			var g Given
			if err := json.Unmarshal([]byte(strings.Join(f[2:], "\t")), &g); err != nil {
				return fmt.Errorf("notes that are not read: %w", err)
			}
			if p != nil { // one that was refused is told all the same
				p.tell(told{what: "notes", given: g})
			}
		case f[0] == "restart" && len(f) == 4:
			era, err1 := strconv.ParseUint(f[2], 10, 32)
			frame, err2 := strconv.ParseInt(f[3], 10, 64)
			if err1 != nil || err2 != nil || frame < 0 {
				return errors.New("a line that starts nothing again")
			}
			if p != nil {
				p.tell(told{what: "restart", era: uint32(era), frame: frame})
			}
		case f[0] == "close" && len(f) == 2:
			if p != nil {
				p.tell(told{what: "close"})
				delete(players, f[1])
			}
		case f[0] == "sample" || f[0] == "unsample":
			line := sampleLine(sc.Text())
			if line == nil {
				return errors.New("a line that is of no sample")
			}
			samples <- line
		default:
			return errors.New("a line that is none of " + Protocol + "'s")
		}
	}
	return sc.Err()
}

// told is a line for a player, done in the order the lines came.
type told struct {
	what  string
	given Given
	era   uint32
	frame int64
}

// served is a player in the helper.
type served struct {
	id     string
	rate   int
	reg    *beside.Region
	mem    Mem
	say    func(fields ...string)
	handed *shelf // the samples that are not the helper's own

	mu    sync.Mutex
	lines []told

	// what follows is run's own
	era      uint32
	base     int64 // the frame the era began at
	made     int64
	upTo     int64 // all notes before it are given
	notes    []waiting
	sounding []*sounding
	graph    *graph // the effects in the set's code
	steps    bool   // it has one, and so makes its sound in whole blocks (Block)
	used     []int  // the slots that have been written since they were last known to be silent
	bufs     [Slots][]float32
	stages   [Slots]Part     // the last of each part's sound; nil: none yet, or none at all
	wrongs   map[string]bool // what has been said of its notes
}

// waiting is a note, or what else the code has happen, that waits for its moment.
type waiting struct {
	Note
	into *unit // the effect it plays into, of its part
}

// sounding is a voice, and the slot it sounds in, or the effect.
type sounding struct {
	id      int64
	slot    int
	into    *unit
	line    int
	name    string
	v       Voice
	changes []change // of the frames that are being made
}

func openServed(id string, rate int, path string, say func(...string)) (*served, error) {
	reg, err := beside.Open(path, MemSize)
	if err != nil {
		return nil, err
	}
	mem, err := MemOf(reg)
	if err != nil {
		reg.Close()
		return nil, err
	}
	return &served{id: id, rate: rate, reg: reg, mem: mem, say: say, wrongs: map[string]bool{}}, nil
}

// tell keeps a line for the player, and wakes it. It never waits: the helper
// goes on reading whatever a voice does.
func (p *served) tell(t told) {
	p.mu.Lock()
	p.lines = append(p.lines, t)
	turn := p.mem.turn
	p.mu.Unlock()
	if t.what != "close" { // the memory may be gone as it is read
		beside.Wake(turn)
	}
}

// run makes the player's sound until it is closed.
func (p *served) run(src Source) {
	defer fpu.NoDenormals()() // as susynth's own render threads
	defer p.reg.Close()
	voices := src.Open(p.rate)
	early := newEarly(voices)
	defer early.close()
	p.graph = newGraph(voices, p.rate, p.wrong)
	for {
		p.mu.Lock()
		lines := p.lines
		p.lines = nil
		p.mu.Unlock()
		for _, t := range lines {
			switch t.what {
			case "close":
				return
			case "restart":
				p.restart(t)
				early.forget()
			case "notes":
				p.take(t.given)
				early.add(t.given.Notes)
			}
		}
		read := p.mem.readTo()
		at := p.base
		if read.Era() == p.era&eraMask {
			at = max(at, read.Frame())
		}
		if at > p.made {
			p.skip(voices, at)
		}
		n := min(min(p.upTo, at+AheadOf(p.rate))-p.made, Chunk)
		if p.steps { // to the end of a block of its count: where an effect is cut is not to go by when this runs
			n -= (p.made + n - p.base) % Block
		}
		if n > 0 {
			p.make(voices, int(n))
			continue
		}
		p.wait(read)
	}
}

// skip is for a helper that was held up, and is behind where susynth reads: what is past is
// not made, as nobody hears it, and to make it first would keep all that comes late for as
// long as that takes. It goes on as far ahead of susynth as it is to be: nearer, a busy
// computer has it late again and again. What
// sounds is taken on (Skipper), and what changes or ends an effect is done. A note whose moment is past is
// begun as far in as it would be, if there is enough of it to come (joined). The others are left out, and
// that is said.
func (p *served) skip(voices Voices, read int64) {
	to := min(read+AheadOf(p.rate), p.upTo) // notes that are not given yet are still to come
	if p.steps {
		to -= (to - p.base) % Block
	}
	if to <= p.made {
		return
	}
	for _, slot := range p.used { // the ring has what was there one round before
		var none [2 * Chunk]float32
		for at := max(p.made, to-RingFrames); at < to; at += Chunk {
			p.mem.write(slot, at, none[:2*min(Chunk, to-at)])
		}
	}
	var past []waiting
	p.notes = slices.DeleteFunc(p.notes, func(n waiting) bool {
		late := n.Kind == lang.EventNote && frameOf(n.At, p.rate) < to-int64(Late*float64(p.rate))
		if late {
			past = append(past, n)
		}
		return late
	})
	gap := int(min(to-p.made, math.MaxInt32))
	p.sounding = slices.DeleteFunc(p.sounding, func(s *sounding) bool { return !p.skipped(s, gap) })
	p.graph.skip(gap, p.wrong)
	left, begin := 0, time.Now()
	for _, n := range slices.Backward(past) { // the last first: of so many that there is no time for all, those have most to come
		if time.Since(begin) > joinFor || !p.join(voices, n, to) {
			left++
		}
	}
	if left > 0 {
		p.say("late", p.id, strconv.Itoa(left))
	}
	// Before it is said how far this is: what sounded up to where it was goes on, and what waits is to
	// come. Else a part would seem to be over for a moment, and its place be given to another.
	for _, slot := range p.used {
		if until := p.mem.untilOf(slot); until > 0 && until >= p.made ||
			slices.ContainsFunc(p.sounding, func(s *sounding) bool { return s.slot == slot }) ||
			slices.ContainsFunc(p.notes, func(n waiting) bool { return n.Kind == lang.EventNote && n.Slot == slot && frameOf(n.At, p.rate) < to }) {
			p.mem.setUntil(slot, to)
		}
	}
	p.made = to
	p.mem.setMade(MarkOf(p.era, to))
}

// joinYet is how much of a note, in seconds, is to be left for it to be joined part-way, and joinFor how long
// finding that out may take, all notes together: the sound is late already.
const (
	joinYet = 0.5
	joinFor = 30 * time.Millisecond
)

// join begins a note at a frame well after its own, with what has passed of it left out, and reports whether it does. It
// does where half a second of it is still to come, and as much as has passed: a pad or a long loop is missed for as long
// as it would last, and a drum or a short note is its start, whose tail alone would be a noise of its own. Only the voice
// knows how long it sounds: one is started to find that out. One that cannot leave out a part (Skipper) is not joined.
func (p *served) join(voices Voices, n waiting, to int64) bool {
	if len(p.sounding) >= MostVoices {
		return false
	}
	passed := int(min(to-frameOf(n.At, p.rate), math.MaxInt32/2))
	begun := func(skip int) *sounding {
		v, err := p.started(voices, n.Note)
		if err != nil {
			p.wrong(n.Line, err.Error())
			return nil
		}
		if _, ok := v.(Skipper); !ok {
			return nil
		}
		s := &sounding{id: n.ID, slot: n.Slot, into: n.into, line: n.Line, name: n.sounds(), v: v}
		if !p.skipped(s, skip) {
			return nil
		}
		return s
	}
	if begun(passed+max(passed, int(joinYet*float64(p.rate)))) == nil {
		return false
	}
	s := begun(passed)
	if s == nil {
		return false
	}
	p.graph.begin(n.into, to, p.wrong)
	p.sounding = append(p.sounding, s)
	return true
}

// sounds is the name of what a note sounds.
func (n Note) sounds() string {
	if n.Drum != "" {
		return n.Drum
	}
	return n.Voice
}

// skipped takes a voice on, where it can be, and reports whether it sounds yet.
func (p *served) skipped(s *sounding, frames int) (more bool) {
	v, ok := s.v.(Skipper)
	if !ok {
		return true
	}
	defer func() {
		if why := recover(); why != nil {
			p.wrong(s.line, fmt.Sprintf("%s failed: %v", s.name, why))
			more = false
		}
	}()
	return v.Skip(frames)
}

// wait sleeps until susynth has read on, or a line may have come.
func (p *served) wait(read Mark) {
	turn := atomic.LoadUint32(p.mem.turn)
	if p.mem.readTo() != read {
		return
	}
	p.mu.Lock()
	more := len(p.lines) > 0
	p.mu.Unlock()
	if more {
		return
	}
	most := 5 * time.Millisecond // a line that comes as this falls asleep is not waited for longer
	if len(p.sounding) == 0 && len(p.notes) == 0 {
		most = 20 * time.Millisecond
	}
	beside.Sleep(p.mem.turn, turn, most)
}

func (p *served) restart(t told) {
	p.era, p.base, p.made, p.upTo = t.era, t.frame, t.frame, t.frame
	p.notes, p.sounding, p.steps = nil, nil, false
	p.graph.forget()
	clear(p.wrongs)
	for _, slot := range p.used {
		clear(p.mem.ring(slot))
	}
	p.used, p.stages = nil, [Slots]Part{}
	for i := range p.mem.until {
		p.mem.setUntil(i, 0)
	}
	p.mem.setMade(MarkOf(p.era, p.made))
}

// take takes notes that were given. One that is too late, or one too many, is
// left out, and that is said.
func (p *served) take(g Given) {
	left := 0
	for _, n := range g.Notes {
		switch n.Kind {
		case lang.EventNote:
		case lang.EventEffect, lang.EventEffectEnd, lang.EventChange:
			// one that is late is taken at once: else what is in an effect
			// would play into nothing, or go on in one for ever
			switch n.Kind {
			case lang.EventEffect:
				p.graph.open(n.Event, frameOf(n.At, p.rate))
				p.steps = p.steps || p.graph.makes != nil
			case lang.EventEffectEnd:
				p.graph.close(n.ID)
			}
			p.notes = append(p.notes, waiting{Note: n})
			continue
		default:
			continue // a kind that is not known here is passed over (Note)
		}
		if n.Slot < 0 || n.Slot >= Slots {
			continue
		}
		if frameOf(n.At, p.rate) < p.made-int64(Late*float64(p.rate)) || len(p.notes) >= MostNotes {
			left++
			continue
		}
		p.notes = append(p.notes, waiting{n, p.graph.into(n.Into, n.Slot, frameOf(n.At, p.rate))})
		if !slices.Contains(p.used, n.Slot) {
			// nothing of who had it before is left in it: what is made ahead
			// of now was written with no sound of this part
			clear(p.mem.ring(n.Slot))
			p.used = append(p.used, n.Slot)
		}
	}
	if left > 0 {
		p.say("late", p.id, strconv.Itoa(left))
	}
	p.upTo = max(p.upTo, frameOf(g.UpTo, p.rate))
}

// make makes the next frames of every part that sounds.
func (p *served) make(voices Voices, frames int) {
	for _, slot := range p.used {
		if p.bufs[slot] == nil {
			p.bufs[slot] = make([]float32, 2*Chunk)
		}
		clear(p.bufs[slot])
	}
	if !p.steps {
		p.block(voices, 0, frames)
	}
	for off := 0; p.steps && off < frames; { // to where the next block of its count begins, and block by block
		n := min(Block-int((p.made+int64(off)-p.base)%Block), frames-off)
		p.block(voices, off, n)
		off += n
	}
	to := p.made + int64(frames)
	for _, slot := range p.used {
		x := p.bufs[slot][:2*frames]
		p.last(voices, slot, x)
		p.mem.write(slot, p.made, x)
		if slices.ContainsFunc(p.sounding, func(s *sounding) bool { return s.slot == slot }) || p.graph.sounds(slot) || slices.ContainsFunc(x, func(v float32) bool { return v != 0 }) {
			p.mem.setUntil(slot, to)
		}
	}
	p.made = to
	p.mem.setMade(MarkOf(p.era, to))
}

// last puts a part's sound through its last stage. One that fails is made anew for
// what comes next, and the part is silent meanwhile: its level may be the stage's to set.
func (p *served) last(voices Voices, slot int, x []float32) {
	parts, ok := voices.(Parts)
	if !ok {
		return
	}
	defer func() {
		if why := recover(); why != nil {
			clear(x)
			p.stages[slot] = nil
			p.wrong(0, fmt.Sprintf("the last stage of a part failed: %v", why))
		}
	}()
	if p.stages[slot] == nil {
		p.stages[slot] = parts.Part()
	}
	p.stages[slot].Process(x)
	for _, v := range x {
		if v != v || math.IsInf(float64(v), 0) {
			panic("it gave what is not sound")
		}
	}
}

// block makes some of the frames that make is at: what is due in them happens, on
// its frame, then the voices sound, and what plays into an effect goes through it.
func (p *served) block(voices Voices, off, frames int) {
	first := p.made + int64(off)
	keep := p.notes[:0]
	for _, n := range p.notes {
		at := frameOf(n.At, p.rate)
		if at >= first+int64(frames) {
			keep = append(keep, n)
			continue
		}
		at = max(at, first)
		switch n.Kind {
		case lang.EventEffectEnd:
			p.graph.end(n.ID)
			continue
		case lang.EventChange:
			if n.ID == 0 || len(n.Options) == 0 || p.graph.change(n.ID, at, n.Options) {
				continue
			}
			for _, s := range p.sounding { // one that is over is not changed
				if s.id == n.ID {
					s.changes = append(s.changes, change{at, n.Options})
				}
			}
			continue
		case lang.EventEffect:
			continue
		}
		if len(p.sounding) >= MostVoices {
			p.wrong(n.Line, fmt.Sprintf("more than %d notes sound together, and the rest are left out", MostVoices))
			continue
		}
		v, err := p.started(voices, n.Note)
		if err != nil {
			p.wrong(n.Line, err.Error())
			continue
		}
		if v != nil {
			p.graph.begin(n.into, at, p.wrong)
			p.sounding = append(p.sounding, &sounding{id: n.ID, slot: n.Slot, into: n.into, line: n.Line, name: n.sounds(), v: v, changes: []change{{at: at}}})
		}
	}
	p.notes = keep
	p.sounding = slices.DeleteFunc(p.sounding, func(s *sounding) bool { return !p.sound(s, first, off, frames) })
	if !p.steps {
		return
	}
	p.graph.run(first, frames,
		func(u *unit) bool {
			return slices.ContainsFunc(p.sounding, func(s *sounding) bool { return s.into == u })
		},
		func(u *unit) bool { return slices.ContainsFunc(p.notes, func(n waiting) bool { return n.into == u }) },
		func(slot int) []float32 { return p.bufs[slot][2*off : 2*(off+frames)] }, p.wrong)
}

// sound has a voice sound for the frames of a block, from its own first one on,
// and change on the frames it is told to. It reports whether there is more.
func (p *served) sound(s *sounding, first int64, off, frames int) (more bool) {
	out := p.bufs[s.slot][2*off : 2*(off+frames)]
	if s.into != nil {
		out = s.into.buf[:2*frames]
		s.into.busy = first + int64(frames)
	}
	from := 0
	for i := 0; i <= len(s.changes); i++ {
		to := frames
		if i < len(s.changes) {
			to = max(from, int(s.changes[i].at-first))
		}
		// what is before its first change, in the block it starts in, is before it starts
		if to > from && !(i == 0 && len(s.changes) > 0 && s.changes[0].options == nil) {
			ok, wrong := asked(s.v, out[2*from:2*to])
			if wrong != "" {
				clear(out)
				p.wrong(s.line, s.name+" "+wrong)
				return false
			}
			if !ok {
				return false
			}
		}
		if from = to; i < len(s.changes) && s.changes[i].options != nil {
			if wrong := changed(s.v, s.changes[i].options); wrong != "" {
				p.wrong(s.line, s.name+" "+wrong)
				return false
			}
		}
	}
	s.changes = s.changes[:0]
	return true
}

// started asks for a note's voice, and asked has it go on. A voice that fails is
// one note that is not heard, and not the end of the helper.
func (p *served) started(voices Voices, n Note) (v Voice, err error) {
	defer func() {
		if why := recover(); why != nil {
			v, err = nil, fmt.Errorf("a note failed as it started: %v", why)
		}
	}()
	if !n.Own {
		return voices.Start(n.Event)
	}
	to, ok := voices.(Sampler)
	if !ok {
		return nil, errors.New("these voices play no samples but their own")
	}
	s := p.handed.get(n.Drum)
	if s == nil {
		return nil, nil // it is on its way, or is not coming: susynth, which reads it, says so
	}
	return to.Sample(n.Event, s)
}

func asked(v Voice, out []float32) (more bool, wrong string) {
	defer func() {
		if why := recover(); why != nil {
			more, wrong = false, fmt.Sprintf("failed as it sounded: %v", why)
		}
	}()
	more = v.Make(out)
	for _, x := range out {
		if x != x || math.IsInf(float64(x), 0) {
			return false, "gave what is not sound"
		}
	}
	return more, ""
}

func changed(v Voice, options []lang.Option) (wrong string) {
	defer func() {
		if why := recover(); why != nil {
			wrong = fmt.Sprintf("failed as it was changed: %v", why)
		}
	}()
	if c, ok := v.(Changer); ok {
		c.Change(options)
	}
	return ""
}

// mostWrong is how many things are said of an era's notes, each once.
const mostWrong = 40

func (p *served) wrong(line int, text string) {
	if text = Words(text); p.wrongs[text] || len(p.wrongs) >= mostWrong {
		return
	}
	p.wrongs[text] = true
	p.say("wrong", p.id, strconv.Itoa(line), text)
}

// early tells voices that are a Preparer of the notes to come, on a thread of
// its own.
type early struct {
	to     Preparer
	mu     sync.Mutex
	notes  []lang.Event
	wake   chan struct{}
	closed chan struct{}
}

func newEarly(v Voices) *early {
	to, _ := v.(Preparer)
	e := &early{to: to, wake: make(chan struct{}, 1), closed: make(chan struct{})}
	if to != nil {
		go e.run()
	}
	return e
}

func (e *early) add(notes []Note) {
	if e.to == nil || len(notes) == 0 {
		return
	}
	e.mu.Lock()
	for _, n := range notes {
		if n.Kind == lang.EventNote && !n.Own {
			e.notes = append(e.notes, n.Event)
		}
	}
	e.mu.Unlock()
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (e *early) forget() {
	e.mu.Lock()
	e.notes = nil
	e.mu.Unlock()
}

func (e *early) close() { close(e.closed) }

func (e *early) run() {
	for {
		select {
		case <-e.closed:
			return
		case <-e.wake:
		}
		for {
			e.mu.Lock()
			if len(e.notes) == 0 {
				e.mu.Unlock()
				break
			}
			ev := e.notes[0]
			e.notes = e.notes[1:]
			e.mu.Unlock()
			func() {
				defer func() { _ = recover() }() // it is said as the note starts, if it fails then too
				e.to.Prepare(ev)
			}()
		}
	}
}
