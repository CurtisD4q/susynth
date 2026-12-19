package glicolvm

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
)

// Pool is several Glicol engines played as one, each on a core of its own:
// for sets with more chains than one core can play. Each engine is given
// some of the set's chains (glicol.Split says which: chains that use one
// another are kept together), and Chains gives the chains of them all.
//
// The engines are started together and render the same frames with every
// call, so their clocks stay the same to the sample: a seq in one is in
// step with a seq in another. An engine with no code only counts, on the
// caller's thread; the first engine renders there too, so a set that fits
// in one engine plays as it does with no Pool.
//
// Like a VM it is for one goroutine at a time.
type Pool struct {
	vms  []*VM
	code []string // what each engine was last given
	has  []map[string]bool

	work []chan int // to each engine after the first: frames to render
	wg   sync.WaitGroup
	res  []result

	names []string
	bufs  [][]float32
	notes []Note
}

type result struct {
	names []string
	bufs  [][]float32
	err   error
}

// NewPool starts n engines (at least one), all alike.
func NewPool(ctx context.Context, o Options, n int) (*Pool, error) {
	p := &Pool{}
	for range max(n, 1) {
		vm, err := New(ctx, o)
		if err != nil {
			p.Close()
			return nil, err
		}
		p.vms = append(p.vms, vm)
	}
	p.code, p.has, p.res = make([]string, len(p.vms)), make([]map[string]bool, len(p.vms)), make([]result, len(p.vms))
	p.work = make([]chan int, len(p.vms))
	for i := 1; i < len(p.vms); i++ {
		p.work[i] = make(chan int)
		go func(i int) {
			for n := range p.work[i] {
				r := &p.res[i]
				r.names, r.bufs, r.err = p.vms[i].Chains(n)
				p.wg.Done()
			}
		}(i)
	}
	return p, nil
}

// Size is how many engines there are.
func (p *Pool) Size() int { return len(p.vms) }

// Busy is how many engines have code to play.
func (p *Pool) Busy() int {
	n := 0
	for _, c := range p.code {
		if c != "" {
			n++
		}
	}
	return n
}

// Close ends the engines.
func (p *Pool) Close() error {
	var err error
	for i, vm := range p.vms {
		if i < len(p.work) && p.work[i] != nil {
			close(p.work[i])
		}
		err = errors.Join(err, vm.Close())
	}
	p.vms = nil
	return err
}

func (p *Pool) each(f func(*VM) error) error {
	for _, vm := range p.vms {
		if err := f(vm); err != nil {
			return err
		}
	}
	return nil
}

// Clear forgets the code and starts every clock again, keeping the tempo
// and the samples.
func (p *Pool) Clear() error {
	clear(p.code)
	return p.each((*VM).Clear)
}

// WaitForBar is VM.WaitForBar for every engine.
func (p *Pool) WaitForBar(wait bool) error {
	return p.each(func(v *VM) error { return v.WaitForBar(wait) })
}

// SetBPM is VM.SetBPM for every engine.
func (p *Pool) SetBPM(bpm float64) error {
	return p.each(func(v *VM) error { return v.SetBPM(bpm) })
}

// SetInput gives the first engine the audio input: the chains that play
// it are its (glicol.Split).
// LiveNote is VM.LiveNote for every engine: the chain that plays the notes
// is in one of them.
func (p *Pool) LiveNote(note, level float64) bool {
	took := false
	for _, vm := range p.vms {
		took = vm.LiveNote(note, level) || took
	}
	return took
}

// LiveBuses is VM.LiveBuses: the same for every engine.
func (p *Pool) LiveBuses() int { return p.vms[0].LiveBuses() }

func (p *Pool) SetInput(in func(dst []float32)) { p.vms[0].SetInput(in) }

// Update gives each engine its part of the code (glicol.Split: one part an
// engine, "" for an engine with none), all to be taken in with the same
// block. An engine whose part has not changed is left as it is. A sample a
// part names is added first: add gives it to an engine that has not got it.
// A part that is refused is an *Error, and no engine is changed after it.
func (p *Pool) Update(parts []string, add func(vm *VM, part string, has map[string]bool) error) error {
	for i, vm := range p.vms {
		part := ""
		if i < len(parts) {
			part = parts[i]
		}
		if part == p.code[i] {
			continue
		}
		if add != nil && part != "" {
			if p.has[i] == nil {
				p.has[i] = map[string]bool{}
			}
			if err := add(vm, part, p.has[i]); err != nil {
				return err
			}
		}
		if err := vm.Update(part); err != nil {
			return err
		}
		p.code[i] = part
	}
	return nil
}

// RenameUntilTaken is VM.RenameUntilTaken for every engine.
func (p *Pool) RenameUntilTaken(m map[string]string) {
	for _, vm := range p.vms {
		vm.RenameUntilTaken(m)
	}
}

// Send sets a node's number as it plays, in the engine that has the chain.
func (p *Pool) Send(chain string, node, param int, value float64) error {
	var err error
	for i, vm := range p.vms {
		if p.code[i] == "" && i > 0 {
			continue
		}
		if err = vm.Send(chain, node, param, value); err == nil || !strings.Contains(err.Error(), "no chain called") {
			return err
		}
	}
	return err
}

// Chains renders the next n frames in every engine, each engine with code
// after the first on its own core, and gives every heard chain's sound
// (VM.Chains). The slices are written again by the next call.
func (p *Pool) Chains(n int) (names []string, bufs [][]float32, err error) {
	for i := 1; i < len(p.vms); i++ {
		if p.code[i] != "" {
			p.wg.Add(1)
			p.work[i] <- n
		}
	}
	for i, vm := range p.vms {
		if i == 0 || p.code[i] == "" {
			r := &p.res[i]
			r.names, r.bufs, r.err = vm.Chains(n)
		}
	}
	p.wg.Wait()
	p.names, p.bufs, p.notes = p.names[:0], p.bufs[:0], p.notes[:0]
	for i, r := range p.res {
		if r.err != nil {
			return nil, nil, r.err
		}
		p.names, p.bufs = append(p.names, r.names...), append(p.bufs, r.bufs...)
		p.notes = append(p.notes, p.vms[i].Notes()...)
	}
	if len(p.vms) > 1 {
		slices.SortStableFunc(p.notes, func(a, b Note) int { return a.Frame - b.Frame })
	}
	return p.names, p.bufs, nil
}

// Notes are the notes that start in the frames the last Chains call gave,
// in the order they start.
func (p *Pool) Notes() []Note { return p.notes }

// Pending is VM.Pending: the same for every engine.
func (p *Pool) Pending() int { return p.vms[0].Pending() }

// NotNumbers is VM.NotNumbers, of all the engines together.
func (p *Pool) NotNumbers() int64 {
	var n int64
	for _, vm := range p.vms {
		n += vm.NotNumbers()
	}
	return n
}
