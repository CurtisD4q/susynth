// Package plughost is what runs inside susynth-plughost, the helper program
// CLAP (and later VST3) plug-ins run in, so a plug-in that crashes ends that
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
//	activate <h> <rate> <maxframes>
//	note <h> on|off <key> <velocity> <frame>
//	set <h> <param id> <value> <frame>
//	run <h> <frames> [<base64 input>]        → audio<TAB>base64 of interleaved float32 LE
//	save <h>                                 → state<TAB>base64
//	restore <h> <base64>
//	close <h>
//
// Audio crossing as base64 lines is the prototype's way; it will move to
// shared memory when plug-ins join the engine.
package plughost

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"runtime"
	"strconv"
	"strings"

	"github.com/CurtisD4q/pmin-tools/helper"
	"github.com/susynth/susynth/internal/plugin"
	"github.com/susynth/susynth/internal/plugin/clap"
)

// Protocol and Version are what the host speaks; susynth checks them
// before sending anything.
const (
	Protocol = "susynth-plughost"
	Version  = 2
)

// Registry is the formats the host can load.
func Registry() *plugin.Registry {
	r := &plugin.Registry{}
	r.Register(clap.Format{})
	return r
}

type host struct {
	reg   *plugin.Registry
	insts map[int]plugin.Instance
	next  int
	w     *bufio.Writer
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
		if frames <= 0 || frames > 1<<16 {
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
	default:
		return fmt.Errorf("%s: not known to this plug-in host", f[0])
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
