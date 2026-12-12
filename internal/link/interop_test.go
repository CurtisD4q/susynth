//go:build unix

package link

import (
	"bufio"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// hutLine is one status line of LinkHut: Ableton's own example program for
// its Link library, which prints its peers, tempo and beat as it goes.
type hutLine struct {
	at    time.Time
	peers int
	tempo float64
	beats float64
}

// With SUSYNTH_SONICPI_LINKHUT set to a LinkHutSilent built from Ableton's Link
// (github.com/Ableton/link, examples), this checks susynth-sonicpi against the real
// thing over the real network: they find each other, agree on the beat,
// and a tempo change by either reaches the other. It needs the script
// command (LinkHut wants a terminal) and a network that can multicast.
func TestWithAbletonsLinkHut(t *testing.T) {
	hut := os.Getenv("SUSYNTH_SONICPI_LINKHUT")
	if hut == "" {
		t.Skip("set SUSYNTH_SONICPI_LINKHUT to a LinkHutSilent to test against Ableton's own Link")
	}
	cmd := exec.Command("script", "-qc", hut, "/dev/null")
	if pre := os.Getenv("SUSYNTH_SONICPI_LINKHUT_NETNS"); pre != "" { // run it on the far side of a virtual network
		cmd = exec.Command("ip", "netns", "exec", pre, "script", "-qc", hut, "/dev/null")
	}
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		io.WriteString(in, "q")
		in.Close()
		cmd.Process.Kill()
		cmd.Wait()
	}()
	var mu sync.Mutex
	var last hutLine
	go func() {
		r := bufio.NewReader(out)
		for {
			line, err := r.ReadString('\r')
			if err != nil {
				return
			}
			f := strings.Split(line, "|")
			if len(f) < 7 {
				continue
			}
			peers, e1 := strconv.Atoi(strings.TrimSpace(f[1]))
			tempo, e2 := strconv.ParseFloat(strings.TrimSpace(f[5]), 64)
			beats, e3 := strconv.ParseFloat(strings.TrimSpace(f[6]), 64)
			if e1 != nil || e2 != nil || e3 != nil {
				continue
			}
			mu.Lock()
			last = hutLine{time.Now(), peers, tempo, beats}
			mu.Unlock()
		}
	}()
	seen := func() hutLine {
		mu.Lock()
		defer mu.Unlock()
		return last
	}
	time.Sleep(time.Second)
	io.WriteString(in, "a") // turn Link on in LinkHut
	time.Sleep(1500 * time.Millisecond)

	l, err := Start(Config{Tempo: 140})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Stop()
	waitFor(t, "susynth-sonicpi and LinkHut to find each other", func() bool { return l.State().Peers == 1 && seen().peers == 1 })
	// LinkHut was there first, so its session, at its 120 bpm, is the one joined
	waitFor(t, "susynth-sonicpi to take LinkHut's tempo", func() bool { return math.Abs(l.State().Tempo-120) < 0.01 })
	// LinkHut prints its beat to two places and a line takes a moment to
	// arrive, so this can only be coarse: within 0.05 beats (25 ms)
	var worst float64
	for i := 0; i < 20; i++ {
		time.Sleep(50 * time.Millisecond)
		h := seen()
		worst = math.Max(worst, math.Abs(l.BeatAt(h.at)-h.beats))
	}
	if worst > 0.05 {
		t.Errorf("susynth-sonicpi and LinkHut are up to %.3f beats apart", worst)
	}
	l.SetTempo(97, time.Now())
	waitFor(t, "susynth-sonicpi's tempo to reach LinkHut", func() bool { return math.Abs(seen().tempo-97) < 0.01 })
	io.WriteString(in, "e") // LinkHut: tempo up by one
	waitFor(t, "LinkHut's tempo to reach susynth-sonicpi", func() bool { return math.Abs(l.State().Tempo-98) < 0.01 })
	h := seen()
	if d := math.Abs(l.BeatAt(h.at) - h.beats); d > 0.05 {
		t.Errorf("after the tempo changes they are %.3f beats apart", d)
	}
	l.Stop()
	waitFor(t, "LinkHut to see susynth-sonicpi leave", func() bool { return seen().peers == 0 })
}
