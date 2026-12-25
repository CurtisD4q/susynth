package wasmcache

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"

	"github.com/CurtisD4q/susynth/internal/dirlock"
)

// In the cache, and in the folder of one module's file:
const (
	compiled = "compiled" // the folders, by the sha256 of the module's file
	noteFile = "modules"  // the folders of the modules it was compiled for, one a line
	lockFile = ".lock"    // dirlock's, where a disk cannot lock a folder
	perCPU   = "wazero-"  // what wazero calls its own folder, with its version and the computer's kind
)

// aSum is a sha256, which is also what wazero calls a file it keeps, and
// tmp what it calls one it was writing.
var (
	aSum = regexp.MustCompile(`^[0-9a-f]{64}$`)
	tmp  = regexp.MustCompile(`^[0-9a-f]{64}\..*\.tmp$`)
)

var (
	heldMu sync.Mutex
	held   = map[string]func(){} // the locks this process has, by folder: kept, since one that nothing refers to is let go
	noting = map[string]bool{}   // what it has noted in them
)

// For is the folder of cache that a module's file is compiled into: the
// one whose sha256 is sum, of the module in the folder module. It stays
// while this process runs. cache "" is no cache, and gives "".
//
// What cannot be made, noted or locked does not matter here: With says it,
// or the file is compiled once more than it had to be.
func For(cache, module, sum string) string {
	if cache == "" || !aSum.MatchString(sum) {
		return cache
	}
	dir := filepath.Join(cache, compiled, sum)
	heldMu.Lock()
	defer heldMu.Unlock()
	if held[dir] == nil {
		if lock := use(dir); lock != nil {
			held[dir] = lock
		}
	}
	if n := dir + "\n" + module; !noting[n] {
		noting[n] = true
		addNote(dir, module)
	}
	return dir
}

// LetGo ends what For said of staying: for a program that has taken a
// module away itself, and is about to end.
func LetGo() {
	heldMu.Lock()
	defer heldMu.Unlock()
	for _, lock := range held {
		lock()
	}
	clear(held)
	clear(noting)
}

// use makes dir and takes a share of its lock: nil where it cannot. If nobody had it, what a
// killed process or another version of wazero left there goes first.
func use(dir string) (lock func()) {
	for until := time.Now().Add(200 * time.Millisecond); ; {
		if os.MkdirAll(dir, 0o700) != nil {
			return nil
		}
		if alone, err := dirlock.Try(dir); err == nil {
			sweep(dir)
			alone()
		}
		lock, err := dirlock.Share(dir)
		if err == nil {
			return lock
		}
		if !errors.Is(err, dirlock.ErrHeld) || time.Now().After(until) {
			return nil
		}
		time.Sleep(time.Millisecond) // another is starting, or is taking an old one away
	}
}

// sweep takes out of a folder nobody uses what no start will read again:
// files half written, and what other versions of wazero kept.
func sweep(dir string) {
	in := wazeros(dir)
	if len(in) > 1 {
		if now := current(); now != "" {
			for _, d := range in {
				if filepath.Base(d) != now {
					empty(d)
				}
			}
		}
	}
	for _, d := range in {
		each(d, tmp)
	}
}

// current is what this wazero calls its folder: it is asked, by having it
// make one.
var current = sync.OnceValue(func() string {
	dir, err := os.MkdirTemp("", "susynth-")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(dir)
	if _, err := wazero.NewCompilationCacheWithDir(dir); err != nil {
		return ""
	}
	if in := wazeros(dir); len(in) == 1 {
		return filepath.Base(in[0])
	}
	return ""
})

// wazeros are the folders wazero made in dir.
func wazeros(dir string) (in []string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() && strings.HasPrefix(e.Name(), perCPU) {
			in = append(in, filepath.Join(dir, e.Name()))
		}
	}
	return in
}

// each deletes the files of dir with such a name, and says whether there
// were any and all of them went.
func each(dir string, names ...*regexp.Regexp) bool {
	ents, _ := os.ReadDir(dir)
	n, all := 0, true
	for _, e := range ents {
		if e.Type().IsRegular() && slices.ContainsFunc(names, func(r *regexp.Regexp) bool { return r.MatchString(e.Name()) }) {
			n++
			all = os.Remove(filepath.Join(dir, e.Name())) == nil && all
		}
	}
	return n > 0 && all
}

// empty deletes what wazero kept in a folder of its own, and the folder if
// nothing else is in it.
func empty(dir string) {
	each(dir, aSum, tmp)
	os.Remove(dir)
}

// Mended reports whether err, from starting a module with the cache in
// dir, is that a file kept there is damaged, and it is now deleted: the
// module is to be started again with the same cache, which compiles it
// anew. Another that uses the file has read it already.
func Mended(err error, dir string) bool {
	if err == nil || dir == "" || !strings.Contains(err.Error(), "compilationcache:") || strings.Contains(err.Error(), "mmapping") {
		return false // or there is no memory for it: the file is well
	}
	gone := false
	for _, d := range wazeros(dir) {
		gone = each(d, aSum) || gone
	}
	return gone
}

// noted are the modules dir's note names.
func noted(dir string) []string {
	b, err := os.ReadFile(filepath.Join(dir, noteFile))
	if err != nil || len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// addNote adds module to dir's note, if it is not in it.
func addNote(dir, module string) {
	abs, err := filepath.Abs(module)
	if err != nil || strings.Contains(abs, "\n") || slices.Contains(noted(dir), abs) {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, noteFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	f.WriteString(abs + "\n")
	f.Close()
}

// Tidy takes out of cache what was compiled for module files that are gone:
// a folder goes when none of the modules noted in it needs it any more
// (needs is asked for each, with the file's sha256) and no process has it.
// It also takes out what susynth kept before each file had a folder. Only
// files susynth made are deleted.
func Tidy(cache string, needs func(module, sum string) bool) {
	if cache == "" {
		return
	}
	top := filepath.Join(cache, compiled)
	ents, _ := os.ReadDir(top)
	for _, e := range ents {
		if dir := filepath.Join(top, e.Name()); e.IsDir() && aSum.MatchString(e.Name()) {
			takeAway(dir, func(module string) bool { return needs(module, e.Name()) })
		}
	}
	// before 2.0.0 was out: all in one folder, and those of modules check
	// in another
	for _, d := range []string{cache, filepath.Join(cache, "modules")} {
		for _, w := range wazeros(d) {
			empty(w)
		}
	}
	os.Remove(filepath.Join(cache, "modules"))
}

func takeAway(dir string, needs func(module string) bool) {
	if slices.ContainsFunc(noted(dir), needs) {
		return
	}
	unlock, err := dirlock.Try(dir)
	if err != nil {
		return // another susynth plays with it; or it cannot be told
	}
	// it is asked again: one that has just ended may have noted another
	if !slices.ContainsFunc(noted(dir), needs) {
		for _, w := range wazeros(dir) {
			empty(w)
		}
		if len(wazeros(dir)) == 0 {
			os.Remove(filepath.Join(dir, noteFile))
			os.Remove(filepath.Join(dir, lockFile))
			os.Remove(dir)
		}
	}
	unlock()
	os.Remove(dir) // where the lock was a file in it; only an empty folder goes
}
