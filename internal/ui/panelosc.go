package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/susynth/susynth-glicol/internal/glicol"
	"github.com/susynth/susynth-glicol/internal/score"
)

// What the panels do by a key, a script or another program on this
// computer can ask for by OSC (with OSC in on, in Settings), or from a
// shell with susynth-glicol send. Each writes the same line of the set
// the panel's key writes, as one edit, and is heard as a change is:
//
//	/chain/bass/gain 4                    its gain, in dB (0 takes the line out)
//	/chain/bass/plays sfz piano           what plays its notes (own: Glicol's own sound)
//	/chain/bass/through reverb mix 0.2    an effect, after its others
//	/chain/bass/bypass reverb             that effect goes by, or comes back
//	/chain/bass/send hall 0.3             how much of it goes to a bus (0: none)
//	/chain/bass/duck kick 0.5             it makes room for a chain (off: no longer)
//	/chain/bass/arp up 16ths              its arpeggio (off)
//	/chain/bass/strum 20                  milliseconds between a chord's notes (0: off)
//	/chain/bass/follows roots             roots, chords or tones of the chords (off)
//	/chain/bass/slide 0.1                 beats each note glides (0: off)
//	/chain/bass/step 3 43                 its third step plays note 43 (0: a rest)
//	/song/bpm 122
//	/song/time 3/4
//	/song/chords Gm Eb Cm D               everywhere; /song/chords/chorus Cm D in a section (off)
//	/song/drummer trap, busy 0.7          everywhere; /song/drummer/verse … in a section (off)
//	/sample/guitar/fit 8 beats to 16ths   as a fit line reads after the name (off)
//	/sample/guitar/slices chop            the chain chop plays its slices
//
// What cannot be done is said in the log, as a mistake in the code is.

// panelOSC takes an OSC message for the panels, and reports whether it
// was one. It comes in on the listener's thread: the set is changed by
// the pages, between frames.
func (a *App) panelOSC(addr string, args []string) bool {
	parts := strings.Split(strings.Trim(addr, "/"), "/")
	if len(parts) < 2 || (parts[0] != "chain" && parts[0] != "song" && parts[0] != "sample") {
		return false
	}
	text := strings.TrimSpace(strings.Join(args, " "))
	a.do(func() {
		if why := a.panelDo(parts, args, text); why != "" {
			a.say("OSC "+addr+": "+why, true)
		}
	})
	return true
}

func isOff(text string) bool { return text == "" || text == "off" || text == "none" || text == "0" }

// panelDo does what a panel message asks; why is what stopped it.
func (a *App) panelDo(parts, args []string, text string) (why string) {
	set := glicol.Parse(a.ed.Text())
	number := func(i int) (float64, bool) {
		if i >= len(args) {
			return 0, false
		}
		v, err := strconv.ParseFloat(args[i], 64)
		return v, err == nil
	}
	// a line of the score, as the set would read it
	rule := func(line string, kind score.Kind) bool {
		r, ok := score.ReadLine(score.Line{Text: line})
		return ok && r.Err == "" && r.Kind == kind
	}
	switch parts[0] {
	case "song":
		l := set.SongLook()
		where := ""
		if len(parts) == 3 {
			if where = parts[2]; set.Song.Index(where) < 0 {
				return "the song has no section called " + where
			}
		}
		switch {
		case parts[1] == "bpm" && len(parts) == 2:
			v, ok := number(0)
			if !ok || v < 20 || v > 400 {
				return "a tempo is from 20 to 400"
			}
			a.spSetTempo(l, v)
		case parts[1] == "time" && len(parts) == 2:
			a.spSetTime(l, text)
		case parts[1] == "chords":
			if isOff(text) {
				text = ""
			} else if !rule("chords "+text, score.KindChords) {
				return score.HowChords
			}
			a.spSetChords(l, where, text)
		case parts[1] == "drummer":
			if isOff(text) {
				a.spSetDrummer(l, where, "", 0, 0)
				return ""
			}
			r, ok := score.ReadLine(score.Line{Text: "drummer " + text})
			if !ok || r.Err != "" || r.Kind != score.KindDrummer {
				return score.HowDrummer()
			}
			a.spSetDrummer(l, where, r.How, r.Busy, r.Fill)
		default:
			return "the song takes bpm, time, chords and drummer"
		}
		return ""
	case "sample":
		if len(parts) != 3 {
			return "a sample takes /sample/NAME/fit and /sample/NAME/slices"
		}
		name := parts[1]
		var row smpRow
		for _, r := range sampleRows(set) {
			if r.name == name {
				row = r
			}
		}
		if row.name == "" {
			return "the set has no sample called " + name
		}
		switch parts[2] {
		case "fit":
			if isOff(text) {
				a.smpFit(row, nil, "as it is, not fitted")
				return ""
			}
			f, ok := score.ReadFit("fit \\" + name + " " + text)
			if !ok {
				return "a fit reads 8 beats, then tones, then to 16ths"
			}
			a.smpFit(row, &f, text)
		case "slices":
			if !set.Hears(text) {
				return "there is no chain called " + text
			}
			rw := a.rewriting()
			l := rw.Set().Look(text)
			have := 0
			if l.Plays != nil {
				have = l.Plays.Line
			}
			rw.PutLine(have, text, text+" plays slices of \\"+name)
			a.arranged(rw, nil, text+" plays the slices of \\"+name)
		default:
			return "a sample takes fit and slices"
		}
		return ""
	}
	if len(parts) != 3 {
		return "a chain takes /chain/NAME/gain, plays, through, bypass, send, duck, arp, strum, follows, slide and step"
	}
	name := parts[1]
	if !set.Hears(name) {
		return "there is no chain called " + name
	}
	l := set.Look(name)
	switch parts[2] {
	case "gain":
		v, ok := number(0)
		if !ok || v < -glicol.GainLimit || v > glicol.GainLimit {
			return "a gain is from -24 to 24 dB"
		}
		a.cpSetLevel(l, v)
	case "plays":
		if isOff(text) || text == "own" {
			text = ""
		}
		a.cpSetSound(l, text)
	case "through":
		if text == "" {
			return "through what?"
		}
		a.cpPut(l, 0, name+" through "+text, "through "+text)
	case "bypass":
		for _, u := range l.FX {
			if strings.EqualFold(u.Name, text) {
				rw := a.rewriting()
				rw.BypassFX(u)
				a.arranged(rw, nil, name+": "+u.Name+map[bool]string{true: " is back", false: " is bypassed"}[u.Off])
				return ""
			}
		}
		return name + " goes through no effect called " + text
	case "send":
		v, ok := number(1)
		if len(args) != 2 || !ok || v < 0 || v > 1 {
			return "a send is a bus and a level from 0 to 1"
		}
		if !hasBus(set, args[0]) {
			return "there is no bus called " + args[0]
		}
		a.cpSetSend(l, args[0], v)
	case "duck":
		if isOff(text) {
			a.cpSetDuck(l, "", 0)
			return ""
		}
		amount := 0.5
		if v, ok := number(1); ok {
			amount = v
		}
		if !set.Hears(args[0]) || args[0] == name || amount <= 0 || amount > 1 {
			return "a duck is another chain, and an amount up to 1"
		}
		a.cpSetDuck(l, args[0], amount)
	case "arp", "follows":
		kind, have := score.KindArp, ruleLine(l.Arp)
		if parts[2] == "follows" {
			kind, have = score.KindFollow, ruleLine(l.Follow)
		}
		line := ""
		if !isOff(text) {
			if line = name + " " + parts[2] + " " + text; !rule(line, kind) {
				return map[bool]string{true: score.HowArp, false: score.HowFollow}[kind == score.KindArp]
			}
		}
		a.cpPut(l, have, line, strings.TrimPrefix(parts[2]+" "+text, " "))
	case "strum":
		v, ok := number(0)
		if !ok || v < 0 || v > 200 {
			return "a strum is from 1 to 200 ms, or 0 for none"
		}
		how := "up"
		if len(args) > 1 {
			how = args[1]
		}
		a.cpSetStrum(l, v, how)
	case "slide":
		v, ok := number(0)
		if !ok || v < 0 || v > 4 {
			return "a slide is up to 4 beats, or 0 for none"
		}
		a.cpSetSlide(l, v)
	case "step":
		n, ok := number(0)
		note, ok2 := number(1)
		g := set.Grid(name)
		switch {
		case !ok || !ok2 || len(args) != 2 || note < 0 || note > 127 || n != float64(int(n)) || note != float64(int(note)):
			return "a step is its number, from 1, and a note (0: a rest)"
		case g.Why != "":
			return name + "'s steps are locked: " + g.Why
		case n < 1 || int(n) > len(g.Cells):
			return fmt.Sprintf("%s has %d steps", name, len(g.Cells))
		}
		word := "_"
		if note > 0 {
			word = strconv.Itoa(int(note))
		}
		rw := a.rewriting()
		if !rw.SetCell(g, int(n)-1, word) {
			return fmt.Sprintf("step %d of %s is several notes: change it in the code", int(n), name)
		}
		a.arranged(rw, nil, fmt.Sprintf("%s step %d: %s", name, int(n), word))
	default:
		return "a chain takes gain, plays, through, bypass, send, duck, arp, strum, follows, slide and step"
	}
	return ""
}

func hasBus(set *glicol.Set, name string) bool {
	for _, b := range set.Buses {
		if b.Name == name {
			return true
		}
	}
	return false
}
