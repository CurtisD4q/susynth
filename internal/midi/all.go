package midi

import (
	"errors"
	"sort"
)

// AllDevices is the MIDI input setting that means every device there is.
const AllDevices = "all"

// ErrNoDevices is OpenAll's when there is nothing to listen to.
var ErrNoDevices = errors.New("no MIDI devices found (and no ALSA sequencer to wait for one on)")

// All is MIDI coming in from every device at once.
type All struct {
	seq *seqIn
	raw []*In
	rp  []string
}

// OpenAll listens to every MIDI device: through the ALSA sequencer where
// there is one (Linux), which also takes in devices plugged in later and
// other MIDI programs; otherwise through each raw device file found now.
// got is called from other goroutines with the port's name and a message.
func OpenAll(got func(port string, m Message)) (*All, error) {
	a := &All{}
	if s, err := openSeq(got); err == nil {
		a.seq = s
		return a, nil
	}
	var errs []error
	for _, path := range Devices() {
		port := PortName(path)
		in, err := OpenIn(path, func(m Message) { got(port, m) })
		if err != nil {
			errs = append(errs, err)
			continue
		}
		a.raw = append(a.raw, in)
		a.rp = append(a.rp, port)
	}
	if len(a.raw) == 0 {
		if len(errs) > 0 {
			return nil, errors.Join(errs...)
		}
		return nil, ErrNoDevices
	}
	return a, nil
}

// Ports names the devices being listened to, in order.
func (a *All) Ports() []string {
	var out []string
	if a.seq != nil {
		out = a.seq.Ports()
	} else {
		out = append(out, a.rp...)
	}
	sort.Strings(out)
	return out
}

// Close stops listening.
func (a *All) Close() error {
	if a.seq != nil {
		return a.seq.Close()
	}
	for _, in := range a.raw {
		in.Close()
	}
	return nil
}
