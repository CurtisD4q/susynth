package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/modules"
)

// A susynth has no language of its own: each is a module that is added.
// Until one is, there is no set it can read, so what would open, check or
// play one says what to add and stops. A person who starts the editor is
// told the same: a module is added at the terminal, which is where they
// then are.

// withoutLanguage are the commands that need no language: they look after
// modules, plug-ins, samples and devices, or only print. Any other does
// need one, so that a command added later is not left to fail in the dark.
var withoutLanguage = []string{"modules", "plugins", "stems", "library", "samples", "instruments", "devices", "send", "link", "guide",
	"version", "-version", "--version", "help", "-h", "--help", "-help"}

// needsLanguage reports whether the program started with args is to do
// something with a set. Asking how a command is used is not.
func needsLanguage(args []string) bool {
	if len(args) == 0 {
		return true // the editor
	}
	return !slices.Contains(withoutLanguage, args[0]) &&
		!slices.ContainsFunc(args[1:], func(a string) bool { return a == "-h" || a == "-help" || a == "--help" })
}

// noLanguage is what a person is told who has no language, and what to
// type to have one. why is what chosen.Why gave.
func noLanguage(why error) string {
	var b strings.Builder
	add := "add"
	_, err := os.Stat(filepath.Join(modulesDir(), chosen.Name))
	broken := err == nil // it is there, and is no use
	if broken {
		add = "add -replace"
		fmt.Fprintf(&b, "susynth cannot use the %s module you added: %v\nPut a good one in its place:\n\n", chosen.Name, why)
	} else if others := besideMain(); len(others) > 0 {
		fmt.Fprintf(&b, "susynth can check, render, export, hear and soak sets in %s. For the editor, for a %s set, and to have a set written, it needs the %s module too.\n",
			strings.Join(others, ", "), chosen.Ending, chosen.Name)
	} else {
		b.WriteString("susynth has no language yet, so it cannot play a set. Each live-coding language is a module that you add.\n")
	}
	for _, k := range modules.KnownModules() {
		if k.Kind != modules.KindLanguage || broken && k.Name != chosen.Name {
			continue
		}
		if !broken {
			fmt.Fprintf(&b, "\nFor %s sets:\n\n", strings.Join(k.Extensions, " "))
		}
		fmt.Fprintf(&b, "  git clone %s\n  susynth modules %s %s\n", k.Source, add, path.Base(k.Source))
	}
	b.WriteString("\nThen start susynth again. susynth modules lists what else can be added.\n")
	return b.String()
}

// besideMain are the names of the languages that have been added beside the
// main one.
func besideMain() (names []string) {
	for _, l := range chosen.All() {
		if !l.Main {
			names = append(names, l.Name)
		}
	}
	return names
}
