//go:build linux || freebsd

package audio

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/jfreymuth/pulse/proto"
)

// A connection that has ended is a server that is gone; a server that is slow, or
// does not know the stream, is one only when that goes on.
func TestWhenTheServerIsGone(t *testing.T) {
	slow, unknown := error(context.DeadlineExceeded), error(proto.Error(5))
	for _, c := range []struct {
		errs []error
		want bool
	}{
		{[]error{io.EOF}, true}, {[]error{errors.New("write: broken pipe")}, true},
		{[]error{slow}, false}, {[]error{slow, unknown}, false}, {[]error{slow, slow, slow}, true}, {[]error{unknown, unknown, unknown}, true},
	} {
		var no refusals
		gone := false
		for _, err := range c.errs {
			gone = no.gone(err)
		}
		if gone != c.want {
			t.Errorf("%v: gone is %v", c.errs, gone)
		}
	}
}

// Both outputs say that the server is gone, soon, and that they can be closed
// then, and play again when it is back. It needs a PulseAudio to start.
func TestAServerThatIsStartedAgain(t *testing.T) {
	bin, err := exec.LookPath("pulseaudio")
	if err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	sock := filepath.Join(dir, "s")
	t.Setenv("PULSE_SERVER", "unix:"+sock)
	t.Setenv("PULSE_RUNTIME_PATH", dir)
	t.Setenv("HOME", dir)
	start := func() *exec.Cmd {
		cmd := exec.Command(bin, "-n", "--daemonize=no", "--exit-idle-time=-1", "--use-pid-file=no", "--disable-shm=yes",
			"-L", "module-null-sink", "-L", "module-native-protocol-unix auth-anonymous=1 socket="+sock)
		if err := cmd.Start(); err != nil {
			t.Skip(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
		return cmd
	}
	open := func(name string) Sink {
		for range 50 {
			if s, err := Rejoin(name); err == nil {
				return s
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Skip("the server does not take a player here")
		return nil
	}
	block := make([]float32, 960)
	for _, name := range []string{"pulseaudio", lowLatencyName} {
		os.Remove(sock)
		server := start()
		s := open(name)
		for range 20 {
			if err := s.Write(block); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			time.Sleep(10 * time.Millisecond)
		}
		server.Process.Kill()
		server.Wait()
		var werr error
		for until := time.Now().Add(5 * time.Second); werr == nil && time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
			werr = s.Write(block)
		}
		if !errors.Is(werr, ErrServerGone) {
			t.Errorf("%s: with the server gone: %v", name, werr)
		}
		done := make(chan bool)
		go func() { s.Close(); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: closing it hangs", name)
		}
		if _, err := Rejoin(name); err == nil {
			t.Errorf("%s: it opens with no server", name)
		}
		os.Remove(sock)
		server = start()
		s = open(name)
		if err := s.Write(block); err != nil {
			t.Errorf("%s: with the server back: %v", name, err)
		}
		s.Close()
		server.Process.Kill()
		server.Wait()
	}
}
