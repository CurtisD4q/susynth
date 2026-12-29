package main

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CurtisD4q/min-base/safefile"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/hear"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/loudness"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/internal/songstate"
	"github.com/CurtisD4q/susynth/internal/soundfile"
	"github.com/CurtisD4q/susynth/internal/synth"

	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// heard is a set, or one section of it, as it was measured.
type heard struct {
	Song    hear.Song
	Seconds float64
	LUFS    float64
	Struck  map[string]bool    // the chains that play a drum or a sample
	Levels  map[string]float64 // each track where it is loudest, in dB
	Said    string             // what the render said
	Sum     bool               // put together from its sections
	Near    bool               // worked out from another hearing, and good to a dB or so
}

// hearing is what a set sounds like, and what is new since it was last heard.
func hearing(in, code, only string, whole bool, at lineAt) (heardSet, error) {
	h, err := listen(in, code, whole, false, at)
	if err != nil {
		return heardSet{}, err
	}
	return remember(in, only, code, h), nil
}

// remember is what a hearing says, set against the last one, and keeps it
// for the next.
func remember(in, only, code string, h heard) heardSet {
	set := songOf(code)
	out := heardSet{Set: in, Seconds: math.Round(h.Seconds*10) / 10, Report: hear.Listen(h.Song)}
	out.Near = h.Near || h.Sum
	if h.LUFS > loudness.Silence {
		v := math.Round(h.LUFS*10) / 10
		out.LUFS = &v
	}
	parts := map[string]string{}
	for _, name := range set.HeardParts() {
		parts[name] = aboutChain(set, name)
	}
	kept := memoryOf(in, only)
	if was := lastHeard(kept); was != nil {
		out.Since = out.Report.Since(was, parts)
	}
	if b, err := json.Marshal(out.Report.Keep(parts)); err == nil && os.MkdirAll(filepath.Dir(kept), 0o755) == nil {
		if err := safefile.Write(kept, b, 0o644); err != nil {
			fmt.Fprintln(stderr, "susynth hear: it will not know this time from the next:", err)
		}
	}
	return out
}

func lastHeard(kept string) *hear.Memory {
	var was hear.Memory
	if b, err := os.ReadFile(kept); err != nil || json.Unmarshal(b, &was) != nil || was.Parts == nil {
		return nil
	}
	return &was
}

// lineAt is where a line of the code that is played stands in the set's file:
// a set's JavaScript writes lines of its own. nil is where it is.
type lineAt func(line int) int

// listen hears a set. Where its sections sound by themselves as they do in
// the song, each is played apart, several at once, and one that has been
// heard as it is now is not played again. near takes what was worked out
// for one, and not measured, as well.
func listen(in, code string, whole, near bool, at lineAt) (heard, error) {
	set := songOf(code)
	if whole || !apart(set) {
		var said bytes.Buffer
		h, err := playThrough(&said, in, code)
		sayOnce(in, said.String(), at)
		return h, err
	}
	all, err := hearSections(in, code, set, near, at)
	if err != nil {
		return heard{}, err
	}
	return together(set, code, all), nil
}

// hearSections is each section by itself. What is said of the set's lines is
// said of the whole set: a section by itself is without those that nothing
// reads, since they change no sound.
func hearSections(in, code string, set *songmodel.Set, near bool, at lineAt) ([]heard, error) {
	alone := make([]string, len(set.Song.Sections))
	for i := range alone {
		alone[i] = only(set, i)
	}
	var first bytes.Buffer
	had := map[int]bool{}
	for i, ms := range [][]lang.Mistake{mistakesOf(code), live.Doubts(language, code)} { // as playing the whole set says them
		for _, m := range ms {
			if i == 0 || !had[m.Line] {
				had[m.Line] = i == 0
				sayNotes(&first, in, []live.Note{{Kind: "log", Warn: true, Line: m.Line, Text: m.Text}})
			}
		}
	}
	out, said, err := playEach(in, code, alone, near)
	sayOnce(in, first.String()+said, at)
	return out, err
}

// playAll plays each of codes, the longest first and several at once, but
// those heard before as they are. One that is "" is left as nothing.
func playAll(in, code string, codes []string, near bool) ([]heard, error) {
	out, said, err := playEach(in, code, codes, near)
	sayOnce(in, said, nil)
	return out, err
}

// playEach is playAll, and what was said, for the caller to say.
func playEach(in, code string, codes []string, near bool) (heards []heard, told string, err error) {
	n := len(codes)
	out, errs, said := make([]heard, n), make([]error, n), make([]string, n)
	mark := around(in, code)
	at := min(runtime.GOMAXPROCS(0), 8)
	if songOf(code).UsesPlugins() { // each would open them all
		at = 1
	}
	turns, long := make([]int, n), make([]int, n)
	for i, c := range codes {
		turns[i], long[i] = i, songOf(c).Song.Bars()
	}
	slices.SortStableFunc(turns, func(a, b int) int { return long[b] - long[a] })
	slots := make(chan bool, at)
	var wg sync.WaitGroup
	for _, i := range turns {
		if codes[i] == "" {
			continue
		}
		kept := sectionFile(mark, codes[i])
		if h, ok := readHeard(kept); ok && (near || !h.Near) {
			out[i], said[i] = h, h.Said
			continue
		}
		wg.Add(1)
		slots <- true
		go func() {
			defer func() { <-slots; wg.Done() }()
			var b bytes.Buffer
			h, err := playThrough(&b, in, codes[i])
			h.Said = b.String()
			out[i], errs[i], said[i] = h, err, h.Said
			if err == nil {
				keepHeard(kept, h)
			}
		}()
	}
	wg.Wait()
	told = strings.Join(said, "")
	for _, err := range errs {
		if err != nil {
			return nil, told, err
		}
	}
	return out, told, nil
}

// nobody is a section that nothing plays in.
func nobody(set *songmodel.Set, i int) heard {
	x := set.Song.Sections[i]
	bpm := x.Tempo
	if bpm == 0 {
		bpm = cmp.Or(set.Tempo, live.DefaultBPM)
	}
	long := float64(x.Bars) * set.Bar()
	h := heard{Seconds: long * 60 / bpm, LUFS: loudness.Silence}
	h.Song = hear.Song{BPM: bpm, Bar: set.Bar(), Bin: float64(engine.LevelBin) / engine.SampleRate}
	h.Song.Sections = []hear.Section{{Name: x.Name, To: long, End: h.Seconds, Chords: chordsIn(set, x.Name, 0, long, set.Bar())}}
	return h
}

// sayOnce prints lines, each once: every section says the same of a voice.
// One that names a line of the set in names it where at has it.
func sayOnce(in, text string, at lineAt) {
	named := regexp.MustCompile(`^((?:warning: )?` + regexp.QuoteMeta(in) + `:)(\d+)(: )`)
	seen := map[string]bool{}
	for _, l := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if m := named.FindStringSubmatch(l); m != nil && at != nil {
			n, _ := strconv.Atoi(m[2])
			l = m[1] + strconv.Itoa(at(n)) + m[3] + l[len(m[0]):]
		}
		if l != "" && !seen[l] {
			seen[l] = true
			fmt.Fprintln(stderr, l)
		}
	}
}

// together is a song of sections heard apart, each beginning on a
// measurement of its own.
func together(set *songmodel.Set, code string, all []heard) heard {
	out := heard{Sum: true, Struck: map[string]bool{}, Levels: map[string]float64{}}
	parts := map[string]*hear.Part{}
	var names []string
	for _, n := range set.HeardParts() {
		names = append(names, n)
		p := &hear.Part{Name: n, Line: lineOfChain(set, n), Lines: map[string]int{}}
		for _, d := range set.Ducks {
			if d.Part == n {
				p.Ducks = append(p.Ducks, d.Key)
			}
		}
		for _, x := range set.Song.Sections {
			if l := lineOfNotes(set, n, x.Name); l > 0 {
				p.Lines[x.Name] = l
			}
		}
		parts[n] = p
	}
	for _, b := range set.Buses {
		names = append(names, b.Name)
		parts[b.Name] = &hear.Part{Name: b.Name, Bus: true}
	}
	beat, bins := 0.0, 0
	energy, long := 0.0, 0.0
	for i, h := range all {
		if len(h.Song.Sections) == 0 {
			continue
		}
		x := h.Song.Sections[0]
		x.Name = set.Song.Sections[i].Name
		n := int(math.Ceil(h.Seconds/h.Song.Bin - 1e-6))
		for k := range x.Chords {
			x.Chords[k].From += beat
			x.Chords[k].To += beat
		}
		for _, p := range h.Song.Parts {
			to := parts[p.Name]
			if to == nil {
				continue
			}
			for _, q := range p.Notes {
				if q.At > x.To-1e-3 {
					continue // the bar after, which the render ran into
				}
				q.At += beat
				to.Notes = append(to.Notes, q)
			}
			for len(to.Bands) < bins {
				to.Bands = append(to.Bands, [synth.BandCount]float64{})
			}
			to.Bands = append(to.Bands, p.Bands[:min(n, len(p.Bands))]...)
			out.Struck[p.Name] = out.Struck[p.Name] || h.Struck[p.Name]
		}
		for t, v := range h.Levels {
			if was, ok := out.Levels[t]; !ok || v > was {
				out.Levels[t] = v
			}
		}
		out.Song.BPM, out.Song.Bar, out.Song.Bin = h.Song.BPM, h.Song.Bar, h.Song.Bin
		x.From, x.To = beat, beat+x.To
		x.Start, x.End = float64(bins)*h.Song.Bin, float64(bins)*h.Song.Bin+h.Seconds
		out.Song.Sections = append(out.Song.Sections, x)
		beat, bins = x.To, bins+n
		out.Seconds += h.Seconds
		out.Near = out.Near || h.Near
		energy, long = energy+h.Seconds*math.Pow(10, h.LUFS/10), long+h.Seconds
	}
	// as loudness is measured: what is 10 dB under the rest does not count
	gate := energy / max(long, 1e-9) / 10
	energy, long = 0, 0
	for _, h := range all {
		if v := math.Pow(10, h.LUFS/10); v >= gate {
			energy, long = energy+h.Seconds*v, long+h.Seconds
		}
	}
	out.LUFS = loudness.Silence
	if long > 0 && energy > 0 {
		out.LUFS = max(out.LUFS, 10*math.Log10(energy/long))
	}
	if bpm, ok := tempoOf(code); ok {
		out.Song.BPM = bpm
	}
	for _, n := range names {
		p := parts[n]
		still := true
		for _, q := range p.Notes {
			still = still && q.Pitch == p.Notes[0].Pitch
		}
		p.Drum = !p.Bus && (out.Struck[n] && still || drumName(n))
		out.Song.Parts = append(out.Song.Parts, *p)
	}
	return out
}

var namesSample = regexp.MustCompile(`\\([a-z0-9_-]+)`)

// around is a mark of everything but the code that a set's sound depends
// on: the program, the sound and state files beside it, its sample files.
func around(in, code string) string {
	h := sha256.New()
	file := func(p string) {
		if st, err := os.Stat(p); err == nil {
			fmt.Fprintln(h, p, st.Size(), st.ModTime().UnixNano())
		}
	}
	if self, err := os.Executable(); err == nil {
		file(self)
	}
	path := paths.Expand(in)
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	file(songstate.Path(path))
	if s, err := soundfile.For(path); err == nil && s != nil {
		file(s.Path)
	}
	for _, m := range namesSample.FindAllStringSubmatch(code, -1) {
		files, _ := synth.SampleFiles(m[1])
		for _, f := range files {
			file(f)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// sectionFile is where the hearing of a section is kept: by what is played,
// not by where in the file its lines are.
func sectionFile(mark, alone string) string {
	h := sha256.New()
	_, _ = io.WriteString(h, mark)
	for _, l := range strings.Split(alone, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			fmt.Fprintln(h, l)
		}
	}
	return filepath.Join(paths.CacheDir(), "hear", fmt.Sprintf("%x.heard", h.Sum(nil))[:40]+".heard")
}

func readHeard(path string) (h heard, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil || gob.NewDecoder(bytes.NewReader(b)).Decode(&h) != nil || len(h.Song.Sections) == 0 {
		return heard{}, false
	}
	return h, true
}

// mostHeard is how many sections are remembered, and for how long.
const mostHeard, heardFor = 400, 14 * 24 * time.Hour

func keepHeard(path string, h heard) {
	var b bytes.Buffer
	dir := filepath.Dir(path)
	if gob.NewEncoder(&b).Encode(h) != nil || os.MkdirAll(dir, 0o755) != nil {
		return
	}
	_ = safefile.Write(path, b.Bytes(), 0o644) // it is played again if it was not kept
	old, _ := filepath.Glob(filepath.Join(dir, "*.heard"))
	for _, f := range old {
		if st, err := os.Stat(f); err == nil && (len(old) > mostHeard || time.Since(st.ModTime()) > heardFor) && time.Since(st.ModTime()) > time.Hour {
			_ = os.Remove(f)
		}
	}
}
