package voicehelp

import (
	"bufio"
	"cmp"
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
)

// Line is susynth's end: a helper that is running, from when it has said what it
// can sound to when it is ended. A helper that is gone does not come back on its
// Line.
//
// Nothing here waits for the helper to read: lines are kept, and written by a
// goroutine that does nothing else. One that leaves too much unread is ended.
type Line struct {
	gone  chan struct{} // closed when it is ended
	end   func()        // ends the helper
	say   func(text string)
	names Names
	ready chan struct{} // it has said its names
	wake  chan struct{}

	mu      sync.Mutex // never held over a write or a wait
	why     error      // what ended it
	pend    []string   // the lines to write
	size    int        // how many bytes they are
	last    uint64
	players map[string]*Player
	handed  map[string]handed // recordings that it has not said it has
}

// mostUnread is how many bytes of lines are kept for a helper that does not
// read them.
const mostUnread = 2 * MostLine

// ErrGone is in every error of a helper that has ended, or was ended.
var ErrGone = errors.New("the helper is gone")

// errNumbers ends a helper that has been given every number below 1<<32: none is used twice.
var errNumbers = errors.New("it has had all the numbers there are")

// Talk talks with a helper that has just been started, once it has greeted and
// said its names, which may take it so long (most). in is its input and out its
// output; kill ends the program, at once and whatever it is doing, and is called
// once. say is given what the helper has to say to the person.
func Talk(in io.WriteCloser, out io.Reader, kill func(), most time.Duration, say func(text string)) (*Line, error) {
	l := &Line{gone: make(chan struct{}), ready: make(chan struct{}), wake: make(chan struct{}, 1), say: say, players: map[string]*Player{}}
	l.end = func() {
		kill()
		in.Close()
	}
	go l.write(in)
	go l.read(out)
	l.send("names")
	t := time.NewTimer(most)
	defer t.Stop()
	select {
	case <-l.ready:
		return l, nil
	case <-l.gone:
	case <-t.C:
		l.ended(fmt.Errorf("it did not greet and say what it can sound in %v", most))
	}
	return nil, l.Err()
}

// ended ends the helper, for a reason. The first reason is kept.
func (l *Line) ended(why error) {
	l.mu.Lock()
	first := l.why == nil
	if first {
		l.why = fmt.Errorf("%w: %w", ErrGone, why)
	}
	players := make([]*Player, 0, len(l.players))
	for _, p := range l.players {
		players = append(players, p)
	}
	handed := l.handed
	if first {
		l.handed = nil
	}
	l.mu.Unlock()
	if !first {
		return
	}
	close(l.gone)
	for _, p := range players { // none waits for what does not come
		p.stopped.Store(true)
		p.nudge()
	}
	go func() {
		l.end() // which may wait for the system
		for _, h := range handed {
			h.mem.CloseLater()
			h.done(l.Err())
		}
	}()
}

// End ends the helper, and why is the reason it then gives (Err). It does not
// wait: Gone says when no more is heard of it.
func (l *Line) End(why error) { l.ended(why) }

// Gone is closed when the helper has ended, or was ended.
func (l *Line) Gone() <-chan struct{} { return l.gone }

// Err is why the helper is gone; nil while it is not.
func (l *Line) Err() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.why
}

// Names are what the helper said it can sound.
func (l *Line) Names() Names { return l.names }

// send has a line written, in its turn.
func (l *Line) send(fields ...string) {
	line := strings.Join(fields, "\t") + "\n"
	l.mu.Lock()
	if l.why != nil {
		l.mu.Unlock()
		return
	}
	l.pend = append(l.pend, line)
	l.size += len(line)
	much := l.size > mostUnread
	l.mu.Unlock()
	if much {
		l.ended(errors.New("it does not read what it is sent"))
		return
	}
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *Line) write(in io.Writer) {
	for {
		select {
		case <-l.gone:
			return
		case <-l.wake:
		}
		for {
			l.mu.Lock()
			lines := l.pend
			l.pend = nil
			l.mu.Unlock()
			if len(lines) == 0 {
				break
			}
			for _, line := range lines {
				if _, err := io.WriteString(in, line); err != nil {
					l.ended(errors.New("it takes no more notes"))
					return
				}
				l.mu.Lock()
				l.size -= len(line)
				l.mu.Unlock()
			}
		}
	}
}

func (l *Line) read(out io.Reader) {
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), MostLine)
	if !sc.Scan() {
		l.ended(cmp.Or(sc.Err(), errors.New("it ended")))
		return
	}
	if sc.Text() != hello() {
		l.ended(fmt.Errorf("it greets with %q, and not with %q", Words(sc.Text()), hello()))
		return
	}
	for sc.Scan() {
		if err := l.heard(sc.Text()); err != nil {
			l.ended(err)
			return
		}
	}
	if sc.Err() != nil {
		l.ended(errors.New("it wrote a line that is too long"))
		return
	}
	l.ended(errors.New("it ended"))
}

// heard takes a line of the helper's. An error is one that is none of the
// protocol's.
func (l *Line) heard(line string) error {
	f := strings.SplitN(line, "\t", 4)
	switch {
	case f[0] == "names" && len(f) == 2:
		select {
		case <-l.ready:
			return errors.New("it said twice what it can sound")
		default:
		}
		var n Names
		if err := json.Unmarshal([]byte(f[1]), &n); err != nil {
			return fmt.Errorf("what it can sound is not read: %w", err)
		}
		if i := slices.IndexFunc(slices.Concat(n.Voices, n.Samples), func(s string) bool { return s == "" || s != Words(s) }); i >= 0 {
			return errors.New("it names a sound that is not a word")
		}
		l.names = n
		close(l.ready)
		return nil
	case f[0] == "say" && len(f) == 2:
		if text := Words(f[1]); text != "" && l.say != nil {
			l.say(text)
		}
		return nil
	case len(f) < 2:
		return errors.New("it wrote a line that is none of " + Protocol + "'s")
	case f[0] == "took" && len(f) == 2:
		return l.heardOf(f[1], nil)
	case f[0] == "untaken" && len(f) >= 3:
		return l.heardOf(f[1], errors.New(Words(strings.Join(f[2:], " "))))
	}
	l.mu.Lock()
	p, last := l.players[f[1]], l.last
	l.mu.Unlock()
	if p == nil {
		if id, err := strconv.ParseUint(f[1], 10, 64); err != nil || id == 0 || id > last {
			return errors.New("it wrote a line that is of nothing")
		}
		return nil // it was closed meanwhile
	}
	switch {
	case f[0] == "opened" && len(f) == 2:
		p.unlink() // both have the memory open: no file of it is left, however susynth ends
	case f[0] == "refused" && len(f) >= 3:
		p.stopped.Store(true)
		p.nudge()
		p.heardWrong(Wrong{Text: "the voices do not play this set: " + Words(strings.Join(f[2:], " "))})
	case f[0] == "wrong" && len(f) == 4:
		n, err := strconv.Atoi(f[2])
		if err != nil || n < 0 {
			return errors.New("it wrote a line that is of nothing")
		}
		p.heardWrong(Wrong{Line: n, Text: Words(f[3])})
	case f[0] == "late" && len(f) == 3:
		n, err := strconv.Atoi(f[2])
		if err != nil || n < 0 {
			return errors.New("it wrote a line that is of nothing")
		}
		p.mu.Lock()
		p.late += n
		p.mu.Unlock()
	default:
		return errors.New("it wrote a line that is none of " + Protocol + "'s")
	}
	return nil
}

// Wrong is something that went wrong with a note, and the line of the set it is
// from (0: nowhere known).
type Wrong struct {
	Line int
	Text string
}

// Player is a set as the helper sounds it. Give, Restart, Said and Close wait for
// nothing. Render is called from one thread, and what else is called meanwhile
// does not wait for it.
type Player struct {
	l       *Line
	id      string
	rate    int
	mem     Mem
	stopped atomic.Bool // no more is made
	era     atomic.Uint32
	upTo    atomic.Int64

	use  sync.RWMutex // held as the memory is used, and wholly as it is let go
	open bool         // the memory is there; use's

	file sync.Mutex // reg's own: its file goes before its memory
	reg  *beside.Region

	mu    sync.Mutex
	wrong []Wrong
	late  int
}

// Open opens a player at so many frames a second. It does not wait for the
// helper.
func (l *Line) Open(rate int) (*Player, error) {
	if rate < 8000 || rate > MostRate {
		return nil, errRate
	}
	reg, err := beside.Share("susynth-voices", MemSize)
	if err != nil {
		return nil, err
	}
	mem, err := MemOf(reg)
	if err != nil {
		reg.Close()
		return nil, err
	}
	p := &Player{l: l, rate: rate, reg: reg, mem: mem, open: true}
	l.mu.Lock()
	if l.why != nil {
		defer l.mu.Unlock()
		reg.Close()
		return nil, l.why
	}
	if l.last == math.MaxUint32 { // the next helper counts from 1 again
		l.mu.Unlock()
		reg.Close()
		l.End(errNumbers)
		return nil, ErrGone
	}
	l.last++
	p.id = strconv.FormatUint(l.last, 10)
	l.players[p.id] = p
	l.mu.Unlock()
	l.send("open", p.id, strconv.Itoa(rate), reg.Path)
	return p, nil
}

// mostKept is how much that went wrong is kept for one who has not asked.
const mostKept = 256

func (p *Player) heardWrong(w Wrong) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if w.Text != "" && len(p.wrong) < mostKept {
		p.wrong = append(p.wrong, w)
	}
}

// Said is what went wrong with its notes, and how many came too late and were
// left out, since the last asking.
func (p *Player) Said() (wrong []Wrong, late int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	wrong, late = p.wrong, p.late
	p.wrong, p.late = nil, 0
	return wrong, late
}

// nudge has whoever waits for the memory's marks look again.
func (p *Player) nudge() {
	p.use.RLock()
	defer p.use.RUnlock()
	if p.open {
		beside.Wake(p.mem.tick)
	}
}

func (p *Player) unlink() {
	p.file.Lock()
	defer p.file.Unlock()
	p.reg.Unlink()
}

// Give hands the helper notes to sound, in the order the language gave them, and
// says that every one before upTo, in seconds, has now been given.
func (p *Player) Give(notes []Note, upTo float64) error {
	b, err := json.Marshal(Given{UpTo: upTo, Notes: notes})
	if err != nil {
		return err
	}
	p.l.send("notes", p.id, string(b))
	p.upTo.Store(max(p.upTo.Load(), frameOf(upTo, p.rate)))
	return nil
}

// Restart forgets every note and every sound, and has the clock go on from a
// frame.
func (p *Player) Restart(frame int64) {
	era := p.era.Load() + 1
	p.upTo.Store(frame)
	p.era.Store(era)
	p.l.send("restart", p.id, strconv.FormatUint(uint64(era), 10), strconv.FormatInt(frame, 10))
}

// ready is how far there is sound of this era.
func (p *Player) ready() int64 {
	m := p.mem.madeTo()
	if m.Era() != p.era.Load()&eraMask {
		return -1
	}
	return m.Frame()
}

// Render copies the sound of the frames from one on: of each slot (-1: silence)
// into its own of into, stereo, one sample of each side in turn. What is not
// made in time is silence, and made is false. It waits at most wait for it, and
// with 0 not at all.
func (p *Player) Render(from int64, frames int, slots []int, into [][]float32, wait time.Duration) (made bool) {
	p.use.RLock()
	defer p.use.RUnlock()
	made = true
	for at := 0; at < frames; at += MostFrames {
		n := min(frames-at, MostFrames)
		if !p.render(from+int64(at), n, slots, into, 2*at, wait) {
			made = false
		}
	}
	return made
}

func (p *Player) render(from int64, frames int, slots []int, into [][]float32, off int, wait time.Duration) bool {
	to, have := from+int64(frames), int64(-1)
	if p.open {
		if read := MarkOf(p.era.Load(), from); p.mem.readTo() != read {
			p.mem.setRead(read)
		}
		until := time.Time{}
		for {
			tick := atomic.LoadUint32(p.mem.tick)
			if have = p.ready(); have >= to || wait <= 0 || p.stopped.Load() {
				break
			}
			if until.IsZero() {
				until = time.Now().Add(wait)
			}
			left := time.Until(until)
			if left <= 0 {
				break
			}
			beside.Sleep(p.mem.tick, tick, min(left, 20*time.Millisecond))
		}
	}
	n := int(max(0, min(have, to)-from))
	for i, slot := range slots {
		x := into[i][off : off+2*frames]
		if slot < 0 || slot >= Slots || n == 0 {
			clear(x)
			continue
		}
		p.mem.take(slot, from, x[:2*n])
		clear(x[2*n:])
	}
	if p.open && have >= to {
		p.mem.setRead(MarkOf(p.era.Load(), to))
	}
	return have >= to
}

// Rings reports whether a slot sounds at a frame or after it. One that sounds up
// to the last frame that has been made may go on in the next, so it rings until
// more is made: whoever reads as fast as it is made, as for a file, or faster, is
// not told that a held note is over.
func (p *Player) Rings(slot int, frame int64) bool {
	p.use.RLock()
	defer p.use.RUnlock()
	if !p.open || slot < 0 || slot >= Slots {
		return false
	}
	made := p.ready() // before until is read, which the helper writes first
	if made < 0 {
		return false
	}
	until := p.mem.untilOf(slot)
	return until > frame || until > 0 && until >= made && !p.stopped.Load()
}

// Progress says how far the helper has made this era's sound (-1: none of it),
// and whether it is to make more now: one that is, and gets no further, hangs. What
// it marks as another era's sound is none.
func (p *Player) Progress() (made int64, wants bool) {
	p.use.RLock()
	defer p.use.RUnlock()
	if !p.open || p.stopped.Load() {
		return 0, false
	}
	have, read := p.ready(), p.mem.readTo()
	to := int64(0)
	if read.Era() == p.era.Load()&eraMask {
		to = min(p.upTo.Load(), read.Frame()+AheadOf(p.rate))
	}
	return have, have < 0 || have+Block <= to // it may end at a block's end
}

// Made is how far the player's sound has been made.
func (p *Player) Made() int64 {
	p.use.RLock()
	defer p.use.RUnlock()
	if !p.open {
		return 0
	}
	return max(0, p.ready())
}

// Stopped reports whether no more is made: the helper is gone, or will not play
// it.
func (p *Player) Stopped() bool { return p.stopped.Load() }

// Close lets the player go. It does not wait.
func (p *Player) Close() {
	p.l.mu.Lock()
	_, open := p.l.players[p.id]
	delete(p.l.players, p.id)
	p.l.mu.Unlock()
	if !open {
		return
	}
	p.stopped.Store(true)
	p.l.send("close", p.id)
	go func() { // after a block that is being read
		p.use.Lock()
		p.open = false
		p.use.Unlock()
		p.file.Lock()
		defer p.file.Unlock()
		p.reg.Close()
	}()
}
