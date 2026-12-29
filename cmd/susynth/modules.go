package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/fxhost"
	"github.com/CurtisD4q/susynth/internal/langhost"
	"github.com/CurtisD4q/susynth/internal/modhost"
	"github.com/CurtisD4q/susynth/internal/modsamples"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/wasmcache"
	"github.com/CurtisD4q/susynth/kit/lang"
)

// modulesDir is the modules folder; a test gives its own.
var modulesDir = modules.Dir

// moduleSamples is the samples the added modules bring.
var moduleSamples = modsamples.FromModules(func() string { return modulesDir() })

// moduleEffects is the effects the added modules bring.
var moduleEffects = fxhost.FromModules(func() string { return modulesDir() })

// modulesCmd is susynth modules: the modules a person has added, and
// adding and removing one. A module is a folder with a module.json and the
// files it names; susynth takes one from a folder on this computer and
// fetches none itself.
func modulesCmd(args []string, out, errw io.Writer) int {
	dir := modulesDir()
	switch {
	case len(args) == 0:
		return listModules(dir, out)
	case args[0] == "folder" && len(args) == 1:
		fmt.Fprintln(out, dir)
		return 0
	case args[0] == "add":
		replace, rest := false, args[1:]
		if len(rest) > 0 && rest[0] == "-replace" {
			replace, rest = true, rest[1:]
		}
		if len(rest) != 1 {
			break
		}
		// Ctrl+C stops it with nothing half done, and nothing left behind
		ctx, done := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		m, err := modules.AddContext(ctx, dir, rest[0], replace)
		done()
		switch {
		case errors.Is(err, modules.ErrExists):
			fmt.Fprintf(errw, "susynth: you have a module called %s already: modules add -replace %s puts this one in its place\n", m.Name, rest[0])
			return 1
		case errors.Is(err, context.Canceled):
			fmt.Fprintf(errw, "susynth: stopped: %s is not added%s\n", rest[0], stays(dir, m.Name))
			return 1
		case err != nil:
			fmt.Fprintf(errw, "susynth: %s is not added: %v%s\n", rest[0], err, stays(dir, m.Name))
			return 1
		}
		fmt.Fprintf(out, "added %s %s (%s) to %s\n", m.Name, m.Version, whatOf(m.Manifest), m.Dir)
		if s := m.Said(); s != "" {
			fmt.Fprintln(out, s)
		}
		if m.Runs() {
			fmt.Fprintf(out, "%s holds a program that susynth will run as it is, with your rights on this computer: it is not shut in as a language's reader is. modules remove %s takes it away.\n", m.Name, m.Name)
		}
		fmt.Fprintln(out, doesNow(m.Manifest))
		for _, e := range m.Extensions {
			if !chosen.Asked() && slices.Contains(language.Describe().Extensions, e) {
				fmt.Fprintf(out, "susynth reads %s files itself, and goes on doing so: %s's reader reads one only when asked (modules check %s SET)\n", e, m.Name, m.Name)
			}
		}
		tidyCache() // what was compiled for the module as it was
		if m.IsLanguage() && (m.Name != chosen.Name || chosen.Asked()) {
			compileAdded(m, out)
		}
		return 0
	case args[0] == "check" && (len(args) == 2 || len(args) == 3):
		return checkModule(dir, args[1:], out, errw)
	case args[0] == "remove" && len(args) == 2:
		if err := modules.Remove(dir, args[1]); err != nil {
			fmt.Fprintf(errw, "susynth: %s is not removed: %v\n", args[1], err)
			return 1
		}
		tidyCache()
		fmt.Fprintf(out, "removed %s\n", args[1])
		return 0
	}
	fmt.Fprintln(errw, "usage: susynth modules | modules add [-replace] FOLDER | modules check NAME [SET] | modules remove NAME | modules folder")
	return 2
}

// stays says that the module of that name the person had is still there,
// when one was to take its place and did not; nothing if there is none.
func stays(dir, name string) string {
	for _, f := range modules.Named(dir) {
		if f.Name == name && f.Err == nil {
			return fmt.Sprintf("; the %s %s you have is as it was", f.Name, f.Version)
		}
	}
	return ""
}

// tidyModules mends what adding a module left when it was killed, and says
// so where it put a module back.
func tidyModules(errw io.Writer) {
	for _, name := range modules.Tidy(modulesDir()) {
		fmt.Fprintf(errw, "susynth: replacing %s was stopped part-way: the %s you had is back, and the new one was not added\n", name, name)
	}
}

// whatOf is what a module is of, in a word or two: a language's file
// endings, and the systems a module has a helper program for.
func whatOf(m modules.Manifest) string {
	if !m.HasEffects() {
		return strings.Join(m.Extensions, " ")
	}
	return strings.TrimSpace(strings.Join(m.Extensions, " ") + " " + systems(m))
}

// systems are those a module has a helper program for.
func systems(m modules.Manifest) string {
	var systems []string
	for role := range m.Files {
		if sys, ok := strings.CutPrefix(role, "helper-"); ok {
			systems = append(systems, sys)
		}
	}
	slices.Sort(systems)
	return strings.Join(systems, " ")
}

// doesNow says what the program does with a module from now on: what a
// person has, having added it.
func doesNow(m modules.Manifest) string {
	var has []string
	if m.HasEffects() {
		has = append(has, "sets can go through its effects (modules check "+m.Name+" lists them)")
	}
	if _, ok := m.Files[modsamples.Role]; ok {
		has = append(has, "sets can play its samples")
	}
	switch {
	case m.Kind == modules.KindLanguage && m.Name == chosen.Name && chosen.Asked():
		has = append(has, "susynth reads and plays "+strings.Join(m.Extensions, " ")+" sets with it from now on")
	case m.Kind == modules.KindLanguage:
		has = append(has, "susynth reads "+strings.Join(m.Extensions, " ")+" sets from now on, and plays them if the language gives their notes")
	case m.Kind == modules.KindBoth:
		whose := "with its own voices"
		if m.Voices {
			whose = "with the module's voices"
		}
		has = append(has, "susynth plays "+strings.Join(m.Extensions, " ")+" sets from now on, "+whose)
	}
	return strings.Join(has, "; ")
}

// moduleCache is where a module's reader is kept compiled, so that it
// loads quickly after the first time: with all that susynth compiles, so
// that the language it plays is not compiled twice. A test gives its own.
var moduleCache = paths.CacheDir

// tidyCache deletes what was compiled for files that no module has now.
// What a susynth that is open still plays with stays, and goes when
// another starts, or a module is added or removed.
func tidyCache() {
	wasmcache.LetGo() // this program may have asked the old reader something, and is done with it
	wasmcache.Tidy(moduleCache(), modules.Needs)
}

// checkModule is susynth modules check NAME [SET]: it loads the module's
// reader into its sandbox and says what the reader says of itself, and,
// given a set, what it reads in it. This runs the module's code, shut in:
// it is given no files, no network and nothing of this computer's. A module
// that has a helper program is asked through that, which is not shut in.
func checkModule(dir string, args []string, out, errw io.Writer) int {
	if !modules.GoodName(args[0]) {
		fmt.Fprintf(errw, "susynth: no module called %s\n", args[0])
		return 1
	}
	if _, err := os.Stat(filepath.Join(dir, args[0])); err != nil {
		fmt.Fprintf(errw, "susynth: no module called %s is added (susynth modules lists the ones that are)\n", args[0])
		return 1
	}
	m, err := modules.Read(filepath.Join(dir, args[0]))
	if err == nil && m.Name != args[0] {
		fmt.Fprintf(errw, "susynth: the module in the folder %s calls itself %s, so susynth does not use it: a module's folder has its name\n", args[0], m.Name)
		return 1
	}
	var r *modhost.Reader
	switch {
	case err == nil && m.Kind == modules.KindEffects:
		return checkEffects(m, out, errw)
	case err == nil && m.Kind == modules.KindBoth:
		if len(args) == 1 {
			if code := checkEffects(m, out, errw); code != 0 {
				return code
			}
		}
		h := langhost.Of(m, nil)
		defer h.Close()
		r, err = modhost.OpenBeside(m, h, modhost.Options{CacheDir: moduleCache()})
	default:
		r, err = modhost.Open(context.Background(), modules.Module{Dir: filepath.Join(dir, args[0])}, modhost.Options{CacheDir: moduleCache()})
	}
	if err != nil {
		fmt.Fprintf(errw, "susynth: %s: %v\n", args[0], err)
		return 1
	}
	defer r.Close()
	l := r.Lang()
	d := l.Describe()
	version := d.Version
	if m.Version != "" {
		version = m.Version // one module, one version: a build that is no release's says so
	}
	can := []string{"reads a set"}
	checker, checks := l.(lang.Checker)
	if checks {
		can = append(can, "checks one")
	}
	if _, ok := l.(lang.PartWriter); ok {
		can = append(can, "writes notes as code")
	}
	fmt.Fprintf(out, "%s %s: a language of %s, files %s, comments %s, a part is a %s\n", d.Name, version, d.Kind, strings.Join(d.Extensions, " "), d.CommentMark, d.PartWord)
	fmt.Fprintf(out, "its reader %s; it knows %d words\n", strings.Join(can, ", "), len(d.Words))
	if more := r.Can(); len(more) > 0 {
		fmt.Fprintf(out, "for the editor it also answers: %s\n", strings.Join(more, ", "))
	}
	if len(args) == 1 {
		return 0
	}
	b, err := paths.ReadSet(args[1])
	if err != nil {
		fmt.Fprintf(errw, "susynth: %v\n", err)
		return 1
	}
	code := string(b)
	got := l.Read(code)
	fmt.Fprintf(out, "%s: %s, %s, %s", args[1], howMany(len(got.Parts), "part"), howMany(len(got.Comments), "comment line"), howMany(len(got.Samples), "sample"))
	if got.Tempo > 0 {
		fmt.Fprintf(out, ", tempo %g", got.Tempo)
	}
	fmt.Fprintln(out)
	for _, p := range got.Parts {
		heard := ""
		if !p.Heard {
			heard = "  (not heard)"
		}
		lines := fmt.Sprintf("lines %d to %d", p.First, p.Last)
		if p.First == p.Last {
			lines = fmt.Sprintf("line %d", p.First)
		}
		fmt.Fprintf(out, "  %-20s %s%s\n", p.Name, lines, heard)
	}
	if len(got.Samples) > 0 {
		names := make([]string, 0, 9)
		for i, n := range got.Samples {
			if i == 8 {
				names = append(names, fmt.Sprintf("and %d more", len(got.Samples)-8))
				break
			}
			if r := []rune(n); len(r) > 40 {
				n = string(r[:40]) + "…"
			}
			names = append(names, n)
		}
		fmt.Fprintf(out, "  samples: %s\n", strings.Join(names, ", "))
	}
	ms := got.Mistakes
	if checks {
		ms = append(ms, checker.Mistakes(code)...)
	}
	wrong := 0
	for _, m := range ms {
		kind := "mistake"
		if m.Warning {
			kind = "warning"
		} else {
			wrong++
		}
		fmt.Fprintf(out, "  %s, line %d: %s\n", kind, m.Line, m.Text)
	}
	if wrong > 0 {
		return 1
	}
	if np, err := modhost.Notes(r); err == nil {
		if why := afresh(np, code, d.MinTempo, d.MaxTempo); why != "" {
			fmt.Fprintf(out, "  warning: a later susynth may ask for a set to begin afresh (\"afresh\": true in run), and this one does not begin as it did at first: %s\n", why)
		}
	}
	return 0
}

// afresh plays two seconds of a set, and then has it begin afresh, and says what is not
// as it was the first time ("": nothing). susynth asks for that nowhere yet, so that a maker of a
// language would not find out.
func afresh(np lang.NotePlayer, code string, least, most float64) string {
	const seconds = 2.0
	notes := func(at float64) (got []lang.Event, err error) {
		if _, err := np.Run(lang.Run{Code: code, At: at, Afresh: at > 0, Tempo: max(least, min(most, 120))}); err != nil {
			return nil, err
		}
		for n, upTo := 0, at; upTo < at+seconds && n < 1000; n++ {
			g, err := np.Until(at+seconds, 1000)
			if err != nil {
				return nil, err
			}
			for _, e := range g.Events {
				if e.Kind == lang.EventNote {
					got = append(got, e)
				}
			}
			upTo = g.UpTo
		}
		for i := range got { // from its beginning; and those of one moment in one order
			got[i].At = math.Round((got[i].At-at)*1e6) / 1e6
		}
		slices.SortStableFunc(got, func(a, b lang.Event) int {
			return cmp.Or(cmp.Compare(a.At, b.At), cmp.Compare(a.Part, b.Part), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Pitch, b.Pitch), cmp.Compare(a.Voice, b.Voice))
		})
		return got, nil
	}
	first, err := notes(0)
	if err != nil {
		return err.Error()
	}
	again, err := notes(seconds)
	if err != nil {
		return err.Error()
	}
	if len(first) != len(again) {
		return fmt.Sprintf("%d notes in %g seconds, and %d at first", len(again), seconds, len(first))
	}
	for i, a := range first {
		b := again[i]
		if math.Abs(b.At-a.At) > 2e-6 || a.Part != b.Part || a.Voice != b.Voice || a.Drum != b.Drum || a.Pitch != b.Pitch {
			return fmt.Sprintf("note %d is %s%s %g at %.3f s, and was %s%s %g at %.3f s", i+1, b.Voice, b.Drum, b.Pitch, b.At, a.Voice, a.Drum, a.Pitch, a.At)
		}
	}
	return ""
}

func listModules(dir string, out io.Writer) int {
	found := modules.List(dir)
	if len(found) == 0 {
		fmt.Fprintf(out, "no modules in %s\nmodules add FOLDER adds one: a folder with a module.json and the files it names\n", dir)
		fmt.Fprintln(out, "susynth itself has no language, no effects and no samples: they come from modules. The ones made beside it:")
		for _, k := range modules.KnownModules() {
			fmt.Fprintf(out, "\n  %-8s %s: %s\n           %s\n           %s\n", k.Name, k.Title, k.Brings(), k.Size(), k.Source)
		}
		return 0
	}
	bad := 0
	for _, f := range found {
		if f.Err != nil {
			bad++
			fmt.Fprintf(out, "%-16s not a module susynth can use: %v\n", f.Name, f.Err)
			continue
		}
		fmt.Fprintf(out, "%-16s %-10s %-9s %-16s %s\n", f.Name, f.Version, f.Kind, whatOf(f.Manifest), f.About)
		if s := f.Said(); s != "" {
			fmt.Fprintf(out, "%-16s %s\n", "", s)
		}
	}
	if _, clashes := modules.Languages(dir); len(clashes) > 0 {
		for _, c := range clashes {
			fmt.Fprintln(out, c)
		}
	}
	for _, k := range modules.KnownModules() {
		if !slices.ContainsFunc(found, func(f modules.Found) bool { return f.Name == k.Name }) {
			fmt.Fprintf(out, "\nnot added: %s, for %s. %s\n", k.Name, k.Brings(), k.Line("add"))
		}
	}
	if bad > 0 {
		return 1
	}
	return 0
}

// checkEffects starts an effects module's helper for this computer and
// says which effects it has.
func checkEffects(m modules.Module, out, errw io.Writer) int {
	path, ok := m.Helper(runtime.GOOS, runtime.GOARCH)
	if !ok {
		fmt.Fprintf(errw, "susynth: %s has no effects program for this kind of computer (%s %s); it has: %s\n", m.Name, runtime.GOOS, runtime.GOARCH, systems(m.Manifest))
		return 1
	}
	h, err := fxhost.Open(fxhost.Config{Path: path, Name: "the " + m.Name + " module's effects"})
	if err != nil {
		fmt.Fprintf(errw, "susynth: %v\n", err)
		return 1
	}
	defer h.Close()
	names := h.Names()
	fmt.Fprintf(out, "%s %s: %s\n%s\n", m.Name, m.Version, howMany(len(names), "effect"), strings.Join(names, " "))
	return 0
}

// howMany is a number of things, said as a person would: 1 part, 2 parts.
func howMany(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}
