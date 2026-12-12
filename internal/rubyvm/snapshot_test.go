package rubyvm

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"
)

// A Ruby started from a snapshot says what a Ruby started the long way
// says (that one rested for the snapshot before it ran the code): from the
// snapshot kept in the process, and from the one written to disk.
func TestSnapshotStartsTheSameRuby(t *testing.T) {
	if !snapshotsOn() {
		t.Skip("SUSYNTH_SONICPI_SNAPSHOT=off")
	}
	// the tests' own cache, so Ruby is not compiled again; a snapshot left
	// there by an earlier run is not read (reset), and is written over
	dir := os.Getenv("SUSYNTH_SONICPI_TEST_CACHE")
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "susynth-sonicpi-test-wasm")
	}
	reset := func(disk bool) {
		snapMu.Lock()
		snap, snapLoaded = nil, !disk
		snapMu.Unlock()
	}
	// put back the process's snapshot, so later tests start Ruby from it
	snapMu.Lock()
	was, wasLoaded := snap, snapLoaded
	snapMu.Unlock()
	t.Cleanup(func() {
		snapMu.Lock()
		snap, snapLoaded = was, wasLoaded
		snapMu.Unlock()
	})

	const code = `
use_random_seed 7
live_loop :a do
  play choose(chord(:e3, :minor)), amp: rrand(0.2, 0.8)
  sample :bd_haus, rate: [1, 2].choose if one_in(2)
  sleep [0.25, 0.5].choose
end
live_loop :b do
  with_fx :reverb, mix: rand do
    play (ring 60, 62, 64).tick, release: dice(4) * 0.1
  end
  sleep 0.5
end
`
	say := func(t *testing.T, v *VM) string {
		t.Helper()
		select {
		case <-v.Ready():
		case <-time.After(5 * time.Minute):
			t.Fatal("Ruby did not start")
		}
		if err := v.Err(); err != nil {
			t.Fatal(err)
		}
		v.SetTables([]string{"beep", "saw", "prophet"}, []string{"bd_haus", "drum_snare_hard"})
		evs, other := run(t, v, code, 8)
		var b strings.Builder
		for _, m := range append(evs, other...) {
			if m.Kind() != "gc" {
				b.WriteString(strings.Join(m, "\t") + "\n")
			}
		}
		return b.String()
	}

	reset(false) // no snapshot, and none to be read: the long way
	long := Start(dir)
	defer long.Close()
	want := say(t, long)
	if currentSnapshot("") == nil {
		t.Fatal("no snapshot was taken")
	}
	if strings.Count("\n"+want, "\nev\t") < 10 {
		t.Fatalf("too little played to compare:\n%s", want)
	}

	t.Run("from this process's snapshot", func(t *testing.T) {
		v := Start(dir)
		defer v.Close()
		if got := say(t, v); got != want {
			t.Errorf("a Ruby from the snapshot differs:\n%s", diffLines(want, got))
		}
	})

	t.Run("from the disk", func(t *testing.T) {
		path := snapshotPath(dir, snapshotKey())
		deadline := time.Now().Add(time.Minute)
		for {
			if _, err := os.Stat(path); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the snapshot was not written")
			}
			time.Sleep(50 * time.Millisecond)
		}
		reset(true)
		v := Start(dir)
		defer v.Close()
		got := say(t, v)
		snapMu.Lock()
		fromDisk := snap != nil
		snapMu.Unlock()
		if !fromDisk {
			t.Fatal("the snapshot on disk was not used")
		}
		if got != want {
			t.Errorf("a Ruby from the disk's snapshot differs:\n%s", diffLines(want, got))
		}
	})
}

func TestSnapshotFile(t *testing.T) {
	dir := t.TempDir()
	key := strings.Repeat("ab", 16)
	s := &snapshot{size: 3*snapChunk + 100, chunks: []chunk{
		{0, append(make([]byte, snapChunk-1), 7)},
		{3 * snapChunk, append(make([]byte, 99), 9)},
	}}
	path := filepath.Join(dir, "s.bin")
	if err := saveSnapshot(path, key, s); err != nil {
		t.Fatal(err)
	}
	got, err := loadSnapshot(path, key)
	if err != nil {
		t.Fatal(err)
	}
	if got.size != s.size || len(got.chunks) != 2 || got.chunks[1].at != 3*snapChunk ||
		got.chunks[0].b[snapChunk-1] != 7 || got.chunks[1].b[99] != 9 ||
		len(got.chunks[0].b) != snapChunk || len(got.chunks[1].b) != 100 {
		t.Fatalf("read back %+v", got)
	}
	if _, err := loadSnapshot(path, strings.Repeat("cd", 16)); err == nil {
		t.Error("a snapshot for another build was taken")
	}
	b, _ := os.ReadFile(path)
	b[len(b)/2] ^= 1
	os.WriteFile(path, b, 0o600)
	if _, err := loadSnapshot(path, key); err == nil {
		t.Error("a damaged snapshot was taken")
	}
	os.WriteFile(path, b[:len(b)/3], 0o600)
	if _, err := loadSnapshot(path, key); err == nil {
		t.Error("a cut-short snapshot was taken")
	}
}

func diffLines(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range min(len(al), len(bl)) {
		if al[i] != bl[i] {
			return "line " + strconv.Itoa(i+1) + ":\n  want " + al[i] + "\n  got  " + bl[i]
		}
	}
	return "lengths " + strconv.Itoa(len(al)) + " and " + strconv.Itoa(len(bl))
}

// A Ruby stuck where no guard can see (in C: a number with millions of digits)
// is restarted, and the new one is ready soon after: from the snapshot, it
// does not start the long way.
func TestStuckRubyRestartsQuickly(t *testing.T) {
	v := vm(t)
	if _, err := v.StopAll(); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Run(1, 0, 0, "live_loop :stuck do\n  (3**3_000_000).to_s.size\n  sleep 1\nend\n"); err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	_, err := v.Advance(1)
	if err != ErrStuck {
		t.Fatalf("Advance = %v, want ErrStuck", err)
	}
	stuck := time.Since(t0)
	t1 := time.Now()
	<-v.Ready()
	if err := v.Err(); err != nil {
		t.Fatal(err)
	}
	back := time.Since(t1)
	t.Logf("stuck for %v, a new Ruby ready %v later", stuck.Round(time.Millisecond), back.Round(time.Millisecond))
	if snapshotsOn() && back > 2*time.Second {
		t.Errorf("a new Ruby took %v", back)
	}
	evs, _ := run(t, v, "play 60\n", 1)
	if len(evs) != 1 {
		t.Errorf("the new Ruby played %d notes, want 1", len(evs))
	}
}

// Code that keeps more and more memory stops when Ruby's memory is full
// (memoryLimit), with a message that says so, and only its loop stops. It
// has a Ruby of its own: a full one stays full.
func TestMemoryHogStopsOnlyItself(t *testing.T) {
	if raceOn {
		t.Skip("the race detector makes a step that keeps 50 MB slower than Ruby may take")
	}
	vm(t) // compiled, and the snapshot taken
	v := Start(os.Getenv("SUSYNTH_SONICPI_TEST_CACHE"))
	defer v.Close()
	<-v.Ready()
	if err := v.Err(); err != nil {
		t.Fatal(err)
	}
	v.SetTables([]string{"beep"}, nil)
	code := "live_loop :hog do\n  $a ||= []\n  $a << (\"x\" * 50_000_000)\n  sleep 0.1\nend\nlive_loop :ok do\n  play 60\n  sleep 0.5\nend\n"
	if _, err := v.Run(1, 0, 0, code); err != nil {
		t.Fatal(err)
	}
	full, ok := false, 0
	for i := 1; i <= 60; i++ {
		at := float64(i) / 10
		ms, err := v.Advance(at)
		if err != nil {
			t.Fatalf("at %.1fs: %v", at, err)
		}
		for _, m := range ms {
			line := strings.Join(m, " ")
			if m.Kind() == "err" && strings.Contains(line, "hog") && strings.Contains(line, "memory is full") {
				full = true
			}
			if m.Kind() == "ev" && m.Arg(1) == "ok" && full {
				ok++
			}
		}
	}
	if !full {
		t.Fatal("no 'memory is full' for :hog")
	}
	if ok < 2 {
		t.Fatalf(":ok played %d notes after :hog stopped", ok)
	}
	if v.Memory() > memoryLimit {
		t.Errorf("Ruby's memory is %d bytes, past the limit", v.Memory())
	}
}

// A piece of memory that was zeros when the snapshot was taken is zeros
// after a restore, even where a new instance starts with something there
// (its data segments), and the snapshot's pieces are put back as they were.
func TestRestoreClearsWhatTheSnapshotHadZeroed(t *testing.T) {
	ctx := context.Background()
	rt := wazero.NewRuntime(ctx)
	defer rt.Close(ctx)
	// a module with 3 pages of memory, exported, and nothing else
	wasm := []byte{
		0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00,
		0x05, 0x03, 0x01, 0x00, 0x03, // memory: min 3 pages
		0x07, 0x0a, 0x01, 0x06, 'm', 'e', 'm', 'o', 'r', 'y', 0x02, 0x00,
	}
	m, err := rt.Instantiate(ctx, wasm)
	if err != nil {
		t.Fatal(err)
	}
	mem := m.Memory()
	// what a new instance may start with: something in every page
	for _, at := range []uint32{10, snapChunk + 20, 2*snapChunk + 30} {
		mem.WriteByte(at, 0xee)
	}
	piece := make([]byte, snapChunk)
	piece[5] = 7
	s := &snapshot{size: 5 * wasmPage, chunks: []chunk{{at: snapChunk, b: piece}, {at: 4 * snapChunk, b: piece}}}
	if err := s.restore(mem); err != nil {
		t.Fatal(err)
	}
	if mem.Size() != 5*wasmPage {
		t.Fatalf("memory is %d bytes; want %d", mem.Size(), 5*wasmPage)
	}
	b, _ := mem.Read(0, mem.Size())
	for at := uint32(0); at < 5*snapChunk; at += snapChunk {
		want := byte(0)
		if at == snapChunk || at == 4*snapChunk {
			want = 7
		}
		for i, x := range b[at : at+snapChunk] {
			w := byte(0)
			if i == 5 {
				w = want
			}
			if x != w {
				t.Fatalf("byte %d of the piece at %d KiB is %#x; want %#x", i, at>>10, x, w)
			}
		}
	}
}

// A file whose pieces are out of order is not read.
func TestSnapshotFileWithPiecesOutOfOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snapshot.bin")
	key := strings.Repeat("k", 32)
	piece := make([]byte, snapChunk)
	piece[0] = 1
	s := &snapshot{size: 3 * snapChunk, chunks: []chunk{{at: 2 * snapChunk, b: piece}, {at: snapChunk, b: piece}}}
	if err := saveSnapshot(path, key, s); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSnapshot(path, key); err == nil {
		t.Fatal("a file with its pieces out of order was read")
	}
	s.chunks[0], s.chunks[1] = s.chunks[1], s.chunks[0]
	if err := saveSnapshot(path, key, s); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSnapshot(path, key); err != nil {
		t.Fatalf("a good file was not read: %v", err)
	}
}
