package rubyvm

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// The embedded Ruby is ruby.wasm's library build of CRuby (the one its npm
// packages carry): it has no program to run, only functions to call. It is
// started in three steps, all on one goroutine:
//
//   - _initialize, which WASI runs on instantiation (WithStartFunctions);
//   - ruby-init, given the arguments a ruby command line would have;
//   - rb-eval-string-protect, given a line that evaluates susynth's runtime,
//     which then reads commands on stdin until stdin closes.
//
// That build also carries ruby.wasm's bridge to JavaScript, whose functions
// it imports. susynth never requires "js", so they are never called: each
// stands in as a function that stops Ruby with an error if it ever is. The
// bridge's handles to Ruby values (canonical_abi resources) are the value
// itself, since nothing outside Ruby keeps one.

// The functions the library build exports, named as its bindings name them.
const (
	fnRealloc  = "cabi_realloc"
	fnRubyInit = "ruby-init: func(args: list<string>) -> ()"
	fnEval     = "rb-eval-string-protect: func(str: string) -> tuple<handle<rb-abi-value>, s32>"
)

// bootstrap is what is evaluated: the runtime's source, the last argument
// ruby-init was given, evaluated as the -e script would have been (the
// guard against loops that never sleep knows the runtime's lines by that
// name). An error that ends it is written to stderr as ruby would write it.
const bootstrap = `begin; eval(ARGV.pop, TOPLEVEL_BINDING, "-e", 1); rescue SystemExit; rescue Exception => e; $stderr.write(e.full_message(highlight: false)); end`

// hostStubs instantiates, once in the runtime, the modules the library
// build imports besides WASI.
func hostStubs(ctx context.Context, rt wazero.Runtime, mod wazero.CompiledModule) error {
	builders := map[string]wazero.HostModuleBuilder{}
	for _, f := range mod.ImportedFunctions() {
		module, name, _ := f.Import()
		if module == "wasi_snapshot_preview1" {
			continue
		}
		b, ok := builders[module]
		if !ok {
			b = rt.NewHostModuleBuilder(module)
			builders[module] = b
		}
		var fn api.GoModuleFunc
		switch {
		case module == "canonical_abi":
			// resource_new and resource_get hand the value back as its
			// handle (in place); resource_drop has nothing to drop
			fn = func(context.Context, api.Module, []uint64) {}
		default:
			what := module + "." + name
			fn = func(context.Context, api.Module, []uint64) {
				panic("Ruby called " + what + ", which susynth does not provide")
			}
		}
		b.NewFunctionBuilder().WithGoModuleFunction(fn, f.ParamTypes(), f.ResultTypes()).Export(name)
	}
	for module, b := range builders {
		if _, err := b.Instantiate(ctx); err != nil {
			return fmt.Errorf("Ruby's import %s: %w", module, err)
		}
	}
	return nil
}

// runRuby starts the instantiated library build and runs the runtime in
// it. It returns when the runtime ends: stdin closed, an error, or the
// module closed under it.
func runRuby(ctx context.Context, m api.Module, args []string, program string) error {
	realloc, initFn, eval := m.ExportedFunction(fnRealloc), m.ExportedFunction(fnRubyInit), m.ExportedFunction(fnEval)
	if realloc == nil || initFn == nil || eval == nil {
		return errors.New("this Ruby is not ruby.wasm's library build")
	}
	mem := m.Memory()
	alloc := func(size, align uint32) (uint32, error) {
		r, err := realloc.Call(ctx, 0, 0, uint64(align), uint64(size))
		if err != nil {
			return 0, err
		}
		return uint32(r[0]), nil
	}
	// a string is its bytes, NUL-terminated for the C on the other side
	str := func(s string) (uint32, uint32, error) {
		p, err := alloc(uint32(len(s))+1, 1)
		if err != nil {
			return 0, 0, err
		}
		if !mem.Write(p, append([]byte(s), 0)) {
			return 0, 0, errors.New("Ruby's memory is too small for its arguments")
		}
		return p, uint32(len(s)), nil
	}
	all := append(append([]string{}, args...), program)
	list, err := alloc(uint32(8*len(all)), 4)
	if err != nil {
		return err
	}
	for i, a := range all {
		p, n, err := str(a)
		if err != nil {
			return err
		}
		mem.WriteUint32Le(list+uint32(8*i), p)
		mem.WriteUint32Le(list+uint32(8*i+4), n)
	}
	if _, err := initFn.Call(ctx, uint64(list), uint64(len(all))); err != nil {
		return fmt.Errorf("ruby-init: %w", err)
	}
	giveBackZeros(mem)
	p, n, err := str(bootstrap)
	if err != nil {
		return err
	}
	r, err := eval.Call(ctx, uint64(p), uint64(n))
	if err != nil {
		return err
	}
	// the tuple's second word is Ruby's tag state: 0 when it ended well
	if b, ok := mem.Read(uint32(r[0])+4, 4); ok {
		if state := binary.LittleEndian.Uint32(b); state != 0 {
			return fmt.Errorf("Ruby ended with state %d", state)
		}
	}
	return nil
}

// rubyArgs are the ruby command line's: -e gives ruby-init a script so it
// does not read one from stdin, and what follows it lands in ARGV.
func rubyArgs() []string {
	return []string{"ruby", "--disable-gems", "-W0", "-e", "nil"}
}
