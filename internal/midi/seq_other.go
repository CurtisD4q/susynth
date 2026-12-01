//go:build !linux

package midi

import "errors"

type seqIn struct{}

func openSeq(got func(port string, m Message)) (*seqIn, error) {
	return nil, errors.New("there is no ALSA sequencer on this system")
}
func (s *seqIn) Ports() []string { return nil }
func (s *seqIn) Close() error    { return nil }
