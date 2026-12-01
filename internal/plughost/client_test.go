package plughost

import (
	"bufio"
	"io"
	"os"
	"testing"
	"time"
)

// Run with PLUGHOST_TEST set, the test binary is the plug-in host.
func TestMain(m *testing.M) {
	if os.Getenv("PLUGHOST_TEST") != "" {
		// a "crash" line ends the host the hard way, as a crashing
		// plug-in would; everything else goes to the real host
		r, w := io.Pipe()
		go func() {
			sc := bufio.NewScanner(os.Stdin)
			sc.Buffer(make([]byte, 64<<10), 64<<20)
			for sc.Scan() {
				if sc.Text() == "crash" {
					os.Exit(3)
				}
				w.Write(append(sc.Bytes(), '\n'))
			}
			w.Close()
		}()
		out, err := OwnStdout()
		if err != nil {
			os.Exit(1)
		}
		if err := Serve(r, out); err != nil {
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestStartHost(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 4)
	h, err := StartHost(HostConfig{Path: exe, Env: []string{"PLUGHOST_TEST=1"}, OnLine: func(l string) { lines <- l }})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Stop(time.Second)
	if h.Version() != Version {
		t.Fatal(h.Version())
	}
	if err := h.Send("ping"); err != nil {
		t.Fatal(err)
	}
	select {
	case l := <-lines:
		if l != "pong" {
			t.Fatal(l)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no pong")
	}
}
