// Package fxhelp is what an effects helper is built with: a small program
// that runs beside susynth and makes the sound of effects for it, so that
// effects can come from a module and not be compiled into susynth. The
// helper's main gives Serve a source of effects (kit/fx), and Serve
// answers susynth until its input ends.
//
// susynth and the helper talk in lines, as susynth and its plug-in host
// do, and hand each block of sound over in memory they share (kit/beside):
//
//	hello susynth-fx 1                     the helper's first line
//	names                                  -> names <TAB> JSON: [{"name","mix"}],
//	                                       or {"effects":[{"name","mix"}]}
//	new  ID NAME RATE PATH JSON-OPTIONS    make an effect; PATH is its memory
//	set  ID NAME JSON-OPTIONS              change its options
//	tick ID FRAMES BLOCK KEYED             process a block
//	free ID                                it is done with
//	say  WORDS                             the helper's, at any time: for the
//	                                       person playing (kit/fx's Teller)
//
// Fields are parted by tabs. new and tick are answered in the effect's
// memory: the number of the block finished (new is block 1) and how it
// went, with how long the effect lives on after its sound is gone.
//
// A line that is none of these ends the talk, on either side, as it does with
// the lines of a language (kit/langhelp) and of voices (kit/voicehelp). A
// field in the JSON that is not known, and an option that is no number, are
// left alone.
package fxhelp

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
	"unicode"
	"unsafe"

	"github.com/CurtisD4q/susynth/kit/beside"
	"github.com/CurtisD4q/susynth/kit/fpu"
	"github.com/CurtisD4q/susynth/kit/fx"
)

// Protocol and Version are what susynth and an effects helper greet with.
const (
	Protocol = "susynth-fx"
	Version  = 1
)

// MaxFrames is the most frames of stereo sound one block holds: a longer
// stretch of sound is handed over as several.
const MaxFrames = 4096

// How a block went.
const (
	OK      = 0
	Refused = 1 // there is no such effect, or it could not be made
)

// MemSize is the size of an effect's memory: the sound in, the sound it
// is to listen to (its sidechain), the sound out, and the answer's words.
const MemSize = 3*8*MaxFrames + 64

// Mem is an effect's memory as both sides see it.
type Mem struct {
	In, Key, Out []float32 // MaxFrames of interleaved stereo each
	Done, Status *uint32   // the block finished, and how it went
	kill         *uint64   // KillDelay, as a float64's bits
}

// MemOf lays an effect's memory out over a region of MemSize bytes.
func MemOf(r *beside.Region) (Mem, error) {
	if r == nil || len(r.Data) < MemSize {
		return Mem{}, fmt.Errorf("an effect's memory is %d bytes", MemSize)
	}
	fl := beside.Float32s(r.Data[:3*8*MaxFrames])
	words := unsafe.Pointer(&r.Data[3*8*MaxFrames])
	return Mem{
		In: fl[:2*MaxFrames], Key: fl[2*MaxFrames : 4*MaxFrames], Out: fl[4*MaxFrames : 6*MaxFrames],
		Done: (*uint32)(words), Status: (*uint32)(unsafe.Add(words, 4)), kill: (*uint64)(unsafe.Add(words, 8)),
	}, nil
}

// KillDelay is how long the effect lives on after its sound is gone, in
// seconds, as the helper last said.
func (m Mem) KillDelay() float64 { return math.Float64frombits(atomic.LoadUint64(m.kill)) }

func (m Mem) setKillDelay(s float64) { atomic.StoreUint64(m.kill, math.Float64bits(s)) }

// Named is an effect's name and its mix unless a set says, as names lists
// them.
type Named struct {
	Name string  `json:"name"`
	Mix  float64 `json:"mix"`
	// Times are the options that are times (fx.Timed): nil is not said, and fx.BeatTimes
	// hold, while an empty list says that there are none.
	Times *[]string `json:"times,omitempty"`
}

// Is reports whether it says the same.
func (n Named) Is(m Named) bool {
	return n.Name == m.Name && n.Mix == m.Mix && (n.Times == nil) == (m.Times == nil) && (n.Times == nil || slices.Equal(*n.Times, *m.Times))
}

// job is one line for an effect, done in the order the lines came.
type job struct {
	what   string
	name   string
	rate   float64
	path   string
	opts   map[string]float64
	frames int
	block  uint32
	keyed  bool
}

// served is one effect in the helper.
type served struct {
	jobs chan job
}

// run does an effect's jobs, one after another, until it is freed.
func (s *served) run(src fx.Source) {
	// An effect that could not begin (nowhere to answer) still takes what
	// it is sent, to the end: were its jobs left, the sixty-fifth would
	// stop the helper reading, and every other effect with it.
	defer func() {
		for range s.jobs {
		}
	}()
	// as susynth's own render threads do: numbers too small to matter are
	// zero here, so that an effect's tail costs no more than its sound and
	// is, to the bit, what it was when the effect was compiled into susynth
	defer fpu.NoDenormals()()
	var (
		unit fx.Unit
		reg  *beside.Region
		mem  Mem
	)
	defer func() {
		if reg != nil {
			reg.Close()
		}
	}()
	defer func() {
		if r, ok := unit.(fx.Releaser); ok {
			r.Release()
		}
	}()
	for j := range s.jobs {
		switch j.what {
		case "new":
			var err error
			if reg, err = beside.Open(j.path, MemSize); err != nil {
				return // nowhere to answer
			}
			if mem, err = MemOf(reg); err != nil {
				return
			}
			src.FromHz(j.name, j.opts)
			if unit = src.New(j.name, j.rate, j.opts); unit == nil {
				beside.Finish(mem.Done, mem.Status, j.block, Refused)
				continue
			}
			mem.setKillDelay(unit.KillDelay())
			beside.Finish(mem.Done, mem.Status, j.block, OK)
		case "set":
			if unit != nil {
				src.FromHz(j.name, j.opts)
				unit.Set(j.opts)
				mem.setKillDelay(unit.KillDelay())
			}
		case "tick":
			if reg == nil {
				continue
			}
			if unit == nil || j.frames < 0 || j.frames > MaxFrames {
				beside.Finish(mem.Done, mem.Status, j.block, Refused)
				continue
			}
			if k, ok := unit.(fx.Keyed); ok {
				if j.keyed {
					k.SetKey(mem.Key[:2*j.frames])
				} else {
					k.SetKey(nil)
				}
			}
			unit.Process(mem.Out[:2*j.frames], mem.In[:2*j.frames])
			mem.setKillDelay(unit.KillDelay())
			beside.Finish(mem.Done, mem.Status, j.block, OK)
		}
	}
}

// Names is what a helper answers names with: a list, or an object with it in, which has
// room for more. A line that is added here is sent only to a helper that says in it that
// it takes that. Serve writes the list yet, which every susynth reads.
type Names struct {
	Effects []Named `json:"effects"`
}

// ReadNames reads either.
func ReadNames(b []byte) (Names, error) {
	var n Names
	if strings.HasPrefix(strings.TrimSpace(string(b)), "{") {
		return n, json.Unmarshal(b, &n)
	}
	return n, json.Unmarshal(b, &n.Effects)
}

// Serve answers susynth from in on out with the effects of src, until in
// ends. It is the whole of an effects helper's main.
func Serve(src fx.Source, in io.Reader, out io.Writer) error {
	var outMu sync.Mutex
	say := func(line string) {
		outMu.Lock()
		defer outMu.Unlock()
		io.WriteString(out, line+"\n")
	}
	say(fmt.Sprintf("hello %s %d", Protocol, Version))
	if t, ok := src.(fx.Teller); ok {
		t.Tell(func(text string) { say("say\t" + Words(text)) })
	}
	units := map[string]*served{}
	defer func() {
		for _, u := range units {
			close(u.jobs)
		}
	}()
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		switch {
		case f[0] == "names" && len(f) == 1:
			var list []Named
			for _, n := range src.Names() {
				is := Named{Name: n, Mix: src.DefaultMix(n)}
				if t, ok := src.(fx.Timed); ok {
					if times, said := t.Times(n); said {
						times = append([]string{}, times...) // none is a list too
						is.Times = &times
					}
				}
				list = append(list, is)
			}
			b, _ := json.Marshal(list)
			say("names\t" + string(b))
		case f[0] == "new" && len(f) == 6:
			rate, err := strconv.ParseFloat(f[3], 64)
			opts, ok := options(f[5])
			if err != nil || !ok || units[f[1]] != nil {
				return errors.New("a line that makes nothing")
			}
			u := &served{jobs: make(chan job, 64)}
			units[f[1]] = u
			go u.run(src)
			u.jobs <- job{what: "new", name: f[2], rate: rate, path: f[4], opts: opts, block: 1}
		case f[0] == "set" && len(f) == 4:
			o, ok := options(f[3])
			if !ok {
				return errors.New("a line that sets nothing")
			}
			if u := units[f[1]]; u != nil {
				u.jobs <- job{what: "set", name: f[2], opts: o}
			}
		case f[0] == "tick" && len(f) == 5:
			frames, err1 := strconv.Atoi(f[2])
			block, err2 := strconv.ParseUint(f[3], 10, 32)
			if err1 != nil || err2 != nil {
				return errors.New("a line that asks for no block")
			}
			if u := units[f[1]]; u != nil {
				u.jobs <- job{what: "tick", frames: frames, block: uint32(block), keyed: f[4] == "1"}
			}
		case f[0] == "free" && len(f) == 2:
			if u := units[f[1]]; u != nil {
				close(u.jobs)
				delete(units, f[1])
			}
		default:
			return errors.New("a line that is none of " + Protocol + "'s")
		}
	}
	return sc.Err()
}

// MostWords is the most letters of what a helper says that are shown.
const MostWords = 400

// Words is text as one line of plain words, cut where it is too long: what
// a helper says is shown to a person, and is not to be more than that.
func Words(text string) string {
	text = strings.Join(strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || !unicode.IsPrint(r)
	}), " ")
	if r := []rune(text); len(r) > MostWords {
		text = string(r[:MostWords]) + "…"
	}
	return text
}

// options reads an effect's options from JSON. One that is no number is of a
// kind that is not known here, and is left out.
func options(s string) (map[string]float64, bool) {
	var all map[string]any
	if err := json.Unmarshal([]byte(s), &all); err != nil {
		return nil, false
	}
	o := make(map[string]float64, len(all))
	for name, v := range all {
		if x, ok := v.(float64); ok {
			o[name] = x
		}
	}
	return o, true
}

// Options writes an effect's options as JSON, for a new or set line. An
// option that is no number (NaN, an infinity) cannot be written, and is
// left out.
func Options(o map[string]float64) string {
	clean := make(map[string]float64, len(o))
	for k, v := range o {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			clean[k] = v
		}
	}
	b, _ := json.Marshal(clean)
	return string(b)
}
