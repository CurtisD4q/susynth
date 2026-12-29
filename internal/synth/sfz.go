package synth

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// A built-in player for SFZ instruments: the open text format that maps
// sample files across the keyboard (// keys plays sfz piano).
// It reads the part of SFZ that most free instruments are written in:
// which sample plays for which keys and velocities, its tuning, level and
// pan, round robins and random alternatives, loops, and the amplitude
// envelope's attack and release. Filters, LFOs, pitch envelopes, release
// samples and key switches are not played; a plug-in sampler (sfizz, with
// use_plugin sfz:) plays everything.
//
// Sample files are read the first time they sound, so a large instrument
// loads at once and costs memory only for the notes used.

// sfzRegion is one sample and where on the keyboard it plays.
type sfzRegion struct {
	index            int // its sample's place in the instrument's bank
	lokey, hikey     int
	lovel, hivel     int
	center           int     // pitch_keycenter
	keytrack         float64 // cents a key
	tune             float64 // cents, transpose included
	volume           float64 // dB
	pan              float64 // -1..1
	veltrack         float64 // 0..1: how much velocity sets the level
	offset, end      int64   // frames of the file; end 0: its end
	loop             bool    // loop_continuous or loop_sustain
	oneShot          bool
	loopA, loopB     int64 // frames of the file
	attack, release  float64
	seqLen, seqPos   int
	lorand, hirand   float64
	frames           int64
	hasLoopA, hasEnd bool
}

// SFZ is a loaded instrument.
type SFZ struct {
	Path    string
	bank    string
	regions []sfzRegion
	skipped int // regions it cannot play (release samples, generators)

	mu  sync.Mutex
	seq map[[5]int]int // round-robin counters
	// trim scales every note (0: as the file has it): what brings an
	// instrument recorded far louder than the others to their level
	trim float64
	// rrAll: one round robin for all its notes, not one for each key's
	// regions (a voice's vowels go in turn whatever the note)
	rrAll bool
	// turnOf is each vowel's turn in a voice, from 1 (PlayWord)
	turnOf map[int]int
}

// SetTrim turns the whole instrument up or down by db decibels.
func (z *SFZ) SetTrim(db float64) {
	z.mu.Lock()
	z.trim = math.Pow(10, db/20)
	z.mu.Unlock()
}

// SFZNote is one sample to play for a note: the word of the sample and
// how to play it.
type SFZNote struct {
	Word             string
	Speed, Gain, Pan float64
	Start, Finish    float64 // fractions of the sample
	LoopA, LoopB     float64 // fractions; LoopB 0: no loop
	Attack, Release  float64
	OneShot          bool
}

var sfzReg struct {
	sync.Mutex
	byID   map[int]*SFZ
	loaded map[int]string // id -> path and time it was read from
}

// SFZByID is the instrument loaded under an id, or nil.
func SFZByID(id int) *SFZ {
	sfzReg.Lock()
	defer sfzReg.Unlock()
	return sfzReg.byID[id]
}

// LoadSFZ reads an SFZ file and keeps it under id (the number code refers
// to it by). A file already loaded under that id, and not changed since,
// is kept as it is.
func LoadSFZ(id int, path string) (*SFZ, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	stamp := fmt.Sprintf("%s|%d|%d", path, st.ModTime().UnixNano(), st.Size())
	sfzReg.Lock()
	if z := sfzReg.byID[id]; z != nil && sfzReg.loaded[id] == stamp {
		sfzReg.Unlock()
		return z, nil
	}
	sfzReg.Unlock()
	z, err := readSFZ(path, fmt.Sprintf("@sfz%d", id))
	if err != nil {
		return nil, err
	}
	sfzReg.Lock()
	if sfzReg.byID == nil {
		sfzReg.byID, sfzReg.loaded = map[int]*SFZ{}, map[int]string{}
	}
	sfzReg.byID[id], sfzReg.loaded[id] = z, stamp
	sfzReg.Unlock()
	return z, nil
}

// Regions is how many samples the instrument maps, and how many more it
// has that this player leaves out.
func (z *SFZ) Regions() (playable, skipped int) { return len(z.regions), z.skipped }

var (
	sfzToken   = regexp.MustCompile(`<(\w+)>|([A-Za-z_][A-Za-z0-9_]*)=`)
	sfzDefine  = regexp.MustCompile(`^\s*#define\s+(\$\w+)\s+(\S+)`)
	sfzInclude = regexp.MustCompile(`#include\s+"([^"]+)"`)
)

// What reading one instrument may take: far more than any instrument is,
// so that a file that is not one is an error and not a long wait.
const (
	maxSFZFile  = 16 << 20 // bytes of one file
	maxSFZText  = 16 << 20 // bytes read in all, and bytes of the whole text
	maxSFZFiles = 20000    // files read in, a file read twice counting twice
	maxSFZNames = 4 << 30  // bytes looked through for #define names
	maxSFZDefs  = 10_000   // #define names
)

// maxSFZMerge is how many opcodes may be given to regions, a group's to
// each of its own (a variable so a test can make it small).
var maxSFZMerge = 4 << 20

// maxSFZRegions is how many regions an instrument may have, those that are
// left out among them: the largest there are have some thousands. (A
// variable for the same reason.)
var maxSFZRegions = 100_000

// ErrSFZTooBig is that an instrument is over one of these limits, for
// errors.Is: the words are the error's own.
var ErrSFZTooBig = errors.New("the instrument is too big")

type tooBig struct{ error }

func (tooBig) Is(err error) bool { return err == ErrSFZTooBig }

// MaxSFZSet is how many regions the instruments of one set may have
// together, each counted once, and one that is too big as the most there
// may be in one.
var MaxSFZSet = 4 * maxSFZRegions

// SFZCost is what an instrument that was read counts towards MaxSFZSet:
// z, or err where it could not be.
func SFZCost(z *SFZ, err error) int {
	switch {
	case z != nil:
		return len(z.regions) + z.skipped
	case errors.Is(err, ErrSFZTooBig):
		return maxSFZRegions
	}
	return 0
}

// ForgetSFZ lets the instrument loaded under id go.
func ForgetSFZ(id int) {
	sfzReg.Lock()
	z := sfzReg.byID[id]
	delete(sfzReg.byID, id)
	delete(sfzReg.loaded, id)
	sfzReg.Unlock()
	if z != nil {
		reg.Lock()
		delete(reg.banks, z.bank)
		reg.Unlock()
	}
}

// sfzReader reads an instrument's text: its comments gone, its #define
// names put in place and its #includes read in, in the order they come (a
// name may be given a new value between one #include and the next).
type sfzReader struct {
	root  string
	defs  map[string]string
	names []string // of defs, longest first
	out   strings.Builder

	files, read, looked int
}

// sfzText is the whole text of the instrument in a file.
func sfzText(path string) (string, error) {
	r := &sfzReader{root: filepath.Dir(path), defs: map[string]string{}}
	if err := r.file(path, 0); err != nil {
		return "", err
	}
	return r.out.String(), nil
}

func (r *sfzReader) file(path string, depth int) error {
	base := filepath.Base(path)
	if depth > 8 {
		return tooBig{fmt.Errorf("%s: #include goes too deep", base)}
	}
	if r.files++; r.files > maxSFZFiles {
		return tooBig{fmt.Errorf("%s: the instrument has more than %d #includes", base, maxSFZFiles)}
	}
	b, err := readRegular(path, maxSFZFile)
	if errors.Is(err, errTooBig) {
		return tooBig{fmt.Errorf("%s is too big to be an SFZ file", base)}
	}
	if err != nil {
		return err
	}
	if r.read += len(b); r.read > maxSFZText {
		return tooBig{fmt.Errorf("%s: its text is too long once its #includes are in", base)}
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		if m := sfzDefine.FindStringSubmatch(line); m != nil {
			if _, had := r.defs[m[1]]; !had {
				if len(r.defs) == maxSFZDefs {
					return fmt.Errorf("%s: %w", base, tooBig{errors.New("it has too many #define names")})
				}
				i, _ := slices.BinarySearchFunc(r.names, m[1], longestFirst)
				r.names = slices.Insert(r.names, i, m[1])
			}
			r.defs[m[1]] = m[2]
			continue
		}
		if strings.Contains(line, "$") {
			if line, err = r.named(line); err != nil {
				return fmt.Errorf("%s: %w", base, err)
			}
		}
		if m := sfzInclude.FindStringSubmatch(line); m != nil {
			if err := r.file(filepath.Join(r.root, strings.ReplaceAll(m[1], `\`, "/")), depth+1); err != nil {
				return err
			}
			continue
		}
		if r.out.Len()+len(line) >= maxSFZText {
			return tooBig{fmt.Errorf("%s: its text is too long once its #includes are in", base)}
		}
		r.out.WriteString(line)
		r.out.WriteByte('\n')
	}
	return nil
}

// named is a line with its #define names put in place, the longest names
// first, so $KEY does not eat the start of $KEYS.
func (r *sfzReader) named(line string) (string, error) {
	for _, n := range r.names {
		if r.looked += len(line) + 32; r.looked > maxSFZNames {
			return "", tooBig{errors.New("it has too many #define names")}
		}
		k := strings.Count(line, n)
		if k == 0 {
			continue
		}
		if len(line)+k*(len(r.defs[n])-len(n)) > maxSFZText {
			return "", tooBig{errors.New("a line is too long once its #define names are in")}
		}
		line = strings.ReplaceAll(line, n, r.defs[n])
	}
	return line, nil
}

// longestFirst is the order names are put in place: $key before $k.
func longestFirst(a, b string) int {
	if len(a) != len(b) {
		return len(b) - len(a)
	}
	return strings.Compare(a, b)
}

func readSFZ(path, bank string) (*SFZ, error) {
	root := filepath.Dir(path)
	text, err := sfzText(path)
	if err != nil {
		return nil, err
	}

	z := &SFZ{Path: path, bank: bank, seq: map[[5]int]int{}}
	b := &Bank{Name: bank}
	// the opcodes in force at each level; a region's are all of them merged
	levels := map[string]map[string]string{"control": {}, "global": {}, "master": {}, "group": {}}
	var cur map[string]string
	curName := ""
	swDefault := ""
	files := map[string]int{} // sample path -> its index in the bank (-1: not one)
	merged, regions, tooMany := 0, 0, false
	finish := func() {
		if curName != "region" || cur == nil {
			return
		}
		regions++
		merged += 1 + len(levels["global"]) + len(levels["master"]) + len(levels["group"]) + len(cur)
		if tooMany = regions > maxSFZRegions || merged > maxSFZMerge; tooMany {
			return
		}
		op := map[string]string{}
		for _, l := range []string{"global", "master", "group"} {
			for k, v := range levels[l] {
				op[k] = v
			}
		}
		for k, v := range cur {
			op[k] = v
		}
		r, ok := sfzMakeRegion(op, levels["control"], &swDefault)
		if !ok {
			z.skipped++
			return
		}
		name := strings.ReplaceAll(op["sample"], `\`, "/")
		full := filepath.Join(root, strings.ReplaceAll(levels["control"]["default_path"], `\`, "/"), name)
		idx, seen := files[full]
		if !seen {
			if len(b.Samples) >= maxSampleFiles {
				z.skipped++
				return
			}
			rate, frames, ok := sfzSample(full)
			if !ok {
				files[full] = -1
				z.skipped++
				return
			}
			idx = len(b.Samples)
			files[full] = idx
			b.Samples = append(b.Samples, &Sample{Name: filepath.Base(full), path: full, fileRate: rate, frames: frames})
		}
		if idx < 0 {
			z.skipped++
			return
		}
		r.index, r.frames = idx, b.Samples[idx].frames
		z.regions = append(z.regions, r)
	}
	next := sfzTokens(text)
	for t, after := next(), []int(nil); t != nil && !tooMany; t = after {
		after = next()
		if t[2] >= 0 { // a header
			finish()
			curName = strings.ToLower(text[t[2]:t[3]])
			cur = map[string]string{}
			switch curName {
			case "global":
				levels["global"], levels["master"], levels["group"] = cur, map[string]string{}, map[string]string{}
			case "master":
				levels["master"], levels["group"] = cur, map[string]string{}
			case "group":
				levels["group"] = cur
			case "control":
				levels["control"] = cur
			}
			continue
		}
		if cur == nil {
			continue
		}
		end := len(text)
		if after != nil {
			end = after[0]
		}
		k := strings.ToLower(text[t[4]:t[5]])
		if curName != "control" && !sfzOpcodes[k] {
			if _, _, ok := sfzCC(k); !ok {
				continue // one that this player does not know
			}
		}
		cur[k] = strings.TrimSpace(text[t[1]:end])
	}
	if !tooMany {
		finish()
	}
	if tooMany {
		return nil, tooBig{fmt.Errorf("%s has too many regions to play", filepath.Base(path))}
	}
	if len(z.regions) == 0 {
		if z.skipped > 0 {
			return nil, fmt.Errorf("%s: none of its %d samples could be found or played (they are looked for beside the file)", filepath.Base(path), z.skipped)
		}
		return nil, fmt.Errorf("%s has no <region> in it: is it an SFZ instrument?", filepath.Base(path))
	}
	reg.Lock()
	if reg.banks == nil {
		reg.banks = map[string]*Bank{}
	}
	reg.banks[bank] = b
	reg.Unlock()
	return z, nil
}

// sfzTokens gives the headers and opcodes of a text one after another, as
// sfzToken's places in it, and nil after the last.
func sfzTokens(text string) func() []int {
	at := 0
	return func() []int {
		m := sfzToken.FindStringSubmatchIndex(text[at:])
		if m == nil {
			at = len(text)
			return nil
		}
		for i := range m {
			if m[i] >= 0 {
				m[i] += at
			}
		}
		at = m[1]
		return m
	}
}

// sfzSample reads the header of a region's sample; ok is false for one
// that is not there, or that susynth does not load.
func sfzSample(path string) (rate int, frames int64, ok bool) {
	if !isSoundFile(strings.ToLower(path)) {
		return 0, 0, false
	}
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() || fi.Size() > maxSampleFile {
		return 0, 0, false
	}
	rate, frames, err := audioHeader(path)
	return rate, frames, err == nil
}

// sfzKey reads a key: a number, or a note name (c4 is 60).
func sfzKey(v string, d int) int {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return d
	}
	if n, err := strconv.Atoi(v); err == nil {
		return max(0, min(127, n))
	}
	semis := map[byte]int{'c': 0, 'd': 2, 'e': 4, 'f': 5, 'g': 7, 'a': 9, 'b': 11}
	s, ok := semis[v[0]]
	if !ok {
		return d
	}
	rest := v[1:]
	if strings.HasPrefix(rest, "#") {
		s, rest = s+1, rest[1:]
	} else if strings.HasPrefix(rest, "b") {
		s, rest = s-1, rest[1:]
	}
	oct, err := strconv.Atoi(rest)
	if err != nil {
		return d
	}
	return max(0, min(127, (oct+1)*12+s))
}

func sfzNum(op map[string]string, k string, d float64) float64 {
	if v, ok := op[k]; ok {
		if f, err := strconv.ParseFloat(strings.Fields(v + " x")[0], 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f
		}
	}
	return d
}

// sfzOpcodes are the opcodes sfzMakeRegion looks at, but for sfzCC's. The
// others are not kept.
var sfzOpcodes = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range strings.Fields(`amp_veltrack ampeg_attack ampeg_release amplitude end
		global_volume group_volume hikey hirand hivel key lokey loop_end loop_mode loop_start
		loopend loopmode loopstart lorand lovel master_volume note_offset octave_offset offset
		pan pitch pitch_keycenter pitch_keytrack sample seq_length seq_position sw_default
		sw_last transpose trigger tune volume`) {
		m[k] = true
	}
	return m
}()

// sfzCC reads an opcode that waits for a controller: locc64 (low) or hicc64.
func sfzCC(k string) (low bool, cc int, ok bool) {
	n, low := strings.CutPrefix(k, "locc")
	if !low {
		if n, ok = strings.CutPrefix(k, "hicc"); !ok {
			return false, 0, false
		}
	}
	end := 0
	for end < len(n) && n[end] >= '0' && n[end] <= '9' {
		end++
	}
	cc, err := strconv.Atoi(n[:end])
	return low, cc, err == nil
}

// sfzMakeRegion turns a region's opcodes into what is played; ok is false
// for one this player leaves out.
func sfzMakeRegion(op, control map[string]string, swDefault *string) (sfzRegion, bool) {
	var r sfzRegion
	name := op["sample"]
	if name == "" || strings.HasPrefix(name, "*") { // none, or a built-in oscillator
		return r, false
	}
	if t := strings.ToLower(op["trigger"]); t != "" && t != "attack" { // release samples and the like
		return r, false
	}
	// a region that waits for a controller (a held pedal, say) is left out:
	// every controller is taken to be at rest, or where <control> puts it
	for k, v := range op {
		low, cc, ok := sfzCC(k)
		if !ok {
			continue
		}
		at, _ := strconv.ParseFloat(v, 64)
		if is := sfzNum(control, "set_cc"+strconv.Itoa(cc), 0); low && is < at || !low && is > at {
			return r, false
		}
	}
	// key switches: only the articulation the instrument starts on
	if sw, ok := op["sw_last"]; ok {
		if *swDefault == "" {
			*swDefault = op["sw_default"]
			if *swDefault == "" {
				*swDefault = sw
			}
		}
		if sfzKey(sw, -1) != sfzKey(*swDefault, -2) {
			return r, false
		}
	}
	r.lokey, r.hikey, r.center = sfzKey(op["lokey"], 0), sfzKey(op["hikey"], 127), sfzKey(op["pitch_keycenter"], 60)
	if k, ok := op["key"]; ok {
		n := sfzKey(k, 60)
		r.lokey, r.hikey = n, n
		if _, ok := op["pitch_keycenter"]; !ok {
			r.center = n
		}
	}
	r.lovel, r.hivel = int(sfzNum(op, "lovel", 0)), int(sfzNum(op, "hivel", 127))
	r.keytrack = sfzNum(op, "pitch_keytrack", 100)
	r.tune = sfzNum(op, "tune", sfzNum(op, "pitch", 0)) + 100*sfzNum(op, "transpose", 0) + 1200*sfzNum(op, "note_offset", 0)/12 + 1200*sfzNum(op, "octave_offset", 0)
	r.volume = math.Max(-144, math.Min(24, sfzNum(op, "volume", 0)+sfzNum(op, "group_volume", 0)+sfzNum(op, "master_volume", 0)+sfzNum(op, "global_volume", 0)))
	if a, ok := op["amplitude"]; ok {
		if f, err := strconv.ParseFloat(a, 64); err == nil && f > 0 {
			r.volume += 20 * math.Log10(f/100)
		}
	}
	r.pan = math.Max(-1, math.Min(1, sfzNum(op, "pan", 0)/100))
	r.veltrack = math.Max(0, math.Min(1, sfzNum(op, "amp_veltrack", 100)/100))
	r.offset = int64(math.Max(0, sfzNum(op, "offset", 0)))
	if _, ok := op["end"]; ok {
		r.end, r.hasEnd = int64(sfzNum(op, "end", 0)), true
	}
	mode := strings.ToLower(op["loop_mode"])
	if mode == "" {
		mode = strings.ToLower(op["loopmode"])
	}
	r.oneShot = mode == "one_shot"
	r.loop = mode == "loop_continuous" || mode == "loop_sustain"
	if _, ok := op["loop_start"]; ok {
		r.hasLoopA = true
	}
	r.loopA, r.loopB = int64(sfzNum(op, "loop_start", sfzNum(op, "loopstart", 0))), int64(sfzNum(op, "loop_end", sfzNum(op, "loopend", 0)))
	r.attack = math.Max(0, math.Min(30, sfzNum(op, "ampeg_attack", 0)))
	r.release = math.Max(0, math.Min(30, sfzNum(op, "ampeg_release", 0.03)))
	r.seqLen, r.seqPos = int(sfzNum(op, "seq_length", 1)), int(sfzNum(op, "seq_position", 1))
	r.lorand, r.hirand = sfzNum(op, "lorand", 0), sfzNum(op, "hirand", 1)
	return r, true
}

// Play picks the samples for a note: key is the MIDI note (fractions bend
// it), velocity 0 to 1, and chance a random number from 0 up to 1 for
// instruments that choose between samples by chance.
func (z *SFZ) Play(key, velocity, chance float64) []SFZNote {
	k := int(math.Round(key))
	vel := int(math.Round(math.Max(0, math.Min(1, velocity)) * 127))
	vel = max(1, vel)
	var out []SFZNote
	z.mu.Lock()
	defer z.mu.Unlock()
	turns := map[[5]int]bool{}
	for i := range z.regions {
		r := &z.regions[i]
		if k < r.lokey || k > r.hikey || vel < r.lovel || vel > r.hivel || chance < r.lorand || (chance >= r.hirand && r.hirand < 1) {
			continue
		}
		if r.seqLen > 1 { // round robin: each note takes the next in turn
			id := [5]int{r.lokey, r.hikey, r.lovel, r.hivel, r.seqLen}
			if z.rrAll {
				id = [5]int{0, 0, 0, 0, r.seqLen}
			}
			if (z.seq[id]%r.seqLen)+1 != r.seqPos {
				turns[id] = true
				continue
			}
			turns[id] = true
		}
		v := float64(vel) / 127
		gain := math.Pow(10, r.volume/20) * (1 - r.veltrack + r.veltrack*v*v)
		if z.trim > 0 {
			gain *= z.trim
		}
		semis := (key-float64(r.center))*r.keytrack/100 + r.tune/100
		n := SFZNote{Word: fmt.Sprintf("%s:%d", z.bank, r.index), Speed: math.Pow(2, semis/12), Gain: gain, Pan: r.pan,
			Attack: r.attack, Release: r.release, OneShot: r.oneShot, Finish: 1}
		if f := float64(r.frames); f > 0 {
			n.Start = math.Min(0.999, float64(r.offset)/f)
			if r.hasEnd && r.end > r.offset {
				n.Finish = math.Min(1, float64(r.end+1)/f)
			}
			if r.loop {
				b := float64(r.loopB)
				if r.loopB <= 0 {
					b = f * n.Finish
				}
				if a := float64(r.loopA); b > a+16 {
					n.LoopA, n.LoopB = a/f, math.Min(1, b/f)
				}
			}
		}
		out = append(out, n)
		if len(out) >= 8 { // layers enough for any instrument
			break
		}
	}
	for id := range turns {
		z.seq[id]++
	}
	return out
}

// SampleKnown reports whether there is a sample for a word: one of the
// person's own, or one that was made ready under that word.
func SampleKnown(word string) bool {
	name, idx := split(word)
	return findSample(name, idx) != nil
}

// SampleLoaded reports whether a sample word's sound is in memory (a
// sample that is not read from a file always is).
func SampleLoaded(word string) bool {
	name, idx := split(word)
	s := findSample(name, idx)
	if s == nil {
		return true // nothing to wait for: the voice will say it is unknown
	}
	loaded.Lock()
	defer loaded.Unlock()
	return (s.path == "" && s.gen == nil) || s.Data != nil || s.loadErr != nil
}

var preloading sync.Map // words being read

// PreloadSample reads a sample word's file now, so its next note finds it
// in memory. Asked twice at once, it reads once.
func PreloadSample(word string) {
	if _, busy := preloading.LoadOrStore(word, true); busy {
		return
	}
	defer preloading.Delete(word)
	name, idx := split(word)
	lookupSample(name, idx)
}
