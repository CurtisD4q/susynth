package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Fault is what is wrong with a settings file that somebody edited, or
// that was cut short.
type Fault struct {
	// Settings are the ones that could not be read, by their names in the
	// file: each is at its default, and all the others are as the file has
	// them. With none, nothing in the file could be read.
	Settings []string
	Line     int // where the first mistake is; 0 where that is not known
	Why      string
}

// All reports whether nothing in the file could be read.
func (f *Fault) All() bool { return len(f.Settings) == 0 }

func (f *Fault) Error() string {
	var where []string
	if f.Line > 0 {
		where = append(where, fmt.Sprintf("line %d", f.Line))
	}
	if !f.All() {
		where = append(where, strings.Join(f.Settings, ", "))
	}
	if len(where) == 0 {
		return f.Why
	}
	return strings.Join(where, ", ") + ": " + f.Why
}

// parse reads the settings in b. A setting whose value is of the wrong
// kind, or is one it cannot have, is left out, and the others are read.
func parse(b []byte) (Config, *Fault) {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")) // some Windows editors begin a file with it
	c, fault := parseKinds(b)
	if fault != nil && fault.All() {
		return c, fault
	}
	d := Default()
	wrong := func(name string) {
		if fault == nil {
			fault = &Fault{Why: notAValue}
		}
		fault.Settings = append(fault.Settings, name)
		if line := keyLine(b, name); line > 0 && (fault.Line == 0 || line < fault.Line) {
			fault.Line = line
		}
	}
	// the engine's own range (engine.MinBPM): the tempo of the last set is
	// saved when susynth closes, and that is no mistake
	if c.BPM < 10 || c.BPM > 999 {
		c.BPM = d.BPM
		wrong("bpm")
	}
	if c.FrameHz != 15 && c.FrameHz != 30 && c.FrameHz != 60 {
		c.FrameHz = d.FrameHz
		wrong("frame_hz")
	}
	if c.ChangeOn != "now" && c.ChangeOn != "bar" {
		if c.ChangeOn != "" { // an older susynth's file may say nothing here
			wrong("change_on")
		}
		c.ChangeOn = d.ChangeOn // Glicol's own way
	}
	return c, fault
}

// keyLine is the line that the setting called name is on, 0 where it is not
// there: its key, and no other place that has the word.
func keyLine(b []byte, name string) (line int) {
	d := json.NewDecoder(bytes.NewReader(b))
	if _, err := d.Token(); err != nil { // the brace
		return 0
	}
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return line
		}
		if s, ok := k.(string); ok && strings.EqualFold(s, name) { // the last one counts
			line = 1 + bytes.Count(b[:d.InputOffset()], []byte("\n"))
		}
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return line
		}
	}
	return line
}

// notAValue is what is wrong with one setting's value.
const notAValue = "not a value it can have"

// parseKinds is parse, but for the values that are of the right kind and
// that the setting cannot have.
func parseKinds(b []byte) (Config, *Fault) {
	c := Default()
	if len(bytes.TrimSpace(b)) == 0 {
		return c, &Fault{Why: "the file is empty"}
	}
	err := json.Unmarshal(b, &c)
	if err == nil {
		return c, nil
	}
	fault := &Fault{Why: err.Error(), Line: lineOf(b, err)}
	var in map[string]json.RawMessage
	if json.Unmarshal(b, &in) != nil {
		return Default(), fault
	}
	fault.Why = notAValue
	for _, name := range slices.Sorted(maps.Keys(in)) {
		one, _ := json.Marshal(map[string]json.RawMessage{name: in[name]})
		if json.Unmarshal(one, &Config{}) != nil {
			fault.Settings = append(fault.Settings, name)
			delete(in, name)
		}
	}
	rest, _ := json.Marshal(in)
	c = Default()
	if json.Unmarshal(rest, &c) != nil {
		return Default(), &Fault{Why: err.Error(), Line: lineOf(b, err)}
	}
	return c, fault
}

// lineOf is the line of b that a mistake in it is on, 0 where err does not
// say.
func lineOf(b []byte, err error) int {
	at := int64(0)
	var syntax *json.SyntaxError
	var kind *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		at = syntax.Offset
	case errors.As(err, &kind):
		at = kind.Offset
	}
	if at <= 0 || at > int64(len(b)) {
		return 0
	}
	return 1 + bytes.Count(b[:at-1], []byte("\n"))
}

// Keep copies the settings file as it is to a name of its own beside it,
// config.json.1, and gives that name. One kept before that differs is left
// as it is, and the next number taken.
func Keep() (string, error) {
	b, err := os.ReadFile(file())
	if err != nil {
		return "", fmt.Errorf("%s could not be read, and is left as it is: %s", filepath.Base(file()), withoutPath(err))
	}
	for n := 1; ; n++ {
		to := fmt.Sprintf("%s.%d", file(), n)
		f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) && n < 1000 {
			if there, err := os.ReadFile(to); err == nil && bytes.Equal(there, b) {
				return filepath.Base(to), nil
			}
			continue
		}
		if err == nil {
			_, err = f.Write(b)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				os.Remove(to)
			}
		}
		if err != nil {
			return "", fmt.Errorf("%s has a mistake in it and could not be kept, so it is left as it is: %w", filepath.Base(file()), err)
		}
		return filepath.Base(to), nil
	}
}

// withoutPath is an error's own words, without the file's path.
func withoutPath(err error) string {
	var p *fs.PathError
	if errors.As(err, &p) {
		return p.Err.Error()
	}
	return err.Error()
}
