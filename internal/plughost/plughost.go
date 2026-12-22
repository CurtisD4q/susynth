// Package plughost is what runs inside susynth-glicol-plughost, the helper program
// CLAP and VST3 plug-ins run in, so a plug-in that crashes ends that
// program and not susynth-glicol.
//
// It speaks the min-tools helper protocol: it greets with its protocol and
// version, then answers one tab-separated line with one or more lines, the
// last of which is "ok" or "err<TAB>why". It ends when its input closes.
//
//	ping                                     → pong
//	scan                                     → plug<TAB>format<TAB>id<TAB>name<TAB>vendor<TAB>kind<TAB>path …
//	load <path> <id>                         → loaded<TAB>handle<TAB>name<TAB>kind
//	params <h>                               → param<TAB>id<TAB>name<TAB>min<TAB>max<TAB>default …
//	                                           (then group, flags and steps, where the plug-in gives them)
//	describe <h> [from]                      → feature<TAB>name … page<TAB>section<TAB>name<TAB>ids (from 0 only) shape<TAB>id<TAB>kind<TAB>steps<TAB>value=label␟… [next<TAB>from]
//	text <h> <id>=<value>;…                  → text<TAB>id<TAB>value<TAB>the plug-in's words for it …
//	values <h> [from]                        → v<TAB>id<TAB>value … every control's value now [next<TAB>from]
//	                                           describe and values answer in pieces of about 2 ms, so they fit
//	                                           between two blocks of sound; next says where the next piece starts
//	value <h> <id> <words>                   → value<TAB>id<TAB>the value the plug-in shows as those words (none: it cannot say)
//	activate <h> <rate> <maxframes> [offline]  offline: rendering to a file, so take the time each block needs
//	note <h> on|off <key> <velocity> <frame>
//	set <h> <param id> <value> <frame>
//	run <h> <frames> [<base64 input>]        → audio<TAB>base64 of interleaved float32 LE
//	save <h>                                 → state<TAB>base64
//	restore <h> <base64>
//	close <h>
//	preset <h> <file|name|sfz:file>          load a preset: a file, one of those listed by its name, or an SFZ file (sfizz)
//	presetbg <h> <file|name|sfz:file>        as preset, but loading on a thread of its own while blocks go on (6)
//	presetsbg <h>                            as presets, listed on a thread of its own; presetpoll tells them (7)
//	presetpoll                               → loading, or done (err if it would not load), after any presets found
//	latency <h>                              → latency<TAB>frames it delays sound by
//	presets <h>                              → preset<TAB>name<TAB>file|internal<TAB>location<TAB>key …
//	shm <path> <maxframes>                   map memory shared with susynth-glicol
//	tick <h> <frames> [<events>] [k]         → audio<TAB>base64, without shm; k: a sidechain block follows the block in shm
//
// Plug-in windows are not opened: susynth-glicol is a terminal program, and every
// control is reached by name instead. The way is left open for them. A
// plug-in already lives in a process of its own, which is where its window
// would have to be made (a "gui <h> open|close" command here, calling
// clap.gui or IPlugView on this process's main thread, which Serve keeps
// for plug-in calls); what the person changes in a window reaches the set
// the way a change from the Plug-ins page does, because the plug-in's whole
// state is saved beside the set (Session.Save) and given back (Keep); and a
// change made in a window is told to the host through the parameter events
// the two formats already send, which run and tick would pass back as
// lines. None of that needs the protocol or the session reshaped.
//
// tick is one block of music in one line: the block's notes and parameter
// changes, each with the frame it lands on, and then the audio. With memory
// shared (shm) the audio is written there, at its start, as interleaved
// stereo float32, and for an effect read from there first; nothing but
// "ok" crosses the pipe. Without, it comes back as a base64 line, as run's
// does. Events are joined by ';':
//
//	n,<1 on|0 off>,<key>,<velocity>,<frame>
//	p,<param id>,<value>,<frame>
package plughost

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/CurtisD4q/min-sys/shm"
	"github.com/CurtisD4q/min-tools/helper"
	"github.com/susynth/susynth-glicol/internal/fpu"
	"github.com/susynth/susynth-glicol/internal/plugin"
	"github.com/susynth/susynth-glicol/internal/plugin/clap"
	"github.com/susynth/susynth-glicol/internal/plugin/vst3"
	"github.com/susynth/susynth-glicol/internal/rt"
)

// Protocol and Version are what the host speaks; susynth-glicol checks them
// before sending anything.
const (
	Protocol = "susynth-glicol-plughost"
	Version  = 7 // 4: describe, text, value, values; 5: a block's answer by the shared words; 6: presetbg, presetpoll; 7: presetsbg
)

// Registry is the formats the host can load.
func Registry() *plugin.Registry {
	r := &plugin.Registry{}
	r.Register(clap.Format{}, vst3.Format{})
	return r
}

type host struct {
	reg   *plugin.Registry
	insts map[int]plugin.Instance
	next  int
	w     *bufio.Writer
	mem   *shm.Region // audio shared with susynth-glicol, once "shm" has said where
	// the words a block's answer is given by, in mem (fast.go)
	done, status, late *uint32
	toldLate           int       // the delay last told
	memN               int       // the most frames a block in it holds
	block              []float32 // a block's audio when no memory is shared

	params map[int][]plugin.Param // each plug-in's controls, as last read: a long list is costly to read again

	thread int64   // the OS thread Serve runs on (clap.ThreadID)
	bg     *bgLoad // a preset loading beside the sound, until presetpoll has told of it
}

// bgLoad is a preset loading on a thread of its own while the plug-in
// goes on playing (presetbg). Until it is done, blocks are made and
// nothing else is asked of any plug-in: everything else is main-thread
// work, and the loading thread is the main thread meanwhile.
type bgLoad struct {
	done     chan error
	finished bool
	err      error
	lines    []string // what it found (presetsbg), for presetpoll to tell
}

// loading reports whether a preset is loading beside the sound now.
func (h *host) loading() bool { return h.bg != nil && !h.bg.finished }

// waitLoad waits for a preset loading beside the sound to be done.
func (h *host) waitLoad() {
	if h.loading() {
		h.bg.err, h.bg.finished = <-h.bg.done, true
	}
}

// chunk is how long one answer to describe or values may take: short
// enough to fit between two blocks of sound, so a plug-in that is
// playing is not kept from making the next.
const chunk = 2 * time.Millisecond

// controls is plug-in n's controls, read once.
func (h *host) controls(n string, in plugin.Instance) []plugin.Param {
	k, _ := strconv.Atoi(n)
	if ps, ok := h.params[k]; ok {
		return ps
	}
	if h.params == nil {
		h.params = map[int][]plugin.Param{}
	}
	ps := in.Params()
	h.params[k] = ps
	return ps
}

// forget drops what was read of plug-in n's controls: after a preset or
// a restore they may be other ones.
func (h *host) forget(n string) {
	k, _ := strconv.Atoi(n)
	delete(h.params, k)
}

// from is where an answer given in pieces goes on from: the field at i,
// or 0.
func from(f []string, i int) int {
	if len(f) <= i {
		return 0
	}
	n, _ := strconv.Atoi(f[i])
	return max(0, n)
}

// Serve answers lines from in on out until in closes. Plug-ins are driven
// from this one goroutine, on one OS thread, as CLAP asks.
func Serve(in io.Reader, out io.Writer) error {
	// one thread, with denormal numbers off as a host's audio thread has
	// them: a plug-in's dying tail must not cost many times its sound
	defer fpu.NoDenormals()()
	h := &host{reg: Registry(), insts: map[int]plugin.Instance{}, w: bufio.NewWriter(out)}
	defer func() {
		for _, i := range h.insts {
			i.Close()
		}
		h.mem.Close()
	}()
	if err := helper.Hello(h.w, Protocol, Version); err != nil {
		return err
	}
	if err := h.w.Flush(); err != nil {
		return err
	}
	// While it waits for the next block it is a real-time thread, a
	// little under the engine's render, so the engine's asking wakes it
	// at once however busy the machine is. Anything else it is asked
	// (loading a plug-in, reading its controls, saving its sound) can
	// take long, and is done at ordinary priority: a plug-in that runs
	// away must not take the machine with it.
	dropRT, rtErr := rt.Realtime(rt.Helper)
	defer func() { dropRT() }()
	// this thread is the plug-ins' main and audio thread (fpu locked it)
	h.thread = clap.ThreadID()
	clap.SetThreads(h.thread, h.thread)
	defer h.waitLoad() // a plug-in is not closed under a preset loading
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if f[0] == "" {
			continue
		}
		slow := rtErr == nil && !h.short(f)
		if slow {
			dropRT()
		}
		if f[0] != "tick" && f[0] != "presetpoll" {
			h.waitLoad() // main-thread work waits for the loading thread
		}
		err := h.do(f)
		lateChanged := false
		if !h.loading() { // both are main-thread calls
			h.attend()
			// The plug-in's delay is read after everything it is asked,
			// blocks included: one that is restarted has a new one, and
			// some (LSP's VST3 plug-ins) change theirs once they have
			// played a little without a word to the host.
			lateChanged = h.tellLatency()
		}
		if slow {
			dropRT, rtErr = rt.Realtime(rt.Helper)
		}
		if seq, ok := fastSeq(f); ok && h.done != nil {
			// a block: the answer is a word and a wake-up, not a line
			how := uint32(ackOK)
			if err != nil {
				how = ackRefused
			}
			finish(h.done, h.status, seq, how)
			continue
		}
		if lateChanged && f[0] == "tick" {
			// the answer is a line: the new delay goes with it
			fmt.Fprintf(h.w, "latency\t%d\n", h.latency())
		}
		if err != nil {
			fmt.Fprintf(h.w, "err\t%s\n", strings.ReplaceAll(err.Error(), "\n", " "))
		} else {
			fmt.Fprintln(h.w, "ok")
		}
		if err := h.w.Flush(); err != nil {
			return err
		}
	}
	return sc.Err()
}

// attend does what the plug-ins have asked of their host since it last
// looked: work on their main thread, and a restart. It reports whether
// one was restarted (its delay may have changed).
func (h *host) attend() (restarted bool) {
	for _, in := range h.insts {
		if a, ok := in.(plugin.Asker); ok {
			a.Idle()
			if did, _ := a.Restart(); did {
				restarted = true
			}
		}
	}
	return restarted
}

// short reports whether a command is a block of sound or one of the short
// questions put between two blocks (a value, a piece of a description, how
// a preset is coming on): those are answered at real-time priority, as the
// blocks are. At ordinary priority, on a busy computer, the answer to one
// could wait its turn for longer than the next block waits (10 ms), and
// that block was late.
func (h *host) short(f []string) bool {
	switch f[0] {
	case "tick", "presetpoll", "value", "text", "latency":
		return true
	case "describe", "values":
		// a piece of 2 ms, once the plug-in's controls have been read:
		// reading them the first time can take long
		if len(f) < 2 {
			return false
		}
		k, _ := strconv.Atoi(f[1])
		_, read := h.params[k]
		return read
	case "presetbg", "presetsbg":
		// only started here, when the work goes to a thread of its own
		if len(f) < 2 || (f[0] == "presetbg" && len(f) > 2 && strings.HasPrefix(f[2], "sfz:")) {
			return false
		}
		in, err := h.inst(f[1])
		if err != nil {
			return false
		}
		b, ok := in.(interface{ LoadsPresetsBeside() bool })
		return ok && b.LoadsPresetsBeside()
	}
	return false
}

// latency is how many frames late the plug-in's sound comes out.
func (h *host) latency() int {
	n := 0
	for _, in := range h.insts {
		if l, ok := in.(plugin.Latent); ok {
			n = max(n, l.Latency())
		}
	}
	return n
}

// tellLatency writes the delay where susynth-glicol reads it each block, and
// reports whether it has changed since it was last told.
func (h *host) tellLatency() (changed bool) {
	n := h.latency()
	if h.late != nil {
		atomic.StoreUint32(h.late, uint32(n))
	}
	changed, h.toldLate = n != h.toldLate, n
	return changed
}

func (h *host) inst(s string) (plugin.Instance, error) {
	n, _ := strconv.Atoi(s)
	if i := h.insts[n]; i != nil {
		return i, nil
	}
	return nil, fmt.Errorf("no plug-in %q loaded", s)
}

func need(f []string, n int) error {
	if len(f) < n {
		return fmt.Errorf("%s needs %d values", f[0], n-1)
	}
	return nil
}

func num(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func (h *host) do(f []string) error {
	switch f[0] {
	case "ping":
		fmt.Fprintln(h.w, "pong")
	case "scan":
		var errs []string
		for _, fm := range h.reg.Formats() {
			infos, err := fm.Scan(fm.Dirs())
			if err != nil {
				errs = append(errs, err.Error())
			}
			for _, i := range infos {
				fmt.Fprintf(h.w, "plug\t%s\t%s\t%s\t%s\t%s\t%s\n", i.Format, i.ID, i.Name, i.Vendor, i.Kind, i.Path)
			}
		}
		if len(errs) > 0 {
			return fmt.Errorf("%s", strings.Join(errs, "; "))
		}
	case "load":
		if err := need(f, 3); err != nil {
			return err
		}
		fm, ok := h.reg.For(f[1])
		if !ok {
			return plugin.ErrNoFormat
		}
		in, err := fm.Load(plugin.Info{Path: f[1], ID: f[2]})
		if err != nil {
			return err
		}
		h.next++
		h.insts[h.next] = in
		fmt.Fprintf(h.w, "loaded\t%d\t%s\t%s\n", h.next, in.Info().Name, in.Info().Kind)
	case "params":
		in, err := h.inst(f[min(1, len(f)-1)])
		if err != nil {
			return err
		}
		for _, p := range in.Params() {
			fmt.Fprintf(h.w, "param\t%d\t%s\t%g\t%g\t%g\t%s\t%d\t%d\n", p.ID, oneLine(p.Name), p.Min, p.Max, p.Default, oneLine(p.Group), p.Flags, p.Steps)
		}
	case "describe":
		in, err := h.inst(f[min(1, len(f)-1)])
		if err != nil {
			return err
		}
		ps, at := h.controls(f[min(1, len(f)-1)], in), from(f, 2)
		if at == 0 { // the first piece: what it is, and its pages
			d := plugin.DescribeHead(in)
			for _, ft := range d.Features {
				fmt.Fprintf(h.w, "feature\t%s\n", oneLine(ft))
			}
			for _, pg := range d.Pages {
				ids := make([]string, len(pg.Params))
				for i, id := range pg.Params {
					ids[i] = strconv.FormatUint(uint64(id), 10)
				}
				fmt.Fprintf(h.w, "page\t%s\t%s\t%s\n", oneLine(pg.Section), oneLine(pg.Name), strings.Join(ids, ","))
			}
		}
		shapes := map[uint32]plugin.Shape{}
		next := plugin.DescribeShapes(in, ps, at, chunk, shapes)
		for _, p := range ps[min(at, len(ps)):next] { // in the controls' order
			sh, ok := shapes[p.ID]
			if !ok {
				continue
			}
			opts := make([]string, len(sh.Options))
			for i, o := range sh.Options {
				opts[i] = fmt.Sprintf("%g=%s", o.Value, oneLine(o.Label))
			}
			fmt.Fprintf(h.w, "shape\t%d\t%s\t%d\t%s\n", p.ID, sh.Kind, sh.N, strings.Join(opts, "\x1f"))
		}
		if next < len(ps) {
			fmt.Fprintf(h.w, "next\t%d\n", next)
		}
	case "values":
		in, err := h.inst(f[min(1, len(f)-1)])
		if err != nil {
			return err
		}
		vr, ok := in.(interface {
			Value(id uint32) (float64, bool)
		})
		if !ok {
			return nil
		}
		ps, at := h.controls(f[min(1, len(f)-1)], in), from(f, 2)
		start := time.Now()
		for i := at; i < len(ps); i++ {
			if i > at && time.Since(start) >= chunk {
				fmt.Fprintf(h.w, "next\t%d\n", i)
				break
			}
			if v, ok := vr.Value(ps[i].ID); ok {
				fmt.Fprintf(h.w, "v\t%d\t%s\n", ps[i].ID, strconv.FormatFloat(v, 'g', -1, 64))
			}
		}
	case "value":
		if err := need(f, 4); err != nil {
			return err
		}
		in, err := h.inst(f[1])
		if err != nil {
			return err
		}
		id, _ := strconv.ParseUint(f[2], 10, 32)
		for _, p := range in.Params() {
			if p.ID == uint32(id) {
				if v, ok := plugin.ValueFromText(in, p, f[3]); ok {
					fmt.Fprintf(h.w, "value\t%d\t%s\n", id, strconv.FormatFloat(v, 'g', -1, 64))
				}
			}
		}
	case "text":
		if err := need(f, 3); err != nil {
			return err
		}
		in, err := h.inst(f[1])
		if err != nil {
			return err
		}
		tx, ok := in.(plugin.Texter)
		if !ok {
			return nil
		}
		for _, q := range strings.Split(f[2], ";") {
			ids, vs, _ := strings.Cut(q, "=")
			id, err := strconv.ParseUint(ids, 10, 32)
			if err != nil {
				continue
			}
			if t, ok := tx.ValueText(uint32(id), num(vs)); ok {
				fmt.Fprintf(h.w, "text\t%d\t%s\t%s\n", id, vs, oneLine(t))
			}
		}
	case "activate":
		if err := need(f, 4); err != nil {
			return err
		}
		in, err := h.inst(f[1])
		if err != nil {
			return err
		}
		frames, _ := strconv.Atoi(f[3])
		if o, ok := in.(plugin.Offliner); ok {
			o.SetOffline(len(f) > 4 && f[4] == "offline")
		}
		return in.Activate(num(f[2]), frames)
	case "note":
		if err := need(f, 6); err != nil {
			return err
		}
		in, err := h.inst(f[1])
		if err != nil {
			return err
		}
		key, _ := strconv.Atoi(f[3])
		at, _ := strconv.Atoi(f[5])
		in.Note(f[2] == "on", key, num(f[4]), at)
	case "set":
		if err := need(f, 5); err != nil {
			return err
		}
		in, err := h.inst(f[1])
		if err != nil {
			return err
		}
		id, _ := strconv.ParseUint(f[2], 10, 32)
		at, _ := strconv.Atoi(f[4])
		in.SetParam(uint32(id), num(f[3]), at)
	case "run":
		if err := need(f, 3); err != nil {
			return err
		}
		in, err := h.inst(f[1])
		if err != nil {
			return err
		}
		frames, _ := strconv.Atoi(f[2])
		if frames <= 0 || frames > MaxBlock {
			return fmt.Errorf("bad block length %d", frames)
		}
		buf := make([]float32, 2*frames)
		if len(f) > 3 && f[3] != "" {
			if err := decodeAudio(f[3], buf); err != nil {
				return err
			}
		}
		if err := in.Process(buf, frames); err != nil {
			return err
		}
		fmt.Fprintf(h.w, "audio\t%s\n", EncodeAudio(buf))
	case "save":
		in, err := h.inst(f[min(1, len(f)-1)])
		if err != nil {
			return err
		}
		st, err := in.SaveState()
		if err != nil {
			return err
		}
		fmt.Fprintf(h.w, "state\t%s\n", base64.StdEncoding.EncodeToString(st))
	case "restore":
		if err := need(f, 3); err != nil {
			return err
		}
		in, err := h.inst(f[1])
		if err != nil {
			return err
		}
		st, err := base64.StdEncoding.DecodeString(f[2])
		if err != nil {
			return err
		}
		h.forget(f[1])
		return in.LoadState(st)
	case "close":
		n, _ := strconv.Atoi(f[min(1, len(f)-1)])
		if in := h.insts[n]; in != nil {
			in.Close()
			delete(h.insts, n)
			delete(h.params, n)
		}
	case "preset":
		if err := need(f, 3); err != nil {
			return err
		}
		in, err := h.inst(f[1])
		if err != nil {
			return err
		}
		h.forget(f[1])
		return loadPreset(in, f[2])
	case "presetbg":
		// as preset, on a thread of its own while blocks go on being made;
		// presetpoll says when it is done. Where that cannot be (not a
		// CLAP preset, threads that cannot be told apart) it is loaded
		// here and now, as preset is.
		if err := need(f, 3); err != nil {
			return err
		}
		in, err := h.inst(f[1])
		if err != nil {
			return err
		}
		h.forget(f[1])
		bg := &bgLoad{done: make(chan error, 1)}
		h.bg = bg
		b, ok := in.(interface{ LoadsPresetsBeside() bool })
		if !ok || !b.LoadsPresetsBeside() || strings.HasPrefix(f[2], "sfz:") {
			bg.err, bg.finished = loadPreset(in, f[2]), true
			return nil
		}
		serve, what := h.thread, f[2]
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			clap.SetThreads(clap.ThreadID(), serve)
			err := loadPreset(in, what)
			// what the plug-in wants done on its main thread after a load
			// (Surge XT tells of its controls again) is done here too,
			// not between two blocks, where it made one late
			if a, ok := in.(plugin.Asker); ok {
				a.Idle()
			}
			clap.SetThreads(serve, serve)
			bg.done <- err
		}()
	case "presetsbg":
		// as presets, listed on a thread of its own while blocks go on
		// being made (a synth with thousands of presets takes a while);
		// presetpoll tells them when it is done
		in, err := h.inst(f[min(1, len(f)-1)])
		if err != nil {
			return err
		}
		bg := &bgLoad{done: make(chan error, 1)}
		h.bg = bg
		list := func() {
			pr, ok := in.(plugin.Presetter)
			if !ok {
				return
			}
			clean := strings.NewReplacer("\t", " ", "\n", " ")
			for _, p := range pr.Presets() {
				kind := "file"
				if p.Internal {
					kind = "internal"
				}
				bg.lines = append(bg.lines, fmt.Sprintf("preset\t%s\t%s\t%s\t%s", clean.Replace(p.Name), kind, clean.Replace(p.Location), clean.Replace(p.Key)))
			}
		}
		b, ok := in.(interface{ LoadsPresetsBeside() bool })
		if !ok || !b.LoadsPresetsBeside() {
			list()
			bg.finished = true
			return nil
		}
		serve := h.thread
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			clap.SetThreads(clap.ThreadID(), serve)
			list()
			clap.SetThreads(serve, serve)
			bg.done <- nil
		}()
	case "presetpoll":
		// loading, or done (an err if the preset would not load)
		if h.bg == nil {
			fmt.Fprintln(h.w, "done")
			return nil
		}
		if !h.bg.finished {
			select {
			case h.bg.err = <-h.bg.done:
				h.bg.finished = true
			default:
				fmt.Fprintln(h.w, "loading")
				return nil
			}
		}
		err, lines := h.bg.err, h.bg.lines
		h.bg = nil
		if err != nil {
			return err
		}
		for _, l := range lines {
			fmt.Fprintln(h.w, l)
		}
		fmt.Fprintln(h.w, "done")
	case "latency":
		in, err := h.inst(f[min(1, len(f)-1)])
		if err != nil {
			return err
		}
		n := 0
		if l, ok := in.(plugin.Latent); ok {
			n = l.Latency()
		}
		fmt.Fprintf(h.w, "latency\t%d\n", n)
	case "presets":
		in, err := h.inst(f[min(1, len(f)-1)])
		if err != nil {
			return err
		}
		if pr, ok := in.(plugin.Presetter); ok {
			clean := strings.NewReplacer("\t", " ", "\n", " ")
			for _, p := range pr.Presets() {
				kind := "file"
				if p.Internal {
					kind = "internal"
				}
				fmt.Fprintf(h.w, "preset\t%s\t%s\t%s\t%s\n", clean.Replace(p.Name), kind, clean.Replace(p.Location), clean.Replace(p.Key))
			}
		}
	case "shm":
		if err := need(f, 3); err != nil {
			return err
		}
		frames, _ := strconv.Atoi(f[2])
		if frames <= 0 || frames > MaxBlock {
			return fmt.Errorf("bad block length %d", frames)
		}
		m, err := shm.Open(f[1], memSize(frames))
		if err != nil {
			return err
		}
		h.mem.Close()
		h.mem, h.memN = m, frames
		h.done, h.status, h.late = ackWords(m, frames)
		h.tellLatency()
	case "tick":
		if err := need(f, 3); err != nil {
			return err
		}
		in, err := h.inst(f[1])
		if err != nil {
			return err
		}
		frames, _ := strconv.Atoi(f[2])
		if frames <= 0 || frames > MaxBlock || (h.mem != nil && frames > h.memN) {
			return fmt.Errorf("bad block length %d", frames)
		}
		if len(f) > 3 {
			if err := applyEvents(in, f[3], frames); err != nil {
				return err
			}
		}
		var buf []float32
		if h.mem != nil {
			buf = shm.Float32s(h.mem.Data)[:2*frames]
		} else {
			if len(h.block) < 2*frames {
				h.block = make([]float32, 2*frames)
			}
			buf = h.block[:2*frames]
		}
		if h.mem == nil || in.Info().Kind == plugin.Instrument {
			clear(buf) // an instrument takes no sound in
		}
		if k, ok := in.(plugin.Keyed); ok && h.mem != nil && len(f) > 4 && slices.Contains(f[4:], "k") {
			k.SetKey(shm.Float32s(h.mem.Data)[2*h.memN : 2*h.memN+2*frames])
		}
		if err := in.Process(buf, frames); err != nil {
			return err
		}
		if h.mem == nil {
			fmt.Fprintf(h.w, "audio\t%s\n", EncodeAudio(buf))
		}
	default:
		return fmt.Errorf("%s: not known to this plug-in host", f[0])
	}
	return nil
}

// loadPreset gives a plug-in a sound: a preset file, a preset by its name
// (one of those the plug-in lists), or, as "sfz:<file>", an SFZ instrument
// for a sampler that plays them.
func loadPreset(in plugin.Instance, what string) error {
	if path, ok := strings.CutPrefix(what, "sfz:"); ok {
		return loadSFZ(in, path)
	}
	pr, ok := in.(plugin.Presetter)
	if !ok {
		return fmt.Errorf("%s plug-ins cannot load presets yet", strings.ToUpper(in.Info().Format))
	}
	if _, err := os.Stat(what); err == nil {
		return pr.LoadPreset(plugin.Preset{Location: what})
	} else if filepath.IsAbs(what) || strings.ContainsAny(what, `/\`) {
		return err
	}
	all := pr.Presets()
	if len(all) == 0 {
		// find out why: a plug-in that cannot load any says so
		if err := pr.LoadPreset(plugin.Preset{Location: what}); err != nil && !os.IsNotExist(err) {
			return err
		}
		return fmt.Errorf("%s lists no presets, and there is no file %s", in.Info().Name, what)
	}
	p, err := plugin.FindPreset(all, what)
	if err != nil {
		return err
	}
	return pr.LoadPreset(p)
}

// loadSFZ has sfizz play an SFZ file. sfizz keeps the file's path at the
// start of its saved state (a version, then the path as a counted string),
// so the path is swapped in a copy of the state it has and given back.
func loadSFZ(in plugin.Instance, path string) error {
	info := in.Info()
	if !strings.Contains(strings.ToLower(info.Name), "sfizz") {
		return fmt.Errorf("sfz: needs the sfizz plug-in (use_plugin \"sfizz\", sfz: …); %s cannot be given an SFZ file this way", info.Name)
	}
	if info.Format != "vst3" {
		return errors.New("sfz: works with sfizz's VST3 form")
	}
	if _, err := os.Stat(path); err != nil {
		return err
	}
	st, err := in.SaveState()
	if err != nil {
		return err
	}
	comp, ctrl, err := vst3.SplitState(st)
	if err != nil {
		return err
	}
	if len(comp) < 12 {
		return errors.New("sfizz's saved state is not in the form expected")
	}
	n := int(binary.LittleEndian.Uint32(comp[8:]))
	if n < 1 || 12+n > len(comp) {
		return errors.New("sfizz's saved state is not in the form expected")
	}
	out := append([]byte(nil), comp[:8]...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(path)+1))
	out = append(append(out, path...), 0)
	out = append(out, comp[12+n:]...)
	return in.LoadState(vst3.JoinState(out, ctrl))
}

// MaxBlock is the most frames one block may carry.
const MaxBlock = 1 << 16

// applyEvents queues a tick's notes and parameter changes on a plug-in.
func applyEvents(in plugin.Instance, evs string, frames int) error {
	for _, ev := range strings.Split(evs, ";") {
		if ev == "" {
			continue
		}
		v := strings.Split(ev, ",")
		at := 0
		if len(v) > 0 {
			at, _ = strconv.Atoi(v[len(v)-1])
		}
		at = max(0, min(frames-1, at))
		switch {
		case v[0] == "n" && len(v) == 5:
			key, _ := strconv.Atoi(v[2])
			in.Note(v[1] == "1", key, num(v[3]), at)
		case v[0] == "b" && len(v) == 4:
			key, _ := strconv.Atoi(v[1])
			if b, ok := in.(plugin.NoteBender); ok {
				b.Bend(key, num(v[2]), at)
			}
		case v[0] == "p" && len(v) == 4:
			id, _ := strconv.ParseUint(v[1], 10, 32)
			in.SetParam(uint32(id), num(v[2]), at)
		default:
			return fmt.Errorf("bad event %q", ev)
		}
	}
	return nil
}

// EncodeAudio and DecodeAudio carry interleaved float32 audio in a line.
func EncodeAudio(buf []float32) string {
	b := make([]byte, 4*len(buf))
	for i, v := range buf {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(v))
	}
	return base64.StdEncoding.EncodeToString(b)
}

// DecodeAudio reads audio EncodeAudio wrote into buf.
func DecodeAudio(s string) ([]float32, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out, nil
}

func decodeAudio(s string, buf []float32) error {
	a, err := DecodeAudio(s)
	if err != nil {
		return err
	}
	copy(buf, a)
	return nil
}

// oneLine makes a plug-in's words safe for a line of the protocol.
func oneLine(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return ' '
		}
		return r
	}, s))
}
