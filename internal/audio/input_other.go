//go:build !(linux || freebsd)

package audio

import "errors"

func pulseInputWorks() bool { return false }

func openPulseInput() (Source, error) {
	return nil, errors.New("live audio input is only supported on Linux so far")
}
