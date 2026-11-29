// Package recovery keeps copies of unsaved work, so that work a program
// lost by crashing, being killed or losing its terminal can be offered
// back the next time it starts.
//
// A program opens its Store, then Begins a Session for each piece of work
// (an open file, a set being edited). While the work has changes that are
// not saved it calls Session.Save with a Copy of it, and when the work is
// saved or thrown away it calls Session.Remove. Session.Close at a normal
// exit, or the program's death, ends the session and leaves any copy.
//
// At the next start Store.List finds the copies whose session has ended.
// Store.Take claims one to bring it back, and Store.Discard deletes one.
// A copy that is still being kept by a running program is never listed,
// so two windows of the same program never offer each other's work.
//
// The folder and its files can be opened only by the person who owns
// them. Copies over MaxSize are not kept, copies older than MaxAge are
// deleted, and a copy that cannot be read, or that a newer program
// version wrote, is moved aside rather than offered or deleted.
//
// This package keeps copies; whether to keep them is the program's
// decision. Work that is sensitive, such as work done under an industry
// framework that sets NoRecovery, must not use it at all.
package recovery

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/CurtisD4q/pmin-base/safefile"
)

// Format is the version of the copies this package writes. A copy with a
// higher one was written by a newer program and is moved aside, unread.
const Format = 1

// Defaults for Store.MaxSize and Store.MaxAge.
const (
	DefaultMaxSize = 10 << 20
	DefaultMaxAge  = 30 * 24 * time.Hour
)

// Errors.
var (
	// ErrTooBig is returned by Session.Save when the work is over the
	// store's MaxSize. No copy is kept, and an older one is deleted, so
	// out-of-date work is never offered back.
	ErrTooBig = errors.New("recovery: the work is too big to keep a copy of")
	// ErrInUse is returned by Store.Take and Store.Discard when the copy
	// belongs to a program that is still running.
	ErrInUse = errors.New("recovery: the copy is in use by a running program")
	// ErrGone is returned by Store.Take and Store.Discard when the copy is
	// no longer there.
	ErrGone = errors.New("recovery: the copy is no longer there")
	// ErrClosed is returned by a Session that has been closed.
	ErrClosed = errors.New("recovery: the session is closed")
)

// Copy is one piece of unsaved work.
type Copy struct {
	// Format is the version of the copy; Save sets it.
	Format int `json:"format"`
	// Program and Version are the program that kept the copy; Save fills
	// them from the store.
	Program string `json:"program"`
	Version string `json:"version,omitempty"`
	// Kind says what the work is, so the program knows how to bring it
	// back: "quill.file".
	Kind string `json:"kind"`
	// Path, optional, is the real file the work belongs to.
	Path string `json:"path,omitempty"`
	// Title, optional, names the work for the person: "my.cnf".
	Title string `json:"title,omitempty"`
	// Original, optional, is the Hash of the real file as it was when the
	// work began, so the program can tell whether it changed since.
	Original string `json:"original,omitempty"`
	// Saved is when the copy was kept; Save sets it.
	Saved time.Time `json:"saved"`
	// Work is the work itself, in whatever form the program chooses.
	Work []byte `json:"work"`
}

// Hash is the hash a Copy's Original holds: a SHA-256, in hex.
func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Store is one program's folder of copies.
type Store struct {
	// Dir is the folder.
	Dir string
	// Program and Version name the program in every copy it keeps.
	Program, Version string
	// MaxSize is the most work, in bytes, a copy may hold.
	MaxSize int64
	// MaxAge is how long a copy is kept before it is deleted.
	MaxAge time.Duration
	// Now, optional, is the clock.
	Now func() time.Time
}

// Seams for tests.
var (
	geteuid  = os.Geteuid
	rootHome = func() (string, error) {
		u, err := user.LookupId("0")
		if err != nil {
			return "", err
		}
		return u.HomeDir, nil
	}
	goos = runtime.GOOS
)

// Folder is where program keeps its copies:
//
//   - $XDG_STATE_HOME/<program>/recovery, else ~/.local/state/<program>/recovery;
//   - under sudo, always root's own, whatever HOME and XDG_STATE_HOME say,
//     so root never writes into the person's home;
//   - on Windows, %LocalAppData%\<program>\recovery.
func Folder(program string) (string, error) {
	if err := checkName(program); err != nil {
		return "", err
	}
	if goos == "windows" {
		base := os.Getenv("LocalAppData")
		if base == "" || !filepath.IsAbs(base) {
			return "", errors.New("recovery: LocalAppData is not set")
		}
		return filepath.Join(base, program, "recovery"), nil
	}
	if geteuid() == 0 && os.Getenv("SUDO_USER") != "" && os.Getenv("SUDO_USER") != "root" {
		home, err := rootHome()
		if err != nil || home == "" || !filepath.IsAbs(home) {
			home = "/root"
		}
		return filepath.Join(home, ".local", "state", program, "recovery"), nil
	}
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" || !filepath.IsAbs(base) {
		home := os.Getenv("HOME")
		if home == "" || !filepath.IsAbs(home) {
			return "", errors.New("recovery: HOME is not set")
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, program, "recovery"), nil
}

// Open opens program's store in its Folder, creating it if need be, with
// the default limits.
func Open(program, version string) (*Store, error) {
	dir, err := Folder(program)
	if err != nil {
		return nil, err
	}
	return OpenDir(dir, program, version)
}

// OpenDir opens a store in dir, creating it and any folders above it if
// need be. dir must be a real folder, not a link, that only this user can
// open; one it creates is made so.
func OpenDir(dir, program, version string) (*Store, error) {
	if err := checkName(program); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(dir) {
		return nil, fmt.Errorf("recovery: %s is not an absolute path", dir)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return nil, err
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	if err := checkPrivateDir(dir); err != nil {
		return nil, err
	}
	return &Store{Dir: dir, Program: program, Version: version, MaxSize: DefaultMaxSize, MaxAge: DefaultMaxAge}, nil
}

func checkName(program string) error {
	if program == "" || program == "." || program == ".." || filepath.Base(program) != program || strings.ContainsAny(program, `/\`) {
		return fmt.Errorf("recovery: bad program name %q", program)
	}
	return nil
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Store) copyPath(id string) string { return filepath.Join(s.Dir, id+".json") }
func (s *Store) lockPath(id string) string { return filepath.Join(s.Dir, id+".lock") }

// Session is one piece of work's place in the store. It holds a lock that
// ends when the session is closed or the program dies.
type Session struct {
	s    *Store
	id   string
	lock *os.File
}

// Begin starts a session for a new piece of work. Nothing is written but
// the lock until Save.
func (s *Store) Begin() (*Session, error) {
	for i := 0; i < 5; i++ {
		var b [12]byte
		if _, err := rand.Read(b[:]); err != nil {
			return nil, err
		}
		id := hex.EncodeToString(b[:])
		if _, err := os.Lstat(s.copyPath(id)); err == nil {
			continue
		}
		f, err := tryLock(s.lockPath(id))
		if err != nil {
			return nil, err
		}
		return &Session{s: s, id: id, lock: f}, nil
	}
	return nil, errors.New("recovery: could not pick a name for the copy")
}

// ID names the session's copy in the store.
func (ss *Session) ID() string { return ss.id }

// Save keeps c as the session's copy, replacing the one before. The copy is
// written whole or not at all. Work over the store's MaxSize is not kept:
// Save deletes the older copy and returns ErrTooBig.
func (ss *Session) Save(c Copy) error {
	if ss.lock == nil {
		return ErrClosed
	}
	s := ss.s
	max := s.MaxSize
	if max <= 0 {
		max = DefaultMaxSize
	}
	if int64(len(c.Work)) > max {
		if err := removeIfThere(s.copyPath(ss.id)); err != nil {
			return err
		}
		return ErrTooBig
	}
	c.Format, c.Program, c.Version, c.Saved = Format, s.Program, s.Version, s.now()
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	p := s.copyPath(ss.id)
	// Only this user can open the folder, but a link put there must still
	// never be followed.
	if fi, err := os.Lstat(p); err == nil && !fi.Mode().IsRegular() {
		return fmt.Errorf("recovery: %s is not a regular file", p)
	}
	return safefile.Write(p, b, 0o600)
}

// Remove deletes the session's copy, when the work has been saved or
// thrown away. The session carries on, and a later Save keeps a new copy.
func (ss *Session) Remove() error {
	if ss.lock == nil {
		return ErrClosed
	}
	return removeIfThere(ss.s.copyPath(ss.id))
}

// Close ends the session. Its copy, if there is one, stays, to be offered
// at the next start: call Remove first when the work is not to come back.
func (ss *Session) Close() error {
	if ss.lock == nil {
		return nil
	}
	f := ss.lock
	ss.lock = nil
	_, err := os.Lstat(ss.s.copyPath(ss.id))
	keep := err == nil
	cerr := f.Close()
	if !keep {
		removeIfThere(ss.s.lockPath(ss.id))
	}
	return cerr
}

// Found is a copy List found: one whose session has ended.
type Found struct {
	// ID names the copy, for Take and Discard.
	ID string
	Copy
}

// List finds the copies that can be brought back, newest first: those
// whose program is no longer running. On the way it deletes copies older
// than MaxAge and what crashed saves left, and moves aside copies it
// cannot read or that a newer version wrote. notes say what it moved
// aside or could not look at; they never stop the rest.
func (s *Store) List() (found []Found, notes []string) {
	es, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil, []string{"Recovery copies could not be listed: " + err.Error()}
	}
	maxAge := s.MaxAge
	if maxAge <= 0 {
		maxAge = DefaultMaxAge
	}
	now := s.now()
	ids := map[string]bool{}
	for _, e := range es {
		name := e.Name()
		switch {
		case strings.HasSuffix(name, ".json") && !strings.HasPrefix(name, "."):
			ids[strings.TrimSuffix(name, ".json")] = true
		case strings.HasSuffix(name, ".lock"):
			id := strings.TrimSuffix(name, ".lock")
			if _, err := os.Lstat(s.copyPath(id)); errors.Is(err, fs.ErrNotExist) {
				// A lock with no copy: a session that saved nothing, or
				// whose copy went. Deleted once no one holds it.
				if f, err := tryLock(s.lockPath(id)); err == nil {
					removeLocked(f, s.lockPath(id))
				}
			}
		case strings.HasPrefix(name, ".") && strings.HasSuffix(name, ".tmp"):
			// What a save killed half-way left behind.
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > time.Hour {
				os.Remove(filepath.Join(s.Dir, name))
			}
		}
	}
	for id := range ids {
		f, err := tryLock(s.lockPath(id))
		if errors.Is(err, errLocked) {
			continue // its program is still running
		}
		if err != nil {
			notes = append(notes, "A recovery copy could not be looked at: "+err.Error())
			continue
		}
		c, why := s.read(id)
		switch {
		case why != "":
			if err := s.setAside(id); err != nil {
				notes = append(notes, "A recovery copy that "+why+" could not be moved aside: "+err.Error())
			} else {
				notes = append(notes, "A recovery copy that "+why+" was moved aside, to "+filepath.Join(s.Dir, "aside")+".")
			}
			removeLocked(f, s.lockPath(id))
		case now.Sub(c.Saved) > maxAge:
			removeIfThere(s.copyPath(id))
			removeLocked(f, s.lockPath(id))
		default:
			f.Close()
			found = append(found, Found{ID: id, Copy: c})
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if !found[i].Saved.Equal(found[j].Saved) {
			return found[i].Saved.After(found[j].Saved)
		}
		return found[i].ID < found[j].ID
	})
	s.expireAside(now, maxAge)
	return found, notes
}

// read reads a copy, or says what is wrong with it.
func (s *Store) read(id string) (Copy, string) {
	p := s.copyPath(id)
	fi, err := os.Lstat(p)
	if err != nil {
		return Copy{}, "could not be read"
	}
	if !fi.Mode().IsRegular() || !ownedByMe(fi) {
		return Copy{}, "is not a file of yours"
	}
	max := s.MaxSize
	if max <= 0 {
		max = DefaultMaxSize
	}
	// The work is stored as base64 inside JSON: allow for that, and a
	// little for the rest.
	if fi.Size() > max*4/3+64<<10 {
		return Copy{}, "is too big"
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return Copy{}, "could not be read"
	}
	var head struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(b, &head); err != nil || head.Format < 1 {
		return Copy{}, "is damaged"
	}
	if head.Format > Format {
		return Copy{}, "a newer version wrote"
	}
	var c Copy
	if err := json.Unmarshal(b, &c); err != nil || c.Kind == "" || c.Saved.IsZero() {
		return Copy{}, "is damaged"
	}
	if c.Program != s.Program {
		return Copy{}, "another program wrote"
	}
	if int64(len(c.Work)) > max {
		return Copy{}, "is too big"
	}
	return c, ""
}

// setAside moves a copy into the aside folder.
func (s *Store) setAside(id string) error {
	aside := filepath.Join(s.Dir, "aside")
	if err := os.Mkdir(aside, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	if err := checkPrivateDir(aside); err != nil {
		return err
	}
	return os.Rename(s.copyPath(id), filepath.Join(aside, id+".json"))
}

// expireAside deletes what was moved aside longer than maxAge ago.
func (s *Store) expireAside(now time.Time, maxAge time.Duration) {
	aside := filepath.Join(s.Dir, "aside")
	if checkPrivateDir(aside) != nil {
		return
	}
	es, _ := os.ReadDir(aside)
	for _, e := range es {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && now.Sub(info.ModTime()) > maxAge {
			os.Remove(filepath.Join(aside, e.Name()))
		}
	}
}

// Take claims a copy List found, to bring it back. It returns the copy and
// a session that now holds it: the copy stays until the session's Remove,
// so work brought back but lost again can be offered again.
func (s *Store) Take(id string) (*Session, Copy, error) {
	if err := checkID(id); err != nil {
		return nil, Copy{}, err
	}
	f, err := s.claim(id)
	if err != nil {
		return nil, Copy{}, err
	}
	c, why := s.read(id)
	if why != "" {
		f.Close()
		return nil, Copy{}, fmt.Errorf("recovery: the copy %s", why)
	}
	return &Session{s: s, id: id, lock: f}, c, nil
}

// Discard deletes a copy List found.
func (s *Store) Discard(id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	f, err := s.claim(id)
	if err != nil {
		return err
	}
	if err := removeIfThere(s.copyPath(id)); err != nil {
		f.Close()
		return err
	}
	removeLocked(f, s.lockPath(id))
	return nil
}

// claim locks a copy no running program holds, and checks it is still
// there once locked.
func (s *Store) claim(id string) (*os.File, error) {
	f, err := tryLock(s.lockPath(id))
	if errors.Is(err, errLocked) {
		return nil, ErrInUse
	}
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(s.copyPath(id)); err != nil {
		removeLocked(f, s.lockPath(id))
		return nil, ErrGone
	}
	return f, nil
}

func checkID(id string) error {
	if len(id) != 24 {
		return fmt.Errorf("recovery: bad copy name %q", id)
	}
	if _, err := hex.DecodeString(id); err != nil {
		return fmt.Errorf("recovery: bad copy name %q", id)
	}
	return nil
}

// removeLocked deletes a lock file this program holds, then lets go of it.
// The order suits each system: on Windows a file that is open cannot be
// deleted, so it is closed first.
func removeLocked(f *os.File, path string) {
	if goos == "windows" {
		f.Close()
		os.Remove(path)
		return
	}
	os.Remove(path)
	f.Close()
}

func removeIfThere(p string) error {
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
