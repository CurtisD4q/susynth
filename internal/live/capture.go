package live

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/CurtisD4q/susynth/internal/journal"
)

// MovesCode writes the live moves in j made after seq as comments, which mark
// begins, that make them again (see Moves), timed from the bar the first move was in, so
// running them replays them from where the run starts. The moves are a
// track's level, filter and mute, the master's controls, and plug-in
// controls, whether made from the keys or a MIDI knob. A control that was
// swept (many moves close together, as a knob or a held key makes) is
// written as a glide to where it ended, not as every step on the way. It
// returns the code and the last move's number, or "" when there are none.
func MovesCode(j *journal.Journal, after uint64, bpm float64, mark string) (string, uint64) {
	if j == nil {
		return "", after
	}
	type move struct {
		seq  uint64
		beat float64
		v    float64
		text string // for a move that is not a number (mute)
	}
	// each thing moved, with its moves in order
	type lane struct {
		write func(v string, over float64) string
		moves []move
	}
	lanes := map[string]*lane{}
	var order []string
	add := func(key string, c journal.Command, v string, write func(v string, over float64) string) {
		l := lanes[key]
		if l == nil {
			l = &lane{write: write}
			lanes[key] = l
			order = append(order, key)
		}
		m := move{seq: c.Seq, beat: c.Beat, text: v}
		fmt.Sscanf(v, "%g", &m.v)
		l.moves = append(l.moves, m)
	}
	glide := func(over float64) string {
		if over <= 0 {
			return ""
		}
		return " over " + beats(over)
	}
	last := after
	for _, target := range j.Targets() {
		_, cmds := j.Replay(target)
		for _, c := range cmds {
			if c.Seq <= after || len(c.Args) == 0 {
				continue
			}
			switch kind, name, _ := strings.Cut(target, ":"); {
			case kind == "track" && strings.ContainsAny(name, " \t"):
				continue // not a chain's name
			case kind == "track" && c.Op == "level":
				add(target+"/level", c, c.Args[0], func(v string, over float64) string {
					return "level " + name + " " + v + glide(over)
				})
			case kind == "track" && c.Op == "filter":
				add(target+"/filter", c, c.Args[0], func(v string, over float64) string {
					if hz, err := strconv.ParseFloat(v, 64); err == nil && hz >= 100 {
						v = strconv.Itoa(int(math.Round(hz))) // a whole hertz is close enough
					}
					return "filter " + name + " " + v + glide(over)
				})
			case kind == "track" && c.Op == "mute":
				add(target+"/mute", c, c.Args[0], func(v string, _ float64) string {
					return "mute " + name + " " + v
				})
			case target == "master" && c.Op == "mixer" && len(c.Args) == 2:
				key := c.Args[0]
				add("master/"+key, c, c.Args[1], func(v string, over float64) string {
					return "mixer " + key + " " + v + glide(over)
				})
			case kind == "plugin" && c.Op == "set" && len(c.Args) == 2:
				control := c.Args[0]
				add(target+"/"+control, c, c.Args[1], func(v string, over float64) string {
					return fmt.Sprintf("set %q %q %s%s", name, control, v, glide(over))
				})
			default:
				continue // stop, solo and fades stay out: they belong to the show
			}
			last = max(last, c.Seq)
		}
	}
	if len(lanes) == 0 {
		return "", after
	}
	type line struct {
		beat float64
		seq  uint64
		text string
	}
	var lines []line
	first := math.Inf(1)
	n := 0
	for _, key := range order {
		l := lanes[key]
		sort.Slice(l.moves, func(a, b int) bool { return l.moves[a].seq < l.moves[b].seq })
		n += len(l.moves)
		for i := 0; i < len(l.moves); {
			// a sweep: moves no more than sweepGap beats apart
			end := i
			for end+1 < len(l.moves) && l.moves[end+1].beat-l.moves[end].beat <= sweepGap && l.moves[end+1].text != "on" && l.moves[end+1].text != "off" {
				end++
			}
			m := l.moves[i]
			first = math.Min(first, m.beat)
			if end-i < 2 { // a move or two: as they were
				lines = append(lines, line{m.beat, m.seq, l.write(m.text, 0)})
				i++
				continue
			}
			// where it started, then a glide to each place it turned round
			lines = append(lines, line{m.beat, m.seq, l.write(m.text, 0)})
			from := i
			for k := i + 1; k <= end; k++ {
				turned := k < end && (l.moves[k+1].v-l.moves[k].v)*(l.moves[k].v-l.moves[k-1].v) < 0
				if k == end || turned {
					a, b := l.moves[from], l.moves[k]
					if b.text != a.text { // a glide to where it already is says nothing
						lines = append(lines, line{a.beat, a.seq + 1, l.write(b.text, b.beat-a.beat)})
					}
					from = k
				}
			}
			i = end + 1
		}
	}
	sort.Slice(lines, func(a, b int) bool {
		if lines[a].beat != lines[b].beat {
			return lines[a].beat < lines[b].beat
		}
		return lines[a].seq < lines[b].seq
	})
	bar := math.Floor(first/4) * 4
	var b strings.Builder
	fmt.Fprintf(&b, "%s %d live move", mark, n)
	if n != 1 {
		b.WriteString("s")
	}
	b.WriteString(", written with Alt+w: they play again from the bar this runs on\n")
	for _, l := range lines {
		fmt.Fprintf(&b, "%s move %s %s\n", mark, beats(l.beat-bar), l.text)
	}
	_ = bpm // the moves are in beats: they keep their place at another tempo
	return b.String(), last
}

// sweepGap is how close together, in beats, moves of one control must be
// to count as one sweep of it.
const sweepGap = 0.5

// beats is a number of beats as a move is written: to a hundredth of a
// beat, finer than a hand can place one.
func beats(f float64) string {
	s := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", f), "0"), ".")
	if s == "" || s == "-0" {
		return "0"
	}
	return s
}
