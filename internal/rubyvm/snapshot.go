package rubyvm

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/tetratelabs/wazero/api"
)

// A snapshot is Ruby as it is once it has started, loaded susynth-sonicpi's runtime
// and taken the random streams, with nothing running: every byte of its
// memory that is not zero. A Ruby started from one skips all of that (about
// half a second here) and goes straight to reading commands.
//
// Memory is all there is to copy. Ruby's other state is three globals (the
// stack pointer and Asyncify's two), and with nothing running they are back
// where a new instance starts them; WASI's state (the pipes, the clocks) is
// Go's, made afresh for each instance.
//
// The first Ruby in a process with no snapshot starts the long way, then
// rests ("rest") so the snapshot can be taken. It is kept for the process
// and on disk beside the compiled Ruby, under a key made from everything it
// depends on, so the next launch starts from it too.
//
// SUSYNTH_SONICPI_SNAPSHOT=off starts every Ruby the long way, as before.
type snapshot struct {
	size   uint32  // the memory's size, in bytes
	chunks []chunk // what is not zero, in 64 KiB pieces
}

type chunk struct {
	at uint32
	b  []byte
}

const snapChunk = 64 << 10

// wasmPage is the size of a page of WebAssembly memory, which memory grows by.
const wasmPage = 64 << 10

// snapshotVersion changes when what runs before a snapshot is taken changes
// in a way the key does not see: how Ruby is started (rubyArgs, bootstrap,
// hostStubs), what fastMemset does to the module.
const snapshotVersion = 1

var (
	snapMu     sync.Mutex
	snap       *snapshot
	snapLoaded bool // the disk has been looked at, in this process
	snapKeyed  string
	snapSaving sync.WaitGroup // snapshots being written to disk
)

func snapshotsOn() bool { return os.Getenv("SUSYNTH_SONICPI_SNAPSHOT") != "off" }

// takeSnapshot copies what is not zero of mem, which nothing may be running in.
func takeSnapshot(mem api.Memory) *snapshot {
	size := mem.Size()
	b, ok := mem.Read(0, size)
	if !ok {
		return nil
	}
	s := &snapshot{size: size}
	for at := uint32(0); at < size; at += snapChunk {
		end := min(at+snapChunk, size)
		if !allZero(b[at:end]) {
			s.chunks = append(s.chunks, chunk{at, append([]byte(nil), b[at:end]...)})
		}
	}
	return s
}

func allZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

// restore puts s into mem, a new instance's that nothing has run in.
//
// A new instance's memory is not all zeros: the module's data segments are
// written into it before anything runs. A 64 KiB piece that was all zeros
// when the snapshot was taken is not in it, so any such piece that holds
// something in the new instance is cleared first; else what Ruby had
// zeroed since it started would come back. Only the memory the instance
// started with can hold anything: what it grows by is zeros.
func (s *snapshot) restore(mem api.Memory) error {
	have := mem.Size()
	if b, ok := mem.Read(0, min(have, s.size)); ok {
		next := 0 // the first of s.chunks not yet passed; they are in order
		for at := uint32(0); at < uint32(len(b)); at += snapChunk {
			for next < len(s.chunks) && s.chunks[next].at < at {
				next++
			}
			if next < len(s.chunks) && s.chunks[next].at == at {
				continue // written over below
			}
			end := min(at+snapChunk, uint32(len(b)))
			if !allZero(b[at:end]) {
				clear(b[at:end])
			}
		}
	}
	if have < s.size {
		if _, ok := mem.Grow((s.size - have) / wasmPage); !ok {
			return errors.New("Ruby's memory could not grow to the snapshot's size")
		}
	}
	if mem.Size() != s.size {
		return fmt.Errorf("Ruby's memory is %d bytes, the snapshot's %d", mem.Size(), s.size)
	}
	for _, c := range s.chunks {
		if !mem.Write(c.at, c.b) {
			return errors.New("the snapshot does not fit Ruby's memory")
		}
	}
	return nil
}

// snapshotKey names what a snapshot depends on: the Ruby, the runtime and
// stdlib it loaded, the random streams it took, the protocol, the machine
// and the version of wazero that ran it.
func snapshotKey() string {
	snapMu.Lock()
	defer snapMu.Unlock()
	if snapKeyed != "" {
		return snapKeyed
	}
	h := sha256.New()
	fmt.Fprintf(h, "susynth-sonicpi snapshot %d\nprotocol %d\n%s/%s\nwazero %s\nargs %s\n",
		snapshotVersion, Protocol, runtime.GOOS, runtime.GOARCH, wazeroVersion(), strings.Join(rubyArgs(), " "))
	h.Write(rubyGz)
	io.WriteString(h, stdlibRB)
	io.WriteString(h, runtimeRB)
	fs.WalkDir(randStreams, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := randStreams.ReadFile(p)
			io.WriteString(h, p)
			h.Write(b)
		}
		return nil
	})
	snapKeyed = hex.EncodeToString(h.Sum(nil))[:32]
	return snapKeyed
}

func wazeroVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path == "github.com/tetratelabs/wazero" {
				return d.Version
			}
		}
	}
	return "unknown"
}

// currentSnapshot is the snapshot to start a Ruby from: this process's, or
// one from the disk if there is one for this build. nil means start the
// long way.
func currentSnapshot(cacheDir string) *snapshot {
	if !snapshotsOn() {
		return nil
	}
	key := snapshotKey()
	snapMu.Lock()
	defer snapMu.Unlock()
	if snap == nil && !snapLoaded && cacheDir != "" {
		snapLoaded = true
		if s, err := loadSnapshot(snapshotPath(cacheDir, key), key); err == nil {
			snap = s
		}
	}
	return snap
}

// keepSnapshot makes s the process's snapshot and writes it to the disk,
// in the background: a Ruby that took it has gone on reading commands.
// VM.Close waits for the write (waitSnapshotsSaved), so a command that
// stops as soon as Ruby has started (susynth-sonicpi warm) still leaves it behind.
func keepSnapshot(cacheDir string, s *snapshot) {
	snapMu.Lock()
	snap = s
	snapMu.Unlock()
	if cacheDir == "" {
		return
	}
	snapSaving.Add(1)
	go func() {
		defer snapSaving.Done()
		key := snapshotKey()
		if err := saveSnapshot(snapshotPath(cacheDir, key), key, s); err == nil {
			// older ones are for other builds; a .tmp an hour old is a write
			// that a process stopped in the middle of
			old, _ := filepath.Glob(filepath.Join(cacheDir, "snapshot-*"))
			for _, p := range old {
				if p == snapshotPath(cacheDir, key) {
					continue
				}
				if strings.HasSuffix(p, ".tmp") {
					if fi, err := os.Stat(p); err != nil || time.Since(fi.ModTime()) < time.Hour {
						continue // perhaps another susynth-sonicpi's, being written
					}
				}
				os.Remove(p)
			}
		}
	}()
}

// waitSnapshotsSaved waits, for up to d, for snapshots being written.
func waitSnapshotsSaved(d time.Duration) {
	done := make(chan struct{})
	go func() {
		snapSaving.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}

// forgetSnapshot drops a snapshot that a Ruby would not start from.
func forgetSnapshot(cacheDir string) {
	snapMu.Lock()
	snap = nil
	snapMu.Unlock()
	if cacheDir != "" {
		os.Remove(snapshotPath(cacheDir, snapshotKey()))
	}
}

func snapshotPath(cacheDir, key string) string {
	return filepath.Join(cacheDir, "snapshot-"+key+".bin")
}

// The file: "SUSYSNAP", the key (32 bytes), the memory's size and the
// number of chunks (uint32 each), then each chunk's offset and 64 KiB (the
// last may be shorter: its length is size - offset), then a CRC-32 of all
// before it.
const snapMagic = "SUSYSNAP"

func saveSnapshot(path, key string, s *snapshot) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // nothing, once renamed
	crc := crc32.NewIEEE()
	w := bufio.NewWriterSize(io.MultiWriter(f, crc), 1<<20)
	u32 := func(v uint32) { binary.Write(w, binary.LittleEndian, v) }
	w.WriteString(snapMagic)
	w.WriteString(key)
	u32(s.size)
	u32(uint32(len(s.chunks)))
	for _, c := range s.chunks {
		u32(c.at)
		w.Write(c.b)
	}
	if err := w.Flush(); err != nil {
		f.Close()
		return err
	}
	if err := binary.Write(f, binary.LittleEndian, crc.Sum32()); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func loadSnapshot(path, key string) (*snapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	bad := errors.New("not a snapshot for this build")
	head := len(snapMagic) + len(key) + 8
	if len(b) < head+4 || string(b[:len(snapMagic)]) != snapMagic || string(b[len(snapMagic):len(snapMagic)+len(key)]) != key {
		return nil, bad
	}
	body := b[:len(b)-4]
	if crc32.ChecksumIEEE(body) != binary.LittleEndian.Uint32(b[len(b)-4:]) {
		return nil, bad
	}
	s := &snapshot{size: binary.LittleEndian.Uint32(b[head-8:])}
	n := binary.LittleEndian.Uint32(b[head-4:])
	at := head
	for range n {
		if at+4 > len(body) {
			return nil, bad
		}
		off := binary.LittleEndian.Uint32(body[at:])
		at += 4
		// in order, each once: restore walks them so
		if off >= s.size || off%snapChunk != 0 || (len(s.chunks) > 0 && off <= s.chunks[len(s.chunks)-1].at) {
			return nil, bad
		}
		l := int(min(snapChunk, s.size-off))
		if at+l > len(body) {
			return nil, bad
		}
		s.chunks = append(s.chunks, chunk{off, body[at : at+l]})
		at += l
	}
	if at != len(body) {
		return nil, bad
	}
	return s, nil
}
