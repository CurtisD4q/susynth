package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/susynth/susynth/internal/modules"
)

// modulesDir is the modules folder; a test gives its own.
var modulesDir = modules.Dir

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
		m, err := modules.Add(dir, rest[0], replace)
		switch {
		case errors.Is(err, modules.ErrExists):
			fmt.Fprintf(errw, "susynth: you have a module called %s already: modules add -replace %s puts this one in its place\n", m.Name, rest[0])
			return 1
		case err != nil:
			fmt.Fprintf(errw, "susynth: %s is not added: %v\n", rest[0], err)
			return 1
		}
		fmt.Fprintf(out, "added %s %s (%s) to %s\n", m.Name, m.Version, strings.Join(m.Extensions, " "), m.Dir)
		fmt.Fprintln(out, notRunYet)
		return 0
	case args[0] == "remove" && len(args) == 2:
		if err := modules.Remove(dir, args[1]); err != nil {
			fmt.Fprintf(errw, "susynth: %s is not removed: %v\n", args[1], err)
			return 1
		}
		fmt.Fprintf(out, "removed %s\n", args[1])
		return 0
	}
	fmt.Fprintln(errw, "usage: susynth modules | modules add [-replace] FOLDER | modules remove NAME | modules folder")
	return 2
}

// notRunYet says where the program is: modules are kept, and none is
// played with until the program can run one.
const notRunYet = "this susynth keeps and checks modules; it does not play a set with one yet"

func listModules(dir string, out io.Writer) int {
	found := modules.List(dir)
	if len(found) == 0 {
		fmt.Fprintf(out, "no modules in %s\nmodules add FOLDER adds one: a folder with a module.json and the files it names\n", dir)
		return 0
	}
	bad := 0
	for _, f := range found {
		if f.Err != nil {
			bad++
			fmt.Fprintf(out, "%-16s not a module susynth can use: %v\n", f.Name, f.Err)
			continue
		}
		fmt.Fprintf(out, "%-16s %-10s %-9s %-16s %s\n", f.Name, f.Version, f.Kind, strings.Join(f.Extensions, " "), f.About)
	}
	if _, clashes := modules.Languages(dir); len(clashes) > 0 {
		for _, c := range clashes {
			fmt.Fprintln(out, c)
		}
	}
	fmt.Fprintln(out, notRunYet)
	if bad > 0 {
		return 1
	}
	return 0
}
