package runner

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/CurtisD4q/susynth/kit/lang"
)

// Pool is the engines that are heard: several Players of one language
// played as one, each on a core of its own, for sets with more parts than
// one core can play. Each engine is given some of the set's parts
// (Runner.Split says which: parts that use one another are kept
// together), and Render gives the parts of them all.
//
// The engines are started together and render the same frames with every
// call, so their clocks stay the same to the sample: what one plays is in
// step with what another does. An engine with no code only counts, on the
// caller's thread; the first engine renders there too, so a set that fits
// in one engine plays as it does with no Pool.
//
// Its calls come one at a time, from the thread that renders.
type Pool struct {
	players []lang.Player
	code    []string // what each engine was last given
	set     int      // the set that code is of (OfSet)
	other   []bool   // what each engine was last given is of another set
	has     []map[string]bool

	work []chan int // to each engine after the first: frames to render
	wg   sync.WaitGroup
	res  []result

	block lang.Block
}

type result struct {
	block lang.Block
	err   error
}

// Start starts n engines (at least one) of e, all alike.
func Start(e lang.Engine, o lang.Options, n int) (*Pool, error) {
	p := &Pool{}
	for range max(n, 1) {
		player, err := e.Start(o)
		if err != nil {
			p.Close()
			return nil, err
		}
		p.players = append(p.players, player)
	}
	p.code, p.has, p.res = make([]string, len(p.players)), make([]map[string]bool, len(p.players)), make([]result, len(p.players))
	p.other = make([]bool, len(p.players))
	p.work = make([]chan int, len(p.players))
	for i := 1; i < len(p.players); i++ {
		p.work[i] = make(chan int)
		go func(i int) {
			for n := range p.work[i] {
				r := &p.res[i]
				r.block, r.err = p.players[i].Render(n)
				p.wg.Done()
			}
		}(i)
	}
	return p, nil
}

// Engines is how many engines there are, and how many have code to play.
func (p *Pool) Engines() (have, busy int) {
	for _, c := range p.code {
		if c != "" {
			busy++
		}
	}
	return len(p.players), busy
}

// Close ends the engines.
func (p *Pool) Close() error {
	var err error
	for i, player := range p.players {
		if i < len(p.work) && p.work[i] != nil {
			close(p.work[i])
		}
		err = errors.Join(err, player.Close())
	}
	p.players = nil
	return err
}

// each asks every engine for an ability, and uses it; an engine that is
// not T cannot do what.
func each[T any](p *Pool, what string, f func(T) error) error {
	for _, player := range p.players {
		t, ok := player.(T)
		if !ok {
			return fmt.Errorf("this language's engine cannot %s", what)
		}
		if err := f(t); err != nil {
			return err
		}
	}
	return nil
}

// Restart forgets the code and starts every clock again, keeping the
// tempo and the samples (lang.Restarter).
func (p *Pool) Restart() error {
	clear(p.code)
	clear(p.other)
	return each(p, "start again", lang.Restarter.Restart)
}

// WaitForBar has new code taken in on a bar line of the engines' own
// clock, or on the next block (lang.BarWaiter).
func (p *Pool) WaitForBar(wait bool) error {
	return each(p, "wait for a bar", func(b lang.BarWaiter) error { return b.WaitForBar(wait) })
}

// SetTempo sets every engine's tempo.
func (p *Pool) SetTempo(bpm float64) error {
	return each(p, "", func(player lang.Player) error { return player.SetTempo(bpm) })
}

// Staler is a player that may have to be given the code it has once more, as something
// beside it is another now: the samples it was told of.
type Staler interface{ Stale() bool }

// BeatTaker is a player that is told which beat the program's bars are at.
type BeatTaker interface{ BeatIs(beat float64) }

// BeatIs tells the engines that want to know which beat the bars are at, at the first of the
// frames that are rendered next.
func (p *Pool) BeatIs(beat float64) {
	for _, player := range p.players {
		if b, ok := player.(BeatTaker); ok {
			b.BeatIs(beat)
		}
	}
}

// HandNote plays a note by hand in every engine: the part that plays the
// notes is in one of them (lang.HandPlayer).
func (p *Pool) HandNote(pitch, level float64) bool {
	took := false
	for _, player := range p.players {
		if h, ok := player.(lang.HandPlayer); ok {
			took = h.HandNote(pitch, level) || took
		}
	}
	return took
}

// HandVoices is how many notes played by hand sound together: the same
// for every engine, and 0 for engines that take none.
func (p *Pool) HandVoices() int {
	if h, ok := p.players[0].(lang.HandPlayer); ok {
		return h.HandVoices()
	}
	return 0
}

// SetInput gives the first engine the audio input (InputAsker): the parts
// that play it are its (Runner.Split).
func (p *Pool) SetInput(in func(dst []float32)) {
	if a, ok := p.players[0].(InputAsker); ok {
		a.SetInput(in)
	}
}

// OfSet says which set the code given from here on is of (Setter).
func (p *Pool) OfSet(set int) {
	if set == p.set {
		return
	}
	p.set = set
	for i, player := range p.players {
		if s, ok := player.(Setter); ok {
			s.OfSet(set)
			p.other[i] = p.code[i] != "" // the same code is given again: it is another set's
		}
	}
}

// UpdateParts gives each engine its part of the code (Runner.Split: one
// part an engine, "" for an engine with none), all to be taken in with
// the same block. An engine whose part has not changed is left as it is.
// A sample a part names is added first: give is asked, for each engine
// that has new code, to add those it has not yet (has is the engine's
// record, which give keeps). A part that is refused is the engine's
// error, and no engine is changed after it.
func (p *Pool) UpdateParts(parts []string, give func(part string, has map[string]bool, add AddSample) error) error {
	for i, player := range p.players {
		part := ""
		if i < len(parts) {
			part = parts[i]
		}
		if s, ok := player.(Staler); part == p.code[i] && !p.other[i] && (part == "" || !ok || !s.Stale()) {
			continue
		}
		if give != nil && part != "" {
			if p.has[i] == nil {
				p.has[i] = map[string]bool{}
			}
			if err := give(part, p.has[i], player.AddSample); err != nil {
				return err
			}
		}
		if err := player.Update(part); err != nil {
			return err
		}
		p.code[i], p.other[i] = part, false
	}
	return nil
}

// RenameUntilTaken gives parts' sound under other names, in every
// engine, until the code last given is taken in (lang.Renamer).
func (p *Pool) RenameUntilTaken(names map[string]string) {
	var list []lang.Rename
	for from, to := range names {
		list = append(list, lang.Rename{From: from, To: to})
	}
	slices.SortFunc(list, func(a, b lang.Rename) int { return strings.Compare(a.From, b.From) })
	for _, player := range p.players {
		if r, ok := player.(lang.Renamer); ok {
			r.RenameUntilTaken(list)
		}
	}
}

// Send sets a number of a part as it plays, in the engine that has the
// part (lang.Sender).
func (p *Pool) Send(part string, node, param int, value float64) error {
	var err error
	for i, player := range p.players {
		if p.code[i] == "" && i > 0 {
			continue
		}
		s, ok := player.(lang.Sender)
		if !ok {
			return errors.New("this language's engine takes no number as it plays")
		}
		// an engine that has not the part says so, and the next is asked
		if err = s.Send(part, node, param, value); err == nil || !strings.Contains(err.Error(), "no chain called") {
			return err
		}
	}
	return err
}

// Render plays the next n frames in every engine, each engine with code
// after the first on its own core, and gives every heard part's sound and
// the notes that start in the frames, in the order they start. The
// block's lists are the Pool's own, written again by the next call.
func (p *Pool) Render(n int) (lang.Block, error) {
	for i := 1; i < len(p.players); i++ {
		if p.code[i] != "" {
			p.wg.Add(1)
			p.work[i] <- n
		}
	}
	for i, player := range p.players {
		if i == 0 || p.code[i] == "" {
			r := &p.res[i]
			r.block, r.err = player.Render(n)
		}
	}
	p.wg.Wait()
	b := &p.block
	b.Parts, b.Sound, b.Notes, b.Sent = b.Parts[:0], b.Sound[:0], b.Notes[:0], b.Sent[:0]
	for _, r := range p.res {
		if r.err != nil {
			return lang.Block{}, r.err
		}
		b.Parts, b.Sound, b.Notes = append(b.Parts, r.block.Parts...), append(b.Sound, r.block.Sound...), append(b.Notes, r.block.Notes...)
		b.Sent = append(b.Sent, r.block.Sent...)
	}
	if len(p.players) > 1 {
		slices.SortStableFunc(b.Notes, func(x, y lang.Note) int { return x.Frame - y.Frame })
		slices.SortStableFunc(b.Sent, func(x, y lang.Sent) int { return x.Frame - y.Frame })
	}
	return *b, nil
}

// Pending is how many frames are made and not yet read: the same for
// every engine, and 0 for engines that make none ahead (Counter).
func (p *Pool) Pending() int {
	if c, ok := p.players[0].(Counter); ok {
		return c.Pending()
	}
	return 0
}

// Unheard tells every engine whether its sound is made for a file and not
// for the ear (Unheard).
func (p *Pool) Unheard(unheard bool) {
	for _, player := range p.players {
		if u, ok := player.(Unheard); ok {
			u.Unheard(unheard)
		}
	}
}

// Said is what the engines' languages said as they played, and what went
// wrong, since the last asking (Sayer).
func (p *Pool) Said() []lang.Event {
	var said []lang.Event
	for _, player := range p.players {
		if s, ok := player.(Sayer); ok {
			said = append(said, s.Said()...)
		}
	}
	return said
}

// NotNumbers is how many samples were not numbers and were made
// silence, of all the engines together (Counter).
func (p *Pool) NotNumbers() int64 {
	var n int64
	for _, player := range p.players {
		if c, ok := player.(Counter); ok {
			n += c.NotNumbers()
		}
	}
	return n
}
