package plugin

import (
	"os"
	"testing"
	"time"

	"github.com/susynth/susynth/internal/plughost"
)

// Run with PLUGHOST_TEST set, the test binary is the plug-in host.
func TestMain(m *testing.M) {
	if os.Getenv("PLUGHOST_TEST") != "" {
		if err := plughost.Serve(os.Stdin, os.Stdout); err != nil {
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
	if h.Version() != plughost.Version {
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
