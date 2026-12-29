package live

import (
	"errors"
	"math"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/runner"
	"github.com/CurtisD4q/susynth/kit/songmodel"
)

// A song (glicol.SongOf): its sections play one after another, each
// silencing the chains it does not name, to the frame, from a bar line.
// Glicol plays every chain all along, so nothing restarts and the seqs
// stay in step. tick moves the song on, a beat before each section ends.

// songState is the song playing. s.mu guards it.
type songState struct {
	song  songmodel.Song
	heard []string // the heard chains of the code the song is in
	cur   int      // the section playing; -1: none yet
	start float64  // the beat it started on

	// the change planned at the end of the section playing (or at the
	// next bar), already given to the engine
	planned   bool
	planIdx   int  // -2: the song ends there
	over      bool // it has ended, and only rings on
	planBeat  float64
	ask       int // a section asked for (Alt+j, Alt+g); -1: none
	askAtBar  bool
	hold      bool
	startBeat float64 // a song not yet started starts on this beat
	started   bool    // its first section is playing (not only planned)
	// base is the tempo of the sections that have none of their own: the
	// set's, as it was when no section's tempo was in force
	base float64
	// own: the tempo in force is a section's own
	own bool
}

// given is what the last run gave Glicol, kept so that a section in
// another key, or at another tempo, can be given in its turn.
type given struct {
	in      language
	code    string // as Glicol takes it, before a key or the groove is put on it
	samples []sample
	back    runner.Places
	id      int
	// key is the key the code Glicol was last given is in
	key int
	// voices are the chains given voices for notes played by hand
	// (Runner.Prepare), buses to each
	voices []string
	buses  int
	// scored is the code as it was last given, with what its score lines
	// have each chain play in the section it was given for
	scored runner.Prepared
}

// variant is the code a section in key, at bpm, has Glicol play, where
// scored is the set as that section has it.
func (g *given) variant(scored runner.Prepared, key int, bpm float64) string {
	return g.in.Variant(g.code, scored, key, bpm, g.voices, g.buses)
}

// sectionNow is the name, the key and the tempo of the section that code's song has
// playing as it runs: the one playing now, by its name, or the first when
// none plays yet. tempo is 0 for a section, or a set, with none of its own.
func (s *Seq) sectionNow(code string) (name string, key int, tempo float64) {
	song := s.in().songOf(code).Song
	if len(song.Sections) == 0 {
		return "", 0, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := 0
	if st := s.song; st != nil && st.cur >= 0 && st.cur < len(st.song.Sections) {
		if j := song.Index(st.song.Sections[st.cur].Name); j >= 0 {
			i = j
		}
	}
	return song.Sections[i].Name, song.Sections[i].Key, song.Sections[i].Tempo
}

// giveSection has Glicol play section next from beat end, when that
// section's key or tempo is not the one playing: in another key, the code
// with its notes moved is taken in on the bar line; at another tempo,
// Glicol begins afresh on the sample the section does (feed.restartOn),
// and the engine counts its beats at the new tempo from there. Planned
// again for another section, it takes back what it asked for before.
func (s *Seq) giveSection(next int, end float64) {
	s.mu.Lock()
	st, g := s.song, s.given
	if st == nil || g == nil || next < 0 || next >= len(st.song.Sections) || st.cur < 0 || st.cur >= len(st.song.Sections) {
		s.mu.Unlock()
		return
	}
	linked := s.link != nil
	tempoOf := func(sec songmodel.Section) float64 {
		if sec.Tempo > 0 && !linked {
			return sec.Tempo
		}
		return st.base
	}
	cur, to := st.song.Sections[st.cur], st.song.Sections[next]
	bpm, wasBPM := tempoOf(to), tempoOf(cur)
	key, sent, id := to.Key, g.key, g.id
	g.key = key
	// what the section has the chains play, if that is another thing: a
	// chain that plays something else begins it on the section's bar
	was := g.scored
	var from runner.Prepared = was
	if bpm != wasBPM && bpm > 0 {
		from = nil // Glicol begins afresh there, and every seq with it
	}
	st.own = to.Tempo > 0 && !linked
	have, home := 1, s.home
	s.mu.Unlock()
	// the language is asked with s.mu free. A run that came meanwhile has
	// given its own code, and has this section planned again for it; the
	// same code told where its beats count from (Begun) is asked again
	var scored runner.Prepared
	for {
		scored = g.in.Rescore(g.code, to.Name, key, bpm, end, from, end)
		s.mu.Lock()
		if s.given != g {
			s.mu.Unlock()
			return
		}
		if g.scored == was {
			g.scored = scored
			s.mu.Unlock()
			break
		}
		was = g.scored
		if from != nil {
			from = was
		}
		s.mu.Unlock()
	}
	rescored := scored.Code() != was.Code()
	if n, _ := s.feed.engines(); n > 0 {
		have = n
	}
	if bpm == wasBPM || bpm <= 0 {
		// the tempo stays: a change asked for before is taken back
		s.feed.restartOn(nil)
		s.Eng.SetBPMAt(0, 0)
		if key != sent || rescored {
			code := g.variant(scored, key, bpm)
			parts, _ := g.in.Split(code, have, home)
			s.feed.setCodeAtBar(s.besideOld(scored), parts, g.samples, id, g.back)
		}
		return
	}
	code := g.variant(scored, key, bpm)
	parts, _ := g.in.Split(code, have, home)
	at := s.Eng.SampleAtBeat(end)
	s.feed.restartOn(&restart{at: at, bpm: bpm, bar: s.Eng.Bar(), code: s.besideOld(scored), parts: parts, samples: g.samples, run: id, back: g.back})
	s.Eng.SetBPMAt(at, bpm)
}

// SongView is the song that is playing: its sections in order, the one
// playing, the one that comes next if it is not the one after (or the
// same one, held), and whether it is held.
type SongView struct {
	Sections []string
	Current  string
	Next     string
	Bars     int
	Hold     bool
}

// Song is the song playing; Current is "" when there is none.
func (s *Seq) Song() SongView {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.song
	var v SongView
	if st == nil || len(st.song.Sections) == 0 {
		return v
	}
	for _, sec := range st.song.Sections {
		v.Sections = append(v.Sections, sec.Name)
	}
	if st.over {
		v.Next = "the end"
		return v
	}
	if st.started && st.cur >= 0 && st.cur < len(st.song.Sections) {
		v.Current = st.song.Sections[st.cur].Name
		v.Bars = st.song.Sections[st.cur].Bars
	}
	v.Hold = st.hold
	next := -1
	switch {
	case st.ask >= 0:
		next = st.ask
	case st.planned && st.planIdx != st.cur+1:
		next = st.planIdx
	case st.hold:
		next = st.cur
	}
	if next >= 0 && next < len(st.song.Sections) {
		v.Next = st.song.Sections[next].Name
	} else if st.planned && st.planIdx == -2 {
		v.Next = "the end"
	}
	return v
}

// useSong takes in the song of code as it runs, from beat at: a song new
// to what plays starts there, on a bar line; one playing keeps its section
// (with that section's chains as the code now says, from there), or starts
// again from the top if its section is gone.
func (s *Seq) useSong(code string, at, base float64, own bool) {
	song, heard := s.in().songIn(code), s.in().heardOf(code)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(song.Sections) == 0 {
		if s.song != nil {
			s.song = nil
			s.Eng.SilenceFrom(s.Eng.SampleAtBeat(at), nil)
		}
		return
	}
	st := s.song
	if st == nil {
		st = &songState{cur: -1, ask: -1}
		s.song = st
	}
	name := ""
	if st.cur >= 0 && st.cur < len(st.song.Sections) {
		name = st.song.Sections[st.cur].Name
	}
	st.song, st.heard = song, heard
	st.base, st.own = base, own
	if i := song.Index(name); i >= 0 {
		st.cur = i
		s.Eng.SectionFrom(s.Eng.SampleAtBeat(at), song.Silenced(i, heard), song.Gain(i))
	} else {
		st.cur, st.planned, st.started = -1, false, false
		st.startBeat = math.Ceil(at/s.Eng.Bar()-0.05) * s.Eng.Bar() // a hair past a bar line is that bar
		// its first section's chains alone from the start, from the first
		// frame of the first block, before the song is stepped
		s.Eng.SectionFrom(s.Eng.SampleAtBeat(st.startBeat), song.Silenced(0, heard), song.Gain(0))
	}
	if st.planned { // what comes next follows the new code
		st.planned = false
	}
	if st.ask >= len(song.Sections) {
		st.ask = -1
	}
}

// songLook is how far ahead, in beats, a section's change is given to the
// engine: the engine makes the sound a little ahead of the clock.
const songLook = 1.0

// songTail is how long, in seconds, a song's reverbs and echoes have to die
// away once its last section is over, before all is stopped. A render leaves
// as long.
const songTail = 4.0

// stepSong moves the song on: it starts it, plans the change at the end
// of the section playing, and makes it the one playing once it is there.
// The song ending stops the set, once what rings on has died away.
func (s *Seq) stepSong() {
	s.mu.Lock()
	st := s.song
	running := s.running
	s.mu.Unlock()
	if st == nil || !running {
		return
	}
	now := s.Eng.BeatAt(s.Eng.Rendered())
	stop := false
	give, giveAt := -1, 0.0
	s.mu.Lock()
	switch {
	case st.cur < 0:
		if st.startBeat-now <= songLook {
			st.cur, st.start, st.planned, st.started = 0, st.startBeat, false, false
			s.Eng.SectionFrom(s.Eng.SampleAtBeat(st.start), st.song.Silenced(0, st.heard), st.song.Gain(0))
			s.Eng.MarkSection(s.Eng.SampleAtBeat(st.start), st.song.Sections[0].Name)
		}
	case !st.started && now >= st.start:
		st.started = true // the first section is heard from here
	case st.planned && now >= st.planBeat:
		if st.planIdx == -2 {
			st.over = true
			stop = s.Eng.Rendered() >= s.Eng.SampleAtBeat(st.planBeat)+int64(songTail*engine.SampleRate)
		} else {
			st.cur, st.start, st.planned = st.planIdx, st.planBeat, false
		}
	case !st.planned:
		end := st.start + float64(st.song.Sections[st.cur].Bars)*s.Eng.Bar()
		if st.ask >= 0 && st.askAtBar {
			end = math.Ceil((now+0.05)/s.Eng.Bar()) * s.Eng.Bar()
		}
		if end-now <= songLook {
			next := st.cur + 1
			switch {
			case st.ask >= 0:
				next = st.ask
			case st.hold:
				next = st.cur
			}
			st.ask = -1
			if next >= len(st.song.Sections) {
				next = -2
				if st.song.Repeat {
					next = 0
				}
			}
			st.planned, st.planIdx, st.planBeat = true, next, end
			give, giveAt = next, end
			silent := map[string]bool{}
			if next == -2 {
				for _, c := range st.heard {
					silent[c] = true
				}
			} else {
				silent = st.song.Silenced(next, st.heard)
			}
			s.Eng.SectionFrom(s.Eng.SampleAtBeat(end), silent, st.song.Gain(next))
			mark := "" // the song ends
			if next >= 0 {
				mark = st.song.Sections[next].Name
			}
			s.Eng.MarkSection(s.Eng.SampleAtBeat(end), mark)
		}
	}
	s.mu.Unlock()
	if give >= 0 {
		s.giveSection(give, giveAt)
	}
	if stop {
		s.note(Note{Kind: "log", Text: "the song has ended"})
		s.halt(false)
	}
}

// GotoSection has the song go to a section (by name, or next, previous)
// when the one playing ends, or at the next bar line with atBar.
func (s *Seq) GotoSection(name string, atBar bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.song
	if st == nil || st.cur < 0 || st.over {
		return errors.New("no song is playing")
	}
	i := st.song.Index(name)
	switch name {
	case "next":
		i = (st.cur + 1) % len(st.song.Sections)
	case "previous":
		i = (st.cur - 1 + len(st.song.Sections)) % len(st.song.Sections)
	}
	if i < 0 {
		return errors.New("the song has no section called " + name)
	}
	st.ask, st.askAtBar = i, atBar
	st.planned = false // planned again, to go there
	return nil
}

// HoldSection keeps the song in the section playing, or lets it go on.
func (s *Seq) HoldSection() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.song == nil || s.song.cur < 0 || s.song.over {
		return errors.New("no song is playing")
	}
	s.song.hold = !s.song.hold
	s.song.planned = false
	return nil
}
