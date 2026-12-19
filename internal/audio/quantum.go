package audio

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

// The sound server works in chunks of its own (PipeWire's quantum): sound
// given to it is heard no sooner than a chunk later, whatever buffer a
// program asks for. PipeWire says its chunk through pw-metadata.

// Quantum is the sound server's chunk: so many frames at a rate, and
// whether it is held there (forced) or chosen by the server as programs
// ask.
type Quantum struct {
	Frames, Rate int
	Forced       bool
}

// Duration is how long a chunk lasts.
func (q Quantum) Duration() time.Duration {
	if q.Rate <= 0 {
		return 0
	}
	return time.Duration(q.Frames) * time.Second / time.Duration(q.Rate)
}

// LowerQuantum is the command that has PipeWire work in chunks of frames,
// until it is started again or told 0.
func LowerQuantum(frames int) string {
	return "pw-metadata -n settings 0 clock.force-quantum " + strconv.Itoa(frames)
}

var metaLine = regexp.MustCompile(`key:'clock\.(rate|quantum|force-quantum|force-rate)'\s+value:'([0-9]+)'`)

// readQuantum reads what pw-metadata -n settings says.
func readQuantum(out string) (Quantum, bool) {
	q := Quantum{}
	for _, m := range metaLine.FindAllStringSubmatch(out, -1) {
		v, _ := strconv.Atoi(m[2])
		switch m[1] {
		case "rate":
			if q.Rate == 0 {
				q.Rate = v
			}
		case "force-rate":
			if v > 0 {
				q.Rate = v
			}
		case "quantum":
			if !q.Forced {
				q.Frames = v
			}
		case "force-quantum":
			if v > 0 {
				q.Frames, q.Forced = v, true
			}
		}
	}
	return q, q.Frames > 0 && q.Rate > 0
}

// ServerQuantum asks PipeWire for its chunk. It is not ok where there is
// no PipeWire, or no pw-metadata to ask it with.
func ServerQuantum() (Quantum, bool) {
	bin, err := exec.LookPath("pw-metadata")
	if err != nil {
		return Quantum{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "-n", "settings").Output()
	if err != nil {
		return Quantum{}, false
	}
	return readQuantum(string(out))
}
