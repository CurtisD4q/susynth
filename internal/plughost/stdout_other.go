//go:build !unix

package plughost

import "os"

// OwnStdout gives the helper its answers' pipe. On this system it is
// standard output itself.
func OwnStdout() (*os.File, error) { return os.Stdout, nil }
