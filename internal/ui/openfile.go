package ui

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/CurtisD4q/min-base/values"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// ^O and ^S take a set's name (in the sets folder) or a path to a set's
// file anywhere: /home/me/songs/groove.glicol, ~/songs/groove, ./groove.
// Tab completes either.

// looksLikePath says whether what was typed is a path, not a set's name.
func looksLikePath(s string) bool {
	return strings.ContainsRune(s, '/') || strings.ContainsRune(s, filepath.Separator) ||
		strings.HasPrefix(s, "~") || filepath.IsAbs(s) || s == "." || s == ".."
}

// typedPath is the file a typed path names: ~ and $VARS expanded, made
// absolute, and ending added when the name has none (for ^O, only when the
// file as typed does not exist).
func typedPath(s string, forOpen bool, ending string) (string, error) {
	p, err := filepath.Abs(paths.Expand(s))
	if err != nil {
		return "", err
	}
	if filepath.Ext(p) == "" {
		if _, err := os.Stat(p); !forOpen || err != nil {
			p += ending
		}
	}
	return p, nil
}

// setTarget is the file a name or path typed at ^O or ^S stands for:
// one with ending, where what was typed has none.
func setTarget(s string, forOpen bool, ending string) (string, error) {
	if looksLikePath(s) {
		return typedPath(s, forOpen, ending)
	}
	if forOpen {
		return setThere(s)
	}
	return setPath(s, ending)
}

// readSetFile reads a set from anywhere, refusing what cannot be one: a
// folder, a device, a file too big to be a set, or one that is not text. The text
// is as every command reads it (paths.SetText).
func readSetFile(p string) (string, error) {
	st, err := os.Stat(p)
	switch {
	case err != nil:
		return "", err
	case st.IsDir():
		return "", fmt.Errorf("%s is a folder: name a %s file in it (Tab lists them)", shortPath(p), strings.Join(chosen.Endings(), " or "))
	case !st.Mode().IsRegular():
		return "", fmt.Errorf("%s is not a file", shortPath(p))
	case st.Size() > paths.MaxSet:
		return "", fmt.Errorf("%s is %d MB: too big to be a set", shortPath(p), st.Size()>>20)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "", fmt.Errorf("%s is not a text file", shortPath(p))
	}
	return paths.SetText(string(b)), nil
}

// shortPath writes a path with ~ for the home folder.
func shortPath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if p == home {
			return "~"
		}
		if r, ok := strings.CutPrefix(p, home+string(filepath.Separator)); ok {
			return "~/" + filepath.ToSlash(r)
		}
	}
	return p
}

// inSetsFolder says whether a set's file is one of the saved sets.
func inSetsFolder(p string) bool {
	return p != "" && values.Within(paths.SetsDir(), p)
}

// complete finishes what was typed at ^O or ^S as far as it can: a path
// to the folders and the sets that start so, or a saved set's name.
// It gives the new text and, when more than one fits, what fits (for a
// path, folders end in /).
func complete(typed string) (string, []string) {
	if !looksLikePath(typed) {
		var names []string
		for _, file := range chosen.SetsIn(paths.SetsDir()) {
			if n := chosen.SetName(file); strings.HasPrefix(n, typed) {
				names = append(names, n)
			}
		}
		return extend(typed, "", names, nil)
	}
	// what was typed up to its last /, kept as typed (~ stays ~), and the
	// part after it, which the entries must start with
	cut := strings.LastIndexAny(typed, "/"+string(filepath.Separator)) + 1
	dirTyped, base := typed[:cut], typed[cut:]
	dir := dirTyped
	if dir == "" {
		dir = "."
	}
	if typed == "~" {
		dirTyped, base, dir = "~/", "", "~"
	}
	ents, err := os.ReadDir(paths.Expand(dir))
	if err != nil {
		return typed, nil
	}
	var names []string
	isDir := map[string]bool{}
	for _, e := range ents {
		n := e.Name()
		if !strings.HasPrefix(n, base) || (strings.HasPrefix(n, ".") && !strings.HasPrefix(base, ".")) {
			continue
		}
		d := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			if st, err := os.Stat(filepath.Join(paths.Expand(dir), n)); err == nil {
				d = st.IsDir()
			}
		}
		if d || chosen.IsSet(n) {
			names = append(names, n)
			isDir[n] = d
		}
	}
	return extend(typed, dirTyped, names, isDir)
}

// extend is typed made as long as every name in names agrees, with prefix
// before it; one folder gets its / so Tab can carry on into it.
func extend(typed, prefix string, names []string, isDir map[string]bool) (string, []string) {
	if len(names) == 0 {
		return typed, nil
	}
	sort.Strings(names)
	common := names[0]
	for _, n := range names[1:] {
		for !strings.HasPrefix(n, common) { // a letter at a time, never half of one
			_, size := utf8.DecodeLastRuneInString(common)
			common = common[:len(common)-size]
		}
	}
	out := prefix + common
	if len(names) == 1 {
		if isDir[names[0]] {
			out += "/"
		}
		return out, nil
	}
	shown := make([]string, len(names))
	for i, n := range names {
		shown[i] = n
		if isDir[n] {
			shown[i] += "/"
		}
	}
	if len(out) < len(typed) {
		out = typed
	}
	return out, shown
}

// tabInPrompt completes the ^O or ^S question's answer, and says what fits
// when more than one does.
func (a *App) tabInPrompt() {
	p := a.prompt
	text, fits := complete(string(p.buf))
	p.buf = []rune(text)
	switch {
	case len(fits) > 12:
		a.say(fmt.Sprintf("%d fit: %s …", len(fits), strings.Join(fits[:12], "  ")), false)
	case len(fits) > 0:
		a.say(strings.Join(fits, "  "), false)
	}
}
