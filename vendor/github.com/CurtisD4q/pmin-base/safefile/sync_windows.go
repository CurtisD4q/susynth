//go:build windows

package safefile

// Windows cannot change permission bits beyond read-only.
const chmodUnsupported = true

// syncDir does nothing: Windows cannot open a folder to flush it, and
// MoveFileEx, which os.Rename uses, writes the rename through.
func syncDir(string) error { return nil }
