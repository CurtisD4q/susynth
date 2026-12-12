package plughost

import (
	"bufio"
	"encoding/binary"
	"io"
	"math"
	"os"

	"github.com/susynth/susynth-sonicpi/internal/plugin"
)

// Tape records what each plug-in played during one render, so the same set
// can be rendered again (once for each stem) with every plug-in sounding
// exactly as it did: many plug-ins never play the same thing twice (an
// analogue-style synth drifts on purpose), and stems made by playing them
// again would not add up to the mix.
//
// Record wraps the real host for the first render; Replay is the host for
// the renders after it. The sound is kept in temporary files, one for each
// plug-in, so a long render does not fill memory. Close removes them.
type Tape struct {
	names  []string
	status map[string]plugin.Status
	files  map[string]*os.File
	err    error
	live   plugin.FXHost // the session itself, for effects
	closes []func()      // what to shut when the tape is done with (OnClose)
}

// NewTape makes an empty tape.
func NewTape() *Tape {
	return &Tape{status: map[string]plugin.Status{}, files: map[string]*os.File{}}
}

// OnClose has f run when the tape is closed: the session whose effects
// the stems still need is kept until then.
func (t *Tape) OnClose(f func()) { t.closes = append(t.closes, f) }

// Close removes the tape's files, after what OnClose was given.
func (t *Tape) Close() {
	for _, f := range t.closes {
		f()
	}
	t.closes = nil
	for _, f := range t.files {
		f.Close()
		os.Remove(f.Name())
	}
	t.files = map[string]*os.File{}
}

// Err is the first thing that went wrong keeping the tape (a full disk).
func (t *Tape) Err() error { return t.err }

// Record is a plugin.Host that passes everything to host and keeps what
// each plug-in plays.
func (t *Tape) Record(host plugin.Host) plugin.Host {
	t.live, _ = host.(plugin.FXHost)
	return &recorder{Host: host, t: t, w: map[string]*bufio.Writer{}}
}

type recorder struct {
	plugin.Host
	t *Tape
	w map[string]*bufio.Writer
}

func (r *recorder) Want(name string) {
	r.Host.Want(name)
	k := key(name)
	if _, ok := r.t.status[k]; ok {
		return
	}
	// a render waits for a plug-in to load, so by now it is ready or it
	// never will be
	st := r.Host.Status(name)
	r.t.status[k] = st
	if st != plugin.Ready {
		return
	}
	f, err := os.CreateTemp("", "susynth-sonicpi-tape-*.f32")
	if err != nil {
		r.t.err = err
		r.t.status[k] = plugin.Failed
		return
	}
	r.t.names = append(r.t.names, k)
	r.t.files[k] = f
	r.w[k] = bufio.NewWriterSize(f, 1<<16)
}

// Tick has the plug-ins play, then writes down each one's block: its
// length, then its samples (a length of 0 when it gave none).
func (r *recorder) Tick(frames int) {
	r.Host.Tick(frames)
	var b [4]byte
	for _, k := range r.t.names {
		w := r.w[k]
		out := r.Host.Out(k)
		if len(out) < 2*frames {
			out = nil
		} else {
			out = out[:2*frames]
		}
		binary.LittleEndian.PutUint32(b[:], uint32(len(out)))
		w.Write(b[:])
		for _, v := range out {
			binary.LittleEndian.PutUint32(b[:], math.Float32bits(v))
			if _, err := w.Write(b[:]); err != nil && r.t.err == nil {
				r.t.err = err
			}
		}
	}
}

// Effects are not taped: what comes out of one depends on what goes in,
// and a stem puts less in. They run again, live, in every pass.
func (r *recorder) WantFX(name string) {
	if r.t.live != nil {
		r.t.live.WantFX(name)
	}
}

func (r *recorder) Process(name string, buf, key []float32) bool {
	return r.t.live != nil && r.t.live.Process(name, buf, key)
}

func (r *recorder) Latency(name string) int {
	if r.t.live == nil {
		return 0
	}
	return r.t.live.Latency(name)
}

// done writes out what is still waiting. Replay calls it.
func (r *recorder) done() {
	for _, w := range r.w {
		if err := w.Flush(); err != nil && r.t.err == nil {
			r.t.err = err
		}
	}
}

// Finish ends a recording made with Record: call it when the render is
// over, before Replay.
func (t *Tape) Finish(h plugin.Host) {
	if r, ok := h.(*recorder); ok {
		r.done()
	}
}

// Replay is a plugin.Host that plays the tape back: each plug-in is as
// ready as it was, takes no notes, and gives the blocks it gave before, in
// order. The render must ask for the same blocks as the one recorded.
func (t *Tape) Replay() plugin.Host {
	p := &player{t: t, r: map[string]*bufio.Reader{}, out: map[string][]float32{}}
	for k, f := range t.files {
		if _, err := f.Seek(0, io.SeekStart); err != nil && t.err == nil {
			t.err = err
		}
		p.r[k] = bufio.NewReaderSize(f, 1<<16)
	}
	return p
}

type player struct {
	flushed map[string]bool // the effects emptied for this pass
	t       *Tape
	r       map[string]*bufio.Reader
	out     map[string][]float32
}

func (p *player) WantFX(name string) {
	if p.t.live == nil {
		return
	}
	p.t.live.WantFX(name)
	// each pass starts with the effect empty, as the first did: not with
	// the tail of the pass before
	if f, ok := p.t.live.(interface{ Flush(string) }); ok && !p.flushed[key(name)] {
		if p.flushed == nil {
			p.flushed = map[string]bool{}
		}
		p.flushed[key(name)] = true
		f.Flush(name)
	}
}

func (p *player) Process(name string, buf, key []float32) bool {
	return p.t.live != nil && p.t.live.Process(name, buf, key)
}

func (p *player) Latency(name string) int {
	if p.t.live == nil {
		return 0
	}
	return p.t.live.Latency(name)
}

func (p *player) Want(string)                          {}
func (p *player) Preset(string, string)                {}
func (p *player) Note(string, bool, int, float64, int) {}
func (p *player) Set(string, string, float64, int)     {}
func (p *player) Quiet()                               {}
func (p *player) Out(name string) []float32            { return p.out[key(name)] }
func (p *player) Status(name string) plugin.Status {
	if st, ok := p.t.status[key(name)]; ok {
		return st
	}
	return plugin.Failed
}

func (p *player) Tick(frames int) {
	var b [4]byte
	for _, k := range p.t.names {
		r := p.r[k]
		p.out[k] = nil
		if _, err := io.ReadFull(r, b[:]); err != nil {
			continue // past the end of the tape: silence
		}
		n := int(binary.LittleEndian.Uint32(b[:]))
		if n == 0 || n > 2*MaxBlock {
			continue
		}
		buf := make([]float32, n)
		for i := range buf {
			if _, err := io.ReadFull(r, b[:]); err != nil {
				buf = nil
				break
			}
			buf[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[:]))
		}
		if len(buf) >= 2*frames {
			p.out[k] = buf
		}
	}
}
