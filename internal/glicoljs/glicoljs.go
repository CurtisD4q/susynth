// Package glicoljs runs the JavaScript that code written for glicol.org
// carries between ## and #, as glicol.org runs it, and puts what it gives
// in its place.
//
// glicol.org (window.run in Glicol's js/src/glicol.js) splits the code at
// each ##...#, runs each one as a strict-mode function, and puts the
// result's text in its place: nothing when there is no result, or when it
// throws (with a warning in the console). A piece that has ; or the two
// characters \n in it is a function body (it may return), any other is an
// expression. Every piece runs, in order, comments included: a song sets
// window.mix in a comment line and reads ##mix# further down.
//
// The helpers a song can call are glicol.org's own (js/src/utils.js):
// setBPM, s (a sample's name), r (Math.random), trackAmp, log, warn and
// console.log. The JavaScript here can do nothing else: it has no network,
// files or clock beyond Date, and a piece that runs too long is stopped.
package glicoljs

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"runtime/metrics"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dop251/goja"
)

// piece is glicol.org's own pattern: /(##.*?#)/s
var piece = regexp.MustCompile(`(?s)##.*?#`)

// Limit is how long one run's JavaScript may take, all pieces together.
const Limit = 2 * time.Second

// MemoryLimit is how much more memory one run's JavaScript may take, all
// pieces together: a set from anywhere must not be able to take the
// computer's.
const MemoryLimit = 256 << 20

// maxDepth is how deep its functions may call one another.
const maxDepth = 10000

// maxValue is the longest text a piece may put in the code.
const maxValue = 64 << 10

// watch stops the JavaScript when it has run for Limit, or taken
// MemoryLimit more memory than when it began; the function it gives stops
// the watching.
func (r *runner) watch() func() {
	heap := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(heap)
	start := heap[0].Value.Uint64()
	done := make(chan struct{})
	go func() {
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		end := time.After(Limit)
		for {
			select {
			case <-done:
				return
			case <-end:
				r.vm.Interrupt("it ran longer than " + Limit.String())
				return
			case <-tick.C:
				metrics.Read(heap)
				if now := heap[0].Value.Uint64(); now > start && now-start > MemoryLimit {
					r.vm.Interrupt(fmt.Sprintf("it took more than %d MB of memory", MemoryLimit>>20))
					return
				}
			}
		}
	}()
	return func() { close(done) }
}

// Note is something the JavaScript said: a warning (it threw, or a helper
// was given the wrong thing) or what it logged. Line counts from 1 in the
// code as it was given.
type Note struct {
	Line int
	Warn bool
	Text string
}

// Result is the code with every ##...# replaced, and what the JavaScript
// said along the way.
type Result struct {
	Code  string
	Notes []Note
	// BPM is the last tempo setBPM was given; 0 when it was not called
	BPM float64
	// Amp is the last trackAmp; 0 when it was not called
	Amp float64
	// Map takes places in Code to where they were written
	Map *Map
}

// Has says whether code has any JavaScript for Run to do.
func Has(code string) bool { return strings.Contains(code, "##") }

// Run runs each ##...# in code, in order, and puts its value in its place.
// samples are the names s() picks from, in a fixed order (glicol.org's is
// the order its samples happened to load in).
func Run(code string, samples []string) Result {
	if !Has(code) {
		return Result{Code: code}
	}
	r := &runner{vm: goja.New(), samples: samples}
	r.vm.SetMaxCallStackSize(maxDepth)
	r.setup()
	defer r.watch()()

	var b strings.Builder
	where := &Map{lines: strings.Split(code, "\n")}
	last := 0
	in, at := Pos{1, 0}, Pos{1, 0} // where code[last] is, and b's end
	for _, m := range piece.FindAllStringIndex(code, -1) {
		b.WriteString(code[last:m[0]])
		in, at = in.after(code[last:m[0]]), at.after(code[last:m[0]])
		r.line = in.Line
		v := r.piece(code[m[0]:m[1]])
		b.WriteString(v)
		e := edit{out0: at, out1: at.after(v), in0: in, in1: in.after(code[m[0]:m[1]])}
		where.edits = append(where.edits, e)
		in, at, last = e.in1, e.out1, m[1]
	}
	b.WriteString(code[last:])
	out := b.String()
	if r.bpm > 0 {
		// the tempo goes where every other part of the program reads it;
		// the last // bpm line is the one that counts
		if !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		out += "// bpm " + strconv.FormatFloat(r.bpm, 'f', -1, 64) + "\n"
	}
	return Result{Code: out, Notes: r.notes, BPM: r.bpm, Amp: r.amp, Map: where}
}

type runner struct {
	vm      *goja.Runtime
	samples []string
	line    int
	notes   []Note
	bpm     float64
	amp     float64
}

func (r *runner) say(warn bool, text string) {
	r.notes = append(r.notes, Note{Line: r.line, Warn: warn, Text: text})
}

// piece runs one ##...# as glicol.org does and gives the text that goes in
// its place.
func (r *runner) piece(p string) string {
	body := strings.ReplaceAll(p, "#", "")
	var src string
	if strings.Contains(body, `\n`) || strings.Contains(body, ";") {
		src = "'use strict'; (()=>{" + body + "\n})()"
	} else {
		src = "'use strict'; (()=>(" + body + "\n))()"
	}
	v, err := r.vm.RunString(src)
	if err != nil {
		if ie, ok := err.(*goja.InterruptedError); ok {
			r.say(true, fmt.Sprintf("JavaScript stopped: %v", ie.Value()))
			// the runtime stays interrupted: nothing after this runs
			return ""
		}
		r.say(true, "JavaScript failed, so it is left out (as on glicol.org): "+firstLine(err.Error()))
		return ""
	}
	if v == nil || goja.IsUndefined(v) {
		return ""
	}
	if out := v.String(); len(out) <= maxValue {
		return out
	}
	r.say(true, fmt.Sprintf("JavaScript gave more than %d KB of code, so it is left out", maxValue>>10))
	return ""
}

func (r *runner) setup() {
	vm := r.vm
	g := vm.GlobalObject()
	g.Set("window", g)
	// glicol.org's random numbers are the browser's; here, too, a fresh set
	// each run
	seed := rand.Uint64()
	src := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	vm.SetRandSource(src.Float64)

	logf := func(warn bool) func(goja.FunctionCall) goja.Value {
		return func(c goja.FunctionCall) goja.Value {
			var parts []string
			for _, a := range c.Arguments {
				parts = append(parts, strings.ReplaceAll(a.String(), "%c", ""))
			}
			r.say(warn, strings.Join(parts, " "))
			return goja.Undefined()
		}
	}
	console := vm.NewObject()
	console.Set("log", logf(false))
	console.Set("info", logf(false))
	console.Set("warn", logf(true))
	console.Set("error", logf(true))
	g.Set("console", console)
	g.Set("log", logf(false))
	g.Set("warn", logf(true))

	g.Set("setBPM", func(c goja.FunctionCall) goja.Value {
		v := c.Argument(0).Export()
		bpm, ok := toFloat(v)
		if !ok {
			r.say(true, "BPM should be a number.")
			return goja.Undefined()
		}
		if bpm < 20 || bpm > 999 {
			r.say(true, fmt.Sprintf("setBPM(%g): the tempo is from 20 to 999", bpm))
			return goja.Undefined()
		}
		r.bpm = bpm
		r.say(false, fmt.Sprintf("BPM set to: %g", bpm))
		return goja.Undefined()
	})
	g.Set("trackAmp", func(c goja.FunctionCall) goja.Value {
		a, ok := toFloat(c.Argument(0).Export())
		switch {
		case !ok:
			r.say(true, "Amplitude should be a number.")
		case a > 1:
			r.say(true, "Amplitude should not exceed 1.0.")
		default:
			r.amp = a
		}
		return goja.Undefined()
	})
	math := g.Get("Math").ToObject(vm)
	g.Set("r", math.Get("random"))
	g.Set("s", r.pickSample)
	g.Set("getRandSample", r.pickSample)
}

// pickSample is glicol.org's s(): s() any sample, s(n) the nth (wrapping),
// s(a, b) one from a to b, s("word") one whose name has it, s("a", "b") one
// whose name has both.
func (r *runner) pickSample(c goja.FunctionCall) goja.Value {
	names := append([]string(nil), r.samples...)
	sort.Strings(names)
	first, second := c.Argument(0).Export(), c.Argument(1).Export()
	f1, n1 := toFloat(first)
	f2, n2 := toFloat(second)
	s1, str1 := first.(string)
	s2, str2 := second.(string)
	rnd := r.vm.Get("Math").ToObject(r.vm).Get("random")
	random := func() float64 {
		fn, _ := goja.AssertFunction(rnd)
		v, _ := fn(goja.Undefined())
		return v.ToFloat()
	}
	filter := func(words ...string) {
		var out []string
		for _, n := range names {
			ok := true
			for _, w := range words {
				ok = ok && strings.Contains(n, w)
			}
			if ok {
				out = append(out, n)
			}
		}
		names = out
	}
	var idx int
	switch {
	case n1 && second == nil:
		idx = jsMod(int(f1), len(names))
	case n1 && n2:
		idx = jsMod(int(jsRound(random()*(f2-f1))+f1), len(names))
	case str1 && second == nil:
		filter(s1)
		idx = int(random() * float64(len(names)))
	case str1 && str2:
		filter(s1, s2)
		idx = int(random() * float64(len(names)))
	default:
		idx = int(random() * float64(len(names)))
	}
	if idx < 0 || idx >= len(names) {
		r.say(true, "s(): no sample matches")
		return goja.Undefined() // String(undefined) on glicol.org: nothing plays
	}
	r.say(false, names[idx])
	return r.vm.ToValue(names[idx])
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

// jsMod is JavaScript's %, whose result has the sign of the left side, as
// glicol.org's index has; a negative index finds no sample there either.
func jsMod(a, n int) int {
	if n == 0 {
		return -1
	}
	return a % n
}

// jsRound is Math.round: .5 goes up.
func jsRound(x float64) float64 {
	f := float64(int64(x))
	if x < 0 && f != x {
		f--
	}
	if x-f >= 0.5 {
		f++
	}
	return f
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
