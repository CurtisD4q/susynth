package glicol

import "github.com/susynth/susynth-glicol/internal/songmodel"

// The arrangement is the song's sections as a grid: a column a section,
// a row a chain. internal/songmodel writes a change to it into the set's
// section lines; these give each as a change to a Glicol set.

// MaxSectionBars is the most bars the arrangement gives a section.
const MaxSectionBars = songmodel.MaxSectionBars

// GoodSectionName reports whether name can be a section's.
func GoodSectionName(name string) bool { return songmodel.GoodSectionName(name) }

// ToggleInSection has the chain called name play in section i if it did
// not, and not if it did. A section left with every heard chain says all;
// the last chain of a section stays.
func (s *Set) ToggleInSection(i int, name string) (*Rewrite, error) {
	return s.rewritten(s.Set.ToggleInSection(i, name))
}

// SetSectionBars makes section i so many bars long.
func (s *Set) SetSectionBars(i, bars int) (*Rewrite, error) {
	return s.rewritten(s.Set.SetSectionBars(i, bars))
}

// SetSectionTempo gives section i a tempo of its own, in a line under its
// own; 0 takes the line out, and the section plays at the set's tempo.
func (s *Set) SetSectionTempo(i int, bpm float64) (*Rewrite, error) {
	return s.rewritten(s.Set.SetSectionTempo(i, bpm))
}

// SetSectionLevel turns section i's chains up or down by so many dB, in a
// line under its own; 0 takes the line out.
func (s *Set) SetSectionLevel(i int, db float64) (*Rewrite, error) {
	return s.rewritten(s.Set.SetSectionLevel(i, db))
}

// SetSectionKey moves section i's notes by so many semitones, in a line
// under its own; 0 takes the line out.
func (s *Set) SetSectionKey(i, key int) (*Rewrite, error) {
	return s.rewritten(s.Set.SetSectionKey(i, key))
}

// AddSection adds a section after section i, with that section's chains
// and bars (its tempo and key are its own, and are not copied), and gives
// its name. A set with no sections is given its first, of every chain,
// under the comments the set begins with.
func (s *Set) AddSection(i int) (*Rewrite, string, error) {
	r, name, err := s.Set.AddSection(i)
	if err != nil {
		return nil, "", err
	}
	return &Rewrite{r, s}, name, nil
}

// DeleteSection takes section i out, with what is said of it.
func (s *Set) DeleteSection(i int) (*Rewrite, error) { return s.rewritten(s.Set.DeleteSection(i)) }

// MoveSection has section i play one place earlier (by -1) or later (by
// 1): the two sections' lines change places, and what is said of each
// stays where it is, about the section it names.
func (s *Set) MoveSection(i, by int) (*Rewrite, error) {
	return s.rewritten(s.Set.MoveSection(i, by))
}

// RenameSection calls section i name, in its line and in what is said of it.
func (s *Set) RenameSection(i int, name string) (*Rewrite, error) {
	return s.rewritten(s.Set.RenameSection(i, name))
}

// SetSongRepeat has the song go round again after its last section, or not.
func (s *Set) SetSongRepeat(on bool) (*Rewrite, error) {
	return s.rewritten(s.Set.SetSongRepeat(on))
}
