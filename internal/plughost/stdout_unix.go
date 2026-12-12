//go:build unix

package plughost

import (
	"os"
	"syscall"
)

// OwnStdout gives the helper its answers' pipe to itself. A plug-in is
// other people's code in the same program, and some print to standard
// output; a line of theirs in the middle of one of ours would break the
// conversation with susynth-sonicpi (a plug-in then looks as if it never finishes
// loading). So the pipe is moved to a descriptor only the helper knows,
// and standard output is pointed at standard error, where anything a
// plug-in prints does no harm.
func OwnStdout() (*os.File, error) {
	fd, err := syscall.Dup(1)
	if err != nil {
		return nil, err
	}
	syscall.CloseOnExec(fd)
	if err := dup2(2, 1); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), "answers"), nil
}
