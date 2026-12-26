//go:build !unix

package export

// running says whether a program of that number is running here: not
// asked on this system, so none is taken to be.
func running(pid int) bool { return false }
