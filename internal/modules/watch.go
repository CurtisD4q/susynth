package modules

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// A Watch is of a file of an added module that is in use: once running, or
// loaded, it is used until susynth ends, whatever takes its module's place
// meanwhile (modules add -replace, from another terminal). Changed says so.
type Watch struct {
	mod  Module
	role string

	mu     sync.Mutex
	next   time.Time
	seen   os.FileInfo
	away   bool
	toldOf string // the sha256 last told of; "-": that there is none
}

// watchEvery is how often a Watch looks, however often it is asked.
var watchEvery = 2 * time.Second

// NewWatch watches the file role of m, which is in use.
func NewWatch(m Module, role string) *Watch { return &Watch{mod: m, role: role} }

// Again is that the file was taken again, from the module as it is now.
func (w *Watch) Again() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if m, err := ReadManifest(w.mod.Dir); err == nil {
		w.mod = m
	}
}

// Changed is what to tell a person, once, when the module has another file
// in that one's place, or is gone; "" otherwise. It may be asked at every
// tick: it looks at the manifest now and then, and reads it if it changed.
func (w *Watch) Changed() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	if now.Before(w.next) {
		return ""
	}
	w.next = now.Add(watchEvery)
	st, err := os.Lstat(filepath.Join(w.mod.Dir, ManifestFile))
	if errors.Is(err, fs.ErrNotExist) {
		if !w.away || w.toldOf == "-" { // it is away for a moment while another takes its place
			w.away = true
			return ""
		}
		w.toldOf, w.seen = "-", nil
		return "the " + w.mod.Name + " module is removed: it is used until you close susynth"
	}
	w.away = false
	if err != nil || w.seen != nil && os.SameFile(w.seen, st) && w.seen.ModTime().Equal(st.ModTime()) {
		return ""
	}
	m, err := ReadManifest(w.mod.Dir)
	if err != nil {
		return "" // it is looked at again
	}
	w.seen = st
	had, has := w.mod.Files[w.role].SHA256, m.Files[w.role].SHA256
	if has == had || has == w.toldOf {
		w.toldOf = has
		return ""
	}
	w.toldOf = has
	what, old := w.mod.Name+" "+m.Version, w.mod.Version
	if m.Version == w.mod.Version {
		what, old = "the new "+w.mod.Name, "the old one"
	}
	return "to hear " + what + ", close susynth and open it again: " + old + " still plays"
}
