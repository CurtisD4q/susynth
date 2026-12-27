package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/CurtisD4q/min-base/safefile"
	"github.com/CurtisD4q/susynth/internal/chosen"

	"github.com/CurtisD4q/susynth/internal/mcp"
	"github.com/CurtisD4q/susynth/internal/paths"
)

// mcpRead is what an agent is told before it calls anything.
const mcpRead = `susynth makes music from code. For a new song call start first, with what the user asked for: it says how to work, in about 2000 tokens, and is all you need to begin. ` +
	`A song is NAME.plan, what it is meant to be, and NAME.glicol, the code; they grow together. ` +
	`Write a loose plan, roll once, then call part once for each part: each call writes it, balances it and tells you what it did. ` +
	`Say in the plan only what the user said, and mark what you guess. Then hear, check and render. ` +
	`To go on with a song that is there, call status.`

// mcpCmd serves the program's tools to an AI agent.
func mcpCmd(args []string) int {
	fl := flag.NewFlagSet("mcp", flag.ExitOnError)
	dir := fl.String("dir", paths.SetsDir(), "the folder songs are read and written in, and no other")
	fl.Parse(args)
	if fl.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: susynth mcp [-dir FOLDER]")
		return 2
	}
	self, err := os.Executable()
	var d *songDir
	if err == nil {
		d, err = openSongs(paths.Expand(*dir), self)
	}
	if err != nil {
		fmt.Fprintln(stderr, "susynth mcp:", err)
		return 1
	}
	defer d.root.Close()
	fmt.Fprintf(stderr, "susynth mcp: songs are in %s; waiting for an agent on standard input\n", d.path)
	s := &mcp.Server{Name: "susynth", Version: version(), Read: mcpRead, Tools: d.tools()}
	if err := s.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(stderr, "susynth mcp:", err)
		return 1
	}
	return 0
}

// songDir is the one folder an agent works in.
type songDir struct {
	path string
	self string // this program, whose commands the tools are
	root *os.Root
}

func openSongs(dir, self string) (*songDir, error) {
	if _, err := paths.Ensure(dir); err != nil {
		return nil, err
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &songDir{dir, self, root}, nil
}

// file is where a name an agent gives is, and whether it is there. It is
// inside the folder, links followed, and ends as it should.
func (d *songDir) file(name string, ends ...string) (at string, there bool, err error) {
	if !filepath.IsLocal(name) || strings.ContainsAny(name, "\n\r\x00") {
		return "", false, fmt.Errorf("%q is not a name in the songs folder: give one like song.plan", name)
	}
	if !slices.Contains(ends, strings.ToLower(filepath.Ext(name))) {
		return "", false, fmt.Errorf("%q should end in %s", name, strings.Join(ends, " or "))
	}
	if folder := filepath.Dir(name); folder != "." {
		if st, err := d.root.Stat(folder); err != nil || !st.IsDir() {
			return "", false, fmt.Errorf("there is no folder %s in the songs folder", folder)
		}
	}
	st, err := d.root.Stat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if _, err := d.root.Lstat(name); err == nil {
			return "", false, fmt.Errorf("%s is a link to nothing", name)
		}
		return filepath.Join(d.path, name), false, nil
	case err != nil:
		return "", false, fmt.Errorf("%s cannot be opened from the songs folder", name)
	case !st.Mode().IsRegular():
		return "", false, fmt.Errorf("%s is not a file", name)
	}
	return filepath.Join(d.path, name), true, nil
}

// run is one of the program's own commands, and all it said.
func (d *songDir) run(ctx context.Context, args ...string) (string, bool) {
	return d.runWith(ctx, "", args...)
}

// runWith is run with something on the command's standard input.
func (d *songDir) runWith(ctx context.Context, in string, args ...string) (string, bool) {
	c := exec.CommandContext(ctx, d.self, args...)
	c.Dir = d.path
	// called off, it is told to stop as Ctrl+C tells it, so that a render
	// takes away what it has written; it is ended if it has not stopped
	// when WaitDelay is over
	c.Cancel = func() error {
		if err := c.Process.Signal(os.Interrupt); err != nil {
			return c.Process.Kill() // a system with no such signal
		}
		return nil
	}
	c.WaitDelay = 5 * time.Second
	var b bytes.Buffer
	c.Stdin = strings.NewReader(in)
	c.Stdout, c.Stderr = &b, &b
	err := c.Run()
	text := strings.ReplaceAll(b.String(), d.path+string(filepath.Separator), "")
	if err != nil && strings.TrimSpace(text) == "" {
		text = err.Error()
	}
	return clip(text), err != nil
}

// clip keeps an answer to what an agent can take in.
func clip(s string) string {
	const most = 60000
	if len(s) <= most {
		return s
	}
	return strings.ToValidUTF8(s[:most], "") + fmt.Sprintf("\n... and %d more characters", len(s)-most)
}

// written are the endings of the files an agent writes: plans and sets.
func written() []string { return append([]string{".plan"}, chosen.Endings()...) }

func (d *songDir) tools() []mcp.Tool {
	type args = map[string]any
	str := func(a args, k string) string { s, _ := a[k].(string); return s }
	yes := func(a args, k string) bool { b, _ := a[k].(bool); return b }
	song := mcp.Arg{Name: "song", Type: "string", Need: true, Does: "the set, in the songs folder: night.glicol"}
	planned := mcp.Arg{Name: "plan", Type: "string", Need: true, Does: "the plan, in the songs folder: night.plan"}
	sets := chosen.Endings()
	// on is a tool that is one command on one file that is there
	on := func(key string, ends []string, cmd func(args) []string) func(context.Context, args) (string, bool) {
		return func(ctx context.Context, a args) (string, bool) {
			at, there, err := d.file(str(a, key), ends...)
			if err == nil && !there {
				err = fmt.Errorf("there is no %s yet: songs lists what there is", str(a, key))
			}
			if err != nil {
				return err.Error(), true
			}
			return d.run(ctx, append(cmd(a), at)...)
		}
	}
	return []mcp.Tool{
		{Name: "start", Does: "Begin here for a new song: how to work, how a plan is written, and what tends to work in this song's style. Give what the user asked for, in their words.",
			Args: []mcp.Arg{{Name: "idea", Type: "string", Need: true, Does: "a dark drill song about the last train, with a glassy lead"}},
			Run:  func(ctx context.Context, a args) (string, bool) { return d.run(ctx, "start", " "+str(a, "idea")) }},
		{Name: "status", Does: "Where a song is: its sections and chords, which parts are in the code, what was wrong and what was last heard. For going on with a song without reading its files.", Args: []mcp.Arg{planned},
			Run: on("plan", []string{".plan"}, func(args) []string { return []string{"status"} })},
		{Name: "part", Changes: true, Destroys: true, Does: "Write one part, in one call: its lines go into the plan and the part into the code, at its level in the mix, and you are told what the song is like with it. Nothing is written if a line is wrong. Call it again to change a part: a line takes the place of the one that says the same, and one with nothing after its colon is taken out.",
			Args: []mcp.Arg{planned, {Name: "part", Type: "string", Need: true, Does: "its name: bass"},
				{Name: "lines", Type: "string", Need: true, Does: "as in a plan: \"sound: sine, high cut 700 Hz (guess: \\\"drill\\\")\\nrange: C1 to G2\\nrhythm: R _ _ 5\\nlength: 90%\". Lines after \"section hook\" are for that section (\"bass rhythm: ...\"), and \"motif NAME: ...\" is a tune. Empty writes it again as the plan has it"}},
			Run: func(ctx context.Context, a args) (string, bool) {
				at, there, err := d.file(str(a, "plan"), ".plan")
				if err == nil && !there {
					err = fmt.Errorf("there is no %s yet: write it first, loose", str(a, "plan"))
				}
				if err == nil {
					_, _, err = d.file(strings.TrimSuffix(str(a, "plan"), filepath.Ext(str(a, "plan")))+ending(), ending())
				}
				if err != nil {
					return err.Error(), true
				}
				return d.runWith(ctx, str(a, "lines"), "part", "--", at, str(a, "part"), "-")
			}},
		{Name: "guide", Does: "More than start says. topic agents is all the advice, for every style. topic plan is how a plan is written; topic set is every line a set can have; topic mixing is five steps to a clear mix.",
			Args: []mcp.Arg{{Name: "topic", Type: "string", OneOf: []string{"agents", "plan", "set", "mixing"}, Does: "agents if not said"}},
			Run: func(ctx context.Context, a args) (string, bool) {
				switch str(a, "topic") {
				case "plan":
					return d.run(ctx, "plan", "format")
				case "mixing":
					return d.run(ctx, "guide", "mixing")
				case "set":
					return d.run(ctx, "guide")
				}
				return d.run(ctx, "guide", "agents")
			}},
		{Name: "words", Does: "What each word for a sound, a mood or a style means in a plan, exactly. With no word, the whole dictionary.",
			Args: []mcp.Arg{{Name: "word", Type: "string", Does: "one word: glassy"}},
			Run: func(ctx context.Context, a args) (string, bool) {
				if w := strings.TrimLeft(str(a, "word"), "- "); w != "" {
					return d.run(ctx, "plan", "words", w)
				}
				return d.run(ctx, "plan", "words")
			}},
		{Name: "find_sound", Does: "Find a sound on this computer by what it is like, from measuring each: \"short metallic hit\", \"deep kick, not noisy\". Says how to name it in a plan and in a set. Words it does not understand are said back, not guessed at.",
			Args: []mcp.Arg{{Name: "want", Type: "string", Does: "what it is like, in plain words"}, {Name: "like", Type: "string", Does: "or: a sample, for those nearest to it"}, {Name: "count", Type: "integer", Does: "how many (8)"}},
			Run: func(ctx context.Context, a args) (string, bool) {
				n := 8
				if v, ok := a["count"].(float64); ok {
					n = max(1, min(100, int(v)))
				}
				c := []string{"find", "-n", strconv.Itoa(n)}
				if l := str(a, "like"); l != "" {
					return d.run(ctx, append(c, "-like="+l)...)
				}
				return d.run(ctx, append(c, "--", str(a, "want"))...)
			}},
		{Name: "plugins", Does: "The names of the plug-in instruments and effects installed here, or, with a name, one's presets and controls.",
			Args: []mcp.Arg{{Name: "name", Type: "string", Does: "one plug-in"}, {Name: "match", Type: "string", Does: "only what has this in its name: reverb, cutoff"}},
			Run: func(ctx context.Context, a args) (string, bool) {
				c := []string{"plugins", "-short"}
				if m := str(a, "match"); m != "" {
					c = append(c, "-match", m)
				}
				if n := strings.TrimLeft(str(a, "name"), "- "); n != "" {
					c = append(c, n)
				}
				return d.run(ctx, c...)
			}},
		{Name: "songs", Does: "What is in the songs folder: plans, sets and what was rendered.", Run: func(context.Context, args) (string, bool) { return d.list() }},
		{Name: "read", Does: "The text of a plan or a set.",
			Args: []mcp.Arg{{Name: "file", Type: "string", Need: true, Does: "night.plan or night.glicol"}},
			Run: func(_ context.Context, a args) (string, bool) {
				_, there, err := d.file(str(a, "file"), written()...)
				var b []byte
				if err == nil && !there {
					err = fmt.Errorf("there is no %s", str(a, "file"))
				}
				if err == nil {
					b, err = d.root.ReadFile(str(a, "file"))
				}
				if err != nil {
					return err.Error(), true
				}
				return clip(string(b)), false
			}},
		{Name: "write", Changes: true, Destroys: true, Does: "Write a whole plan or set. For a small change use edit. One that is there is only written over with over, and is kept beside it as NAME.1.",
			Args: []mcp.Arg{{Name: "file", Type: "string", Need: true, Does: "night.plan or night.glicol"}, {Name: "text", Type: "string", Need: true, Does: "all of it"}, {Name: "over", Type: "boolean", Does: "write over the one there"}},
			Run: func(_ context.Context, a args) (string, bool) {
				return d.write(str(a, "file"), str(a, "text"), yes(a, "over"))
			}},
		{Name: "edit", Changes: true, Destroys: true, Does: "Put new text in place of old in a plan or a set. The old text has to be in it exactly once.",
			Args: []mcp.Arg{{Name: "file", Type: "string", Need: true, Does: "night.plan or night.glicol"}, {Name: "old", Type: "string", Need: true, Does: "what is there now"}, {Name: "new", Type: "string", Need: true, Does: "what comes in its place; empty takes it out"}},
			Run: func(_ context.Context, a args) (string, bool) {
				return d.edit(str(a, "file"), str(a, "old"), str(a, "new"))
			}},
		{Name: "plan", Does: "Read a plan and say what is wrong or missing in it, each with its line and its fix, and what in it was guessed.", Args: []mcp.Arg{planned},
			Run: on("plan", []string{".plan"}, func(args) []string { return []string{"plan"} })},
		{Name: "roll", Changes: true, Does: "Let chance choose some of what a loose plan leaves open, to suit its style, and write it in. Once, before the parts are written. What the user asked for is never touched.",
			Args: []mcp.Arg{planned, {Name: "number", Type: "integer", Does: "the song's number, to roll the same again; any if not said"}},
			Run: on("plan", []string{".plan"}, func(a args) []string {
				if n, ok := a["number"].(float64); ok {
					return []string{"roll", "-w", "-song", strconv.Itoa(int(n))}
				}
				return []string{"roll", "-w"}
			})},
		{Name: "compose", Changes: true, Destroys: true, Does: "Write the whole of a finished plan as a set, at once. To make a song, use part instead.",
			Args: []mcp.Arg{planned, {Name: "over", Type: "boolean", Does: "write it again over the one there; the set as it was is kept beside it"}},
			Run: func(ctx context.Context, a args) (string, bool) {
				set := strings.TrimSuffix(str(a, "plan"), filepath.Ext(str(a, "plan"))) + ending()
				if _, _, err := d.file(set, ending()); err != nil { // a link out of the folder, say
					return err.Error(), true
				}
				c := []string{"compose"}
				if yes(a, "over") {
					c = append(c, "-over")
				}
				return on("plan", []string{".plan"}, func(args) []string { return c })(ctx, a)
			}},
		{Name: "hear", Does: "Listen to a set: how full each section is and where its sound sits, notes that clash, parts that hide each other, what never changes, and what is new since last time. Facts, not faults.",
			Args: []mcp.Arg{song, {Name: "section", Type: "string", Does: "this section alone, which is quicker"}, {Name: "all", Type: "boolean", Does: "everything found, not only the first ten"}},
			Run: on("song", sets, func(a args) []string {
				c := []string{"hear"}
				if s := str(a, "section"); s != "" {
					c = append(c, "-section="+s)
				}
				if yes(a, "all") {
					c = append(c, "-all")
				}
				return c
			})},
		{Name: "check", Does: "What is wrong in a set, each with its line. Nothing should be before it is rendered.", Args: []mcp.Arg{song},
			Run: on("song", sets, func(args) []string { return []string{"check"} })},
		{Name: "render", Changes: true, Destroys: true, Does: "Render the whole song to one sound file in the songs folder. It takes about a quarter as long as the song.",
			Args: []mcp.Arg{song, {Name: "out", Type: "string", Does: "the file: night.wav, .flac or .mp3; the song's name and .wav if not said"}, {Name: "loudness", Type: "integer", Does: "in LUFS: -14; as the set says if not said"}, {Name: "over", Type: "boolean", Does: "write over the file there"}},
			Run: func(ctx context.Context, a args) (string, bool) {
				out := str(a, "out")
				if out == "" {
					out = strings.TrimSuffix(str(a, "song"), filepath.Ext(str(a, "song"))) + ".wav"
				}
				to, there, err := d.file(out, ".wav", ".flac", ".mp3")
				if err == nil && there && !yes(a, "over") {
					err = fmt.Errorf("%s is there already: give another out, or over", out)
				}
				if err != nil {
					return err.Error(), true
				}
				return on("song", sets, func(args) []string {
					c := []string{"render", "-o", to}
					if n, ok := a["loudness"].(float64); ok {
						c = append(c, "-master="+strconv.Itoa(int(n)))
					}
					return c
				})(ctx, a)
			}},
	}
}

func (d *songDir) list() (string, bool) {
	var b strings.Builder
	shown := append(written(), ".wav", ".flac", ".mp3")
	n := 0
	err := fs.WalkDir(d.root.FS(), ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() && p != "." && (strings.HasPrefix(e.Name(), ".") || strings.Count(p, "/") > 2) {
			return fs.SkipDir
		}
		if !slices.Contains(shown, strings.ToLower(filepath.Ext(p))) {
			return nil
		}
		if n++; n <= 500 {
			if st, err := e.Info(); err == nil {
				fmt.Fprintf(&b, "%-40s %s\n", p, st.ModTime().Format("2006-01-02 15:04"))
			}
		}
		return nil
	})
	if err != nil {
		return err.Error(), true
	}
	if n > 500 {
		fmt.Fprintf(&b, "and %d more\n", n-500)
	}
	return cmp.Or(b.String(), "nothing yet"), false
}

func (d *songDir) write(name, text string, over bool) (string, bool) {
	at, there, err := d.file(name, written()...)
	if err != nil {
		return err.Error(), true
	}
	said := "wrote " + name
	if there {
		if !over {
			return name + " is there already: change it with edit, or write it with over", true
		}
		kept, err := keepBeside(at)
		if err != nil {
			return err.Error(), true
		}
		said += ", and kept the one before as " + filepath.Base(kept)
	}
	if err := safefile.Write(at, []byte(text), 0o644); err != nil {
		return err.Error(), true
	}
	return said, false
}

func (d *songDir) edit(name, old, text string) (string, bool) {
	at, there, err := d.file(name, written()...)
	if err == nil && !there {
		err = fmt.Errorf("there is no %s", name)
	}
	var b []byte
	if err == nil {
		b, err = d.root.ReadFile(name)
	}
	if err != nil {
		return err.Error(), true
	}
	if n := strings.Count(string(b), old); old == "" || n != 1 {
		return fmt.Sprintf("the old text is in %s %d times, and has to be there once: give more of what is round it", name, n), true
	}
	now := strings.Replace(string(b), old, text, 1)
	if err := safefile.Write(at, []byte(now), 0o644); err != nil {
		return err.Error(), true
	}
	return "changed " + name + " at line " + strconv.Itoa(1+strings.Count(now[:strings.Index(string(b), old)], "\n")), false
}
