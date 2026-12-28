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

// Preparer is Voices that are told of each note as it comes, about a tenth of a
// second or more before it starts, on a thread of its own: to read a sample's
// file, say, that Start is to find in memory.
type Preparer interface {
	Prepare(ev lang.Event)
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
	id   string
	rate int
	reg  *beside.Region
	mem  Mem
	say  func(fields ...string)

	mu    sync.Mutex
	lines []told

	// what follows is run's own
	era      uint32
	base     int64 // the frame the era began at
	made     int64
	upTo     int64 // all notes before it are given
	notes    []Note
	sounding []sounding
	used     []int // the slots that have been written since they were last known to be silent
	bufs     [Slots][]float32
	wrongs   map[string]bool // what has been said of its notes
}

// sounding is a voice, and the slot it sounds in.
type sounding struct {
	slot int
	line int
	name string
	v    Voice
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
		if n := min(p.upTo, at+AheadOf(p.rate)) - p.made; n > 0 {
			p.make(voices, int(min(n, Chunk)))
			continue
		}
		p.wait(read)
	}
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
	p.notes, p.sounding = nil, nil
	clear(p.wrongs)
	for _, slot := range p.used {
		clear(p.mem.ring(slot))
	}
	p.used = nil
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
		if n.Slot < 0 || n.Slot >= Slots || n.Kind != lang.EventNote {
			continue // a kind that is not known here is passed over (Note)
		}
		if frameOf(n.At, p.rate) < p.made-int64(Late*float64(p.rate)) || len(p.notes) >= MostNotes {
			left++
			continue
		}
		p.notes = append(p.notes, n)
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
	sound := func(s sounding, from int) bool {
		more, wrong := asked(s.v, p.bufs[s.slot][2*from:2*frames])
		if wrong != "" {
			clear(p.bufs[s.slot])
			p.wrong(s.line, s.name+" "+wrong)
			return false
		}
		return more
	}
	p.sounding = slices.DeleteFunc(p.sounding, func(s sounding) bool { return !sound(s, 0) })
	keep := p.notes[:0]
	for _, n := range p.notes {
		at := frameOf(n.At, p.rate)
		if at >= p.made+int64(frames) {
			keep = append(keep, n)
			continue
		}
		name := n.Voice
		if n.Drum != "" {
			name = n.Drum
		}
		if len(p.sounding) >= MostVoices {
			p.wrong(n.Line, fmt.Sprintf("more than %d notes sound together, and the rest are left out", MostVoices))
			continue
		}
		v, err := started(voices, n.Event)
		if err != nil {
			p.wrong(n.Line, err.Error())
			continue
		}
		if s := (sounding{n.Slot, n.Line, name, v}); v != nil && sound(s, int(max(0, at-p.made))) {
			p.sounding = append(p.sounding, s)
		}
	}
	p.notes = keep
	to := p.made + int64(frames)
	for _, slot := range p.used {
		x := p.bufs[slot][:2*frames]
		p.mem.write(slot, p.made, x)
		if slices.ContainsFunc(p.sounding, func(s sounding) bool { return s.slot == slot }) || slices.ContainsFunc(x, func(v float32) bool { return v != 0 }) {
			p.mem.setUntil(slot, to)
		}
	}
	p.made = to
	p.mem.setMade(MarkOf(p.era, to))
}

// started asks for a note's voice, and asked has it go on. A voice that fails is
// one note that is not heard, and not the end of the helper.
func started(voices Voices, ev lang.Event) (v Voice, err error) {
	defer func() {
		if why := recover(); why != nil {
			v, err = nil, fmt.Errorf("a note failed as it started: %v", why)
		}
	}()
	return voices.Start(ev)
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
		e.notes = append(e.notes, n.Event)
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
