// Package safefile replaces a file's contents so that a crash, a full disk
// or a power cut leaves either the old contents or the new, never a mix or
// an empty file.
//
// The new contents go to a temporary file beside the real one, which is
// flushed to the disk and then renamed over it. On Unix the folder is
// flushed too, so the rename itself survives a power cut.
package safefile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Write replaces path's contents with data. A file that is already there
// keeps its permissions; a new one gets perm. A symbolic link is followed,
// so the file it points at is replaced and the link stays a link.
//
// If Write fails, the file is as it was and no temporary file is left.
func Write(path string, data []byte, perm fs.FileMode) error {
	target, err := resolve(path)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(target); err == nil {
		if !fi.Mode().IsRegular() {
			return &fs.PathError{Op: "write", Path: path, Err: errors.New("not a regular file")}
		}
		perm = fi.Mode().Perm()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if err := tmp.Chmod(perm); err != nil && !chmodUnsupported {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return err
	}
	done = true
	return syncDir(dir)
}

// WriteString is Write for text.
func WriteString(path, data string, perm fs.FileMode) error {
	return Write(path, []byte(data), perm)
}

// resolve follows symbolic links in path. A path that does not exist yet
// is returned as it is, as is one whose link points at a file that does
// not exist yet.
func resolve(path string) (string, error) {
	for i := 0; i < 40; i++ {
		fi, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return path, nil
		}
		if err != nil {
			return "", err
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			return path, nil
		}
		link, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(link) {
			link = filepath.Join(filepath.Dir(path), link)
		}
		path = link
	}
	return "", &fs.PathError{Op: "write", Path: path, Err: errors.New("too many links")}
}
