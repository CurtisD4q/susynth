//go:build !linux

package midi

import "testing"

func checkSeqSizes(t *testing.T) { t.Skip("the ALSA sequencer is Linux's") }
