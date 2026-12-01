package audio

import (
	"errors"
	"testing"
	"time"
)

func TestNoInputWithoutAServer(t *testing.T) {
	t.Setenv("PULSE_SERVER", "unix:/nonexistent/pulse")
	for _, name := range []string{"auto", "pulseaudio", "native"} {
		if _, err := OpenInput(name); !errors.Is(err, ErrNoInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(InputAvailable()) != 0 {
		t.Error("an input backend appeared with no server")
	}
}

func TestSilentSourcePaces(t *testing.T) {
	s, err := OpenInput("none")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	buf := make([]float32, 2*480) // 10 ms
	for i := range buf {
		buf[i] = 1
	}
	start := time.Now()
	for i := 0; i < 5; i++ {
		n, err := s.Read(buf)
		if err != nil || n != len(buf) {
			t.Fatal(n, err)
		}
	}
	if d := time.Since(start); d < 35*time.Millisecond {
		t.Errorf("50 ms of silence came in %s", d)
	}
	for _, x := range buf {
		if x != 0 {
			t.Fatal("not silent")
		}
	}
	if s.Name() != "silent" || s.Latency() != 0 {
		t.Fatal(s.Name())
	}
}
