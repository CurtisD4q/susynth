//go:build !windows

package safefile

import "os"

const chmodUnsupported = false

// syncDir flushes the folder, so that the rename is on the disk.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
