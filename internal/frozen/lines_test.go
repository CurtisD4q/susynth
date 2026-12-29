package frozen

import (
	"bufio"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/fxhost"
	"github.com/CurtisD4q/susynth/internal/knocktest"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/langhelp"
	"github.com/CurtisD4q/susynth/kit/voicehelp"
)

// Each line that susynth and a helper say to each other, by its word and how many fields
// it has: as the pages have it, as today's kit has it, and as the kept helper has it. A word that
// is changed at both ends is as good as a change of both, and the frozen modules may never say it: so
// this goes by what is heard on the way, and by the tables of the pages, which are to have the same.

// said is a line as it is counted: "restart 3", or a greeting as it is.
func said(line string) string {
	f := strings.Split(line, "\t")
	if strings.HasPrefix(line, "hello ") {
		return line
	}
	return fmt.Sprint(f[0], " ", len(f)-1)
}

// heardLines are the lines that went by, of one kind of helper: "voices: susynth: restart 3".
type heardLines struct {
	sync.Mutex
	lines map[string]bool
}

func (h *heardLines) add(who, line string) {
	h.Lock()
	defer h.Unlock()
	h.lines[who+": "+said(line)] = true
}

func (h *heardLines) has(line string) bool {
	h.Lock()
	defer h.Unlock()
	return h.lines[line]
}

// wait waits until such a line has gone by.
func (h *heardLines) wait(t *testing.T, line string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !h.has(line); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Errorf("nobody says %q", line)
			return
		}
	}
}

// between starts a helper, and hears what goes to it and what comes from it.
func between(t *testing.T, program, kind, arg string, h *heardLines) (in io.WriteCloser, out io.Reader) {
	t.Helper()
	cmd := exec.Command(program, arg)
	to, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	from, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { to.Close(); cmd.Process.Kill(); cmd.Wait() })
	pass := func(who string, r io.Reader, w io.Writer) {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 64<<10), 32<<20)
		for sc.Scan() {
			h.add(kind+": "+who, sc.Text())
			io.WriteString(w, sc.Text()+"\n") // whoever has gone does not hear it
		}
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go pass("susynth", inR, to) // the helper's input stays open when susynth's end has given up
	go func() {
		pass("the helper", from, outW)
		outW.Close()
	}()
	return inW, outR
}

// all has susynth's end of each kind of helper say all that it can, to the helper
// at program, and that all that it can.
func all(t *testing.T, program string) []string {
	h := &heardLines{lines: map[string]bool{}}

	in, out := between(t, program, "a language", langhelp.Arg, h)
	l, err := langhelp.Talk(in, out, func() {}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	c, err := l.Open(t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Ask([]byte(`{"ask":"read","code":"lead:"}`), time.Minute); err != nil {
		t.Error(err)
	}
	if _, err := c.Ask([]byte(`{"ask":"read","code":"# stops"}`), time.Minute); err == nil {
		t.Error("a copy that says what is no answer goes on")
	}
	c.Close()
	h.wait(t, "a language: susynth: close 1")
	l.Stop()

	in, out = between(t, program, "voices", voicehelp.Arg, h)
	v, err := voicehelp.Talk(in, out, func() {}, time.Minute, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	p, err := v.Open(48000)
	if err != nil {
		t.Fatal(err)
	}
	h.wait(t, "voices: the helper: opened 1")
	taken := make(chan error, 1)
	if err := v.Hand("mine", &voicehelp.Sound{Rate: 48000, Left: make([]float32, 480)}, func(err error) { taken <- err }); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-taken:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("susynth does not hear that its sample was taken")
	}
	v.LetGo("mine")
	p.Restart(4800)
	note := func(voice string, at float64) []voicehelp.Note {
		return []voicehelp.Note{{Event: lang.Event{At: at, Kind: lang.EventNote, Voice: voice, Pitch: 60, Length: 0.1}}}
	}
	p.Give(note("nobody", 0.15), 1)
	into := [][]float32{make([]float32, 960)}
	for at := int64(4800); at < 43200; at += 480 {
		if !p.Render(at, 480, []int{0}, into, 10*time.Second) {
			t.Fatalf("frame %d is not made: %v", at, v.Err())
		}
	}
	p.Give(note("organ", 0.2), 1) // long gone
	h.wait(t, "voices: the helper: wrong 3")
	h.wait(t, "voices: the helper: late 2")
	p.Close()
	h.wait(t, "voices: susynth: close 1")
	// what susynth never gives cause for: it looks at both before
	io.WriteString(in, "open\t77\t1\t/nowhere\nsample\t78\tmine\t48000\t1\t480\t/nowhere\n")
	h.wait(t, "voices: the helper: refused 2")
	h.wait(t, "voices: the helper: untaken 2")
	v.End(fmt.Errorf("that is all"))

	// susynth's end of effects starts its helper itself: a script between hears it
	dir := t.TempDir()
	script := filepath.Join(dir, "between")
	if err := os.WriteFile(script, []byte(fmt.Sprintf("#!/bin/sh\ntee '%s/in' | '%s' | tee '%s/out'\n", dir, program, dir)), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := fxhost.Open(fxhost.Config{Path: script})
	if err != nil {
		t.Fatal(err)
	}
	u := f.New("test_gain", 48000, nil)
	if u == nil {
		t.Fatal("no effect is made")
	}
	u.Set(map[string]float64{"gain": 2})
	u.Process(make([]float32, 128), make([]float32, 128))
	fxhost.Free(u)
	for who, file := range map[string]string{"susynth": "in", "the helper": "out"} {
		last := map[string]string{"in": "free\t", "out": "names\t"}[file]
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			b, _ := os.ReadFile(filepath.Join(dir, file))
			if strings.Contains(string(b), last) || time.Now().After(end) {
				for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
					h.add("effects: "+who, line)
				}
				break
			}
		}
	}
	f.Close()
	h.Lock()
	defer h.Unlock()
	return slices.Sorted(maps.Keys(h.lines))
}

// onThePages are the lines as the tables of the pages have them.
func onThePages(t *testing.T) (lines []string) {
	t.Helper()
	row := regexp.MustCompile("^\\| `([^`]+)`(?: \\*([A-Z ]+)\\*)? \\|")
	for _, of := range []struct{ kind, page, from string }{
		{"a language", "lines.md", "\n## A language in a helper: the lines\n"}, {"effects", "lines.md", "\n## Effects: the lines and the memory\n"}, {"voices", "voices.md", "\n## The lines\n"},
	} {
		b, err := os.ReadFile(filepath.Join(knocktest.Root(), "docs", of.page))
		if err != nil {
			t.Fatal(err)
		}
		_, part, _ := strings.Cut(string(b), of.from)
		who := ""
		for _, l := range strings.Split(part, "\n") {
			switch {
			case strings.HasPrefix(l, "#"):
				who = "over"
			case strings.HasPrefix(l, "| The helper writes |") && who != "over":
				who = "the helper"
			case strings.HasPrefix(l, "| susynth writes |") && who != "over":
				who = "susynth"
			case !strings.HasPrefix(l, "|") && who != "over":
				who = ""
			}
			if m := row.FindStringSubmatch(l); m != nil && who != "" && who != "over" {
				line := m[1]
				if !strings.HasPrefix(line, "hello ") {
					line = fmt.Sprint(line, " ", len(strings.Fields(m[2])))
				}
				lines = append(lines, of.kind+": "+who+": "+line)
			}
		}
	}
	slices.Sort(lines)
	return lines
}

const linesFile = "every-line.txt"

// Every line of the pages is said, by today's kit and to today's kit; none is said that the pages
// have not; the kept helper hears and says the same; and all are what they were.
func TestEveryLineIsAsItWas(t *testing.T) {
	if !fxhost.Supported() {
		t.Skip("no memory two programs share")
	}
	pages := strings.Join(onThePages(t), "\n") + "\n"
	if strings.Count(pages, "\n") < 30 {
		t.Fatalf("the pages have\n%s", pages)
	}
	if writing {
		write(t, linesFile, []byte(pages))
	} else if b, err := os.ReadFile(filepath.Join(kept, linesFile)); err != nil || string(b) != pages {
		t.Errorf("the pages have other lines than were frozen (%v):\n%s\nand were\n%s", err, pages, b)
	}
	programs := map[string][]byte{"today's helper": helper(t, "")}
	if theirs := "helper-" + runtime.GOOS + "-" + runtime.GOARCH + ".gz"; !writing {
		if _, err := os.Stat(filepath.Join(kept, theirs)); err == nil {
			programs["the kept helper"] = gzipped(t, theirs)
		}
	}
	for what, b := range programs {
		t.Run(what, func(t *testing.T) {
			program := filepath.Join(t.TempDir(), "helper")
			if err := os.WriteFile(program, b, 0o755); err != nil {
				t.Fatal(err)
			}
			got := strings.Join(all(t, program), "\n") + "\n"
			if at := apart(got, pages); at != "" {
				t.Errorf("what is said is not what the pages have: %s\nall of it:\n%s", at, got)
			}
		})
	}
}
