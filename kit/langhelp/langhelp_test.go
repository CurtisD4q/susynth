package langhelp

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CurtisD4q/susynth/kit/example/rounds"
	"github.com/CurtisD4q/susynth/kit/lang"
	"github.com/CurtisD4q/susynth/kit/lang/langtest"
	"github.com/CurtisD4q/susynth/kit/modwire"
)

// The test program is also a helper that reads nothing, as a program of its
// own, for the test that needs one.
func TestMain(m *testing.M) {
	if os.Getenv("LANGHELP_READS_NOTHING") != "" {
		fmt.Println(hello())
		time.Sleep(time.Hour)
	}
	os.Exit(m.Run())
}

// inGo is a language in Go as a helper has it. Beyond what its reader answers,
// a few questions have it do what a language might.
type inGo struct {
	r      lang.Reader
	closed *atomic.Int32
}

func (l inGo) Ask(ctx context.Context, q []byte) ([]byte, error) {
	switch string(q) {
	case "lines":
		return []byte("{}\nanswer\t1\t2\t{}"), nil
	case "return":
		return []byte("{}\r"), nil
	case "nothing":
		return nil, nil
	case "large":
		return make([]byte, MostAnswer+1), nil
	case "fail":
		return nil, errors.New("it\nfell\tover")
	case "hang":
		<-ctx.Done()
		return nil, ctx.Err()
	case "hang for good":
		select {}
	}
	return modwire.Reply(l.r, q), nil
}

func (l inGo) Close() { l.closed.Add(1) }

// talk is a Line to a helper that is a function here, and how often it was
// killed.
func talk(t *testing.T, helper func(in io.Reader, out io.Writer)) (*Line, *atomic.Int32, error) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	var killed atomic.Int32
	go func() {
		helper(inR, outW)
		outW.Close()
		inR.Close()
	}()
	l, err := Talk(inW, outR, func() {
		killed.Add(1)
		inR.Close()
		outW.Close()
	}, 5*time.Second)
	if l != nil {
		t.Cleanup(l.Stop)
	}
	return l, &killed, err
}

// real is a Line to Serve with the kit's language that gives notes.
func real(t *testing.T) (*Line, *atomic.Int32) {
	t.Helper()
	var closed atomic.Int32
	l, _, err := talk(t, func(in io.Reader, out io.Writer) {
		Serve(func(context.Context, string) (Language, error) { return inGo{rounds.New(), &closed}, nil }, in, out)
	})
	if err != nil {
		t.Fatal(err)
	}
	return l, &closed
}

func opened(t *testing.T, l *Line) *Copy {
	t.Helper()
	c, err := l.Open("", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

const describe = `{"ask":"describe"}`

// answers is that a copy answers.
func answers(t *testing.T, c *Copy) {
	t.Helper()
	if a, err := c.Ask([]byte(describe), 5*time.Second); err != nil || !strings.Contains(string(a), `"rounds"`) {
		t.Errorf("it does not answer: %.80s (%v)", a, err)
	}
}

// A language gives the same notes over the line, however it is asked for them,
// as it does without it: langtest holds both to the same.
func TestTheSameNotesOverTheLine(t *testing.T) {
	l, closed := real(t)
	n := int32(0)
	langtest.CheckNotes(t, func() (lang.Reader, error) {
		c, err := l.Open("", 5*time.Second)
		n++
		return player{modwire.Asked{Ask: modwire.Asker(func(q []byte) ([]byte, error) { return c.Ask(q, 5*time.Second) })}, c}, err
	}, langtest.Rounds...)
	for range 100 {
		if closed.Load() == n {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if n < 10 || closed.Load() != n {
		t.Errorf("%d copies were opened, and %d closed", n, closed.Load())
	}
}

type player struct {
	modwire.Asked
	c *Copy
}

func (p player) Close() error { p.c.Close(); return nil }

// An answer that is not one line, or is none, does not leave the helper. The
// copy that gave it is stopped, and the others are not.
func TestAnAnswerIsOneLine(t *testing.T) {
	l, closed := real(t)
	other := opened(t, l)
	for i, x := range []struct{ ask, want string }{
		{"lines", "its answer is not one line"},
		{"return", "its answer is not one line"},
		{"nothing", "it gave no answer"},
		{"large", "its answer is too large"},
		{"fail", "it fell over"},
	} {
		c := opened(t, l)
		answers(t, c)
		_, err := c.Ask([]byte(x.ask), 10*time.Second)
		var s *Stopped
		if !errors.As(err, &s) || s.Why != x.want {
			t.Errorf("%s: %v, want %s", x.ask, err, x.want)
		}
		if _, again := c.Ask([]byte(describe), time.Second); again != err {
			t.Errorf("%s: asked again: %v", x.ask, again)
		}
		if closed.Load() != int32(i+1) {
			t.Errorf("%s: it was not closed", x.ask)
		}
		answers(t, other)
	}
	if l.Err() != nil {
		t.Errorf("the helper: %v", l.Err())
	}
}

// A copy that hangs is stopped at the time it has, and the others answer
// meanwhile. Another is opened at once.
func TestACopyThatHangs(t *testing.T) {
	l, _ := real(t)
	c, other := opened(t, l), opened(t, l)
	start := time.Now()
	got := make(chan error, 1)
	go func() {
		_, err := c.Ask([]byte("hang"), 500*time.Millisecond)
		got <- err
	}()
	for n := 0; ; n++ {
		select {
		case err := <-got:
			if err == nil || err.Error() != "no answer in 500ms" || time.Since(start) < 500*time.Millisecond || n < 10 {
				t.Errorf("%v after %v, with %d answers of the other", err, time.Since(start), n)
			}
			answers(t, opened(t, l))
			return
		default:
			answers(t, other)
		}
	}
}

// One that cannot be stopped costs the whole helper, Grace later.
func TestACopyThatCannotBeStopped(t *testing.T) {
	l, _ := real(t)
	c, other := opened(t, l), opened(t, l)
	start := time.Now()
	_, err := c.Ask([]byte("hang for good"), 100*time.Millisecond)
	if took := time.Since(start); !errors.Is(err, ErrGone) || err.Error() != "the helper is gone: it did not answer in 1.1s" || took < 100*time.Millisecond+Grace || took > 5*time.Second {
		t.Errorf("%v after %v", err, took)
	}
	if _, err := other.Ask([]byte(describe), time.Second); !errors.Is(err, ErrGone) {
		t.Errorf("another copy: %v", err)
	}
	if _, err := l.Open("", time.Second); !errors.Is(err, ErrGone) {
		t.Errorf("a new copy: %v", err)
	}
}

// A copy closed as it works is let go, its answer is nobody's, and the helper
// goes on.
func TestACopyClosedAsItIsAsked(t *testing.T) {
	l, closed := real(t)
	for range 200 {
		c := opened(t, l)
		got := make(chan error, 1)
		go func() {
			_, err := c.Ask([]byte(describe), 5*time.Second)
			got <- err
		}()
		c.Close()
		c.Close()
		if err := <-got; err != nil && err != ErrClosed {
			t.Fatal(err)
		}
	}
	c := opened(t, l)
	go func() {
		time.Sleep(50 * time.Millisecond)
		c.Close()
	}()
	if _, err := c.Ask([]byte("hang"), time.Minute); err != ErrClosed {
		t.Errorf("closed as it hangs: %v", err)
	}
	answers(t, opened(t, l))
	for i := 0; closed.Load() != 201; i++ {
		if i > 200 {
			t.Fatalf("%d copies were let go, of 201", closed.Load())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A language that does not open says why, and the next may.
func TestACopyThatDoesNotOpen(t *testing.T) {
	n := 0
	l, _, err := talk(t, func(in io.Reader, out io.Writer) {
		Serve(func(ctx context.Context, cache string) (Language, error) {
			switch n++; n {
			case 1:
				return nil, errors.New("no room for " + cache)
			case 2:
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return inGo{rounds.New(), new(atomic.Int32)}, nil
		}, in, out)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Open("/a folder", time.Second); err == nil || err.Error() != "no room for /a folder" {
		t.Errorf("%v", err)
	}
	if _, err := l.Open("", 100*time.Millisecond); err == nil || err.Error() != "no answer in 100ms" {
		t.Errorf("%v", err)
	}
	answers(t, opened(t, l))
}

// A helper that says what it was not asked, or what is none of the lines, is
// ended, once, and says so to whoever waits for it.
func TestAHelperIsHeldToWhatItWasAsked(t *testing.T) {
	for name, x := range map[string]struct {
		hello, says string // what it greets with, and says to its first question
		want        string
	}{
		"another greeting":      {"hello susynth-fx 1", "", `it greets with "hello susynth-fx 1", and not with "hello susynth-lang 1"`},
		"a later greeting":      {"hello susynth-lang 2", "", `it greets with "hello susynth-lang 2", and not with "hello susynth-lang 1"`},
		"a line of its own":     {hello(), "here is your answer:\nanswer\t1\t1\t{}", "it wrote a line that is none of susynth-lang's"},
		"half an answer":        {hello(), "answer\t1\t1", "it wrote a line that is none of susynth-lang's"},
		"another question's":    {hello(), "answer\t1\t2\t{}", "it answered what it was not asked"},
		"no question's":         {hello(), "answer\t1\t0\t{}", "it answered what it was not asked"},
		"another copy's":        {hello(), "answer\t7\t1\t{}", "it answered what it was not asked"},
		"no copy's":             {hello(), "answer\tx\t1\t{}", "it wrote a line that is of nothing"},
		"opened again":          {hello(), "opened\t1", "it answered what it was not asked"},
		"it ends":               {hello(), "", "it ended"},
		"a line without an end": {hello(), strings.Repeat("a", mostLine+1), "it wrote a line that is too long"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l, killed, err := talk(t, func(in io.Reader, out io.Writer) {
				sc := bufio.NewScanner(in)
				fmt.Fprintln(out, x.hello)
				if sc.Scan() {
					fmt.Fprintln(out, "opened\t1")
				}
				if sc.Scan() && x.says != "" {
					fmt.Fprintln(out, x.says)
					sc.Scan() // it goes on running
				}
			})
			if err == nil {
				c := opened(t, l)
				_, err = c.Ask([]byte(describe), 5*time.Second)
			}
			if !errors.Is(err, ErrGone) || err.Error() != "the helper is gone: "+x.want {
				t.Errorf("%v, want %s", err, x.want)
			}
			for i := 0; killed.Load() == 0 && i < 100; i++ {
				time.Sleep(10 * time.Millisecond)
			}
			if killed.Load() != 1 {
				t.Errorf("it was ended %d times", killed.Load())
			}
		})
	}
	// two answers to one question: the second is to none, whenever it is read
	l, _, err := talk(t, func(in io.Reader, out io.Writer) {
		sc := bufio.NewScanner(in)
		fmt.Fprint(out, hello()+"\n")
		sc.Scan()
		fmt.Fprint(out, "opened\t1\n")
		sc.Scan()
		fmt.Fprint(out, "answer\t1\t1\t{}\nanswer\t1\t1\t{}\n")
		sc.Scan()
	})
	if err != nil {
		t.Fatal(err)
	}
	opened(t, l).Ask([]byte(describe), 5*time.Second)
	select {
	case <-l.Gone():
	case <-time.After(5 * time.Second):
		t.Error("a second answer to a question was let by")
	}
}

// A program that greets and then reads nothing fills the pipe, and whoever
// writes to it waits. It is stopped at once all the same, and who asked is told.
// Left alone, it is ended when its time is over.
func TestAHelperThatReadsNothing(t *testing.T) {
	question := []byte(`{"ask":"read","code":"` + strings.Repeat("a", 4<<20) + `"}`)
	begin := func() (*Line, *exec.Cmd) {
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), "LANGHELP_READS_NOTHING=1")
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		l, err := Talk(in, out, func() { cmd.Process.Kill() }, 20*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return l, cmd
	}
	// a copy that this helper never opened, so that a question can be put
	copyOf := func(l *Line) *Copy {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.last++
		c := &Copy{l: l, id: l.last, turn: make(chan struct{}, 1), reply: make(chan reply, 1), closed: make(chan struct{})}
		l.copies[c.id] = c
		return c
	}
	for _, stop := range []bool{true, false} {
		l, cmd := begin()
		c, got := copyOf(l), make(chan error, 1)
		asked := time.Now()
		go func() {
			_, err := c.Ask(question, time.Second)
			got <- err
		}()
		want := "the helper is gone: it did not answer in 2s"
		if stop {
			time.Sleep(300 * time.Millisecond) // the pipe is full, and it is being written to
			want = "the helper is gone: it was stopped"
			at := time.Now()
			c.Close()
			l.Stop()
			if took := time.Since(at); took > 100*time.Millisecond {
				t.Errorf("stopping it took %v", took)
			}
		}
		err := <-got
		if took := time.Since(asked); stop && took > time.Second || took > 10*time.Second {
			t.Errorf("who asked was told after %v", took)
		}
		if !stop && (err == nil || err.Error() != want) || stop && err != ErrClosed && err.Error() != want {
			t.Errorf("%v, want %s", err, want)
		}
		ended := make(chan struct{})
		go func() { cmd.Wait(); close(ended) }()
		select {
		case <-ended:
		case <-time.After(10 * time.Second):
			t.Error("the program goes on")
			cmd.Process.Kill()
		}
	}
}

// A question that would be more than a line is not sent.
func TestAQuestionIsOneLine(t *testing.T) {
	l, _ := real(t)
	c := opened(t, l)
	for _, q := range []string{"{}\nclose\t1", "{}\r", string(make([]byte, MostAnswer+1))} {
		if _, err := c.Ask([]byte(q), time.Second); err == nil {
			t.Errorf("%.20q was sent", q)
		}
	}
	answers(t, c)
}

// Whatever susynth's end is sent, it neither falls over nor waits for ever.
func FuzzHeard(f *testing.F) {
	f.Add("opened\t1\nanswer\t1\t1\t{}\n")
	f.Add("opened\t1\nstopped\t1\t1\tgone\nanswer\t1\t1\t{}\n")
	f.Add("stopped\t1\t0\t\x1b[31m\n\n\t\t\t\n")
	f.Fuzz(func(t *testing.T, says string) {
		l, _, err := talk(t, func(in io.Reader, out io.Writer) {
			go io.Copy(io.Discard, in)
			io.WriteString(out, hello()+"\n"+says)
		})
		if err != nil {
			return
		}
		if c, err := l.Open("", time.Second); err == nil {
			c.Ask([]byte("{}"), time.Second)
		}
		select {
		case <-l.Gone():
		case <-time.After(5 * time.Second):
			t.Fatal("a helper that has ended is not gone")
		}
	})
}

// Whatever the helper is sent, it comes to an end when that does.
func FuzzServe(f *testing.F) {
	f.Add("open\t1\t1000\t\nask\t1\t1\t1000\t" + describe + "\nclose\t1\n")
	f.Add("open\t1\t1000\t\nask\t1\t1\t1000\t{}\nask\t1\t2\t1000\t{}\nask\t1\t3\t1000\t{}\n")
	f.Add("close\t9\nask\t9\t1\t1\t{}\n")
	f.Fuzz(func(t *testing.T, in string) {
		done := make(chan error, 1)
		go func() {
			done <- Serve(func(context.Context, string) (Language, error) { return inGo{rounds.New(), new(atomic.Int32)}, nil }, strings.NewReader(in), io.Discard)
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatal("the helper stopped reading")
		}
	})
}
