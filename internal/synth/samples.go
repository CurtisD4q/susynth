package synth

import (
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Sample is a decoded WAV file. Mono files (and stereo files whose two
// channels are the same) have Right nil; stereo files keep both channels.
// Files with more than two channels are mixed to mono.
//
// Loaded samples are resampled to PlayRate, so at normal speed they play
// sample for sample with no interpolation.
type Sample struct {
	Name  string
	Rate  int
	Data  []float32 // the left channel, or the only one
	Right []float32 // the right channel of a stereo sample, else nil

	// oct[k] is the sample band-limited and halved k+1 times, for playing
	// it fast without aliasing (see octaveFor).
	oct []octave

	// A sample from the samples folder is only read when it is first
	// played: until then path is set, Data is nil and frames/fileRate
	// come from the file's header.
	path     string
	size     int64 // of the file, as its header was read,
	mod      int64 // and when it was last changed
	frames   int64
	mono     bool // its file says that it has one side
	fileRate int
	loadErr  error
	used     int64 // when it was last loaded or played, for freeing memory

	// gen makes a sample that is not read from a file (a voice's sung
	// note) the first time it is played, as a file's is read; let go
	// when memory is short, it is made again
	gen func() *Sample
}

// Seconds is the sample's length at normal speed.
func (s *Sample) Seconds() float64 {
	if s.Data != nil && s.Rate > 0 {
		return float64(len(s.Data)) / float64(s.Rate)
	}
	if s.fileRate > 0 {
		return float64(s.frames) / float64(s.fileRate)
	}
	return 0
}

type octave struct {
	rate int
	l, r []float32
}

// Stereo reports whether the sample has a separate right channel.
func (s *Sample) Stereo() bool { return s.Right != nil }

// PlayRate is the rate loaded samples are converted to: the engine's.
const PlayRate = 48000

// octaves is how many half-rate copies a loaded sample keeps: enough for
// speed up to about 2^octaves * 1.2 (~9.6x) without aliasing.
const octaves = 3

// floats is how many float32 values s holds, octave copies included.
func (s *Sample) floats() int {
	n := len(s.Data) + len(s.Right)
	for _, o := range s.oct {
		n += len(o.l) + len(o.r)
	}
	return n
}

// preparedFloats estimates floats() of a sound once it is prepared, before
// the work is done.
func preparedFloats(frames int64, rate int, stereo bool) int {
	n := float64(frames) * PlayRate / float64(rate)
	if stereo {
		n *= 2
	}
	return int(n * preparedCopies)
}

// preparedCopies is a sample with its octave copies, which add 1/2 + 1/4
// + 1/8.
const preparedCopies = 1.875

// prepare converts a freshly parsed sample to PlayRate and builds its
// octave copies. It runs once, when the sample is loaded.
func (s *Sample) prepare() {
	if s.Rate != PlayRate {
		s.Data = resample(s.Data, s.Rate, PlayRate)
		if s.Right != nil {
			s.Right = resample(s.Right, s.Rate, PlayRate)
		}
		s.Rate = PlayRate
	}
	l, r, rate := s.Data, s.Right, s.Rate
	s.oct = nil
	for k := 0; k < octaves && len(l) > 64; k++ {
		l = resample(l, rate, rate/2)
		if r != nil {
			r = resample(r, rate, rate/2)
		}
		rate /= 2
		s.oct = append(s.oct, octave{rate, l, r})
	}
}

// Bank is a named group of samples (a folder). "kick:2" picks the 3rd file.
type Bank struct {
	Name    string
	Samples []*Sample
}

// Seconds is the total length of the bank.
func (b Bank) Seconds() float64 {
	var s float64
	for _, x := range b.Samples {
		s += x.Seconds()
	}
	return s
}

const (
	maxSampleFile  = 32 << 20 // bytes per file
	maxSampleTotal = 64 << 20 // float32 values loaded at once, copies included (~256 MB)
	maxSampleRate  = 384000
	maxSampleFiles = 50000 // files in the samples folder
)

var (
	reg struct {
		sync.RWMutex
		banks map[string]*Bank
		// under: a bank with - in its name, by the name with _ for -, as
		// glicol.org names a file dropped on it (kick-1.wav is \kick_1)
		under map[string]string
		dir   string // the folder they were read from
	}
	bankName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,30}$`)
)

// LoadSamples replaces the sample registry with the WAV files under dir:
// every sub-folder is a bank, and loose .wav files become one-file banks.
// Bad files are skipped; the first problem is returned alongside the counts.
func LoadSamples(dir string) (banks, files int, err error) {
	look.Lock()
	defer look.Unlock()
	look.seen = foldersOf(dir) // before it is read: what comes meanwhile is found the next time
	next, files, firstErr := readBanks(dir, nil, nil)
	banks = len(next)
	reg.Lock()
	under := joined(next)
	reg.banks, reg.under, reg.dir = next, under, dir
	reg.Unlock()
	samplesRead.Add(1)
	builtin.Lock()
	builtin.loaded = nil
	builtin.Unlock()
	return banks, files, firstErr
}

// SamplesFolder is the folder LoadSamples last read, "" where it read none.
func SamplesFolder() string {
	reg.RLock()
	defer reg.RUnlock()
	return reg.dir
}

// LookAgain looks in the folder LoadSamples read for a sample that was not
// there then, by the name a set gives it (\kick, or \kicks_2 for the third of a
// bank), and has it from then on. The rest of the folder is not read again.
func LookAgain(name string) {
	reg.RLock()
	dir := reg.dir
	reg.RUnlock()
	if dir == "" {
		return
	}
	name = strings.ReplaceAll(strings.ToLower(name), "-", "_")
	bank := name
	if i := strings.LastIndexByte(name, '_'); i > 0 {
		if n, err := strconv.Atoi(name[i+1:]); err == nil && n >= 0 {
			bank = name[:i]
		}
	}
	found, _, _ := readBanks(dir, func(b string) bool {
		b = strings.ReplaceAll(b, "-", "_")
		return b == name || b == bank
	}, nil)
	if len(found) == 0 {
		return
	}
	reg.Lock()
	defer reg.Unlock()
	if reg.dir != dir { // another folder was read meanwhile
		return
	}
	// the maps are not changed but made anew: they are read as a set plays
	banks, under := maps.Clone(reg.banks), maps.Clone(reg.under)
	for n, b := range found {
		if old := banks[n]; old != nil && len(old.Samples) >= len(b.Samples) {
			continue // nothing came to it, and what is read of it is kept
		}
		banks[n] = b
		if u := strings.ReplaceAll(n, "-", "_"); u != n && banks[u] == nil {
			under[u] = n
		}
	}
	reg.banks, reg.under = banks, under
}

// readBanks reads the banks of a folder that want asks for by name (nil: all
// of them): from each file its header alone.
// had is what is known of a file already, where it has not changed (nil: nothing is).
func readBanks(dir string, want func(bank string) bool, had func(path string, info os.FileInfo) *Sample) (next map[string]*Bank, files int, firstErr error) {
	next = map[string]*Bank{}
	note := func(e error) {
		if firstErr == nil {
			firstErr = e
		}
	}
	// Only each file's header is read now; the sound is read when it is
	// first played, so a big library costs nothing until it is used.
	load := func(bank, path string) {
		info, e := os.Stat(path)
		if e != nil || !info.Mode().IsRegular() {
			return
		}
		if info.Size() > maxSampleFile {
			note(fmt.Errorf("%s: larger than %d MB, skipped", filepath.Base(path), maxSampleFile>>20))
			return
		}
		if files >= maxSampleFiles {
			note(fmt.Errorf("more than %d sample files, the rest skipped", maxSampleFiles))
			return
		}
		var s *Sample
		if had != nil {
			s = had(path, info)
		}
		if s == nil {
			rate, frames, sides, e := soundHeader(path)
			if e != nil {
				note(fmt.Errorf("%s: %w", filepath.Base(path), e))
				return
			}
			s = &Sample{Name: filepath.Base(path), path: path, size: info.Size(), mod: info.ModTime().UnixNano(), fileRate: rate, frames: frames, mono: sides == 1}
		}
		if next[bank] == nil {
			next[bank] = &Bank{Name: bank}
		}
		next[bank].Samples = append(next[bank].Samples, s)
		files++
	}
	isAudio := isSoundFile
	ents, rerr := os.ReadDir(dir)
	if rerr != nil && !os.IsNotExist(rerr) {
		note(rerr)
	}
	for _, e := range ents {
		name := glicolFileName(e.Name())
		full := filepath.Join(dir, e.Name())
		switch {
		case want != nil && !want(BankOf(e.Name())):
		case e.IsDir():
			if !bankName.MatchString(name) {
				note(fmt.Errorf("folder %q: bank names use a-z 0-9 _ - only", e.Name()))
				continue
			}
			sub, _ := os.ReadDir(full)
			sort.Slice(sub, func(i, j int) bool { return sub[i].Name() < sub[j].Name() })
			for _, f := range sub {
				if isAudio(strings.ToLower(f.Name())) {
					load(name, filepath.Join(full, f.Name()))
				}
			}
		case isAudio(name):
			bn := strings.TrimSuffix(name, filepath.Ext(name))
			if bankName.MatchString(bn) {
				load(bn, full)
			} else {
				note(fmt.Errorf("%q: sample names use a-z 0-9 _ - only, up to 31 of them", e.Name()))
			}
		}
	}
	return next, files, firstErr
}

// Banks lists loaded sample banks, sorted by name.
func Banks() []Bank {
	reg.RLock()
	defer reg.RUnlock()
	out := make([]Bank, 0, len(reg.banks))
	for _, b := range reg.banks {
		if !strings.HasPrefix(b.Name, "@") {
			out = append(out, *b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// lookupSample finds a sample by bank name and index, reading it from disk
// if it hasn't been yet. It returns nil for no such bank, or a file that
// can't be read.
func lookupSample(name string, idx int) *Sample {
	s := findSample(name, idx)
	if s == nil || s.ensure() != nil {
		return nil
	}
	return s
}

// findSample finds a sample without reading it.
func findSample(name string, idx int) *Sample {
	reg.RLock()
	defer reg.RUnlock()
	name = strings.ToLower(name)
	b := reg.banks[name]
	if b == nil {
		b = reg.banks[reg.under[name]]
	}
	if b == nil || len(b.Samples) == 0 {
		return nil
	}
	if idx < 0 {
		idx = 0
	}
	return b.Samples[idx%len(b.Samples)]
}

// glicolFileName is the name glicol.org gives a sample file or folder
// dropped on it: lower case, with _ for a space and _sharp_ for #, so code
// written there names the same file here. The ending stays.
func glicolFileName(name string) string {
	name = strings.ToLower(name)
	name = strings.ReplaceAll(name, " ", "_")
	return strings.ReplaceAll(name, "#", "_sharp_")
}

// maxLoaded is how many float32 values the samples folder may hold in
// memory at once (a variable so tests can make it small).
var maxLoaded = maxSampleTotal

var loaded struct {
	sync.Mutex
	floats int
	clock  int64
	list   []*Sample
}

// ensure reads a lazily listed sample from disk the first time it is
// needed. When too much is loaded, the samples played longest ago are let
// go (voices still playing them keep their copy).
func (s *Sample) ensure() error {
	loaded.Lock()
	loaded.clock++
	s.used = loaded.clock
	if (s.path == "" && s.gen == nil) || s.Data != nil {
		loaded.Unlock()
		return nil
	}
	if s.loadErr != nil {
		loaded.Unlock()
		return s.loadErr
	}
	path := s.path
	loaded.Unlock()
	// read without the lock: a file can take a while to read and decode,
	// and every sample that starts playing meanwhile takes the lock too,
	// the audio thread's among them
	var d *Sample
	var err error
	if s.gen != nil {
		d = s.gen()
	} else {
		d, err = readSample(path)
	}
	loaded.Lock()
	defer loaded.Unlock()
	if s.Data != nil { // read by another meanwhile: theirs is kept
		return nil
	}
	if err != nil {
		s.loadErr = err
		return err
	}
	need := d.floats()
	for loaded.floats+need > maxLoaded && len(loaded.list) > 0 {
		old := 0
		for i, x := range loaded.list {
			if x.used < loaded.list[old].used {
				old = i
			}
		}
		x := loaded.list[old]
		loaded.floats -= x.floats()
		x.Data, x.Right, x.oct, x.Rate = nil, nil, nil, 0
		loaded.list = append(loaded.list[:old], loaded.list[old+1:]...)
	}
	s.Data, s.Right, s.oct, s.Rate = d.Data, d.Right, d.oct, d.Rate
	loaded.floats += need
	loaded.list = append(loaded.list, s)
	return nil
}

// readSample reads a sample file (a variable so a test can slow it down).
var readSample = readAudio

// RegisterBuffer makes the stereo sample bank "@rec<id>" that a record
// effect writes into and sample can play, and returns it. A buffer that is
// already there is kept, with its sound.
func RegisterBuffer(id int, seconds float64) *Sample {
	name := fmt.Sprintf("@rec%d", id)
	reg.Lock()
	defer reg.Unlock()
	if reg.banks == nil {
		reg.banks = map[string]*Bank{}
	}
	if b := reg.banks[name]; b != nil && len(b.Samples) > 0 {
		return b.Samples[0]
	}
	n := int(math.Max(1, math.Min(seconds, 600)) * PlayRate)
	s := &Sample{Name: name, Rate: PlayRate, Data: make([]float32, n), Right: make([]float32, n)}
	reg.banks[name] = &Bank{Name: name, Samples: []*Sample{s}}
	return s
}
