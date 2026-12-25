// Package modengine is the engine socket: it loads the engine of a
// language that is a module, the file that plays its sets, as
// internal/modhost loads the module's reader.
//
// # The file
//
// A language module names its engine among its files (module.json):
// "engine" plays the version of the language its reader calls its own,
// and "engine-<version>" another version a set can ask for, the version
// written with a - for each character that is not a small letter or a
// digit ("engine-0-13-5"). Each must give its sha256. The file is
// WebAssembly, as it is or gzipped.
//
// # What is checked
//
// The file is read whole, and what was read is held to the sha256 its
// module gives before any of it is run: a file changed since the module
// was added is not loaded. An engine file with no sha256 is not loaded
// at all.
//
// # What an engine is asked
//
// One form of engine is known, form 0: the calls Glicol's engine answers
// (gl_init, gl_update, gl_process and the rest; internal/glicolvm asks
// them). It is run shut in: no files, no network, no arguments, no
// environment, and a clock and random numbers that are the same each run.
//
// # An engine that hangs
//
// The engine is on the audio path, and is not run the way a reader is.
// A reader's calls can be stopped when they take too long
// (wazero's WithCloseOnContextDone); that costs an engine about four
// times its speed, so an engine's calls cannot be stopped. An engine
// that never comes back from a call (a loop with no end in its code)
// holds the thread that asked. Every change is tried first in the trial
// engine, which no one hears: if it hangs there, on new code, what plays
// goes on playing, and no change after it is taken until susynth is
// started again. If it hangs later, while it is heard, it holds the
// thread that renders: susynth is silent and has to be ended by hand. A
// module's engine is trusted to come back, as a plug-in is.
package modengine

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/CurtisD4q/susynth/internal/modules"
)

// MaxFile is the largest engine file that is loaded.
const MaxFile = 64 << 20

// Role is what a module calls the engine file of a version of its
// language: "engine" for own, the version its reader calls its own, or
// for no version, and "engine-<version>" for another.
func Role(version, own string) string {
	if version == "" || version == own {
		return "engine"
	}
	return "engine-" + strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			return c
		}
		return '-'
	}, strings.ToLower(version))
}

// Has reports whether the module names an engine file.
func Has(m modules.Module) bool {
	_, ok := m.Files["engine"]
	return ok && m.Kind == modules.KindLanguage
}

// Load is the engine file of the language module m that role names, as
// it lies in the module's folder now: read whole, and held to the sha256
// the module gives. Its manifest is read again first, so that what is
// loaded is what it says today.
func Load(m modules.Module, role string) ([]byte, error) {
	m, err := modules.AgainManifest(m)
	if err != nil {
		return nil, err
	}
	fail := func(why string, a ...any) ([]byte, error) {
		return nil, fmt.Errorf("the %s module's engine is not loaded: %s", m.Name, fmt.Sprintf(why, a...))
	}
	if m.Kind != modules.KindLanguage {
		return fail("it is not a language")
	}
	file, ok := m.Files[role]
	if !ok {
		return fail("it names no %q file", role)
	}
	if file.SHA256 == "" {
		return fail("its module does not give the sha256 of %s, and an engine is not run unchecked", file.Name)
	}
	path := filepath.Join(m.Dir, file.Name)
	if info, err := os.Lstat(path); err != nil {
		return fail("%v", err)
	} else if !info.Mode().IsRegular() {
		return fail("%s is not a plain file", file.Name)
	} else if info.Size() > MaxFile {
		return fail("%s is larger than %d MB", file.Name, MaxFile>>20)
	}
	f, err := os.Open(path)
	if err != nil {
		return fail("%v", err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxFile+1))
	if err != nil {
		return fail("%v", err)
	}
	if len(b) > MaxFile {
		return fail("%s is larger than %d MB", file.Name, MaxFile>>20)
	}
	// what is run is what was read here, and no other bytes
	if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != file.SHA256 {
		return fail("%s is not the file its module says it is (its sha256 differs)", file.Name)
	}
	return b, nil
}

// Find is the language module called name among those added to dir, if
// it names an engine. One that is there and is not as it was added (a
// file of it changed) is an error that says so.
func Find(dir, name string) (modules.Module, error) {
	for _, f := range modules.Named(dir) {
		if f.Name != name && filepath.Base(f.Dir) != name {
			continue
		}
		if f.Err == nil { // every file of this one, and of no other
			f.Module, f.Err = modules.Read(f.Dir)
		}
		switch {
		case f.Err != nil:
			return f.Module, fmt.Errorf("the %s module cannot be used: %w", name, f.Err)
		case !Has(f.Module):
			return f.Module, fmt.Errorf("the %s module names no engine file", name)
		}
		return f.Module, nil
	}
	return modules.Module{}, errors.New("no " + name + " module has been added (susynth modules add FOLDER)")
}
