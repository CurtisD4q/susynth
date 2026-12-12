package glicolvm

import (
	"regexp"
	"strconv"
	"strings"
)

// pan with a number (pan 0.5) is given to Glicol as a chain (pan ~p, with
// ~p: sig 0.5), which sounds the same. Glicol 0.13.4, which glicol.org and
// this program run, plays either; 0.13.5 fails outright on the number, so
// the chain keeps code playing on a newer engine too, and a message for the
// number (OSC, a MIDI knob) goes to the chain.
//
// pan must be the node (at the start, or after a space, a colon or >>, so
// not ~pan or \pan), and the number must be whole: followed by a space, >>
// or the end, so pan 1e3 is left for Glicol to refuse as it is.
var panNumber = regexp.MustCompile(`(^|[\s:>])pan(\s+)([-+]?(?:[0-9]+\.?[0-9]*|\.[0-9]+))(\s|>|$)`)

// A chain begins on a line that opens with its name and a colon.
var chainStart = regexp.MustCompile(`^\s*(~?[a-z][a-z0-9_]*)\s*:`)

// panAt is where a pan with a number was: its chain and node (counted from
// 0), so a message for that node's number can go to the chain made for it.
type panAt struct {
	chain string
	node  int
}

// portable gives code as the engine is to have it. Each pan with a number
// becomes pan with a chain of its own (~zpan1: sig 0.5), put after the last
// line, so every line stays where it was and so do the chains that are
// heard. Comments and code between backticks (meta, psynth) are left as
// they are. It also says which chain each rewritten pan's number is now in.
// Code with no such pan comes back as it is.
func portable(code string) (string, map[panAt]string) {
	if !strings.Contains(code, "pan") {
		return code, nil
	}
	lines := strings.Split(code, "\n")
	var made []string // "~name: sig value", in order
	moved := map[panAt]string{}
	inTick := false
	chain, nodes := "", 0 // the chain the line is in, and the >> met in it so far

	// rewrite does one stretch of code outside comments and backticks.
	rewrite := func(seg string) string {
		var b strings.Builder
		last := 0
		for _, m := range panNumber.FindAllStringSubmatchIndex(seg, -1) {
			at := panAt{chain, nodes + strings.Count(seg[:m[0]], ">>")}
			name := freeName(code, len(made)+1)
			made = append(made, "~"+name+": sig "+seg[m[6]:m[7]])
			if chain != "" {
				moved[at] = "~" + name
			}
			b.WriteString(seg[last:m[0]])
			b.WriteString(seg[m[2]:m[3]] + "pan" + seg[m[4]:m[5]] + "~" + name + seg[m[8]:m[9]])
			last = m[1]
		}
		b.WriteString(seg[last:])
		nodes += strings.Count(seg, ">>")
		return b.String()
	}

	for i, line := range lines {
		if !inTick {
			if m := chainStart.FindStringSubmatch(line); m != nil {
				chain, nodes = m[1], 0
			}
		}
		var out strings.Builder
		rest := line
		for rest != "" {
			if inTick {
				j := strings.IndexByte(rest, '`')
				if j < 0 {
					out.WriteString(rest)
					break
				}
				out.WriteString(rest[:j+1])
				rest, inTick = rest[j+1:], false
				continue
			}
			tick, com := strings.IndexByte(rest, '`'), strings.Index(rest, "//")
			if com >= 0 && (tick < 0 || com < tick) {
				out.WriteString(rewrite(rest[:com]) + rest[com:])
				break
			}
			if tick >= 0 {
				out.WriteString(rewrite(rest[:tick]) + "`")
				rest, inTick = rest[tick+1:], true
				continue
			}
			out.WriteString(rewrite(rest))
			break
		}
		lines[i] = out.String()
	}
	if len(made) == 0 {
		return code, nil
	}
	var b strings.Builder
	b.WriteString(strings.Join(lines, "\n"))
	if !strings.HasSuffix(code, "\n") {
		b.WriteByte('\n')
	}
	for _, m := range made {
		b.WriteString(m + "\n")
	}
	return b.String(), moved
}

// freeName is a chain name for the nth made chain that the code does not
// already use.
func freeName(code string, n int) string {
	for k := 0; ; k++ {
		name := "zpan" + strconv.Itoa(n)
		if k > 0 {
			name += "x" + strconv.Itoa(k)
		}
		if !strings.Contains(code, name) {
			return name
		}
	}
}
