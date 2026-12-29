package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/internal/paths"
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

// opensEditor reports whether the program started with args is the editor: with
// no command, but a set's file or an option of the editor's at most. A word that
// is neither may be a command added later.
func opensEditor(args []string) bool {
	return len(args) == 0 || strings.HasPrefix(args[0], "-") || chosen.IsSet(args[0]) || strings.ContainsRune(args[0], filepath.Separator)
}

// noLanguage is what a person is told who has no language, and what to
// type to have one. why is what chosen.Why gave, and args are what the program was
// started with: a set among them, of an ending that none of the modules named below
// plays, is said first, with the module that played such sets, where there was one.
func noLanguage(why error, args []string) string {
	var b strings.Builder
	if file := ofNobody(args); file != "" {
		ext := filepath.Ext(file)
		fmt.Fprintf(&b, "%s: no language here has %s sets", filepath.Base(file), ext)
		if name := modules.Had(modulesDir(), ext); name != "" {
			fmt.Fprintf(&b, ": the %s module had them, and was taken away. Add it again from its folder: susynth modules add FOLDER", name)
		} else {
			b.WriteString(". They need the module of their language")
		}
		b.WriteString(". The set is as it was.\n\n")
	}
	add := "add"
	_, err := os.Stat(filepath.Join(modulesDir(), chosen.Name))
	broken := err == nil // it is there, and is no use
	if broken {
		add = "add -replace"
		fmt.Fprintf(&b, "susynth cannot use the %s module you added: %v\nPut a good one in its place:\n\n", chosen.Name, why)
	} else if others := besideMain(); len(others) > 0 {
		fmt.Fprintf(&b, "susynth plays sets in %s. For a %s set, and for this command, it needs the %s module too.\n",
			strings.Join(others, ", "), chosen.Ending, chosen.Name)
	} else {
		b.WriteString("susynth has no language yet, so it cannot play a set. Each live-coding language is a module that you add: one of these, or both.\n")
	}
	for _, k := range modules.KnownModules() {
		if !k.IsLanguage() || (broken || len(besideMain()) > 0) && k.Name != chosen.Name {
			continue
		}
		add := add
		if !broken {
			fmt.Fprintf(&b, "\n%s: %s (%s)\n", k.Title, k.Brings(), k.Size())
			if _, err := os.Stat(filepath.Join(modulesDir(), k.Name)); err == nil { // one from before it had its language
				add = "add -replace"
				b.WriteString("The one you have does not play sets: a later one, put in its place, does.\n")
			}
			b.WriteString("\n")
		}
		b.WriteString(strings.ReplaceAll(k.HowTo("  "), "susynth modules add ", "susynth modules "+add+" "))
	}
	b.WriteString("\nThen start susynth again.\n")
	return b.String()
}

// ofNobody is the set among args, a file that is there, whose ending is of no
// language that susynth knows of ("": none is).
func ofNobody(args []string) string {
	for _, a := range args {
		ext := strings.ToLower(filepath.Ext(a))
		if ext == "" || strings.HasPrefix(a, "-") {
			continue
		}
		if st, err := os.Stat(paths.Expand(a)); err != nil || !st.Mode().IsRegular() {
			continue
		}
		if !slices.ContainsFunc(modules.KnownModules(), func(k modules.Known) bool { return slices.Contains(k.Extensions, ext) }) {
			return a
		}
	}
	return ""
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
