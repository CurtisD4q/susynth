package synth

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// look is held while the samples folder is read. seen are the folder and those in it, as they were
// when it was read last.
var look struct {
	sync.Mutex
	seen map[string]folder
}

// folder is when a folder last had a file come or go (0: it is not there). One that had so a moment
// before it was looked at is not sure: another file in the same moment may leave the same time.
type folder struct {
	mod  int64
	sure bool
}

const aMoment = 2 * time.Second

func folderAt(path string) folder {
	fi, err := os.Stat(path)
	if err != nil {
		return folder{sure: true}
	}
	return folder{fi.ModTime().UnixNano(), time.Since(fi.ModTime()) > aMoment}
}

// foldersOf are the samples folder and those in it.
func foldersOf(dir string) map[string]folder {
	out := map[string]folder{dir: folderAt(dir)}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() {
			at := filepath.Join(dir, e.Name())
			out[at] = folderAt(at)
		}
	}
	return out
}

// joined adds the banks there are that are no folder's to next, those of the samples folder, and gives
// the names that a bank with - in its own is found under too. reg is held.
func joined(next map[string]*Bank) (under map[string]string) {
	under = map[string]string{}
	for n := range next {
		if u := strings.ReplaceAll(n, "-", "_"); u != n && next[u] == nil {
			under[u] = n
		}
	}
	// the banks that are no folder's (an instrument's, the voice's, a tone's,
	// a recording's slices: their names begin with @) are still played by
	// what was given them, and would be silent without
	for n, b := range reg.banks {
		if strings.HasPrefix(n, "@") && !strings.HasPrefix(n, "@sp.") && next[n] == nil {
			next[n] = b
		}
	}
	return under
}

// LookAtFolder has the samples be those that are in the folder LoadSamples read now: with a file that
// was put there since, one that was replaced, and without one that was taken away. Where nothing has
// changed it looks at no more than the folders' times and the files whose sound is in memory. Where
// something has, the header of each new file is read, and what is known of the others is kept.
func LookAtFolder() {
	look.Lock()
	defer look.Unlock()
	dir := SamplesFolder()
	if dir == "" {
		return
	}
	known, read := map[string]*Sample{}, []*Sample(nil)
	reg.RLock()
	for n, b := range reg.banks {
		if !strings.HasPrefix(n, "@") {
			for _, s := range b.Samples {
				known[s.path] = s
			}
		}
	}
	reg.RUnlock()
	loaded.Lock()
	for _, s := range known {
		if s.Data != nil || s.loadErr != nil {
			read = append(read, s)
		}
	}
	loaded.Unlock()
	if !foldersChanged() && !filesChanged(read) {
		return
	}
	seen := foldersOf(dir)
	next, _, _ := readBanks(dir, nil, func(path string, info fs.FileInfo) *Sample {
		if s := known[path]; s != nil && s.is(info) {
			return s
		}
		return nil
	})
	reg.Lock()
	defer reg.Unlock()
	under := joined(next)
	reg.banks, reg.under = next, under
	look.seen = seen
	samplesRead.Add(1)
}

// samplesRead is how often the samples have been read or read again.
var samplesRead atomic.Int64

// SamplesRead is another number when the samples of the folder may be others than they were.
func SamplesRead() int64 { return samplesRead.Load() }

// is reports whether the file is as it was when its header was read.
func (s *Sample) is(info fs.FileInfo) bool {
	return s.size == info.Size() && s.mod == info.ModTime().UnixNano()
}

// foldersChanged reports whether a file may have come to one of the folders, or gone. look is held.
func foldersChanged() bool {
	for path, was := range look.seen {
		if !was.sure || folderAt(path).mod != was.mod {
			return true
		}
	}
	return false
}

// filesChanged reports whether the file of one of these is another now, or gone.
func filesChanged(of []*Sample) bool {
	for _, s := range of {
		if fi, err := os.Stat(s.path); err != nil || !s.is(fi) {
			return true
		}
	}
	return false
}
