package modules

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/CurtisD4q/susynth/internal/dirlock"
)

// Adding, replacing and removing change the modules folder in steps, and
// may be stopped after any of them: by Ctrl+C, a full disk, a kill, or the
// computer going off. So that a module is there whole or not at all:
//
//   - one is copied under a name that is not a module's (adding), checked
//     there, and given its own name last;
//   - the one it replaces is kept under another such name (replaced) until
//     then. If it is found there with none in its place, the replacing was
//     stopped between the two and Tidy puts it back;
//   - one process does this at a time (dirlock).
const (
	adding   = ".adding-"   // + a random part: a copy not finished, or a module being deleted
	replaced = ".replaced-" // + the name: the module that was there before
)

// ErrExists is Add's answer when the modules folder has a module of that
// name already.
var ErrExists = errors.New("there is a module of that name already")

// lockWait is how long Add and Remove wait for another process to finish.
var lockWait = time.Minute

// lock takes the modules folder for this process alone, waiting for one
// that has it. Where the folder's disk has no locks (some network disks) it
// goes on without: alone is false.
func lock(ctx context.Context, dir string) (unlock func(), alone bool, err error) {
	unlock, err = dirlock.Wait(ctx, dir, lockWait)
	switch {
	case err == nil:
		return unlock, true, nil
	case errors.Is(err, dirlock.ErrHeld):
		return nil, false, fmt.Errorf("another susynth is adding or removing a module (%w)", err)
	case ctx.Err() != nil:
		return nil, false, ctx.Err()
	}
	return func() {}, false, nil
}

// Tidy mends what an Add stopped part-way left in the modules folder dir:
// a module that was being replaced, and has none in its place, is put
// back, and copies that were not finished are deleted. It gives the names
// of the modules put back. It leaves everything as it is while another
// process adds or removes one.
func Tidy(dir string) []string {
	if !untidy(dir) {
		return nil
	}
	unlock, err := dirlock.Try(dir)
	if err != nil {
		return nil
	}
	defer unlock()
	return tidy(dir)
}

func untidy(dir string) bool {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), adding) || strings.HasPrefix(e.Name(), replaced) {
			return true
		}
	}
	return false
}

// tidy is Tidy with the lock held.
func tidy(dir string) (back []string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		at := filepath.Join(dir, e.Name())
		if strings.HasPrefix(e.Name(), adding) {
			os.RemoveAll(at)
			continue
		}
		name, ok := strings.CutPrefix(e.Name(), replaced)
		if !ok || !GoodName(name) {
			continue
		}
		dst := filepath.Join(dir, name)
		if _, err := os.Lstat(dst); errors.Is(err, fs.ErrNotExist) {
			if os.Rename(at, dst) == nil {
				back = append(back, name)
			}
		} else if err == nil {
			discard(dir, at)
		}
	}
	return back
}

// discard deletes the folder at, of the modules folder dir. It loses its
// name first, so that a deletion stopped part-way leaves nothing that
// looks like a module, or like one to put back.
func discard(dir, at string) error {
	tmp, err := os.MkdirTemp(dir, adding)
	if err != nil {
		return err
	}
	in := filepath.Join(tmp, "old")
	if err := os.Rename(at, in); err != nil {
		os.Remove(tmp)
		return err
	}
	os.RemoveAll(tmp) // what is left of it is Tidy's
	return nil
}

// Add is AddContext with no way to stop it.
func Add(dir, src string, replace bool) (Module, error) {
	return AddContext(context.Background(), dir, src, replace)
}

// AddContext copies the module in the folder src into the modules folder
// dir, making dir if need be: its manifest and the files that names, and
// nothing else that is in src. The module is checked before anything is
// written and again as it lies in dir, and is put in place whole or not at
// all. A module of the same name is left as it is (ErrExists) unless
// replace says to put this one in its place, and is still there if that
// fails. Stopped by ctx, it leaves nothing behind.
func AddContext(ctx context.Context, dir, src string, replace bool) (Module, error) {
	if st, err := os.Stat(src); err == nil && !st.IsDir() {
		return Module{Dir: src}, fmt.Errorf("it is a file: give the folder that holds %s", ManifestFile)
	}
	m, err := Read(src)
	if err != nil {
		return m, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return m, cannotWrite(dir, err)
	}
	unlock, alone, err := lock(ctx, dir)
	if err != nil {
		return m, err
	}
	defer unlock()
	if alone {
		tidy(dir)
	}
	dst := filepath.Join(dir, m.Name)
	if there, err := exists(dst); err != nil {
		return m, err
	} else if there && !replace {
		return m, ErrExists
	}
	tmp, err := os.MkdirTemp(dir, adding)
	if err != nil {
		return m, cannotWrite(dir, err)
	}
	defer os.RemoveAll(tmp)
	names := []string{ManifestFile}
	for _, role := range m.roles() {
		names = append(names, m.Files[role].Name)
	}
	for _, name := range names {
		max := int64(MaxFile)
		if name == ManifestFile {
			max = MaxManifest
		}
		if err := copyPlain(ctx, src, tmp, name, max); err != nil {
			return m, err
		}
	}
	for role, f := range m.Files {
		if isHelper(role) { // a program is run, and must be able to be
			if err := os.Chmod(filepath.Join(tmp, f.Name), 0o755); err != nil {
				return m, err
			}
		}
	}
	// what was copied is what was checked: a file changed between the two
	// is found here, where its sha256 is given
	got, err := Read(tmp)
	if err != nil {
		return m, err
	}
	if got.Name != m.Name {
		return m, errors.New("the module changed as it was being added")
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return m, err
	}
	if err := ctx.Err(); err != nil { // from here it is done in a moment, and not stopped
		return m, err
	}
	there, err := exists(dst)
	if err != nil {
		return m, err
	}
	old := filepath.Join(dir, replaced+m.Name)
	if there {
		if !replace {
			return m, ErrExists
		}
		if !alone { // or tidy has seen to it
			os.RemoveAll(old)
		}
		if err := os.Rename(dst, old); err != nil {
			return m, err
		}
	}
	if err := os.Rename(tmp, dst); err != nil {
		if there {
			if back := os.Rename(old, dst); back != nil {
				return m, fmt.Errorf("%w; and the %s that was there is not put back yet (%v): it is whole, in %s, and susynth puts it back when it next starts", err, m.Name, back, old)
			}
		}
		return m, err
	}
	if there {
		discard(dir, old)
	}
	got.Dir = dst
	return got, nil
}

// exists reports whether there is anything at path, a link included.
func exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// cannotWrite says which folder it is that cannot be written in, where
// that is what is wrong.
func cannotWrite(dir string, err error) error {
	var p *fs.PathError
	if errors.As(err, &p) {
		return fmt.Errorf("the modules folder %s cannot be written in: %w", dir, p.Err)
	}
	return err
}

// copyPlain copies the plain file name from one folder into another. The
// copy is on the disk when it returns, and not only on its way there: the
// module gets its name after, and must not have it with its files empty if
// the computer goes off.
func copyPlain(ctx context.Context, from, to, name string, max int64) error {
	in, err := plain(from, name, max)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(filepath.Join(to, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return copyFailed(name, err)
	}
	n, err := io.Copy(out, io.LimitReader(stoppable{ctx, in}, max+1))
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > max {
		return fmt.Errorf("%s is too large", name)
	}
	return copyFailed(name, err)
}

// copyFailed names the module's file that could not be copied, and not the
// passing name its copy had.
func copyFailed(name string, err error) error {
	var p *fs.PathError
	if errors.As(err, &p) {
		return fmt.Errorf("%s could not be copied: %w", name, p.Err)
	}
	return err
}

// stoppable is a reader that ends with ctx.
type stoppable struct {
	ctx context.Context
	r   io.Reader
}

func (s stoppable) Read(b []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.r.Read(b)
}

// Remove takes the module called name out of the modules folder dir: its
// folder and all in it. A folder of that name that is a link is not
// followed: the link goes, and what it led to stays.
func Remove(dir, name string) error {
	if !GoodName(name) {
		return errors.New("no such module")
	}
	p := filepath.Join(dir, name)
	if _, err := os.Lstat(dir); err != nil {
		return errors.New("no such module")
	}
	unlock, alone, err := lock(context.Background(), dir)
	if err != nil {
		return err
	}
	defer unlock()
	if alone {
		tidy(dir)
	}
	st, err := os.Lstat(p)
	if err != nil || (!st.IsDir() && st.Mode()&fs.ModeSymlink == 0) {
		return errors.New("no such module")
	}
	m, _ := ReadManifest(p)
	if st.Mode()&fs.ModeSymlink != 0 {
		err = os.Remove(p)
	} else {
		err = cannotWrite(dir, discard(dir, p))
	}
	if err == nil {
		remember(dir, name, m.Extensions)
	}
	return err
}

// had is the file, in the modules folder, that says which module had an ending that
// was taken away: a line of each, the ending and the name.
const had = ".had"

// remember notes that the module called name had these endings, the last word on each.
// It is for a message alone: where it cannot be written, that says less.
func remember(dir, name string, exts []string) {
	if len(exts) == 0 {
		return
	}
	var out []string
	b, _ := os.ReadFile(filepath.Join(dir, had))
	for _, l := range strings.Split(string(b), "\n") {
		if e, n, ok := strings.Cut(l, "\t"); ok && n != "" && !slices.Contains(exts, e) {
			out = append(out, l)
		}
	}
	for _, e := range exts {
		out = append(out, e+"\t"+name)
	}
	_ = os.WriteFile(filepath.Join(dir, had), []byte(strings.Join(out[max(0, len(out)-100):], "\n")+"\n"), 0o644)
}

// Had is the name of the module that had the sets that end in ext, and was taken
// away; "" where susynth does not know of one.
func Had(dir, ext string) string {
	b, _ := os.ReadFile(filepath.Join(dir, had))
	for _, l := range strings.Split(string(b), "\n") {
		if e, n, ok := strings.Cut(l, "\t"); ok && strings.EqualFold(e, ext) && GoodName(n) {
			return n
		}
	}
	return ""
}
