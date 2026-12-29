package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/CurtisD4q/min-base/safefile"
	"github.com/CurtisD4q/susynth/internal/chosen"

	"github.com/CurtisD4q/susynth/internal/engine"
	"github.com/CurtisD4q/susynth/internal/instruments"
	"github.com/CurtisD4q/susynth/internal/live"
	"github.com/CurtisD4q/susynth/internal/midi"
	"github.com/CurtisD4q/susynth/internal/paths"
	"github.com/CurtisD4q/susynth/kit/score"
)

const portUsage = `usage: susynth import [-o OUT] song.mid|song.score     a set (OUT.glicol) or a score file (OUT.score) from it
       susynth export -o OUT set.glicol|song.score   a MIDI file (OUT.mid) or a score file (OUT.score) from it`

// importCmd makes a set of a MIDI file or a score file: on standard
// output, or in the file -o names, which it does not write over.
func importCmd(args []string) int {
	return port("import", args, []string{".mid", ".midi", score.Ext}, []string{chosen.Ending, score.Ext})
}

// exportCmd writes a set, or a score file, as a MIDI file or a score file.
func exportCmd(args []string) int {
	return port("export", args, append(chosen.Endings(), score.Ext), []string{".mid", score.Ext})
}

func port(what string, args, from, to []string) int {
	fs := flag.NewFlagSet(what, flag.ExitOnError)
	out := fs.String("o", "", "the file to write")
	fs.Usage = func() { fmt.Fprintln(stderr, portUsage) }
	fs.Parse(args)
	fail := func(err error) int {
		fmt.Fprintf(stderr, "susynth %s: %v\n", what, err)
		return 1
	}
	in := paths.Expand(fs.Arg(0))
	ext, outExt := strings.ToLower(filepath.Ext(in)), strings.ToLower(filepath.Ext(*out))
	if fs.NArg() != 1 || !contains(from, ext) || *out == "" && what == "export" {
		fs.Usage()
		return 2
	}
	if *out == "" {
		outExt = chosen.Ending
	} else if !contains(to, outExt) {
		return fail(fmt.Errorf("%s: the file to write ends in %s", *out, strings.Join(to, " or ")))
	}
	doc, song, said, err := readMusic(in, ext)
	if err != nil {
		return fail(err)
	}
	for _, s := range said {
		fmt.Fprintf(stderr, "note: %s\n", s)
	}
	var body []byte
	switch outExt {
	case score.Ext:
		body = []byte(doc.Text())
	case chosen.Ending:
		title := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
		writer, err := setWriter()
		if err != nil {
			return fail(err)
		}
		body = []byte(writer.FromDoc(doc, title, func(sfz string) bool { _, err := instruments.Resolve(sfz); return err == nil }))
	default:
		var b bytes.Buffer
		if err := midi.WriteSong(&b, song); err != nil {
			return fail(err)
		}
		body = b.Bytes()
	}
	if *out == "" {
		if _, err := os.Stdout.Write(body); err != nil {
			return fail(err)
		}
		return 0
	}
	path := paths.Expand(*out)
	if _, err := os.Stat(path); err == nil {
		return fail(fmt.Errorf("%s is there already, and is not written over: name another file", *out))
	}
	if err := safefile.Write(path, body, 0o644); err != nil {
		return fail(err)
	}
	notes := 0
	for _, p := range song.Parts {
		notes += len(p.Notes)
	}
	fmt.Fprintf(stdout, "wrote %s: %d part(s), %d notes\n", filepath.Base(path), len(song.Parts), notes)
	return 0
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// readMusic reads a song from a file: as a Doc, and as its notes.
func readMusic(path, ext string) (doc score.Doc, song score.Song, said []string, err error) {
	if chosen.IsSet("a" + ext) {
		if song, err = songOfSet(path); err != nil {
			return
		}
		doc, said, err = song.Tidy()
		return
	}
	f, err := paths.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, midi.MaxFile+1))
	if err != nil {
		return
	}
	if len(b) > midi.MaxFile {
		return doc, song, nil, errors.New("the file is larger than any song's")
	}
	if ext == score.Ext {
		if doc, err = score.ReadDoc(string(b)); err == nil {
			song, err = doc.Song()
		}
		return
	}
	if song, said, err = midi.ReadSMF(b); err != nil {
		return
	}
	song = song.SplitDrums()
	var more []string
	doc, more, err = song.Tidy()
	return doc, song, append(said, more...), err
}

// songOfSet plays a set, with no sound, for its notes: a song through
// once, or 16 bars of a set with no sections.
func songOfSet(path string) (score.Song, error) {
	code, ok := readSet(path)
	if !ok {
		return score.Song{}, errors.New("the set cannot be read")
	}
	bpm, ok := tempoOf(code)
	if !ok {
		bpm = live.DefaultBPM
	}
	out := score.Song{BPM: bpm}
	out.Num, out.Den = timeOf(code)
	bar := score.BarBeats(out.Num, out.Den)
	sections := songOf(code).Song
	seconds := 16 * bar * 60 / bpm
	if len(sections.Sections) > 0 {
		seconds = sections.Seconds(bpm)
	}
	// where each section begins, in seconds and in beats
	type mark struct{ at, beat, bpm float64 }
	marks := []mark{{0, 0, bpm}}
	at, beat := 0.0, 0.0
	for _, s := range sections.Sections {
		t := s.Tempo
		if t == 0 {
			t = bpm
		}
		marks = append(marks, mark{at, beat, t})
		out.Tempos = append(out.Tempos, score.Tempo{At: beat, BPM: t})
		at, beat = at+float64(s.Bars)*bar*60/t, beat+float64(s.Bars)*bar
	}
	played, order, notes, err := live.CollectIn(playing, engine.New(), paths.CacheDir(), code, seconds)
	for _, n := range notes {
		if n.Kind == "err" {
			return out, fmt.Errorf("line %d: %s", n.Line, n.Text)
		}
	}
	if err != nil {
		return out, err
	}
	printNotes(path, asItPlayed(notes))
	parts := map[string]*score.SongPart{}
	for _, p := range played {
		sec := float64(p.At) / engine.SampleRate
		if sec >= seconds-1e-4 {
			continue
		}
		m := marks[0]
		for _, x := range marks {
			if x.at <= sec+1e-4 {
				m = x
			}
		}
		sp := parts[p.Chain]
		if sp == nil {
			sp = &score.SongPart{Name: p.Chain, Program: -1}
			parts[p.Chain] = sp
		}
		n := score.Note{At: m.beat + (sec-m.at)*m.bpm/60, Pitch: int(math.Round(p.Note)), Len: p.Length * m.bpm / 60, Level: p.Level}
		if gm, ok := midi.DrumNote(p.Drum); ok {
			sp.Drum, n.Pitch, n.Len = "drum", gm, 0
		}
		if n.Pitch > 0 && n.Pitch < 128 {
			sp.Notes = append(sp.Notes, n)
		}
	}
	for _, name := range order {
		if p := parts[name]; p != nil {
			out.Parts = append(out.Parts, *p)
		}
	}
	if len(out.Parts) == 0 {
		return out, errors.New("the set plays no notes")
	}
	return out, nil
}
