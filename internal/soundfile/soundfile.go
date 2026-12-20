// Package soundfile reads a song's sound file: song.glicol has song.sound.
// The set is the music (notes, chains, sections); the sound file is its
// timbre and mix, as plain lines a person or a script writes:
//
//	# the lead
//	lead plays Surge XT preset lib:presets/Deep Sub.fxp
//	set "Surge XT" "A Filter 1 Cutoff" 0.4
//	drums through Dragonfly Hall Reverb
//	state "Dexed" states/bell.state
//	mix master volume 0.8
//	mix lead level 0.7 filter 3
//	mix hats level 0.5 mute
//	file presets/Deep Sub.fxp 9f2c…        (its fingerprint, to know it by)
//
// A line that is not mix, state or file is a line a set could have as a
// comment (plays, through, set, level, sends, ducks, move…), written
// without the comment mark: the sound file belongs to no language, so a
// set in any language can name one. A line in the set itself wins over
// the sound file's line for the same thing.
//
// lib: names a file in the shared library (Library), where presets and
// plug-in states are kept once for every song that uses them.
package soundfile

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/engine"
	"github.com/susynth/susynth-glicol/internal/paths"
	"github.com/susynth/susynth-glicol/internal/plughost"
)

// Ext ends a sound file's name.
const Ext = ".sound"

// maxBytes is the largest sound file read, and maxLib the largest library
// file loaded or fingerprinted.
const (
	maxBytes = 4 << 20
	maxLib   = 64 << 20
)

// Path is the sound file of the set at setPath: beside it, under its name.
func Path(setPath string) string {
	return strings.TrimSuffix(setPath, filepath.Ext(setPath)) + Ext
}

// Library is the folder presets and plug-in states are kept in, shared by
// every song.
func Library() string { return filepath.Join(paths.DataDir(), "library") }

// Problem is something in a sound file that could not be used.
type Problem struct {
	Line int // from 1; 0 for the file as a whole
	Text string
}

func (p Problem) String() string {
	if p.Line == 0 {
		return p.Text
	}
	return fmt.Sprintf("line %d: %s", p.Line, p.Text)
}

// StateRef is a plug-in's state kept in the library.
type StateRef struct {
	Plug, Name string
	Line       int
}

// File is a sound file, read.
type File struct {
	Path string
	// Lines are the lines a set could have as comments, as written, and
	// LineNos where each is in the file.
	Lines   []string
	LineNos []int
	Master  engine.MixerSet
	Tracks  map[string]engine.TrackMix
	States  []StateRef
	// Prints are the fingerprints the file records of library files.
	Prints   map[string]string
	Problems []Problem
}

// Read reads the sound file at path. One that is not there is
// os.ErrNotExist.
func Read(path string) (*File, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxBytes {
		return nil, fmt.Errorf("%s is not a sound file (a text file of up to %d MB)", path, maxBytes>>20)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sf, err := Parse(f)
	if sf != nil {
		sf.Path = path
	}
	return sf, err
}

// For reads the sound file of the set at setPath; a set with none has nil.
func For(setPath string) (*File, error) {
	if setPath == "" {
		return nil, nil
	}
	sf, err := Read(Path(setPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return sf, err
}

// Parse reads a sound file's text.
func Parse(r io.Reader) (*File, error) {
	sf := &File{Master: engine.MixerSet{}, Tracks: map[string]engine.TrackMix{}, Prints: map[string]string{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "//")) // a line pasted from a set, mark and all
		bad := func(text string) { sf.Problems = append(sf.Problems, Problem{n, text}) }
		verb, rest, _ := strings.Cut(line, " ")
		rest = strings.TrimSpace(rest)
		switch verb {
		case "mix":
			if err := sf.mix(rest); err != nil {
				bad(err.Error())
			}
		case "state":
			m := stateLine.FindStringSubmatch(rest)
			if m == nil {
				bad(`a state line is: state "Plug-in" states/NAME.state`)
			} else if err := safeRel(m[2]); err != nil {
				bad(err.Error())
			} else {
				sf.States = append(sf.States, StateRef{Plug: m[1], Name: m[2], Line: n})
			}
		case "file":
			i := strings.LastIndex(rest, " ")
			if i < 0 || !hexRe.MatchString(rest[i+1:]) {
				bad("a file line is: file NAME-IN-THE-LIBRARY FINGERPRINT")
			} else if err := safeRel(strings.TrimSpace(rest[:i])); err != nil {
				bad(err.Error())
			} else {
				sf.Prints[strings.TrimSpace(rest[:i])] = strings.ToLower(rest[i+1:])
			}
		default:
			if bad := badLib(line); bad != nil {
				sf.Problems = append(sf.Problems, Problem{n, bad.Error()})
				continue
			}
			sf.Lines = append(sf.Lines, line)
			sf.LineNos = append(sf.LineNos, n)
		}
	}
	return sf, sc.Err()
}

var (
	stateLine = regexp.MustCompile(`^"([^"]+)"\s+(\S.*)$`)
	hexRe     = regexp.MustCompile(`^[0-9a-fA-F]{8,64}$`)
	libRe     = regexp.MustCompile(`\blib:(\S.*)$`)
	setLine   = regexp.MustCompile(`^set\s+"([^"]*)"\s+"([^"]*)"`)
	nameRe    = regexp.MustCompile(`^~?[a-z][a-z0-9_]*$`)
)

// verbs are the second words of lines that say something of a chain: one
// in the set for the same chain replaces the sound file's.
var verbs = map[string]bool{"plays": true, "through": true, "level": true, "sends": true, "ducks": true, "vel": true, "len": true}

// mix reads "master volume 0.8 lpf 9000" or "lead level 0.7 mute filter 3".
func (sf *File) mix(rest string) error {
	w := strings.Fields(rest)
	if len(w) < 2 {
		return errors.New("a mix line is: mix master CONTROL VALUE…, or mix CHAIN level VALUE [mute] [filter N]")
	}
	if w[0] == "master" {
		if len(w)%2 != 1 {
			return errors.New("the master's controls each take a value: mix master volume 0.8 lpf 9000")
		}
		for i := 1; i < len(w); i += 2 {
			v, err := strconv.ParseFloat(w[i+1], 64)
			known := false
			for _, c := range engine.MixerControls {
				known = known || c == w[i] && c != "reset"
			}
			if err != nil || !known || v != v {
				return fmt.Errorf("the master has no %s %s (it has volume, drive, hpf, lpf, mono, swap, limiter)", w[i], w[i+1])
			}
			sf.Master[w[i]] = v
		}
		return nil
	}
	if !nameRe.MatchString(w[0]) {
		return fmt.Errorf("%s is not a chain's name", w[0])
	}
	t, had := sf.Tracks[w[0]]
	if !had {
		t.Level = 1
	}
	for i := 1; i < len(w); i++ {
		switch w[i] {
		case "mute":
			t.Mute = true
		case "level", "filter":
			if i+1 >= len(w) {
				return fmt.Errorf("%s takes a value", w[i])
			}
			v, err := strconv.ParseFloat(w[i+1], 64)
			if err != nil || v != v || v < 0 {
				return fmt.Errorf("%s %s is not a value", w[i], w[i+1])
			}
			if w[i] == "level" {
				t.Level = min(v, 1.5)
			} else {
				t.Filter = int(min(v, 1000))
			}
			i++
		default:
			return fmt.Errorf("a chain's mix has level, mute and filter, not %s", w[i])
		}
	}
	sf.Tracks[w[0]] = t
	return nil
}

// safeRel refuses a library name that could reach outside the library.
func safeRel(name string) error {
	clean := filepath.ToSlash(filepath.Clean(name))
	if name == "" || filepath.IsAbs(name) || strings.HasPrefix(name, "~") || clean == ".." || strings.HasPrefix(clean, "../") || strings.ContainsAny(name, "\x00\\") {
		return fmt.Errorf("%q is not a name in the library (a path inside it, such as presets/NAME)", name)
	}
	return nil
}

func badLib(line string) error {
	if m := libRe.FindStringSubmatch(line); m != nil {
		return safeRel(strings.TrimSpace(m[1]))
	}
	return nil
}

// libPath is the file a library name stands for.
func libPath(name string) string { return filepath.Join(Library(), filepath.FromSlash(name)) }

// keys are what a line speaks of: `set "Plug" "Control"`, or a chain and a
// verb for each chain a line names (lead plays, drums through).
func keys(line string) []string {
	if m := setLine.FindStringSubmatch(line); m != nil {
		return []string{"set\x00" + strings.ToLower(m[1]) + "\x00" + strings.ToLower(m[2])}
	}
	w := strings.Fields(line)
	for i, word := range w {
		if i > 0 && verbs[word] {
			out := make([]string, 0, i)
			for _, n := range w[:i] {
				out = append(out, n+"\x00"+word)
			}
			return out
		}
		if !nameRe.MatchString(word) {
			break
		}
	}
	return nil
}

// Merge is code with the sound file's lines added at its end as comments
// (mark is the language's comment mark: // for Glicol), so the code's own
// lines keep their numbers. A line the code already has a comment for (the
// same control set, the same chain's plays, through, level…) is left out:
// the set wins. lib: names become the library's files.
func (sf *File) Merge(code, mark string) string {
	if sf == nil || len(sf.Lines) == 0 {
		return code
	}
	own := map[string]bool{}
	for _, l := range strings.Split(code, "\n") {
		if c, ok := strings.CutPrefix(strings.TrimSpace(l), mark); ok {
			for _, k := range keys(strings.TrimSpace(c)) {
				own[k] = true
			}
		}
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(code, "\n"))
	b.WriteString("\n")
	for _, l := range sf.Lines {
		skip := false
		for _, k := range keys(l) {
			skip = skip || own[k]
		}
		if skip {
			continue
		}
		l = libRe.ReplaceAllStringFunc(l, func(m string) string { return libPath(strings.TrimSpace(m[4:])) })
		b.WriteString(mark + " " + l + "\n")
	}
	return b.String()
}

// Mix is the mix the sound file gives over base (a state file's, or nil):
// its master controls and its chains replace base's of the same name.
func (sf *File) Mix(master engine.MixerSet, tracks map[string]engine.TrackMix) (engine.MixerSet, map[string]engine.TrackMix) {
	if sf == nil || len(sf.Master)+len(sf.Tracks) == 0 {
		return master, tracks
	}
	m, t := engine.MixerSet{}, map[string]engine.TrackMix{}
	for k, v := range master {
		m[k] = v
	}
	for k, v := range tracks {
		t[k] = v
	}
	for k, v := range sf.Master {
		m[k] = v
	}
	for k, v := range sf.Tracks {
		t[k] = v
	}
	return m, t
}

// Saved is the plug-in states the sound file names, read from the library,
// over base (a state file's): by the plug-in's name. A state that is not
// there, or not a state, is a problem and left out.
func (sf *File) Saved(base map[string]plughost.Saved) (map[string]plughost.Saved, []Problem) {
	if sf == nil || len(sf.States) == 0 {
		return base, nil
	}
	out := map[string]plughost.Saved{}
	for k, v := range base {
		out[k] = v
	}
	var probs []Problem
	for _, ref := range sf.States {
		b, err := readLib(ref.Name)
		var s plughost.Saved
		if err == nil {
			err = json.Unmarshal(b, &s)
		}
		if err == nil && (s.ID == "" || len(s.State) == 0) {
			err = errors.New("it holds no plug-in state")
		}
		if err != nil {
			probs = append(probs, Problem{ref.Line, fmt.Sprintf("%s's state %s was not read: %v", ref.Plug, ref.Name, err)})
			continue
		}
		for k := range out { // the name as the state file has it, whatever its case
			if strings.EqualFold(k, ref.Plug) {
				delete(out, k)
			}
		}
		out[ref.Plug] = s
	}
	return out, probs
}

func readLib(name string) ([]byte, error) {
	if err := safeRel(name); err != nil {
		return nil, err
	}
	p := libPath(name)
	st, err := os.Stat(p)
	if err != nil {
		return nil, errors.New("it is not in the library (" + Library() + ")")
	}
	if !st.Mode().IsRegular() || st.Size() > maxLib {
		return nil, errors.New("it is not a file the library can hold")
	}
	return os.ReadFile(p)
}

// Fingerprint is the fingerprint of bytes: the start of their SHA-256.
func Fingerprint(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// Uses are the library files the sound file names (lib: and state lines),
// in order of name.
func (sf *File) Uses() []string {
	if sf == nil {
		return nil
	}
	seen := map[string]bool{}
	for _, l := range sf.Lines {
		if m := libRe.FindStringSubmatch(l); m != nil {
			seen[strings.TrimSpace(m[1])] = true
		}
	}
	for _, s := range sf.States {
		seen[s.Name] = true
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Check is what is wrong with the sound file beyond its own lines: a
// library file it names that is missing, or one whose fingerprint is not
// the one recorded (missing is true when any file is not there: the song
// cannot sound as written).
func (sf *File) Check() (probs []Problem, missing bool) {
	if sf == nil {
		return nil, false
	}
	probs = append(probs, sf.Problems...)
	for _, name := range sf.Uses() {
		b, err := readLib(name)
		if err != nil {
			probs = append(probs, Problem{0, fmt.Sprintf("%s: %v", name, err)})
			missing = true
			continue
		}
		if want, ok := sf.Prints[name]; ok && !strings.HasPrefix(Fingerprint(b), want) && !strings.HasPrefix(want, Fingerprint(b)) {
			probs = append(probs, Problem{0, fmt.Sprintf("%s has changed since the sound file was written (its fingerprint is %s, not %s)", name, Fingerprint(b), want)})
		}
	}
	return probs, missing
}

// Keep puts a file's bytes in the library under name (presets/NAME,
// states/NAME) and returns its fingerprint. One already there with other
// bytes is not replaced: it may be another song's.
func Keep(name string, b []byte) (string, error) {
	if err := safeRel(name); err != nil {
		return "", err
	}
	p := libPath(name)
	if old, err := os.ReadFile(p); err == nil {
		if Fingerprint(old) == Fingerprint(b) {
			return Fingerprint(b), nil
		}
		return "", fmt.Errorf("the library already has another %s: give this one another name", name)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		return "", err
	}
	return Fingerprint(b), nil
}
