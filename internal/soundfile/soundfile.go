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
//
// # What another language would have to provide
//
// Glicol is the one language today. All this package is given of it is
// its comment mark (glicol.CommentMark, to Merge); seam_test.go merges
// a made-up set under #, -- and ;; as well. A module for another
// language would have to bring three things:
//
//   - Its comment mark, given to Merge wherever glicol.CommentMark is
//     now: ui.App.withSound, and check and render in cmd/susynth.
//     It must start a comment that runs to the line's end. Parse still
//     knows two marks itself: # is the sound file's own comment, and a
//     pasted line's // is taken off. A line pasted under another mark
//     is kept with it and does nothing; a language whose mark is #
//     cannot paste its comment lines in at all.
//   - Its chain names. nameRe is Glicol's (a lower-case letter, then
//     lower-case letters, digits and _, with ~ before a hidden chain):
//     keys knows a chain by it, so a set's line wins only for such a
//     name, and a mix line takes no other.
//   - Its notes. The lines about the music (chords, follows, arp,
//     pattern…) are read and worked out by package score, for any
//     language: what it needs of one is a chain's notes as a score.Part,
//     and a Part written as code. internal/glicol/scored.go is both for
//     Glicol. The other comments (plays, through, set, sends, move…) are
//     read by internal/glicol, under whatever mark it is given
//     (readComments).
//
// Outside this package the lines a set holds are still Glicol's:
// glicol.PlugSetLine writes // itself, and the editor finds a set's own
// set lines with glicol.PlugSets before a control is kept here.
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
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/CurtisD4q/min-base/safefile"
	"github.com/CurtisD4q/susynth/internal/chosen"
	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/plughost"
)

// Ext ends a sound file's name.
const Ext = ".sound"

// maxBytes is the largest sound file read, and maxLib the largest library
// file loaded or fingerprinted.
const (
	maxBytes = 4 << 20
	maxLib   = 64 << 20
)

// Path is the sound file of the set at setPath: beside it, under its name,
// or the one it had (chosen.Beside).
func Path(setPath string) string {
	return chosen.Beside(setPath, Ext)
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
	// Takes are the takes it logs (midi.go).
	Takes []Take
	// Tags are what a midi line says after a #, by line ("" for none):
	// where its control is on a controller (midi.go).
	Tags   []string
	Master engine.MixerSet
	Tracks map[string]engine.TrackMix
	States []StateRef
	// Presets are the presets it gives plug-ins, by the plug-in's name
	// lowered: a name the plug-in lists, or lib: and a library file.
	Presets map[string]string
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
	sf := &File{Master: engine.MixerSet{}, Tracks: map[string]engine.TrackMix{}, Prints: map[string]string{}, Presets: map[string]string{}}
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
		if verb == "take" && len(keys(line)) > 0 {
			verb = "" // a chain called take: take plays…, take through…
		}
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
		case "preset":
			m := stateLine.FindStringSubmatch(rest)
			if m == nil {
				bad(`a preset line is: preset "Plug-in" NAME, or preset "Plug-in" lib:presets/FILE`)
			} else if err := badLib(m[2]); err != nil {
				bad(err.Error())
			} else {
				sf.Presets[strings.ToLower(m[1])] = strings.TrimSpace(m[2])
			}
		case "take":
			if t, ok := takeOf(line); ok {
				t.Line = n
				sf.Takes = append(sf.Takes, t)
			} else {
				bad("a take line is: take CHAIN NUMBER · N notes over N bars · WHAT PLAYED IT · YYYY-MM-DD HH:MM, and · in use for the one the chain plays")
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
			line, tag := cutTag(line)
			sf.Lines = append(sf.Lines, line)
			sf.LineNos = append(sf.LineNos, n)
			sf.Tags = append(sf.Tags, tag)
		}
	}
	return sf, sc.Err()
}

var (
	stateLine = regexp.MustCompile(`^"([^"]+)"\s+(\S.*)$`)
	hexRe     = regexp.MustCompile(`^[0-9a-fA-F]{8,64}$`)
	libRe     = regexp.MustCompile(`\blib:(\S.*)$`)
	playsLine = regexp.MustCompile(`^(.*\bplays\s+)(.+?)\s*$`)
	setLine   = regexp.MustCompile(`^(set|lfo)\s+"([^"]*)"\s+"([^"]*)"`)
	nameRe    = regexp.MustCompile(`^~?[a-z][a-z0-9_]*$`)
)

// verbs are the second words of lines that say something of a chain: one
// in the set for the same chain replaces the sound file's.
var verbs = map[string]bool{"plays": true, "through": true, "level": true, "sends": true, "ducks": true, "vel": true, "len": true, "gain": true}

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

// keys are what a line speaks of: `set "Plug" "Control"` (and `lfo "Plug"
// "Control"`, apart from it: a control can be set and moved), or a chain
// and a verb for each chain a line names (lead plays, drums through).
func keys(line string) []string {
	if m := setLine.FindStringSubmatch(line); m != nil {
		return []string{m[1] + "\x00" + strings.ToLower(m[2]) + "\x00" + strings.ToLower(m[3])}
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
	out, _ := sf.merge(code, mark)
	return out
}

// merged are the sound file's line numbers of the lines Merge adds to
// code, in the order it adds them.
func (sf *File) merged(code, mark string) []int {
	_, nos := sf.merge(code, mark)
	return nos
}

func (sf *File) merge(code, mark string) (string, []int) {
	own := map[string]bool{}
	for _, l := range strings.Split(code, "\n") {
		if c, ok := strings.CutPrefix(strings.TrimSpace(l), mark); ok {
			for _, k := range keys(strings.TrimSpace(c)) {
				own[k] = true
			}
		}
	}
	if sf == nil || len(sf.Lines)+len(sf.Presets) == 0 {
		return code, nil
	}
	hidden := sf.hides(code, mark) // midi lines for what is said already (midi.go)
	var nos []int
	// a preset the file gives a plug-in goes on the line that plays it,
	// the set's or the file's, unless that line names one itself
	preset := func(line string) string {
		m := playsLine.FindStringSubmatch(line)
		if m == nil || strings.Contains(m[2], " preset ") || strings.HasPrefix(m[2], "sfz ") {
			return line
		}
		name := strings.ToLower(strings.TrimSpace(m[2]))
		ref, ok := sf.Presets[name]
		if !ok {
			ref, ok = sf.Presets[strings.ToLower(plughost.BaseName(name))]
		}
		if !ok {
			return line
		}
		if lib, is := strings.CutPrefix(ref, "lib:"); is {
			ref = libPath(strings.TrimSpace(lib))
		}
		return strings.TrimRight(line, " \t") + " preset " + ref
	}
	if len(sf.Presets) > 0 {
		lines := strings.Split(code, "\n")
		for i, l := range lines {
			if c, ok := strings.CutPrefix(strings.TrimSpace(l), mark); ok && strings.Contains(c, " plays ") {
				lines[i] = preset(l)
			}
		}
		code = strings.Join(lines, "\n")
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(code, "\n"))
	b.WriteString("\n")
	for i, l := range sf.Lines {
		l = preset(l)
		skip := hidden[i]
		for _, k := range keys(l) {
			skip = skip || own[k]
		}
		if skip {
			continue
		}
		l = libRe.ReplaceAllStringFunc(l, func(m string) string { return libPath(strings.TrimSpace(m[4:])) })
		b.WriteString(mark + " " + l + "\n")
		nos = append(nos, sf.LineNos[i])
	}
	return b.String(), nos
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
	for _, ref := range sf.Presets {
		if lib, ok := strings.CutPrefix(ref, "lib:"); ok {
			seen[strings.TrimSpace(lib)] = true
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
	if err := safefile.Write(p, b, 0o644); err != nil {
		return "", err
	}
	return Fingerprint(b), nil
}

// KeepBeside is Keep, but for a file whose name the library has for another:
// that is kept under OtherName. It gives the name it has too.
func KeepBeside(name string, b []byte) (as, print string, err error) {
	if err := safeRel(name); err != nil {
		return "", "", err
	}
	if old, err := os.ReadFile(libPath(name)); err == nil && Fingerprint(old) != Fingerprint(b) {
		name = OtherName(name, b)
	}
	print, err = Keep(name, b)
	return name, print, err
}

// OtherName is what a library file called name with these bytes is called
// when the library has another of that name: its name with the first of its
// fingerprint, before its ending. The same bytes always get the same one.
func OtherName(name string, b []byte) string {
	dir, base := path.Split(name)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if most := 80 - len(ext) - 7; len(stem) > most && most > 0 { // as LibName, and a pack, has them
		for most > 0 && !utf8.RuneStart(stem[most]) { // not in the middle of a letter
			most--
		}
		stem = strings.TrimRight(stem[:most], " .")
	}
	return dir + stem + "-" + Fingerprint(b)[:6] + ext
}

// Rename is a sound file's text with library files called by other names
// (names has the new by the old). Its other lines stay as they are.
func Rename(text string, names map[string]string) string {
	if len(names) == 0 {
		return text
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		bare := strings.TrimSpace(l)
		if strings.HasPrefix(bare, "#") {
			continue
		}
		verb, rest, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(bare, "//")), " ")
		rest = strings.TrimSpace(rest)
		name := ""
		switch m := libRe.FindStringSubmatch(bare); {
		case verb == "state":
			if m := stateLine.FindStringSubmatch(rest); m != nil {
				name = m[2]
			}
		case verb == "file":
			if j := strings.LastIndex(rest, " "); j > 0 {
				name = strings.TrimSpace(rest[:j])
			}
		case m != nil:
			name = strings.TrimSpace(m[1])
		}
		if to, ok := names[name]; ok && name != "" {
			// the last on the line: nothing comes after it but its print
			j := strings.LastIndex(l, name)
			lines[i] = l[:j] + to + l[j+len(name):]
		}
	}
	return strings.Join(lines, "\n")
}

// Carried are the library files the sound file names that are there, by
// name: what a pack of the song carries.
func (sf *File) Carried() map[string][]byte {
	out := map[string][]byte{}
	for _, name := range sf.Uses() {
		if b, err := readLib(name); err == nil {
			out[name] = b
		}
	}
	return out
}

// ---- writing ------------------------------------------------------------

// put replaces the last line of a sound file's text that is of the same
// thing as line (is says which), or adds line at the end. Its other lines
// and its comments stay as they are.
func put(text, line string, is func(l string) bool) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	for i := len(lines) - 1; i >= 0; i-- {
		if is(strings.TrimSpace(lines[i])) {
			lines[i] = line
			return strings.Join(lines, "\n") + "\n"
		}
	}
	return strings.Join(append(lines, line), "\n") + "\n"
}

// quoted says whether l is verb "name" …, whatever the name's case.
func quoted(l, verb, name string) bool {
	rest, ok := strings.CutPrefix(l, verb+" ")
	if !ok {
		return false
	}
	m := stateLine.FindStringSubmatch(strings.TrimSpace(rest))
	return m != nil && strings.EqualFold(m[1], name)
}

// PutSet is text with plug's control set to v.
func PutSet(text, plug, control string, v float64) string {
	line := fmt.Sprintf("set %q %q %s", plug, control, strconv.FormatFloat(v, 'g', 5, 64))
	key := keys(line)[0]
	return put(text, line, func(l string) bool { k := keys(l); return len(k) == 1 && k[0] == key })
}

// PutPreset is text with plug given a preset: a name, or lib: and a file.
func PutPreset(text, plug, ref string) string {
	return put(text, fmt.Sprintf("preset %q %s", plug, ref), func(l string) bool { return quoted(l, "preset", plug) })
}

// PutFile is text with the fingerprint of a library file recorded.
func PutFile(text, name, print string) string {
	return put(text, "file "+name+" "+print, func(l string) bool {
		rest, ok := strings.CutPrefix(l, "file ")
		return ok && strings.HasPrefix(rest, name+" ")
	})
}

// PutMix is text with its mix lines replaced by this mix.
func PutMix(text string, master engine.MixerSet, tracks map[string]engine.TrackMix) string {
	var keep []string
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if t := strings.TrimSpace(l); t != "mix" && !strings.HasPrefix(t, "mix ") && (l != "" || len(keep) > 0) {
			keep = append(keep, l)
		}
	}
	out := strings.Join(keep, "\n")
	if out != "" {
		out += "\n"
	}
	return out + MixLines(master, tracks)
}

// MixLines are a mix as a sound file's lines: the master's controls that
// are not as the mixer starts, and each chain.
func MixLines(master engine.MixerSet, tracks map[string]engine.TrackMix) string {
	var b strings.Builder
	num := func(v float64) string { return strconv.FormatFloat(v, 'g', 6, 64) }
	def := engine.DefaultMixer.Controls()
	var ms []string
	for _, c := range engine.MixerControls {
		if v, ok := master[c]; ok && c != "reset" && num(v) != num(def[c]) {
			ms = append(ms, c+" "+num(v))
		}
	}
	if len(ms) > 0 {
		b.WriteString("mix master " + strings.Join(ms, " ") + "\n")
	}
	names := make([]string, 0, len(tracks))
	for n := range tracks {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		t := tracks[n]
		l := "mix " + n + " level " + num(t.Level)
		if t.Mute {
			l += " mute"
		}
		if t.Filter != 0 {
			l += " filter " + strconv.Itoa(t.Filter)
		}
		b.WriteString(l + "\n")
	}
	return b.String()
}

// LibName is a file's name as the library and a pack take it: its letters,
// digits and . _ # ( ) + - and spaces, anything else a dash.
func LibName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', strings.ContainsRune(" ._#()+-", r):
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(strings.ReplaceAll(b.String(), "..", "-"), " .-")
	if len(out) > 80 {
		out = strings.Trim(out[len(out)-80:], " .-") // its ending says what it is
	}
	if out == "" {
		return "file"
	}
	return out
}

// PutLFO is text with the lfo line for plug's control replaced by line
// (an lfo line without its comment mark), or taken out when line is "".
func PutLFO(text, plug, control, line string) string {
	key := "lfo\x00" + strings.ToLower(plug) + "\x00" + strings.ToLower(control)
	is := func(l string) bool { k := keys(l); return len(k) == 1 && k[0] == key }
	if line != "" {
		return put(text, line, is)
	}
	var keep []string
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if !is(strings.TrimSpace(l)) {
			keep = append(keep, l)
		}
	}
	if len(keep) == 0 || len(keep) == 1 && keep[0] == "" {
		return ""
	}
	return strings.Join(keep, "\n") + "\n"
}

// PutState is text with plug given a state kept in the library.
func PutState(text, plug, lib string) string {
	return put(text, fmt.Sprintf("state %q %s", plug, lib), func(l string) bool { return quoted(l, "state", plug) })
}

// ---- the library's unused files -----------------------------------------

// unusedDir is the folder of the library that files no sound file names
// are moved into: never read, and the person's to empty.
const unusedDir = ".unused"

// LibraryFiles are the files in the library, by name, the moved-out ones
// left out.
func LibraryFiles() ([]string, error) {
	root := Library()
	var out []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if p == root && errors.Is(err, os.ErrNotExist) {
				return filepath.SkipAll
			}
			return err
		}
		if d.IsDir() && d.Name() == unusedDir {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// SoundFiles are the sound files in the folders given and those inside
// them.
func SoundFiles(folders ...string) []string {
	seen := map[string]bool{}
	var out []string
	for _, dir := range folders {
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() && strings.HasSuffix(p, Ext) && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
			return nil
		})
	}
	sort.Strings(out)
	return out
}

// Unused are the library files that none of the sound files names. A
// sound file that cannot be read is an error: what it names is not known,
// so nothing may be taken for unused.
func Unused(soundFiles []string) ([]string, error) {
	named := map[string]bool{}
	for _, p := range soundFiles {
		sf, err := Read(p)
		if err != nil {
			return nil, fmt.Errorf("%s was not read, so what it names is not known: %w", p, err)
		}
		for _, n := range sf.Uses() {
			named[n] = true
		}
		for n := range sf.Prints {
			named[n] = true
		}
	}
	all, err := LibraryFiles()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range all {
		if !named[n] {
			out = append(out, n)
		}
	}
	return out, nil
}

// SetAside moves library files out of the way, into the library's
// .unused folder under day (such as 2026-12-20), keeping their names:
// nothing is deleted, and one can be moved back by hand. It returns
// where they went.
func SetAside(names []string, day string) (string, error) {
	dest := filepath.Join(Library(), unusedDir, day)
	for _, n := range names {
		if err := safeRel(n); err != nil {
			return dest, err
		}
		to := filepath.Join(dest, filepath.FromSlash(n))
		if _, err := os.Stat(to); err == nil {
			return dest, fmt.Errorf("%s is set aside already today", n)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return dest, err
		}
		if err := os.Rename(libPath(n), to); err != nil {
			return dest, err
		}
	}
	return dest, nil
}
