// Package plughost is what runs inside susynth-plughost, the helper program
// CLAP and VST3 plug-ins run in, so a plug-in that crashes ends that
// program and not susynth.
//
// It speaks the pmin-tools helper protocol: it greets with its protocol and
// version, then answers one tab-separated line with one or more lines, the
// last of which is "ok" or "err<TAB>why". It ends when its input closes.
//
//	ping                                     → pong
//	scan                                     → plug<TAB>format<TAB>id<TAB>name<TAB>vendor<TAB>kind<TAB>path …
//	load <path> <id>                         → loaded<TAB>handle<TAB>name<TAB>kind
//	params <h>                               → param<TAB>id<TAB>name<TAB>min<TAB>max<TAB>default …
//	activate <h> <rate> <maxframes> [offline]  offline: rendering to a file, so take the time each block needs
//	note <h> on|off <key> <velocity> <frame>
//	set <h> <param id> <value> <frame>
//	run <h> <frames> [<base64 input>]        → audio<TAB>base64 of interleaved float32 LE
//	save <h>                                 → state<TAB>base64
//	restore <h> <base64>
//	close <h>
//	preset <h> <file>                        load a preset file (.vstpreset, for VST3)
//	shm <path> <maxframes>                   map memory shared with susynth
//	tick <h> <frames> [<events>]             → audio<TAB>base64, without shm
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
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/CurtisD4q/pmin-sys/shm"
	"github.com/CurtisD4q/pmin-tools/helper"
	"github.com/susynth/susynth/internal/plugin"
	"github.com/susynth/susynth/internal/plugin/clap"
	"github.com/susynth/susynth/internal/plugin/vst3"
)

// Protocol and Version are what the host speaks; susynth checks them
// before sending anything.
const (
	Protocol = "susynth-plughost"
	Version  = 3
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
	mem   *shm.Region // audio shared with susynth, once "shm" has said where
	memN  int         // the most frames a block in it holds
	block []float32   // a block's audio when no memory is shared
}

// Serve answers lines from in on out until in closes. Plug-ins are driven
// from this one goroutine, on one OS thread, as CLAP asks.
func Serve(in io.Reader, out io.Writer) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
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
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if f[0] == "" {
			continue
		}
		if err := h.do(f); err != nil {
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
			fmt.Fprintf(h.w, "param\t%d\t%s\t%g\t%g\t%g\n", p.ID, p.Name, p.Min, p.Max, p.Default)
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
		return in.LoadState(st)
	case "close":
		n, _ := strconv.Atoi(f[min(1, len(f)-1)])
		if in := h.insts[n]; in != nil {
			in.Close()
			delete(h.insts, n)
		}
	case "preset":
		if err := need(f, 3); err != nil {
			return err
		}
		in, err := h.inst(f[1])
		if err != nil {
			return err
		}
		return loadPreset(in, f[2])
	case "shm":
		if err := need(f, 3); err != nil {
			return err
		}
		frames, _ := strconv.Atoi(f[2])
		if frames <= 0 || frames > MaxBlock {
			return fmt.Errorf("bad block length %d", frames)
		}
		m, err := shm.Open(f[1], 8*frames)
		if err != nil {
			return err
		}
		h.mem.Close()
		h.mem, h.memN = m, frames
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

// loadPreset gives a plug-in the sound saved in a preset file.
func loadPreset(in plugin.Instance, path string) error {
	info := in.Info()
	if info.Format != "vst3" || !strings.EqualFold(filepath.Ext(path), ".vstpreset") {
		return fmt.Errorf("only .vstpreset files, for VST3 plug-ins, can be loaded so far (%s is %s)", info.Name, strings.ToUpper(info.Format))
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.Size() > 256<<20 {
		return fmt.Errorf("%s is too big to be a preset", filepath.Base(path))
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	st, err := vst3.PresetState(b, info.ID)
	if err != nil {
		return err
	}
	return in.LoadState(st)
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
