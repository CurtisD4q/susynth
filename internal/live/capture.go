package live

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/susynth/susynth/internal/journal"
)

// MovesCode writes the live moves in j made after seq (level, filter and
// mute, from the keys) as code that makes them again: one at, timed from
// the bar the first move was in, so running it replays them from where the
// run starts (the next beat or bar). It returns the code and the last
// move's number, or "" when there are none.
func MovesCode(j *journal.Journal, after uint64, bpm float64) (string, uint64) {
	if j == nil {
		return "", after
	}
	type move struct {
		seq   uint64
		beat  float64
		op    string
		track string
		value string
	}
	var moves []move
	last := after
	for _, target := range j.Targets() {
		name, ok := strings.CutPrefix(target, "track:")
		if !ok {
			continue
		}
		_, cmds := j.Replay(target)
		for _, c := range cmds {
			if c.Seq <= after || len(c.Args) == 0 {
				continue
			}
			var v string
			switch c.Op {
			case "level", "filter":
				v = c.Args[0]
			case "mute":
				v = map[string]string{"on": "true", "off": "false"}[c.Args[0]]
			default:
				continue // stop, solo and fades stay out: they belong to the show
			}
			moves = append(moves, move{c.Seq, c.Beat, c.Op, name, v})
			last = max(last, c.Seq)
		}
	}
	if len(moves) == 0 {
		return "", after
	}
	sort.Slice(moves, func(a, b int) bool { return moves[a].seq < moves[b].seq })
	bar := math.Floor(moves[0].beat/4) * 4
	var times, ops []string
	for _, m := range moves {
		times = append(times, trim(m.beat-bar))
		ops = append(ops, fmt.Sprintf("[:%s, %q, %s]", m.op, m.track, m.value))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %d live move", len(moves))
	if len(moves) != 1 {
		b.WriteString("s")
	}
	b.WriteString(", written as code with Esc w: they play again from where this runs\n")
	b.WriteString("in_thread do\n")
	fmt.Fprintf(&b, "  use_bpm %s\n", trim(bpm))
	fmt.Fprintf(&b, "  at [%s],\n     [%s] do |m|\n", strings.Join(times, ", "), strings.Join(ops, ",\n      "))
	b.WriteString("    send(\"track_#{m[0]}\", m[1], m[2])\n  end\nend\n")
	return b.String(), last
}

func trim(f float64) string {
	s := fmt.Sprintf("%.3f", f)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-0" {
		return "0"
	}
	return s
}
