package langhost

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/internal/ahead"
	"github.com/CurtisD4q/susynth/internal/modhost"
	"github.com/CurtisD4q/susynth/internal/modules"
	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
)

var program string // the tests' helper

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "langhost")
	if err != nil {
		panic(err)
	}
	program = filepath.Join(dir, "helper")
	if b, err := exec.Command("go", "build", "-o", program, "./testdata/helper").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building the helper: %v\n%s", err, b)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

var module = modules.Module{Manifest: modules.Manifest{Name: "rounds", Kind: modules.KindLanguage, Extensions: []string{".rounds"}}}

// logs is what a Host said.
type logs struct {
	mu   sync.Mutex
	said []string
}

func (l *logs) log(text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.said = append(l.said, text)
}

// has waits for n things to be said, and gives them.
func (l *logs) has(t *testing.T, n int) []string {
	t.Helper()
	for range 500 {
		l.mu.Lock()
		said := append([]string(nil), l.said...)
		l.mu.Unlock()
		if len(said) >= n {
			return said
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("less than %d things were said", n)
	return nil
}

// host is a Host of the tests' helper, how often it was started, and what it
// said.
func host(t *testing.T) (*Host, *atomic.Int32, *logs) {
	t.Helper()
	starts, said := new(atomic.Int32), &logs{}
	h := New(Config{Name: "the rounds module's language", Log: said.log, Program: func() (string, error) {
		starts.Add(1)
		return program, nil
	}})
	t.Cleanup(h.Close)
	return h, starts, said
}

func reader(t *testing.T, h *Host, answer time.Duration) *modhost.Reader {
	t.Helper()
	r, err := modhost.OpenBeside(module, h, modhost.Options{Answer: answer})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// playing opens a copy that plays.
func playing(h *Host, answer time.Duration) (*modhost.Reader, lang.NotePlayer, error) {
	r, err := modhost.OpenBeside(module, h, modhost.Options{Answer: answer, Once: true})
	if err != nil {
		return nil, nil, err
	}
	np, err := modhost.Notes(r)
	return r, np, err
}

type both struct {
	lang.Reader
	lang.NotePlayer
	close func() error
}

func (b both) Close() error { return b.close() }

// A language in a helper is the language: it reads as it does in Go, and gives
// the same notes however it is asked for them.
func TestALanguageInAHelperIsTheSameLanguage(t *testing.T) {
	h, starts, _ := host(t)
	r := reader(t, h, 0)
	defer r.Close()
	if !reflect.DeepEqual(r.Describe().Words, rounds.New().Describe().Words) {
		t.Errorf("it says of itself %+v", r.Describe())
	}
	for _, s := range langtest.Rounds {
		for _, code := range []string{s.Code, s.Change, s.Wrong} {
			got, want := r.Read(code), rounds.New().Read(code)
			if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", want) {
				t.Errorf("%s: read as\n%+v, want\n%+v", s.Name, got, want)
			}
		}
	}
	langtest.CheckNotes(t, func() (lang.Reader, error) {
		r, np, err := playing(h, 0)
		if err != nil {
			return nil, err
		}
		return both{r, np, r.Close}, nil
	}, langtest.Rounds...)
	if starts.Load() != 1 {
		t.Errorf("the helper was started %d times", starts.Load())
	}
}

const (
	set  = "tempo 120\nlead:\n play 60 for 0.1\n rest 0.5"
	most = 300 * time.Millisecond
)

// good is that the reader reads.
func good(t *testing.T, r *modhost.Reader, code string) {
	t.Helper()
	if got := r.Read(code); len(got.Mistakes) != 0 || len(got.Parts) != 1 {
		t.Errorf("%q is read as %+v", code, got)
	}
}

// A text that a helper hangs, freezes or ends on is answered with a mistake, in
// time. The next text is read, by the helper started again where it is gone, and
// that one is not asked about again.
func TestAHelperThatStopsOnAText(t *testing.T) {
	for _, x := range []struct {
		word   string
		starts int32 // of the helper, with the next text's
		said   string
	}{
		{"SLOW", 1, "no answer in 300ms"},
		{"HANG", 2, "it did not answer in 1.3s"},
		{"FREEZE", 2, "it did not answer in 1.3s"},
		// one that ends is asked once more, as it may not be this that ended it
		{"DIE", 3, "it ended"},
		{"PANIC", 3, "it ended"},
		{"HALF", 3, "none of susynth-lang's"},
	} {
		t.Run(x.word, func(t *testing.T) {
			t.Parallel()
			h, starts, _ := host(t)
			r := reader(t, h, most)
			good(t, r, set)
			bad, start := set+"\n# "+x.word, time.Now()
			got := r.Read(bad)
			if len(got.Mistakes) != 1 || !strings.Contains(got.Mistakes[0].Text, "the rounds module's reader gave no answer: it stopped (") || !strings.Contains(got.Mistakes[0].Text, x.said) {
				t.Errorf("%+v, want %s", got, x.said)
			}
			if took := time.Since(start); took > 10*time.Second {
				t.Errorf("answered after %v", took)
			}
			good(t, r, set+"\n")
			start = time.Now()
			if again := r.Read(bad); len(again.Mistakes) != 1 || !strings.Contains(again.Mistakes[0].Text, "stopped on this text before") || time.Since(start) > 100*time.Millisecond {
				t.Errorf("the same text: %+v", again)
			}
			good(t, r, set+"\n\n")
			if starts.Load() != x.starts {
				t.Errorf("the helper was started %d times, want %d", starts.Load(), x.starts)
			}
		})
	}
}

// One that goes on stopping is left for some minutes, as a reader in the sandbox
// is.
func TestAHelperThatGoesOnStoppingIsLeft(t *testing.T) {
	h, _, _ := host(t)
	r := reader(t, h, 50*time.Millisecond)
	for i := range 6 {
		r.Read(fmt.Sprintf("# SLOW %d", i))
	}
	if got := r.Read(set); len(got.Mistakes) != 1 || !strings.Contains(got.Mistakes[0].Text, "asked again in some minutes") {
		t.Errorf("%+v", got)
	}
}

// A set that plays and ends the helper is not the fault of the text the editor
// asks about, which is read as if nothing had been.
func TestAnotherCopyEndsTheHelper(t *testing.T) {
	h, starts, said := host(t)
	r := reader(t, h, 2*time.Second)
	_, np, err := playing(h, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := np.Run(lang.Run{Code: set + "\n# DIE"}); err == nil {
		t.Error("it is not told that the helper ended")
	}
	if _, err := np.Until(1, 0); err == nil {
		t.Error("a copy that plays is asked again, of a language that has not its set")
	}
	good(t, r, set)
	if starts.Load() != 2 {
		t.Errorf("the helper was started %d times", starts.Load())
	}
	if got := said.has(t, 1); got[0] != "the rounds module's language stopped, and is started again when it is next asked: the helper is gone: it ended (no more [31m of this)" {
		t.Errorf("it said %q", got)
	}
}

// player has a set play through internal/ahead, with a helper, and gives a
// function that renders a stretch of it and counts the notes.
func player(t *testing.T, h *Host, limit time.Duration) (*ahead.Player, func(seconds float64) int) {
	t.Helper()
	p, err := ahead.Engine(func() (lang.NotePlayer, io.Closer, error) {
		r, np, err := playing(h, limit)
		return np, r, err
	}, ahead.Options{Limit: limit}).Start(lang.Options{SampleRate: 48000})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p.(*ahead.Player), func(seconds float64) (notes int) {
		for range int(seconds * 100) {
			b, err := p.Render(480)
			if err != nil {
				t.Fatal(err)
			}
			notes += len(b.Notes)
			time.Sleep(10 * time.Millisecond)
		}
		return notes
	}
}

// The helper is killed as a set plays: the set plays on, by one started again.
func TestTheHelperIsKilledAsASetPlays(t *testing.T) {
	h, starts, _ := host(t)
	p, render := player(t, h, 2*time.Second)
	if err := p.Update(set); err != nil {
		t.Fatal(err)
	}
	if n := render(1); n < 3 {
		t.Fatalf("%d notes in a second", n)
	}
	h.mu.Lock()
	l := h.line
	h.mu.Unlock()
	l.Stop()
	if n := render(2); n < 5 {
		t.Errorf("%d notes in two seconds after it", n)
	}
	if c := p.Counts(); c.Hung != 1 || c.Stopped || starts.Load() != 2 {
		t.Errorf("%+v, and the helper was started %d times", c, starts.Load())
	}
}

// A set that hangs its language, or ends the helper, as it plays, each time it
// is run: it is left stopped, and said, and rendering never waits for it.
func TestASetThatStopsTheHelperAsItPlays(t *testing.T) {
	for _, word := range []string{"SLOW", "HANG", "FREEZE", "DIE"} {
		t.Run(word, func(t *testing.T) {
			t.Parallel()
			h, _, _ := host(t)
			p, _ := player(t, h, most)
			if err := p.Update(set + "\n# LATER " + word); err != nil {
				t.Fatal(err)
			}
			longest, stop := time.Duration(0), time.Now().Add(20*time.Second)
			for !p.Counts().Stopped && time.Now().Before(stop) {
				start := time.Now()
				p.Render(480)
				longest = max(longest, time.Since(start))
				time.Sleep(10 * time.Millisecond)
			}
			said := p.Said()
			if c := p.Counts(); c.Hung != 3 || !c.Stopped || len(said) == 0 || !strings.Contains(said[len(said)-1].Text, "3 times running, and is stopped") {
				t.Errorf("%+v, and it said %+v", c, said)
			}
			if longest > 100*time.Millisecond {
				t.Errorf("a block took %v", longest)
			}
			if err := p.Update(set); err != nil { // and another set plays
				t.Errorf("after it: %v", err)
			}
		})
	}
}

// Closing ends a helper that is frozen, at once, and it is not started again.
func TestClosingAFrozenHelper(t *testing.T) {
	h, starts, said := host(t)
	r := reader(t, h, time.Minute)
	got := make(chan lang.Reading, 1)
	go func() { got <- r.Read("# FREEZE") }()
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	h.Close()
	if took := time.Since(start); took > 50*time.Millisecond {
		t.Errorf("closing it took %v", took)
	}
	select {
	case x := <-got:
		if len(x.Mistakes) != 1 {
			t.Errorf("%+v", x)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("who asked still waits")
	}
	if _, err := h.Open("", time.Second); !errors.Is(err, errClosed) {
		t.Errorf("closed, it opens a copy: %v", err)
	}
	if starts.Load() != 1 || len(said.said) != 0 {
		t.Errorf("started %d times, and it said %q", starts.Load(), said.said)
	}
}

// A copy that is closed as its language is at a question is closed at once, and the helper, which
// gives up when it is told to, goes on for the others: past the time that the question had.
func TestClosingACopyAtAQuestion(t *testing.T) {
	h, starts, _ := host(t)
	const has = 2 * time.Second
	r, other := reader(t, h, has), reader(t, h, time.Minute)
	got := make(chan lang.Reading, 1)
	go func() { got <- r.Read("# SLOW") }()
	time.Sleep(300 * time.Millisecond)
	start := time.Now()
	r.Close()
	if took := time.Since(start); took > time.Second {
		t.Errorf("closing it took %v", took)
	}
	if x := <-got; len(x.Mistakes) != 1 {
		t.Errorf("%+v", x)
	}
	time.Sleep(has + 2*time.Second)
	good(t, other, "tempo 96\n\nlead:\n  play 60\n  rest 1\n")
	if starts.Load() != 1 {
		t.Errorf("the helper was started %d times", starts.Load())
	}
}

// Where there is no helper, or what there is is none, that is said, and tried
// again when it is next asked for.
func TestAHelperThatDoesNotStart(t *testing.T) {
	path, why := "", errors.New("its file has changed")
	h := New(Config{Name: "it", Program: func() (string, error) { return path, why }})
	defer h.Close()
	for _, x := range []struct {
		path string
		why  error
		want string
	}{
		{"", why, "it does not start: its file has changed"},
		{filepath.Join(t.TempDir(), "none"), nil, "no such file"},
		{"/bin/echo", nil, `it does not start: the helper is gone: it greets with "language"`},
	} {
		path, why = x.path, x.why
		if _, err := h.Open("", time.Second); err == nil || !strings.Contains(err.Error(), x.want) {
			t.Errorf("%v, want %s", err, x.want)
		}
	}
	path = program
	if _, err := h.Open("", time.Second); err != nil {
		t.Error(err)
	}
}
